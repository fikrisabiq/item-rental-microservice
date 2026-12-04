package clients

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"order-service/clients/config"
	"order-service/common/util"
	configApp "order-service/config"
	"order-service/constants"
	errConstant "order-service/constants/error"
	"order-service/domain/dto"
	"time"

	"github.com/google/uuid"
)

type PaymentClient struct {
	client config.IClientConfig
}

type IPaymentClient interface {
	GetPaymentByUUID(context.Context, uuid.UUID) (*PaymentData, error)
	CreatePaymentLink(context.Context, *dto.PaymentRequest) (*PaymentData, error)
}

func NewPaymentClient(client config.IClientConfig) IPaymentClient {
	return &PaymentClient{client: client}
}

func (p *PaymentClient) setHeaders(req *http.Request, token string) {
	unixTime := time.Now().Unix()
	generateAPIKey := fmt.Sprintf("%s:%s:%d",
		configApp.Config.AppName,
		p.client.SignatureKey(),
		unixTime,
	)
	apiKey := util.GenerateSHA256(generateAPIKey)

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set(constants.Authorization, fmt.Sprintf("Bearer %s", token))
	req.Header.Set(constants.XServiceName, configApp.Config.AppName)
	req.Header.Set(constants.XApiKey, apiKey)
	req.Header.Set(constants.XRequestAt, fmt.Sprintf("%d", unixTime))
}

func (p *PaymentClient) GetPaymentByUUID(ctx context.Context, paymentUUID uuid.UUID) (*PaymentData, error) {
	token, ok := ctx.Value(constants.Token).(string)
	if !ok || token == "" {
		return nil, errConstant.ErrUnauthorized
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		fmt.Sprintf("%s/api/v1/payment/%s", p.client.BaseURL(), paymentUUID),
		nil,
	)
	if err != nil {
		return nil, err
	}
	p.setHeaders(req, token)

	resp, err := p.client.Client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var response PaymentResponse
	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("payment response: HTTP %d", resp.StatusCode)
		}
		return nil, err
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("payment response: %s", response.Message)
	}

	return &response.Data, nil
}

func (p *PaymentClient) CreatePaymentLink(ctx context.Context, reqPayload *dto.PaymentRequest) (*PaymentData, error) {
	token, ok := ctx.Value(constants.Token).(string)
	if !ok || token == "" {
		return nil, errConstant.ErrUnauthorized
	}

	body, err := json.Marshal(reqPayload)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		fmt.Sprintf("%s/api/v1/payment", p.client.BaseURL()),
		bytes.NewReader(body),
	)
	if err != nil {
		return nil, err
	}
	p.setHeaders(req, token)

	resp, err := p.client.Client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var response PaymentResponse
	if resp.StatusCode != http.StatusCreated {
		if err = json.Unmarshal(bodyBytes, &response); err != nil {
			return nil, fmt.Errorf("payment response status %d: %w", resp.StatusCode, err)
		}
		return nil, fmt.Errorf("payment response: %s", response.Message)
	}

	if err = json.Unmarshal(bodyBytes, &response); err != nil {
		return nil, err
	}

	return &response.Data, nil
}
