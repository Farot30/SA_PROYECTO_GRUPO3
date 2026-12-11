package messaging

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/hamba/avro/v2"
)

type cachedSubject struct {
	id     int32
	schema avro.Schema
}

// SchemaRegistryClient consulta y cachea esquemas Avro desde Confluent Schema Registry.
type SchemaRegistryClient struct {
	baseURL    string
	httpClient *http.Client

	mu        sync.RWMutex
	bySubject map[string]cachedSubject
	byID      map[int32]avro.Schema
}

func NewSchemaRegistryClient(baseURL string) *SchemaRegistryClient {
	return &SchemaRegistryClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		httpClient: &http.Client{
			Timeout: 5 * time.Second,
		},
		bySubject: make(map[string]cachedSubject),
		byID:      make(map[int32]avro.Schema),
	}
}

// GetLatestSchema obtiene el ID y esquema Avro más reciente para un subject (ej. "OrdenCreada-value").
func (c *SchemaRegistryClient) GetLatestSchema(ctx context.Context, subject string) (int32, avro.Schema, error) {
	c.mu.RLock()
	if entry, ok := c.bySubject[subject]; ok {
		c.mu.RUnlock()
		return entry.id, entry.schema, nil
	}
	c.mu.RUnlock()

	url := fmt.Sprintf("%s/subjects/%s/versions/latest", c.baseURL, subject)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, nil, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return 0, nil, fmt.Errorf("schema registry GET %s status %d: %s", url, resp.StatusCode, string(body))
	}

	var parsed struct {
		ID     int32  `json:"id"`
		Schema string `json:"schema"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return 0, nil, err
	}

	schema, err := avro.Parse(parsed.Schema)
	if err != nil {
		return 0, nil, fmt.Errorf("error parseando schema de subject %s: %w", subject, err)
	}

	c.mu.Lock()
	c.bySubject[subject] = cachedSubject{id: parsed.ID, schema: schema}
	c.byID[parsed.ID] = schema
	c.mu.Unlock()

	return parsed.ID, schema, nil
}

// GetSchemaByID obtiene el esquema Avro correspondiente a un schema ID del wire format.
func (c *SchemaRegistryClient) GetSchemaByID(ctx context.Context, id int32) (avro.Schema, error) {
	c.mu.RLock()
	if schema, ok := c.byID[id]; ok {
		c.mu.RUnlock()
		return schema, nil
	}
	c.mu.RUnlock()

	url := fmt.Sprintf("%s/schemas/ids/%d", c.baseURL, id)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("schema registry GET %s status %d: %s", url, resp.StatusCode, string(body))
	}

	var parsed struct {
		Schema string `json:"schema"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}

	schema, err := avro.Parse(parsed.Schema)
	if err != nil {
		return nil, fmt.Errorf("error parseando schema id %d: %w", id, err)
	}

	c.mu.Lock()
	c.byID[id] = schema
	c.mu.Unlock()

	return schema, nil
}
