package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"

	"github.com/yunst047/device-management-backend-prototype/internal/cache"
	"github.com/yunst047/device-management-backend-prototype/internal/config"
	"github.com/yunst047/device-management-backend-prototype/internal/db"
	"github.com/yunst047/device-management-backend-prototype/internal/handlers"
	"github.com/yunst047/device-management-backend-prototype/internal/middleware"
	"github.com/yunst047/device-management-backend-prototype/internal/repository"
	"github.com/yunst047/device-management-backend-prototype/internal/session"
	"github.com/yunst047/device-management-backend-prototype/internal/storage"
)

func main() {
	cfg := config.Load()
	gin.SetMode(cfg.GinMode)

	ctx := context.Background()

	// Postgres.
	pool, err := db.Connect(ctx, cfg.PostgresDSN())
	if err != nil {
		log.Fatalf("postgres: %v", err)
	}
	defer pool.Close()

	if err := db.Migrate(ctx, pool); err != nil {
		log.Fatalf("migrate: %v", err)
	}
	if err := db.Seed(ctx, pool); err != nil {
		log.Fatalf("seed: %v", err)
	}

	// Redis.
	rdb := redis.NewClient(&redis.Options{
		Addr:     cfg.RedisAddr,
		Password: cfg.RedisPassword,
		DB:       cfg.RedisDB,
	})
	if err := waitForRedis(ctx, rdb); err != nil {
		log.Fatalf("redis: %v", err)
	}
	defer rdb.Close()

	// MinIO.
	store, err := storage.New(ctx, cfg.MinioEndpoint, cfg.MinioAccessKey, cfg.MinioSecretKey, cfg.MinioUseSSL, cfg.MinioBucket)
	if err != nil {
		log.Fatalf("minio: %v", err)
	}

	// Wiring.
	c := cache.New(rdb)
	sessions := session.NewManager(rdb, cfg.SessionTTL)

	userRepo := repository.NewUserRepo(pool)
	deviceRepo := repository.NewDeviceRepo(pool)
	catRepo := repository.NewCategoryRepo(pool)
	locRepo := repository.NewLocationRepo(pool)
	topoRepo := repository.NewTopologyRepo(pool)
	dashRepo := repository.NewDashboardRepo(pool)

	auth := &middleware.Auth{Sessions: sessions, Users: userRepo, CookieName: cfg.SessionCookieName}

	deps := handlers.Deps{
		Cfg:     cfg,
		Auth:    auth,
		AuthH:   handlers.NewAuthHandler(userRepo, sessions, cfg),
		DeviceH: handlers.NewDeviceHandler(deviceRepo, store, c, cfg),
		RefH:    handlers.NewReferenceHandler(catRepo, locRepo),
		DashH:   handlers.NewDashboardHandler(dashRepo, deviceRepo, c, cfg),
		TopoH:   handlers.NewTopologyHandler(topoRepo),
	}

	router := handlers.NewRouter(deps)

	srv := &http.Server{
		Addr:              ":" + cfg.ServerPort,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("listening on :%s", cfg.ServerPort)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server: %v", err)
		}
	}()

	// Graceful shutdown.
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("shutting down...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("shutdown error: %v", err)
	}
}

func waitForRedis(ctx context.Context, rdb *redis.Client) error {
	var lastErr error
	for attempt := 1; attempt <= 30; attempt++ {
		pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		err := rdb.Ping(pingCtx).Err()
		cancel()
		if err == nil {
			return nil
		}
		lastErr = err
		time.Sleep(2 * time.Second)
	}
	return lastErr
}
