package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// Health is a simple liveness endpoint.
func Health(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"status": "ok"}})
}
