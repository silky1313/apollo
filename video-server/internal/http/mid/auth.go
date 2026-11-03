package mid

import (
	"crypto/subtle"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/silky1313/apollo/video-server/internal/http/apperr"
)

const (
	CookieName = "apollo_token"
	userIDKey  = "userID"
)

var (
	ErrInvalidToken      = errors.New("invalid token")
	ErrUnauthorized      = apperr.New(http.StatusUnauthorized, "auth.unauthorized")
	ErrAgentUnauthorized = apperr.New(http.StatusUnauthorized, "agent.unauthorized")
)

func Generate(secret string, ttl time.Duration, userID uint64) (string, error) {
	now := time.Now()
	claims := jwt.RegisteredClaims{
		Subject:   strconv.FormatUint(userID, 10),
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(secret))
}

func Parse(secret, token string) (uint64, error) {
	var claims jwt.RegisteredClaims
	_, err := jwt.ParseWithClaims(token, &claims, func(*jwt.Token) (any, error) {
		return []byte(secret), nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), jwt.WithExpirationRequired())
	if err != nil {
		return 0, ErrInvalidToken
	}
	id, err := strconv.ParseUint(claims.Subject, 10, 64)
	if err != nil || id == 0 {
		return 0, ErrInvalidToken
	}
	return id, nil
}

func SetCookie(c *gin.Context, token string, ttl time.Duration) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(CookieName, token, int(ttl.Seconds()), "/", "", false, true)
}

func ClearCookie(c *gin.Context) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(CookieName, "", -1, "/", "", false, true)
}

// RequireToken 拒绝没有有效 apollo_token 的请求，并把 user_id 放进上下文。
func RequireToken(secret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		token, err := c.Cookie(CookieName)
		if err != nil || token == "" {
			Fail(c, ErrUnauthorized)
			return
		}
		id, err := Parse(secret, token)
		if err != nil {
			Fail(c, ErrUnauthorized.Wrap(err))
			return
		}
		c.Set(userIDKey, id)
		c.Next()
	}
}

func UserID(c *gin.Context) uint64 {
	return c.GetUint64(userIDKey)
}

// RequireAgentToken 校验内部口令。空口令一律拒绝，避免未配置时 Bearer 空串对上空串。
func RequireAgentToken(token string) gin.HandlerFunc {
	return func(c *gin.Context) {
		got, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
		if !ok || !agentTokenOK(token, got) {
			Fail(c, ErrAgentUnauthorized)
			return
		}
		c.Next()
	}
}

func agentTokenOK(want, got string) bool {
	return want != "" && subtle.ConstantTimeCompare([]byte(want), []byte(got)) == 1
}
