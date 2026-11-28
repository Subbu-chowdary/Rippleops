package authz

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type ctxKey int

const claimsKey ctxKey = 1

// Claims is the RippleOps session JWT payload.
type Claims struct {
	UserID   string `json:"uid"`
	OrgID    string `json:"oid"`
	StoreKey string `json:"sk,omitempty"` // Relate dir key (defaults to oid)
	Email    string `json:"email"`
	Role     string `json:"role"`
	jwt.RegisteredClaims
}

// IssueJWT creates a signed HS256 access token.
func IssueJWT(secret string, c Claims, ttl time.Duration) (string, error) {
	if secret == "" {
		return "", errors.New("JWT secret empty")
	}
	now := time.Now()
	c.RegisteredClaims = jwt.RegisteredClaims{
		Subject:   c.UserID,
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
		Issuer:    "rippleops",
	}
	t := jwt.NewWithClaims(jwt.SigningMethodHS256, c)
	return t.SignedString([]byte(secret))
}

// ParseJWT validates and returns claims.
func ParseJWT(secret, token string) (*Claims, error) {
	if secret == "" || token == "" {
		return nil, errors.New("missing token")
	}
	parsed, err := jwt.ParseWithClaims(token, &Claims{}, func(t *jwt.Token) (any, error) {
		if t.Method != jwt.SigningMethodHS256 {
			return nil, errors.New("unexpected signing method")
		}
		return []byte(secret), nil
	})
	if err != nil {
		return nil, err
	}
	c, ok := parsed.Claims.(*Claims)
	if !ok || !parsed.Valid {
		return nil, errors.New("invalid token")
	}
	return c, nil
}

// BearerToken extracts the raw JWT from Authorization: Bearer.
func BearerToken(r *http.Request) string {
	auth := r.Header.Get("Authorization")
	if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	return ""
}

// ClaimsFromContext returns JWT claims if present.
func ClaimsFromContext(ctx context.Context) (*Claims, bool) {
	c, ok := ctx.Value(claimsKey).(*Claims)
	return c, ok
}

// WithClaims stores claims on the context.
func WithClaims(ctx context.Context, c *Claims) context.Context {
	return context.WithValue(ctx, claimsKey, c)
}

// RequireUserJWT accepts a valid user JWT. API-key-only traffic is rejected
// unless allowAPIKey is true and the request presents a matching key.
func RequireUserJWT(jwtSecret, apiKey string, allowAPIKey bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if tok := BearerToken(r); tok != "" {
			c, err := ParseJWT(jwtSecret, tok)
			if err == nil {
				next.ServeHTTP(w, r.WithContext(WithClaims(r.Context(), c)))
				return
			}
		}
		if allowAPIKey && apiKey != "" && Equal(APIKeyFromRequest(r), apiKey) {
			next.ServeHTTP(w, r)
			return
		}
		http.Error(w, "unauthorized", http.StatusUnauthorized)
	})
}

// HasRole reports whether claims include one of the allowed roles.
func HasRole(c *Claims, roles ...string) bool {
	if c == nil {
		return false
	}
	for _, r := range roles {
		if c.Role == r {
			return true
		}
	}
	return false
}
