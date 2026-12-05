package cmd

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"order-service/clients"
	"order-service/common/response"
	"order-service/config"
	"order-service/constants"
	controllers "order-service/controllers/http"
	kafka2 "order-service/controllers/kafka"
	kafka "order-service/controllers/kafka/config"
	"order-service/domain/models"
	"order-service/middlewares"
	"order-service/repositories"
	"order-service/routes"
	"order-service/services"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/IBM/sarama"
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
	Run: func(c *cobra.Command, args []string) {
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

		err = db.AutoMigrate(
			&models.Order{},
			&models.OrderHistory{},
			&models.OrderItem{},
		)
		if err != nil {
			panic(err)
		}

		client := clients.NewClientRegistry()
		repository := repositories.NewRepositoryRegistry(db)
		service := services.NewServiceRegistry(repository, client)
		controller := controllers.NewControllerRegistry(service)

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		httpServer := buildHttpServer(controller, client)
		httpErrCh := make(chan error, 1)
		go func() {
			logrus.Infof("order-service listening on %s", httpServer.Addr)
			if serveErr := httpServer.ListenAndServe(); serveErr != nil && serveErr != http.ErrServerClosed {
				httpErrCh <- serveErr
			}
		}()

		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			serveKafkaConsumer(ctx, service)
		}()

		signals := make(chan os.Signal, 1)
		signal.Notify(signals, os.Interrupt, syscall.SIGTERM)

		var fatalServeErr error
		select {
		case sig := <-signals:
			logrus.Infof("received signal %s, shutting down order-service", sig)
		case serveErr := <-httpErrCh:
			fatalServeErr = serveErr
			logrus.Errorf("http server error: %v", serveErr)
		}

		cancel()
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer shutdownCancel()
		if shutdownErr := httpServer.Shutdown(shutdownCtx); shutdownErr != nil {
			logrus.Errorf("failed to shutdown http server gracefully: %v", shutdownErr)
		}

		kafkaDone := make(chan struct{})
		go func() {
			wg.Wait()
			close(kafkaDone)
		}()
		select {
		case <-kafkaDone:
		case <-time.After(10 * time.Second):
			logrus.Warn("timed out waiting for kafka consumer to stop")
		}

		if fatalServeErr != nil {
			os.Exit(1)
		}
	},
}

func Run() {
	if err := command.Execute(); err != nil {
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

func buildHttpServer(controller controllers.IControllerRegistry, client clients.IClientRegistry) *http.Server {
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

	router.NoRoute(func(c *gin.Context) {
		c.JSON(http.StatusNotFound, response.Response{
			Status:  constants.Error,
			Message: fmt.Sprintf("Path %s", http.StatusText(http.StatusNotFound)),
		})
	})
	router.GET("/", func(c *gin.Context) {
		c.JSON(http.StatusOK, response.Response{
			Status:  constants.Success,
			Message: "Welcome to Order Service",
		})
	})

	group := router.Group("/api/v1")
	route := routes.NewRouteRegistry(group, controller, client)
	route.Serve()

	return &http.Server{
		Addr:              fmt.Sprintf(":%d", config.Config.Port),
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
}

func corsMiddleware(allowedOrigins []string) gin.HandlerFunc {
	allowed := make(map[string]struct{}, len(allowedOrigins))
	for _, origin := range allowedOrigins {
		origin = strings.TrimSpace(origin)
		if origin != "" && origin != "*" {
			allowed[origin] = struct{}{}
		}
	}

	return func(c *gin.Context) {
		c.Writer.Header().Add("Vary", "Origin")
		origin := c.GetHeader("Origin")
		if origin != "" {
			if _, ok := allowed[origin]; ok {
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

func serveKafkaConsumer(ctx context.Context, service services.IServiceRegistry) {
	brokers := config.Config.Kafka.Brokers
	groupID := config.Config.Kafka.GroupID
	topics := config.Config.Kafka.Topics
	if len(brokers) == 0 || groupID == "" || len(topics) == 0 {
		logrus.Warn("kafka consumer skipped: brokers, groupID, or topics are not configured")
		return
	}

	kafkaConsumerConfig := sarama.NewConfig()
	if config.Config.Kafka.TimeoutInMS > 0 {
		timeout := time.Duration(config.Config.Kafka.TimeoutInMS) * time.Millisecond
		kafkaConsumerConfig.Net.DialTimeout = timeout
		kafkaConsumerConfig.Net.ReadTimeout = timeout
		kafkaConsumerConfig.Net.WriteTimeout = timeout
	}
	if config.Config.Kafka.MaxWaitTimeInMs > 0 {
		kafkaConsumerConfig.Consumer.MaxWaitTime = time.Duration(config.Config.Kafka.MaxWaitTimeInMs) * time.Millisecond
	}
	if config.Config.Kafka.MaxProcessingTimeInMs > 0 {
		kafkaConsumerConfig.Consumer.MaxProcessingTime = time.Duration(config.Config.Kafka.MaxProcessingTimeInMs) * time.Millisecond
	}
	if config.Config.Kafka.BackOffTimeInMs > 0 {
		kafkaConsumerConfig.Consumer.Retry.Backoff = time.Duration(config.Config.Kafka.BackOffTimeInMs) * time.Millisecond
	}
	kafkaConsumerConfig.Consumer.Offsets.Initial = sarama.OffsetOldest
	kafkaConsumerConfig.Consumer.Offsets.AutoCommit.Enable = true
	kafkaConsumerConfig.Consumer.Offsets.AutoCommit.Interval = 1 * time.Second
	kafkaConsumerConfig.Consumer.Group.Rebalance.GroupStrategies = []sarama.BalanceStrategy{
		sarama.NewBalanceStrategyRoundRobin(),
	}

	var (
		consumerGroup sarama.ConsumerGroup
		err           error
		retryDelay    = 2 * time.Second
	)
	for {
		consumerGroup, err = sarama.NewConsumerGroup(brokers, groupID, kafkaConsumerConfig)
		if err == nil {
			break
		}
		logrus.Errorf("failed to create consumer group (retrying in %s): %v", retryDelay, err)
		select {
		case <-ctx.Done():
			logrus.Infof("kafka consumer startup cancelled")
			return
		case <-time.After(retryDelay):
		}
		if retryDelay < 30*time.Second {
			retryDelay *= 2
			if retryDelay > 30*time.Second {
				retryDelay = 30 * time.Second
			}
		}
	}
	defer func() {
		if closeErr := consumerGroup.Close(); closeErr != nil {
			logrus.Errorf("failed to close consumer group: %v", closeErr)
		}
	}()

	consumer := kafka.NewConsumerGroup()
	kafkaRegistry := kafka2.NewKafkaRegistry(service)
	kafkaConsumer := kafka.NewKafkaConsumer(consumer, kafkaRegistry)
	kafkaConsumer.Register()

	logrus.Infof("kafka consumer started")
	for {
		err = consumerGroup.Consume(ctx, topics, consumer)
		if err != nil {
			if ctx.Err() != nil {
				break
			}
			logrus.Errorf("failed to consume: %v", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(2 * time.Second):
			}
		}

		if ctx.Err() != nil {
			break
		}
	}
	logrus.Infof("kafka consumer stopped")
}
