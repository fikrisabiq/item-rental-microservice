package clients

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"item-service/clients/config"
	"item-service/common/util"
	config2 "item-service/config"
	"item-service/constants"
	errConstant "item-service/constants/error"
	"net/http"
	"time"
)

type UserClient struct {
	client config.IClientConfig
}

type IUserClient interface {
	GetUserByToken(context.Context) (*UserData, error)
}

func NewUserClient(client config.IClientConfig) IUserClient {
	return &UserClient{client: client}
}

func (u *UserClient) GetUserByToken(ctx context.Context) (*UserData, error) {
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

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		fmt.Sprintf("%s/api/v1/auth/user", u.client.BaseURL()),
		nil,
	)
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
