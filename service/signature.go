package service

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/theRadn/KI-Tugas-1/entity"
	"github.com/theRadn/KI-Tugas-1/utils"
	"gorm.io/gorm"
)

// ttd pdf pake private key user, kunci privat dibungkus KEK user
type SignatureService struct {
	db *gorm.DB
}

// kirim ke klien
type HasilVerifikasi struct {
	Valid         bool   `json:"valid"`
	Utuh          bool   `json:"utuh"`
	PenandaTangan string `json:"penanda_tangan,omitempty"`
	// SidikSertifikat: SHA-256 sertifikat penanda tangan, untuk dicocokkan
	// dengan yang tertera di halaman Tanda tangan milik penanda tangan.
	SidikSertifikat string `json:"sidik_sertifikat,omitempty"`
	Pesan           string `json:"pesan,omitempty"`
}

func NewSignatureService(db *gorm.DB) *SignatureService {
	return &SignatureService{db: db}
}

func signKeyAAD(userID uuid.UUID) []byte {
	return []byte("user:" + userID.String() + ":sign-key")
}

// menyisipkan tanda tangan pemilik ke dalam PDF.
func (s *SignatureService) TandatanganiPdf(ctx context.Context, userID uuid.UUID, pdf []byte) ([]byte, error) {
	user, priv, err := s.ambilAtauBuatKunci(ctx, userID)
	if err != nil {
		return nil, err
	}
	return utils.SisipkanTandaTangan(pdf, user.NamaPengguna, func(hash []byte) ([]byte, error) {
		return utils.BuatCMS(hash, user.SignCert, priv)
	})
}

func (s *SignatureService) VerifikasiPdf(ctx context.Context, userID uuid.UUID, pdf []byte) (HasilVerifikasi, error) {
	var user entity.User
	if err := s.db.WithContext(ctx).First(&user, "id = ?", userID).Error; err != nil {
		return HasilVerifikasi{}, err
	}
	return verifikasiTerhadap(pdf, user.SignCert), nil
}

// verifikasiTerhadap memeriksa tanda tangan PDF dan memastikan sertifikat
// penanda tangannya sama persis dengan certDiharapkan (sertifikat pemilik
// dokumen yang tersimpan di server). Tanpa pencocokan ini, siapa pun bisa
// menandatangani ulang dengan sertifikat buatannya sendiri.
func verifikasiTerhadap(pdf, certDiharapkan []byte) HasilVerifikasi {
	cms, hash, utuh, err := utils.BacaTandaTangan(pdf)
	if err != nil {
		return HasilVerifikasi{Pesan: err.Error()}
	}
	cert, err := utils.PeriksaCMS(cms, hash)
	if err != nil {
		return HasilVerifikasi{Utuh: utuh, Pesan: err.Error()}
	}

	hasil := HasilVerifikasi{
		Utuh:            utuh,
		PenandaTangan:   cert.Subject.CommonName,
		SidikSertifikat: sidikSertifikat(cert.Raw),
	}
	if len(certDiharapkan) == 0 || !bytes.Equal(cert.Raw, certDiharapkan) {
		hasil.Pesan = "sertifikat bukan milik pemilik dokumen"
		return hasil
	}

	hasil.Valid = true
	if !utuh {
		hasil.Pesan = "ada data yang ditambahkan setelah PDF ditandatangani"
	}
	return hasil
}

// ErrPdfTerlaluBesar: unggahan verifikasi dibatasi amplop enkripsi 1 MiB.
var ErrPdfTerlaluBesar = errors.New("PDF terlalu besar untuk diverifikasi lewat unggahan (maks 700 KB)")

const maksPdfVerifikasi = 700 * 1024

// VerifikasiUnggahan memeriksa PDF dari luar aplikasi (misalnya diterima
// lewat WhatsApp). Penanda tangan dikenali dari sertifikat yang TERDAFTAR di
// SIPMABA, bukan dari nama di sertifikat, karena siapa pun bisa membuat
// sertifikat self-signed dengan nama orang lain.
func (s *SignatureService) VerifikasiUnggahan(ctx context.Context, pdf []byte) (HasilVerifikasi, error) {
	if len(pdf) > maksPdfVerifikasi {
		return HasilVerifikasi{}, ErrPdfTerlaluBesar
	}
	cms, hash, utuh, err := utils.BacaTandaTangan(pdf)
	if err != nil {
		return HasilVerifikasi{Pesan: err.Error()}, nil
	}
	cert, err := utils.PeriksaCMS(cms, hash)
	if err != nil {
		return HasilVerifikasi{Utuh: utuh, Pesan: err.Error()}, nil
	}

	var pemilik entity.User
	err = s.db.WithContext(ctx).Where("sign_cert = ?", cert.Raw).First(&pemilik).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return HasilVerifikasi{
			Utuh:            utuh,
			PenandaTangan:   cert.Subject.CommonName,
			SidikSertifikat: sidikSertifikat(cert.Raw),
			Pesan:           "sertifikat penanda tangan tidak terdaftar di SIPMABA",
		}, nil
	}
	if err != nil {
		return HasilVerifikasi{}, err
	}

	hasil := verifikasiTerhadap(pdf, pemilik.SignCert)
	hasil.PenandaTangan = pemilik.NamaPengguna
	return hasil, nil
}

// sidikSertifikat: SHA-256 sertifikat DER, ditulis per 2 byte "AB12 CD34 ...".
func sidikSertifikat(der []byte) string {
	h := sha256.Sum256(der)
	s := strings.ToUpper(hex.EncodeToString(h[:]))
	bagian := make([]string, 0, len(s)/4)
	for i := 0; i < len(s); i += 4 {
		bagian = append(bagian, s[i:i+4])
	}
	return strings.Join(bagian, " ")
}

// ErrBelumAdaKunciTtd: pengguna belum punya pasangan kunci tanda tangan.
var ErrBelumAdaKunciTtd = errors.New("pasangan kunci tanda tangan belum dibuat")

// InfoSertifikat: ringkasan sertifikat tanda tangan pengguna. Sertifikat
// (tanpa kunci privat) boleh diunduh agar bisa dipercaya di PDF reader lain.
type InfoSertifikat struct {
	NamaPengguna     string    `json:"nama_pengguna"`
	Algoritma        string    `json:"algoritma"`
	NomorSeri        string    `json:"nomor_seri"`
	BerlakuDari      time.Time `json:"berlaku_dari"`
	BerlakuSampai    time.Time `json:"berlaku_sampai"`
	Sidik            string    `json:"sidik"`
	SertifikatBase64 string    `json:"sertifikat_base64"`
}

func infoSertifikat(nama string, der []byte) (InfoSertifikat, error) {
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return InfoSertifikat{}, err
	}
	bit := 0
	if pub, ok := cert.PublicKey.(*rsa.PublicKey); ok {
		bit = pub.N.BitLen()
	}
	return InfoSertifikat{
		NamaPengguna:     nama,
		Algoritma:        fmt.Sprintf("RSA %d bit, SHA-256", bit),
		NomorSeri:        strings.ToUpper(cert.SerialNumber.Text(16)),
		BerlakuDari:      cert.NotBefore,
		BerlakuSampai:    cert.NotAfter,
		Sidik:            sidikSertifikat(der),
		SertifikatBase64: base64.StdEncoding.EncodeToString(der),
	}, nil
}

// SertifikatSaya mengembalikan sertifikat tanda tangan pengguna, atau
// ErrBelumAdaKunciTtd bila pasangan kuncinya belum dibuat.
func (s *SignatureService) SertifikatSaya(ctx context.Context, userID uuid.UUID) (InfoSertifikat, error) {
	var user entity.User
	if err := s.db.WithContext(ctx).First(&user, "id = ?", userID).Error; err != nil {
		return InfoSertifikat{}, err
	}
	if len(user.SignCert) == 0 {
		return InfoSertifikat{}, ErrBelumAdaKunciTtd
	}
	return infoSertifikat(user.NamaPengguna, user.SignCert)
}

// BuatKunci membuat pasangan kunci tanda tangan bila pengguna belum punya.
// Aman dipanggil berulang: kunci yang sudah ada tidak diganti, agar tanda
// tangan lama tetap bisa diverifikasi.
func (s *SignatureService) BuatKunci(ctx context.Context, userID uuid.UUID) (InfoSertifikat, error) {
	user, _, err := s.ambilAtauBuatKunci(ctx, userID)
	if err != nil {
		return InfoSertifikat{}, err
	}
	return infoSertifikat(user.NamaPengguna, user.SignCert)
}

// membuka kunci privat pengguna, atau membuat pasangan kunci RSA dan sertifikat self-signed baru klo pengguna belum punya.
func (s *SignatureService) ambilAtauBuatKunci(ctx context.Context, userID uuid.UUID) (entity.User, *rsa.PrivateKey, error) {
	var user entity.User
	if err := s.db.WithContext(ctx).First(&user, "id = ?", userID).Error; err != nil {
		return entity.User{}, nil, err
	}
	kek, err := unwrapUserKEK(s.db, userID)
	if err != nil {
		return entity.User{}, nil, err
	}

	if len(user.SignPrivateWrapped) == 0 {
		cert, wrapped, err := buatKunciTandaTangan(kek, userID, user.NamaPengguna)
		if err != nil {
			return entity.User{}, nil, err
		}
		// cuma disimpan pas belum ada kunci, supaya dua upload bersamaan tidak saling menimpa. Setelah itu kuncinya selalu dibaca ulang.
		err = s.db.WithContext(ctx).Model(&entity.User{}).
			Where("id = ? AND sign_private_wrapped IS NULL", userID).
			Updates(map[string]any{"sign_cert": cert, "sign_private_wrapped": wrapped}).Error
		if err != nil {
			return entity.User{}, nil, err
		}
		if err := s.db.WithContext(ctx).First(&user, "id = ?", userID).Error; err != nil {
			return entity.User{}, nil, err
		}
	}

	wrapped, err := utils.UnmarshalWrappedKey(user.SignPrivateWrapped)
	if err != nil {
		return entity.User{}, nil, err
	}
	der, err := utils.UnwrapKey(kek, wrapped, signKeyAAD(userID))
	if err != nil {
		return entity.User{}, nil, err
	}
	kunci, err := x509.ParsePKCS8PrivateKey(der)
	if err != nil {
		return entity.User{}, nil, err
	}
	priv, ok := kunci.(*rsa.PrivateKey)
	if !ok {
		return entity.User{}, nil, errors.New("kunci tanda tangan bukan RSA")
	}
	return user, priv, nil
}

// membuat RSA 2048 dan sertifikat self-signed atas nama user. Kunci privat dibungkus KEK user sebelum disimpan.
func buatKunciTandaTangan(kek []byte, userID uuid.UUID, nama string) (cert, wrapped []byte, err error) {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, nil, err
	}

	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	if err != nil {
		return nil, nil, err
	}
	sekarang := time.Now()
	template := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: nama},
		NotBefore:    sekarang.Add(-time.Hour),
		NotAfter:     sekarang.AddDate(5, 0, 0),
		KeyUsage:     x509.KeyUsageDigitalSignature,
	}
	cert, err = x509.CreateCertificate(rand.Reader, template, template, &priv.PublicKey, priv)
	if err != nil {
		return nil, nil, err
	}

	der, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return nil, nil, err
	}
	bungkus, err := utils.WrapKey(kek, der, signKeyAAD(userID))
	if err != nil {
		return nil, nil, err
	}
	wrapped, err = utils.MarshalWrappedKey(bungkus)
	if err != nil {
		return nil, nil, err
	}
	return cert, wrapped, nil
}
