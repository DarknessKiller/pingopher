package router

import (
	"net/http"

	"github.com/DarknessKiller/pingopher/internal/bootstrap"
	"github.com/DarknessKiller/pingopher/internal/handler"
	notification_handler "github.com/DarknessKiller/pingopher/internal/handler/notification"
	uptime_handler "github.com/DarknessKiller/pingopher/internal/handler/uptime"
	"github.com/gin-gonic/gin"
)

func Router(bs *bootstrap.Bootstrap) *gin.Engine {

	if bs.Config.Env == "production" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.Default()
	r.HandleMethodNotAllowed = true
	r.LoadHTMLFiles("./frontend/dist/index.html")
	r.Static("/assets", "./frontend/dist/assets")

	handler := handler.New(bs)
	uptimeHandler := uptime_handler.New(bs.UptimeService, bs.NotificationService, bs.UptimeScheduler)
	notificationHandler := notification_handler.New(bs.NotificationService)

	r.GET("/", handler.Dashboard)

	v1 := r.Group("/api/v1")
	origins := http.NewCrossOriginProtection()
	v1.Use(func(ctx *gin.Context) {
		if err := origins.Check(ctx.Request); err != nil {
			ctx.AbortWithStatusJSON(http.StatusForbidden, gin.H{"status": "error", "message": "cross-origin request denied"})
		}
	})
	{
		v1.GET("/health", handler.Health)
		v1.POST("/migration", handler.Migration)

		uptime := v1.Group("/uptime")
		{
			uptime.POST("/create", uptimeHandler.CreateHost)
			uptime.GET("/all", uptimeHandler.GetAllHosts)
			hostGroup := uptime.Group("/:hostId")
			{
				hostGroup.PUT("", uptimeHandler.UpdateHost)
				hostGroup.DELETE("", uptimeHandler.DeleteHostAndNotifications)
				hostGroup.POST("", uptimeHandler.PingHost)
				hostGroup.GET("/history", uptimeHandler.GetHistory)

				notification := hostGroup.Group("/notification")
				{
					notification.POST("", notificationHandler.CreateNotification)
					notification.GET("", notificationHandler.GetAllNotificationsForHost)
					notification.DELETE("/:notificationId", notificationHandler.DeleteNotification)
					notification.PUT(":notificationId", notificationHandler.UpdateNotification)
				}
			}
		}
	}
	return r
}
