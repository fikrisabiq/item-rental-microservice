package services

import (
	clients "payment-service/clients/midtrans"
	"payment-service/common/r2"
	"payment-service/controllers/kafka"
	"payment-service/repositories"
	services "payment-service/services/payment"
)

type Registry struct {
	payment services.IPaymentService
}

type IServiceRegistry interface {
	GetPayment() services.IPaymentService
}

func NewServiceRegistry(
	repository repositories.IRepositoryRegistry,
	r2Client r2.IR2Client,
	kafka kafka.IKafkaRegistry,
	midtrans clients.IMidtransClient,
) IServiceRegistry {
	return &Registry{
		payment: services.NewPaymentService(repository, r2Client, kafka, midtrans),
	}
}

func (r *Registry) GetPayment() services.IPaymentService {
	return r.payment
}
