package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/yunst047/device-management-backend-prototype/internal/repository"
)

// ReferenceHandler serves category and location endpoints.
type ReferenceHandler struct {
	categories *repository.CategoryRepo
	locations  *repository.LocationRepo
}

// NewReferenceHandler constructs a ReferenceHandler.
func NewReferenceHandler(categories *repository.CategoryRepo, locations *repository.LocationRepo) *ReferenceHandler {
	return &ReferenceHandler{categories: categories, locations: locations}
}

// ListCategories returns all categories.
func (h *ReferenceHandler) ListCategories(c *gin.Context) {
	items, err := h.categories.List(c.Request.Context())
	if err != nil {
		fail(c, http.StatusInternalServerError, "failed to list categories")
		return
	}
	ok(c, items)
}

type categoryRequest struct {
	Name        string `json:"name" binding:"required"`
	Description string `json:"description"`
}

// CreateCategory inserts a category.
func (h *ReferenceHandler) CreateCategory(c *gin.Context) {
	var req categoryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "name is required")
		return
	}
	cat, err := h.categories.Create(c.Request.Context(), req.Name, req.Description)
	if err != nil {
		if isUniqueViolation(err) {
			fail(c, http.StatusConflict, "category name already exists")
			return
		}
		fail(c, http.StatusInternalServerError, "failed to create category")
		return
	}
	created(c, cat)
}

// ListLocations returns all locations.
func (h *ReferenceHandler) ListLocations(c *gin.Context) {
	items, err := h.locations.List(c.Request.Context())
	if err != nil {
		fail(c, http.StatusInternalServerError, "failed to list locations")
		return
	}
	ok(c, items)
}

type locationRequest struct {
	Name     string `json:"name" binding:"required"`
	Building string `json:"building"`
	Floor    string `json:"floor"`
}

// CreateLocation inserts a location.
func (h *ReferenceHandler) CreateLocation(c *gin.Context) {
	var req locationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "name is required")
		return
	}
	loc, err := h.locations.Create(c.Request.Context(), req.Name, req.Building, req.Floor)
	if err != nil {
		fail(c, http.StatusInternalServerError, "failed to create location")
		return
	}
	created(c, loc)
}
