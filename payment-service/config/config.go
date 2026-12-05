package config

import (
	"fmt"
	"os"
	"payment-service/common/util"
	"strings"

	"github.com/sirupsen/logrus"
)

var Config AppConfig

type AppConfig struct {
	Port                  int             `json:"port"`
	AppName               string          `json:"appName"`
	AppEnv                string          `json:"appEnv"`
	SignatureKey            string          `json:"signatureKey"`
	InternalSignatureKey    string          `json:"internalSignatureKey"`
	InternalAllowedServices []string        `json:"internalAllowedServices"`
	AllowedOrigins          []string        `json:"allowedOrigins"`
	Database              Database        `json:"database"`
	RateLimiterMaxRequest float64         `json:"rateLimiterMaxRequest"`
	RateLimiterTimeSecond int             `json:"rateLimiterTimeSecond"`
	InternalService       InternalService `json:"internalService"`
	R2                    CloudflareR2    `json:"r2"`
	Kafka                 Kafka           `json:"kafka"`
	Midtrans              Midtrans        `json:"midtrans"`
}

type Database struct {
	Host                  string `json:"host"`
	Port                  int    `json:"port"`
	Name                  string `json:"name"`
	Username              string `json:"username"`
	Password              string `json:"password"`
	SSLMode               string `json:"sslMode"`
	MaxOpenConnections    int    `json:"maxOpenConnections"`
	MaxLifeTimeConnection int    `json:"maxLifeTimeConnection"`
	MaxIdleConnections    int    `json:"maxIdleConnections"`
	MaxIdleTime           int    `json:"maxIdleTime"`
}

type InternalService struct {
	User User `json:"user"`
}

type User struct {
	Host         string `json:"host"`
	SignatureKey string `json:"signatureKey"`
}

type CloudflareR2 struct {
	AccountID       string `json:"accountID"`
	AccessKeyID     string `json:"accessKeyID"`
	SecretAccessKey string `json:"secretAccessKey"`
	BucketName      string `json:"bucketName"`
	PublicURL       string `json:"publicURL"`
}

type Kafka struct {
	Brokers     []string `json:"brokers"`
	TimeoutInMS int      `json:"timeoutInMs"`
	MaxRetry    int      `json:"maxRetry"`
	Topic       string   `json:"topic"`
}

type Midtrans struct {
	ServerKey    string `json:"serverKey"`
	IsProduction bool   `json:"isProduction"`
}

func (c AppConfig) Validate() error {
	if c.Port <= 0 || c.Port > 65535 {
		return fmt.Errorf("invalid config: port must be between 1 and 65535, got %d", c.Port)
	}
	if strings.TrimSpace(c.SignatureKey) == "" {
		return fmt.Errorf("invalid config: signatureKey is required")
	}
	return nil
}

func Init() {
	err := util.BindFromJSON(&Config, "config.json", ".")
	if err != nil {
		logrus.Infof("failed to bind config: %v", err)
		err = util.BindFromConsul(&Config, os.Getenv("CONSUL_HTTP_URL"), os.Getenv("CONSUL_HTTP_PATH"))
		if err != nil {
			panic(err)
		}
	}

	applyEnvOverrides()
	if err := Config.Validate(); err != nil {
		panic(err)
	}
}

func applyEnvOverrides() {
	if val := os.Getenv("R2_ACCOUNT_ID"); val != "" {
		Config.R2.AccountID = val
	}
	if val := os.Getenv("R2_ACCESS_KEY_ID"); val != "" {
		Config.R2.AccessKeyID = val
	}
	if val := os.Getenv("R2_SECRET_ACCESS_KEY"); val != "" {
		Config.R2.SecretAccessKey = val
	}
	if val := os.Getenv("R2_BUCKET_NAME"); val != "" {
		Config.R2.BucketName = val
	}
	if val := os.Getenv("R2_PUBLIC_URL"); val != "" {
		Config.R2.PublicURL = val
	}
}
