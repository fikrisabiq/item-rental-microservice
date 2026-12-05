package services

import (
	"context"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/midtrans/midtrans-go/coreapi"
	"gorm.io/gorm"
	midtransClient "payment-service/clients/midtrans"
	userClients "payment-service/clients/user"
	configApp "payment-service/config"
	"payment-service/constants"
	errConstant "payment-service/constants/error"
	"payment-service/controllers/kafka"
	"payment-service/domain/dto"
	"payment-service/domain/models"
	"payment-service/repositories"
	paymentRepo "payment-service/repositories/payment"
	paymentHistoryRepo "payment-service/repositories/paymenthistory"
)

func TestValidateStatusCodeConsistency(t *testing.T) {
	tests := []struct {
		name              string
		statusCode        string
		transactionStatus string
		fraudStatus       string
		want              bool
	}{
		{"valid settlement 200", "200", "settlement", "", true},
		{"tampered pending 201 as settlement", "201", "settlement", "", false},
		{"tampered expire 407 as settlement", "407", "settlement", "", false},
		{"tampered deny 202 as settlement", "202", "settlement", "", false},
		{"valid pending 201", "201", "pending", "", true},
		{"invalid pending 200", "200", "pending", "", false},
		{"valid capture accept 200", "200", "capture", "accept", true},
		{"tampered capture accept 201", "201", "capture", "accept", false},
		{"valid capture deny 202", "202", "capture", "deny", true},
		{"tampered capture deny 200", "200", "capture", "deny", false},
		{"valid expire 407", "407", "expire", "", true},
		{"valid expire 202", "202", "expire", "", true},
		{"invalid expire 200", "200", "expire", "", false},
		{"valid cancel 200", "200", "cancel", "", true},
		{"valid deny 202", "202", "deny", "", true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := validateStatusCodeConsistency(tc.statusCode, tc.transactionStatus, tc.fraudStatus); got != tc.want {
				t.Fatalf("validateStatusCodeConsistency(%q, %q, %q) = %v, want %v",
					tc.statusCode, tc.transactionStatus, tc.fraudStatus, got, tc.want)
			}
		})
	}
}

func TestParsePositiveAmount(t *testing.T) {
	tests := []struct {
		raw  string
		want bool
	}{
		{"100000.00", true},
		{"0.01", true},
		{"0", false},
		{"-100", false},
		{"NaN", false},
		{"Inf", false},
		{"+Inf", false},
		{"invalid", false},
	}

	for _, tc := range tests {
		if _, ok := parsePositiveAmount(tc.raw); ok != tc.want {
			t.Fatalf("parsePositiveAmount(%q) ok=%v, want %v", tc.raw, ok, tc.want)
		}
	}
}

func TestKeyedMutexSerializesAndCleansUp(t *testing.T) {
	var km keyedMutex
	var active atomic.Int32
	var maxConcurrent atomic.Int32

	const workers = 16
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			unlock := km.lock("order-123")
			cur := active.Add(1)
			for {
				prev := maxConcurrent.Load()
				if cur <= prev || maxConcurrent.CompareAndSwap(prev, cur) {
					break
				}
			}
			time.Sleep(2 * time.Millisecond)
			active.Add(-1)
			unlock()
		}()
	}
	wg.Wait()

	if maxConcurrent.Load() != 1 {
		t.Fatalf("expected strict mutual exclusion (maxConcurrent=1), got %d", maxConcurrent.Load())
	}
	km.mu.Lock()
	remaining := len(km.entries)
	km.mu.Unlock()
	if remaining != 0 {
		t.Fatalf("expected keyedMutex map to be empty after unlock, got %d entries", remaining)
	}
}

type fakePaymentRepo struct {
	paymentRepo.IPaymentRepository
	payment        *models.Payment
	deletedOrderID string
}

func (f *fakePaymentRepo) Create(_ context.Context, _ *gorm.DB, req *dto.PaymentRequest) (*models.Payment, error) {
	status := constants.Initial
	orderUUID, err := uuid.Parse(req.OrderID)
	if err != nil {
		return nil, errConstant.ErrInvalidUUID
	}
	f.payment = &models.Payment{
		ID:          1,
		UUID:        uuid.New(),
		OrderID:     orderUUID,
		UserID:      req.UserID,
		Amount:      req.Amount,
		Status:      &status,
		PaymentLink: req.PaymentLink,
		ExpiredAt:   &req.ExpiredAt,
	}
	return f.payment, nil
}

func (f *fakePaymentRepo) DeleteInitialByOrderID(_ context.Context, orderID string) error {
	f.deletedOrderID = orderID
	f.payment = nil
	return nil
}

func (f *fakePaymentRepo) FindByOrderIDForUpdate(_ context.Context, _ *gorm.DB, _ string) (*models.Payment, error) {
	cp := *f.payment
	if f.payment.Status != nil {
		st := *f.payment.Status
		cp.Status = &st
	}
	if f.payment.KafkaPublishedStatus != nil {
		ks := *f.payment.KafkaPublishedStatus
		cp.KafkaPublishedStatus = &ks
	}
	return &cp, nil
}

func (f *fakePaymentRepo) FindByOrderIDWithTx(ctx context.Context, tx *gorm.DB, orderID string) (*models.Payment, error) {
	return f.FindByOrderIDForUpdate(ctx, tx, orderID)
}

func (f *fakePaymentRepo) Update(_ context.Context, _ *gorm.DB, _ string, req *dto.UpdatePaymentRequest) (*models.Payment, error) {
	if req.Status != nil {
		st := *req.Status
		f.payment.Status = &st
	}
	if req.PaidAt != nil {
		t := *req.PaidAt
		f.payment.PaidAt = &t
	}
	if req.InvoiceLink != nil {
		s := *req.InvoiceLink
		f.payment.InvoiceLink = &s
	}
	return f.payment, nil
}

func (f *fakePaymentRepo) MarkKafkaPublished(_ context.Context, _ string, status constants.PaymentStatus) error {
	if f.payment.Status != nil && *f.payment.Status == status {
		st := status
		f.payment.KafkaPublishedStatus = &st
	}
	return nil
}

type fakePaymentHistoryRepo struct {
	count int
}

func (f *fakePaymentHistoryRepo) Create(_ context.Context, _ *gorm.DB, _ *dto.PaymentHistoryRequest) error {
	f.count++
	return nil
}

type fakePaymentRepoRegistry struct {
	payment *fakePaymentRepo
	history *fakePaymentHistoryRepo
}

func (r *fakePaymentRepoRegistry) GetPayment() paymentRepo.IPaymentRepository { return r.payment }
func (r *fakePaymentRepoRegistry) GetPaymentHistory() paymentHistoryRepo.IPaymentHistoryRepository {
	return r.history
}
func (r *fakePaymentRepoRegistry) GetTx() *gorm.DB { return nil }

var _ repositories.IRepositoryRegistry = (*fakePaymentRepoRegistry)(nil)

type fakeKafkaProducer struct {
	fail  bool
	calls int
}

func (k *fakeKafkaProducer) ProduceMessage(_ string, _ []byte) error { return nil }
func (k *fakeKafkaProducer) ProduceMessageWithKey(_ string, _ string, _ []byte) error {
	k.calls++
	if k.fail {
		return errors.New("kafka broker unavailable")
	}
	return nil
}
func (k *fakeKafkaProducer) Close() error { return nil }

type fakeKafkaRegistry struct {
	producer kafka.IKafka
}

func (r *fakeKafkaRegistry) GetKafkaProducer() kafka.IKafka { return r.producer }

type fakeMidtransClient struct {
	resp             *coreapi.TransactionStatusResponse
	createErr        error
	lastCreateOrder  string
	createRedirectTo string
}

func (m *fakeMidtransClient) CreatePaymentLink(req *dto.PaymentRequest) (*midtransClient.MidtransData, error) {
	m.lastCreateOrder = req.OrderID
	if m.createErr != nil {
		return nil, m.createErr
	}
	return &midtransClient.MidtransData{RedirectURL: m.createRedirectTo}, nil
}

func (m *fakeMidtransClient) CheckTransaction(_ string) (*coreapi.TransactionStatusResponse, error) {
	return m.resp, nil
}

func TestWebhookRetriesKafkaPublishAfterTransientFailure(t *testing.T) {
	prevServerKey := configApp.Config.Midtrans.ServerKey
	prevTopic := configApp.Config.Kafka.Topic
	configApp.Config.Midtrans.ServerKey = "test-server-key"
	configApp.Config.Kafka.Topic = "payment-service-callback"
	t.Cleanup(func() {
		configApp.Config.Midtrans.ServerKey = prevServerKey
		configApp.Config.Kafka.Topic = prevTopic
	})

	orderUUID := uuid.New()
	initialStatus := constants.Initial
	existingInvoice := "https://cdn.example.com/inv.pdf"
	exp := time.Now().Add(time.Hour)

	pRepo := &fakePaymentRepo{
		payment: &models.Payment{
			ID:          1,
			UUID:        uuid.New(),
			OrderID:     orderUUID,
			Amount:      100000,
			Status:      &initialStatus,
			InvoiceLink: &existingInvoice,
			ExpiredAt:   &exp,
		},
	}
	hRepo := &fakePaymentHistoryRepo{}
	kafkaProd := &fakeKafkaProducer{fail: true}

	sigRaw := orderUUID.String() + "200" + "100000.00" + configApp.Config.Midtrans.ServerKey
	sum := sha512.Sum512([]byte(sigRaw))
	sig := hex.EncodeToString(sum[:])

	svc := &PaymentService{
		repository: &fakePaymentRepoRegistry{payment: pRepo, history: hRepo},
		kafka:      &fakeKafkaRegistry{producer: kafkaProd},
		midtrans: &fakeMidtransClient{
			resp: &coreapi.TransactionStatusResponse{
				OrderID:           orderUUID.String(),
				StatusCode:        "200",
				GrossAmount:       "100000.00",
				TransactionStatus: "settlement",
				TransactionID:     "tx-1",
				PaymentType:       "bank_transfer",
				SettlementTime:    "2026-12-05 12:00:00",
			},
		},
		txRunner: func(fn func(*gorm.DB) error) error { return fn(nil) },
	}

	req := &dto.Webhook{
		OrderID:           orderUUID.String(),
		StatusCode:        "200",
		GrossAmount:       "100000.00",
		SignatureKey:      sig,
		TransactionStatus: constants.SettlementString,
		TransactionID:     "tx-1",
		PaymentType:       "bank_transfer",
	}

	// Attempt 1: DB commits Settlement, Kafka fails transiently -> returns error so Midtrans retries.
	if err := svc.Webhook(context.Background(), req); err == nil {
		t.Fatal("expected Webhook to return error when Kafka publish fails")
	}
	if pRepo.payment.Status == nil || *pRepo.payment.Status != constants.Settlement {
		t.Fatalf("expected payment status Settlement after attempt 1, got %v", pRepo.payment.Status)
	}
	if pRepo.payment.KafkaPublishedStatus != nil {
		t.Fatalf("expected KafkaPublishedStatus to remain nil after failed publish, got %v", *pRepo.payment.KafkaPublishedStatus)
	}
	if kafkaProd.calls != 1 {
		t.Fatalf("expected 1 Kafka call after attempt 1, got %d", kafkaProd.calls)
	}

	// Attempt 2: Midtrans retries once Kafka recovers -> must NOT skip Kafka.
	kafkaProd.fail = false
	if err := svc.Webhook(context.Background(), req); err != nil {
		t.Fatalf("expected Webhook retry to succeed, got %v", err)
	}
	if kafkaProd.calls != 2 {
		t.Fatalf("expected Kafka publish on retry (calls=2), got %d", kafkaProd.calls)
	}
	if pRepo.payment.KafkaPublishedStatus == nil || *pRepo.payment.KafkaPublishedStatus != constants.Settlement {
		t.Fatalf("expected KafkaPublishedStatus=Settlement after successful retry, got %v", pRepo.payment.KafkaPublishedStatus)
	}

	// Attempt 3: True duplicate webhook -> must skip Kafka idempotently.
	if err := svc.Webhook(context.Background(), req); err != nil {
		t.Fatalf("expected duplicate Webhook to succeed idempotently, got %v", err)
	}
	if kafkaProd.calls != 2 {
		t.Fatalf("expected no additional Kafka publish on true duplicate (calls=2), got %d", kafkaProd.calls)
	}
}

func TestCreateCanonicalizesUUIDRejectsNilAndCleansReservationOnMidtransError(t *testing.T) {
	userCtx := context.WithValue(context.Background(), constants.User, &userClients.UserData{
		UUID: uuid.New(),
		Role: "customer",
	})

	t.Run("rejects uuid.Nil", func(t *testing.T) {
		svc := &PaymentService{}
		_, err := svc.Create(userCtx, &dto.PaymentRequest{
			OrderID:   uuid.Nil.String(),
			ExpiredAt: time.Now().Add(time.Hour),
			Amount:    50000,
			ItemDetails: []dto.ItemDetail{
				{ID: uuid.New().String(), Name: "Item", Amount: 50000, Quantity: 1},
			},
		})
		if !errors.Is(err, errConstant.ErrInvalidUUID) {
			t.Fatalf("expected ErrInvalidUUID for uuid.Nil, got %v", err)
		}
	})

	t.Run("canonicalizes uppercase UUID and deletes reservation if Midtrans fails", func(t *testing.T) {
		rawUUID := uuid.New()
		upperUUID := "  " + rawUUID.String()
		// Make hexadecimal characters uppercase.
		upperBytes := []byte(upperUUID)
		for i, b := range upperBytes {
			if b >= 'a' && b <= 'f' {
				upperBytes[i] = b - ('a' - 'A')
			}
		}

		pRepo := &fakePaymentRepo{}
		hRepo := &fakePaymentHistoryRepo{}
		mt := &fakeMidtransClient{createErr: errors.New("midtrans timeout")}
		svc := &PaymentService{
			repository: &fakePaymentRepoRegistry{payment: pRepo, history: hRepo},
			midtrans:   mt,
			txRunner:   func(fn func(*gorm.DB) error) error { return fn(nil) },
		}

		_, err := svc.Create(userCtx, &dto.PaymentRequest{
			OrderID:   string(upperBytes),
			ExpiredAt: time.Now().Add(time.Hour),
			Amount:    50000,
			CustomerDetail: &dto.CustomerDetail{
				Name:  "Alice",
				Email: "alice@example.com",
				Phone: "08123",
			},
			ItemDetails: []dto.ItemDetail{
				{ID: uuid.New().String(), Name: "Item", Amount: 50000, Quantity: 1},
			},
		})
		if err == nil {
			t.Fatal("expected error when Midtrans fails")
		}
		if mt.lastCreateOrder != rawUUID.String() {
			t.Fatalf("expected canonical lowercase UUID %q sent to Midtrans, got %q", rawUUID.String(), mt.lastCreateOrder)
		}
		if pRepo.deletedOrderID != rawUUID.String() {
			t.Fatalf("expected initial reservation %q to be deleted on Midtrans error, got %q", rawUUID.String(), pRepo.deletedOrderID)
		}
	})
}
