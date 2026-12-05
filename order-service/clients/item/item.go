package clients

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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
	AdjustStock(context.Context, *dto.AdjustItemStockRequest) error
}

func NewItemClient(client config.IClientConfig) IItemClient {
	return &ItemClient{client: client}
}

func (i *ItemClient) setHeaders(ctx context.Context, req *http.Request) {
	unixTime := time.Now().Unix()
	generateAPIKey := fmt.Sprintf("%s:%s:%d",
		configApp.Config.AppName,
		i.client.SignatureKey(),
		unixTime,
	)
	apiKey := util.GenerateSHA256(generateAPIKey)

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set(constants.XServiceName, configApp.Config.AppName)
	req.Header.Set(constants.XApiKey, apiKey)
	req.Header.Set(constants.XRequestAt, fmt.Sprintf("%d", unixTime))

	if token, ok := ctx.Value(constants.Token).(string); ok && token != "" {
		req.Header.Set(constants.Authorization, fmt.Sprintf("Bearer %s", token))
	}
}

func (i *ItemClient) setInternalHeaders(ctx context.Context, req *http.Request) error {
	internalKey := i.client.InternalSignatureKey()
	if internalKey == "" {
		return errors.New("item service internal signature key is not configured")
	}

	unixTime := fmt.Sprintf("%d", time.Now().Unix())
	payload := fmt.Sprintf("%s\n%s\n%s\n%s",
		configApp.Config.AppName,
		req.Method,
		req.URL.Path,
		unixTime,
	)
	mac := hmac.New(sha256.New, []byte(internalKey))
	mac.Write([]byte(payload))
	apiKey := hex.EncodeToString(mac.Sum(nil))

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set(constants.XServiceName, configApp.Config.AppName)
	req.Header.Set(constants.XApiKey, apiKey)
	req.Header.Set(constants.XRequestAt, unixTime)

	if token, ok := ctx.Value(constants.Token).(string); ok && token != "" {
		req.Header.Set(constants.Authorization, fmt.Sprintf("Bearer %s", token))
	}
	return nil
}

func (i *ItemClient) GetItemByUUID(ctx context.Context, itemUUID uuid.UUID) (*ItemData, error) {
	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		fmt.Sprintf("%s/api/v1/item/%s", i.client.BaseURL(), itemUUID),
		nil,
	)
	if err != nil {
		return nil, err
	}
	i.setHeaders(ctx, req)

	resp, err := i.client.Client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	bodyBytes, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}

	var response ItemResponse
	if len(bodyBytes) > 0 {
		if err := json.Unmarshal(bodyBytes, &response); err != nil {
			if resp.StatusCode == http.StatusNotFound {
				return nil, errOrder.ErrItemNotFound
			}
			if resp.StatusCode != http.StatusOK {
				return nil, fmt.Errorf("item response status %d: %w", resp.StatusCode, err)
			}
			return nil, err
		}
	}

	if resp.StatusCode == http.StatusNotFound {
		return nil, errOrder.ErrItemNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("item response: %v", response.Message)
	}
	if len(bodyBytes) == 0 {
		return nil, errors.New("item response: empty body")
	}

	return &response.Data, nil
}

func (i *ItemClient) AdjustStock(ctx context.Context, request *dto.AdjustItemStockRequest) error {
	body, err := json.Marshal(request)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPatch,
		fmt.Sprintf("%s/api/v1/item/stock", i.client.BaseURL()),
		bytes.NewReader(body),
	)
	if err != nil {
		return err
	}
	if err = i.setInternalHeaders(ctx, req); err != nil {
		return err
	}

	resp, err := i.client.Client().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	bodyBytes, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}

	var response struct {
		Status  string `json:"status"`
		Message any    `json:"message"`
	}
	if resp.StatusCode != http.StatusOK {
		if len(bodyBytes) > 0 {
			if unmarshalErr := json.Unmarshal(bodyBytes, &response); unmarshalErr != nil {
				if resp.StatusCode == http.StatusNotFound {
					return errOrder.ErrItemNotFound
				}
				return fmt.Errorf("item response status %d: %w", resp.StatusCode, unmarshalErr)
			}
		}
		if resp.StatusCode == http.StatusNotFound {
			return errOrder.ErrItemNotFound
		}
		if resp.StatusCode == http.StatusConflict {
			lowerMsg := strings.ToLower(fmt.Sprint(response.Message))
			if strings.Contains(lowerMsg, "stock") {
				return errOrder.ErrItemOutOfStock
			}
			return errOrder.ErrItemNotAvailable
		}
		return fmt.Errorf("item response: %v", response.Message)
	}

	if len(bodyBytes) > 0 {
		if err = json.Unmarshal(bodyBytes, &response); err != nil {
			return err
		}
	}

	return nil
}
