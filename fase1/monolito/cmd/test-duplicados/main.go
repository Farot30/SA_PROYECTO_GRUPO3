package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/shared/messaging"
	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/shared/outbox"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

func main() {
	veces := flag.Int("veces", 3, "Cantidad de veces que se inyectará el mismo evento en Kafka")
	flag.Parse()

	if *veces < 2 {
		fmt.Fprintln(os.Stderr, "El parámetro -veces debe ser al menos 2")
		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	kafkaBroker := getEnv("KAFKA_BROKERS", "localhost:29092")
	schemaURL := getEnv("SCHEMA_REGISTRY_URL", "http://localhost:8081")
	redisAddr := getEnv("REDIS_ADDR", "localhost:6379")
	redisPass := getEnv("REDIS_PASSWORD", "cambia_esta_clave_redis")
	pgDSN := buildPostgresDSN()

	registry := messaging.NewSchemaRegistryClient(schemaURL)
	codec := messaging.NewAvroCodec(registry)
	pub := messaging.NewKafkaPublisher([]string{kafkaBroker}, codec)
	defer pub.Close()

	rdb := redis.NewClient(&redis.Options{Addr: redisAddr, Password: redisPass})
	defer rdb.Close()
	if err := rdb.Ping(ctx).Err(); err != nil {
		fatalf("Error conectando a Redis: %v", err)
	}

	pool, err := pgxpool.New(ctx, pgDSN)
	if err != nil {
		fatalf("Error conectando a PostgreSQL: %v", err)
	}
	defer pool.Close()

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	eventID := "evt-dup-" + suffix
	ordenID := "ord-dup-" + suffix
	corrID := "corr-dup-" + suffix

	payload, err := json.Marshal(map[string]any{
		"ordenId":     ordenID,
		"reservaId":   "res-dup-" + suffix,
		"eventoId":    "evt-estadio-2026",
		"compradorId": "comprador-test-dup",
		"total":       1200.00,
		"metodoPago":  "TARJETA_CREDITO",
		"creadoEn":    time.Now().UnixMilli(),
	})
	if err != nil {
		fatalf("Error serializando payload JSON: %v", err)
	}

	msg := outbox.Message{
		ID:            eventID,
		AggregateType: "Orden",
		AggregateID:   ordenID,
		EventType:     "OrdenCreada",
		Topic:         "orden-creada",
		Payload:       payload,
		CorrelationID: corrID,
	}

	fmt.Printf("==> Inyectando %d eventos duplicados en tópico 'orden-creada'\n", *veces)
	fmt.Printf("    event_id: %s | orden_id: %s | correlation_id: %s\n", eventID, ordenID, corrID)

	for i := 1; i <= *veces; i++ {
		if err := pub.Publish(ctx, msg); err != nil {
			fatalf("Error publicando mensaje %d en Kafka: %v", i, err)
		}
		fmt.Printf("    [%d/%d] Mensaje publicado con x-event-id=%s\n", i, *veces, eventID)
	}

	// Esperar a que el consumidor del monolito procese el primer mensaje y descarte los duplicados.
	var count int
	deadline := time.Now().Add(12 * time.Second)
	for time.Now().Before(deadline) {
		if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM pagos.pagos WHERE orden_id = $1`, ordenID).Scan(&count); err != nil {
			fatalf("Error consultando pagos.pagos: %v", err)
		}
		if count > 0 {
			break
		}
		time.Sleep(300 * time.Millisecond)
	}
	// Espera breve adicional para dar tiempo a que lleguen y se procesen los duplicados.
	time.Sleep(2 * time.Second)
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM pagos.pagos WHERE orden_id = $1`, ordenID).Scan(&count); err != nil {
		fatalf("Error consultando pagos.pagos final: %v", err)
	}

	redisKey := "ticketera:evt:" + eventID
	exists, err := rdb.Exists(ctx, redisKey).Result()
	if err != nil {
		fatalf("Error consultando Redis: %v", err)
	}

	fmt.Println("\n==> Resultados de verificación:")
	fmt.Printf("    Llave Redis (%s): exists=%d\n", redisKey, exists)
	fmt.Printf("    Registros en pagos.pagos para orden_id=%s: %d\n", ordenID, count)

	if exists != 1 || count != 1 {
		fmt.Fprintf(os.Stderr, "\n[FALLO] Se esperaba exists=1 en Redis y count=1 en pagos.pagos (obtenido exists=%d, count=%d)\n", exists, count)
		os.Exit(1)
	}

	fmt.Println("\n[OK] Idempotencia verificada: los eventos duplicados fueron descartados por Redis.")
}

func buildPostgresDSN() string {
	if dsn := strings.TrimSpace(os.Getenv("DATABASE_URL")); dsn != "" {
		return dsn
	}
	host := getEnv("POSTGRES_HOST", "localhost")
	port := getEnv("POSTGRES_PORT", "5432")
	db := getEnv("POSTGRES_DB", "ticketera")
	user := getEnv("POSTGRES_USER", "ticketera_user")
	pass := getEnv("POSTGRES_PASSWORD", "cambia_esta_clave")
	return fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable", user, pass, host, port, db)
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}
