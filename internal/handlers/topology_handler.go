package handlers

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/yunst047/device-management-backend-prototype/internal/repository"
)

// TopologyHandler serves topology endpoints.
type TopologyHandler struct {
	topos *repository.TopologyRepo
}

// NewTopologyHandler constructs a TopologyHandler.
func NewTopologyHandler(topos *repository.TopologyRepo) *TopologyHandler {
	return &TopologyHandler{topos: topos}
}

// List returns all topologies.
func (h *TopologyHandler) List(c *gin.Context) {
	items, err := h.topos.List(c.Request.Context())
	if err != nil {
		fail(c, http.StatusInternalServerError, "failed to list topologies")
		return
	}
	ok(c, items)
}

// Get returns a single topology.
func (h *TopologyHandler) Get(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		fail(c, http.StatusBadRequest, "invalid topology id")
		return
	}
	t, err := h.topos.GetByID(c.Request.Context(), id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			fail(c, http.StatusNotFound, "topology not found")
			return
		}
		fail(c, http.StatusInternalServerError, "failed to load topology")
		return
	}
	ok(c, t)
}

type topologyRequest struct {
	Name        string          `json:"name" binding:"required"`
	Description string          `json:"description"`
	Graph       json.RawMessage `json:"graph"`
}

// Create inserts a topology.
func (h *TopologyHandler) Create(c *gin.Context) {
	var req topologyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "name is required")
		return
	}
	t, err := h.topos.Create(c.Request.Context(), req.Name, req.Description, req.Graph)
	if err != nil {
		fail(c, http.StatusInternalServerError, "failed to create topology")
		return
	}
	created(c, t)
}

// Update modifies a topology.
func (h *TopologyHandler) Update(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		fail(c, http.StatusBadRequest, "invalid topology id")
		return
	}
	var req topologyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "name is required")
		return
	}
	t, err := h.topos.Update(c.Request.Context(), id, req.Name, req.Description, req.Graph)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			fail(c, http.StatusNotFound, "topology not found")
			return
		}
		fail(c, http.StatusInternalServerError, "failed to update topology")
		return
	}
	ok(c, t)
}

// Delete removes a topology.
func (h *TopologyHandler) Delete(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		fail(c, http.StatusBadRequest, "invalid topology id")
		return
	}
	if err := h.topos.Delete(c.Request.Context(), id); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			fail(c, http.StatusNotFound, "topology not found")
			return
		}
		fail(c, http.StatusInternalServerError, "failed to delete topology")
		return
	}
	ok(c, gin.H{"message": "topology deleted"})
}
