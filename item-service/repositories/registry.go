package repositories

import (
	categoryRepo "item-service/repositories/category"
	itemRepo "item-service/repositories/item"

	"gorm.io/gorm"
)

type Registry struct {
	db *gorm.DB
}

type IRepositoryRegistry interface {
	GetCategory() categoryRepo.ICategoryRepository
	GetItem() itemRepo.IItemRepository
}

func NewRepositoryRegistry(db *gorm.DB) IRepositoryRegistry {
	return &Registry{db: db}
}

func (r *Registry) GetCategory() categoryRepo.ICategoryRepository {
	return categoryRepo.NewCategoryRepository(r.db)
}

func (r *Registry) GetItem() itemRepo.IItemRepository {
	return itemRepo.NewItemRepository(r.db)
}
