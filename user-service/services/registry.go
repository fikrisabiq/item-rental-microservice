package services

import (
	"user-service/repositories"
	services "user-service/services/user"
)

type Registry struct {
	user services.IUserService
}

type IServiceRegistry interface {
	GetUser() services.IUserService
}

func NewServiceRegistry(repository repositories.IRepositoryRegistry) IServiceRegistry {
	return &Registry{
		user: services.NewUserService(repository),
	}
}

func (r *Registry) GetUser() services.IUserService {
	return r.user
}
