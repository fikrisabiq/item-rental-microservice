package clients

import (
	"payment-service/clients/config"
	clients "payment-service/clients/user"
	config2 "payment-service/config"
)

type ClientRegistry struct {
	user clients.IUserClient
}

type IClientRegistry interface {
	GetUser() clients.IUserClient
}

func NewClientRegistry() IClientRegistry {
	return &ClientRegistry{
		user: clients.NewUserClient(
			config.NewClientConfig(
				config.WithBaseURL(config2.Config.InternalService.User.Host),
				config.WithSignatureKey(config2.Config.InternalService.User.SignatureKey),
			),
		),
	}
}

func (c *ClientRegistry) GetUser() clients.IUserClient {
	return c.user
}
