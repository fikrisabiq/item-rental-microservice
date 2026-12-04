package clients

import (
	"order-service/clients/config"
	itemClient "order-service/clients/item"
	paymentClient "order-service/clients/payment"
	userClient "order-service/clients/user"
	configApp "order-service/config"
)

type ClientRegistry struct{}

type IClientRegistry interface {
	GetUser() userClient.IUserClient
	GetPayment() paymentClient.IPaymentClient
	GetItem() itemClient.IItemClient
}

func NewClientRegistry() IClientRegistry {
	return &ClientRegistry{}
}

func (c *ClientRegistry) GetUser() userClient.IUserClient {
	return userClient.NewUserClient(
		config.NewClientConfig(
			config.WithBaseURL(configApp.Config.InternalService.User.Host),
			config.WithSignatureKey(configApp.Config.InternalService.User.SignatureKey),
		))
}

func (c *ClientRegistry) GetPayment() paymentClient.IPaymentClient {
	return paymentClient.NewPaymentClient(
		config.NewClientConfig(
			config.WithBaseURL(configApp.Config.InternalService.Payment.Host),
			config.WithSignatureKey(configApp.Config.InternalService.Payment.SignatureKey),
		))
}

func (c *ClientRegistry) GetItem() itemClient.IItemClient {
	return itemClient.NewItemClient(
		config.NewClientConfig(
			config.WithBaseURL(configApp.Config.InternalService.Item.Host),
			config.WithSignatureKey(configApp.Config.InternalService.Item.SignatureKey),
		))
}
