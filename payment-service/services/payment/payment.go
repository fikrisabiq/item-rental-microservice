package services

import (
	"context"
	cryptorand "crypto/rand"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
	clients "payment-service/clients/midtrans"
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

type PaymentService struct {
	repository repositories.IRepositoryRegistry
	r2         r2.IR2Client
	kafka      kafka.IKafkaRegistry
	midtrans   clients.IMidtransClient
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

func normalizeWebhookStatus(req *dto.Webhook) (constants.PaymentStatus, constants.PaymentStatusString, bool) {
	rawStatus := constants.PaymentStatusString(strings.ToLower(strings.TrimSpace(string(req.TransactionStatus))))
	fraudStatus := strings.ToLower(strings.TrimSpace(req.FraudStatus))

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

func (p *PaymentService) verifyMidtransSignature(req *dto.Webhook) error {
	serverKey := config2.Config.Midtrans.ServerKey
	if serverKey == "" || req.SignatureKey == "" {
		return errPayment.ErrInvalidSignature
	}

	raw := fmt.Sprintf("%s%s%s%s",
		req.OrderID.String(),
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

	payment, err := p.repository.GetPayment().FindByUUID(ctx, id)
	if err != nil {
		return nil, err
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
	orderID := strings.TrimSpace(req.OrderID)
	if _, err := uuid.Parse(orderID); err != nil {
		return nil, errConstant.ErrInvalidUUID
	}
	if !req.ExpiredAt.After(time.Now()) {
		return nil, errPayment.ErrExpireAtInvalid
	}

	var itemsTotal float64
	for _, item := range req.ItemDetails {
		itemsTotal += item.Amount * float64(item.Quantity)
	}
	if math.Abs(itemsTotal-req.Amount) > 0.01 {
		return nil, errPayment.ErrAmountMismatch
	}

	existing, err := p.repository.GetPayment().FindByOrderID(ctx, orderID)
	if err != nil && !errors.Is(err, errPayment.ErrPaymentNotFound) {
		return nil, err
	}
	if existing != nil {
		return nil, errPayment.ErrPaymentAlreadyExists
	}

	reqCopy := *req
	reqCopy.OrderID = orderID
	midtransData, err := p.midtrans.CreatePaymentLink(&reqCopy)
	if err != nil {
		return nil, err
	}

	var (
		txErr    error
		payment  *models.Payment
		response *dto.PaymentResponse
	)

	err = p.repository.GetTx().Transaction(func(tx *gorm.DB) error {
		paymentRequest := &dto.PaymentRequest{
			OrderID:     orderID,
			Amount:      req.Amount,
			Description: req.Description,
			ExpiredAt:   req.ExpiredAt,
			PaymentLink: midtransData.RedirectURL,
		}
		payment, txErr = p.repository.GetPayment().Create(ctx, tx, paymentRequest)
		if txErr != nil {
			return txErr
		}

		txErr = p.repository.GetPaymentHistory().Create(ctx, tx, &dto.PaymentHistoryRequest{
			PaymentID: payment.ID,
			Status:    statusString(payment.Status),
		})
		if txErr != nil {
			return txErr
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	response = &dto.PaymentResponse{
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

func (p *PaymentService) generatePDF(req *dto.InvoiceRequest) ([]byte, error) {
	htmlTemplatePath := "template/invoice.html"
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

	pdf, err := util.GeneratePDFFromHTML(string(htmlTemplate), data)
	if err != nil {
		return nil, err
	}

	return pdf, nil
}

func (p *PaymentService) uploadToR2(ctx context.Context, invoiceNumber string, pdf []byte) (string, string, error) {
	invoiceNumberReplace := strings.ToLower(strings.ReplaceAll(invoiceNumber, "/", "-"))
	filename := fmt.Sprintf("%s.pdf", invoiceNumberReplace)
	url, err := p.r2.UploadFile(ctx, filename, pdf)
	if err != nil {
		return "", "", err
	}

	return url, filename, nil
}

func (p *PaymentService) randomNumber() int {
	n, err := cryptorand.Int(cryptorand.Reader, big.NewInt(900000))
	if err != nil {
		return int(time.Now().UnixNano()%900000) + 100000
	}
	return int(n.Int64()) + 100000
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

	metadata := dto.KafkaMetaData{
		Sender:    "payment-service",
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
	err = p.kafka.GetKafkaProducer().ProduceMessage(topic, kafkaMessageJSON)
	if err != nil {
		return err
	}
	return nil
}

func (p *PaymentService) Webhook(ctx context.Context, req *dto.Webhook) error {
	if req.OrderID == uuid.Nil {
		return errConstant.ErrInvalidUUID
	}

	if err := p.verifyMidtransSignature(req); err != nil {
		return err
	}

	status, normalizedStatusStr, ok := normalizeWebhookStatus(req)
	if !ok {
		return errPayment.ErrInvalidPaymentStatus
	}

	grossAmount, err := strconv.ParseFloat(strings.TrimSpace(req.GrossAmount), 64)
	if err != nil {
		return errPayment.ErrAmountMismatch
	}

	var (
		txErr              error
		paymentAfterUpdate *models.Payment
		paidAt             *time.Time
		invoiceLink        string
		uploadedKey        string
		pdf                []byte
		skipKafka          bool
	)

	err = p.repository.GetTx().Transaction(func(tx *gorm.DB) error {
		existingPayment, txErr := p.repository.GetPayment().FindByOrderIDForUpdate(ctx, tx, req.OrderID.String())
		if txErr != nil {
			return txErr
		}

		if math.Abs(grossAmount-existingPayment.Amount) > 0.01 {
			return errPayment.ErrAmountMismatch
		}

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
		}

		statusChanged := existingPayment.Status == nil || *existingPayment.Status != status

		if status == constants.Settlement {
			if existingPayment.PaidAt != nil {
				paidAt = existingPayment.PaidAt
			} else {
				now := time.Now()
				paidAt = &now
			}
		}

		var transactionID, vaNumber, bank *string
		if req.TransactionID != "" {
			txID := req.TransactionID
			transactionID = &txID
		}
		if len(req.VANumbers) > 0 {
			if req.VANumbers[0].VaNumber != "" {
				va := req.VANumbers[0].VaNumber
				vaNumber = &va
			}
			if req.VANumbers[0].Bank != "" {
				b := req.VANumbers[0].Bank
				bank = &b
			}
		}

		_, txErr = p.repository.GetPayment().Update(ctx, tx, req.OrderID.String(), &dto.UpdatePaymentRequest{
			TransactionID: transactionID,
			Status:        &status,
			PaidAt:        paidAt,
			VANumber:      vaNumber,
			Bank:          bank,
			Acquirer:      req.Acquirer,
		})
		if txErr != nil {
			return txErr
		}

		paymentAfterUpdate, txErr = p.repository.GetPayment().FindByOrderIDWithTx(ctx, tx, req.OrderID.String())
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

		alreadyHasInvoice := paymentAfterUpdate.InvoiceLink != nil && *paymentAfterUpdate.InvoiceLink != ""
		if status == constants.Settlement && !alreadyHasInvoice {
			paidDay := paidAt.Format("02")
			paidMonth := p.convertToIndonesianMonth(paidAt.Format("January"))
			paidYear := paidAt.Format("2006")
			invoiceNumber := fmt.Sprintf("INV/%s/ORD/%d", time.Now().Format(time.DateOnly), p.randomNumber())
			total := util.RupiahFormat(&paymentAfterUpdate.Amount)

			bankName := ""
			if paymentAfterUpdate.Bank != nil {
				bankName = strings.ToUpper(*paymentAfterUpdate.Bank)
			}
			vaNumberVal := ""
			if paymentAfterUpdate.VANumber != nil {
				vaNumberVal = *paymentAfterUpdate.VANumber
			}
			descriptionVal := "Pembayaran Order"
			if paymentAfterUpdate.Description != nil && *paymentAfterUpdate.Description != "" {
				descriptionVal = *paymentAfterUpdate.Description
			}

			invoiceRequest := &dto.InvoiceRequest{
				InvoiceNumber: invoiceNumber,
				Data: dto.InvoiceData{
					PaymentDetail: dto.InvoicePaymentDetail{
						OrderID:       paymentAfterUpdate.OrderID.String(),
						PaymentMethod: req.PaymentType,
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
			pdf, txErr = p.generatePDF(invoiceRequest)
			if txErr != nil {
				return txErr
			}

			invoiceLink, uploadedKey, txErr = p.uploadToR2(ctx, invoiceNumber, pdf)
			if txErr != nil {
				return txErr
			}

			_, txErr = p.repository.GetPayment().Update(ctx, tx, req.OrderID.String(), &dto.UpdatePaymentRequest{
				InvoiceLink: &invoiceLink,
			})
			if txErr != nil {
				return txErr
			}
			paymentAfterUpdate.InvoiceLink = &invoiceLink
		}
		return nil
	})
	if err != nil {
		if uploadedKey != "" {
			if delErr := p.r2.DeleteFile(ctx, uploadedKey); delErr != nil {
				logrus.Errorf("failed to cleanup uploaded invoice %s: %v", uploadedKey, delErr)
			}
		}
		return err
	}

	if skipKafka {
		return nil
	}

	err = p.produceToKafka(normalizedStatusStr, paymentAfterUpdate, paidAt)
	if err != nil {
		return err
	}

	return nil
}
