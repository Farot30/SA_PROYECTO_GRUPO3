package trazas

import (
	"context"
	"os"
	"strings"
	"time"

	"github.com/segmentio/kafka-go"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
	"go.opentelemetry.io/otel/trace"
)

type portadorCabecerasKafka struct {
	cabeceras *[]kafka.Header
}

func (p portadorCabecerasKafka) Get(clave string) string {
	for _, cab := range *p.cabeceras {
		if strings.EqualFold(cab.Key, clave) {
			return string(cab.Value)
		}
	}
	return ""
}

func (p portadorCabecerasKafka) Set(clave, valor string) {
	for indice, cab := range *p.cabeceras {
		if strings.EqualFold(cab.Key, clave) {
			(*p.cabeceras)[indice].Value = []byte(valor)
			return
		}
	}
	*p.cabeceras = append(*p.cabeceras, kafka.Header{
		Key:   clave,
		Value: []byte(valor),
	})
}

func (p portadorCabecerasKafka) Keys() []string {
	claves := make([]string, 0, len(*p.cabeceras))
	for _, cab := range *p.cabeceras {
		claves = append(claves, cab.Key)
	}
	return claves
}

// IniciarProveedorTrazas configura OpenTelemetry con OTLP o modo sin efecto si falta endpoint.
func IniciarProveedorTrazas(ctx context.Context, nombreServicio string) (func(context.Context) error, error) {
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))

	endpoint := strings.TrimSpace(os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"))
	if endpoint == "" {
		return func(context.Context) error { return nil }, nil
	}

	endpointLimpio := strings.TrimPrefix(strings.TrimPrefix(endpoint, "http://"), "https://")
	exportador, err := otlptracegrpc.New(
		ctx,
		otlptracegrpc.WithEndpoint(endpointLimpio),
		otlptracegrpc.WithInsecure(),
	)
	if err != nil {
		return nil, err
	}

	recurso, err := resource.New(
		ctx,
		resource.WithAttributes(semconv.ServiceName(nombreServicio)),
	)
	if err != nil {
		return nil, err
	}

	proveedor := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exportador, sdktrace.WithBatchTimeout(2*time.Second)),
		sdktrace.WithResource(recurso),
	)
	otel.SetTracerProvider(proveedor)

	return proveedor.Shutdown, nil
}

func InyectarEnCabecerasKafka(ctx context.Context, cabeceras *[]kafka.Header) {
	otel.GetTextMapPropagator().Inject(ctx, portadorCabecerasKafka{cabeceras: cabeceras})
}

func ExtraerDeCabecerasKafka(ctx context.Context, cabeceras []kafka.Header) context.Context {
	copia := append([]kafka.Header(nil), cabeceras...)
	return otel.GetTextMapPropagator().Extract(ctx, portadorCabecerasKafka{cabeceras: &copia})
}

func ObtenerTraceID(ctx context.Context) string {
	spanCtx := trace.SpanContextFromContext(ctx)
	if !spanCtx.HasTraceID() {
		return ""
	}
	return spanCtx.TraceID().String()
}
