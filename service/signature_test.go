package service

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"errors"
	"math/big"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/theRadn/KI-Tugas-1/dto"
	"github.com/theRadn/KI-Tugas-1/utils"
	"gorm.io/gorm"
)

func pdfUji(t *testing.T) []byte {
	t.Helper()
	pdf, err := os.ReadFile("../utils/testdata/contoh.pdf")
	if err != nil {
		t.Fatal(err)
	}
	return pdf
}

// unggahPdfBertandaTangan meniru alur DocumentController: mulai, kirim
// potongan, lalu tanda tangani PDF utuh dengan kunci pemiliknya.
func unggahPdfBertandaTangan(t *testing.T, db *gorm.DB, pemilikID uuid.UUID) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	pdf := pdfUji(t)
	dok := NewDocumentService(t.TempDir(), db)
	berkas := NewBerkasService(db)

	id, _, err := dok.Start(pemilikID, "surat.pdf", int64(len(pdf)))
	if err != nil {
		t.Fatal(err)
	}
	nama, tipe, err := dok.Info(pemilikID, id)
	if err != nil {
		t.Fatal(err)
	}
	if err := berkas.CatatDokumen(ctx, pemilikID, id, nama, tipe, int64(len(pdf)), dok.Folder(pemilikID, id)); err != nil {
		t.Fatal(err)
	}
	if err := dok.PutChunk(pemilikID, id, 0, pdf); err != nil {
		t.Fatal(err)
	}
	utuh, err := dok.BacaUtuh(pemilikID, id)
	if err != nil {
		t.Fatal(err)
	}
	ditandatangani, err := NewSignatureService(db).TandatanganiPdf(ctx, pemilikID, utuh)
	if err != nil {
		t.Fatal(err)
	}
	if err := dok.Ganti(pemilikID, id, ditandatangani); err != nil {
		t.Fatal(err)
	}
	if err := berkas.UbahUkuranDokumen(ctx, pemilikID, id, int64(len(ditandatangani))); err != nil {
		t.Fatal(err)
	}
	if err := berkas.TandaiDokumenTerunggah(ctx, pemilikID, id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestBuatKunciTtdSekaliSaja(t *testing.T) {
	db := siapkanDB(t)
	ctx := context.Background()
	svc := NewSignatureService(db)
	budi := daftarPengguna(t, db, "budi")

	if _, err := svc.SertifikatSaya(ctx, budi.ID); !errors.Is(err, ErrBelumAdaKunciTtd) {
		t.Fatalf("pengguna baru belum punya kunci, dapat %v", err)
	}
	pertama, err := svc.BuatKunci(ctx, budi.ID)
	if err != nil {
		t.Fatal(err)
	}
	kedua, err := svc.BuatKunci(ctx, budi.ID)
	if err != nil {
		t.Fatal(err)
	}
	if pertama.Sidik != kedua.Sidik {
		t.Fatal("membuat kunci kedua kali tidak boleh mengganti kunci lama")
	}
	if pertama.Algoritma != "RSA 2048 bit, SHA-256" || pertama.NamaPengguna != "budi" {
		t.Fatalf("info sertifikat salah: %+v", pertama)
	}
	der, _ := base64.StdEncoding.DecodeString(pertama.SertifikatBase64)
	if _, err := x509.ParseCertificate(der); err != nil {
		t.Fatalf("sertifikat yang diunduh tidak bisa dibaca: %v", err)
	}
}

func TestVerifikasiUnggahanMengenaliPenandaTangan(t *testing.T) {
	db := siapkanDB(t)
	ctx := context.Background()
	svc := NewSignatureService(db)
	budi := daftarPengguna(t, db, "budi")

	asli, err := svc.TandatanganiPdf(ctx, budi.ID, pdfUji(t))
	if err != nil {
		t.Fatal(err)
	}
	hasil, err := svc.VerifikasiUnggahan(ctx, asli)
	if err != nil {
		t.Fatal(err)
	}
	if !hasil.Valid || !hasil.Utuh || hasil.PenandaTangan != "budi" {
		t.Fatalf("tanda tangan budi harus valid: %+v", hasil)
	}

	// Penyerang membuat sertifikat sendiri atas nama "budi". Namanya sama,
	// tetapi sertifikatnya tidak terdaftar, jadi harus ditolak.
	priv, _ := rsa.GenerateKey(rand.Reader, 2048)
	tpl := &x509.Certificate{
		SerialNumber: big.NewInt(7),
		Subject:      pkix.Name{CommonName: "budi"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}
	certPalsu, _ := x509.CreateCertificate(rand.Reader, tpl, tpl, &priv.PublicKey, priv)
	palsu, err := utils.SisipkanTandaTangan(pdfUji(t), "budi", func(h []byte) ([]byte, error) {
		return utils.BuatCMS(h, certPalsu, priv)
	})
	if err != nil {
		t.Fatal(err)
	}
	hasil, err = svc.VerifikasiUnggahan(ctx, palsu)
	if err != nil {
		t.Fatal(err)
	}
	if hasil.Valid {
		t.Fatal("sertifikat palsu atas nama budi diterima")
	}

	// PDF yang isinya diubah setelah ditandatangani.
	rusak := bytes.Clone(asli)
	rusak[100] ^= 0x01
	if hasil, _ = svc.VerifikasiUnggahan(ctx, rusak); hasil.Valid {
		t.Fatal("PDF yang diubah dianggap valid")
	}

	// Pemilik lain tidak boleh dianggap penanda tangan dokumen budi.
	ani := daftarPengguna(t, db, "ani")
	if hasil, _ = svc.VerifikasiPdf(ctx, ani.ID, asli); hasil.Valid {
		t.Fatal("dokumen budi dianggap ditandatangani ani")
	}
}

func TestVerifikasiTandaTanganDokumenBerbagi(t *testing.T) {
	db := siapkanDB(t)
	ctx := context.Background()
	svc := NewBerbagiService(db)
	pemilik := daftarPengguna(t, db, "pemilik")
	peminta := daftarPengguna(t, db, "peminta")
	lain := daftarPengguna(t, db, "lain")

	dokID := unggahPdfBertandaTangan(t, db, pemilik.ID)

	perm, err := svc.BuatPermintaan(ctx, peminta.ID, dto.BuatPermintaanBerbagiRequest{
		NamaPenggunaPemilik: "pemilik",
		Cakupan:             []string{"data-diri"},
		BerkasIDs:           []string{dokID.String()},
		DurasiHari:          7,
	})
	if err != nil {
		t.Fatal(err)
	}
	id := mustUUID(t, perm.ID)

	// Sebelum disetujui, peminta belum bisa memverifikasi.
	if _, err := svc.VerifikasiTandaTangan(ctx, peminta.ID, id, dokID); err == nil {
		t.Fatal("verifikasi sebelum akses aktif harus ditolak")
	}

	kunci := base64.RawURLEncoding.EncodeToString(acak(t, 32))
	berkas := []string{dokID.String()}
	if err := svc.Jawab(ctx, pemilik.ID, id, dto.JawabPermintaanBerbagiRequest{
		Setuju: true, DurasiHari: 7, Mode: "manual", KunciBersama: kunci,
		Cakupan: &[]string{}, BerkasIDs: &berkas,
	}); err != nil {
		t.Fatal(err)
	}
	if err := svc.Aktifkan(ctx, peminta.ID, id, kunci); err != nil {
		t.Fatal(err)
	}

	hasil, err := svc.VerifikasiTandaTangan(ctx, peminta.ID, id, dokID)
	if err != nil {
		t.Fatal(err)
	}
	if !hasil.Valid || !hasil.Utuh || hasil.PenandaTangan != "pemilik" {
		t.Fatalf("dokumen pemilik harus terverifikasi oleh peminta: %+v", hasil)
	}

	if _, err := svc.VerifikasiTandaTangan(ctx, lain.ID, id, dokID); !errors.Is(err, ErrBerbagiTidakDiizinkan) {
		t.Fatalf("pengguna di luar permintaan tidak boleh memverifikasi, dapat %v", err)
	}
}
