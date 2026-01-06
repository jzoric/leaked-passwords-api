package main

import (
	"context"
	"errors"
	"leaked-passwords-api/configuration"
	"leaked-passwords-api/hibp"
	"leaked-passwords-api/store"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/robfig/cron/v3"
)

func main() {
	// ##### LOGGER #####
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	// ##### CONFIG #####
	cfg, err := configuration.Load()
	if err != nil {
		panic(err)
	}

	// ##### STORE #####
	badgerStore, err := store.NewBadgerStore(cfg.OutputDir, logger)
	if err != nil {
		logger.Error("Database operation failed", slog.Any("error", err))
		panic(err)
	}
	defer func() {
		if storeErr := badgerStore.CloseProvider(); err != nil {
			logger.Error("Failed to close database", slog.Any("error", storeErr))
		}
	}()
	logger.Info("Database initialized!")
	// inMemoryStore := store.NewInMemoryStore()

	// ##### HIBP - GENERAL #####
	workers, err := strconv.Atoi(cfg.Workers)
	if err != nil {
		logger.Warn("Invalid workers config", slog.Any("error", err))
		workers = 10
	}

	prefixes, err := strconv.Atoi(cfg.Prefixes)
	if err != nil {
		logger.Warn("Invalid prefixes config", slog.Any("error", err))
		prefixes = 20
	}

	hibpSvc := hibp.NewService(badgerStore, logger, hibp.Config{
		Workers:   workers,
		Prefixes:  prefixes,
		UserAgent: "hibp-downloader-go/1.0",
	})

	// ##### HIBP - CRON #####
	var cronScheduler *cron.Cron
	//nolint:nestif // can be better but for now ignore lint
	if cfg.CronSchedule != "" {
		logger.Info("Setting up HIBP cron schedule", slog.String("schedule", cfg.CronSchedule))

		cronScheduler = cron.New()
		_, err = cronScheduler.AddFunc(cfg.CronSchedule, func() {
			logger.Info("Starting scheduled HIBP download")

			//nolint:mnd // keep this magic number
			cronCtx, cronCancel := context.WithTimeout(context.Background(), 2*time.Hour)
			defer cronCancel()

			if downloadErr := hibpSvc.Download(cronCtx); downloadErr != nil {
				if !errors.Is(downloadErr, context.Canceled) {
					logger.Error("Scheduled HIBP download failed", slog.Any("error", downloadErr))
				}
			} else {
				logger.Info("Scheduled HIBP download completed successfully")
			}
		})

		if err != nil {
			logger.Error("Failed to setup cron", slog.Any("error", err))
		} else {
			cronScheduler.Start()
			defer cronScheduler.Stop()
		}
	}

	if cfg.RunInitialDownload {
		logger.Info("Running initial HIBP download")
		go func() {
			//nolint:mnd // keep this magic number
			downloadCtx, downloadCancel := context.WithTimeout(context.Background(), 24*time.Hour)
			defer downloadCancel()

			if downloadErr := hibpSvc.Download(downloadCtx); downloadErr != nil {
				if !errors.Is(downloadErr, context.Canceled) {
					logger.Error("Initial HIBP download failed", slog.Any("error", downloadErr))
				}
			} else {
				logger.Info("Initial HIBP download completed successfully")
			}
		}()
	}

	// ##### SERVICES APP #####
	svc := NewPasswordService(badgerStore, logger)

	// ##### ROUTER #####
	router := gin.Default()

	router.POST("/check", CheckPasswordHandler(svc))

	internalRoutes := router.Group("/internal")
	{
		debugRoutes := internalRoutes.Group("/debug")
		{
			debugRoutes.GET("/byHash/:hash", GetByHashHandler(svc))
		}
	}

	// ##### SERVER #####
	port := cfg.Port
	server := &http.Server{
		Addr:    ":" + port,
		Handler: router,
		//nolint:mnd // keep this magic number
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		if srvErr := server.ListenAndServe(); srvErr != nil && !errors.Is(srvErr, http.ErrServerClosed) {
			logger.Error("Failed to start server", slog.Any("error", srvErr))
			os.Exit(1)
		}
	}()
	logger.Info("Server started", slog.String("port", port))

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	logger.Info("Shutdown signal received, shutting down...")

	// Graceful shutdown with timeout
	//nolint:mnd // keep this magic number
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer shutdownCancel()

	if shutdownErr := server.Shutdown(shutdownCtx); shutdownErr != nil {
		log.Println("Server forced to shutdown: ", shutdownErr)
	}

	logger.Info("Server shut down gracefully!")

	// Stop cron if running
	if cronScheduler != nil {
		cronScheduler.Stop()
		logger.Info("Cron scheduler stopped")
	}

	logger.Info("Server and DB shut down finished!")
}
