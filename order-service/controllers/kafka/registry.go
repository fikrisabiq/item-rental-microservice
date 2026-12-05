package kafka

import (
	kafka "order-service/controllers/kafka/payment"
	"order-service/services"
)

type Registry struct {
	payment kafka.IPaymentKafka
}

type IKafkaRegistry interface {
	GetPayment() kafka.IPaymentKafka
}

func NewKafkaRegistry(service services.IServiceRegistry) IKafkaRegistry {
	return &Registry{
		payment: kafka.NewPaymentKafka(service),
	}
}

func (r *Registry) GetPayment() kafka.IPaymentKafka {
	return r.payment
}
