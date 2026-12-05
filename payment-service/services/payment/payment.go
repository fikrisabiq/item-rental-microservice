package services

import (
	"context"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
	clients "payment-service/clients/midtrans"
	userClients "payment-service/clients/user"
	"payment-service/common/r2"
	"payment-service/common/util"
	config2 "payment-service/config"
	"payment-service/constants"
	errConstant "payment-service/constants/error"
	errPayment "payment-service/constants/error/payment"
	"payment-service/controllers/kafka"
	"payment-service/domain/dto"
	"payment-service/domain/models"
	"payment-service/repositories"
)

type lockEntry struct {
	mu   sync.Mutex
	refs int
}

type keyedMutex struct {
	mu      sync.Mutex
	entries map[string]*lockEntry
}

func (k *keyedMutex) lock(key string) func() {
	k.mu.Lock()
	if k.entries == nil {
		k.entries = make(map[string]*lockEntry)
	}
	entry, ok := k.entries[key]
	if !ok {
		entry = &lockEntry{}
		k.entries[key] = entry
	}
	entry.refs++
	k.mu.Unlock()

	entry.mu.Lock()
	return func() {
		entry.mu.Unlock()
		k.mu.Lock()
		entry.refs--
		if entry.refs == 0 {
			delete(k.entries, key)
		}
		k.mu.Unlock()
	}
}

type PaymentService struct {
	repository   repositories.IRepositoryRegistry
	r2           r2.IR2Client
	kafka        kafka.IKafkaRegistry
	midtrans     clients.IMidtransClient
	invoiceLocks keyedMutex
	txRunner     func(func(*gorm.DB) error) error
}

func (p *PaymentService) runInTx(fn func(*gorm.DB) error) error {
	if p.txRunner != nil {
		return p.txRunner(fn)
	}
	return p.repository.GetTx().Transaction(fn)
}

type IPaymentService interface {
	GetAllWithPagination(context.Context, *dto.PaymentRequestParam) (*util.PaginationResult, error)
	GetByUUID(context.Context, string) (*dto.PaymentResponse, error)
	Create(context.Context, *dto.PaymentRequest) (*dto.PaymentResponse, error)
	Webhook(context.Context, *dto.Webhook) error
}

func NewPaymentService(
	repository repositories.IRepositoryRegistry,
	r2Client r2.IR2Client,
	kafka kafka.IKafkaRegistry,
	midtrans clients.IMidtransClient,
) IPaymentService {
	return &PaymentService{
		repository: repository,
		r2:         r2Client,
		kafka:      kafka,
		midtrans:   midtrans,
	}
}

func statusString(status *constants.PaymentStatus) constants.PaymentStatusString {
	if status == nil {
		return ""
	}
	return status.GetStatusString()
}

func normalizeTransactionStatus(transactionStatus, fraudStatusRaw string) (constants.PaymentStatus, constants.PaymentStatusString, bool) {
	rawStatus := constants.PaymentStatusString(strings.ToLower(strings.TrimSpace(transactionStatus)))
	fraudStatus := strings.ToLower(strings.TrimSpace(fraudStatusRaw))

	switch rawStatus {
	case constants.PendingString:
		return constants.Pending, constants.PendingString, true
	case constants.SettlementString:
		return constants.Settlement, constants.SettlementString, true
	case "capture":
		switch fraudStatus {
		case "", "accept":
			return constants.Settlement, constants.SettlementString, true
		case "challenge":
			return constants.Pending, constants.PendingString, true
		case "deny":
			return constants.Expire, constants.ExpireString, true
		default:
			return 0, "", false
		}
	case constants.ExpireString, "cancel", "deny", "failure":
		return constants.Expire, constants.ExpireString, true
	default:
		return 0, "", false
	}
}

func validateStatusCodeConsistency(statusCodeRaw, transactionStatus, fraudStatusRaw string) bool {
	statusCode := strings.TrimSpace(statusCodeRaw)
	rawStatus := constants.PaymentStatusString(strings.ToLower(strings.TrimSpace(transactionStatus)))
	fraudStatus := strings.ToLower(strings.TrimSpace(fraudStatusRaw))

	switch rawStatus {
	case constants.SettlementString:
		return statusCode == "200"
	case "capture":
		switch fraudStatus {
		case "", "accept":
			return statusCode == "200"
		case "challenge":
			return statusCode == "200" || statusCode == "201"
		case "deny":
			return statusCode == "202"
		default:
			return false
		}
	case constants.PendingString:
		return statusCode == "201"
	case constants.ExpireString:
		return statusCode == "407" || statusCode == "202"
	case "cancel":
		return statusCode == "200" || statusCode == "202"
	case "deny", "failure":
		return statusCode == "202"
	default:
		return false
	}
}

func parsePositiveAmount(raw string) (float64, bool) {
	val, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil || math.IsNaN(val) || math.IsInf(val, 0) || val <= 0 {
		return 0, false
	}
	return val, true
}

func (p *PaymentService) verifyMidtransSignature(req *dto.Webhook) error {
	serverKey := config2.Config.Midtrans.ServerKey
	if serverKey == "" || req.SignatureKey == "" {
		return errPayment.ErrInvalidSignature
	}

	raw := fmt.Sprintf("%s%s%s%s",
		req.OrderID,
		req.StatusCode,
		req.GrossAmount,
		serverKey,
	)
	hash := sha512.Sum512([]byte(raw))
	expected := hex.EncodeToString(hash[:])
	provided := strings.ToLower(strings.TrimSpace(req.SignatureKey))

	if subtle.ConstantTimeCompare([]byte(expected), []byte(provided)) != 1 {
		return errPayment.ErrInvalidSignature
	}
	return nil
}

func (p *PaymentService) GetAllWithPagination(
	ctx context.Context,
	param *dto.PaymentRequestParam,
) (*util.PaginationResult, error) {
	payments, total, err := p.repository.GetPayment().FindAllWithPagination(ctx, param)
	if err != nil {
		return nil, err
	}
	paymentResults := make([]dto.PaymentResponse, 0, len(payments))
	for _, payment := range payments {
		paymentResults = append(paymentResults, dto.PaymentResponse{
			UUID:          payment.UUID,
			TransactionID: payment.TransactionID,
			OrderID:       payment.OrderID,
			Amount:        payment.Amount,
			Status:        statusString(payment.Status),
			PaymentLink:   payment.PaymentLink,
			InvoiceLink:   payment.InvoiceLink,
			VANumber:      payment.VANumber,
			Bank:          payment.Bank,
			Acquirer:      payment.Acquirer,
			Description:   payment.Description,
			PaidAt:        payment.PaidAt,
			ExpiredAt:     payment.ExpiredAt,
			CreatedAt:     payment.CreatedAt,
			UpdatedAt:     payment.UpdatedAt,
		})
	}

	paginationParam := util.PaginationParam{
		Page:  param.Page,
		Limit: param.Limit,
		Count: total,
		Data:  paymentResults,
	}

	response := util.GeneratePagination(paginationParam)
	return &response, nil
}

func (p *PaymentService) GetByUUID(ctx context.Context, id string) (*dto.PaymentResponse, error) {
	if _, err := uuid.Parse(id); err != nil {
		return nil, errConstant.ErrInvalidUUID
	}

	currentUser, ok := ctx.Value(constants.User).(*userClients.UserData)
	if !ok || currentUser == nil {
		return nil, errConstant.ErrUnauthorized
	}

	payment, err := p.repository.GetPayment().FindByUUID(ctx, id)
	if err != nil {
		return nil, err
	}

	if !strings.EqualFold(currentUser.Role, constants.Admin) {
		if payment.UserID == nil || *payment.UserID != currentUser.UUID {
			return nil, errConstant.ErrForbidden
		}
	}

	return &dto.PaymentResponse{
		UUID:          payment.UUID,
		TransactionID: payment.TransactionID,
		OrderID:       payment.OrderID,
		Amount:        payment.Amount,
		Status:        statusString(payment.Status),
		PaymentLink:   payment.PaymentLink,
		InvoiceLink:   payment.InvoiceLink,
		VANumber:      payment.VANumber,
		Bank:          payment.Bank,
		Acquirer:      payment.Acquirer,
		Description:   payment.Description,
		PaidAt:        payment.PaidAt,
		ExpiredAt:     payment.ExpiredAt,
		CreatedAt:     payment.CreatedAt,
		UpdatedAt:     payment.UpdatedAt,
	}, nil
}

func (p *PaymentService) Create(ctx context.Context, req *dto.PaymentRequest) (*dto.PaymentResponse, error) {
	orderUUID, err := uuid.Parse(strings.TrimSpace(req.OrderID))
	if err != nil || orderUUID == uuid.Nil {
		return nil, errConstant.ErrInvalidUUID
	}
	orderID := orderUUID.String()
	if !req.ExpiredAt.After(time.Now()) {
		return nil, errPayment.ErrExpireAtInvalid
	}

	var (
		itemsTotal      float64
		roundedGrossAmt int64
	)
	for _, item := range req.ItemDetails {
		if item.Quantity <= 0 || item.Quantity > math.MaxInt32 {
			return nil, errPayment.ErrAmountMismatch
		}
		unitPrice := int64(math.Round(item.Amount))
		if unitPrice <= 0 {
			return nil, errPayment.ErrAmountMismatch
		}
		itemsTotal += item.Amount * float64(item.Quantity)
		roundedGrossAmt += unitPrice * int64(item.Quantity)
	}
	if math.Abs(itemsTotal-req.Amount) > 0.01 || math.Abs(float64(roundedGrossAmt)-req.Amount) > 0.01 {
		return nil, errPayment.ErrAmountMismatch
	}
	canonicalAmount := float64(roundedGrossAmt)

	currentUser, ok := ctx.Value(constants.User).(*userClients.UserData)
	if !ok || currentUser == nil || currentUser.UUID == uuid.Nil {
		return nil, errConstant.ErrUnauthorized
	}
	uid := currentUser.UUID
	userID := &uid

	// Atomically reserve the order_id row via DB unique constraint before calling Midtrans to prevent TOCTOU races.
	payment, err := p.repository.GetPayment().Create(ctx, nil, &dto.PaymentRequest{
		OrderID:     orderID,
		UserID:      userID,
		Amount:      canonicalAmount,
		Description: req.Description,
		ExpiredAt:   req.ExpiredAt,
		PaymentLink: "",
	})
	if err != nil {
		return nil, err
	}

	reqCopy := *req
	reqCopy.OrderID = orderID
	reqCopy.Amount = canonicalAmount
	midtransData, err := p.midtrans.CreatePaymentLink(&reqCopy)
	if err != nil {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		if delErr := p.repository.GetPayment().DeleteInitialByOrderID(cleanupCtx, orderID); delErr != nil {
			logrus.Errorf("failed to remove initial payment reservation for order %s: %v", orderID, delErr)
		}
		cancel()
		return nil, err
	}

	redirectURL := midtransData.RedirectURL
	var finalizeErr error
	baseCtx := context.WithoutCancel(ctx)
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(attempt) * 150 * time.Millisecond)
		}
		finalizeCtx, cancel := context.WithTimeout(baseCtx, 5*time.Second)
		finalizeErr = p.runInTx(func(tx *gorm.DB) error {
			if _, txErr := p.repository.GetPayment().Update(finalizeCtx, tx, orderID, &dto.UpdatePaymentRequest{
				PaymentLink: &redirectURL,
			}); txErr != nil {
				return txErr
			}
			return p.repository.GetPaymentHistory().Create(finalizeCtx, tx, &dto.PaymentHistoryRequest{
				PaymentID: payment.ID,
				Status:    statusString(payment.Status),
			})
		})
		cancel()
		if finalizeErr == nil {
			break
		}
	}
	if finalizeErr != nil {
		logrus.Errorf("CRITICAL: failed to persist Midtrans payment link for order %s after retries: %v", orderID, finalizeErr)
		return nil, finalizeErr
	}
	payment.PaymentLink = redirectURL

	response := &dto.PaymentResponse{
		UUID:        payment.UUID,
		OrderID:     payment.OrderID,
		Amount:      payment.Amount,
		Status:      statusString(payment.Status),
		PaymentLink: payment.PaymentLink,
		Description: payment.Description,
		ExpiredAt:   payment.ExpiredAt,
		CreatedAt:   payment.CreatedAt,
		UpdatedAt:   payment.UpdatedAt,
	}
	return response, nil
}

func (p *PaymentService) convertToIndonesianMonth(englishMonth string) string {
	monthMap := map[string]string{
		"January":   "Januari",
		"February":  "Februari",
		"March":     "Maret",
		"April":     "April",
		"May":       "Mei",
		"June":      "Juni",
		"July":      "Juli",
		"August":    "Agustus",
		"September": "September",
		"October":   "Oktober",
		"November":  "November",
		"December":  "Desember",
	}
	indonesianMonth, ok := monthMap[englishMonth]
	if !ok {
		return englishMonth
	}
	return indonesianMonth
}

func resolveInvoiceTemplatePath() string {
	if envPath := strings.TrimSpace(os.Getenv("INVOICE_TEMPLATE_PATH")); envPath != "" {
		return envPath
	}
	const defaultRelPath = "template/invoice.html"
	if _, err := os.Stat(defaultRelPath); err == nil {
		return defaultRelPath
	}
	if exePath, err := os.Executable(); err == nil {
		candidate := filepath.Join(filepath.Dir(exePath), defaultRelPath)
		if _, statErr := os.Stat(candidate); statErr == nil {
			return candidate
		}
	}
	return defaultRelPath
}

func (p *PaymentService) generatePDF(ctx context.Context, req *dto.InvoiceRequest) ([]byte, error) {
	htmlTemplatePath := resolveInvoiceTemplatePath()
	htmlTemplate, err := os.ReadFile(htmlTemplatePath)
	if err != nil {
		return nil, err
	}

	var data map[string]interface{}
	jsonData, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	err = json.Unmarshal(jsonData, &data)
	if err != nil {
		return nil, err
	}

	pdfCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	pdf, err := util.GeneratePDFFromHTML(pdfCtx, string(htmlTemplate), data)
	if err != nil {
		return nil, err
	}

	return pdf, nil
}

func (p *PaymentService) uploadToR2(ctx context.Context, objectKey string, pdf []byte) (string, string, error) {
	url, err := p.r2.UploadFile(ctx, objectKey, pdf)
	if err != nil {
		return "", "", err
	}

	return url, objectKey, nil
}

func (p *PaymentService) mapTransactionStatusToEvent(status constants.PaymentStatusString) string {
	var paymentStatus string
	switch status {
	case constants.PendingString:
		paymentStatus = strings.ToUpper(constants.PendingString.String())
	case constants.SettlementString:
		paymentStatus = strings.ToUpper(constants.SettlementString.String())
	case constants.ExpireString:
		paymentStatus = strings.ToUpper(constants.ExpireString.String())
	}
	return paymentStatus
}

func (p *PaymentService) produceToKafka(
	normalizedStatus constants.PaymentStatusString,
	payment *models.Payment,
	paidAt *time.Time,
) error {
	event := dto.KafkaEvent{
		Name: p.mapTransactionStatusToEvent(normalizedStatus),
	}

	sender := strings.TrimSpace(config2.Config.AppName)
	if sender == "" {
		sender = "payment-service"
	}
	metadata := dto.KafkaMetaData{
		Sender:    sender,
		SendingAt: time.Now().Format(time.RFC3339),
	}

	var expiredAt time.Time
	if payment.ExpiredAt != nil {
		expiredAt = *payment.ExpiredAt
	}

	body := dto.KafkaBody{
		Type: "JSON",
		Data: &dto.KafkaData{
			OrderID:   payment.OrderID,
			PaymentID: payment.UUID,
			Status:    normalizedStatus.String(),
			PaidAt:    paidAt,
			ExpiredAt: expiredAt,
		},
	}

	kafkaMessage := dto.KafkaMessage{
		Event:    event,
		Metadata: metadata,
		Body:     body,
	}

	topic := config2.Config.Kafka.Topic
	kafkaMessageJSON, err := json.Marshal(kafkaMessage)
	if err != nil {
		return err
	}
	err = p.kafka.GetKafkaProducer().ProduceMessageWithKey(topic, payment.OrderID.String(), kafkaMessageJSON)
	if err != nil {
		return err
	}
	return nil
}

func parseSettlementTime(raw string) time.Time {
	trimmed := strings.TrimSpace(raw)
	if trimmed != "" {
		if parsed, err := time.ParseInLocation("2006-01-02 15:04:05", trimmed, time.Local); err == nil {
			return parsed
		}
		if parsed, err := time.Parse(time.RFC3339, trimmed); err == nil {
			return parsed
		}
	}
	return time.Now()
}

func isIgnoredMidtransStatus(txStatus string) bool {
	switch strings.ToLower(strings.TrimSpace(txStatus)) {
	case "refund", "partial_refund", "chargeback", "partial_chargeback", "authorize":
		return true
	default:
		return false
	}
}

func (p *PaymentService) Webhook(ctx context.Context, req *dto.Webhook) error {
	if err := p.verifyMidtransSignature(req); err != nil {
		return err
	}

	orderUUID, err := uuid.Parse(strings.TrimSpace(req.OrderID))
	if err != nil || orderUUID == uuid.Nil {
		return errConstant.ErrInvalidUUID
	}
	orderIDStr := orderUUID.String()

	if isIgnoredMidtransStatus(string(req.TransactionStatus)) {
		logrus.Warnf("acknowledging non-lifecycle Midtrans webhook status %q for order %s without state change",
			req.TransactionStatus, orderIDStr)
		return nil
	}

	if _, _, ok := normalizeTransactionStatus(string(req.TransactionStatus), req.FraudStatus); !ok {
		return errPayment.ErrInvalidPaymentStatus
	}
	if !validateStatusCodeConsistency(req.StatusCode, string(req.TransactionStatus), req.FraudStatus) {
		logrus.Warnf("Midtrans webhook status_code %q inconsistent with transaction_status %q (fraud_status %q) for order %s",
			req.StatusCode, req.TransactionStatus, req.FraudStatus, orderIDStr)
		return errPayment.ErrInvalidPaymentStatus
	}

	reqGrossAmount, ok := parsePositiveAmount(req.GrossAmount)
	if !ok {
		return errPayment.ErrAmountMismatch
	}

	// Verify authoritative transaction state directly with Midtrans Core API because
	// Midtrans webhook signatures do not cover transaction_status or fraud_status.
	txStatus, err := p.midtrans.CheckTransaction(orderIDStr)
	if err != nil {
		return err
	}
	if strings.TrimSpace(txStatus.OrderID) != orderIDStr {
		return errPayment.ErrInvalidSignature
	}

	if isIgnoredMidtransStatus(txStatus.TransactionStatus) {
		logrus.Warnf("acknowledging authoritative non-lifecycle Midtrans status %q for order %s without state change",
			txStatus.TransactionStatus, orderIDStr)
		return nil
	}

	status, normalizedStatusStr, ok := normalizeTransactionStatus(txStatus.TransactionStatus, txStatus.FraudStatus)
	if !ok || !validateStatusCodeConsistency(txStatus.StatusCode, txStatus.TransactionStatus, txStatus.FraudStatus) {
		logrus.Warnf("Midtrans authoritative status invalid for order %s: status_code=%q transaction_status=%q fraud_status=%q",
			orderIDStr, txStatus.StatusCode, txStatus.TransactionStatus, txStatus.FraudStatus)
		return errPayment.ErrInvalidPaymentStatus
	}

	grossAmount, ok := parsePositiveAmount(txStatus.GrossAmount)
	if !ok || math.Abs(grossAmount-reqGrossAmount) > 0.01 {
		return errPayment.ErrAmountMismatch
	}

	effectiveTransactionID := strings.TrimSpace(txStatus.TransactionID)
	if effectiveTransactionID == "" {
		effectiveTransactionID = strings.TrimSpace(req.TransactionID)
	}
	effectiveSettlementTime := strings.TrimSpace(txStatus.SettlementTime)
	if effectiveSettlementTime == "" {
		effectiveSettlementTime = strings.TrimSpace(req.SettlementTime)
	}
	effectivePaymentType := strings.TrimSpace(txStatus.PaymentType)
	if effectivePaymentType == "" {
		effectivePaymentType = strings.TrimSpace(req.PaymentType)
	}
	var effectiveAcquirer *string
	if acq := strings.TrimSpace(txStatus.Acquirer); acq != "" {
		effectiveAcquirer = &acq
	} else if req.Acquirer != nil {
		if acq := strings.TrimSpace(*req.Acquirer); acq != "" {
			effectiveAcquirer = &acq
		}
	}

	var (
		paymentAfterUpdate *models.Payment
		paidAt             *time.Time
		needInvoice        bool
		skipKafka          bool
	)

	err = p.runInTx(func(tx *gorm.DB) error {
		existingPayment, txErr := p.repository.GetPayment().FindByOrderIDForUpdate(ctx, tx, orderIDStr)
		if txErr != nil {
			return txErr
		}

		if math.Abs(grossAmount-existingPayment.Amount) > 0.01 {
			return errPayment.ErrAmountMismatch
		}

		alreadyHasInvoice := existingPayment.InvoiceLink != nil && *existingPayment.InvoiceLink != ""
		statusChanged := existingPayment.Status == nil || *existingPayment.Status != status
		kafkaAlreadyPublished := existingPayment.KafkaPublishedStatus != nil && *existingPayment.KafkaPublishedStatus == status

		if existingPayment.Status != nil {
			currentStatus := *existingPayment.Status
			if currentStatus == constants.Settlement && status != constants.Settlement {
				skipKafka = true
				return nil
			}
			if currentStatus == constants.Expire && status == constants.Pending {
				skipKafka = true
				return nil
			}
			if currentStatus == constants.Expire && status == constants.Settlement {
				logrus.Warnf("late settlement received for expired payment order %s", orderIDStr)
			}
			// Idempotent skip for duplicate same-status webhooks only when Kafka delivery was already confirmed.
			if !statusChanged {
				skipKafka = kafkaAlreadyPublished
				needInvoice = status == constants.Settlement && !alreadyHasInvoice
				if !skipKafka || needInvoice {
					paymentAfterUpdate = existingPayment
					if status == constants.Settlement {
						if existingPayment.PaidAt != nil {
							paidAt = existingPayment.PaidAt
						} else {
							settledAt := parseSettlementTime(effectiveSettlementTime)
							paidAt = &settledAt
						}
					}
				}
				return nil
			}
		}

		if status == constants.Settlement {
			if existingPayment.PaidAt != nil {
				paidAt = existingPayment.PaidAt
			} else {
				settledAt := parseSettlementTime(effectiveSettlementTime)
				paidAt = &settledAt
			}
		}

		var transactionID, vaNumber, bank *string
		if effectiveTransactionID != "" {
			txID := effectiveTransactionID
			transactionID = &txID
		}
		if len(txStatus.VaNumbers) > 0 {
			if txStatus.VaNumbers[0].VANumber != "" {
				va := txStatus.VaNumbers[0].VANumber
				vaNumber = &va
			}
			if txStatus.VaNumbers[0].Bank != "" {
				b := txStatus.VaNumbers[0].Bank
				bank = &b
			}
		} else if txStatus.PermataVaNumber != "" {
			va := txStatus.PermataVaNumber
			vaNumber = &va
			b := "permata"
			bank = &b
		} else if billKey := strings.TrimSpace(txStatus.BillKey); billKey != "" {
			va := billKey
			if billerCode := strings.TrimSpace(txStatus.BillerCode); billerCode != "" {
				va = billerCode + "-" + billKey
			}
			vaNumber = &va
			b := "mandiri"
			bank = &b
		} else if payCode := strings.TrimSpace(txStatus.PaymentCode); payCode != "" {
			va := payCode
			vaNumber = &va
			if store := strings.TrimSpace(txStatus.Store); store != "" {
				b := store
				bank = &b
			}
		} else if len(req.VANumbers) > 0 {
			if req.VANumbers[0].VaNumber != "" {
				va := req.VANumbers[0].VaNumber
				vaNumber = &va
			}
			if req.VANumbers[0].Bank != "" {
				b := req.VANumbers[0].Bank
				bank = &b
			}
		}
		if bank == nil {
			if cardBank := strings.TrimSpace(txStatus.Bank); cardBank != "" {
				b := cardBank
				bank = &b
			}
		}

		_, txErr = p.repository.GetPayment().Update(ctx, tx, orderIDStr, &dto.UpdatePaymentRequest{
			TransactionID: transactionID,
			Status:        &status,
			PaidAt:        paidAt,
			VANumber:      vaNumber,
			Bank:          bank,
			Acquirer:      effectiveAcquirer,
		})
		if txErr != nil {
			return txErr
		}

		paymentAfterUpdate, txErr = p.repository.GetPayment().FindByOrderIDWithTx(ctx, tx, orderIDStr)
		if txErr != nil {
			return txErr
		}

		if statusChanged {
			txErr = p.repository.GetPaymentHistory().Create(ctx, tx, &dto.PaymentHistoryRequest{
				PaymentID: paymentAfterUpdate.ID,
				Status:    statusString(paymentAfterUpdate.Status),
			})
			if txErr != nil {
				return txErr
			}
		}

		alreadyHasInvoice = paymentAfterUpdate.InvoiceLink != nil && *paymentAfterUpdate.InvoiceLink != ""
		needInvoice = status == constants.Settlement && !alreadyHasInvoice
		return nil
	})
	if err != nil {
		return err
	}

	if needInvoice && paidAt != nil {
		if invErr := p.generateAndStoreInvoice(ctx, orderIDStr, effectivePaymentType, paymentAfterUpdate, paidAt); invErr != nil {
			logrus.Errorf("invoice generation failed for order %s: %v", orderIDStr, invErr)
			// Publish status event even if invoice generation transiently failed; subsequent retries can regenerate invoice.
			if !skipKafka {
				if kafkaErr := p.publishAndMarkKafka(ctx, orderIDStr, status, normalizedStatusStr, paymentAfterUpdate, paidAt); kafkaErr != nil {
					return kafkaErr
				}
			}
			return invErr
		}
	}

	if skipKafka {
		return nil
	}

	return p.publishAndMarkKafka(ctx, orderIDStr, status, normalizedStatusStr, paymentAfterUpdate, paidAt)
}

func (p *PaymentService) publishAndMarkKafka(
	ctx context.Context,
	orderIDStr string,
	status constants.PaymentStatus,
	normalizedStatus constants.PaymentStatusString,
	payment *models.Payment,
	paidAt *time.Time,
) error {
	if err := p.produceToKafka(normalizedStatus, payment, paidAt); err != nil {
		return err
	}
	markCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := p.repository.GetPayment().MarkKafkaPublished(markCtx, orderIDStr, status); err != nil {
		logrus.Warnf("failed to persist kafka_published_status=%s for order %s (event already published): %v",
			normalizedStatus, orderIDStr, err)
	}
	return nil
}

func (p *PaymentService) generateAndStoreInvoice(
	ctx context.Context,
	orderIDStr string,
	paymentType string,
	payment *models.Payment,
	paidAt *time.Time,
) error {
	unlock := p.invoiceLocks.lock(orderIDStr)
	defer unlock()

	latest, err := p.repository.GetPayment().FindByOrderID(ctx, orderIDStr)
	if err != nil && !errors.Is(err, errPayment.ErrPaymentNotFound) {
		return fmt.Errorf("reload payment before invoice generation: %w", err)
	}
	if latest != nil && latest.InvoiceLink != nil && *latest.InvoiceLink != "" {
		payment.InvoiceLink = latest.InvoiceLink
		return nil
	}

	paidDay := paidAt.Format("02")
	paidMonth := p.convertToIndonesianMonth(paidAt.Format("January"))
	paidYear := paidAt.Format("2006")
	shortOrder := strings.ToUpper(strings.ReplaceAll(orderIDStr, "-", ""))
	if len(shortOrder) > 8 {
		shortOrder = shortOrder[:8]
	}
	invoiceNumber := fmt.Sprintf("INV/%s/ORD/%s", paidAt.Format(time.DateOnly), shortOrder)
	objectKey := fmt.Sprintf("inv-%s-%s.pdf", paidAt.Format(time.DateOnly), orderIDStr)
	total := util.RupiahFormat(&payment.Amount)

	bankName := ""
	if payment.Bank != nil {
		bankName = strings.ToUpper(*payment.Bank)
	}
	vaNumberVal := ""
	if payment.VANumber != nil {
		vaNumberVal = *payment.VANumber
	}
	descriptionVal := "Pembayaran Order"
	if payment.Description != nil && *payment.Description != "" {
		descriptionVal = *payment.Description
	}

	invoiceRequest := &dto.InvoiceRequest{
		InvoiceNumber: invoiceNumber,
		Data: dto.InvoiceData{
			PaymentDetail: dto.InvoicePaymentDetail{
				OrderID:       payment.OrderID.String(),
				PaymentMethod: paymentType,
				BankName:      bankName,
				VANumber:      vaNumberVal,
				Date:          fmt.Sprintf("%s %s %s", paidDay, paidMonth, paidYear),
				IsPaid:        true,
			},
			Items: []dto.InvoiceItem{
				{
					Description: descriptionVal,
					Price:       total,
				},
			},
			Total: total,
		},
	}

	pdf, err := p.generatePDF(ctx, invoiceRequest)
	if err != nil {
		return fmt.Errorf("generate invoice PDF: %w", err)
	}

	invoiceLink, uploadedKey, err := p.uploadToR2(ctx, objectKey, pdf)
	if err != nil {
		return fmt.Errorf("upload invoice PDF: %w", err)
	}

	if _, err := p.repository.GetPayment().Update(ctx, p.repository.GetTx(), orderIDStr, &dto.UpdatePaymentRequest{
		InvoiceLink: &invoiceLink,
	}); err != nil {
		if uploadedKey != "" {
			cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
			defer cancel()
			if delErr := p.r2.DeleteFile(cleanupCtx, uploadedKey); delErr != nil {
				logrus.Errorf("failed to cleanup uploaded invoice %s: %v", uploadedKey, delErr)
			}
		}
		return fmt.Errorf("persist invoice link: %w", err)
	}

	payment.InvoiceLink = &invoiceLink
	return nil
}
