package services

import (
	"context"
	"errors"
	"strings"
	"time"
	"user-service/config"
	"user-service/constants"
	errConstant "user-service/constants/error"
	"user-service/domain/dto"
	"user-service/repositories"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

var dummyPasswordHash = func() []byte {
	hash, _ := bcrypt.GenerateFromPassword([]byte("dummy-timing-equalization-password"), bcrypt.DefaultCost)
	return hash
}()

type UserService struct {
	repository repositories.IRepositoryRegistry
}

type Claims struct {
	User *dto.UserResponse `json:"user"`
	jwt.RegisteredClaims
}

type IUserService interface {
	Login(context.Context, *dto.LoginRequest) (*dto.LoginResponse, error)
	Register(context.Context, *dto.RegisterRequest) (*dto.RegisterResponse, error)
	Update(context.Context, *dto.UpdateRequest, string) (*dto.UserResponse, error)
	GetUserLogin(context.Context) (*dto.UserResponse, error)
	GetUserByUUID(context.Context, string) (*dto.UserResponse, error)
}

func NewUserService(repository repositories.IRepositoryRegistry) IUserService {
	return &UserService{repository: repository}
}

func (u *UserService) Login(ctx context.Context, req *dto.LoginRequest) (*dto.LoginResponse, error) {
	if config.Config.JwtSecretKey == "" {
		return nil, errConstant.ErrInternalServerError
	}

	username := strings.ToLower(strings.TrimSpace(req.Username))
	user, err := u.repository.GetUser().FindByUsername(ctx, username)
	if err != nil {
		if errors.Is(err, errConstant.ErrUserNotFound) {
			_ = bcrypt.CompareHashAndPassword(dummyPasswordHash, []byte(req.Password))
			return nil, errConstant.ErrInvalidCredentials
		}
		return nil, err
	}

	if err = bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(req.Password)); err != nil {
		return nil, errConstant.ErrInvalidCredentials
	}

	now := time.Now()
	expMinutes := config.Config.JwtExpirationTime
	if expMinutes <= 0 {
		return nil, errConstant.ErrInternalServerError
	}
	expiresAt := now.Add(time.Duration(expMinutes) * time.Minute)
	data := &dto.UserResponse{
		UUID:        user.UUID,
		Name:        user.Name,
		Username:    user.Username,
		PhoneNumber: user.PhoneNumber,
		Email:       user.Email,
		Role:        strings.ToLower(user.Role.Code),
	}

	claims := &Claims{
		User: data,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   user.UUID.String(),
			Issuer:    config.Config.AppName,
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString([]byte(config.Config.JwtSecretKey))
	if err != nil {
		return nil, err
	}

	response := &dto.LoginResponse{
		User:  *data,
		Token: tokenString,
	}

	return response, nil
}

func (u *UserService) isUsernameExist(ctx context.Context, username string) (bool, error) {
	user, err := u.repository.GetUser().FindByUsername(ctx, username)
	if err != nil {
		if errors.Is(err, errConstant.ErrUserNotFound) {
			return false, nil
		}
		return false, err
	}
	return user != nil, nil
}

func (u *UserService) isEmailExist(ctx context.Context, email string) (bool, error) {
	user, err := u.repository.GetUser().FindByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, errConstant.ErrUserNotFound) {
			return false, nil
		}
		return false, err
	}
	return user != nil, nil
}

func (u *UserService) Register(ctx context.Context, req *dto.RegisterRequest) (*dto.RegisterResponse, error) {
	if req.Password != req.ConfirmPassword {
		return nil, errConstant.ErrPasswordDoesNotMatch
	}

	name := strings.TrimSpace(req.Name)
	username := strings.ToLower(strings.TrimSpace(req.Username))
	email := strings.ToLower(strings.TrimSpace(req.Email))
	phoneNumber := strings.TrimSpace(req.PhoneNumber)

	usernameExist, err := u.isUsernameExist(ctx, username)
	if err != nil {
		return nil, err
	}
	if usernameExist {
		return nil, errConstant.ErrUsernameExist
	}

	emailExist, err := u.isEmailExist(ctx, email)
	if err != nil {
		return nil, err
	}
	if emailExist {
		return nil, errConstant.ErrEmailExist
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		if errors.Is(err, bcrypt.ErrPasswordTooLong) {
			return nil, errConstant.ErrPasswordTooLong
		}
		return nil, err
	}

	customerRole, err := u.repository.GetUser().FindRoleByCode(ctx, constants.CustomerRoleCode)
	if err != nil {
		return nil, err
	}

	user, err := u.repository.GetUser().Register(ctx, &dto.RegisterRequest{
		Name:        name,
		Username:    username,
		Password:    string(hashedPassword),
		PhoneNumber: phoneNumber,
		Email:       email,
		RoleID:      customerRole.ID,
	})
	if err != nil {
		return nil, err
	}

	response := &dto.RegisterResponse{
		User: dto.UserResponse{
			UUID:        user.UUID,
			Name:        user.Name,
			Username:    user.Username,
			PhoneNumber: user.PhoneNumber,
			Email:       user.Email,
			Role:        strings.ToLower(user.Role.Code),
		},
	}

	return response, nil
}

func (u *UserService) authorizeUserAccess(ctx context.Context, targetUUID string) error {
	userLogin, ok := ctx.Value(constants.UserLogin).(*dto.UserResponse)
	if !ok || userLogin == nil {
		return errConstant.ErrUnauthorized
	}
	if userLogin.UUID.String() == targetUUID {
		return nil
	}
	if !strings.EqualFold(userLogin.Role, constants.AdminRoleCode) {
		return errConstant.ErrForbidden
	}
	// Re-verify live admin role in DB so demoted admins cannot rely on stale JWT claims.
	if u.repository != nil {
		caller, err := u.repository.GetUser().FindByUUID(ctx, userLogin.UUID.String())
		if err != nil {
			if errors.Is(err, errConstant.ErrUserNotFound) {
				return errConstant.ErrUnauthorized
			}
			return err
		}
		if !strings.EqualFold(caller.Role.Code, constants.AdminRoleCode) {
			return errConstant.ErrForbidden
		}
	}
	return nil
}

func (u *UserService) Update(ctx context.Context, req *dto.UpdateRequest, userUUID string) (*dto.UserResponse, error) {
	parsedUUID, err := uuid.Parse(strings.TrimSpace(userUUID))
	if err != nil {
		return nil, errConstant.ErrInvalidUUID
	}
	canonicalUUID := parsedUUID.String()

	if err := u.authorizeUserAccess(ctx, canonicalUUID); err != nil {
		return nil, err
	}

	user, err := u.repository.GetUser().FindByUUID(ctx, canonicalUUID)
	if err != nil {
		return nil, err
	}

	name := strings.TrimSpace(req.Name)
	username := strings.ToLower(strings.TrimSpace(req.Username))
	email := strings.ToLower(strings.TrimSpace(req.Email))
	phoneNumber := strings.TrimSpace(req.PhoneNumber)

	if !strings.EqualFold(user.Username, username) {
		usernameExist, checkErr := u.isUsernameExist(ctx, username)
		if checkErr != nil {
			return nil, checkErr
		}
		if usernameExist {
			return nil, errConstant.ErrUsernameExist
		}
	}

	if !strings.EqualFold(user.Email, email) {
		emailExist, checkErr := u.isEmailExist(ctx, email)
		if checkErr != nil {
			return nil, checkErr
		}
		if emailExist {
			return nil, errConstant.ErrEmailExist
		}
	}

	var passwordPtr *string
	if req.Password != nil && *req.Password != "" {
		if req.ConfirmPassword == nil || *req.Password != *req.ConfirmPassword {
			return nil, errConstant.ErrPasswordDoesNotMatch
		}
		hashedPassword, err := bcrypt.GenerateFromPassword([]byte(*req.Password), bcrypt.DefaultCost)
		if err != nil {
			if errors.Is(err, bcrypt.ErrPasswordTooLong) {
				return nil, errConstant.ErrPasswordTooLong
			}
			return nil, err
		}
		hashed := string(hashedPassword)
		passwordPtr = &hashed
	} else if req.ConfirmPassword != nil && *req.ConfirmPassword != "" {
		return nil, errConstant.ErrPasswordDoesNotMatch
	}

	userResult, err := u.repository.GetUser().Update(ctx, &dto.UpdateRequest{
		Name:        name,
		Username:    username,
		Password:    passwordPtr,
		Email:       email,
		PhoneNumber: phoneNumber,
	}, canonicalUUID)
	if err != nil {
		return nil, err
	}

	data := dto.UserResponse{
		UUID:        userResult.UUID,
		Name:        userResult.Name,
		Username:    userResult.Username,
		PhoneNumber: userResult.PhoneNumber,
		Email:       userResult.Email,
		Role:        strings.ToLower(userResult.Role.Code),
	}

	return &data, nil
}

func (u *UserService) GetUserLogin(ctx context.Context) (*dto.UserResponse, error) {
	userLogin, ok := ctx.Value(constants.UserLogin).(*dto.UserResponse)
	if !ok || userLogin == nil {
		return nil, errConstant.ErrUnauthorized
	}

	user, err := u.repository.GetUser().FindByUUID(ctx, userLogin.UUID.String())
	if err != nil {
		return nil, err
	}

	data := dto.UserResponse{
		UUID:        user.UUID,
		Name:        user.Name,
		Username:    user.Username,
		PhoneNumber: user.PhoneNumber,
		Email:       user.Email,
		Role:        strings.ToLower(user.Role.Code),
	}

	return &data, nil
}

func (u *UserService) GetUserByUUID(ctx context.Context, userUUID string) (*dto.UserResponse, error) {
	parsedUUID, err := uuid.Parse(strings.TrimSpace(userUUID))
	if err != nil {
		return nil, errConstant.ErrInvalidUUID
	}
	canonicalUUID := parsedUUID.String()

	if err := u.authorizeUserAccess(ctx, canonicalUUID); err != nil {
		return nil, err
	}

	user, err := u.repository.GetUser().FindByUUID(ctx, canonicalUUID)
	if err != nil {
		return nil, err
	}

	data := dto.UserResponse{
		UUID:        user.UUID,
		Name:        user.Name,
		Username:    user.Username,
		PhoneNumber: user.PhoneNumber,
		Email:       user.Email,
		Role:        strings.ToLower(user.Role.Code),
	}

	return &data, nil
}
