package service

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/theRadn/KI-Tugas-1/dto"
	"github.com/theRadn/KI-Tugas-1/entity"
	"github.com/theRadn/KI-Tugas-1/migration"
	"github.com/theRadn/KI-Tugas-1/repository"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func acak(t *testing.T, n int) []byte {
	t.Helper()
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return b
}

func siapkanDB(t *testing.T) *gorm.DB {
	t.Helper()
	t.Setenv("DATABASE_MASTER_KEK", base64.StdEncoding.EncodeToString(acak(t, 32)))
	t.Setenv("DATABASE_SECRET_AES256", "0123456789abcdef0123456789abcdef")
	t.Setenv("DATABASE_SECRET_DES", "01234567")
	t.Setenv("DATABASE_SECRET_RC4", "0123456789abcdef0123456789abcdef")

	db, err := gorm.Open(
		sqlite.Open(filepath.Join(t.TempDir(), "uji.sqlite3")),
		&gorm.Config{Logger: logger.Default.LogMode(logger.Silent)},
	)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	migration.Migrate(db)
	return db
}

func daftarPengguna(t *testing.T, db *gorm.DB, nama string) *entity.User {
	t.Helper()
	u, err := NewAuthService(repository.NewAuthRepository(db)).Daftar(
		context.Background(),
		dto.DaftarRequest{
			NamaPengguna:        nama,
			Email:               nama + "@contoh.test",
			KataSandi:           "katasandi123",
			KonfirmasiKataSandi: "katasandi123",
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func spkiRSA(t *testing.T, bit int) string {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, bit)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&k.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(der)
}

func TestKunciPublikBerbagi(t *testing.T) {
	db := siapkanDB(t)
	ctx := context.Background()
	svc := NewBerbagiService(db)
	pemilik := daftarPengguna(t, db, "pemilik")
	peminta := daftarPengguna(t, db, "peminta")
	lain := daftarPengguna(t, db, "lain")

	if _, err := svc.SimpanKunciPublik(ctx, peminta.ID, dto.SimpanKunciPublikRequest{
		KunciPublik: spkiRSA(t, 1024),
	}); !errors.Is(err, ErrKunciPublikTidakValid) {
		t.Fatalf("RSA 1024 harus ditolak, dapat %v", err)
	}

	perm, err := svc.BuatPermintaan(ctx, peminta.ID, dto.BuatPermintaanBerbagiRequest{
		NamaPenggunaPemilik: "pemilik", Cakupan: []string{"data-diri"}, DurasiHari: 7,
	})
	if err != nil {
		t.Fatal(err)
	}
	id := mustUUID(t, perm.ID)

	if _, err := svc.KunciPublikPeminta(ctx, pemilik.ID, id); !errors.Is(err, ErrKunciPublikBelumAda) {
		t.Fatalf("harus belum ada kunci, dapat %v", err)
	}

	simpan, err := svc.SimpanKunciPublik(ctx, peminta.ID, dto.SimpanKunciPublikRequest{
		KunciPublik: spkiRSA(t, 2048),
	})
	if err != nil {
		t.Fatal(err)
	}

	dapat, err := svc.KunciPublikPeminta(ctx, pemilik.ID, id)
	if err != nil {
		t.Fatal(err)
	}
	if dapat.Sidik != simpan.Sidik || dapat.NamaPengguna != "peminta" {
		t.Fatalf("kunci peminta tidak cocok: %+v vs %+v", dapat, simpan)
	}

	if _, err := svc.KunciPublikPeminta(ctx, lain.ID, id); !errors.Is(err, ErrBerbagiTidakDiizinkan) {
		t.Fatalf("pengguna lain tidak boleh mengambil kunci peminta, dapat %v", err)
	}
}

func TestBerbagiManualDenganKunciBersama(t *testing.T) {
	db := siapkanDB(t)
	ctx := context.Background()
	svc := NewBerbagiService(db)
	pemilik := daftarPengguna(t, db, "pemilik")
	peminta := daftarPengguna(t, db, "peminta")

	const nama = "Budi Pemilik"
	body, _ := json.Marshal(map[string]string{"nama_ijazah": nama})
	bio := NewBiodataService(repository.NewBiodataRepository(db))
	if err := bio.SaveTab(ctx, pemilik.ID.String(), "data-diri", body); err != nil {
		t.Fatal(err)
	}

	perm, err := svc.BuatPermintaan(ctx, peminta.ID, dto.BuatPermintaanBerbagiRequest{
		NamaPenggunaPemilik: "pemilik", Cakupan: []string{"data-diri"}, DurasiHari: 7,
	})
	if err != nil {
		t.Fatal(err)
	}
	id := mustUUID(t, perm.ID)

	jawab := func(kunci string) error {
		return svc.Jawab(ctx, pemilik.ID, id, dto.JawabPermintaanBerbagiRequest{
			Setuju: true, DurasiHari: 7, Mode: "manual", KunciBersama: kunci,
		})
	}

	// Mode manual wajib membawa kunci AES-256 dari pemilik.
	if err := jawab(""); !errors.Is(err, ErrKunciBersamaTidakValid) {
		t.Fatalf("tanpa kunci harus ditolak, dapat %v", err)
	}
	if err := jawab(base64.RawURLEncoding.EncodeToString(acak(t, 16))); !errors.Is(err, ErrKunciBersamaTidakValid) {
		t.Fatalf("kunci 16 byte harus ditolak, dapat %v", err)
	}

	kunci := acak(t, 32)
	kode := base64.RawURLEncoding.EncodeToString(kunci)
	if err := jawab(kode); err != nil {
		t.Fatal(err)
	}

	var simpan entity.PermintaanBerbagi
	if err := db.First(&simpan, "id = ?", id).Error; err != nil {
		t.Fatal(err)
	}
	if simpan.Status != entity.StatusBerbagiMenungguAktivasi {
		t.Fatalf("status harus menunggu_aktivasi, dapat %s", simpan.Status)
	}
	if simpan.KodeAktivasiHash != hashKunciBersama(kunci) {
		t.Fatal("server harus menyimpan hash kunci bersama, bukan kuncinya")
	}

	// Sebelum aktivasi, peminta belum bisa membaca data.
	if _, err := svc.LihatBiodata(ctx, peminta.ID, id, "data-diri"); !errors.Is(err, ErrBerbagiTidakAktif) {
		t.Fatalf("data belum boleh terbuka, dapat %v", err)
	}

	// Kunci salah dan pengguna yang salah ditolak, status tetap.
	salah := base64.RawURLEncoding.EncodeToString(acak(t, 32))
	if err := svc.Aktifkan(ctx, peminta.ID, id, salah); !errors.Is(err, ErrBerbagiKodeAktivasiSalah) {
		t.Fatalf("kunci salah harus ditolak, dapat %v", err)
	}
	if err := svc.Aktifkan(ctx, pemilik.ID, id, kode); !errors.Is(err, ErrBerbagiTidakDiizinkan) {
		t.Fatalf("hanya peminta yang boleh mengaktifkan, dapat %v", err)
	}

	if err := svc.Aktifkan(ctx, peminta.ID, id, kode); err != nil {
		t.Fatal(err)
	}

	data, err := svc.LihatBiodata(ctx, peminta.ID, id, "data-diri")
	if err != nil {
		t.Fatal(err)
	}
	teks := fmt.Sprintf("%+v", data)
	if !strings.Contains(teks, nama) {
		t.Fatalf("data pemilik tidak terbaca setelah aktivasi: %s", teks)
	}

	if err := db.First(&simpan, "id = ?", id).Error; err != nil {
		t.Fatal(err)
	}
	if simpan.KodeAktivasiHash != "" {
		t.Fatal("hash kunci bersama harus dihapus setelah aktivasi")
	}

	// Kunci yang sama tidak bisa dipakai dua kali.
	if err := svc.Aktifkan(ctx, peminta.ID, id, kode); !errors.Is(err, ErrBerbagiTidakAktif) {
		t.Fatalf("aktivasi ulang harus ditolak, dapat %v", err)
	}
}

func mustUUID(t *testing.T, s string) uuid.UUID {
	t.Helper()
	id, err := uuid.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestBerbagiOtomatisTetapLangsungAktif(t *testing.T) {
	db := siapkanDB(t)
	ctx := context.Background()
	svc := NewBerbagiService(db)
	pemilik := daftarPengguna(t, db, "pemilik")
	peminta := daftarPengguna(t, db, "peminta")

	body, _ := json.Marshal(map[string]string{"nama_ijazah": "Budi Pemilik"})
	bio := NewBiodataService(repository.NewBiodataRepository(db))
	if err := bio.SaveTab(ctx, pemilik.ID.String(), "data-diri", body); err != nil {
		t.Fatal(err)
	}

	perm, err := svc.BuatPermintaan(ctx, peminta.ID, dto.BuatPermintaanBerbagiRequest{
		NamaPenggunaPemilik: "pemilik", Cakupan: []string{"data-diri"}, DurasiHari: 7,
	})
	if err != nil {
		t.Fatal(err)
	}
	id := mustUUID(t, perm.ID)

	if err := svc.Jawab(ctx, pemilik.ID, id, dto.JawabPermintaanBerbagiRequest{
		Setuju: true, DurasiHari: 7, Mode: "automatic",
	}); err != nil {
		t.Fatal(err)
	}

	data, err := svc.LihatBiodata(ctx, peminta.ID, id, "data-diri")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(fmt.Sprintf("%+v", data), "Budi Pemilik") {
		t.Fatalf("data pemilik tidak terbaca pada mode otomatis: %+v", data)
	}
}
