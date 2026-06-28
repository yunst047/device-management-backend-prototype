package handlers

import "github.com/gin-gonic/gin"

// ok writes a 200 response with a {"data": ...} envelope.
func ok(c *gin.Context, data any) {
	c.JSON(200, gin.H{"data": data})
}

// created writes a 201 response with a {"data": ...} envelope.
func created(c *gin.Context, data any) {
	c.JSON(201, gin.H{"data": data})
}

// fail writes an error response with a {"error": "..."} envelope.
func fail(c *gin.Context, status int, msg string) {
	c.JSON(status, gin.H{"error": msg})
}
