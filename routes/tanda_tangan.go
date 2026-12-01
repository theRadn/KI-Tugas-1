package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/theRadn/KI-Tugas-1/controller"
	"github.com/theRadn/KI-Tugas-1/middleware"
	"github.com/theRadn/KI-Tugas-1/service"
	"gorm.io/gorm"
)

func RegisterTandaTanganRoutes(r *gin.RouterGroup, db *gorm.DB) {
	h := controller.NewTandaTanganController(service.NewSignatureService(db))

	g := r.Group("/tanda-tangan", middleware.AuthMiddleware())
	g.POST("/verifikasi", h.VerifikasiUnggahan)
	g.GET("/sertifikat", h.SertifikatSaya)
	g.POST("/sertifikat", h.BuatKunci)
}
