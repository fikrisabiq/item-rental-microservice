package repositories

import (
	"gorm.io/gorm"
	orderRepo "order-service/repositories/order"
	orderHistoryRepo "order-service/repositories/orderhistory"
	orderItemRepo "order-service/repositories/orderitem"
)

type Registry struct {
	db           *gorm.DB
	order        orderRepo.IOrderRepository
	orderItem    orderItemRepo.IOrderItemRepository
	orderHistory orderHistoryRepo.IOrderHistoryRepository
}

type IRepositoryRegistry interface {
	GetOrder() orderRepo.IOrderRepository
	GetOrderItem() orderItemRepo.IOrderItemRepository
	GetOrderHistory() orderHistoryRepo.IOrderHistoryRepository
	GetTx() *gorm.DB
}

func NewRepositoryRegistry(db *gorm.DB) IRepositoryRegistry {
	return &Registry{
		db:           db,
		order:        orderRepo.NewOrderRepository(db),
		orderItem:    orderItemRepo.NewOrderItemRepository(db),
		orderHistory: orderHistoryRepo.NewOrderHistoryRepository(db),
	}
}

func (r *Registry) GetOrder() orderRepo.IOrderRepository {
	return r.order
}

func (r *Registry) GetOrderItem() orderItemRepo.IOrderItemRepository {
	return r.orderItem
}

func (r *Registry) GetOrderHistory() orderHistoryRepo.IOrderHistoryRepository {
	return r.orderHistory
}

func (r *Registry) GetTx() *gorm.DB {
	return r.db
}
