package services

import (
	"item-service/common/r2"
	"item-service/repositories"
	categoryService "item-service/services/category"
	itemService "item-service/services/item"
)

type Registry struct {
	repository repositories.IRepositoryRegistry
	r2         r2.IR2Client
}

type IServiceRegistry interface {
	GetCategory() categoryService.ICategoryService
	GetItem() itemService.IItemService
}

func NewServiceRegistry(repository repositories.IRepositoryRegistry, r2Client r2.IR2Client) IServiceRegistry {
	return &Registry{
		repository: repository,
		r2:         r2Client,
	}
}

func (r *Registry) GetCategory() categoryService.ICategoryService {
	return categoryService.NewCategoryService(r.repository)
}

func (r *Registry) GetItem() itemService.IItemService {
	return itemService.NewItemService(r.repository, r.r2)
}
