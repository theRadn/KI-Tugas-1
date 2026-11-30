package service

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"math/big"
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
	Pesan         string `json:"pesan,omitempty"`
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

	cms, hash, utuh, err := utils.BacaTandaTangan(pdf)
	if err != nil {
		return HasilVerifikasi{Pesan: err.Error()}, nil
	}
	cert, err := utils.PeriksaCMS(cms, hash)
	if err != nil {
		return HasilVerifikasi{Utuh: utuh, Pesan: err.Error()}, nil
	}

	// mastiin sertifikat yang dipakai buat verifikasi adalah milik pemilik dokumen.
	if len(user.SignCert) == 0 || !bytes.Equal(cert.Raw, user.SignCert) {
		return HasilVerifikasi{
			Utuh:          utuh,
			PenandaTangan: cert.Subject.CommonName,
			Pesan:         "sertifikat bukan milik pemilik dokumen",
		}, nil
	}

	hasil := HasilVerifikasi{Valid: true, Utuh: utuh, PenandaTangan: cert.Subject.CommonName}
	if !utuh {
		hasil.Pesan = "ada data yang ditambahkan setelah PDF ditandatangani"
	}
	return hasil, nil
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
