package repositories

import (
	"gorm.io/gorm"
	repositories "payment-service/repositories/payment"
	repositories2 "payment-service/repositories/paymenthistory"
)

type Registry struct {
	db             *gorm.DB
	payment        repositories.IPaymentRepository
	paymentHistory repositories2.IPaymentHistoryRepository
}

type IRepositoryRegistry interface {
	GetPayment() repositories.IPaymentRepository
	GetPaymentHistory() repositories2.IPaymentHistoryRepository
	GetTx() *gorm.DB
}

func NewRepositoryRegistry(db *gorm.DB) IRepositoryRegistry {
	return &Registry{
		db:             db,
		payment:        repositories.NewPaymentRepository(db),
		paymentHistory: repositories2.NewPaymentHistoryRepository(db),
	}
}

func (r *Registry) GetPayment() repositories.IPaymentRepository {
	return r.payment
}

func (r *Registry) GetPaymentHistory() repositories2.IPaymentHistoryRepository {
	return r.paymentHistory
}

func (r *Registry) GetTx() *gorm.DB {
	return r.db
}
