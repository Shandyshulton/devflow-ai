package middleware

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/devflow-ai/backend/internal/models"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

const ContextUserIDKey = "userID"

// JWTClaims represents custom claims embedded in DevFlow AI access tokens.
type JWTClaims struct {
	UserID uint   `json:"user_id"`
	Email  string `json:"email"`
	Role   string `json:"role"`
	jwt.RegisteredClaims
}

// GenerateJWT creates a signed HS256 JWT token for the authenticated user.
func GenerateJWT(user models.User, secret string, expiryHours int) (string, error) {
	now := time.Now().UTC()
	claims := JWTClaims{
		UserID: user.ID,
		Email:  user.Email,
		Role:   user.Role,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   user.Email,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Duration(expiryHours) * time.Hour)),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(secret))
}

// AuthMiddleware validates the Bearer JWT token and injects userID into the Gin context.
func AuthMiddleware(secret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := strings.TrimSpace(c.GetHeader("Authorization"))
		if authHeader == "" || !strings.HasPrefix(strings.ToLower(authHeader), "bearer ") {
			RespondError(c, http.StatusUnauthorized, "Unauthorized", "Missing or malformed Authorization Bearer token")
			c.Abort()
			return
		}

		tokenStr := strings.TrimSpace(authHeader[7:])
		if tokenStr == "" {
			RespondError(c, http.StatusUnauthorized, "Unauthorized", "Empty Bearer token")
			c.Abort()
			return
		}

		var claims JWTClaims
		token, err := jwt.ParseWithClaims(tokenStr, &claims, func(t *jwt.Token) (interface{}, error) {
			if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, errors.New("unexpected token signing method")
			}
			return []byte(secret), nil
		})

		if err != nil || !token.Valid || claims.UserID == 0 {
			RespondError(c, http.StatusUnauthorized, "Unauthorized", "Invalid or expired access token")
			c.Abort()
			return
		}

		c.Set(ContextUserIDKey, claims.UserID)
		c.Next()
	}
}
