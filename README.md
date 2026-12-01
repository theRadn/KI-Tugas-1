# KI-Tugas-1

Backend for [SIPMABA-V2](https://github.com/setiAjiid/SIPMABA-v2.0/) (Go, Gin, GORM, SQLite)

| Name           | NRP        | Class     |
| ---            | ---        | ----------|
| Dimas Setiaji | 5025241056 | Information Security (I) |
| Addien Zafriyan Al Akhsan | 5025241058 | Information Security (I) |
| Abdullah Sultan Barizy | 5025241092 | Information Security (I) |
| Raden Kurniawan Agung Fitrianto | 5025241104 | Information Security (I) |

## Setup

```bash
git clone https://github.com/theRadn/KI-Tugas-1.git
cd KI-Tugas-1
cp .env.example .env    # then fill in all values, pay attention to key lengths
go mod download
go run main.go --migrate
go run main.go          # server at http://localhost:8080

```

CGO (`gcc`) is required because it uses `go-sqlite3`.

## Security

* **In-transit encryption.** Clients call `POST /api/handshake` (X25519),
then every request and response is wrapped in an AES-128-CTR + HMAC-SHA256 envelope
with a one-time `request_id` (replays are rejected with 409). For GET requests, the envelope
is sent in the `X-Encrypted-Envelope` header (JSON envelope in base64).
The envelope body limit is 1 MiB.
* **File encryption.** Every file is encrypted using AES-256-CTR, DES-CTR,
and RC4 (per-file keys via HKDF), and only the ciphertext is stored in
`storage/berkas/<id>/`. File contents are inspected (`DetectContentType`, size,
photo dimensions) before being stored.
* **Biodata encryption.** 101 personal data columns (NIK, address, health,
income, etc.) are stored as `enc:v2:` containing three
ciphertexts (AES-256-CTR, DES-CTR, RC4) with an AES-keyed HMAC tag, via the GORM `enkripsi`
serializer (`entity/enkripsi.go`). `GET /biodata/:tab?algoritma=`
selects the decrypted version (default is AES).
Relation keys, registration numbers, and dates are left in plaintext for searchability.
* **Authentication.** JWT (120 minutes) in the `Authorization: Bearer` header.
Passwords are hashed with bcrypt.
* **Rate limiting.** Global limit of 100/minute, login and registration 5/minute, handshake
5 then 1/minute per IP. Video chunk and document routes have their own quota of
300/minute and are excluded from the global limiter.
* **Data sharing.** A user requests another user's biodata tabs or files; the
owner approves a subset for 1-30 days and can revoke it. The owner's data keys
(DEKs) are re-wrapped per request and stored in `kunci_berbagi`, never in
plaintext.
  * *Automatic mode:* the DEKs are wrapped with the requester's KEK and the
  data opens immediately.
  * *Manual mode:* the owner's browser generates a random AES-256 key, encrypts
  it with the requester's RSA-OAEP 2048 public key (SHA-256), and the owner
  sends that packet over WhatsApp or email. The server receives the raw key
  once with the approval, wraps the DEKs with it, and keeps only its SHA-256
  hash. The requester decrypts the packet with their private key in the
  browser and submits the key to `/aktifkan`, which re-wraps the DEKs with
  the requester's KEK and deletes the hash.
  * Each user's private key stays in their browser, wrapped with a password
  (PBKDF2-SHA256, AES-256-GCM). The server only stores the public key.

* **Digital signatures (PDF).** When a PDF document finishes uploading, the
server signs it with the owner's RSA-2048 key: a SHA-256 hash of the file
(minus the signature hole) goes into a CMS/PKCS#7 detached SignedData built by
hand in `utils/cms.go`, embedded through an incremental update
(`/Type /Sig`, `/SubFilter /adbe.pkcs7.detached`, `/ByteRange`) in
`utils/pdfsign.go`. The original bytes are never changed. Each user gets a
key pair and a self-signed certificate on first use or on request; the
private key is stored wrapped with the user's KEK.
  * A signature is accepted only when the CMS verifies, the hash matches, and
  the signer certificate is exactly the one registered for the expected
  owner, never by the name inside the certificate.
  * The owner verifies their own PDFs, a requester verifies PDFs shared with
  them, and anyone logged in can upload a PDF to find out which SIPMABA user
  signed it. The certificate can be downloaded and imported into a PDF reader
  as a trusted identity.

## Endpoints

All endpoints are under `/api` and encrypted, except for `/handshake`.

| Method | Path | Login Required |
| --- | --- | --- |
| POST | `/handshake` | - |
| POST | `/auth/daftar`, `/auth/masuk`, `/auth/keluar`, `/auth/lupa_katasandi`, `/auth/refresh` | - |
| PUT | `/auth/ganti-katasandi` | yes |
| GET, PUT | `/biodata/:tab` (`data-diri`, `pendidikan`, `keluarga`, `rumah`, `catatan-khusus`, `pendukung`) | yes |
| GET | `/berkas` | yes |
| POST | `/berkas/:kode` (body `nama_asli`, `tipe_mime`, `isi_base64`) | yes |
| GET | `/berkas/:id/unduh?algoritma=AES\|DES\|RC4` | yes |
| GET | `/berkas/:id/ciphertext?algoritma=AES\|DES\|RC4` | yes |
| DELETE | `/berkas/:id` | yes |
| POST | `/videos` (body `chunk_count`, `size_bytes`, `nama_asli`, `tipe_mime`) | yes |
| PUT, GET | `/videos/:id/chunks/:index` (`data` base64, GET with `?algoritma=`) | yes |
| POST | `/documents` (body `filename`, `size_bytes`) | yes |
| PUT, GET | `/documents/:id/chunks/:index` (`data` base64, GET with `?algoritma=`) | yes |
| GET | `/videos/:id/chunks/:index/ciphertext`, `/documents/:id/chunks/:index/ciphertext` (`?algoritma=`) | yes |
| GET | `/beranda` | yes |
| GET | `/analisis/berkas` | yes |
| POST | `/analisis/uji-dekripsi` (body `berkas_id`, `jumlah_percobaan` 1-100) | yes |
| GET | `/berbagi/users`, `/berbagi/masuk`, `/berbagi/keluar`, `/berbagi/:id` | yes |
| POST | `/berbagi` (body `nama_pengguna_pemilik`, `cakupan`, `berkas_ids`, `durasi_hari`, `pesan`) | yes |
| POST | `/berbagi/:id/jawab` (body `setuju`, `cakupan`, `berkas_ids`, `durasi_hari`, `mode` `automatic\|manual`, `kunci_bersama` base64url for manual) | yes |
| POST | `/berbagi/:id/aktifkan` (body `kode` = shared key, base64url) | yes |
| POST | `/berbagi/:id/cabut`, DELETE `/berbagi/:id` | yes |
| GET, PUT | `/berbagi/kunci-publik` (PUT body `kunci_publik`, SPKI base64) | yes |
| GET | `/berbagi/:id/kunci-peminta` (owner of the request only) | yes |
| POST | `/berbagi/kirim-kunci` (body `nama_pengguna_penerima`, `paket`, `sidik`) | yes |
| GET | `/documents/:id/verify` (owner), `/berbagi/:id/berkas/:berkasID/verifikasi` (requester) | yes |
| POST | `/tanda-tangan/verifikasi` (body `isi_base64`, PDF up to 700 KB) | yes |
| GET, POST | `/tanda-tangan/sertifikat` (POST creates the key pair if missing) | yes |
| GET | `/berbagi/:id/biodata/:tab`, `/berbagi/:id/berkas/:berkasID`, `.../info`, `.../chunk/:index` | yes |

## Known Limitations

* The signing key is held by the server (wrapped with the user's KEK), so a
compromised server could sign in a user's name. Certificates are self-signed,
so third-party readers show the signature as valid only after the certificate
is imported as trusted.

* In manual sharing mode the server sees the shared key briefly while
approving and activating. This is accepted because the server already holds
every user's KEK for server-side encryption; the asymmetric layer protects
the key while it travels outside the app.

* DES and RC4 are insecure, they are used because they were required by the assignment.
* A single set of file keys is used for all users, stored in `.env`. The same key is also used as the file HMAC key.
* `keluar` (logout) does not revoke the JWT in the server, only remove it in the client local storage, the token remains valid until it expires.
* MP4/WebM videos up to 50 MB and documents up to 10 MB are uploaded in 512 KB chunks (envelope size around 910 KB). Both are recorded in the files table, but are excluded from Analysis due to the chunk-based format.
