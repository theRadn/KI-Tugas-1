package dto

import (
	"time"

	"github.com/google/uuid"
)

type BuatPermintaanBerbagiRequest struct {
	NamaPenggunaPemilik string   `json:"nama_pengguna_pemilik" binding:"required"`
	Cakupan             []string `json:"cakupan" binding:"required,min=1,dive,required"`
	BerkasIDs           []string `json:"berkas_ids"`
	Pesan               string   `json:"pesan"`
	DurasiHari          int      `json:"durasi_hari" binding:"required,min=1,max=30"`
}

type JawabPermintaanBerbagiRequest struct {
	Setuju     bool      `json:"setuju"`
	Cakupan    *[]string `json:"cakupan"`
	BerkasIDs  *[]string `json:"berkas_ids"`
	DurasiHari int       `json:"durasi_hari" binding:"min=1,max=30"`
	Pesan      string    `json:"pesan"`
	Mode       string    `json:"mode"`
	// KunciBersama: AES-256 acak (base64url) buatan pemilik, wajib pada
	// mode manual. Peminta menerimanya lewat paket RSA-OAEP di luar aplikasi.
	KunciBersama string `json:"kunci_bersama"`
}

// Paket = kunci simetris yang sudah dienkripsi dengan kunci publik penerima.
type KirimKunciRequest struct {
	NamaPenggunaPenerima string `json:"nama_pengguna_penerima" binding:"required"`
	Paket                string `json:"paket" binding:"required,base64,max=2000"`
	Sidik                string `json:"sidik" binding:"max=50"`
}

type PermintaanBerbagiResponse struct {
	ID               string     `json:"id"`
	PemintaID        string     `json:"peminta_id"`
	PemintaNama      string     `json:"peminta_nama"`
	PemilikID        string     `json:"pemilik_id"`
	PemilikNama      string     `json:"pemilik_nama"`
	Status           string     `json:"status"`
	CakupanDiminta   []string   `json:"cakupan_diminta"`
	CakupanDisetujui []string   `json:"cakupan_disetujui"`
	BerkasDiminta    []string   `json:"berkas_diminta"`
	BerkasDisetujui  []string   `json:"berkas_disetujui"`
	PesanPeminta     string     `json:"pesan_peminta"`
	PesanPemilik     string     `json:"pesan_pemilik"`
	BerlakuSampai    *time.Time `json:"berlaku_sampai"`
	DibuatPada       time.Time  `json:"dibuat_pada"`
	DiubahPada       time.Time  `json:"diubah_pada"`
	Aktif            bool       `json:"aktif"`
}

type BerbagiChunkResponse struct {
	BerkasID   string `json:"berkas_id"`
	Index      int    `json:"index"`
	TipeMIME   string `json:"tipe_mime"`
	UkuranByte int    `json:"ukuran_byte"`
	IsiBase64  string `json:"isi_base64"`
}

type UserBerbagiListResponse struct {
	ID            uuid.UUID `json:"id"`
	NamaPengguna  string    `json:"nama_pengguna"`
	NoPendaftaran string    `json:"no_pendaftaran"`
	StatusBerbagi *string   `json:"status_berbagi"`
}

// Kode = kunci bersama (base64url) hasil membuka paket RSA-OAEP.
type AktifkanBerbagiRequest struct {
	Kode string `json:"kode" binding:"required,min=20,max=100"`
}

type BerbagiBerkasInfoResponse struct {
	BerkasID   string `json:"berkas_id"`
	NamaAsli   string `json:"nama_asli"`
	TipeMIME   string `json:"tipe_mime"`
	UkuranByte int64  `json:"ukuran_byte"`
	Chunked    bool   `json:"chunked"`
	ChunkCount int    `json:"chunk_count"`
}

// KunciPublik berisi kunci publik RSA (SPKI DER) dalam base64 standar.
type SimpanKunciPublikRequest struct {
	KunciPublik string `json:"kunci_publik" binding:"required,base64,max=1000"`
}

type KunciPublikResponse struct {
	NamaPengguna string `json:"nama_pengguna"`
	KunciPublik  string `json:"kunci_publik"`
	Sidik        string `json:"sidik"`
}
