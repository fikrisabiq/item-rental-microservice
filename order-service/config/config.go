package config

import (
	"fmt"
	"order-service/common/util"
	"os"
	"strings"

	"github.com/sirupsen/logrus"
)

var Config AppConfig

type AppConfig struct {
	Port                  int             `json:"port"`
	AppName               string          `json:"appName"`
	AppEnv                string          `json:"appEnv"`
	SignatureKey          string          `json:"signatureKey"`
	AllowedOrigins        []string        `json:"allowedOrigins"`
	Database              Database        `json:"database"`
	RateLimiterMaxRequest float64         `json:"rateLimiterMaxRequest"`
	RateLimiterTimeSecond int             `json:"rateLimiterTimeSecond"`
	InternalService       InternalService `json:"internalService"`
	Kafka                 Kafka           `json:"kafka"`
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
	User    User    `json:"user"`
	Item    Item    `json:"item"`
	Payment Payment `json:"payment"`
}

type User struct {
	Host         string `json:"host"`
	SignatureKey string `json:"signatureKey"`
}

type Item struct {
	Host                 string `json:"host"`
	SignatureKey         string `json:"signatureKey"`
	InternalSignatureKey string `json:"internalSignatureKey"`
}

type Payment struct {
	Host                 string `json:"host"`
	SignatureKey         string `json:"signatureKey"`
	InternalSignatureKey string `json:"internalSignatureKey"`
}

type Kafka struct {
	Brokers               []string `json:"brokers"`
	TimeoutInMS           int      `json:"timeoutInMs"`
	MaxRetry              int      `json:"maxRetry"`
	Topics                []string `json:"topics"`
	GroupID               string   `json:"groupID"`
	MaxWaitTimeInMs       int      `json:"maxWaitTimeInMs"`
	MaxProcessingTimeInMs int      `json:"maxProcessingTimeInMs"`
	BackOffTimeInMs       int      `json:"backOffTimeInMs"`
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
	if err := Config.Validate(); err != nil {
		panic(err)
	}
}
