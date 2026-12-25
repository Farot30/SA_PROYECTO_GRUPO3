use rand::rngs::StdRng;
use rand::{Rng, SeedableRng};
use std::collections::VecDeque;

const DIMENSIONES: usize = 3;

#[derive(Clone, Debug)]
pub struct PuntoMetrica {
    pub latencia_ms: f64,
    pub tasa_errores: f64,
    pub trafico_rps: f64,
}

impl PuntoMetrica {
    // Normaliza las tres metricas a escalas comparables para que la latencia en ms no domine los cortes.
    pub fn a_vector_normalizado(&self) -> [f64; DIMENSIONES] {
        [
            self.latencia_ms / 100.0,
            self.tasa_errores * 20.0,
            self.trafico_rps / 50.0,
        ]
    }
}

#[derive(Clone, Debug)]
struct CajaDelimitadora {
    minimo: [f64; DIMENSIONES],
    maximo: [f64; DIMENSIONES],
}

impl CajaDelimitadora {
    fn desde_punto(punto: &[f64; DIMENSIONES]) -> Self {
        Self {
            minimo: *punto,
            maximo: *punto,
        }
    }

    fn expandir(&mut self, punto: &[f64; DIMENSIONES]) {
        for d in 0..DIMENSIONES {
            if punto[d] < self.minimo[d] {
                self.minimo[d] = punto[d];
            }
            if punto[d] > self.maximo[d] {
                self.maximo[d] = punto[d];
            }
        }
    }

    fn longitudes(&self) -> [f64; DIMENSIONES] {
        let mut salida = [0.0; DIMENSIONES];
        for d in 0..DIMENSIONES {
            salida[d] = (self.maximo[d] - self.minimo[d]).max(0.0);
        }
        salida
    }

    fn contiene(&self, punto: &[f64; DIMENSIONES]) -> bool {
        for d in 0..DIMENSIONES {
            if punto[d] < self.minimo[d] || punto[d] > self.maximo[d] {
                return false;
            }
        }
        true
    }
}

enum NodoArbol {
    Hoja {
        punto: [f64; DIMENSIONES],
        masa: usize,
    },
    Interno {
        dimension_corte: usize,
        valor_corte: f64,
        caja: CajaDelimitadora,
        masa: usize,
        izquierda: Box<NodoArbol>,
        derecha: Box<NodoArbol>,
    },
}

impl NodoArbol {
    fn masa(&self) -> usize {
        match self {
            NodoArbol::Hoja { masa, .. } => *masa,
            NodoArbol::Interno { masa, .. } => *masa,
        }
    }

    fn caja(&self) -> CajaDelimitadora {
        match self {
            NodoArbol::Hoja { punto, .. } => CajaDelimitadora::desde_punto(punto),
            NodoArbol::Interno { caja, .. } => caja.clone(),
        }
    }
}

pub struct ArbolCorteAleatorio {
    raiz: Option<Box<NodoArbol>>,
}

impl ArbolCorteAleatorio {
    pub fn construir(puntos: &[[f64; DIMENSIONES]], generador: &mut StdRng) -> Self {
        if puntos.is_empty() {
            return Self { raiz: None };
        }
        let referencias: Vec<[f64; DIMENSIONES]> = puntos.to_vec();
        Self {
            raiz: Some(Self::construir_nodo(&referencias, generador)),
        }
    }

    fn construir_nodo(
        puntos: &[[f64; DIMENSIONES]],
        generador: &mut StdRng,
    ) -> Box<NodoArbol> {
        if puntos.len() == 1 {
            return Box::new(NodoArbol::Hoja {
                punto: puntos[0],
                masa: 1,
            });
        }

        let mut caja = CajaDelimitadora::desde_punto(&puntos[0]);
        for p in puntos.iter().skip(1) {
            caja.expandir(p);
        }

        let longitudes = caja.longitudes();
        let suma_longitudes: f64 = longitudes.iter().sum();

        if suma_longitudes <= 1e-9 {
            return Box::new(NodoArbol::Hoja {
                punto: puntos[0],
                masa: puntos.len(),
            });
        }

        let mut objetivo = generador.gen_range(0.0..suma_longitudes);
        let mut dimension_corte = 0;
        for (d, &largo) in longitudes.iter().enumerate() {
            if objetivo <= largo && largo > 0.0 {
                dimension_corte = d;
                break;
            }
            objetivo -= largo;
        }

        let min_dim = caja.minimo[dimension_corte];
        let max_dim = caja.maximo[dimension_corte];
        let valor_corte = if (max_dim - min_dim) > 1e-9 {
            generador.gen_range(min_dim..max_dim)
        } else {
            min_dim
        };

        let mut izq = Vec::new();
        let mut der = Vec::new();
        for &p in puntos {
            if p[dimension_corte] <= valor_corte {
                izq.push(p);
            } else {
                der.push(p);
            }
        }

        if izq.is_empty() || der.is_empty() {
            let mitad = puntos.len() / 2;
            izq = puntos[..mitad].to_vec();
            der = puntos[mitad..].to_vec();
        }

        let masa = puntos.len();
        Box::new(NodoArbol::Interno {
            dimension_corte,
            valor_corte,
            caja,
            masa,
            izquierda: Self::construir_nodo(&izq, generador),
            derecha: Self::construir_nodo(&der, generador),
        })
    }

    // Estima el desplazamiento colusivo al insertar un punto nuevo sin mutar el arbol base.
    pub fn calcular_desplazamiento(&self, punto: &[f64; DIMENSIONES]) -> f64 {
        let Some(raiz) = &self.raiz else {
            return 0.0;
        };
        Self::desplazamiento_en_nodo(raiz, punto)
    }

    fn desplazamiento_en_nodo(nodo: &NodoArbol, punto: &[f64; DIMENSIONES]) -> f64 {
        match nodo {
            NodoArbol::Hoja { punto: p, masa } => {
                let mut distancia = 0.0;
                for d in 0..DIMENSIONES {
                    distancia += (punto[d] - p[d]).abs();
                }
                if distancia < 1e-6 {
                    0.0
                } else {
                    *masa as f64
                }
            }
            NodoArbol::Interno {
                dimension_corte,
                valor_corte,
                caja,
                masa,
                izquierda,
                derecha,
            } => {
                if !caja.contiene(punto) {
                    let mut caja_nueva = caja.clone();
                    caja_nueva.expandir(punto);
                    let largo_original: f64 = caja.longitudes().iter().sum();
                    let largo_nuevo: f64 = caja_nueva.longitudes().iter().sum();
                    let proporcion_fuera = if largo_nuevo > 1e-9 {
                        ((largo_nuevo - largo_original) / largo_nuevo).clamp(0.1, 1.0)
                    } else {
                        0.5
                    };
                    return (*masa as f64) * proporcion_fuera;
                }

                if punto[*dimension_corte] <= *valor_corte {
                    Self::desplazamiento_en_nodo(izquierda, punto)
                } else {
                    Self::desplazamiento_en_nodo(derecha, punto)
                }
            }
        }
    }
}

pub struct BosqueCorteAleatorio {
    cantidad_arboles: usize,
    tamano_muestra: usize,
    ventana: VecDeque<[f64; DIMENSIONES]>,
    arboles: Vec<ArbolCorteAleatorio>,
    generador: StdRng,
}

impl BosqueCorteAleatorio {
    pub fn nuevo(cantidad_arboles: usize, tamano_muestra: usize, semilla: u64) -> Self {
        Self {
            cantidad_arboles: cantidad_arboles.max(1),
            tamano_muestra: tamano_muestra.max(16),
            ventana: VecDeque::with_capacity(tamano_muestra.max(16)),
            arboles: Vec::new(),
            generador: StdRng::seed_from_u64(semilla),
        }
    }

    pub fn sembrar_linea_base(&mut self, semilla: u64) {
        let mut rng = StdRng::seed_from_u64(semilla);
        self.ventana.clear();
        for _ in 0..self.tamano_muestra {
            let punto = PuntoMetrica {
                latencia_ms: rng.gen_range(0.0..120.0),
                tasa_errores: rng.gen_range(0.0..0.008),
                trafico_rps: rng.gen_range(0.0..30.0),
            };
            self.ventana.push_back(punto.a_vector_normalizado());
        }
        self.reconstruir_bosque();
    }

    pub fn evaluar_e_ingresar(&mut self, punto: &PuntoMetrica) -> f64 {
        let vector = punto.a_vector_normalizado();
        let puntaje = self.calcular_puntaje(&vector);

        if self.ventana.len() >= self.tamano_muestra {
            self.ventana.pop_front();
        }
        self.ventana.push_back(vector);
        self.reconstruir_bosque();
        puntaje
    }

    pub fn calcular_puntaje(&self, vector: &[f64; DIMENSIONES]) -> f64 {
        if self.arboles.is_empty() || self.ventana.len() < 8 {
            return 0.0;
        }
        let suma: f64 = self
            .arboles
            .iter()
            .map(|a| a.calcular_desplazamiento(vector))
            .sum();
        let promedio = suma / (self.arboles.len() as f64);
        // Normaliza respecto al tamano actual para mantener el umbral estable entre 0 y 100.
        let escala = (self.ventana.len() as f64).sqrt().max(1.0);
        (promedio / escala) * 4.0
    }

    fn reconstruir_bosque(&mut self) {
        let puntos: Vec<[f64; DIMENSIONES]> = self.ventana.iter().copied().collect();
        self.arboles.clear();
        for _ in 0..self.cantidad_arboles {
            self.arboles
                .push(ArbolCorteAleatorio::construir(&puntos, &mut self.generador));
        }
    }
}

#[derive(Clone, Debug)]
pub struct ResultadoCalibracion {
    pub puntaje_base_promedio: f64,
    pub puntaje_base_p95: f64,
    pub puntaje_anomalia_promedio: f64,
    pub tasa_deteccion: f64,
    pub tasa_falsos_positivos: f64,
}

pub fn ejecutar_calibracion(
    cantidad_arboles: usize,
    tamano_muestra: usize,
    umbral: f64,
) -> ResultadoCalibracion {
    let mut bosque = BosqueCorteAleatorio::nuevo(cantidad_arboles, tamano_muestra, 42);
    let mut rng = StdRng::seed_from_u64(2026);

    for _ in 0..tamano_muestra {
        let punto = PuntoMetrica {
            latencia_ms: rng.gen_range(18.0..48.0),
            tasa_errores: rng.gen_range(0.0..0.008),
            trafico_rps: rng.gen_range(8.0..28.0),
        };
        bosque.evaluar_e_ingresar(&punto);
    }

    let mut puntajes_base = Vec::with_capacity(60);
    let mut falsos_positivos = 0usize;
    for _ in 0..60 {
        let punto = PuntoMetrica {
            latencia_ms: rng.gen_range(20.0..50.0),
            tasa_errores: rng.gen_range(0.0..0.01),
            trafico_rps: rng.gen_range(10.0..30.0),
        };
        let p = bosque.calcular_puntaje(&punto.a_vector_normalizado());
        if p >= umbral {
            falsos_positivos += 1;
        }
        puntajes_base.push(p);
    }

    puntajes_base.sort_by(|a, b| a.partial_cmp(b).unwrap_or(std::cmp::Ordering::Equal));
    let indice_p95 = ((puntajes_base.len() as f64) * 0.95).floor() as usize;
    let puntaje_base_p95 = puntajes_base
        .get(indice_p95.min(puntajes_base.len().saturating_sub(1)))
        .copied()
        .unwrap_or(0.0);
    let puntaje_base_promedio =
        puntajes_base.iter().sum::<f64>() / (puntajes_base.len().max(1) as f64);

    let escenarios_anomalia = [
        PuntoMetrica { latencia_ms: 420.0, tasa_errores: 0.02, trafico_rps: 22.0 },
        PuntoMetrica { latencia_ms: 750.0, tasa_errores: 0.05, trafico_rps: 25.0 },
        PuntoMetrica { latencia_ms: 1200.0, tasa_errores: 0.15, trafico_rps: 40.0 },
        PuntoMetrica { latencia_ms: 85.0, tasa_errores: 0.35, trafico_rps: 18.0 },
        PuntoMetrica { latencia_ms: 600.0, tasa_errores: 0.25, trafico_rps: 120.0 },
        PuntoMetrica { latencia_ms: 950.0, tasa_errores: 0.40, trafico_rps: 5.0 },
    ];

    let mut suma_anomalia = 0.0;
    let mut detectadas = 0usize;
    for punto in &escenarios_anomalia {
        let p = bosque.calcular_puntaje(&punto.a_vector_normalizado());
        suma_anomalia += p;
        if p >= umbral {
            detectadas += 1;
        }
    }

    ResultadoCalibracion {
        puntaje_base_promedio,
        puntaje_base_p95,
        puntaje_anomalia_promedio: suma_anomalia / (escenarios_anomalia.len() as f64),
        tasa_deteccion: (detectadas as f64) / (escenarios_anomalia.len() as f64),
        tasa_falsos_positivos: (falsos_positivos as f64) / (puntajes_base.len() as f64),
    }
}

#[cfg(test)]
mod pruebas {
    use super::*;

    #[test]
    fn calibracion_distingue_linea_base_de_anomalias() {
        let resultado = ejecutar_calibracion(40, 128, 8.0);
        assert!(
            resultado.puntaje_base_p95 < 8.0,
            "Se esperaba p95 base menor al umbral 8.0, obtenido {}",
            resultado.puntaje_base_p95
        );
        assert!(
            resultado.puntaje_anomalia_promedio > 8.0,
            "Se esperaba promedio de anomalia mayor a 8.0, obtenido {}",
            resultado.puntaje_anomalia_promedio
        );
        assert!(
            resultado.tasa_deteccion >= 0.8,
            "Se esperaba tasa de deteccion >= 0.8, obtenido {}",
            resultado.tasa_deteccion
        );
    }

    #[test]
    fn inyeccion_latencia_eleva_puntaje_sobre_umbral() {
        let mut bosque = BosqueCorteAleatorio::nuevo(40, 128, 7);
        for i in 0..80 {
            let p = PuntoMetrica {
                latencia_ms: 25.0 + (i % 5) as f64 * 3.0,
                tasa_errores: 0.002,
                trafico_rps: 15.0,
            };
            bosque.evaluar_e_ingresar(&p);
        }

        let normal = PuntoMetrica {
            latencia_ms: 28.0,
            tasa_errores: 0.002,
            trafico_rps: 15.0,
        };
        let anomalia = PuntoMetrica {
            latencia_ms: 850.0,
            tasa_errores: 0.20,
            trafico_rps: 18.0,
        };

        let puntaje_normal = bosque.calcular_puntaje(&normal.a_vector_normalizado());
        let puntaje_anomalo = bosque.calcular_puntaje(&anomalia.a_vector_normalizado());
        assert!(puntaje_normal < 8.0);
        assert!(puntaje_anomalo > 8.0);
    }

    #[test]
    fn linea_base_presembrada_detecta_errores_y_acepta_trafico_bajo() {
        let mut bosque = BosqueCorteAleatorio::nuevo(40, 256, 1024);
        bosque.sembrar_linea_base(2026);

        let trafico_bajo = PuntoMetrica {
            latencia_ms: 5.0,
            tasa_errores: 0.0,
            trafico_rps: 0.2,
        };
        let inyeccion_errores = PuntoMetrica {
            latencia_ms: 20.0,
            tasa_errores: 1.0,
            trafico_rps: 2.0,
        };

        let puntaje_bajo = bosque.calcular_puntaje(&trafico_bajo.a_vector_normalizado());
        let puntaje_error = bosque.calcular_puntaje(&inyeccion_errores.a_vector_normalizado());
        assert!(
            puntaje_bajo < 8.0,
            "Trafico bajo normal no debe disparar anomalia, obtenido {}",
            puntaje_bajo
        );
        assert!(
            puntaje_error >= 8.0,
            "Inyeccion de errores 100% debe superar umbral 8.0, obtenido {}",
            puntaje_error
        );
    }
}
