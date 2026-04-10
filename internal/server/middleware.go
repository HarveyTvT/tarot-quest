package server

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/harveytvt/tarot-quest/internal/auth"
)

// JWTMiddleware parses the Authorization header. If no token is present,
// it creates an anonymous UserContext (with X-Anon-Session if provided).
// If a token is present but invalid, it returns 401.
func JWTMiddleware(jwtMgr *auth.JWTManager) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")

		if header == "" {
			// Anonymous access.
			uc := &auth.UserContext{
				IsAnonymous:   true,
				AnonSessionID: c.GetHeader("X-Anon-Session"),
			}
			c.Request = c.Request.WithContext(auth.NewContext(c.Request.Context(), uc))
			c.Next()
			return
		}

		token := strings.TrimPrefix(header, "Bearer ")
		if token == header {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid authorization header"})
			return
		}

		claims, err := jwtMgr.ParseAccessToken(token)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired token"})
			return
		}

		uc := &auth.UserContext{
			UserID: claims.UserID,
			Role:   claims.Role,
			Tier:   claims.Tier,
		}
		c.Request = c.Request.WithContext(auth.NewContext(c.Request.Context(), uc))
		c.Next()
	}
}

// RequireAuth aborts with 401 if the user is anonymous.
func RequireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		uc := auth.FromContext(c.Request.Context())
		if uc == nil || uc.IsAnonymous {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
			return
		}
		c.Next()
	}
}

// RequireRole aborts with 403 if the user's role does not match.
func RequireRole(role string) gin.HandlerFunc {
	return func(c *gin.Context) {
		uc := auth.FromContext(c.Request.Context())
		if uc == nil || uc.Role != role {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "forbidden"})
			return
		}
		c.Next()
	}
}
