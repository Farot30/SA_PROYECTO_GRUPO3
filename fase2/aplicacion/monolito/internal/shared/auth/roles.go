package auth

import (
	"context"

	"github.com/golang-jwt/jwt/v5"
)

const (
	// RoleComprador represents a ticket buyer in Keycloak.
	RoleComprador = "comprador"
	// RoleOrganizadorStaff represents event organizer staff in Keycloak.
	RoleOrganizadorStaff = "organizador-staff"
	// RoleAdministrador represents a system administrator in Keycloak.
	RoleAdministrador = "administrador"
)

type contextKey string

const claimsContextKey contextKey = "ticketera_auth_claims"

// ClientRoles holds client-specific roles from Keycloak's resource_access claim.
type ClientRoles struct {
	Roles []string `json:"roles"`
}

// RealmAccess holds realm-level roles from Keycloak's realm_access claim.
type RealmAccess struct {
	Roles []string `json:"roles"`
}

// Claims represents the validated Keycloak OIDC JWT claims.
type Claims struct {
	PreferredUsername string                 `json:"preferred_username"`
	Email             string                 `json:"email"`
	AuthorizedParty   string                 `json:"azp"`
	RealmAccess       RealmAccess            `json:"realm_access"`
	ResourceAccess    map[string]ClientRoles `json:"resource_access"`
	Roles             []string               `json:"-"`
	jwt.RegisteredClaims
}

// HasAnyRole reports whether the claims include at least one of the given roles.
func (c *Claims) HasAnyRole(allowed ...string) bool {
	if c == nil || len(allowed) == 0 {
		return false
	}
	for _, role := range c.Roles {
		for _, target := range allowed {
			if role == target {
				return true
			}
		}
	}
	return false
}

// WithClaims stores validated JWT claims in the context.
func WithClaims(ctx context.Context, claims *Claims) context.Context {
	return context.WithValue(ctx, claimsContextKey, claims)
}

// ClaimsFromContext retrieves validated JWT claims from the context.
func ClaimsFromContext(ctx context.Context) (*Claims, bool) {
	claims, ok := ctx.Value(claimsContextKey).(*Claims)
	return claims, ok && claims != nil
}

// DefaultPublicMethods returns gRPC methods that do not require authentication
// (such as the standard gRPC health check used by Docker/grpc_health_probe).
func DefaultPublicMethods() map[string]bool {
	return map[string]bool{
		"/grpc.health.v1.Health/Check": true,
		"/grpc.health.v1.Health/Watch": true,
	}
}

// DefaultMethodRoles returns the default RBAC mapping for Ticketera gRPC methods.
// Keys can be full gRPC method paths (e.g. "/ticketera.v1.OrdenesService/CrearOrden")
// or short method names (e.g. "CrearOrden").
func DefaultMethodRoles() map[string][]string {
	allRoles := []string{RoleComprador, RoleOrganizadorStaff, RoleAdministrador}
	return map[string][]string{
		"ListarEventos":         allRoles,
		"ObtenerDisponibilidad": allRoles,
		"ReservarAsiento":       {RoleComprador, RoleAdministrador},
		"CrearOrden":            {RoleComprador, RoleAdministrador},
		"ConsultarOrden":        allRoles,
		"ValidarBoleto":         {RoleOrganizadorStaff, RoleAdministrador},
	}
}
