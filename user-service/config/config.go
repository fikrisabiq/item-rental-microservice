package config

import (
	"fmt"
	"os"
	"strings"
	"user-service/common/util"

	"github.com/sirupsen/logrus"
	_ "github.com/spf13/viper/remote"
)

var Config Appconfig

type Appconfig struct {
	Port                  int      `json:"port"`
	AppName               string   `json:"appName"`
	AppEnv                string   `json:"appEnv"`
	SignatureKey          string   `json:"signatureKey"`
	SeedAdminPassword     string   `json:"seedAdminPassword"`
	AllowedOrigins        []string `json:"allowedOrigins"`
	Database              Database `json:"database"`
	RateLimiterMaxRequest float64  `json:"rateLimiterMaxRequest"`
	RateLimiterTimeSecond int      `json:"rateLimiterTimeSecond"`
	JwtSecretKey          string   `json:"jwtSecretKey"`
	JwtExpirationTime     int      `json:"jwtExpirationTime"`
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

func (c Appconfig) Validate() error {
	if c.Port <= 0 || c.Port > 65535 {
		return fmt.Errorf("invalid config: port must be between 1 and 65535, got %d", c.Port)
	}
	if strings.TrimSpace(c.JwtSecretKey) == "" {
		return fmt.Errorf("invalid config: jwtSecretKey is required")
	}
	if c.JwtExpirationTime <= 0 {
		return fmt.Errorf("invalid config: jwtExpirationTime must be greater than 0, got %d", c.JwtExpirationTime)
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
		err := util.BindFromConsul(&Config, os.Getenv("CONSUL_HTTP_URL"), os.Getenv("CONSUL_HTTP_PATH"))
		if err != nil {
			panic(err)
		}
	}
	if err := Config.Validate(); err != nil {
		panic(err)
	}
}
