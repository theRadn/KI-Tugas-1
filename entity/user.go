package entity

type UserRole string

const (
	RoleAdmin     UserRole = "admin"
	RoleMahasiswa UserRole = "mahasiswa"
)

type User struct {
	BaseModel

	NamaPengguna  string    `gorm:"type:varchar(100);not null;uniqueIndex" json:"nama_pengguna"`
	Email         string    `gorm:"type:varchar(255);not null;index" json:"email"`
	KataSandiHash string    `gorm:"type:text;not null" json:"-"`
	Role          *UserRole `gorm:"type:varchar(20);default:null" json:"role,omitempty"`
	KEKWrapped    []byte    `json:"-" gorm:"type:blob;not null"`

	// SignCert: sertifikat X.509 (DER) dgn public key
	// SignPrivateWrapped: kunci privat RSA yang dibungkus KEK user.
	SignCert           []byte `json:"-" gorm:"type:blob"`
	SignPrivateWrapped []byte `json:"-" gorm:"type:blob"`

	// KunciPublikBerbagi: kunci publik RSA-OAEP (SPKI DER) untuk menerima
	// paket kunci berbagi. Kunci privatnya hanya ada di peramban pengguna.
	KunciPublikBerbagi []byte `json:"-" gorm:"type:blob"`
}

func (User) TableName() string {
	return "users"
}
