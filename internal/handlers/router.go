package handlers

import (
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/yunst047/device-management-backend-prototype/internal/config"
	"github.com/yunst047/device-management-backend-prototype/internal/middleware"
	"github.com/yunst047/device-management-backend-prototype/internal/models"
)

// Deps bundles everything the router needs to wire handlers.
type Deps struct {
	Cfg     *config.Config
	Auth    *middleware.Auth
	AuthH   *AuthHandler
	DeviceH *DeviceHandler
	RefH    *ReferenceHandler
	DashH   *DashboardHandler
	TopoH   *TopologyHandler
}

// NewRouter builds the Gin engine with all routes and middleware.
func NewRouter(d Deps) *gin.Engine {
	r := gin.New()
	r.Use(gin.Logger(), gin.Recovery())
	r.MaxMultipartMemory = 16 << 20 // 16 MiB

	r.Use(cors.New(cors.Config{
		AllowOrigins:     d.Cfg.CORSAllowedOrigins,
		AllowMethods:     []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Accept", "Authorization"},
		ExposeHeaders:    []string{"Content-Length", "X-Cache"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	}))

	// Unauthenticated health endpoints.
	r.GET("/healthz", Health)

	api := r.Group("/api")
	{
		api.GET("/health", Health)

		auth := api.Group("/auth")
		{
			auth.POST("/login", d.AuthH.Login)
			auth.POST("/logout", d.Auth.RequireAuth(), d.AuthH.Logout)
			auth.GET("/me", d.Auth.RequireAuth(), d.AuthH.Me)
			auth.POST("/register",
				d.Auth.RequireAuth(),
				d.Auth.RequireRole(models.RoleAdmin),
				d.AuthH.Register)
		}

		// Everything below requires authentication.
		authed := api.Group("")
		authed.Use(d.Auth.RequireAuth())
		{
			// Writers (admin or staff) for mutations.
			writer := d.Auth.RequireRole(models.RoleAdmin, models.RoleStaff)

			authed.GET("/devices", d.DeviceH.List)
			authed.POST("/devices", writer, d.DeviceH.Create)
			authed.GET("/devices/:id", d.DeviceH.Get)
			authed.PUT("/devices/:id", writer, d.DeviceH.Update)
			authed.DELETE("/devices/:id", writer, d.DeviceH.Delete)
			authed.POST("/devices/:id/image", writer, d.DeviceH.UploadImage)
			authed.GET("/devices/:id/image", d.DeviceH.GetImage)

			authed.GET("/categories", d.RefH.ListCategories)
			authed.POST("/categories", writer, d.RefH.CreateCategory)
			authed.GET("/locations", d.RefH.ListLocations)
			authed.POST("/locations", writer, d.RefH.CreateLocation)

			authed.GET("/dashboard/stats", d.DashH.Stats)

			authed.GET("/topologies", d.TopoH.List)
			authed.POST("/topologies", writer, d.TopoH.Create)
			authed.GET("/topologies/:id", d.TopoH.Get)
			authed.PUT("/topologies/:id", writer, d.TopoH.Update)
			authed.DELETE("/topologies/:id", writer, d.TopoH.Delete)
		}
	}

	return r
}
