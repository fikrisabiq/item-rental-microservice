package repositories

import (
	repositories "user-service/repositories/user"

	"gorm.io/gorm"
)

type Registry struct {
	user repositories.IUserRepository
}

type IRepositoryRegistry interface {
	GetUser() repositories.IUserRepository
}

func NewRepositoryRegistry(db *gorm.DB) IRepositoryRegistry {
	return &Registry{
		user: repositories.NewUserRepository(db),
	}
}

func (r *Registry) GetUser() repositories.IUserRepository {
	return r.user
}
