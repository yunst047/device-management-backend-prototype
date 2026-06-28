package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/yunst047/device-management-backend-prototype/internal/cache"
	"github.com/yunst047/device-management-backend-prototype/internal/config"
	"github.com/yunst047/device-management-backend-prototype/internal/repository"
)

// cacheKeyDashboard is the cache key for dashboard statistics.
const cacheKeyDashboard = "cache:dashboard:stats"

// DashboardHandler serves dashboard statistics.
type DashboardHandler struct {
	dash    *repository.DashboardRepo
	devices *repository.DeviceRepo
	cache   *cache.Cache
	cfg     *config.Config
}

// NewDashboardHandler constructs a DashboardHandler.
func NewDashboardHandler(dash *repository.DashboardRepo, devices *repository.DeviceRepo, c *cache.Cache, cfg *config.Config) *DashboardHandler {
	return &DashboardHandler{dash: dash, devices: devices, cache: c, cfg: cfg}
}

// Stats returns aggregated dashboard statistics, served from cache when warm.
func (h *DashboardHandler) Stats(c *gin.Context) {
	ctx := c.Request.Context()
	if cached, err := h.cache.Get(ctx, cacheKeyDashboard); err == nil {
		c.Header("X-Cache", "HIT")
		c.Data(http.StatusOK, "application/json; charset=utf-8", cached)
		return
	}

	logs, err := h.devices.RecentLogs(ctx, 10)
	if err != nil {
		fail(c, http.StatusInternalServerError, "failed to load recent logs")
		return
	}
	stats, err := h.dash.GetStats(ctx, logs)
	if err != nil {
		fail(c, http.StatusInternalServerError, "failed to compute stats")
		return
	}

	resp := gin.H{"data": stats}
	if b, err := json.Marshal(resp); err == nil {
		_ = h.cache.Set(ctx, cacheKeyDashboard, b, h.cfg.CacheTTL)
	}
	c.Header("X-Cache", "MISS")
	c.JSON(http.StatusOK, resp)
}
