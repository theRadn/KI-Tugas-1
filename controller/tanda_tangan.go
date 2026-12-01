package controller

import (
	"encoding/base64"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/theRadn/KI-Tugas-1/service"
)

type TandaTanganController struct {
	svc *service.SignatureService
}

func NewTandaTanganController(svc *service.SignatureService) *TandaTanganController {
	return &TandaTanganController{svc: svc}
}

type verifikasiUnggahanRequest struct {
	IsiBase64 string `json:"isi_base64" binding:"required"`
}

func tandaTanganError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, service.ErrPdfTerlaluBesar):
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "pemeriksaan tanda tangan gagal"})
	}
}

// POST /api/tanda-tangan/verifikasi
func (h *TandaTanganController) VerifikasiUnggahan(c *gin.Context) {
	var req verifikasiUnggahanRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	pdf, err := base64.StdEncoding.DecodeString(req.IsiBase64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "isi_base64 tidak valid"})
		return
	}
	hasil, err := h.svc.VerifikasiUnggahan(c.Request.Context(), pdf)
	if err != nil {
		tandaTanganError(c, err)
		return
	}
	c.JSON(http.StatusOK, hasil)
}
