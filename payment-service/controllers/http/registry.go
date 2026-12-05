package controllers

import (
	controllers "payment-service/controllers/http/payment"
	"payment-service/services"
)

type Registry struct {
	payment controllers.IPaymentController
}

type IControllerRegistry interface {
	GetPayment() controllers.IPaymentController
}

func NewControllerRegistry(service services.IServiceRegistry) IControllerRegistry {
	return &Registry{
		payment: controllers.NewPaymentController(service),
	}
}

func (r *Registry) GetPayment() controllers.IPaymentController {
	return r.payment
}
