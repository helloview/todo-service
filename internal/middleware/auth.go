package middleware

import (
	"context"
	"net/http"
	"strings"

	"github.com/rs/zerolog"

	"todo-service/internal/auth"
)

type AuthContext struct {
	UserID       string
	Roles        []string
	Scopes       []string
	TokenVersion int
}

func RequireAuth(tokens *auth.TokenManager, logger zerolog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			header := r.Header.Get("Authorization")
			if !strings.HasPrefix(header, "Bearer ") {
				http.Error(w, "missing bearer token", http.StatusUnauthorized)
				return
			}

			accessToken := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
			parsed, err := tokens.ParseAccessToken(accessToken)
			if err != nil {
				logger.Warn().Err(err).Str("request_id", RequestIDFromContext(r.Context())).Msg("invalid access token")
				http.Error(w, "invalid access token", http.StatusUnauthorized)
				return
			}

			authCtx := AuthContext{
				UserID:       parsed.UserID,
				Roles:        parsed.Roles,
				Scopes:       parsed.Scopes,
				TokenVersion: parsed.TokenVersion,
			}

			ctx := context.WithValue(r.Context(), authTokenKey, authCtx)
			ctx = context.WithValue(ctx, authUserIDKey, parsed.UserID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func RequireScope(scope string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authCtx, ok := AuthContextFromContext(r.Context())
			if !ok {
				http.Error(w, "missing auth context", http.StatusUnauthorized)
				return
			}

			for _, item := range authCtx.Scopes {
				if item == scope {
					next.ServeHTTP(w, r)
					return
				}
			}

			http.Error(w, "forbidden", http.StatusForbidden)
		})
	}
}

func AuthContextFromContext(ctx context.Context) (AuthContext, bool) {
	value, ok := ctx.Value(authTokenKey).(AuthContext)
	return value, ok
}

func UserIDFromContext(ctx context.Context) (string, bool) {
	value, ok := ctx.Value(authUserIDKey).(string)
	return value, ok
}
