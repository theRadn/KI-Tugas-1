// tanda tangan digital PDF pakai "incremental update":
// PDF asli TIDAK diubah sama sekali, kita cuma nempelin objek baru + xref baru di belakangnya.
//
// ref: ISO 32000-1 bagian 7.5.6 (incremental update), 12.8 (digital signature)
//
// test:
//
//	go test ./utils -run TandaTangan -v

package utils

import (
	"bytes"
	"compress/zlib"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Penandatangan nerima hash SHA-256 bagian PDF yg ditandatangani, balikin paket CMS (DER).
// di test: func(h []byte) ([]byte, error) { return BuatCMS(h, certDER, priv) }
type Penandatangan func(hash []byte) ([]byte, error)

const (
	// 10 bintang = muat angka sampai 9.999.999.999 byte, lebih dari cukup.
	placeholderByteRange = "[0 ********** ********** **********]"
	// ukuran tempat paket CMS, dalam BYTE. di file ditulis sbg hex jadi panjangnya 2x.
	ukuranContents = 8192
)

type infoTrailer struct {
	rootNum, rootGen int    // /Root R G R
	size             int    // /Size
	id               string // seluruh teks "/ID [<...><...>]", kosong kalo ga ada
	info             string // seluruh teks "/Info N G R" (judul, penulis, dll), kosong kalo ga ada
}

var (
	reRoot      = regexp.MustCompile(`/Root\s+(\d+)\s+(\d+)\s+R`)
	reSize      = regexp.MustCompile(`/Size\s+(\d+)`)
	reID        = regexp.MustCompile(`/ID\s*\[[^\]]*\]`)
	reInfo      = regexp.MustCompile(`/Info\s+\d+\s+\d+\s+R`)
	reObjStm    = regexp.MustCompile(`/Type\s*/ObjStm`)
	reN         = regexp.MustCompile(`/N\s+(\d+)`)
	reFirst     = regexp.MustCompile(`/First\s+(\d+)`)
	reByteRange = regexp.MustCompile(`/ByteRange\s*\[\s*(\d+)\s+(\d+)\s+(\d+)\s+(\d+)\s*\]`)
)

// SisipkanTandaTangan balikin PDF baru = PDF asli + tanda tangan (invisible) di belakangnya.
func SisipkanTandaTangan(pdf []byte, nama string, tandatangani Penandatangan) ([]byte, error) {
	// --- langkah 1-3: baca struktur PDF lama ---
	prev, err := cariStartxref(pdf)
	if err != nil {
		return nil, err
	}
	tr, err := bacaTrailer(pdf, prev)
	if err != nil {
		return nil, err
	}
	catalog, err := isiCatalog(pdf, tr.rootNum, tr.rootGen)
	if err != nil {
		return nil, err
	}
	if strings.Contains(catalog, "/AcroForm") {
		return nil, errors.New("PDF sudah punya /AcroForm (mungkin sudah ditandatangani)")
	}

	// objek baru dapet nomor mulai dari /Size lama
	nSig := tr.size
	nField := tr.size + 1

	// --- langkah 4: tulis objek baru ---
	var buf bytes.Buffer
	buf.Write(pdf)
	buf.WriteString("\n")

	var offSig, offField, offCatalog, offXref int

	// offset dicatet SEBELUM nulis, soalnya xref nunjuk ke awal "N 0 obj", bukan ujungnya
	offSig = buf.Len()
	fmt.Fprintf(&buf, "%d 0 obj\n"+
		"<< /Type /Sig /Filter /Adobe.PPKLite /SubFilter /adbe.pkcs7.detached\n"+
		"/ByteRange %s\n"+
		"/Contents <%s>\n"+
		"/M (%s)\n"+
		"/Name (%s) >>\n"+
		"endobj\n",
		nSig, placeholderByteRange, strings.Repeat("0", ukuranContents*2), tanggalPDF(time.Now()), escapeString(nama))

	offField = buf.Len()
	fmt.Fprintf(&buf, "%d 0 obj\n"+
		"<< /Type /Annot /Subtype /Widget /FT /Sig /T (Tanda Tangan 1) /V %d 0 R /F 132 /Rect [0 0 0 0] >>\n"+
		"endobj\n",
		nField, nSig)

	// catalog ditulis ulang pake nomor yg sama, jd reader make versi baru ini (ada /AcroForm-nya)
	offCatalog = buf.Len()
	fmt.Fprintf(&buf, "%d %d obj\n<<%s /AcroForm << /Fields [%d 0 R] /SigFlags 3 >> >>\nendobj\n",
		tr.rootNum, tr.rootGen, catalog, nField)

	// --- langkah 5: xref + trailer ---
	offXref = buf.Len()
	buf.WriteString("xref\n")
	fmt.Fprintf(&buf, "%d 1\n", tr.rootNum)
	buf.WriteString(entriXref(offCatalog, tr.rootGen))
	fmt.Fprintf(&buf, "%d 2\n", nSig)
	buf.WriteString(entriXref(offSig, 0))
	buf.WriteString(entriXref(offField, 0))

	// /Size = nomor objek terbesar + 1. /Prev nunjuk ke xref lama,
	// biar reader masih bisa nemu objek2 lama yg ga ada di xref baru ini.
	// sisanya (/Info, /ID) disalin dari trailer lama, wajib menurut §7.5.6.
	// key khusus xref stream (/Type /W /Index /Length /Filter) ga disalin, itu cuma ngejelasin stream-nya
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root %d %d R /Prev %d %s %s >>\n",
		nField+1, tr.rootNum, tr.rootGen, prev, tr.info, tr.id)
	fmt.Fprintf(&buf, "startxref\n%d\n%%%%EOF\n", offXref)

	out := buf.Bytes()

	// --- langkah 6: isi /ByteRange ---
	// dicari mulai dari offSig biar ga nyasar ke PDF asli
	p1 := offSig + bytes.Index(out[offSig:], []byte("/Contents <")) + len("/Contents ") // posisi '<'
	p2 := p1 + 1 + ukuranContents*2 + 1                                                 // tepat abis '>'
	posBR := offSig + bytes.Index(out[offSig:], []byte(placeholderByteRange))

	br := fmt.Sprintf("[0 %d %d %d]", p1, p2, len(out)-p2)
	if len(br) > len(placeholderByteRange) {
		return nil, errors.New("PDF terlalu besar buat /ByteRange")
	}
	// panjangnya hrs sama persis, geser 1 byte aja semua offset di xref jadi salah
	br += strings.Repeat(" ", len(placeholderByteRange)-len(br))
	copy(out[posBR:], br)

	// --- langkah 7: hash, tanda tangani, tulis hex ---
	// langkah 6 hrs duluan: /ByteRange ikut ke-hash, jd angkanya udah hrs final
	h := sha256.New()
	h.Write(out[:p1])
	h.Write(out[p2:])

	cms, err := tandatangani(h.Sum(nil))
	if err != nil {
		return nil, err
	}
	hx := hex.EncodeToString(cms)
	if len(hx) > ukuranContents*2 {
		return nil, errors.New("paket CMS lebih besar dari placeholder /Contents")
	}
	// sisanya tetep '0', PeriksaCMS ngabaiin nol di belakang
	copy(out[p1+1:], hx)

	return out, nil
}

// BacaTandaTangan kebalikan dari SisipkanTandaTangan.
// cms  = isi /Contents (masih ada nol di belakangnya, PeriksaCMS udah handle)
// hash = SHA-256 dari dua range di /ByteRange
// utuh = true kalo range kedua nyampe ujung file (ga ada yg ditempel setelah ditandatangani)
func BacaTandaTangan(pdf []byte) (cms, hash []byte, utuh bool, err error) {
	i := bytes.LastIndex(pdf, []byte("/ByteRange"))
	if i < 0 {
		return nil, nil, false, errors.New("PDF tidak punya tanda tangan")
	}
	m := reByteRange.FindSubmatch(pdf[i:])
	if m == nil {
		return nil, nil, false, errors.New("/ByteRange rusak")
	}
	var r [4]int // a, b, c, d  ->  range [a, a+b) dan [c, c+d)
	for k := range r {
		r[k], _ = strconv.Atoi(string(m[k+1]))
	}

	if err := cekByteRange(r, pdf); err != nil {
		return nil, nil, false, err
	}

	a, b, c, d := r[0], r[1], r[2], r[3]

	cms, err = hex.DecodeString(string(pdf[b+1 : c-1]))
	if err != nil {
		return nil, nil, false, errors.New("/Contents bukan hex yang valid")
	}

	h := sha256.New()
	h.Write(pdf[a : a+b])
	h.Write(pdf[c : c+d])
	return cms, h.Sum(nil), c+d == len(pdf), nil
}

// cekByteRange mastiin angka dari file upload aman dipake buat slicing.
// file bisa berisi angka apa aja, jadi jangan percaya.
func cekByteRange(r [4]int, pdf []byte) error {
	a, b, c, d := r[0], r[1], r[2], r[3]
	// kalo dilewatin, pdf[c:c+d] bisa out of range -> panic, request-nya jadi crash.
	// sengaja ga pake c+d > len(pdf): angka gede bisa overflow jadi negatif
	if a != 0 || c > len(pdf) || b >= c-1 || d > len(pdf)-c {
		return errors.New("/ByteRange tidak valid")
	}
	if pdf[b] != '<' || pdf[c-1] != '>' {
		return errors.New("/ByteRange tidak nunjuk ke /Contents")
	}
	return nil
}

// --- langkah 1 ---

// cariStartxref balikin angka setelah "startxref" yg TERAKHIR di file.
func cariStartxref(pdf []byte) (int, error) {
	// Last, soalnya tiap incremental update nambah startxref baru. yg berlaku yg paling belakang
	i := bytes.LastIndex(pdf, []byte("startxref"))
	if i < 0 {
		return 0, errors.New("startxref tidak ditemukan")
	}
	j := i + len("startxref")
	for j < len(pdf) && isSpasi(pdf[j]) {
		j++
	}
	k := j
	for k < len(pdf) && isDigit(pdf[k]) {
		k++
	}
	n, err := strconv.Atoi(string(pdf[j:k]))
	if err != nil || n >= len(pdf) {
		return 0, errors.New("angka startxref tidak valid")
	}
	return n, nil
}

// --- langkah 2 ---

// bacaTrailer baca /Root, /Size, /ID dari trailer di posisi offset.
func bacaTrailer(pdf []byte, offset int) (infoTrailer, error) {
	var tr infoTrailer
	bagian := pdf[offset:]

	// cuma baca di sini, ga di seluruh file: kalo PDF-nya udah pernah di-update,
	// /Root di bagian lain bisa versi lama.
	// xref stream ("12 0 obj << /Type /XRef ...") dict-nya langsung di sini, ga perlu dipotong
	if bytes.HasPrefix(bytes.TrimLeft(bagian, " \r\n\t"), []byte("xref")) {
		i := bytes.Index(bagian, []byte("trailer"))
		if i < 0 {
			return tr, errors.New("trailer tidak ditemukan")
		}
		bagian = bagian[i:]
	}

	if len(bagian) > 1024 { // jendela kecil aja
		bagian = bagian[:1024]
	}

	// PDF ber-password: semua string & stream dienkripsi. string yg kita tulis (/Name, /M, /T)
	// jg hrs dienkripsi, jd mending ditolak aja
	if bytes.Contains(bagian, []byte("/Encrypt")) {
		return tr, errors.New("PDF dilindungi password, belum didukung")
	}

	m := reRoot.FindSubmatch(bagian)
	if m == nil {
		return tr, errors.New("/Root tidak ditemukan")
	}
	tr.rootNum, _ = strconv.Atoi(string(m[1]))
	tr.rootGen, _ = strconv.Atoi(string(m[2]))

	ms := reSize.FindSubmatch(bagian)
	if ms == nil {
		return tr, errors.New("/Size tidak ditemukan")
	}
	tr.size, _ = strconv.Atoi(string(ms[1]))
	tr.id = string(reID.Find(bagian))     // boleh kosong
	tr.info = string(reInfo.Find(bagian)) // boleh kosong

	if tr.size == 0 {
		return tr, errors.New("/Size tidak valid")
	}
	return tr, nil
}

// --- langkah 3 ---

// isiCatalog balikin teks di antara "<<" terluar dan ">>" terluar objek catalog.
func isiCatalog(pdf []byte, num, gen int) (string, error) {
	teks, err := cariObjek(pdf, num, gen)
	if err != nil {
		// langkah 3b: catalog ga berdiri sendiri, mungkin di dalam object stream
		teks, err = cariDiObjStm(pdf, num)
		if err != nil {
			return "", err
		}
	}
	// ">>" terakhir, soalnya di dalem catalog bisa ada dict lagi, jd ">>"-nya numpuk di ujung
	awal := strings.Index(teks, "<<")
	akhir := strings.LastIndex(teks, ">>")
	if awal < 0 || akhir < awal+2 {
		return "", errors.New("catalog bukan dictionary")
	}
	return teks[awal+2 : akhir], nil
}

// cariObjek balikin teks setelah "num gen obj" sampai sebelum "endobj".
func cariObjek(pdf []byte, num, gen int) (string, error) {
	pola := []byte(fmt.Sprintf("%d %d obj", num, gen))
	// cari dari belakang, soalnya versi terbaru objek (hasil update) ada di belakang
	batas := len(pdf)
	for {
		i := bytes.LastIndex(pdf[:batas], pola)
		if i < 0 {
			return "", errors.New("objek tidak ditemukan")
		}
		// "12 0 obj" jg ketemu di dalem "112 0 obj", yg kayak gitu dilewatin
		if i > 0 && isDigit(pdf[i-1]) {
			batas = i
			continue
		}
		mulai := i + len(pola)
		j := bytes.Index(pdf[mulai:], []byte("endobj"))
		if j < 0 {
			return "", errors.New("endobj tidak ditemukan")
		}
		return string(pdf[mulai : mulai+j]), nil
	}
}

// --- langkah 3b ---

// cariDiObjStm nyari objek num di dalam semua object stream (/Type /ObjStm).
func cariDiObjStm(pdf []byte, num int) (string, error) {
	// jalan sampe habis & ambil yg terakhir ketemu, sama kyk cariObjek:
	// kalo PDF disimpen 2x, versi barunya ada di object stream yg lebih belakang
	hasil, ketemu := "", false
	for _, loc := range reObjStm.FindAllIndex(pdf, -1) {
		// dictionary object stream: dari "<<" sebelum /Type sampai kata "stream"
		awalDict := bytes.LastIndex(pdf[:loc[0]], []byte("<<"))
		s := bytes.Index(pdf[loc[0]:], []byte("stream"))
		if awalDict < 0 || s < 0 {
			continue
		}
		s += loc[0]
		dict := pdf[awalDict:s]

		mN, mF := reN.FindSubmatch(dict), reFirst.FindSubmatch(dict)
		if mN == nil || mF == nil {
			continue
		}
		n, _ := strconv.Atoi(string(mN[1]))
		first, _ := strconv.Atoi(string(mF[1]))

		// data mulai setelah "stream" + \r\n atau \n, berakhir di "endstream".
		// ga pake /Length soalnya bisa berupa referensi (/Length 5 0 R), hrs nyari objek lain lagi
		mulai := s + len("stream")
		if mulai < len(pdf) && pdf[mulai] == '\r' {
			mulai++
		}
		if mulai < len(pdf) && pdf[mulai] == '\n' {
			mulai++
		}
		akhir := bytes.Index(pdf[mulai:], []byte("endstream"))
		if akhir < 0 {
			continue
		}
		data := pdf[mulai : mulai+akhir]

		// ga semua object stream dikompres (MuPDF kadang ngga)
		if bytes.Contains(dict, []byte("/FlateDecode")) {
			zr, err := zlib.NewReader(bytes.NewReader(data))
			if err != nil {
				continue
			}
			data, err = io.ReadAll(zr)
			// newline sebelum "endstream" bikin zlib kadang protes di ujung, itu gpp
			if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
				continue
			}
		}
		if first > len(data) {
			continue
		}

		// data[:first] isinya n pasang angka: "objnum offset objnum offset ..."
		angka := strings.Fields(string(data[:first]))
		if n > len(angka)/2 {
			continue
		}
		for k := 0; k < n; k++ {
			if angka[2*k] != strconv.Itoa(num) {
				continue
			}
			// objeknya selesai pas objek berikutnya mulai (kalo terakhir: sampe ujung data)
			off, err := strconv.Atoi(angka[2*k+1])
			if err != nil {
				break
			}
			selesai := len(data) - first
			if k+1 < n {
				selesai, _ = strconv.Atoi(angka[2*k+3])
			}
			if off < 0 || off > selesai || first+selesai > len(data) {
				break
			}
			hasil, ketemu = string(data[first+off:first+selesai]), true
			break
		}
	}
	if !ketemu {
		return "", errors.New("objek tidak ditemukan, juga di ObjStm")
	}
	return hasil, nil
}

// --- helper ---

// entriXref balikin satu baris tabel xref.
func entriXref(offset, gen int) string {
	// hrs pas 20 byte: reader langsung lompat ke entri ke-i pake i*20,
	// jd lebih/kurang 1 byte aja entri sesudahnya kebaca ngaco
	return fmt.Sprintf("%010d %05d n\r\n", offset, gen)
}

// escapeString bikin teks aman di dalam string literal PDF "( ... )".
func escapeString(s string) string {
	// kalo nama user ada ")" stringnya ketutup duluan & sisa nama kebaca sbg kode PDF.
	// backslash duluan, biar backslash hasil escape ( ) ga ke-escape lagi
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `(`, `\(`)
	return strings.ReplaceAll(s, `)`, `\)`)
}

// tanggalPDF format: D:YYYYMMDDHHmmSS+07'00'
func tanggalPDF(t time.Time) string {
	_, off := t.Zone()
	tanda := '+'
	if off < 0 {
		tanda = '-'
		off = -off
	}
	return fmt.Sprintf("D:%s%c%02d'%02d'", t.Format("20060102150405"), tanda, off/3600, (off%3600)/60)
}

func isSpasi(c byte) bool {
	return c == ' ' || c == '\n' || c == '\r' || c == '\t' || c == '\f' || c == 0
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }
