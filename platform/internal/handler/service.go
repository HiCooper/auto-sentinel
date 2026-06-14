package handler

import (
	"encoding/json"
	"net/http"

	"github.com/gin-gonic/gin"
	"gorm.io/datatypes"
	"gorm.io/gorm"

	"github.com/hydra/sentinel-service/internal/model"
	"github.com/hydra/sentinel-service/pkg/errors"
	"github.com/hydra/sentinel-service/pkg/response"
)

type ServiceHandler struct {
	db *gorm.DB
}

func NewServiceHandler(db *gorm.DB) *ServiceHandler {
	return &ServiceHandler{db: db}
}

func (h *ServiceHandler) ListServices(c *gin.Context) {
	var services []model.Service
	_ = h.db.Order("name ASC").Find(&services)
	response.Success(c, services)
}

func (h *ServiceHandler) GetService(c *gin.Context) {
	name := c.Param("name")
	var svc model.Service
	if err := h.db.First(&svc, "name = ?", name).Error; err != nil {
		response.Error(c, http.StatusNotFound, errors.ServiceNotFound, "Service not found: "+name)
		return
	}
	response.Success(c, svc)
}

type CreateServiceReq struct {
	Name        string `json:"name" binding:"required"`
	DisplayName string `json:"display_name"`
	RepoURL     string `json:"repo_url"`
	GitHubRepo  string `json:"github_repo"`
	OwnerTeam   string `json:"owner_team"`
}

func (h *ServiceHandler) CreateService(c *gin.Context) {
	var req CreateServiceReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, errors.ValidationError, err.Error())
		return
	}

	svc := model.Service{
		Name:        req.Name,
		DisplayName: req.DisplayName,
		RepoURL:     req.RepoURL,
		GitHubRepo:  req.GitHubRepo,
		OwnerTeam:   req.OwnerTeam,
	}
	if err := h.db.Create(&svc).Error; err != nil {
		response.Error(c, http.StatusInternalServerError, errors.InternalError, "Failed to create service")
		return
	}
	response.Success(c, svc)
}

type UpdateServiceConfigReq struct {
	RepoLocalPath string                 `json:"repo_local_path"`
	DocsPath      string                 `json:"docs_path"`
	RepoURL       string                 `json:"repo_url"`
	GitHubRepo    string                 `json:"github_repo"`
	RepoBranch    string                 `json:"repo_branch"`
	OwnerTeam     string                 `json:"owner_team"`
	DisplayName   string                 `json:"display_name"`
	ConfigJSON    map[string]interface{} `json:"config_json"`
}

func (h *ServiceHandler) UpdateServiceConfig(c *gin.Context) {
	name := c.Param("name")
	var svc model.Service
	if err := h.db.First(&svc, "name = ?", name).Error; err != nil {
		response.Error(c, http.StatusNotFound, errors.ServiceNotFound, "Service not found: "+name)
		return
	}

	var req UpdateServiceConfigReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, errors.ValidationError, err.Error())
		return
	}

	svc.RepoLocalPath = req.RepoLocalPath
	svc.DocsPath = req.DocsPath
	if req.RepoURL != "" { svc.RepoURL = req.RepoURL }
	if req.GitHubRepo != "" { svc.GitHubRepo = req.GitHubRepo }
	if req.RepoBranch != "" { svc.RepoBranch = req.RepoBranch }
	if req.OwnerTeam != "" { svc.OwnerTeam = req.OwnerTeam }
	if req.DisplayName != "" { svc.DisplayName = req.DisplayName }
	if req.ConfigJSON != nil {
		b, _ := json.Marshal(req.ConfigJSON)
		svc.ConfigJSON = datatypes.JSON(b)
	}
	if err := h.db.Save(&svc).Error; err != nil {
		response.Error(c, http.StatusInternalServerError, errors.InternalError, "Failed to save service")
		return
	}
	response.Success(c, svc)
}
