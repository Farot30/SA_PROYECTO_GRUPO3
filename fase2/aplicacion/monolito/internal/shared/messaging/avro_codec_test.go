package messaging

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func startMockSchemaRegistry(t *testing.T) *httptest.Server {
	t.Helper()

	avroDir := filepath.Join("..", "..", "..", "..", "..", "contratos", "avro")
	entries, err := os.ReadDir(avroDir)
	if err != nil {
		t.Fatalf("no se pudo leer %s: %v", avroDir, err)
	}

	bySubject := make(map[string]struct {
		id     int32
		schema string
	})
	byID := make(map[string]string)

	var nextID int32 = 1
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".avsc") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(avroDir, e.Name()))
		if err != nil {
			t.Fatalf("error leyendo %s: %v", e.Name(), err)
		}
		name := strings.TrimSuffix(e.Name(), ".avsc")
		subject := name + "-value"
		id := nextID
		nextID++
		bySubject[subject] = struct {
			id     int32
			schema string
		}{id: id, schema: string(raw)}
		byID[string(rune('0'+id))] = string(raw)
		_ = byID
	}

	idToSchema := make(map[int32]string)
	for _, v := range bySubject {
		idToSchema[v.id] = v.schema
	}

	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.schemaregistry.v1+json")
		if strings.HasPrefix(r.URL.Path, "/subjects/") && strings.HasSuffix(r.URL.Path, "/versions/latest") {
			sub := strings.TrimPrefix(r.URL.Path, "/subjects/")
			sub = strings.TrimSuffix(sub, "/versions/latest")
			entry, ok := bySubject[sub]
			if !ok {
				http.NotFound(w, r)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"subject": sub,
				"version": 1,
				"id":      entry.id,
				"schema":  entry.schema,
			})
			return
		}
		if strings.HasPrefix(r.URL.Path, "/schemas/ids/") {
			idStr := strings.TrimPrefix(r.URL.Path, "/schemas/ids/")
			var id int32
			for k := range idToSchema {
				if jsonIDMatch(idStr, k) {
					id = k
					break
				}
			}
			schema, ok := idToSchema[id]
			if !ok {
				http.NotFound(w, r)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"schema": schema,
			})
			return
		}
		http.NotFound(w, r)
	}))
}

func jsonIDMatch(s string, id int32) bool {
	b, _ := json.Marshal(id)
	return s == string(b)
}

func TestAvroCodec_RoundTripTodosLosEventos(t *testing.T) {
	srv := startMockSchemaRegistry(t)
	defer srv.Close()

	reg := NewSchemaRegistryClient(srv.URL)
	codec := NewAvroCodec(reg)
	ctx := context.Background()
	nowMs := time.Date(2026, 12, 10, 18, 0, 0, 0, time.UTC).UnixMilli()

	// 1. ReservaCreada
	rawReserva, _ := json.Marshal(map[string]any{
		"reservaId":   "res-1",
		"ordenId":     "",
		"eventoId":    "evt-1",
		"asientoId":   "ast-1",
		"fila":        "A",
		"numero":      1,
		"zonaId":      "zona-vip",
		"precio":      1200.50,
		"compradorId": "usr-1",
		"expiraEn":    nowMs + 600000,
		"creadoEn":    nowMs,
	})
	binReserva, err := codec.EncodeFromOutboxJSON(ctx, "ReservaCreada", rawReserva)
	if err != nil {
		t.Fatalf("Encode ReservaCreada falló: %v", err)
	}
	var decReserva ReservaCreadaAvro
	if err := codec.DecodeEnvelope(ctx, binReserva, &decReserva); err != nil {
		t.Fatalf("Decode ReservaCreada falló: %v", err)
	}
	if decReserva.ReservaID != "res-1" || decReserva.Numero != 1 {
		t.Fatalf("ReservaCreada decodificado inesperado: %+v", decReserva)
	}
	if p, _ := decReserva.Precio.Float64(); p != 1200.50 {
		t.Fatalf("precio esperado 1200.50, obtenido %v", p)
	}

	// 2. OrdenCreada
	rawOrden, _ := json.Marshal(map[string]any{
		"ordenId":     "ord-1",
		"reservaId":   "res-1",
		"eventoId":    "evt-1",
		"compradorId": "usr-1",
		"total":       650.00,
		"metodoPago":  "TARJETA_SIN_FONDOS",
		"creadoEn":    nowMs,
	})
	binOrden, err := codec.EncodeFromOutboxJSON(ctx, "OrdenCreada", rawOrden)
	if err != nil {
		t.Fatalf("Encode OrdenCreada falló: %v", err)
	}
	var decOrden OrdenCreadaAvro
	if err := codec.DecodeEnvelope(ctx, binOrden, &decOrden); err != nil {
		t.Fatalf("Decode OrdenCreada falló: %v", err)
	}
	if decOrden.OrdenID != "ord-1" || decOrden.MetodoPago != "TARJETA_SIN_FONDOS" {
		t.Fatalf("OrdenCreada inesperado: %+v", decOrden)
	}

	// 3. PagoAprobado
	rawPagoOK, _ := json.Marshal(map[string]any{
		"pagoId":     "pag-1",
		"ordenId":    "ord-1",
		"monto":      1200.00,
		"referencia": "AUTH-12345678",
		"aprobadoEn": nowMs,
	})
	binPagoOK, err := codec.EncodeFromOutboxJSON(ctx, "PagoAprobado", rawPagoOK)
	if err != nil {
		t.Fatalf("Encode PagoAprobado falló: %v", err)
	}
	var decPagoOK PagoAprobadoAvro
	if err := codec.DecodeEnvelope(ctx, binPagoOK, &decPagoOK); err != nil {
		t.Fatalf("Decode PagoAprobado falló: %v", err)
	}
	if decPagoOK.Referencia != "AUTH-12345678" {
		t.Fatalf("PagoAprobado inesperado: %+v", decPagoOK)
	}

	// 4. PagoRechazado (enum MotivoRechazo)
	rawPagoRech, _ := json.Marshal(map[string]any{
		"pagoId":      "pag-2",
		"ordenId":     "ord-2",
		"motivo":      "FONDOS_INSUFICIENTES",
		"rechazadoEn": nowMs,
	})
	binPagoRech, err := codec.EncodeFromOutboxJSON(ctx, "PagoRechazado", rawPagoRech)
	if err != nil {
		t.Fatalf("Encode PagoRechazado falló: %v", err)
	}
	var decPagoRech PagoRechazadoAvro
	if err := codec.DecodeEnvelope(ctx, binPagoRech, &decPagoRech); err != nil {
		t.Fatalf("Decode PagoRechazado falló: %v", err)
	}
	if decPagoRech.Motivo != "FONDOS_INSUFICIENTES" {
		t.Fatalf("PagoRechazado inesperado: %+v", decPagoRech)
	}

	// 5. BoletoEmitido
	rawBoleto, _ := json.Marshal(map[string]any{
		"boletoId":  "bol-1",
		"ordenId":   "ord-1",
		"eventoId":  "evt-1",
		"asientoId": "ast-1",
		"fila":      "A",
		"numero":    1,
		"zonaId":    "zona-vip",
		"qrPayload": "TICKET|bol-1",
		"emitidoEn": nowMs,
	})
	binBoleto, err := codec.EncodeFromOutboxJSON(ctx, "BoletoEmitido", rawBoleto)
	if err != nil {
		t.Fatalf("Encode BoletoEmitido falló: %v", err)
	}
	var decBoleto BoletoEmitidoAvro
	if err := codec.DecodeEnvelope(ctx, binBoleto, &decBoleto); err != nil {
		t.Fatalf("Decode BoletoEmitido falló: %v", err)
	}
	if decBoleto.QRPayload != "TICKET|bol-1" {
		t.Fatalf("BoletoEmitido inesperado: %+v", decBoleto)
	}

	// 6. ReservaExpirada
	rawExp, _ := json.Marshal(map[string]any{
		"reservaId":  "res-exp",
		"asientoId":  "ast-2",
		"eventoId":   "evt-1",
		"expiradoEn": nowMs,
	})
	binExp, err := codec.EncodeFromOutboxJSON(ctx, "ReservaExpirada", rawExp)
	if err != nil {
		t.Fatalf("Encode ReservaExpirada falló: %v", err)
	}
	var decExp ReservaExpiradaAvro
	if err := codec.DecodeEnvelope(ctx, binExp, &decExp); err != nil {
		t.Fatalf("Decode ReservaExpirada falló: %v", err)
	}
	if decExp.ReservaID != "res-exp" || decExp.AsientoID != "ast-2" {
		t.Fatalf("ReservaExpirada inesperado: %+v", decExp)
	}
}
