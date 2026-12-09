package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/golang-jwt/jwt/v5"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// Config configures Keycloak JWT validation and RBAC authorization for gRPC.
type Config struct {
	AllowedIssuers []string
	ClientID       string
	PublicMethods  map[string]bool
	MethodRoles    map[string][]string
	Logger         *slog.Logger
}

// Interceptor validates Keycloak JWTs and enforces role-based access control on gRPC calls.
type Interceptor struct {
	cfg      Config
	provider KeyProvider
	logger   *slog.Logger
}

// NewInterceptor builds a gRPC auth interceptor using the provided Config and KeyProvider.
func NewInterceptor(cfg Config, provider KeyProvider) (*Interceptor, error) {
	if provider == nil {
		return nil, errors.New("key provider is required")
	}
	if cfg.PublicMethods == nil {
		cfg.PublicMethods = DefaultPublicMethods()
	}
	if cfg.MethodRoles == nil {
		cfg.MethodRoles = DefaultMethodRoles()
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &Interceptor{
		cfg:      cfg,
		provider: provider,
		logger:   logger,
	}, nil
}

// Unary returns a gRPC UnaryServerInterceptor that authenticates and authorizes requests.
func (i *Interceptor) Unary() grpc.UnaryServerInterceptor {
	return func(
		ctx context.Context,
		req any,
		info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (any, error) {
		newCtx, err := i.authorize(ctx, info.FullMethod)
		if err != nil {
			return nil, err
		}
		return handler(newCtx, req)
	}
}

// Stream returns a gRPC StreamServerInterceptor that authenticates and authorizes streams.
func (i *Interceptor) Stream() grpc.StreamServerInterceptor {
	return func(
		srv any,
		ss grpc.ServerStream,
		info *grpc.StreamServerInfo,
		handler grpc.StreamHandler,
	) error {
		newCtx, err := i.authorize(ss.Context(), info.FullMethod)
		if err != nil {
			return err
		}
		return handler(srv, &wrappedServerStream{ServerStream: ss, ctx: newCtx})
	}
}

func (i *Interceptor) authorize(ctx context.Context, fullMethod string) (context.Context, error) {
	if i.cfg.PublicMethods[fullMethod] {
		return ctx, nil
	}

	tokenStr, err := extractBearerToken(ctx)
	if err != nil {
		i.logger.Warn("grpc authentication failed",
			slog.String("grpc_method", fullMethod),
			slog.String("reason", err.Error()),
		)
		return nil, status.Error(codes.Unauthenticated, err.Error())
	}

	claims, err := i.validateToken(ctx, tokenStr)
	if err != nil {
		i.logger.Warn("grpc token validation failed",
			slog.String("grpc_method", fullMethod),
			slog.String("reason", err.Error()),
		)
		return nil, status.Error(codes.Unauthenticated, "invalid or expired token")
	}

	if err := i.authorizeRoles(fullMethod, claims); err != nil {
		i.logger.Warn("grpc authorization denied",
			slog.String("grpc_method", fullMethod),
			slog.String("subject", claims.Subject),
			slog.String("username", claims.PreferredUsername),
			slog.Any("roles", claims.Roles),
		)
		return nil, status.Error(codes.PermissionDenied, err.Error())
	}

	return WithClaims(ctx, claims), nil
}

func (i *Interceptor) validateToken(ctx context.Context, tokenStr string) (*Claims, error) {
	claims := &Claims{}
	parser := jwt.NewParser(
		jwt.WithValidMethods([]string{"RS256", "RS384", "RS512"}),
		jwt.WithExpirationRequired(),
	)

	token, err := parser.ParseWithClaims(tokenStr, claims, func(t *jwt.Token) (any, error) {
		kid, _ := t.Header["kid"].(string)
		return i.provider.GetKey(ctx, kid)
	})
	if err != nil || !token.Valid {
		return nil, fmt.Errorf("token parse/verify failed: %w", err)
	}

	if err := i.validateIssuer(claims.Issuer); err != nil {
		return nil, err
	}

	if err := i.validateClient(claims); err != nil {
		return nil, err
	}

	claims.Roles = collectRoles(claims, i.cfg.ClientID)
	return claims, nil
}

func (i *Interceptor) validateIssuer(iss string) error {
	if len(i.cfg.AllowedIssuers) == 0 {
		return nil
	}
	for _, allowed := range i.cfg.AllowedIssuers {
		if iss == allowed {
			return nil
		}
	}
	return fmt.Errorf("untrusted issuer %q", iss)
}

func (i *Interceptor) validateClient(claims *Claims) error {
	if i.cfg.ClientID == "" {
		return nil
	}
	if claims.AuthorizedParty == i.cfg.ClientID {
		return nil
	}
	for _, aud := range claims.Audience {
		if aud == i.cfg.ClientID {
			return nil
		}
	}
	return fmt.Errorf("token not issued for client %q", i.cfg.ClientID)
}

func (i *Interceptor) authorizeRoles(fullMethod string, claims *Claims) error {
	if required, ok := i.cfg.MethodRoles[fullMethod]; ok {
		if !claims.HasAnyRole(required...) {
			return fmt.Errorf("missing required role for %s", fullMethod)
		}
		return nil
	}

	shortMethod := shortMethodName(fullMethod)
	if required, ok := i.cfg.MethodRoles[shortMethod]; ok {
		if !claims.HasAnyRole(required...) {
			return fmt.Errorf("missing required role for %s", shortMethod)
		}
		return nil
	}

	// Default policy: require at least one recognized Ticketera domain role.
	if !claims.HasAnyRole(RoleComprador, RoleOrganizadorStaff, RoleAdministrador) {
		return errors.New("user has no recognized ticketera role")
	}
	return nil
}

func extractBearerToken(ctx context.Context) (string, error) {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return "", errors.New("missing gRPC metadata")
	}
	values := md.Get("authorization")
	if len(values) == 0 {
		return "", errors.New("missing authorization header")
	}

	raw := strings.TrimSpace(values[0])
	parts := strings.SplitN(raw, " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || strings.TrimSpace(parts[1]) == "" {
		return "", errors.New("authorization header must use Bearer scheme")
	}
	return strings.TrimSpace(parts[1]), nil
}

func collectRoles(claims *Claims, clientID string) []string {
	seen := make(map[string]struct{})
	var roles []string
	add := func(list []string) {
		for _, r := range list {
			if _, exists := seen[r]; !exists {
				seen[r] = struct{}{}
				roles = append(roles, r)
			}
		}
	}

	add(claims.RealmAccess.Roles)
	if clientID != "" {
		if cr, ok := claims.ResourceAccess[clientID]; ok {
			add(cr.Roles)
		}
	}
	return roles
}

func shortMethodName(fullMethod string) string {
	idx := strings.LastIndex(fullMethod, "/")
	if idx < 0 || idx+1 >= len(fullMethod) {
		return fullMethod
	}
	return fullMethod[idx+1:]
}

type wrappedServerStream struct {
	grpc.ServerStream
	ctx context.Context
}

func (w *wrappedServerStream) Context() context.Context {
	return w.ctx
}
