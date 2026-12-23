import { configuracion } from "../configuracion";

const CLAVE_VERIFICADOR = "ticketera_pkce_verificador";
const CLAVE_ESTADO = "ticketera_pkce_estado";
const CLAVE_SESION = "ticketera_sesion_oidc";

export interface SesionUsuario {
  tokenAcceso: string;
  tokenId?: string;
  usuario: string;
  correo: string;
  roles: string[];
  expiraEnMs: number;
}

function codificarBase64Url(bytes: Uint8Array): string {
  let binario = "";
  for (let i = 0; i < bytes.length; i++) {
    binario += String.fromCharCode(bytes[i]);
  }
  return btoa(binario).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}

function generarTextoAleatorio(longitudBytes: number): string {
  const arreglo = new Uint8Array(longitudBytes);
  crypto.getRandomValues(arreglo);
  return codificarBase64Url(arreglo);
}

async function calcularDesafioS256(verificador: string): Promise<string> {
  const datos = new TextEncoder().encode(verificador);
  const resumen = await crypto.subtle.digest("SHA-256", datos);
  return codificarBase64Url(new Uint8Array(resumen));
}

function decodificarClaimsJwt(token: string): Record<string, unknown> {
  const partes = token.split(".");
  if (partes.length < 2) {
    return {};
  }
  const base64 = partes[1].replace(/-/g, "+").replace(/_/g, "/");
  const relleno = base64.padEnd(base64.length + ((4 - (base64.length % 4)) % 4), "=");
  const texto = atob(relleno);
  return JSON.parse(texto) as Record<string, unknown>;
}

function extraerRoles(claims: Record<string, unknown>): string[] {
  const conjunto = new Set<string>();
  const accesoReino = claims.realm_access as { roles?: string[] } | undefined;
  if (accesoReino && Array.isArray(accesoReino.roles)) {
    for (const rol of accesoReino.roles) {
      conjunto.add(rol);
    }
  }
  const accesoRecurso = claims.resource_access as Record<string, { roles?: string[] }> | undefined;
  if (accesoRecurso) {
    for (const clave of Object.keys(accesoRecurso)) {
      const lista = accesoRecurso[clave]?.roles;
      if (Array.isArray(lista)) {
        for (const rol of lista) {
          conjunto.add(rol);
        }
      }
    }
  }
  return Array.from(conjunto);
}

function construirUrlBaseOidc(): string {
  return `${configuracion.urlKeycloak}/realms/${configuracion.reinoKeycloak}/protocol/openid-connect`;
}

export function obtenerUrlRedireccion(): string {
  return `${window.location.origin}/`;
}

export async function iniciarSesionPkce(): Promise<void> {
  const verificador = generarTextoAleatorio(48);
  const estado = generarTextoAleatorio(24);
  const desafio = await calcularDesafioS256(verificador);

  sessionStorage.setItem(CLAVE_VERIFICADOR, verificador);
  sessionStorage.setItem(CLAVE_ESTADO, estado);

  const parametros = new URLSearchParams({
    client_id: configuracion.idClienteKeycloak,
    redirect_uri: obtenerUrlRedireccion(),
    response_type: "code",
    scope: "openid profile email",
    state: estado,
    code_challenge: desafio,
    code_challenge_method: "S256",
  });

  window.location.assign(`${construirUrlBaseOidc()}/auth?${parametros.toString()}`);
}

export async function procesarRetornoPkce(): Promise<SesionUsuario | null> {
  const parametros = new URLSearchParams(window.location.search);
  const codigo = parametros.get("code");
  const estadoRecibido = parametros.get("state");
  const errorOidc = parametros.get("error");

  if (errorOidc) {
    const descripcion = parametros.get("error_description") || errorOidc;
    window.history.replaceState({}, document.title, window.location.pathname);
    throw new Error(`Error de autenticacion en Keycloak: ${descripcion}`);
  }

  if (!codigo) {
    return obtenerSesionActual();
  }

  const estadoGuardado = sessionStorage.getItem(CLAVE_ESTADO);
  const verificador = sessionStorage.getItem(CLAVE_VERIFICADOR);
  sessionStorage.removeItem(CLAVE_ESTADO);
  sessionStorage.removeItem(CLAVE_VERIFICADOR);
  window.history.replaceState({}, document.title, window.location.pathname);

  if (!verificador || !estadoGuardado || estadoGuardado !== estadoRecibido) {
    throw new Error("Estado de autenticacion PKCE invalido o expirado");
  }

  const cuerpo = new URLSearchParams({
    grant_type: "authorization_code",
    client_id: configuracion.idClienteKeycloak,
    code: codigo,
    redirect_uri: obtenerUrlRedireccion(),
    code_verifier: verificador,
  });

  const respuesta = await fetch(`${construirUrlBaseOidc()}/token`, {
    method: "POST",
    headers: {
      "Content-Type": "application/x-www-form-urlencoded",
    },
    body: cuerpo.toString(),
  });

  if (!respuesta.ok) {
    const detalle = await respuesta.text();
    throw new Error(`Fallo intercambio de codigo PKCE: ${detalle}`);
  }

  const datos = (await respuesta.json()) as {
    access_token: string;
    id_token?: string;
    expires_in?: number;
  };

  const claims = decodificarClaimsJwt(datos.access_token);
  const expiraEnMs = Date.now() + (datos.expires_in || 300) * 1000;
  const sesion: SesionUsuario = {
    tokenAcceso: datos.access_token,
    tokenId: datos.id_token,
    usuario: String(claims.preferred_username || claims.sub || "usuario"),
    correo: String(claims.email || ""),
    roles: extraerRoles(claims),
    expiraEnMs,
  };

  sessionStorage.setItem(CLAVE_SESION, JSON.stringify(sesion));
  return sesion;
}

export function obtenerSesionActual(): SesionUsuario | null {
  const crudo = sessionStorage.getItem(CLAVE_SESION);
  if (!crudo) {
    return null;
  }
  try {
    const sesion = JSON.parse(crudo) as SesionUsuario;
    if (Date.now() >= sesion.expiraEnMs - 10000) {
      sessionStorage.removeItem(CLAVE_SESION);
      return null;
    }
    return sesion;
  } catch {
    sessionStorage.removeItem(CLAVE_SESION);
    return null;
  }
}

export function cerrarSesionPkce(): void {
  const sesion = obtenerSesionActual();
  sessionStorage.removeItem(CLAVE_SESION);
  const parametros = new URLSearchParams({
    post_logout_redirect_uri: obtenerUrlRedireccion(),
    client_id: configuracion.idClienteKeycloak,
  });
  if (sesion?.tokenId) {
    parametros.set("id_token_hint", sesion.tokenId);
  }
  window.location.assign(`${construirUrlBaseOidc()}/logout?${parametros.toString()}`);
}

export function tieneRolPersonal(sesion: SesionUsuario | null): boolean {
  if (!sesion) {
    return false;
  }
  return sesion.roles.includes("organizador-staff") || sesion.roles.includes("administrador");
}
