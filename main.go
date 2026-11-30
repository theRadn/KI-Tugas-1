package main

import (
	"flag"
	"log"
	"os"
	"time"

	"github.com/theRadn/KI-Tugas-1/config"
	"github.com/theRadn/KI-Tugas-1/controller"
	"github.com/theRadn/KI-Tugas-1/middleware"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv" // untuk load file .env
	"github.com/theRadn/KI-Tugas-1/migration"
	"github.com/theRadn/KI-Tugas-1/routes"
	"github.com/theRadn/KI-Tugas-1/service"
	"gorm.io/gorm"
)

func main() {
	if err := godotenv.Load(); err != nil {
		log.Println("File .env tidak ditemukan, memakai variabel lingkungan sistem")
	}

	migrateFlag := flag.Bool("migrate", false, "Run database migrations")
	resetFlag := flag.Bool("reset", false, "Reset the database")
	seedFlag := flag.Bool("seed", false, "Seed the database with initial data")
	flag.Parse()
	hasTaskRun := false

	db := config.SetUpDatabaseConnection()
	defer config.CloseDatabaseConnection(db)

	if *resetFlag {
		runReset(db)
		hasTaskRun = true
	}

	if *migrateFlag {
		runMigrations(db)
		hasTaskRun = true
	}

	if *seedFlag {
		runSeeder(db)
		hasTaskRun = true
	}

	if hasTaskRun {
		return
	}

	sessionManager := middleware.NewSessionManager(15 * time.Minute)

	handshakeService := service.NewHandshakeService(sessionManager, 15*time.Minute)
	handshakeController := controller.NewHandshakeController(handshakeService)
	berandaService := service.NewBerandaService(db)
	berandaController := controller.NewBerandaController(berandaService)
	analisisService := service.NewAnalisisService(db)
	analisisController := controller.NewAnalisisController(analisisService)
	videoController := controller.NewVideoController(
		service.NewVideoService("storage/videos", db),
		service.NewBerkasService(db),
	)
	documentService := service.NewDocumentService("storage/documents", db)
	documentController := controller.NewDocumentController(
		documentService,
		service.NewBerkasService(db),
		service.NewSignatureService(db),
	)

	globalLimiter, err := middleware.NewIPRateLimiter(
		100, 100, time.Minute,
		10*time.Minute, time.Minute,
	)
	if err != nil {
		log.Fatal(err)
	}
	defer globalLimiter.Close()

	loginLimiter, err := middleware.NewIPRateLimiter(
		5, 5, time.Minute,
		10*time.Minute, time.Minute,
	)
	if err != nil {
		log.Fatal(err)
	}
	defer loginLimiter.Close()

	registerLimiter, err := middleware.NewIPRateLimiter(
		5, 5, time.Minute,
		10*time.Minute, time.Minute,
	)
	if err != nil {
		log.Fatal(err)
	}
	defer registerLimiter.Close()

	refreshLimiter, err := middleware.NewIPRateLimiter(
		10, 10, time.Minute,
		10*time.Minute, time.Minute,
	)
	if err != nil {
		log.Fatal(err)
	}
	defer refreshLimiter.Close()

	handshakeLimiter, err := middleware.NewIPRateLimiter(
		5, 1, time.Minute,
		5*time.Minute,
		time.Minute,
	)
	if err != nil {
		log.Fatal(err)
	}
	defer handshakeLimiter.Close()

	// 300 potongan per menit cukup untuk mengunggah dan mengunduh satu
	// video 50 MB (masing-masing 100 potongan 512 KB) dalam semenit.
	potonganLimiter, err := middleware.NewIPRateLimiter(
		300, 300, time.Minute,
		10*time.Minute, time.Minute,
	)
	if err != nil {
		log.Fatal(err)
	}
	defer potonganLimiter.Close()

	limiters := routes.RateLimiters{
		Global:    globalLimiter,
		Login:     loginLimiter,
		Register:  registerLimiter,
		Refresh:   refreshLimiter,
		Handshake: handshakeLimiter,
		Potongan:  potonganLimiter,
	}

	router := gin.Default()
	router.Use(middleware.CORSMiddleware())

	routes.SetupRoutes(
		router,
		db,
		sessionManager,
		handshakeController,
		berandaController,
		analisisController,
		videoController,
		documentController,
		limiters,
	)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	log.Fatal(router.Run(":" + port))
}

func runMigrations(db *gorm.DB) {
	migration.Migrate(db)
}

func runReset(db *gorm.DB) {
	migration.ResetDatabase(db)
}

func runSeeder(db *gorm.DB) {
	migration.SeedUsers(db)
}
