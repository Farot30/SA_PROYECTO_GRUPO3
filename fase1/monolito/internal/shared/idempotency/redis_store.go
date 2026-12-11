package idempotency

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// Store garantiza que un event_id sea procesado una única vez.
type Store interface {
	// CheckAndMark retorna true si el evento ya había sido procesado previamente.
	// Si no existía, lo marca como procesado con el TTL indicado y retorna false.
	CheckAndMark(ctx context.Context, eventID string, ttl time.Duration) (alreadyProcessed bool, err error)
	// Release elimina la marca de idempotencia cuando falla el procesamiento para permitir reintentos.
	Release(ctx context.Context, eventID string) error
}

// RedisStore implementa Store usando SET NX en Redis.
type RedisStore struct {
	client *redis.Client
	prefix string
}

// NewRedisStore crea un almacén de idempotencia respaldado por Redis.
func NewRedisStore(client *redis.Client, prefix string) *RedisStore {
	if prefix == "" {
		prefix = "idempotency"
	}
	return &RedisStore{client: client, prefix: prefix}
}

// CheckAndMark usa SET NX EX para detectar y registrar eventos duplicados de forma atómica.
func (s *RedisStore) CheckAndMark(ctx context.Context, eventID string, ttl time.Duration) (bool, error) {
	if eventID == "" {
		return false, fmt.Errorf("eventID vacío para idempotencia")
	}
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	key := fmt.Sprintf("%s:%s", s.prefix, eventID)
	acquired, err := s.client.SetNX(ctx, key, "1", ttl).Result()
	if err != nil {
		return false, err
	}
	// Si acquired == false, la llave ya existía -> evento duplicado.
	return !acquired, nil
}

// Release elimina la llave de idempotencia para permitir reintentos si falló la persistencia.
func (s *RedisStore) Release(ctx context.Context, eventID string) error {
	if eventID == "" {
		return nil
	}
	key := fmt.Sprintf("%s:%s", s.prefix, eventID)
	return s.client.Del(ctx, key).Err()
}
