package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"zerotrust-policy-generator/pkg/api"
	"zerotrust-policy-generator/pkg/flow"
	"zerotrust-policy-generator/pkg/policy"
)

func main() {
	logger := initLogger()
	defer logger.Sync()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	flowStore := flow.NewFlowStore()
	policyGen := policy.NewPolicyGenerator()
	collector := flow.NewCollector(flowStore, logger)

	handler := api.NewHandler(flowStore, policyGen, logger)

	go func() {
		if err := collector.Start(ctx); err != nil {
			logger.Warn("eBPF collector failed to start, using mock mode", zap.Error(err))
		}
	}()

	r := gin.Default()
	
	config := cors.DefaultConfig()
	config.AllowAllOrigins = true
	config.AllowMethods = []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"}
	config.AllowHeaders = []string{"Origin", "Content-Type", "Accept", "Authorization"}
	r.Use(cors.New(config))

	apiGroup := r.Group("/api/v1")
	{
		apiGroup.GET("/flows", handler.GetFlows)
		apiGroup.GET("/topology", handler.GetTopology)
		apiGroup.POST("/policies/generate", handler.GeneratePolicies)
		apiGroup.POST("/policies/simulate", handler.SimulatePolicies)
		apiGroup.POST("/policies/apply", handler.ApplyPolicy)
		apiGroup.GET("/status", handler.GetStatus)
	}

	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	srv := &http.Server{
		Addr:    ":8080",
		Handler: r,
	}

	go func() {
		logger.Info("Server starting on :8080")
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Fatal("Failed to start server", zap.Error(err))
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	logger.Info("Shutting down server...")

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Fatal("Server forced to shutdown", zap.Error(err))
	}

	collector.Stop()

	logger.Info("Server exited")
}

func initLogger() *zap.Logger {
	config := zap.Config{
		Encoding:         "json",
		Level:            zap.NewAtomicLevelAt(zapcore.InfoLevel),
		OutputPaths:      []string{"stdout"},
		ErrorOutputPaths: []string{"stderr"},
		EncoderConfig: zapcore.EncoderConfig{
			TimeKey:        "time",
			LevelKey:       "level",
			NameKey:        "logger",
			CallerKey:      "caller",
			MessageKey:     "msg",
			StacktraceKey:  "stacktrace",
			LineEnding:     zapcore.DefaultLineEnding,
			EncodeLevel:    zapcore.LowercaseLevelEncoder,
			EncodeTime:     zapcore.ISO8601TimeEncoder,
			EncodeDuration: zapcore.SecondsDurationEncoder,
			EncodeCaller:   zapcore.ShortCallerEncoder,
		},
	}

	logger, err := config.Build()
	if err != nil {
		panic(err)
	}
	return logger
}
