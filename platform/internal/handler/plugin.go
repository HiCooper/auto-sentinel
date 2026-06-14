package handler

import (
	"encoding/json"
	"net/http"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/hydra/sentinel-service/internal/model"
	"github.com/hydra/sentinel-service/pkg/response"
)

type PluginHandler struct {
	db *gorm.DB
}

func NewPluginHandler(db *gorm.DB) *PluginHandler {
	return &PluginHandler{db: db}
}

// PluginConfigResponse is returned to plugins that poll for configuration.
type PluginConfigResponse struct {
	ServiceName string   `json:"service_name"`
	Enabled     bool     `json:"enabled"`
	LogFiles    []string `json:"log_files"`
}

// GetConfig handles GET /api/v1/plugins/config?service=xxx
// The plugin auth middleware runs before this handler.
func (h *PluginHandler) GetConfig(c *gin.Context) {
	serviceName := c.Query("service")
	if serviceName == "" {
		response.Error(c, http.StatusBadRequest, "VALIDATION_ERROR", "Missing required query parameter: service")
		return
	}

	var svc model.Service
	err := h.db.Where("name = ?", serviceName).First(&svc).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			// Service not registered — return disabled
			c.JSON(http.StatusOK, gin.H{
				"success": true,
				"data": PluginConfigResponse{
					ServiceName: serviceName,
					Enabled:     false,
					LogFiles:    []string{},
				},
			})
			return
		}
		response.Error(c, http.StatusInternalServerError, "INTERNAL", err.Error())
		return
	}

	if svc.Status != "active" {
		c.JSON(http.StatusOK, gin.H{
			"success": true,
			"data": PluginConfigResponse{
				ServiceName: serviceName,
				Enabled:     false,
				LogFiles:    []string{},
			},
		})
		return
	}

	// Parse ConfigJSON to extract log_files
	logFiles := []string{}
	if len(svc.ConfigJSON) > 0 {
		var cfg map[string]interface{}
		if json.Unmarshal(svc.ConfigJSON, &cfg) == nil {
			if files, ok := cfg["log_files"].([]interface{}); ok {
				for _, f := range files {
					if s, ok := f.(string); ok {
						logFiles = append(logFiles, s)
					}
				}
			}
		}
	}

	enabled := true
	if len(svc.ConfigJSON) > 0 {
		var cfg map[string]interface{}
		if json.Unmarshal(svc.ConfigJSON, &cfg) == nil {
			if e, ok := cfg["enabled"].(bool); ok {
				enabled = e
			}
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data": PluginConfigResponse{
			ServiceName: serviceName,
			Enabled:     enabled,
			LogFiles:    logFiles,
		},
	})
}
