package router

import (
	"github.com/QuantumNous/new-api/controller"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/gin-gonic/gin"
)

func registerSystemSettingRoutes(apiRouter *gin.RouterGroup) {
	concurrencyRoute := apiRouter.Group("/concurrency")
	concurrencyRoute.Use(middleware.RootAuth())
	{
		concurrencyRoute.GET("/setting", controller.GetConcurrencySetting)
		concurrencyRoute.PUT("/setting", controller.UpdateConcurrencySetting)
	}

	timeDynamicRatioRoute := apiRouter.Group("/time-dynamic-ratio")
	timeDynamicRatioRoute.Use(middleware.RootAuth())
	{
		timeDynamicRatioRoute.GET("/", controller.GetTimeDynamicRatio)
		timeDynamicRatioRoute.PUT("/", controller.UpdateTimeDynamicRatio)
	}

	regionBlockRoute := apiRouter.Group("/region-block")
	regionBlockRoute.Use(middleware.RootAuth())
	{
		regionBlockRoute.GET("/", controller.GetRegionBlockStatus)
		regionBlockRoute.PUT("/", controller.UpdateRegionBlockStatus)
	}
}
