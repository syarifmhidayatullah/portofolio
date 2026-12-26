package config

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	Port          string
	DatabaseURL   string
	SessionSecret string

	// Email
	EmailDriver  string // "smtp" or "resend"
	SMTPHost     string
	SMTPPort     string
	SMTPUser     string
	SMTPPassword string
	SMTPFrom     string
	ResendAPIKey string
	NotifyEmail  string

	// Admin seed
	AdminEmail    string
	AdminPassword string

	// App info
	AppName string
	AppURL  string
}

func Load() *Config {
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found, using environment variables")
	}

	cfg := &Config{
		Port:          normalizePort(getEnv("PORT", "8080")),
		SessionSecret: sessionSecret(),

		EmailDriver:  getEnv("EMAIL_DRIVER", "smtp"),
		SMTPHost:     getEnv("SMTP_HOST", "smtp.gmail.com"),
		SMTPPort:     getEnv("SMTP_PORT", "587"),
		SMTPUser:     getEnv("SMTP_USER", ""),
		SMTPPassword: getEnv("SMTP_PASSWORD", ""),
		SMTPFrom:     getEnv("SMTP_FROM", ""),
		ResendAPIKey: getEnv("RESEND_API_KEY", ""),
		NotifyEmail:  getEnv("NOTIFY_EMAIL", ""),

		AdminEmail:    getEnv("ADMIN_EMAIL", "admin@example.com"),
		AdminPassword: getEnv("ADMIN_PASSWORD", "admin123"),

		AppName: getEnv("APP_NAME", "Syarif Hidayatullah"),
		AppURL:  getEnv("APP_URL", "http://localhost:8080"),
	}

	cfg.DatabaseURL = buildDSN()
	return cfg
}

// sessionSecret never falls back to a value that is visible in the source: with
// a known secret anyone could forge an admin session. If it is unset, use a
// random one; the only cost is that admins must log in again after a restart.
func sessionSecret() string {
	switch s := getEnv("SESSION_SECRET", ""); s {
	case "", "super-secret-change-this", "change-this-to-a-long-random-string":
		log.Println("[WARN] SESSION_SECRET is not set to a private value, using a random one for this run")
		b := make([]byte, 32)
		if _, err := rand.Read(b); err != nil {
			log.Fatalf("failed to generate session secret: %v", err)
		}
		return hex.EncodeToString(b)
	default:
		return s
	}
}

func buildDSN() string {
	host := getEnv("DB_HOST", "127.0.0.1")
	port := getEnv("DB_PORT", "5432")
	user := getEnv("DB_USER", "postgres")
	password := getEnv("DB_PASSWORD", "")
	name := getEnv("DB_NAME", "portfolio")
	sslmode := getEnv("DB_SSLMODE", "disable")

	return fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s TimeZone=Asia/Jakarta",
		host, port, user, password, name, sslmode,
	)
}

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	return fallback
}

func normalizePort(port string) string {
	if strings.HasPrefix(port, ":") {
		return port
	}
	return ":" + port
}
