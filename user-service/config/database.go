package config

import (
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/sirupsen/logrus"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func buildPostgresURI(cfg Appconfig) string {
	sslMode := strings.TrimSpace(cfg.Database.SSLMode)
	if sslMode == "" {
		sslMode = "disable"
	}
	if strings.EqualFold(sslMode, "disable") && !strings.EqualFold(cfg.AppEnv, "local") {
		logrus.Warn("PostgreSQL sslMode=disable is active outside local environment")
	}

	u := &url.URL{
		Scheme: "postgresql",
		User:   url.UserPassword(cfg.Database.Username, cfg.Database.Password),
		Host:   net.JoinHostPort(cfg.Database.Host, strconv.Itoa(cfg.Database.Port)),
		Path:   "/" + cfg.Database.Name,
	}
	q := url.Values{}
	q.Set("sslmode", sslMode)
	u.RawQuery = q.Encode()
	return u.String()
}

func InitDatabase() (*gorm.DB, error) {
	config := Config
	if strings.TrimSpace(config.Database.Host) == "" || config.Database.Port <= 0 {
		return nil, fmt.Errorf("invalid database host or port")
	}
	uri := buildPostgresURI(config)

	db, err := gorm.Open(postgres.Open(uri), &gorm.Config{
		TranslateError: true,
	})
	if err != nil {
		return nil, err
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}

	sqlDB.SetMaxIdleConns(config.Database.MaxIdleConnections)
	sqlDB.SetMaxOpenConns(config.Database.MaxOpenConnections)
	sqlDB.SetConnMaxLifetime(time.Duration(config.Database.MaxLifeTimeConnection) * time.Second)
	sqlDB.SetConnMaxIdleTime(time.Duration(config.Database.MaxIdleTime) * time.Second)
	return db, nil
}
