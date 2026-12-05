package seeder

import (
	"os"
	"strings"
	"user-service/config"
	"user-service/constants"
	"user-service/domain/models"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

func RunUserSeeder(db *gorm.DB) {
	var existingCount int64
	if err := db.Model(&models.User{}).
		Where("LOWER(username) = ? OR LOWER(email) = ?", "admin", "admin@gmail.com").
		Count(&existingCount).Error; err != nil {
		logrus.Errorf("failed to check existing admin user: %v", err)
		panic(err)
	}
	if existingCount > 0 {
		logrus.Infof("admin user already exists; skipping admin user seeder")
		return
	}

	adminPassword := strings.TrimSpace(os.Getenv("SEED_ADMIN_PASSWORD"))
	if adminPassword == "" {
		adminPassword = strings.TrimSpace(config.Config.SeedAdminPassword)
	}
	if adminPassword == "" {
		if !strings.EqualFold(config.Config.AppEnv, "local") {
			logrus.Warn("SEED_ADMIN_PASSWORD is not set; skipping admin user seeder")
			return
		}
		adminPassword = "admin123"
	}

	password, err := bcrypt.GenerateFromPassword([]byte(adminPassword), bcrypt.DefaultCost)
	if err != nil {
		logrus.Errorf("failed to hash seed admin password: %v", err)
		panic(err)
	}
	var adminRole models.Role
	if err := db.Where("code = ?", constants.AdminRoleCode).First(&adminRole).Error; err != nil {
		logrus.Errorf("failed to find admin role: %v", err)
		panic(err)
	}

	user := models.User{
		UUID:        uuid.New(),
		Name:        "Administrator",
		Username:    "admin",
		Password:    string(password),
		PhoneNumber: "085712345678",
		Email:       "admin@gmail.com",
		RoleID:      adminRole.ID,
	}

	if err := db.Create(&user).Error; err != nil {
		logrus.Errorf("failed to seed user: %v", err)
		panic(err)
	}
	logrus.Infof("user %s successfully seeded", user.Username)
}
