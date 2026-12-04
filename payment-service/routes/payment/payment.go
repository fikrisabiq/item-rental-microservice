package routes

import (
	"github.com/gin-gonic/gin"
	"payment-service/clients"
	"payment-service/constants"
	controllers "payment-service/controllers/http"
	"payment-service/middlewares"
)

type PaymentRoute struct {
	controller controllers.IControllerRegistry
	client     clients.IClientRegistry
	group      *gin.RouterGroup
}

type IPaymentRoute interface {
	Run()
}

func NewPaymentRoute(
	group *gin.RouterGroup,
	controller controllers.IControllerRegistry,
	client clients.IClientRegistry,
) IPaymentRoute {
	return &PaymentRoute{
		controller: controller,
		client:     client,
		group:      group,
	}
}

func (p *PaymentRoute) Run() {
	group := p.group.Group("/payment")
	group.POST("/webhook", p.controller.GetPayment().Webhook)
	group.GET("",
		middlewares.Authenticate(),
		middlewares.CheckRole([]string{
			constants.Admin,
			constants.Customer,
		}, p.client),
		p.controller.GetPayment().GetAllWithPagination,
	)
	group.GET("/:uuid",
		middlewares.Authenticate(),
		middlewares.CheckRole([]string{
			constants.Admin,
			constants.Customer,
		}, p.client),
		p.controller.GetPayment().GetByUUID,
	)
	group.POST("",
		middlewares.Authenticate(),
		middlewares.CheckRole([]string{
			constants.Customer,
		}, p.client),
		p.controller.GetPayment().Create,
	)
}
