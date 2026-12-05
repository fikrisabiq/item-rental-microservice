package routes

import (
	"time"
	"user-service/controllers"
	"user-service/middlewares"

	"github.com/didip/tollbooth"
	"github.com/didip/tollbooth/limiter"
	"github.com/gin-gonic/gin"
)

type UserRoute struct {
	controller controllers.IControllerRegistry
	group      *gin.RouterGroup
}

type IUserRoute interface {
	Run()
}

func NewUserRoute(controller controllers.IControllerRegistry, group *gin.RouterGroup) IUserRoute {
	return &UserRoute{controller: controller, group: group}
}

func (u *UserRoute) Run() {
	loginLimiter := tollbooth.NewLimiter(10.0/60.0, &limiter.ExpirableOptions{
		DefaultExpirationTTL: time.Minute,
	})
	loginLimiter.SetBurst(5)

	registerLimiter := tollbooth.NewLimiter(10.0/60.0, &limiter.ExpirableOptions{
		DefaultExpirationTTL: time.Minute,
	})
	registerLimiter.SetBurst(5)

	group := u.group.Group("/auth")
	group.GET("/user", middlewares.Authentication(), u.controller.GetUserController().GetUserLogin)
	group.GET("/:uuid", middlewares.Authentication(), u.controller.GetUserController().GetUserByUUID)
	group.POST("/login", middlewares.RateLimiter(loginLimiter), u.controller.GetUserController().Login)
	group.POST("/register", middlewares.RateLimiter(registerLimiter), u.controller.GetUserController().Register)
	group.PUT("/:uuid", middlewares.Authentication(), u.controller.GetUserController().Update)
}
