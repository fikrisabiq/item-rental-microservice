package services

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"order-service/clients"
	itemClient "order-service/clients/item"
	paymentClient "order-service/clients/payment"
	userClient "order-service/clients/user"
	"order-service/constants"
	errOrder "order-service/constants/error/order"
	"order-service/domain/dto"
	"order-service/domain/models"
	"order-service/repositories"
	orderRepo "order-service/repositories/order"
	orderHistoryRepo "order-service/repositories/orderhistory"
	orderItemRepo "order-service/repositories/orderitem"
)

type fakeOrderRepo struct {
	orderRepo.IOrderRepository
	order         *models.Order
	updatedFields map[string]any
}

func (f *fakeOrderRepo) FindByUUIDForUpdate(_ context.Context, _ *gorm.DB, _ string) (*models.Order, error) {
	cp := *f.order
	return &cp, nil
}

func (f *fakeOrderRepo) UpdateFields(_ context.Context, _ *gorm.DB, fields map[string]any, _ uuid.UUID) error {
	f.updatedFields = make(map[string]any, len(fields))
	for k, v := range fields {
		f.updatedFields[k] = v
	}
	if st, ok := fields["status"].(constants.OrderStatus); ok {
		f.order.Status = st
	}
	if paid, ok := fields["is_paid"].(bool); ok {
		f.order.IsPaid = paid
	}
	if restored, ok := fields["stock_restored"].(bool); ok {
		f.order.StockRestored = restored
	}
	if pid, ok := fields["payment_id"].(uuid.UUID); ok {
		f.order.PaymentID = pid
	}
	if paidAt, ok := fields["paid_at"].(*time.Time); ok {
		f.order.PaidAt = paidAt
	}
	return nil
}

type fakeOrderItemRepo struct {
	orderItemRepo.IOrderItemRepository
	items []models.OrderItem
}

func (f *fakeOrderItemRepo) FindByOrderIDWithTx(_ context.Context, _ *gorm.DB, _ uint) ([]models.OrderItem, error) {
	return f.items, nil
}

type fakeOrderHistoryRepo struct {
	statuses []constants.OrderStatusString
}

func (f *fakeOrderHistoryRepo) Create(_ context.Context, _ *gorm.DB, param *dto.OrderHistoryRequest) error {
	f.statuses = append(f.statuses, param.Status)
	return nil
}

type fakeOrderRepoRegistry struct {
	order   *fakeOrderRepo
	item    *fakeOrderItemRepo
	history *fakeOrderHistoryRepo
}

func (r *fakeOrderRepoRegistry) GetOrder() orderRepo.IOrderRepository             { return r.order }
func (r *fakeOrderRepoRegistry) GetOrderItem() orderItemRepo.IOrderItemRepository { return r.item }
func (r *fakeOrderRepoRegistry) GetOrderHistory() orderHistoryRepo.IOrderHistoryRepository {
	return r.history
}
func (r *fakeOrderRepoRegistry) GetTx() *gorm.DB { return nil }

type fakeItemClient struct {
	adjustErr error
	calls     int
	onAdjust  func(*dto.AdjustItemStockRequest)
}

func (f *fakeItemClient) GetItemByUUID(_ context.Context, _ uuid.UUID) (*itemClient.ItemData, error) {
	return nil, nil
}

func (f *fakeItemClient) AdjustStock(_ context.Context, req *dto.AdjustItemStockRequest) error {
	f.calls++
	if f.onAdjust != nil {
		f.onAdjust(req)
	}
	return f.adjustErr
}

type fakeClientRegistry struct {
	item itemClient.IItemClient
}

func (r *fakeClientRegistry) GetUser() userClient.IUserClient          { return nil }
func (r *fakeClientRegistry) GetPayment() paymentClient.IPaymentClient { return nil }
func (r *fakeClientRegistry) GetItem() itemClient.IItemClient          { return r.item }

var _ clients.IClientRegistry = (*fakeClientRegistry)(nil)
var _ repositories.IRepositoryRegistry = (*fakeOrderRepoRegistry)(nil)

func TestHandlePaymentLateSettlementStockConflictPersistsPaidStatus(t *testing.T) {
	orderUUID := uuid.New()
	paymentUUID := uuid.New()
	paidAt := time.Now().UTC()

	oRepo := &fakeOrderRepo{
		order: &models.Order{
			ID:            10,
			UUID:          orderUUID,
			Status:        constants.Expired,
			IsPaid:        false,
			StockRestored: true,
		},
	}
	iRepo := &fakeOrderItemRepo{
		items: []models.OrderItem{{OrderID: 10, ItemID: uuid.New(), Quantity: 1}},
	}
	hRepo := &fakeOrderHistoryRepo{}
	ic := &fakeItemClient{adjustErr: errOrder.ErrItemOutOfStock}

	svc := &OrderService{
		repository: &fakeOrderRepoRegistry{order: oRepo, item: iRepo, history: hRepo},
		client:     &fakeClientRegistry{item: ic},
		txRunner:   func(fn func(*gorm.DB) error) error { return fn(nil) },
	}

	err := svc.HandlePayment(context.Background(), &dto.PaymentData{
		OrderID:   orderUUID,
		PaymentID: paymentUUID,
		Status:    constants.SettlementPaymentStatus,
		PaidAt:    &paidAt,
	})
	if err != nil {
		t.Fatalf("expected nil error on permanent late-settlement stock conflict, got %v", err)
	}
	if oRepo.order.Status != constants.PaymentSuccess || !oRepo.order.IsPaid {
		t.Fatalf("expected order to be persisted as paid (PaymentSuccess, is_paid=true), got status=%v is_paid=%v",
			oRepo.order.Status, oRepo.order.IsPaid)
	}
	if !oRepo.order.StockRestored {
		t.Fatal("expected stock_restored to remain true for manual reconciliation when re-deduction conflicted")
	}
	if len(hRepo.statuses) != 1 || hRepo.statuses[0] != constants.PaymentSuccess.GetStatusString() {
		t.Fatalf("expected payment-success order history entry, got %v", hRepo.statuses)
	}

	// Replayed settlement once stock becomes available reconciles stock_restored -> false.
	ic.adjustErr = nil
	if err := svc.HandlePayment(context.Background(), &dto.PaymentData{
		OrderID:   orderUUID,
		PaymentID: paymentUUID,
		Status:    constants.SettlementPaymentStatus,
		PaidAt:    &paidAt,
	}); err != nil {
		t.Fatalf("expected reconciliation retry to succeed, got %v", err)
	}
	if oRepo.order.StockRestored {
		t.Fatal("expected stock_restored to become false after stock re-deduction succeeded")
	}
}

func TestHandlePaymentLateSettlementTransientErrorRetries(t *testing.T) {
	orderUUID := uuid.New()
	paidAt := time.Now().UTC()

	oRepo := &fakeOrderRepo{
		order: &models.Order{
			ID:            11,
			UUID:          orderUUID,
			Status:        constants.Expired,
			IsPaid:        false,
			StockRestored: true,
		},
	}
	iRepo := &fakeOrderItemRepo{
		items: []models.OrderItem{{OrderID: 11, ItemID: uuid.New(), Quantity: 1}},
	}
	hRepo := &fakeOrderHistoryRepo{}
	transientErr := errors.New("connection refused")
	ic := &fakeItemClient{adjustErr: transientErr}

	svc := &OrderService{
		repository: &fakeOrderRepoRegistry{order: oRepo, item: iRepo, history: hRepo},
		client:     &fakeClientRegistry{item: ic},
		txRunner:   func(fn func(*gorm.DB) error) error { return fn(nil) },
	}

	err := svc.HandlePayment(context.Background(), &dto.PaymentData{
		OrderID:   orderUUID,
		PaymentID: uuid.New(),
		Status:    constants.SettlementPaymentStatus,
		PaidAt:    &paidAt,
	})
	if !errors.Is(err, transientErr) {
		t.Fatalf("expected transient error to propagate for Kafka retry, got %v", err)
	}
	if oRepo.order.Status != constants.Expired || oRepo.order.IsPaid {
		t.Fatalf("expected order to remain Expired/unpaid on transient error, got status=%v is_paid=%v",
			oRepo.order.Status, oRepo.order.IsPaid)
	}
}

func TestHandlePaymentCallsAdjustStockOutsideTxAndHandlesCancelStatus(t *testing.T) {
	orderUUID := uuid.New()
	var inTx bool
	var adjustCalledInTx bool
	var gotKey string

	oRepo := &fakeOrderRepo{
		order: &models.Order{
			ID:            12,
			UUID:          orderUUID,
			Status:        constants.Pending,
			IsPaid:        false,
			StockRestored: false,
		},
	}
	iRepo := &fakeOrderItemRepo{
		items: []models.OrderItem{{OrderID: 12, ItemID: uuid.New(), Quantity: 2}},
	}
	hRepo := &fakeOrderHistoryRepo{}
	ic := &fakeItemClient{
		onAdjust: func(req *dto.AdjustItemStockRequest) {
			adjustCalledInTx = inTx
			gotKey = req.IdempotencyKey
		},
	}

	svc := &OrderService{
		repository: &fakeOrderRepoRegistry{order: oRepo, item: iRepo, history: hRepo},
		client:     &fakeClientRegistry{item: ic},
		txRunner: func(fn func(*gorm.DB) error) error {
			inTx = true
			defer func() { inTx = false }()
			return fn(nil)
		},
	}

	if err := svc.HandlePayment(context.Background(), &dto.PaymentData{
		OrderID:   orderUUID,
		PaymentID: uuid.New(),
		Status:    constants.PaymentStatusString("cancel"),
	}); err != nil {
		t.Fatalf("unexpected error handling cancel status: %v", err)
	}
	if adjustCalledInTx {
		t.Fatal("expected AdjustStock HTTP call to execute outside DB transaction")
	}
	if gotKey != "order:"+orderUUID.String()+":restore" {
		t.Fatalf("unexpected canonical restore key %q", gotKey)
	}
	if oRepo.order.Status != constants.Expired || !oRepo.order.StockRestored {
		t.Fatalf("expected order Expired with StockRestored=true, got status=%v restored=%v",
			oRepo.order.Status, oRepo.order.StockRestored)
	}
}
