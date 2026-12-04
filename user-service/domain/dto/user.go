package dto

import "github.com/google/uuid"

type LoginRequest struct {
	Username string `json:"username" validate:"required"`
	Password string `json:"password" validate:"required"`
}

type UserResponse struct {
	UUID        uuid.UUID `json:"uuid"`
	Name        string    `json:"name"`
	Username    string    `json:"username"`
	Email       string    `json:"email"`
	Role        string    `json:"role,omitempty"`
	PhoneNumber string    `json:"phoneNumber"`
}

type LoginResponse struct {
	User  UserResponse `json:"user"`
	Token string       `json:"token"`
}

type RegisterRequest struct {
	Name            string `json:"name" validate:"required,max=100"`
	Username        string `json:"username" validate:"required,max=20"`
	Password        string `json:"password" validate:"required,min=6,max=72"`
	ConfirmPassword string `json:"confirmPassword" validate:"required,min=6,max=72"`
	Email           string `json:"email" validate:"required,email,max=100"`
	PhoneNumber     string `json:"phoneNumber" validate:"required,max=15"`
	RoleID          uint   `json:"-"`
}

type RegisterResponse struct {
	User UserResponse `json:"user"`
}

type UpdateRequest struct {
	Name            string  `json:"name" validate:"required,max=100"`
	Username        string  `json:"username" validate:"required,max=20"`
	Password        *string `json:"password,omitempty" validate:"omitempty,min=6,max=72"`
	ConfirmPassword *string `json:"confirmPassword,omitempty" validate:"omitempty,min=6,max=72"`
	Email           string  `json:"email" validate:"required,email,max=100"`
	PhoneNumber     string  `json:"phoneNumber" validate:"required,max=15"`
}
