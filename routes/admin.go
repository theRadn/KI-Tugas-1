package routes

import (
	"net/http"

	"github.com/theRadn/KI-Tugas-1/middleware"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func RegisterAdminRoutes(router *gin.RouterGroup, db *gorm.DB) {
	// Initialize your admin repository, service, and controller here when ready
	// adminRepo := repository.NewAdminRepository(db)
	// adminService := service.NewAdminService(adminRepo)
	// adminController := controller.NewAdminController(adminService)

	admin := router.Group("/admin")
	admin.Use(middleware.AuthMiddleware(), middleware.RequireRole("admin"))
	{
		admin.GET("/dashboard", func(c *gin.Context) {
			userID, _ := c.Get("userID")
			c.JSON(http.StatusOK, gin.H{
				"message": "Selamat datang di dashboard admin",
				"user_id": userID,
			})
		})
	}
}
