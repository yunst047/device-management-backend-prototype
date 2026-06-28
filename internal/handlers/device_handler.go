package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/yunst047/device-management-backend-prototype/internal/cache"
	"github.com/yunst047/device-management-backend-prototype/internal/config"
	"github.com/yunst047/device-management-backend-prototype/internal/middleware"
	"github.com/yunst047/device-management-backend-prototype/internal/models"
	"github.com/yunst047/device-management-backend-prototype/internal/repository"
	"github.com/yunst047/device-management-backend-prototype/internal/storage"
)

// cacheKeyDevicePrefix is the namespace for all device-related cache entries.
const cacheKeyDevicePrefix = "cache:devices:"

// DeviceHandler serves device endpoints.
type DeviceHandler struct {
	devices *repository.DeviceRepo
	store   *storage.Storage
	cache   *cache.Cache
	cfg     *config.Config
}

// NewDeviceHandler constructs a DeviceHandler.
func NewDeviceHandler(devices *repository.DeviceRepo, store *storage.Storage, c *cache.Cache, cfg *config.Config) *DeviceHandler {
	return &DeviceHandler{devices: devices, store: store, cache: c, cfg: cfg}
}

type deviceListResponse struct {
	Items    []models.Device `json:"items"`
	Total    int             `json:"total"`
	Page     int             `json:"page"`
	PageSize int             `json:"page_size"`
}

// List returns a paginated, filterable device list, served from cache when warm.
func (h *DeviceHandler) List(c *gin.Context) {
	f := repository.DeviceFilter{
		Status:   c.Query("status"),
		Query:    c.Query("q"),
		Page:     atoiDefault(c.Query("page"), 1),
		PageSize: atoiDefault(c.Query("page_size"), 20),
	}
	if cid := c.Query("category_id"); cid != "" {
		id, err := uuid.Parse(cid)
		if err != nil {
			fail(c, http.StatusBadRequest, "invalid category_id")
			return
		}
		f.CategoryID = &id
	}

	cacheKey := fmt.Sprintf("%slist:status=%s:cat=%v:q=%s:p=%d:ps=%d",
		cacheKeyDevicePrefix, f.Status, f.CategoryID, f.Query, f.Page, f.PageSize)

	ctx := c.Request.Context()
	if cached, err := h.cache.Get(ctx, cacheKey); err == nil {
		c.Header("X-Cache", "HIT")
		c.Data(http.StatusOK, "application/json; charset=utf-8", cached)
		return
	}

	items, total, err := h.devices.List(ctx, f)
	if err != nil {
		fail(c, http.StatusInternalServerError, "failed to list devices")
		return
	}
	resp := gin.H{"data": deviceListResponse{
		Items: items, Total: total, Page: f.Page, PageSize: f.PageSize,
	}}
	if b, err := json.Marshal(resp); err == nil {
		_ = h.cache.Set(ctx, cacheKey, b, h.cfg.CacheTTL)
	}
	c.Header("X-Cache", "MISS")
	c.JSON(http.StatusOK, resp)
}

// Get returns a single device.
func (h *DeviceHandler) Get(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		fail(c, http.StatusBadRequest, "invalid device id")
		return
	}
	d, err := h.devices.GetByID(c.Request.Context(), id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			fail(c, http.StatusNotFound, "device not found")
			return
		}
		fail(c, http.StatusInternalServerError, "failed to load device")
		return
	}
	ok(c, d)
}

type deviceRequest struct {
	Name         string  `json:"name" binding:"required"`
	SerialNumber string  `json:"serial_number" binding:"required"`
	CategoryID   string  `json:"category_id" binding:"required"`
	LocationID   *string `json:"location_id"`
	AssignedTo   *string `json:"assigned_to"`
	Status       string  `json:"status"`
	Description  string  `json:"description"`
}

func (r *deviceRequest) toInput() (repository.DeviceInput, error) {
	in := repository.DeviceInput{
		Name:         r.Name,
		SerialNumber: r.SerialNumber,
		Status:       r.Status,
		Description:  r.Description,
	}
	if in.Status == "" {
		in.Status = models.StatusActive
	}
	switch in.Status {
	case models.StatusActive, models.StatusInactive, models.StatusMaintenance, models.StatusRetired:
	default:
		return in, fmt.Errorf("invalid status")
	}

	cid, err := uuid.Parse(r.CategoryID)
	if err != nil {
		return in, fmt.Errorf("invalid category_id")
	}
	in.CategoryID = cid

	if r.LocationID != nil && *r.LocationID != "" {
		lid, err := uuid.Parse(*r.LocationID)
		if err != nil {
			return in, fmt.Errorf("invalid location_id")
		}
		in.LocationID = &lid
	}
	if r.AssignedTo != nil && *r.AssignedTo != "" {
		aid, err := uuid.Parse(*r.AssignedTo)
		if err != nil {
			return in, fmt.Errorf("invalid assigned_to")
		}
		in.AssignedTo = &aid
	}
	return in, nil
}

// Create inserts a device and invalidates the device cache.
func (h *DeviceHandler) Create(c *gin.Context) {
	var req deviceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "invalid device payload")
		return
	}
	in, err := req.toInput()
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}

	actor := actorID(c)
	d, err := h.devices.Create(c.Request.Context(), in, actor)
	if err != nil {
		if isUniqueViolation(err) {
			fail(c, http.StatusConflict, "serial_number already exists")
			return
		}
		if isFKViolation(err) {
			fail(c, http.StatusBadRequest, "category_id, location_id or assigned_to does not exist")
			return
		}
		fail(c, http.StatusInternalServerError, "failed to create device")
		return
	}
	h.invalidate(c.Request.Context())
	created(c, d)
}

// Update modifies a device and invalidates the device cache.
func (h *DeviceHandler) Update(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		fail(c, http.StatusBadRequest, "invalid device id")
		return
	}
	var req deviceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "invalid device payload")
		return
	}
	in, err := req.toInput()
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}

	d, err := h.devices.Update(c.Request.Context(), id, in, actorID(c))
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			fail(c, http.StatusNotFound, "device not found")
			return
		}
		if isUniqueViolation(err) {
			fail(c, http.StatusConflict, "serial_number already exists")
			return
		}
		if isFKViolation(err) {
			fail(c, http.StatusBadRequest, "category_id, location_id or assigned_to does not exist")
			return
		}
		fail(c, http.StatusInternalServerError, "failed to update device")
		return
	}
	h.invalidate(c.Request.Context())
	ok(c, d)
}

// Delete removes a device (and its image object) and invalidates cache.
func (h *DeviceHandler) Delete(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		fail(c, http.StatusBadRequest, "invalid device id")
		return
	}

	// Best-effort removal of the stored image object.
	if d, err := h.devices.GetByID(c.Request.Context(), id); err == nil && d.ImageKey != nil && *d.ImageKey != "" {
		_ = h.store.Remove(c.Request.Context(), *d.ImageKey)
	}

	if err := h.devices.Delete(c.Request.Context(), id); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			fail(c, http.StatusNotFound, "device not found")
			return
		}
		fail(c, http.StatusInternalServerError, "failed to delete device")
		return
	}
	h.invalidate(c.Request.Context())
	ok(c, gin.H{"message": "device deleted"})
}

// UploadImage stores an uploaded file in MinIO and saves only the object key.
func (h *DeviceHandler) UploadImage(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		fail(c, http.StatusBadRequest, "invalid device id")
		return
	}
	if _, err := h.devices.GetByID(c.Request.Context(), id); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			fail(c, http.StatusNotFound, "device not found")
			return
		}
		fail(c, http.StatusInternalServerError, "failed to load device")
		return
	}

	fileHeader, err := c.FormFile("file")
	if err != nil {
		fail(c, http.StatusBadRequest, "file form field is required")
		return
	}
	f, err := fileHeader.Open()
	if err != nil {
		fail(c, http.StatusInternalServerError, "failed to open uploaded file")
		return
	}
	defer f.Close()

	contentType := fileHeader.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	key := fmt.Sprintf("devices/%s/%d-%s", id.String(), time.Now().Unix(), sanitizeFilename(fileHeader.Filename))

	if err := h.store.Upload(c.Request.Context(), key, f, fileHeader.Size, contentType); err != nil {
		fail(c, http.StatusInternalServerError, "failed to upload image")
		return
	}
	if err := h.devices.SetImageKey(c.Request.Context(), id, key, actorID(c)); err != nil {
		fail(c, http.StatusInternalServerError, "failed to save image key")
		return
	}
	h.invalidate(c.Request.Context())
	ok(c, gin.H{"image_key": key})
}

// GetImage redirects to a presigned URL for the device image.
func (h *DeviceHandler) GetImage(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		fail(c, http.StatusBadRequest, "invalid device id")
		return
	}
	d, err := h.devices.GetByID(c.Request.Context(), id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			fail(c, http.StatusNotFound, "device not found")
			return
		}
		fail(c, http.StatusInternalServerError, "failed to load device")
		return
	}
	if d.ImageKey == nil || *d.ImageKey == "" {
		fail(c, http.StatusNotFound, "device has no image")
		return
	}
	url, err := h.store.PresignedGetURL(c.Request.Context(), *d.ImageKey, 15*time.Minute)
	if err != nil {
		fail(c, http.StatusInternalServerError, "failed to presign image url")
		return
	}
	c.Redirect(http.StatusTemporaryRedirect, url)
}

func (h *DeviceHandler) invalidate(ctx context.Context) {
	_ = h.cache.DeletePattern(ctx, cacheKeyDevicePrefix+"*")
	_ = h.cache.DeletePattern(ctx, cacheKeyDashboard+"*")
}

func actorID(c *gin.Context) *uuid.UUID {
	u := middleware.CurrentUser(c)
	if u == nil {
		return nil
	}
	id := u.ID
	return &id
}

func atoiDefault(s string, def int) int {
	if s == "" {
		return def
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return n
}

func sanitizeFilename(name string) string {
	out := make([]rune, 0, len(name))
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-', r == '_':
			out = append(out, r)
		default:
			out = append(out, '_')
		}
	}
	if len(out) == 0 {
		return "upload"
	}
	return string(out)
}
