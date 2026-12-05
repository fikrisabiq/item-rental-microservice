package repositories

import (
	categoryRepo "item-service/repositories/category"
	itemRepo "item-service/repositories/item"

	"gorm.io/gorm"
)

type Registry struct {
	category categoryRepo.ICategoryRepository
	item     itemRepo.IItemRepository
}

type IRepositoryRegistry interface {
	GetCategory() categoryRepo.ICategoryRepository
	GetItem() itemRepo.IItemRepository
}

func NewRepositoryRegistry(db *gorm.DB) IRepositoryRegistry {
	return &Registry{
		category: categoryRepo.NewCategoryRepository(db),
		item:     itemRepo.NewItemRepository(db),
	}
}

func (r *Registry) GetCategory() categoryRepo.ICategoryRepository {
	return r.category
}

func (r *Registry) GetItem() itemRepo.IItemRepository {
	return r.item
}
