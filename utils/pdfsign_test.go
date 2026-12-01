package utils

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"os"
	"strings"
	"testing"
	"time"
)

type penandaUji struct {
	cert []byte
	priv *rsa.PrivateKey
}

func buatPenandaUji(t *testing.T, nama string) penandaUji {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: nama},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
	}
	cert, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatal(err)
	}
	return penandaUji{cert: cert, priv: priv}
}

func (p penandaUji) tandatangani(hash []byte) ([]byte, error) {
	return BuatCMS(hash, p.cert, p.priv)
}

func pdfContoh(t *testing.T) []byte {
	t.Helper()
	pdf, err := os.ReadFile("testdata/contoh.pdf")
	if err != nil {
		t.Fatal(err)
	}
	return pdf
}

func periksa(pdf []byte) (*x509.Certificate, bool, error) {
	cms, hash, utuh, err := BacaTandaTangan(pdf)
	if err != nil {
		return nil, false, err
	}
	cert, err := PeriksaCMS(cms, hash)
	return cert, utuh, err
}

func TestTandaTanganValid(t *testing.T) {
	asli := pdfContoh(t)
	budi := buatPenandaUji(t, "budi")

	out, err := SisipkanTandaTangan(asli, "budi", budi.tandatangani)
	if err != nil {
		t.Fatal(err)
	}
	// Incremental update: byte PDF asli tidak boleh berubah.
	if !bytes.HasPrefix(out, asli) {
		t.Fatal("PDF asli ikut berubah, seharusnya hanya ditambah di belakang")
	}
	for _, kata := range []string{"/Type /Sig", "/SubFilter /adbe.pkcs7.detached", "/ByteRange", "/AcroForm"} {
		if !strings.Contains(string(out[len(asli):]), kata) {
			t.Fatalf("bagian tanda tangan tidak memuat %s", kata)
		}
	}

	cert, utuh, err := periksa(out)
	if err != nil {
		t.Fatal(err)
	}
	if !utuh || cert.Subject.CommonName != "budi" || !bytes.Equal(cert.Raw, budi.cert) {
		t.Fatalf("hasil verifikasi salah: utuh=%v cn=%s", utuh, cert.Subject.CommonName)
	}
}

func TestTandaTanganMenolakPerubahan(t *testing.T) {
	out, err := SisipkanTandaTangan(pdfContoh(t), "budi", buatPenandaUji(t, "budi").tandatangani)
	if err != nil {
		t.Fatal(err)
	}

	// Satu byte isi dokumen (di dalam rentang yang ditandatangani) diubah.
	rusak := bytes.Clone(out)
	rusak[100] ^= 0x01
	if _, _, err := periksa(rusak); err == nil {
		t.Fatal("isi dokumen diubah tetapi tanda tangan tetap valid")
	}

	// Tanda tangan RSA di dalam paket CMS diubah.
	cms, hash, _, err := BacaTandaTangan(out)
	if err != nil {
		t.Fatal(err)
	}
	cms = bytes.TrimRight(cms, "\x00")
	cms[len(cms)-1] ^= 0x01
	if _, err := PeriksaCMS(cms, hash); err == nil {
		t.Fatal("tanda tangan RSA diubah tetapi tetap valid")
	}
}

func TestTandaTanganMendeteksiTambahan(t *testing.T) {
	out, err := SisipkanTandaTangan(pdfContoh(t), "budi", buatPenandaUji(t, "budi").tandatangani)
	if err != nil {
		t.Fatal(err)
	}
	// Data yang ditempel setelah tanda tangan tidak merusak rentang yang
	// ditandatangani, tetapi harus dilaporkan sebagai tidak utuh.
	ditambah := append(bytes.Clone(out), []byte("\n% tambahan\n")...)
	_, utuh, err := periksa(ditambah)
	if err != nil {
		t.Fatal(err)
	}
	if utuh {
		t.Fatal("tambahan setelah tanda tangan tidak terdeteksi")
	}
}

func TestTandaTanganMenolakPdfTanpaTtdDanYangSudahDitandatangani(t *testing.T) {
	asli := pdfContoh(t)
	if _, _, err := periksa(asli); err == nil {
		t.Fatal("PDF tanpa tanda tangan dianggap bertanda tangan")
	}
	out, err := SisipkanTandaTangan(asli, "budi", buatPenandaUji(t, "budi").tandatangani)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := SisipkanTandaTangan(out, "budi", buatPenandaUji(t, "budi").tandatangani); err == nil {
		t.Fatal("PDF yang sudah ditandatangani ditandatangani lagi")
	}
}

func TestByteRangeTidakSahTidakMembuatPanik(t *testing.T) {
	out, err := SisipkanTandaTangan(pdfContoh(t), "budi", buatPenandaUji(t, "budi").tandatangani)
	if err != nil {
		t.Fatal(err)
	}
	i := bytes.LastIndex(out, []byte("/ByteRange ["))
	for _, palsu := range []string{
		"/ByteRange [0 9999999 9999999 9999999]",
		"/ByteRange [5 10 20 30]",
		"/ByteRange [0 99999999999999999999 1 1]",
	} {
		rusak := append(bytes.Clone(out[:i]), []byte(palsu)...)
		rusak = append(rusak, out[i+len("/ByteRange [0 ********** ********** **********]"):]...)
		if _, _, err := periksa(rusak); err == nil {
			t.Fatalf("%s diterima", palsu)
		}
	}
}
