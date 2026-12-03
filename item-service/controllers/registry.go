package controllers

import (
	categoryController "item-service/controllers/category"
	itemController "item-service/controllers/item"
	"item-service/services"
)

type Registry struct {
	service services.IServiceRegistry
}

type IControllerRegistry interface {
	GetCategory() categoryController.ICategoryController
	GetItem() itemController.IItemController
}

func NewControllerRegistry(service services.IServiceRegistry) IControllerRegistry {
	return &Registry{service: service}
}

func (r *Registry) GetCategory() categoryController.ICategoryController {
	return categoryController.NewCategoryController(r.service)
}

func (r *Registry) GetItem() itemController.IItemController {
	return itemController.NewItemController(r.service)
}
