package clients

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"order-service/clients/config"
	"order-service/common/util"
	configApp "order-service/config"
	"order-service/constants"
	errOrder "order-service/constants/error/order"
	"order-service/domain/dto"
	"strings"
	"time"

	"github.com/google/uuid"
)

type ItemClient struct {
	client config.IClientConfig
}

type IItemClient interface {
	GetItemByUUID(context.Context, uuid.UUID) (*ItemData, error)
	UpdateStatus(context.Context, *dto.UpdateItemStatusRequest) error
	AdjustStock(context.Context, *dto.AdjustItemStockRequest) error
}

func NewItemClient(client config.IClientConfig) IItemClient {
	return &ItemClient{client: client}
}

func (i *ItemClient) GetItemByUUID(ctx context.Context, itemUUID uuid.UUID) (*ItemData, error) {
	unixTime := time.Now().Unix()
	generateAPIKey := fmt.Sprintf("%s:%s:%d",
		configApp.Config.AppName,
		i.client.SignatureKey(),
		unixTime,
	)
	apiKey := util.GenerateSHA256(generateAPIKey)

	req := i.client.Client().Clone().
		Set(constants.XServiceName, configApp.Config.AppName).
		Set(constants.XApiKey, apiKey).
		Set(constants.XRequestAt, fmt.Sprintf("%d", unixTime))

	if token, ok := ctx.Value(constants.Token).(string); ok && token != "" {
		req = req.Set(constants.Authorization, fmt.Sprintf("Bearer %s", token))
	}

	var response ItemResponse
	resp, _, errs := req.
		Get(fmt.Sprintf("%s/api/v1/item/%s", i.client.BaseURL(), itemUUID)).
		EndStruct(&response)
	if len(errs) > 0 {
		return nil, errs[0]
	}

	if resp == nil {
		return nil, fmt.Errorf("item response: empty response")
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("item response: %v", response.Message)
	}

	return &response.Data, nil
}

func (i *ItemClient) UpdateStatus(ctx context.Context, request *dto.UpdateItemStatusRequest) error {
	unixTime := time.Now().Unix()
	generateAPIKey := fmt.Sprintf("%s:%s:%d",
		configApp.Config.AppName,
		i.client.SignatureKey(),
		unixTime,
	)
	apiKey := util.GenerateSHA256(generateAPIKey)

	body, err := json.Marshal(request)
	if err != nil {
		return err
	}

	req := i.client.Client().Clone().
		Patch(fmt.Sprintf("%s/api/v1/item/status", i.client.BaseURL())).
		Set(constants.XServiceName, configApp.Config.AppName).
		Set(constants.XApiKey, apiKey).
		Set(constants.XRequestAt, fmt.Sprintf("%d", unixTime))

	if token, ok := ctx.Value(constants.Token).(string); ok && token != "" {
		req = req.Set(constants.Authorization, fmt.Sprintf("Bearer %s", token))
	}

	resp, bodyResp, errs := req.
		Send(string(body)).
		End()
	if len(errs) > 0 {
		return errs[0]
	}

	if resp == nil {
		return fmt.Errorf("item response: empty response")
	}

	var response struct {
		Status  string `json:"status"`
		Message any    `json:"message"`
	}
	if resp.StatusCode != http.StatusOK {
		if err = json.Unmarshal([]byte(bodyResp), &response); err != nil {
			return fmt.Errorf("item response status %d: %w", resp.StatusCode, err)
		}
		return fmt.Errorf("item response: %v", response.Message)
	}

	if bodyResp != "" {
		if err = json.Unmarshal([]byte(bodyResp), &response); err != nil {
			return err
		}
	}

	return nil
}

func (i *ItemClient) AdjustStock(ctx context.Context, request *dto.AdjustItemStockRequest) error {
	unixTime := time.Now().Unix()
	generateAPIKey := fmt.Sprintf("%s:%s:%d",
		configApp.Config.AppName,
		i.client.SignatureKey(),
		unixTime,
	)
	apiKey := util.GenerateSHA256(generateAPIKey)

	body, err := json.Marshal(request)
	if err != nil {
		return err
	}

	req := i.client.Client().Clone().
		Patch(fmt.Sprintf("%s/api/v1/item/stock", i.client.BaseURL())).
		Set(constants.XServiceName, configApp.Config.AppName).
		Set(constants.XApiKey, apiKey).
		Set(constants.XRequestAt, fmt.Sprintf("%d", unixTime))

	if token, ok := ctx.Value(constants.Token).(string); ok && token != "" {
		req = req.Set(constants.Authorization, fmt.Sprintf("Bearer %s", token))
	}

	resp, bodyResp, errs := req.
		Send(string(body)).
		End()
	if len(errs) > 0 {
		return errs[0]
	}

	if resp == nil {
		return fmt.Errorf("item response: empty response")
	}

	var response struct {
		Status  string `json:"status"`
		Message any    `json:"message"`
	}
	if resp.StatusCode != http.StatusOK {
		if err = json.Unmarshal([]byte(bodyResp), &response); err != nil {
			return fmt.Errorf("item response status %d: %w", resp.StatusCode, err)
		}
		if resp.StatusCode == http.StatusConflict {
			lowerMsg := strings.ToLower(fmt.Sprint(response.Message))
			if strings.Contains(lowerMsg, "stock") {
				return errOrder.ErrItemOutOfStock
			}
			if strings.Contains(lowerMsg, "available") {
				return errOrder.ErrItemNotAvailable
			}
		}
		return fmt.Errorf("item response: %v", response.Message)
	}

	if bodyResp != "" {
		if err = json.Unmarshal([]byte(bodyResp), &response); err != nil {
			return err
		}
	}

	return nil
}
