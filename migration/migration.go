package migration

import (
	"log"

	"github.com/google/uuid"
	"github.com/theRadn/KI-Tugas-1/entity"
	"github.com/theRadn/KI-Tugas-1/utils"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

func Migrate(db *gorm.DB) {
	log.Println("Migration started...")

	// Indeks lama hanya memuat kolom kode, sehingga kode berkas unik untuk
	// seluruh aplikasi dan pengguna kedua tidak bisa mengunggah kode yang sama.
	if db.Migrator().HasIndex(&entity.Berkas{}, "idx_biodata_kode_berkas") {
		if err := db.Migrator().DropIndex(&entity.Berkas{}, "idx_biodata_kode_berkas"); err != nil {
			log.Fatalf("Migration failed: %v", err)
		}
	}

	// Tabel yang tidak dipakai lagi: examples (sisa template) dan dokumen
	// (rancangan lama, dokumen kini disimpan di tabel berkas).
	for _, tabel := range []string{"examples", "dokumen"} {
		if db.Migrator().HasTable(tabel) {
			if err := db.Migrator().DropTable(tabel); err != nil {
				log.Fatalf("Migration failed: %v", err)
			}
		}
	}

	err := db.AutoMigrate(
		&entity.User{},
		&entity.EncryptionKeySet{},
		&entity.Biodata{},
		&entity.Pendidikan{},
		&entity.NilaiTKA{},
		&entity.BiodataKeluarga{},
		&entity.Rumah{},
		&entity.CatatanKhusus{},
		&entity.PendukungEkonomi{},
		&entity.Berkas{},
		&entity.EnkripsiBerkas{},
		&entity.HasilAnalisis{},
		&entity.HasilAnalisisAlgoritma{},
		&entity.PermintaanBerbagi{},
		&entity.PermintaanBerbagi{},
		&entity.KunciBerbagi{},
	)
	if err != nil {
		log.Fatalf("Migration failed: %v", err)
	}

	log.Println("Migration successfully completed!")
}

func ResetDatabase(db *gorm.DB) {
	log.Println("Resetting database...")

	err := db.Migrator().DropTable(
		&entity.HasilAnalisisAlgoritma{},
		&entity.HasilAnalisis{},
		&entity.EnkripsiBerkas{},
		&entity.Berkas{},
		&entity.PendukungEkonomi{},
		&entity.CatatanKhusus{},
		&entity.Rumah{},
		&entity.BiodataKeluarga{},
		&entity.NilaiTKA{},
		&entity.Pendidikan{},
		&entity.Biodata{},
		&entity.EncryptionKeySet{},
		&entity.User{},
		&entity.PermintaanBerbagi{},
		&entity.PermintaanBerbagi{},
		&entity.KunciBerbagi{},
	)
	if err != nil {
		log.Fatalf("Failed to reset database: %v", err)
	}

	log.Println("Database reset successfully completed!")
}

func SeedUsers(db *gorm.DB) {
	log.Println("Seeding users started...")

	masterKEK, err := utils.MasterKEK()
	if err != nil {
		log.Fatalf("Failed to load MasterKEK: %v", err)
	}

	adminRole := entity.RoleAdmin
	password := "testtest"

	seedAccounts := []struct {
		NamaPengguna string
		Email        string
		KataSandi    string
		Role         *entity.UserRole
	}{
		{
			NamaPengguna: "admin",
			Email:        "admin@example.com",
			KataSandi:    password,
			Role:         &adminRole,
		},
	}

	for _, acc := range seedAccounts {
		var existing entity.User
		err := db.Where("nama_pengguna = ?", acc.NamaPengguna).First(&existing).Error
		if err == nil {
			continue // Skip if user already exists
		}
		if err != gorm.ErrRecordNotFound {
			log.Fatalf("Failed to query user %s: %v", acc.NamaPengguna, err)
		}

		hash, err := bcrypt.GenerateFromPassword([]byte(acc.KataSandi), bcrypt.DefaultCost)
		if err != nil {
			log.Fatalf("Failed to hash password for %s: %v", acc.NamaPengguna, err)
		}

		id, err := uuid.NewV7()
		if err != nil {
			log.Fatalf("Failed to generate UUID for %s: %v", acc.NamaPengguna, err)
		}

		userKEK, err := utils.GenerateKey(32)
		if err != nil {
			log.Fatalf("Failed to generate userKEK for %s: %v", acc.NamaPengguna, err)
		}

		wrapped, err := utils.WrapKey(
			masterKEK,
			userKEK,
			[]byte("user:"+id.String()+":kek"),
		)
		if err != nil {
			log.Fatalf("Failed to wrap key for %s: %v", acc.NamaPengguna, err)
		}

		wrappedBytes, err := utils.MarshalWrappedKey(wrapped)
		if err != nil {
			log.Fatalf("Failed to marshal wrapped key for %s: %v", acc.NamaPengguna, err)
		}

		user := entity.User{
			BaseModel:     entity.BaseModel{ID: id},
			NamaPengguna:  acc.NamaPengguna,
			Email:         acc.Email,
			KataSandiHash: string(hash),
			Role:          acc.Role,
			KEKWrapped:    wrappedBytes,
		}

		if err := db.Create(&user).Error; err != nil {
			log.Fatalf("Failed to create user %s: %v", acc.NamaPengguna, err)
		}
	}

	log.Println("Seeding users successfully completed!")
}
