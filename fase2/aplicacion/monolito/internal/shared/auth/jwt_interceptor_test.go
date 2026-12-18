package auth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func generateTestKeyAndJWKS(t *testing.T, kid string) (*rsa.PrivateKey, *httptest.Server) {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate RSA key: %v", err)
	}

	nB64 := base64.RawURLEncoding.EncodeToString(priv.PublicKey.N.Bytes())
	eBytes := big.NewInt(int64(priv.PublicKey.E)).Bytes()
	eB64 := base64.RawURLEncoding.EncodeToString(eBytes)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(jwksDocument{
			Keys: []jwkKey{{
				Kty: "RSA",
				Use: "sig",
				Kid: kid,
				Alg: "RS256",
				N:   nB64,
				E:   eB64,
			}},
		})
	}))
	t.Cleanup(srv.Close)
	return priv, srv
}

func signTestToken(t *testing.T, priv *rsa.PrivateKey, kid, issuer, azp string, roles []string, exp time.Time) string {
	t.Helper()
	claims := &Claims{
		PreferredUsername: "usuario-prueba",
		AuthorizedParty:   azp,
		RealmAccess:       RealmAccess{Roles: roles},
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   "user-123",
			Issuer:    issuer,
			ExpiresAt: jwt.NewNumericDate(exp),
			IssuedAt:  jwt.NewNumericDate(time.Now().Add(-time.Minute)),
		},
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	tok.Header["kid"] = kid
	signed, err := tok.SignedString(priv)
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}
	return signed
}

func newTestInterceptor(t *testing.T, jwksURL string) *Interceptor {
	t.Helper()
	provider := NewJWKSProvider(jwksURL, time.Minute)
	interceptor, err := NewInterceptor(Config{
		AllowedIssuers: []string{"http://localhost:8080/realms/ticketera"},
		ClientID:       "ticketera-grpc",
		Logger:         slog.New(slog.NewJSONHandler(io.Discard, nil)),
	}, provider)
	if err != nil {
		t.Fatalf("new interceptor: %v", err)
	}
	return interceptor
}

func TestUnaryInterceptor(t *testing.T) {
	const kid = "test-kid-1"
	const issuer = "http://localhost:8080/realms/ticketera"
	priv, srv := generateTestKeyAndJWKS(t, kid)
	interceptor := newTestInterceptor(t, srv.URL)
	unary := interceptor.Unary()

	okHandler := func(ctx context.Context, req any) (any, error) {
		claims, ok := ClaimsFromContext(ctx)
		if !ok {
			return "public", nil
		}
		return claims.Roles, nil
	}

	t.Run("public health check bypasses auth", func(t *testing.T) {
		resp, err := unary(context.Background(), nil, &grpc.UnaryServerInfo{
			FullMethod: "/grpc.health.v1.Health/Check",
		}, okHandler)
		if err != nil {
			t.Fatalf("expected nil error, got %v", err)
		}
		if resp != "public" {
			t.Fatalf("expected public response, got %v", resp)
		}
	})

	t.Run("missing authorization metadata returns Unauthenticated", func(t *testing.T) {
		_, err := unary(context.Background(), nil, &grpc.UnaryServerInfo{
			FullMethod: "/ticketera.v1.OrdenesService/CrearOrden",
		}, okHandler)
		if status.Code(err) != codes.Unauthenticated {
			t.Fatalf("expected Unauthenticated, got %v", err)
		}
	})

	t.Run("expired token returns Unauthenticated", func(t *testing.T) {
		tok := signTestToken(t, priv, kid, issuer, "ticketera-grpc", []string{RoleComprador}, time.Now().Add(-time.Minute))
		ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs("authorization", "Bearer "+tok))
		_, err := unary(ctx, nil, &grpc.UnaryServerInfo{
			FullMethod: "/ticketera.v1.OrdenesService/CrearOrden",
		}, okHandler)
		if status.Code(err) != codes.Unauthenticated {
			t.Fatalf("expected Unauthenticated, got %v", err)
		}
	})

	t.Run("wrong issuer returns Unauthenticated", func(t *testing.T) {
		tok := signTestToken(t, priv, kid, "http://evil.local/realms/other", "ticketera-grpc", []string{RoleComprador}, time.Now().Add(time.Hour))
		ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs("authorization", "Bearer "+tok))
		_, err := unary(ctx, nil, &grpc.UnaryServerInfo{
			FullMethod: "/ticketera.v1.OrdenesService/CrearOrden",
		}, okHandler)
		if status.Code(err) != codes.Unauthenticated {
			t.Fatalf("expected Unauthenticated, got %v", err)
		}
	})

	t.Run("organizador-staff cannot call CrearOrden (PermissionDenied)", func(t *testing.T) {
		tok := signTestToken(t, priv, kid, issuer, "ticketera-grpc", []string{RoleOrganizadorStaff}, time.Now().Add(time.Hour))
		ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs("authorization", "Bearer "+tok))
		_, err := unary(ctx, nil, &grpc.UnaryServerInfo{
			FullMethod: "/ticketera.v1.OrdenesService/CrearOrden",
		}, okHandler)
		if status.Code(err) != codes.PermissionDenied {
			t.Fatalf("expected PermissionDenied, got %v", err)
		}
	})

	t.Run("comprador can call CrearOrden and claims are in context", func(t *testing.T) {
		tok := signTestToken(t, priv, kid, issuer, "ticketera-grpc", []string{RoleComprador}, time.Now().Add(time.Hour))
		ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs("authorization", "Bearer "+tok))
		resp, err := unary(ctx, nil, &grpc.UnaryServerInfo{
			FullMethod: "/ticketera.v1.OrdenesService/CrearOrden",
		}, okHandler)
		if err != nil {
			t.Fatalf("expected nil error, got %v", err)
		}
		roles, ok := resp.([]string)
		if !ok || len(roles) != 1 || roles[0] != RoleComprador {
			t.Fatalf("unexpected roles in context: %v", resp)
		}
	})

	t.Run("administrador can call ReservarAsiento", func(t *testing.T) {
		tok := signTestToken(t, priv, kid, issuer, "ticketera-grpc", []string{RoleAdministrador}, time.Now().Add(time.Hour))
		ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs("authorization", "Bearer "+tok))
		_, err := unary(ctx, nil, &grpc.UnaryServerInfo{
			FullMethod: "/ticketera.v1.InventarioService/ReservarAsiento",
		}, okHandler)
		if err != nil {
			t.Fatalf("expected nil error, got %v", err)
		}
	})
}
