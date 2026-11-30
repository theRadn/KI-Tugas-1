package entity

type User struct {
	BaseModel

	NamaPengguna  string `gorm:"type:varchar(100);not null;uniqueIndex" json:"nama_pengguna"`
	Email         string `gorm:"type:varchar(255);not null;index" json:"email"`
	KataSandiHash string `gorm:"type:text;not null" json:"-"`
	KEKWrapped    []byte `json:"-" gorm:"type:blob;not null"`

	// SignCert: sertifikat X.509 (DER) dgn public key
	// SignPrivateWrapped: kunci privat RSA yang dibungkus KEK user.
	SignCert           []byte `json:"-" gorm:"type:blob"`
	SignPrivateWrapped []byte `json:"-" gorm:"type:blob"`
}

func (User) TableName() string {
	return "users"
}
