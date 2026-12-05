package controllers

import (
	controllers "order-service/controllers/http/order"
	"order-service/services"
)

type Registry struct {
	order controllers.IOrderController
}

type IControllerRegistry interface {
	GetOrder() controllers.IOrderController
}

func NewControllerRegistry(service services.IServiceRegistry) IControllerRegistry {
	return &Registry{
		order: controllers.NewOrderController(service),
	}
}

func (r *Registry) GetOrder() controllers.IOrderController {
	return r.order
}
