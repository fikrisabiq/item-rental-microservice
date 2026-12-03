package routes

import (
	"item-service/clients"
	"item-service/constants"
	"item-service/controllers"
	"item-service/middlewares"

	"github.com/gin-gonic/gin"
)

type ItemRoute struct {
	controller controllers.IControllerRegistry
	group      *gin.RouterGroup
	client     clients.IClientRegistry
}

type IItemRoute interface {
	Run()
}

func NewItemRoute(
	controller controllers.IControllerRegistry,
	group *gin.RouterGroup,
	client clients.IClientRegistry,
) IItemRoute {
	return &ItemRoute{
		controller: controller,
		group:      group,
		client:     client,
	}
}

func (r *ItemRoute) Run() {
	group := r.group.Group("/item")
	group.GET("", middlewares.AuthenticateWithoutToken(), r.controller.GetItem().GetAllWithoutPagination)
	group.GET("/:uuid", middlewares.AuthenticateWithoutToken(), r.controller.GetItem().GetByUUID)
	group.PATCH("/status", middlewares.AuthenticateWithoutToken(), r.controller.GetItem().UpdateStatus)
	group.Use(middlewares.Authenticate())
	group.GET("/pagination", middlewares.CheckRole([]string{
		constants.Admin,
		constants.Customer,
	}, r.client),
		r.controller.GetItem().GetAllWithPagination)
	group.POST("", middlewares.CheckRole([]string{
		constants.Admin,
	}, r.client),
		r.controller.GetItem().Create)
	group.PUT("/:uuid", middlewares.CheckRole([]string{
		constants.Admin,
	}, r.client),
		r.controller.GetItem().Update)
	group.DELETE("/:uuid", middlewares.CheckRole([]string{
		constants.Admin,
	}, r.client),
		r.controller.GetItem().Delete)
}
