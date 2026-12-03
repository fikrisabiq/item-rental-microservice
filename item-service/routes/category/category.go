package routes

import (
	"item-service/clients"
	"item-service/constants"
	"item-service/controllers"
	"item-service/middlewares"

	"github.com/gin-gonic/gin"
)

type CategoryRoute struct {
	controller controllers.IControllerRegistry
	group      *gin.RouterGroup
	client     clients.IClientRegistry
}

type ICategoryRoute interface {
	Run()
}

func NewCategoryRoute(
	controller controllers.IControllerRegistry,
	group *gin.RouterGroup,
	client clients.IClientRegistry,
) ICategoryRoute {
	return &CategoryRoute{
		controller: controller,
		group:      group,
		client:     client,
	}
}

func (r *CategoryRoute) Run() {
	group := r.group.Group("/category")
	group.GET("", middlewares.AuthenticateWithoutToken(), r.controller.GetCategory().GetAllWithoutPagination)
	group.GET("/:uuid", middlewares.AuthenticateWithoutToken(), r.controller.GetCategory().GetByUUID)
	group.Use(middlewares.Authenticate())
	group.GET("/pagination", middlewares.CheckRole([]string{
		constants.Admin,
		constants.Customer,
	}, r.client),
		r.controller.GetCategory().GetAllWithPagination)
	group.POST("", middlewares.CheckRole([]string{
		constants.Admin,
	}, r.client),
		r.controller.GetCategory().Create)
	group.PUT("/:uuid", middlewares.CheckRole([]string{
		constants.Admin,
	}, r.client),
		r.controller.GetCategory().Update)
	group.DELETE("/:uuid", middlewares.CheckRole([]string{
		constants.Admin,
	}, r.client),
		r.controller.GetCategory().Delete)
}
