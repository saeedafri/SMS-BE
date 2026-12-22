package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/saeedafri/sms-be/internal/domain/auth"
	"github.com/saeedafri/sms-be/internal/store"

	gen "github.com/saeedafri/sms-be/internal/gen/api"
)

type identityKey struct{}

// environmentKey carries the API key's environment, which decides its throttle.
type environmentKey struct{}

// keyEnvironment reports which environment the calling API key belongs to.
// Empty for a dashboard session.
func keyEnvironment(ctx context.Context) string {
	environment, _ := ctx.Value(environmentKey{}).(string)
	return environment
}

// scopesKey carries an API key's scopes. Absent for a dashboard session, which
// is authorised by role instead.
type scopesKey struct{}

// isAPIKey tells a minted key from a session token by its prefix, which
// store.generateSecret writes: sk_live_… or sk_test_….
func isAPIKey(token string) bool {
	return strings.HasPrefix(token, "sk_live_") || strings.HasPrefix(token, "sk_test_")
}

// scopesFrom returns the scopes of the API key that authenticated this request,
// and whether the caller is a key at all. A dashboard session returns false, and
// callers must decide for themselves whether a session may do the thing — a
// session is not "a key with every scope".
func scopesFrom(ctx context.Context) ([]string, bool) {
	scopes, ok := ctx.Value(scopesKey{}).([]string)
	return scopes, ok
}

// authenticate resolves a bearer token to an Identity and puts it in the
// request context. It is deliberately permissive: an absent or bad token is
// simply no identity, because /v1/auth/login and friends must stay reachable.
// Handlers that require a caller ask for one with requireIdentity, so the
// authorisation decision sits with the operation rather than the router.
func (s *Server) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := bearerToken(r)
		if !ok || s.DB == nil {
			next.ServeHTTP(w, r)
			return
		}
		hash := auth.HashToken(token)

		// Operator sessions are resolved from their OWN table, and only for
		// /v1/operator paths. Two separate checks rather than one combined
		// lookup, because a tenant token must never satisfy an operator route
		// and an operator token must never scope a tenant query — the moment
		// those share a code path, one missing branch becomes a cross-tenant
		// leak.
		if strings.HasPrefix(r.URL.Path, "/v1/operator") {
			operator, operatorErr := store.ResolveOperatorSession(r.Context(), s.DB, hash)
			if operatorErr == nil {
				noteCaller(r.Context(), "operator", "", "", operator.Email)
				ctx := context.WithValue(r.Context(), operatorKey{}, operator)
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}
			// Falls through deliberately: /v1/operator/login is under this
			// prefix and must stay reachable without a session.
			next.ServeHTTP(w, r)
			return
		}

		// An API key, not a session token.
		//
		// Keys were mintable from the moment the dashboard shipped and
		// authenticated nothing: store.ResolveAPIKey had no callers at all, so
		// every sk_live_ key a customer pasted into their code was decoration.
		// Then they authenticated on the send endpoint and nowhere else, which
		// made the programmatic API send-only: an integration could spend the
		// wallet and could not ask what happened to any of it.
		//
		// Now a key is a credential on the routes in keyRoutes, and on nothing
		// else. Which scope each needs is decided there rather than here, and
		// the check happens BEFORE the handler runs, so a key that lacks it
		// never reaches code that assumes a caller is allowed to be there.
		if isAPIKey(token) {
			scope, accepted := keyRouteScope(r)
			if !accepted {
				// Not a key route. No identity is attached, so the handler
				// answers 401 exactly as it does for a missing token — a key is
				// simply not a credential here, and the request is counted
				// against its address like any other unauthenticated one.
				s.countRejectedKey(r)
				next.ServeHTTP(w, r)
				return
			}
			keyIdentity, scopes, environment, keyErr := store.CachedAPIKey(
				r.Context(), s.DB, s.Hot, token)
			if keyErr != nil && !errors.Is(keyErr, store.ErrNotFound) {
				// The key could not be checked, which is not the same as a
				// wrong key. During a Postgres restart on 22 Dec 2026 this
				// answered 401 to 912 valid sends, telling integrations their
				// key was bad instead of asking them to retry.
				credentialsUnavailable(w, r, s.Logger, keyErr)
				return
			}
			if keyErr != nil {
				s.countRejectedKey(r)
				next.ServeHTTP(w, r)
				return
			}
			// scopeCheckedByHandler is the send path, where the scope depends
			// on the sender's channel and only a database read can tell which.
			if scope != scopeCheckedByHandler && !oneOf(scope, scopes) {
				forbiddenScope(w, scope)
				return
			}
			// The tenant's IP allowlist for this key's environment. Saved and
			// shown on the developer screen and, until this, never consulted:
			// a key leaked from a customer's server worked from anywhere.
			// Unreadable counts as refused, never as allowed.
			allowed, err := s.keyNetworkAllowed(r.Context(), keyIdentity, environment, clientIP(r))
			if err != nil {
				// Unreadable still refuses (never allows), but as "retry", not
				// as a verdict on the caller's address.
				credentialsUnavailable(w, r, s.Logger, err)
				return
			}
			if !allowed {
				writeError(w, http.StatusForbidden, codeForbidden,
					"This API key cannot be used from this IP address. "+
						"Add it to the IP allowlist for this environment.")
				return
			}
			noteCaller(r.Context(), "api_key", keyIdentity.TenantID.String(), "", "")
			ctx := context.WithValue(r.Context(), identityKey{}, keyIdentity)
			ctx = context.WithValue(ctx, scopesKey{}, scopes)
			ctx = context.WithValue(ctx, environmentKey{}, environment)
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}

		identity, err := store.ResolveSession(r.Context(), s.DB, hash)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			credentialsUnavailable(w, r, s.Logger, err)
			return
		}
		if err != nil {
			next.ServeHTTP(w, r)
			return
		}
		identity, err = store.LoadIdentityDetail(r.Context(), s.DB, identity)
		if err != nil {
			next.ServeHTTP(w, r)
			return
		}
		if identity.Impersonated() {
			// Owner-level whatever the owner's own role, per the contract.
			identity.Role = "owner"
			noteCaller(r.Context(), "impersonation", identity.TenantID.String(),
				identity.UserID.String(), identity.ImpersonatorEmail)
			ctx := context.WithValue(r.Context(), identityKey{}, identity)
			s.serveImpersonated(w, r.WithContext(ctx), next, identity)
			return
		}
		noteCaller(r.Context(), "session", identity.TenantID.String(), identity.UserID.String(), "")
		ctx := context.WithValue(r.Context(), identityKey{}, identity)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func bearerToken(r *http.Request) (string, bool) {
	header := r.Header.Get("Authorization")
	const prefix = "Bearer "
	if len(header) <= len(prefix) || !strings.EqualFold(header[:len(prefix)], prefix) {
		return "", false
	}
	token := strings.TrimSpace(header[len(prefix):])
	return token, token != ""
}

// identityFrom returns the caller resolved by the authenticate middleware.
func identityFrom(ctx context.Context) (store.Identity, bool) {
	identity, ok := ctx.Value(identityKey{}).(store.Identity)
	return identity, ok
}

// errUnauthenticated and errForbidden are sentinel errors handlers return when
// they cannot produce their operation's typed error response. Operations whose
// contract lists 401/403 return the typed response directly instead.
var (
	errUnauthenticated = errors.New("unauthenticated")
	errForbidden       = errors.New("forbidden")
	// errInvalidFilter covers a bad enum on an operation whose contract
	// declares only a 200. Returning 200 with unfiltered results instead would
	// answer a different question than the one asked.
	errInvalidFilter = errors.New("invalid filter value")
)

// canManageSettings reports whether a role may change account, billing,
// compliance or developer settings. The frontend's middleware gates the same
// areas on GET /v1/me's role, so these 403s have to be real — the UI trusts
// them to decide whether a page even executes.
func canManageSettings(role string) bool {
	return role == "owner" || role == "admin"
}

func errorBody(code, message string) gen.Error {
	var body gen.Error
	body.Error.Code = code
	body.Error.Message = message
	return body
}

const (
	codeUnauthenticated = "unauthenticated"
	codeForbidden       = "forbidden"
	codeValidation      = "validation_failed"
	codeConflict        = "conflict"
	codeNotFound        = "not_found"
)

// credentialsUnavailable answers a request whose credential could not be
// checked because the database did not answer: 503 with Retry-After, so a
// client retries instead of concluding its key or session is invalid. The
// request is refused either way; only the reason differs.
func credentialsUnavailable(w http.ResponseWriter, r *http.Request, logger *slog.Logger, err error) {
	if logger != nil {
		logger.Warn("credential check unavailable", "path", r.URL.Path, "error", err)
	}
	w.Header().Set("Retry-After", "1")
	writeError(w, http.StatusServiceUnavailable, "unavailable",
		"The service cannot check credentials right now. Retry shortly.")
}
