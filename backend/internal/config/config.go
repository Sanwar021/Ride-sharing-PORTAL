package config

import (
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	AppEnv          string
	Port            string
	DatabaseURL     string
	JWTSecret       string
	JWTAccessTTLMin int
	JWTRefreshTTLHr int
	CORSOrigins     []string
	UploadDir           string
	MaxUploadBytes      int64
	MapsProvider        string
	GoogleMapsServerKey string
}

func Load() Config {
	_ = godotenv.Load("../.env")
	_ = godotenv.Load(".env")

	return Config{
		AppEnv:          getEnv("APP_ENV", "development"),
		Port:            getEnv("PORT", "8080"),
		DatabaseURL:     getEnv("DATABASE_URL", "postgres://andiamo:andiamo_dev_pass@localhost:5435/andiamo?sslmode=disable"),
		JWTSecret:       getEnv("JWT_SECRET", "andiamo-local-dev-jwt-secret-change-me-32chars"),
		JWTAccessTTLMin: getEnvInt("JWT_ACCESS_TTL_MIN", 15),
		JWTRefreshTTLHr: getEnvInt("JWT_REFRESH_TTL_HOURS", 168),
		CORSOrigins:     strings.Split(getEnv("CORS_ORIGINS", "http://localhost:5173,http://localhost:5174,http://localhost:5175,http://localhost:5176"), ","),
		UploadDir:           getEnv("UPLOAD_DIR", "./uploads"),
		MaxUploadBytes:      int64(getEnvInt("MAX_UPLOAD_BYTES", 5242880)),
		MapsProvider:        getEnv("MAPS_PROVIDER", "auto"),
		GoogleMapsServerKey: getEnv("GOOGLE_MAPS_SERVER_KEY", ""),
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}
