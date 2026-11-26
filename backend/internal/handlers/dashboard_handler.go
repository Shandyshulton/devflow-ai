package handlers

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/devflow-ai/backend/internal/middleware"
	"github.com/devflow-ai/backend/internal/services"
	"github.com/gin-gonic/gin"
)

// DashboardHandler handles HTTP requests for dashboard analytics.
type DashboardHandler struct {
	service *services.DashboardService
}

func NewDashboardHandler(service *services.DashboardService) *DashboardHandler {
	return &DashboardHandler{service: service}
}

// GetSummary godoc
// @Summary      Get project dashboard summary
// @Description  Returns task counts, open bugs, completion percentage, and 5 recent tasks
// @Tags         Dashboard
// @Produce      json
// @Security     BearerAuth
// @Param        project_id  query     int  false  "Filter metrics by project ID"
// @Success      200         {object}  middleware.APIResponse{data=models.DashboardSummary}
// @Failure      400         {object}  middleware.APIResponse
// @Router       /dashboard/summary [get]
func (h *DashboardHandler) GetSummary(c *gin.Context) {
	projectID, ok := parseOptionalUintQuery(c, "project_id")
	if !ok {
		return
	}

	summary, err := h.service.GetSummary(projectID)
	if err != nil {
		middleware.RespondError(c, http.StatusInternalServerError, "Failed to load dashboard summary", err.Error())
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, "Dashboard summary retrieved successfully", summary)
}

func parseOptionalUintQuery(c *gin.Context, key string) (uint, bool) {
	raw := strings.TrimSpace(c.Query(key))
	if raw == "" {
		return 0, true
	}
	val, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || val == 0 {
		middleware.RespondError(c, http.StatusBadRequest, "Invalid query parameter", key+" must be a positive integer")
		return 0, false
	}
	return uint(val), true
}
