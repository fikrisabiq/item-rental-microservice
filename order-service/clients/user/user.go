package clients

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"order-service/clients/config"
	"order-service/common/util"
	config2 "order-service/config"
	"order-service/constants"
	errConstant "order-service/constants/error"
	"time"

	"github.com/google/uuid"
)

type UserClient struct {
	client config.IClientConfig
}

type IUserClient interface {
	GetUserByToken(context.Context) (*UserData, error)
	GetUserByUUID(context.Context, uuid.UUID) (*UserData, error)
}

func NewUserClient(client config.IClientConfig) IUserClient {
	return &UserClient{client: client}
}

func (u *UserClient) getUser(ctx context.Context, endpoint string) (*UserData, error) {
	token, ok := ctx.Value(constants.Token).(string)
	if !ok || token == "" {
		return nil, errConstant.ErrUnauthorized
	}

	unixTime := time.Now().Unix()
	generateAPIKey := fmt.Sprintf("%s:%s:%d",
		config2.Config.AppName,
		u.client.SignatureKey(),
		unixTime,
	)
	apiKey := util.GenerateSHA256(generateAPIKey)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set(constants.Authorization, fmt.Sprintf("Bearer %s", token))
	req.Header.Set(constants.XServiceName, config2.Config.AppName)
	req.Header.Set(constants.XApiKey, apiKey)
	req.Header.Set(constants.XRequestAt, fmt.Sprintf("%d", unixTime))

	resp, err := u.client.Client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var response UserResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&response); err != nil {
		if resp.StatusCode == http.StatusUnauthorized {
			return nil, errConstant.ErrUnauthorized
		}
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("user response: HTTP %d", resp.StatusCode)
		}
		return nil, err
	}

	if resp.StatusCode == http.StatusUnauthorized {
		return nil, errConstant.ErrUnauthorized
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("user response: %s", response.Message)
	}

	return &response.Data, nil
}

func (u *UserClient) GetUserByToken(ctx context.Context) (*UserData, error) {
	return u.getUser(ctx, fmt.Sprintf("%s/api/v1/auth/user", u.client.BaseURL()))
}

func (u *UserClient) GetUserByUUID(ctx context.Context, userUUID uuid.UUID) (*UserData, error) {
	return u.getUser(ctx, fmt.Sprintf("%s/api/v1/auth/%s", u.client.BaseURL(), userUUID))
}
