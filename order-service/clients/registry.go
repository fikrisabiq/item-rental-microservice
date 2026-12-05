package clients

import (
	"order-service/clients/config"
	itemClient "order-service/clients/item"
	paymentClient "order-service/clients/payment"
	userClient "order-service/clients/user"
	configApp "order-service/config"
)

type ClientRegistry struct {
	user    userClient.IUserClient
	payment paymentClient.IPaymentClient
	item    itemClient.IItemClient
}

type IClientRegistry interface {
	GetUser() userClient.IUserClient
	GetPayment() paymentClient.IPaymentClient
	GetItem() itemClient.IItemClient
}

func NewClientRegistry() IClientRegistry {
	return &ClientRegistry{
		user: userClient.NewUserClient(
			config.NewClientConfig(
				config.WithBaseURL(configApp.Config.InternalService.User.Host),
				config.WithSignatureKey(configApp.Config.InternalService.User.SignatureKey),
			),
		),
		payment: paymentClient.NewPaymentClient(
			config.NewClientConfig(
				config.WithBaseURL(configApp.Config.InternalService.Payment.Host),
				config.WithSignatureKey(configApp.Config.InternalService.Payment.SignatureKey),
				config.WithInternalSignatureKey(configApp.Config.InternalService.Payment.InternalSignatureKey),
			),
		),
		item: itemClient.NewItemClient(
			config.NewClientConfig(
				config.WithBaseURL(configApp.Config.InternalService.Item.Host),
				config.WithSignatureKey(configApp.Config.InternalService.Item.SignatureKey),
				config.WithInternalSignatureKey(configApp.Config.InternalService.Item.InternalSignatureKey),
			),
		),
	}
}

func (c *ClientRegistry) GetUser() userClient.IUserClient {
	return c.user
}

func (c *ClientRegistry) GetPayment() paymentClient.IPaymentClient {
	return c.payment
}

func (c *ClientRegistry) GetItem() itemClient.IItemClient {
	return c.item
}
