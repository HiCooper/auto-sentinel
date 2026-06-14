package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/hydra/sentinel-service/internal/config"
)

// PluginAuth returns middleware that validates plugin auth token.
// Plugins must include header: Authorization: Bearer <token>
func PluginAuth(cfg *config.Config) gin.HandlerFunc {
	expected := cfg.Plugin.AuthToken
	return func(c *gin.Context) {
		auth := c.GetHeader("Authorization")
		if auth == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"success": false,
				"error":   gin.H{"code": "UNAUTHORIZED", "message": "Missing Authorization header"},
			})
			return
		}
		token := strings.TrimPrefix(auth, "Bearer ")
		if token != expected {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"success": false,
				"error":   gin.H{"code": "FORBIDDEN", "message": "Invalid token"},
			})
			return
		}
		c.Next()
	}
}
