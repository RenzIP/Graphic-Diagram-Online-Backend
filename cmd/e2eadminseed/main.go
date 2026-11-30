// Command e2eadminseed membuat satu akun admin development untuk uji /admin.
// Perintah ini hanya boleh memakai Postgres lokal (localhost/127.0.0.1) dan
// tidak pernah mencetak, menyimpan, atau mengirim kata sandi ke keluaran.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"strings"

	"github.com/joho/godotenv"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"github.com/RenzIP/Graphic-Diagram-Online/config"
	"github.com/RenzIP/Graphic-Diagram-Online/db"
)

const (
	adminID    = "00000000-0000-0000-0000-00000000e210"
	adminEmail = "gradiol-e2e-admin@example.invalid"
	adminName  = "GradiOl E2E Admin"
	adminUser  = "gradiol_e2e_admin"
)

// localDatabaseURLGuard menolak URL yang bukan database lokal development.
// host remote (termasuk host Supabase produksi/8080) ditolak sebelum koneksi
// dibuka, jadi tidak ada kemungkinan seed menulis ke lingkungan lain.
func localDatabaseURLGuard(raw string) error {
	if strings.TrimSpace(raw) == "" {
		return fmt.Errorf("URL database kosong; seed admin hanya boleh memakai database lokal")
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("URL database tidak valid")
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "postgres" && scheme != "postgresql" {
		return fmt.Errorf("seed admin hanya menerima skema postgres atau postgresql")
	}
	host := strings.ToLower(parsed.Hostname())
	if host != "localhost" && host != "127.0.0.1" {
		return fmt.Errorf("seed admin hanya boleh memakai database lokal (localhost atau 127.0.0.1)")
	}
	// Backend 8080/produksi memakai host terkelola dan nama database postgres.
	// Kalau URI lokal dibuat sebagai terowongan ke database itu, tetap tolak.
	if strings.Trim(parsed.Path, "/") == "postgres" && parsed.Port() == "5432" {
		return fmt.Errorf("seed admin menolak URL database produksi/8080")
	}
	return nil
}

// resolveAdminPassword mengambil kata sandi hanya dari lingkungan proses atau
// berkas .env.e2e.backend yang git-ignored. Nilainya tidak pernah dikembalikan
// dalam bentuk teks galat dan tidak pernah dicetak.
func resolveAdminPassword() (string, error) {
	if password := os.Getenv("E2E_ADMIN_PASSWORD"); password != "" {
		return password, nil
	}
	for _, path := range []string{
		".env.e2e.backend",
		"../Graphic-Diagram-Online-Frontend/.env.e2e.backend",
		"../.env.e2e.backend",
	} {
		if _, err := os.Stat(path); err != nil {
			continue
		}
		values, err := godotenv.Read(path)
		if err != nil {
			return "", fmt.Errorf("gagal membaca berkas lingkungan uji lokal")
		}
		if password := values["E2E_ADMIN_PASSWORD"]; password != "" {
			return password, nil
		}
	}
	return "", fmt.Errorf("E2E_ADMIN_PASSWORD wajib diisi untuk seed admin dev")
}

func seedAdmin(ctx context.Context, database *gorm.DB, hash string) error {
	var existingID string
	err := database.WithContext(ctx).
		Raw(`select id::text from user_profiles where lower(email) = lower(?)`, adminEmail).
		Scan(&existingID).Error
	if err == nil && existingID != "" && existingID != adminID {
		return fmt.Errorf("email admin uji sudah dipakai akun lain; hentikan seed")
	}
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return fmt.Errorf("cek email admin uji gagal: %w", err)
	}

	return database.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`insert into user_profiles
			(id, username, password, role, email, full_name, provider, status, created_at, updated_at)
			values (?, ?, ?, 'admin', ?, ?, 'local', 'active', now(), now())
			on conflict (id) do nothing`,
			adminID, adminUser, hash, adminEmail, adminName).Error; err != nil {
			return fmt.Errorf("buat akun admin uji gagal: %w", err)
		}
		// Idempoten: baris lama tidak ditimpa kata sandinya; hanya peran yang
		// dipastikan admin untuk ID dan email uji ini.
		if err := tx.Exec(`update user_profiles
			set role = 'admin', updated_at = now()
			where id = ? and lower(email) = lower(?) and role <> 'admin'`,
			adminID, adminEmail).Error; err != nil {
			return fmt.Errorf("pastikan peran admin uji gagal: %w", err)
		}
		return nil
	})
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("muat konfigurasi gagal: %w", err)
	}
	if err := localDatabaseURLGuard(cfg.DatabaseURL); err != nil {
		return err
	}
	password, err := resolveAdminPassword()
	if err != nil {
		return err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hash kata sandi uji gagal")
	}

	database, err := db.Connect(cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("hubung ke database lokal gagal")
	}
	defer db.Disconnect(database)

	if err := seedAdmin(context.Background(), database, string(hash)); err != nil {
		return err
	}
	fmt.Println("Akun admin uji siap di database lokal. Kata sandi tidak ditampilkan atau disimpan.")
	fmt.Println("Menjalankan ulang perintah ini aman: data akun lain tidak diubah.")
	return nil
}

func main() {
	if err := run(); err != nil {
		log.Fatalf("seed admin dev: %v", err)
	}
}
