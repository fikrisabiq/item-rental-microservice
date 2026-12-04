package services

import (
	"context"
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

type UserService struct {
	repository repositories.IRepositoryRegistry
}

type Claims struct {
	User *dto.UserResponse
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
	user, err := u.repository.GetUser().FindByUsername(ctx, req.Username)
	if err != nil {
		return nil, err
	}

	if err = bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(req.Password)); err != nil {
		return nil, errConstant.ErrPasswordIncorrect
	}

	expirationTime := time.Now().Add(time.Duration(config.Config.JwtExpirationTime) * time.Minute).Unix()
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
			ExpiresAt: jwt.NewNumericDate(time.Unix(expirationTime, 0)),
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

func (u *UserService) isUsernameExist(ctx context.Context, username string) bool {
	user, err := u.repository.GetUser().FindByUsername(ctx, username)
	if err != nil {
		return false
	}
	return user != nil
}

func (u *UserService) isEmailExist(ctx context.Context, email string) bool {
	user, err := u.repository.GetUser().FindByEmail(ctx, email)
	if err != nil {
		return false
	}
	return user != nil
}

func (u *UserService) Register(ctx context.Context, req *dto.RegisterRequest) (*dto.RegisterResponse, error) {
	if req.Password != req.ConfirmPassword {
		return nil, errConstant.ErrPasswordDoesNotMatch
	}

	if u.isUsernameExist(ctx, req.Username) {
		return nil, errConstant.ErrUsernameExist
	}

	if u.isEmailExist(ctx, req.Email) {
		return nil, errConstant.ErrEmailExist
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	user, err := u.repository.GetUser().Register(ctx, &dto.RegisterRequest{
		Name:        req.Name,
		Username:    req.Username,
		Password:    string(hashedPassword),
		PhoneNumber: req.PhoneNumber,
		Email:       req.Email,
		RoleID:      constants.Customer,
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
		},
	}

	return response, nil
}

func (u *UserService) authorizeUserAccess(ctx context.Context, targetUUID string) error {
	userLogin, ok := ctx.Value(constants.UserLogin).(*dto.UserResponse)
	if !ok || userLogin == nil {
		return errConstant.ErrUnauthorized
	}
	if userLogin.UUID.String() != targetUUID && !strings.EqualFold(userLogin.Role, "admin") {
		return errConstant.ErrForbidden
	}
	return nil
}

func (u *UserService) Update(ctx context.Context, req *dto.UpdateRequest, userUUID string) (*dto.UserResponse, error) {
	if _, err := uuid.Parse(userUUID); err != nil {
		return nil, errConstant.ErrInvalidUUID
	}

	if err := u.authorizeUserAccess(ctx, userUUID); err != nil {
		return nil, err
	}

	user, err := u.repository.GetUser().FindByUUID(ctx, userUUID)
	if err != nil {
		return nil, err
	}

	if user.Username != req.Username && u.isUsernameExist(ctx, req.Username) {
		return nil, errConstant.ErrUsernameExist
	}

	if user.Email != req.Email && u.isEmailExist(ctx, req.Email) {
		return nil, errConstant.ErrEmailExist
	}

	var passwordPtr *string
	if req.Password != nil && *req.Password != "" {
		if req.ConfirmPassword == nil || *req.Password != *req.ConfirmPassword {
			return nil, errConstant.ErrPasswordDoesNotMatch
		}
		hashedPassword, err := bcrypt.GenerateFromPassword([]byte(*req.Password), bcrypt.DefaultCost)
		if err != nil {
			return nil, err
		}
		hashed := string(hashedPassword)
		passwordPtr = &hashed
	}

	userResult, err := u.repository.GetUser().Update(ctx, &dto.UpdateRequest{
		Name:        req.Name,
		Username:    req.Username,
		Password:    passwordPtr,
		Email:       req.Email,
		PhoneNumber: req.PhoneNumber,
	}, userUUID)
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

	data := dto.UserResponse{
		UUID:        userLogin.UUID,
		Name:        userLogin.Name,
		Username:    userLogin.Username,
		PhoneNumber: userLogin.PhoneNumber,
		Email:       userLogin.Email,
		Role:        userLogin.Role,
	}

	return &data, nil
}

func (u *UserService) GetUserByUUID(ctx context.Context, userUUID string) (*dto.UserResponse, error) {
	if _, err := uuid.Parse(userUUID); err != nil {
		return nil, errConstant.ErrInvalidUUID
	}

	if err := u.authorizeUserAccess(ctx, userUUID); err != nil {
		return nil, err
	}

	user, err := u.repository.GetUser().FindByUUID(ctx, userUUID)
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
