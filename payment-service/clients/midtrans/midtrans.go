package clients

import (
	"errors"
	"math"
	"time"

	"github.com/midtrans/midtrans-go"
	"github.com/midtrans/midtrans-go/snap"
	"github.com/sirupsen/logrus"
	errConstant "payment-service/constants/error/payment"
	"payment-service/domain/dto"
)

type MidtransClient struct {
	ServerKey    string
	IsProduction bool
}

type IMidtransClient interface {
	CreatePaymentLink(request *dto.PaymentRequest) (*MidtransData, error)
}

func NewMidtransClient(serverKey string, isProduction bool) *MidtransClient {
	return &MidtransClient{
		ServerKey:    serverKey,
		IsProduction: isProduction,
	}
}

func (c *MidtransClient) CreatePaymentLink(request *dto.PaymentRequest) (*MidtransData, error) {
	if c.ServerKey == "" {
		return nil, errors.New("midtrans server key is not configured")
	}
	if request == nil || request.CustomerDetail == nil || len(request.ItemDetails) == 0 {
		return nil, errors.New("invalid payment request: customer detail and item details are required")
	}

	var (
		snapClient   snap.Client
		isProduction = midtrans.Sandbox
	)

	expiryDateTime := request.ExpiredAt
	currentTime := time.Now()
	duration := expiryDateTime.Sub(currentTime)
	if duration <= 0 {
		logrus.Errorf("Expired at is invalid")
		return nil, errConstant.ErrExpireAtInvalid
	}

	var (
		expiryUnit     string
		expiryDuration int64
	)
	if duration.Hours() >= 24 {
		expiryUnit = "day"
		expiryDuration = int64(duration.Hours() / 24)
	} else if duration.Hours() >= 1 {
		expiryUnit = "hour"
		expiryDuration = int64(duration.Hours())
	} else {
		expiryUnit = "minute"
		expiryDuration = int64(math.Ceil(duration.Minutes()))
		if expiryDuration < 1 {
			expiryDuration = 1
		}
	}

	if c.IsProduction {
		isProduction = midtrans.Production
	}

	items := make([]midtrans.ItemDetails, 0, len(request.ItemDetails))
	for _, item := range request.ItemDetails {
		items = append(items, midtrans.ItemDetails{
			ID:    item.ID,
			Price: int64(item.Amount),
			Qty:   int32(item.Quantity),
			Name:  item.Name,
		})
	}

	snapClient.New(c.ServerKey, isProduction)
	req := &snap.Request{
		TransactionDetails: midtrans.TransactionDetails{
			OrderID:  request.OrderID,
			GrossAmt: int64(request.Amount),
		},
		CustomerDetail: &midtrans.CustomerDetails{
			FName: request.CustomerDetail.Name,
			Email: request.CustomerDetail.Email,
			Phone: request.CustomerDetail.Phone,
		},
		Items: &items,
		Expiry: &snap.ExpiryDetails{
			Unit:     expiryUnit,
			Duration: expiryDuration,
		},
	}

	response, err := snapClient.CreateTransaction(req)
	if err != nil {
		logrus.Errorf("Error create transaction: %v", err)
		return nil, err
	}
	if response == nil {
		return nil, errors.New("empty response from midtrans")
	}

	return &MidtransData{
		RedirectURL: response.RedirectURL,
		Token:       response.Token,
	}, nil
}
