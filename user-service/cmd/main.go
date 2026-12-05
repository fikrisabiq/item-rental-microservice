package cmd

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	"user-service/common/response"
	"user-service/config"
	"user-service/constants"
	"user-service/controllers"
	"user-service/database/seeder"
	"user-service/domain/models"
	"user-service/middlewares"
	"user-service/repositories"
	"user-service/routes"
	"user-service/services"

	"github.com/didip/tollbooth"
	"github.com/didip/tollbooth/limiter"
	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
	"github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
)

var command = &cobra.Command{
	Use:   "serve",
	Short: "Start the server",
	Run: func(cmd *cobra.Command, args []string) {
		_ = godotenv.Load()
		config.Init()
		db, err := config.InitDatabase()
		if err != nil {
			panic(err)
		}
		if sqlDB, dbErr := db.DB(); dbErr == nil {
			defer func() {
				if closeErr := sqlDB.Close(); closeErr != nil {
					logrus.Errorf("failed to close database pool: %v", closeErr)
				}
			}()
		}

		tz := strings.TrimSpace(os.Getenv("TZ"))
		if tz == "" {
			tz = strings.TrimSpace(os.Getenv("TIMEZONE"))
		}
		if tz == "" {
			tz = "Asia/Jakarta"
		}
		loc, err := time.LoadLocation(tz)
		if err != nil {
			panic(err)
		}
		time.Local = loc

		err = db.AutoMigrate(&models.Role{}, &models.User{})
		if err != nil {
			panic(err)
		}

		seeder.NewSeederRegistry(db).Run()
		repository := repositories.NewRepositoryRegistry(db)
		service := services.NewServiceRegistry(repository)
		controller := controllers.NewControllerRegistry(service)

		if !strings.EqualFold(config.Config.AppEnv, "local") {
			gin.SetMode(gin.ReleaseMode)
		}

		router := gin.New()
		router.Use(gin.Logger())
		router.Use(middlewares.HandlePanic())
		lmt := buildRateLimiter(config.Config.RateLimiterMaxRequest, config.Config.RateLimiterTimeSecond)
		router.Use(middlewares.RateLimiter(lmt))
		router.Use(corsMiddleware(config.Config.AllowedOrigins))
		router.Use(middlewares.MaxBodySize(1 << 20))

		router.NoRoute(func(ctx *gin.Context) {
			ctx.JSON(http.StatusNotFound, response.Response{
				Status:  constants.Error,
				Message: fmt.Sprintf("Path %s", http.StatusText(http.StatusNotFound)),
			})
		})
		router.GET("/", func(ctx *gin.Context) {
			ctx.JSON(http.StatusOK, response.Response{
				Status:  constants.Success,
				Message: "Welcome to User Service",
			})
		})

		group := router.Group("/api/v1")
		route := routes.NewRouteRegistry(controller, group)
		route.Serve()

		httpServer := &http.Server{
			Addr:              fmt.Sprintf(":%d", config.Config.Port),
			Handler:           router,
			ReadHeaderTimeout: 10 * time.Second,
			ReadTimeout:       30 * time.Second,
			WriteTimeout:      60 * time.Second,
			IdleTimeout:       120 * time.Second,
		}

		serverErr := make(chan error, 1)
		go func() {
			logrus.Infof("starting user-service on %s", httpServer.Addr)
			if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				serverErr <- err
			}
			close(serverErr)
		}()

		quit := make(chan os.Signal, 1)
		signal.Notify(quit, os.Interrupt, syscall.SIGTERM)

		select {
		case err := <-serverErr:
			if err != nil {
				panic(err)
			}
		case sig := <-quit:
			logrus.Infof("received signal %s, shutting down gracefully", sig.String())
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			if err := httpServer.Shutdown(shutdownCtx); err != nil {
				logrus.Errorf("http server shutdown error: %v", err)
			}
		}
	},
}

func Run() {
	err := command.Execute()
	if err != nil {
		panic(err)
	}
}

func buildRateLimiter(maxReq float64, windowSeconds int) *limiter.Limiter {
	if maxReq <= 0 {
		maxReq = 1000
	}
	if windowSeconds <= 0 {
		windowSeconds = 60
	}
	rps := maxReq / float64(windowSeconds)
	lmt := tollbooth.NewLimiter(rps, &limiter.ExpirableOptions{
		DefaultExpirationTTL: time.Duration(windowSeconds) * time.Second,
	})
	burst := int(math.Ceil(rps)) * 2
	if burst < 20 {
		burst = 20
	}
	if maxInt := int(math.Ceil(maxReq)); maxInt > 0 && burst > maxInt {
		burst = maxInt
	}
	lmt.SetBurst(burst)
	return lmt
}

func corsMiddleware(allowedOrigins []string) gin.HandlerFunc {
	allowedSet := make(map[string]struct{}, len(allowedOrigins))
	for _, origin := range allowedOrigins {
		origin = strings.TrimSpace(origin)
		if origin != "" && origin != "*" {
			allowedSet[origin] = struct{}{}
		}
	}

	return func(c *gin.Context) {
		c.Writer.Header().Add("Vary", "Origin")
		origin := c.GetHeader("Origin")
		if origin != "" {
			if _, ok := allowedSet[origin]; ok {
				c.Writer.Header().Set("Access-Control-Allow-Origin", origin)
				c.Writer.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, PATCH, OPTIONS")
				c.Writer.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
			}
		}
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}
