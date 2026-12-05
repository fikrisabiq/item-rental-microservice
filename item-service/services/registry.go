package services

import (
	"item-service/common/r2"
	"item-service/repositories"
	categoryService "item-service/services/category"
	itemService "item-service/services/item"
)

type Registry struct {
	category categoryService.ICategoryService
	item     itemService.IItemService
}

type IServiceRegistry interface {
	GetCategory() categoryService.ICategoryService
	GetItem() itemService.IItemService
}

func NewServiceRegistry(repository repositories.IRepositoryRegistry, r2Client r2.IR2Client) IServiceRegistry {
	return &Registry{
		category: categoryService.NewCategoryService(repository),
		item:     itemService.NewItemService(repository, r2Client),
	}
}

func (r *Registry) GetCategory() categoryService.ICategoryService {
	return r.category
}

func (r *Registry) GetItem() itemService.IItemService {
	return r.item
}
