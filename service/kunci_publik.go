package service

import (
	"context"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/theRadn/KI-Tugas-1/dto"
	"github.com/theRadn/KI-Tugas-1/entity"
	"gorm.io/gorm"
)

var (
	ErrKunciPublikTidakValid = errors.New("kunci publik harus RSA minimal 2048 bit dalam format SPKI")
	ErrKunciPublikBelumAda   = errors.New("pengguna belum membuat kunci publik berbagi")
)

const minBitRSA = 2048

// sidikKunci: 8 byte pertama SHA-256, ditulis "9F2A 41C7 B03E 5D18".
// Format ini sama dengan sidikDari() di frontend agar bisa dicocokkan mata.
func sidikKunci(b []byte) string {
	h := sha256.Sum256(b)
	s := strings.ToUpper(hex.EncodeToString(h[:8]))
	return s[0:4] + " " + s[4:8] + " " + s[8:12] + " " + s[12:16]
}

func validasiKunciPublik(spki []byte) error {
	pub, err := x509.ParsePKIXPublicKey(spki)
	if err != nil {
		return ErrKunciPublikTidakValid
	}
	rsaPub, ok := pub.(*rsa.PublicKey)
	if !ok || rsaPub.N.BitLen() < minBitRSA {
		return ErrKunciPublikTidakValid
	}
	return nil
}

func kunciPublikResponse(u *entity.User) dto.KunciPublikResponse {
	return dto.KunciPublikResponse{
		NamaPengguna: u.NamaPengguna,
		KunciPublik:  base64.StdEncoding.EncodeToString(u.KunciPublikBerbagi),
		Sidik:        sidikKunci(u.KunciPublikBerbagi),
	}
}

// SimpanKunciPublik mengganti kunci publik berbagi milik pengguna. Paket yang
// dibuat untuk kunci lama tidak bisa dibuka lagi dengan kunci baru.
func (s *berbagiService) SimpanKunciPublik(
	ctx context.Context, userID uuid.UUID, req dto.SimpanKunciPublikRequest,
) (dto.KunciPublikResponse, error) {
	spki, err := base64.StdEncoding.DecodeString(req.KunciPublik)
	if err != nil {
		return dto.KunciPublikResponse{}, ErrKunciPublikTidakValid
	}
	if err := validasiKunciPublik(spki); err != nil {
		return dto.KunciPublikResponse{}, err
	}
	if err := s.repo.SimpanKunciPublik(ctx, userID, spki); err != nil {
		return dto.KunciPublikResponse{}, err
	}
	u, err := s.repo.ByID(ctx, userID)
	if err != nil {
		return dto.KunciPublikResponse{}, err
	}
	return kunciPublikResponse(u), nil
}

// KunciPublikSaya mengembalikan kunci publik pengguna yang sedang masuk.
func (s *berbagiService) KunciPublikSaya(
	ctx context.Context, userID uuid.UUID,
) (dto.KunciPublikResponse, error) {
	u, err := s.repo.ByID(ctx, userID)
	if err != nil {
		return dto.KunciPublikResponse{}, err
	}
	if len(u.KunciPublikBerbagi) == 0 {
		return dto.KunciPublikResponse{}, ErrKunciPublikBelumAda
	}
	return kunciPublikResponse(u), nil
}

// KunciPublikPeminta hanya boleh diambil pemilik data dari permintaan
// tersebut, agar kunci publik tidak bisa dipanen untuk semua pengguna.
func (s *berbagiService) KunciPublikPeminta(
	ctx context.Context, pemilikID, id uuid.UUID,
) (dto.KunciPublikResponse, error) {
	perm, err := s.repo.Get(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return dto.KunciPublikResponse{}, ErrBerbagiTidakDitemukan
		}
		return dto.KunciPublikResponse{}, err
	}
	if perm.PemilikID != pemilikID {
		return dto.KunciPublikResponse{}, ErrBerbagiTidakDiizinkan
	}
	u, err := s.repo.ByID(ctx, perm.PemintaID)
	if err != nil {
		return dto.KunciPublikResponse{}, err
	}
	if len(u.KunciPublikBerbagi) == 0 {
		return dto.KunciPublikResponse{}, ErrKunciPublikBelumAda
	}
	return kunciPublikResponse(u), nil
}
