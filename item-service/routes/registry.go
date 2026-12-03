package routes

import (
	"item-service/clients"
	"item-service/controllers"
	categoryRoute "item-service/routes/category"
	itemRoute "item-service/routes/item"

	"github.com/gin-gonic/gin"
)

type Registry struct {
	controller controllers.IControllerRegistry
	group      *gin.RouterGroup
	client     clients.IClientRegistry
}

type IRegistry interface {
	Serve()
}

func NewRouteRegistry(
	controller controllers.IControllerRegistry,
	group *gin.RouterGroup,
	client clients.IClientRegistry,
) IRegistry {
	return &Registry{
		controller: controller,
		group:      group,
		client:     client,
	}
}

func (r *Registry) categoryRoute() categoryRoute.ICategoryRoute {
	return categoryRoute.NewCategoryRoute(r.controller, r.group, r.client)
}

func (r *Registry) itemRoute() itemRoute.IItemRoute {
	return itemRoute.NewItemRoute(r.controller, r.group, r.client)
}

func (r *Registry) Serve() {
	r.categoryRoute().Run()
	r.itemRoute().Run()
}
