package auth

import (
	"context"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"sync"
	"time"
)

// KeyProvider resolves RSA public keys by Key ID (kid) for JWT signature verification.
type KeyProvider interface {
	GetKey(ctx context.Context, kid string) (*rsa.PublicKey, error)
}

type jwksDocument struct {
	Keys []jwkKey `json:"keys"`
}

type jwkKey struct {
	Kty string `json:"kty"`
	Use string `json:"use"`
	Kid string `json:"kid"`
	Alg string `json:"alg"`
	N   string `json:"n"`
	E   string `json:"e"`
}

// JWKSProvider fetches and caches RSA public keys from a Keycloak JWKS endpoint.
type JWKSProvider struct {
	jwksURL    string
	httpClient *http.Client
	cacheTTL   time.Duration

	mu          sync.RWMutex
	keys        map[string]*rsa.PublicKey
	lastFetched time.Time
}

// NewJWKSProvider creates a JWKSProvider for the given Keycloak certs URL.
func NewJWKSProvider(jwksURL string, cacheTTL time.Duration) *JWKSProvider {
	if cacheTTL <= 0 {
		cacheTTL = 5 * time.Minute
	}
	return &JWKSProvider{
		jwksURL: jwksURL,
		httpClient: &http.Client{
			Timeout: 5 * time.Second,
		},
		cacheTTL: cacheTTL,
		keys:     make(map[string]*rsa.PublicKey),
	}
}

// GetKey returns the RSA public key matching kid, refreshing the JWKS cache when
// expired or when an unseen kid is requested.
func (p *JWKSProvider) GetKey(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	if kid == "" {
		return nil, errors.New("jwt header missing kid")
	}

	p.mu.RLock()
	key, found := p.keys[kid]
	fresh := time.Since(p.lastFetched) < p.cacheTTL
	p.mu.RUnlock()

	if found && fresh {
		return key, nil
	}

	if err := p.refresh(ctx); err != nil {
		// Fall back to cached key if available when Keycloak is temporarily unreachable.
		if found {
			return key, nil
		}
		return nil, err
	}

	p.mu.RLock()
	key, found = p.keys[kid]
	p.mu.RUnlock()
	if !found {
		return nil, fmt.Errorf("signing key %q not found in JWKS", kid)
	}
	return key, nil
}

func (p *JWKSProvider) refresh(ctx context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	// Avoid redundant fetches if another goroutine refreshed within the last 5 seconds.
	if time.Since(p.lastFetched) < 5*time.Second && len(p.keys) > 0 {
		return nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.jwksURL, nil)
	if err != nil {
		return fmt.Errorf("build JWKS request: %w", err)
	}

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("fetch JWKS from %s: %w", p.jwksURL, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("JWKS endpoint returned status %d", resp.StatusCode)
	}

	var doc jwksDocument
	if err := json.NewDecoder(resp.Body).Decode(&doc); err != nil {
		return fmt.Errorf("decode JWKS response: %w", err)
	}

	parsed := make(map[string]*rsa.PublicKey, len(doc.Keys))
	for _, k := range doc.Keys {
		if k.Kty != "RSA" || k.Kid == "" || k.N == "" || k.E == "" {
			continue
		}
		pub, err := parseRSAPublicKey(k.N, k.E)
		if err != nil {
			continue
		}
		parsed[k.Kid] = pub
	}

	if len(parsed) == 0 {
		return errors.New("no valid RSA keys found in JWKS")
	}

	p.keys = parsed
	p.lastFetched = time.Now()
	return nil
}

func parseRSAPublicKey(nB64, eB64 string) (*rsa.PublicKey, error) {
	nBytes, err := base64.RawURLEncoding.DecodeString(nB64)
	if err != nil {
		return nil, err
	}
	eBytes, err := base64.RawURLEncoding.DecodeString(eB64)
	if err != nil {
		return nil, err
	}

	n := new(big.Int).SetBytes(nBytes)
	e := 0
	for _, b := range eBytes {
		e = e<<8 + int(b)
	}
	if e == 0 {
		return nil, errors.New("invalid RSA exponent")
	}

	return &rsa.PublicKey{N: n, E: e}, nil
}
