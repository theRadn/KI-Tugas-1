// ref: RFC 5652 (Cryptographic Message Syntax) bagian 5, https://pkg.go.dev/encoding/asn1
//
//
// isinya tanda tangan RSA, sertif penanda tangan, dan hash dokumen.
// (dokum nya ga dimasukkan, cuma hashnya)

package utils

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"errors"
	"math/big"
)

var (
	oidData          = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 1}
	oidSignedData    = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 2}
	oidContentType   = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 3}
	oidMessageDigest = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 4}
	oidSHA256        = asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 2, 1}
	oidRSA           = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 1, 1}
)

// ngikut struktur ASN.1 di ref.

type contentInfo struct {
	ContentType asn1.ObjectIdentifier
	Content     signedData `asn1:"explicit,tag:0"`
}

type signedData struct {
	Version          int
	DigestAlgorithms []pkix.AlgorithmIdentifier `asn1:"set"`
	EncapContentInfo encapContentInfo
	Certificates     asn1.RawValue `asn1:"optional,implicit,tag:0"`
	SignerInfos      []signerInfo  `asn1:"set"`
}

type encapContentInfo struct {
	ContentType asn1.ObjectIdentifier
}

type signerInfo struct {
	Version            int
	Sid                issuerAndSerial
	DigestAlgorithm    pkix.AlgorithmIdentifier
	SignedAttrs        asn1.RawValue `asn1:"optional,implicit,tag:0"`
	SignatureAlgorithm pkix.AlgorithmIdentifier
	Signature          []byte
}

type issuerAndSerial struct {
	Issuer asn1.RawValue
	Serial *big.Int
}

type atribut struct {
	Tipe  asn1.ObjectIdentifier
	Nilai []asn1.RawValue `asn1:"set"`
}

// fungsi utk ngebungkus hash dokumen jadi paket tanda tangan CMS.
// hash = SHA-256 dari bagian PDF yang ditandatangani.
func BuatCMS(hash, certDER []byte, priv *rsa.PrivateKey) ([]byte, error) {
	cert, err := x509.ParseCertificate(certDER)
	if err != nil {
		return nil, err
	}

	atributTipe, err := buatAtribut(oidContentType, oidData)
	if err != nil {
		return nil, err
	}
	atributHash, err := buatAtribut(oidMessageDigest, hash)
	if err != nil {
		return nil, err
	}
	isiAtribut := append(atributTipe, atributHash...)

	// yg ditandatangan RSA itu  atributnya, bukan dokumennya.
	h, err := hashAtribut(isiAtribut)
	if err != nil {
		return nil, err
	}
	tandaTangan, err := rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA256, h)
	if err != nil {
		return nil, err
	}

	paket := contentInfo{
		ContentType: oidSignedData,
		Content: signedData{
			Version:          1,
			DigestAlgorithms: []pkix.AlgorithmIdentifier{{Algorithm: oidSHA256, Parameters: asn1.NullRawValue}},
			EncapContentInfo: encapContentInfo{ContentType: oidData},
			Certificates:     dibungkusTag0(certDER),
			SignerInfos: []signerInfo{{
				Version: 1,
				Sid: issuerAndSerial{
					Issuer: asn1.RawValue{FullBytes: cert.RawIssuer},
					Serial: cert.SerialNumber,
				},
				DigestAlgorithm:    pkix.AlgorithmIdentifier{Algorithm: oidSHA256, Parameters: asn1.NullRawValue},
				SignedAttrs:        dibungkusTag0(isiAtribut),
				SignatureAlgorithm: pkix.AlgorithmIdentifier{Algorithm: oidRSA, Parameters: asn1.NullRawValue},
				Signature:          tandaTangan,
			}},
		},
	}
	return asn1.Marshal(paket)
}

// fungsi utk ngecek paket tanda tangan terhadap hash dokumen yang diitung ulang.
// if valid, sertifikat penanda tangan dikembalikan supaya pemanggil (misal utk verifikasi chain) bisa dipakai.
func PeriksaCMS(cms, hash []byte) (*x509.Certificate, error) {
	var paket contentInfo
	if _, err := asn1.Unmarshal(cms, &paket); err != nil {
		return nil, err
	}
	if !paket.ContentType.Equal(oidSignedData) {
		return nil, errors.New("paket bukan signedData")
	}
	sd := paket.Content
	if len(sd.SignerInfos) != 1 {
		return nil, errors.New("jumlah penanda tangan harus satu")
	}
	si := sd.SignerInfos[0]
	if !si.DigestAlgorithm.Algorithm.Equal(oidSHA256) {
		return nil, errors.New("algoritma hash harus SHA-256")
	}

	certs, err := x509.ParseCertificates(sd.Certificates.Bytes)
	if err != nil || len(certs) == 0 {
		return nil, errors.New("sertifikat tidak ditemukan")
	}
	cert := certs[0]
	pub, ok := cert.PublicKey.(*rsa.PublicKey)
	if !ok {
		return nil, errors.New("kunci publik bukan RSA")
	}

	hashDiPaket, err := ambilMessageDigest(si.SignedAttrs.Bytes)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(hashDiPaket, hash) {
		return nil, errors.New("dokumen sudah berubah setelah ditandatangani")
	}

	h, err := hashAtribut(si.SignedAttrs.Bytes)
	if err != nil {
		return nil, err
	}
	if err := rsa.VerifyPKCS1v15(pub, crypto.SHA256, h, si.Signature); err != nil {
		return nil, errors.New("tanda tangan tidak valid")
	}
	return cert, nil
}

func buatAtribut(tipe asn1.ObjectIdentifier, nilai any) ([]byte, error) {
	nilaiDER, err := asn1.Marshal(nilai)
	if err != nil {
		return nil, err
	}
	return asn1.Marshal(atribut{Tipe: tipe, Nilai: []asn1.RawValue{{FullBytes: nilaiDER}}})
}

func ambilMessageDigest(isiAtribut []byte) ([]byte, error) {
	sisa := isiAtribut
	for len(sisa) > 0 {
		var a atribut
		var err error
		if sisa, err = asn1.Unmarshal(sisa, &a); err != nil {
			return nil, err
		}
		if a.Tipe.Equal(oidMessageDigest) && len(a.Nilai) == 1 {
			var hash []byte
			_, err := asn1.Unmarshal(a.Nilai[0].FullBytes, &hash)
			return hash, err
		}
	}
	return nil, errors.New("atribut messageDigest tidak ada")
}

// fungsi utk ngehash atribut yang ditandatangani. hash ini yg ditandatangani RSA.
func hashAtribut(isiAtribut []byte) ([]byte, error) {
	set, err := asn1.Marshal(asn1.RawValue{Class: asn1.ClassUniversal, Tag: asn1.TagSet, IsCompound: true, Bytes: isiAtribut})
	if err != nil {
		return nil, err
	}
	h := sha256.Sum256(set)
	return h[:], nil
}

// dibungkusTag0 membuat field "[0] IMPLICIT". dipake buat sertifikat penanda tangan dan atribut yg ditandatangani.
func dibungkusTag0(isi []byte) asn1.RawValue {
	return asn1.RawValue{Class: asn1.ClassContextSpecific, Tag: 0, IsCompound: true, Bytes: isi}
}
