package repositories

import (
	"context"
	"errors"
	"strings"
	errWrap "user-service/common/error"
	errConstant "user-service/constants/error"
	"user-service/domain/dto"
	"user-service/domain/models"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

type UserRepository struct {
	db *gorm.DB
}

type IUserRepository interface {
	Register(context.Context, *dto.RegisterRequest) (*models.User, error)
	Update(context.Context, *dto.UpdateRequest, string) (*models.User, error)
	FindByUsername(context.Context, string) (*models.User, error)
	FindByEmail(context.Context, string) (*models.User, error)
	FindByUUID(context.Context, string) (*models.User, error)
	FindRoleByCode(context.Context, string) (*models.Role, error)
}

func NewUserRepository(db *gorm.DB) IUserRepository {
	return &UserRepository{db: db}
}

func (r *UserRepository) Register(ctx context.Context, req *dto.RegisterRequest) (*models.User, error) {
	user := models.User{
		UUID:        uuid.New(),
		Name:        req.Name,
		Username:    req.Username,
		Password:    req.Password,
		PhoneNumber: req.PhoneNumber,
		Email:       req.Email,
		RoleID:      req.RoleID,
	}

	err := r.db.WithContext(ctx).Create(&user).Error
	if err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			if _, findErr := r.FindByUsername(ctx, req.Username); findErr == nil {
				return nil, errConstant.ErrUsernameExist
			}
			if _, findErr := r.FindByEmail(ctx, req.Email); findErr == nil {
				return nil, errConstant.ErrEmailExist
			}
		}
		logrus.Errorf("user register query failed: %v", err)
		return nil, errWrap.WrapError(errConstant.ErrSQLError)
	}

	return r.FindByUUID(ctx, user.UUID.String())
}

func (r *UserRepository) Update(ctx context.Context, req *dto.UpdateRequest, uuidString string) (*models.User, error) {
	parsedUUID, err := uuid.Parse(uuidString)
	if err != nil {
		return nil, errConstant.ErrInvalidUUID
	}
	canonicalUUID := parsedUUID.String()

	updates := map[string]any{
		"name":         req.Name,
		"username":     req.Username,
		"phone_number": req.PhoneNumber,
		"email":        req.Email,
	}
	if req.Password != nil && *req.Password != "" {
		updates["password"] = *req.Password
	}

	result := r.db.WithContext(ctx).
		Model(&models.User{}).
		Where("uuid = ?", canonicalUUID).
		Updates(updates)
	if result.Error != nil {
		if errors.Is(result.Error, gorm.ErrDuplicatedKey) {
			if existing, findErr := r.FindByUsername(ctx, req.Username); findErr == nil && existing.UUID.String() != canonicalUUID {
				return nil, errConstant.ErrUsernameExist
			}
			if existing, findErr := r.FindByEmail(ctx, req.Email); findErr == nil && existing.UUID.String() != canonicalUUID {
				return nil, errConstant.ErrEmailExist
			}
		}
		logrus.Errorf("user update query failed for uuid %s: %v", canonicalUUID, result.Error)
		return nil, errWrap.WrapError(errConstant.ErrSQLError)
	}
	if result.RowsAffected == 0 {
		return nil, errConstant.ErrUserNotFound
	}

	return r.FindByUUID(ctx, canonicalUUID)
}
func (r *UserRepository) FindByUsername(ctx context.Context, username string) (*models.User, error) {
	var user models.User

	err := r.db.WithContext(ctx).
		Preload("Role").
		Where("LOWER(username) = LOWER(?)", username).
		First(&user).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errConstant.ErrUserNotFound
		}
		logrus.Errorf("user find by username query failed: %v", err)
		return nil, errWrap.WrapError(errConstant.ErrSQLError)
	}

	return &user, nil
}
func (r *UserRepository) FindByEmail(ctx context.Context, email string) (*models.User, error) {
	var user models.User

	err := r.db.WithContext(ctx).
		Preload("Role").
		Where("LOWER(email) = LOWER(?)", email).
		First(&user).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errConstant.ErrUserNotFound
		}
		logrus.Errorf("user find by email query failed: %v", err)
		return nil, errWrap.WrapError(errConstant.ErrSQLError)
	}

	return &user, nil
}
func (r *UserRepository) FindByUUID(ctx context.Context, userUUID string) (*models.User, error) {
	parsed, err := uuid.Parse(strings.TrimSpace(userUUID))
	if err != nil {
		return nil, errConstant.ErrInvalidUUID
	}
	var user models.User

	err = r.db.WithContext(ctx).
		Preload("Role").
		Where("uuid = ?", parsed.String()).
		First(&user).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errConstant.ErrUserNotFound
		}
		logrus.Errorf("user find by uuid query failed: %v", err)
		return nil, errWrap.WrapError(errConstant.ErrSQLError)
	}

	return &user, nil
}

func (r *UserRepository) FindRoleByCode(ctx context.Context, code string) (*models.Role, error) {
	var role models.Role

	err := r.db.WithContext(ctx).
		Where("code = ?", code).
		First(&role).Error
	if err != nil {
		logrus.Errorf("role find by code query failed: %v", err)
		return nil, errWrap.WrapError(errConstant.ErrSQLError)
	}

	return &role, nil
}
