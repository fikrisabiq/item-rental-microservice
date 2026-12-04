package clients

import (
	"errors"
	"math"
	"time"

	"github.com/midtrans/midtrans-go"
	"github.com/midtrans/midtrans-go/coreapi"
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
	CheckTransaction(orderID string) (*coreapi.TransactionStatusResponse, error)
}

func NewMidtransClient(serverKey string, isProduction bool) IMidtransClient {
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

	expiryUnit := "minute"
	expiryDuration := int64(math.Ceil(duration.Minutes()))
	if expiryDuration < 1 {
		expiryDuration = 1
	}

	if c.IsProduction {
		isProduction = midtrans.Production
	}

	var grossAmt int64
	items := make([]midtrans.ItemDetails, 0, len(request.ItemDetails))
	for _, item := range request.ItemDetails {
		if item.Quantity <= 0 || item.Quantity > math.MaxInt32 {
			return nil, errors.New("invalid item quantity")
		}
		unitPrice := int64(math.Round(item.Amount))
		if unitPrice <= 0 {
			return nil, errors.New("invalid item amount after rounding")
		}
		grossAmt += unitPrice * int64(item.Quantity)
		items = append(items, midtrans.ItemDetails{
			ID:    item.ID,
			Price: unitPrice,
			Qty:   int32(item.Quantity),
			Name:  item.Name,
		})
	}

	snapClient.New(c.ServerKey, isProduction)
	req := &snap.Request{
		TransactionDetails: midtrans.TransactionDetails{
			OrderID:  request.OrderID,
			GrossAmt: grossAmt,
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

func (c *MidtransClient) CheckTransaction(orderID string) (*coreapi.TransactionStatusResponse, error) {
	if c.ServerKey == "" {
		return nil, errors.New("midtrans server key is not configured")
	}
	if orderID == "" {
		return nil, errors.New("order ID is required")
	}

	env := midtrans.Sandbox
	if c.IsProduction {
		env = midtrans.Production
	}

	var coreClient coreapi.Client
	coreClient.New(c.ServerKey, env)

	response, midtransErr := coreClient.CheckTransaction(orderID)
	if midtransErr != nil {
		logrus.Errorf("Error checking Midtrans transaction %s: %v", orderID, midtransErr)
		return nil, midtransErr
	}
	if response == nil {
		return nil, errors.New("empty status response from midtrans")
	}
	return response, nil
}
