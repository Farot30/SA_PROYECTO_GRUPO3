package messaging

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"time"

	"github.com/hamba/avro/v2"
)

// Structs Avro tipados correspondientes a fase1/contratos/avro/*.avsc.

type ReservaCreadaAvro struct {
	ReservaID   string    `avro:"reservaId"`
	OrdenID     string    `avro:"ordenId"`
	EventoID    string    `avro:"eventoId"`
	AsientoID   string    `avro:"asientoId"`
	Fila        string    `avro:"fila"`
	Numero      int32     `avro:"numero"`
	ZonaID      string    `avro:"zonaId"`
	Precio      *big.Rat  `avro:"precio"`
	CompradorID string    `avro:"compradorId"`
	ExpiraEn    time.Time `avro:"expiraEn"`
	CreadoEn    time.Time `avro:"creadoEn"`
}

type OrdenCreadaAvro struct {
	OrdenID     string    `avro:"ordenId"`
	ReservaID   string    `avro:"reservaId"`
	EventoID    string    `avro:"eventoId"`
	CompradorID string    `avro:"compradorId"`
	Total       *big.Rat  `avro:"total"`
	MetodoPago  string    `avro:"metodoPago"`
	CreadoEn    time.Time `avro:"creadoEn"`
}

type PagoAprobadoAvro struct {
	PagoID     string    `avro:"pagoId"`
	OrdenID    string    `avro:"ordenId"`
	Monto      *big.Rat  `avro:"monto"`
	Referencia string    `avro:"referencia"`
	AprobadoEn time.Time `avro:"aprobadoEn"`
}

type PagoRechazadoAvro struct {
	PagoID      string    `avro:"pagoId"`
	OrdenID     string    `avro:"ordenId"`
	Motivo      string    `avro:"motivo"`
	RechazadoEn time.Time `avro:"rechazadoEn"`
}

type BoletoEmitidoAvro struct {
	BoletoID  string    `avro:"boletoId"`
	OrdenID   string    `avro:"ordenId"`
	EventoID  string    `avro:"eventoId"`
	AsientoID string    `avro:"asientoId"`
	Fila      string    `avro:"fila"`
	Numero    int32     `avro:"numero"`
	ZonaID    string    `avro:"zonaId"`
	QRPayload string    `avro:"qrPayload"`
	EmitidoEn time.Time `avro:"emitidoEn"`
}

type ReservaExpiradaAvro struct {
	ReservaID  string    `avro:"reservaId"`
	AsientoID  string    `avro:"asientoId"`
	EventoID   string    `avro:"eventoId"`
	ExpiradoEn time.Time `avro:"expiradoEn"`
}

// AvroCodec serializa payloads JSON de outbox a Confluent Wire Format Avro y los deserializa.
type AvroCodec struct {
	registry *SchemaRegistryClient
}

func NewAvroCodec(registry *SchemaRegistryClient) *AvroCodec {
	return &AvroCodec{registry: registry}
}

func floatToDecimalRat(v float64) *big.Rat {
	cents := int64(math.Round(v * 100))
	return big.NewRat(cents, 100)
}

func millisToTime(ms int64) time.Time {
	return time.UnixMilli(ms).UTC()
}

// EncodeFromOutboxJSON convierte el JSON guardado en <esquema>.outbox al wire format de Schema Registry:
// [0x00][4 bytes big-endian schemaID][payload binario Avro].
func (c *AvroCodec) EncodeFromOutboxJSON(ctx context.Context, eventType string, rawJSON []byte) ([]byte, error) {
	subject := eventType + "-value"
	schemaID, schema, err := c.registry.GetLatestSchema(ctx, subject)
	if err != nil {
		return nil, err
	}

	record, err := mapOutboxJSONToAvroRecord(eventType, rawJSON)
	if err != nil {
		return nil, err
	}

	avroBytes, err := avro.Marshal(schema, record)
	if err != nil {
		return nil, fmt.Errorf("error serializando Avro para %s: %w", eventType, err)
	}

	out := make([]byte, 5+len(avroBytes))
	out[0] = 0x00
	binary.BigEndian.PutUint32(out[1:5], uint32(schemaID))
	copy(out[5:], avroBytes)
	return out, nil
}

// DecodeEnvelope valida el Confluent Wire Format y decodifica el mensaje Avro en dst.
func (c *AvroCodec) DecodeEnvelope(ctx context.Context, data []byte, dst any) error {
	if len(data) < 6 {
		return fmt.Errorf("payload Avro demasiado corto (%d bytes)", len(data))
	}
	if data[0] != 0x00 {
		return fmt.Errorf("magic byte inválido: 0x%02x (esperado 0x00)", data[0])
	}
	schemaID := int32(binary.BigEndian.Uint32(data[1:5]))
	schema, err := c.registry.GetSchemaByID(ctx, schemaID)
	if err != nil {
		return err
	}
	return avro.Unmarshal(schema, data[5:], dst)
}

func mapOutboxJSONToAvroRecord(eventType string, rawJSON []byte) (any, error) {
	switch eventType {
	case "ReservaCreada":
		var in struct {
			ReservaID   string  `json:"reservaId"`
			OrdenID     string  `json:"ordenId"`
			EventoID    string  `json:"eventoId"`
			AsientoID   string  `json:"asientoId"`
			Fila        string  `json:"fila"`
			Numero      int32   `json:"numero"`
			ZonaID      string  `json:"zonaId"`
			Precio      float64 `json:"precio"`
			CompradorID string  `json:"compradorId"`
			ExpiraEn    int64   `json:"expiraEn"`
			CreadoEn    int64   `json:"creadoEn"`
		}
		if err := json.Unmarshal(rawJSON, &in); err != nil {
			return nil, err
		}
		return ReservaCreadaAvro{
			ReservaID:   in.ReservaID,
			OrdenID:     in.OrdenID,
			EventoID:    in.EventoID,
			AsientoID:   in.AsientoID,
			Fila:        in.Fila,
			Numero:      in.Numero,
			ZonaID:      in.ZonaID,
			Precio:      floatToDecimalRat(in.Precio),
			CompradorID: in.CompradorID,
			ExpiraEn:    millisToTime(in.ExpiraEn),
			CreadoEn:    millisToTime(in.CreadoEn),
		}, nil

	case "OrdenCreada":
		var in struct {
			OrdenID     string  `json:"ordenId"`
			ReservaID   string  `json:"reservaId"`
			EventoID    string  `json:"eventoId"`
			CompradorID string  `json:"compradorId"`
			Total       float64 `json:"total"`
			MetodoPago  string  `json:"metodoPago"`
			CreadoEn    int64   `json:"creadoEn"`
		}
		if err := json.Unmarshal(rawJSON, &in); err != nil {
			return nil, err
		}
		if in.MetodoPago == "" {
			in.MetodoPago = "TARJETA_CREDITO"
		}
		return OrdenCreadaAvro{
			OrdenID:     in.OrdenID,
			ReservaID:   in.ReservaID,
			EventoID:    in.EventoID,
			CompradorID: in.CompradorID,
			Total:       floatToDecimalRat(in.Total),
			MetodoPago:  in.MetodoPago,
			CreadoEn:    millisToTime(in.CreadoEn),
		}, nil

	case "PagoAprobado":
		var in struct {
			PagoID     string  `json:"pagoId"`
			OrdenID    string  `json:"ordenId"`
			Monto      float64 `json:"monto"`
			Referencia string  `json:"referencia"`
			AprobadoEn int64   `json:"aprobadoEn"`
		}
		if err := json.Unmarshal(rawJSON, &in); err != nil {
			return nil, err
		}
		return PagoAprobadoAvro{
			PagoID:     in.PagoID,
			OrdenID:    in.OrdenID,
			Monto:      floatToDecimalRat(in.Monto),
			Referencia: in.Referencia,
			AprobadoEn: millisToTime(in.AprobadoEn),
		}, nil

	case "PagoRechazado":
		var in struct {
			PagoID      string `json:"pagoId"`
			OrdenID     string `json:"ordenId"`
			Motivo      string `json:"motivo"`
			RechazadoEn int64  `json:"rechazadoEn"`
		}
		if err := json.Unmarshal(rawJSON, &in); err != nil {
			return nil, err
		}
		return PagoRechazadoAvro{
			PagoID:      in.PagoID,
			OrdenID:     in.OrdenID,
			Motivo:      in.Motivo,
			RechazadoEn: millisToTime(in.RechazadoEn),
		}, nil

	case "BoletoEmitido":
		var in struct {
			BoletoID  string `json:"boletoId"`
			OrdenID   string `json:"ordenId"`
			EventoID  string `json:"eventoId"`
			AsientoID string `json:"asientoId"`
			Fila      string `json:"fila"`
			Numero    int32  `json:"numero"`
			ZonaID    string `json:"zonaId"`
			QRPayload string `json:"qrPayload"`
			EmitidoEn int64  `json:"emitidoEn"`
		}
		if err := json.Unmarshal(rawJSON, &in); err != nil {
			return nil, err
		}
		return BoletoEmitidoAvro{
			BoletoID:  in.BoletoID,
			OrdenID:   in.OrdenID,
			EventoID:  in.EventoID,
			AsientoID: in.AsientoID,
			Fila:      in.Fila,
			Numero:    in.Numero,
			ZonaID:    in.ZonaID,
			QRPayload: in.QRPayload,
			EmitidoEn: millisToTime(in.EmitidoEn),
		}, nil

	case "ReservaExpirada":
		var in struct {
			ReservaID  string `json:"reservaId"`
			AsientoID  string `json:"asientoId"`
			EventoID   string `json:"eventoId"`
			ExpiradoEn int64  `json:"expiradoEn"`
		}
		if err := json.Unmarshal(rawJSON, &in); err != nil {
			return nil, err
		}
		return ReservaExpiradaAvro{
			ReservaID:  in.ReservaID,
			AsientoID:  in.AsientoID,
			EventoID:   in.EventoID,
			ExpiradoEn: millisToTime(in.ExpiradoEn),
		}, nil

	default:
		return nil, fmt.Errorf("eventType no soportado para Avro: %s", eventType)
	}
}
