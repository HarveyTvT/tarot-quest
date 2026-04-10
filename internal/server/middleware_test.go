package server_test

import (
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/harveytvt/tarot-quest/internal/auth"
	"github.com/harveytvt/tarot-quest/internal/server"
)

const testJWTSecret = "test-secret-32-bytes-long-xxxxx"

func testJWTManager() *auth.JWTManager {
	return auth.NewJWTManager(testJWTSecret, 1*time.Hour)
}

func TestJWTMiddleware_NoToken_Anonymous(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(server.JWTMiddleware(testJWTManager()))
	r.GET("/test", func(c *gin.Context) {
		uc := auth.FromContext(c.Request.Context())
		if uc == nil || !uc.IsAnonymous {
			c.JSON(500, nil)
			return
		}
		c.JSON(200, gin.H{"anon": true, "anon_session": uc.AnonSessionID})
	})

	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/test", nil)
	req.Header.Set("X-Anon-Session", "test-anon-id")
	r.ServeHTTP(w, req)

	require.Equal(t, 200, w.Code)
}

func TestJWTMiddleware_ValidToken(t *testing.T) {
	jm := testJWTManager()
	token, _ := jm.GenerateAccessToken(42, "admin", "paid")

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(server.JWTMiddleware(jm))
	r.GET("/test", func(c *gin.Context) {
		uc := auth.FromContext(c.Request.Context())
		if uc == nil || uc.UserID != 42 || uc.Role != "admin" || uc.Tier != "paid" {
			c.JSON(500, nil)
			return
		}
		c.JSON(200, gin.H{"user_id": uc.UserID})
	})

	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/test", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	r.ServeHTTP(w, req)

	require.Equal(t, 200, w.Code)
}

func TestJWTMiddleware_InvalidToken_401(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(server.JWTMiddleware(testJWTManager()))
	r.GET("/test", func(c *gin.Context) { c.JSON(200, nil) })

	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/test", nil)
	req.Header.Set("Authorization", "Bearer invalid-token")
	r.ServeHTTP(w, req)

	require.Equal(t, 401, w.Code)
}

func TestRequireAuth_Anonymous_401(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(server.JWTMiddleware(testJWTManager()))
	r.Use(server.RequireAuth())
	r.GET("/test", func(c *gin.Context) { c.JSON(200, nil) })

	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/test", nil)
	r.ServeHTTP(w, req)

	require.Equal(t, 401, w.Code)
}

func TestRequireRole_Forbidden(t *testing.T) {
	jm := testJWTManager()
	token, _ := jm.GenerateAccessToken(1, "user", "free")

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(server.JWTMiddleware(jm))
	r.Use(server.RequireRole("admin"))
	r.GET("/test", func(c *gin.Context) { c.JSON(200, nil) })

	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/test", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	r.ServeHTTP(w, req)

	require.Equal(t, 403, w.Code)
}
