package controller

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/theRadn/KI-Tugas-1/dto"
	"github.com/theRadn/KI-Tugas-1/service"
)

type BerbagiController struct {
	svc service.BerbagiService
}

func NewBerbagiController(svc service.BerbagiService) *BerbagiController {
	return &BerbagiController{svc: svc}
}

func userIDDariContext(c *gin.Context) (uuid.UUID, bool) {
	raw := c.GetString("userID")
	if raw == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return uuid.Nil, false
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid user id"})
		return uuid.Nil, false
	}
	return id, true
}

func mapBerbagiError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, service.ErrBerbagiTidakDitemukan),
		errors.Is(err, service.ErrKunciPublikBelumAda):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, service.ErrBerbagiTidakDiizinkan),
		errors.Is(err, service.ErrBerbagiBerkasSalah),
		errors.Is(err, service.ErrBerbagiDiriSendiri):
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
	case errors.Is(err, service.ErrBerbagiTidakAktif):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, service.ErrBerbagiKedaluwarsa):
		c.JSON(http.StatusGone, gin.H{"error": err.Error()})
	case errors.Is(err, service.ErrBerbagiCakupanSalah),
		errors.Is(err, service.ErrBerbagiDurasiSalah),
		errors.Is(err, service.ErrBerbagiBukanPdf),
		errors.Is(err, service.ErrKunciPublikTidakValid),
		errors.Is(err, service.ErrKunciBersamaTidakValid),
		errors.Is(err, service.ErrBerbagiKodeAktivasiSalah):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	}
}

// POST /api/berbagi
func (h *BerbagiController) Buat(c *gin.Context) {
	userID, ok := userIDDariContext(c)
	if !ok {
		return
	}
	var req dto.BuatPermintaanBerbagiRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	resp, err := h.svc.BuatPermintaan(c.Request.Context(), userID, req)
	if err != nil {
		mapBerbagiError(c, err)
		return
	}
	c.JSON(http.StatusCreated, resp)
}

// GET /api/berbagi/masuk
func (h *BerbagiController) DaftarMasuk(c *gin.Context) {
	userID, ok := userIDDariContext(c)
	if !ok {
		return
	}
	list, err := h.svc.DaftarMasuk(c.Request.Context(), userID)
	if err != nil {
		mapBerbagiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"permintaan": list})
}

// GET /api/berbagi/keluar
func (h *BerbagiController) DaftarKeluar(c *gin.Context) {
	userID, ok := userIDDariContext(c)
	if !ok {
		return
	}
	list, err := h.svc.DaftarKeluar(c.Request.Context(), userID)
	if err != nil {
		mapBerbagiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"permintaan": list})
}

// GET /api/berbagi/:id
func (h *BerbagiController) Detail(c *gin.Context) {
	userID, ok := userIDDariContext(c)
	if !ok {
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id tidak valid"})
		return
	}
	resp, err := h.svc.Detail(c.Request.Context(), userID, id)
	if err != nil {
		mapBerbagiError(c, err)
		return
	}
	c.JSON(http.StatusOK, resp)
}

// POST /api/berbagi/:id/jawab
func (h *BerbagiController) Jawab(c *gin.Context) {
	userID, ok := userIDDariContext(c)
	if !ok {
		return
	}

	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id tidak valid"})
		return
	}

	var req dto.JawabPermintaanBerbagiRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	err = h.svc.Jawab(
		c.Request.Context(),
		userID,
		id,
		req,
	)
	if err != nil {
		mapBerbagiError(c, err)
		return
	}

	response := gin.H{
		"status": "ok",
		"mode":   req.Mode,
	}

	if req.Setuju && req.Mode == "manual" {
		response["status"] = "menunggu_aktivasi"
	} else if req.Setuju {
		response["status"] = "disetujui"
	}

	c.JSON(http.StatusOK, response)
}

// POST /api/berbagi/:id/aktifkan
func (h *BerbagiController) Aktifkan(c *gin.Context) {
	userID, ok := userIDDariContext(c)
	if !ok {
		return
	}

	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "id tidak valid",
		})
		return
	}

	var req dto.AktifkanBerbagiRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": err.Error(),
		})
		return
	}

	err = h.svc.Aktifkan(
		c.Request.Context(),
		userID,
		id,
		req.Kode,
	)
	if err != nil {
		mapBerbagiError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "disetujui",
		"message": "Akses berbagi berhasil diaktifkan",
	})
}

// POST /api/berbagi/:id/cabut
func (h *BerbagiController) Cabut(c *gin.Context) {
	userID, ok := userIDDariContext(c)
	if !ok {
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id tidak valid"})
		return
	}
	if err := h.svc.Cabut(c.Request.Context(), userID, id); err != nil {
		mapBerbagiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "dicabut"})
}

// POST /api/berbagi/kirim-kunci
func (h *BerbagiController) KirimKunci(c *gin.Context) {
	userID, ok := userIDDariContext(c)
	if !ok {
		return
	}
	var req dto.KirimKunciRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := h.svc.KirimKunci(c.Request.Context(), userID, req); err != nil {
		mapBerbagiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Paket kunci terkirim ke email penerima"})
}

// GET /api/berbagi/:id/biodata/:tab
func (h *BerbagiController) LihatBiodata(c *gin.Context) {
	userID, ok := userIDDariContext(c)
	if !ok {
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id tidak valid"})
		return
	}
	data, err := h.svc.LihatBiodata(c.Request.Context(), userID, id, c.Param("tab"))
	if err != nil {
		mapBerbagiError(c, err)
		return
	}
	c.JSON(http.StatusOK, data)
}

// GET /api/berbagi/:id/berkas/:berkasID
func (h *BerbagiController) LihatBerkas(c *gin.Context) {
	userID, ok := userIDDariContext(c)
	if !ok {
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id tidak valid"})
		return
	}
	berkasID, err := uuid.Parse(c.Param("berkasID"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "berkas id tidak valid"})
		return
	}
	resp, err := h.svc.LihatBerkas(c.Request.Context(), userID, id, berkasID)
	if err != nil {
		mapBerbagiError(c, err)
		return
	}
	c.JSON(http.StatusOK, resp)
}

// GET /api/berbagi/:id/berkas/:berkasID/chunk/:index
func (h *BerbagiController) LihatChunk(c *gin.Context) {
	userID, ok := userIDDariContext(c)
	if !ok {
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id tidak valid"})
		return
	}
	berkasID, err := uuid.Parse(c.Param("berkasID"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "berkas id tidak valid"})
		return
	}
	var index int
	if _, err := fmt.Sscanf(c.Param("index"), "%d", &index); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "index tidak valid"})
		return
	}
	resp, err := h.svc.LihatChunk(c.Request.Context(), userID, id, berkasID, index)
	if err != nil {
		mapBerbagiError(c, err)
		return
	}
	c.JSON(http.StatusOK, resp)
}

func (h *BerbagiController) GetAllUsersWithStatusBerbagi(c *gin.Context) {
	requesterID, ok := userIDDariContext(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{
			"message": "Unauthorized",
		})
		return
	}

	users, err := h.svc.GetAllUsersWithStatusBerbagi(requesterID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"message": "Failed to retrieve users",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Users retrieved successfully",
		"data":    users,
	})
}

// DELETE /api/berbagi/:id
func (h *BerbagiController) Batalkan(c *gin.Context) {
	pemintaID, ok := userIDDariContext(c)
	if !ok {
		return
	}

	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"message": "ID permintaan tidak valid",
		})
		return
	}

	if err := h.svc.Batalkan(c.Request.Context(), pemintaID, id); err != nil {
		mapBerbagiError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Permintaan berhasil dibatalkan",
	})
}

// GET /api/berbagi/:id/berkas/:berkasID/info
func (h *BerbagiController) InfoBerkas(c *gin.Context) {
	userID, ok := userIDDariContext(c)
	if !ok {
		return
	}

	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "id tidak valid",
		})
		return
	}

	berkasID, err := uuid.Parse(c.Param("berkasID"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "berkas id tidak valid",
		})
		return
	}

	resp, err := h.svc.InfoBerkas(
		c.Request.Context(),
		userID,
		id,
		berkasID,
	)
	if err != nil {
		mapBerbagiError(c, err)
		return
	}

	c.JSON(http.StatusOK, resp)
}

// PUT /api/berbagi/kunci-publik
func (h *BerbagiController) SimpanKunciPublik(c *gin.Context) {
	userID, ok := userIDDariContext(c)
	if !ok {
		return
	}
	var req dto.SimpanKunciPublikRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	resp, err := h.svc.SimpanKunciPublik(c.Request.Context(), userID, req)
	if err != nil {
		mapBerbagiError(c, err)
		return
	}
	c.JSON(http.StatusOK, resp)
}

// GET /api/berbagi/kunci-publik
func (h *BerbagiController) KunciPublikSaya(c *gin.Context) {
	userID, ok := userIDDariContext(c)
	if !ok {
		return
	}
	resp, err := h.svc.KunciPublikSaya(c.Request.Context(), userID)
	if err != nil {
		mapBerbagiError(c, err)
		return
	}
	c.JSON(http.StatusOK, resp)
}

// GET /api/berbagi/:id/kunci-peminta
func (h *BerbagiController) KunciPublikPeminta(c *gin.Context) {
	userID, ok := userIDDariContext(c)
	if !ok {
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id tidak valid"})
		return
	}
	resp, err := h.svc.KunciPublikPeminta(c.Request.Context(), userID, id)
	if err != nil {
		mapBerbagiError(c, err)
		return
	}
	c.JSON(http.StatusOK, resp)
}

// GET /api/berbagi/:id/berkas/:berkasID/verifikasi
func (h *BerbagiController) VerifikasiTandaTangan(c *gin.Context) {
	userID, ok := userIDDariContext(c)
	if !ok {
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id tidak valid"})
		return
	}
	berkasID, err := uuid.Parse(c.Param("berkasID"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "berkas_id tidak valid"})
		return
	}
	hasil, err := h.svc.VerifikasiTandaTangan(c.Request.Context(), userID, id, berkasID)
	if err != nil {
		mapBerbagiError(c, err)
		return
	}
	c.JSON(http.StatusOK, hasil)
}
