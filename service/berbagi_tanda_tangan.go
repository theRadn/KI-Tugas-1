package service

import (
	"context"
	"encoding/base64"
	"errors"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
)

var ErrBerbagiBukanPdf = errors.New("hanya PDF yang punya tanda tangan")

// VerifikasiTandaTangan memeriksa tanda tangan PDF yang dibagikan kepada
// peminta. PDF disusun dari potongan yang dibuka dengan kunci berbagi, jadi
// hanya peminta dengan akses aktif yang bisa memverifikasi. Sertifikat
// penanda tangan harus sama dengan sertifikat milik PEMILIK dokumen.
func (s *berbagiService) VerifikasiTandaTangan(
	ctx context.Context, pemintaID, id, berkasID uuid.UUID,
) (HasilVerifikasi, error) {
	info, err := s.InfoBerkas(ctx, pemintaID, id, berkasID)
	if err != nil {
		return HasilVerifikasi{}, err
	}
	if !strings.EqualFold(filepath.Ext(info.NamaAsli), ".pdf") {
		return HasilVerifikasi{}, ErrBerbagiBukanPdf
	}

	var pdf []byte
	if info.Chunked {
		for i := 0; i < info.ChunkCount; i++ {
			potongan, err := s.LihatChunk(ctx, pemintaID, id, berkasID, i)
			if err != nil {
				return HasilVerifikasi{}, err
			}
			isi, err := base64.StdEncoding.DecodeString(potongan.IsiBase64)
			if err != nil {
				return HasilVerifikasi{}, err
			}
			pdf = append(pdf, isi...)
		}
	} else {
		berkas, err := s.LihatBerkas(ctx, pemintaID, id, berkasID)
		if err != nil {
			return HasilVerifikasi{}, err
		}
		if pdf, err = base64.StdEncoding.DecodeString(berkas.IsiBase64); err != nil {
			return HasilVerifikasi{}, err
		}
	}

	perm, err := s.loadActiveShare(ctx, pemintaID, id)
	if err != nil {
		return HasilVerifikasi{}, err
	}
	pemilik, err := s.repo.ByID(ctx, perm.PemilikID)
	if err != nil {
		return HasilVerifikasi{}, err
	}
	return verifikasiTerhadap(pdf, pemilik.SignCert), nil
}
