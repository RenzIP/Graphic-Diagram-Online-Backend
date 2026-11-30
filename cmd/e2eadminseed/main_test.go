package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestLocalDatabaseURLGuard(t *testing.T) {
	tests := []struct {
		name    string
		url     string
		wantErr bool
	}{
		{"lokal localhost", "postgres://u@localhost:5432/gradiol", false},
		{"lokal 127", "postgresql://u@127.0.0.1:15432/gradiol_verify", false},
		{"host produksi ditolak", "postgres://u@aws-1-ap-southeast-1.pooler.supabase.com:5432/postgres", true},
		{"host jaringan ditolak", "postgres://u@192.168.1.10:5432/gradiol", true},
		{"skema bukan postgres ditolak", "http://localhost:5432/gradiol", true},
		{"database produksi lewat port lokal ditolak", "postgres://u@localhost:5432/postgres", true},
		{"kosong ditolak", "", true},
		{"rusak ditolak", "postgres://%zz", true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := localDatabaseURLGuard(test.url)
			if test.wantErr && err == nil {
				t.Fatal("URL berbahaya diterima")
			}
			if !test.wantErr && err != nil {
				t.Fatalf("URL lokal ditolak: %v", err)
			}
			if err != nil && test.url != "" && strings.Contains(err.Error(), test.url) {
				t.Fatal("pesan galat membocorkan URL database")
			}
		})
	}
}

func TestAdminIDDoesNotCollideWithExistingSeed(t *testing.T) {
	reserved := []string{
		"00000000-0000-0000-0000-00000000e201",
		"00000000-0000-0000-0000-00000000e202",
		"00000000-0000-0000-0000-00000000e203",
		"00000000-0000-0000-0000-00000000e204",
	}
	if !strings.HasSuffix(adminID, "e210") {
		t.Fatalf("ID admin uji tidak deterministik: %q", adminID)
	}
	for _, id := range reserved {
		if adminID == id {
			t.Fatal("ID admin uji bentrok dengan seed lama")
		}
	}
}

func TestResolveAdminPasswordPrefersEnvironment(t *testing.T) {
	envValue := uuid.NewString()
	fileValue := uuid.NewString()
	temp := t.TempDir()
	if err := os.WriteFile(filepath.Join(temp, ".env.e2e.backend"), []byte(fmt.Sprintf("E2E_ADMIN_PASSWORD=%s\n", fileValue)), 0o600); err != nil {
		t.Fatal(err)
	}
	chdirTemp(t, temp)
	t.Setenv("E2E_ADMIN_PASSWORD", envValue)

	got, err := resolveAdminPassword()
	if err != nil {
		t.Fatalf("kata sandi lingkungan ditolak: %v", err)
	}
	if got != envValue || got == fileValue {
		t.Fatal("nilai lingkungan tidak menjadi prioritas")
	}
	if strings.Contains(fmt.Sprint(err), envValue) {
		t.Fatal("galat membocorkan kata sandi")
	}
}

func TestResolveAdminPasswordFromFile(t *testing.T) {
	fileValue := uuid.NewString()
	temp := t.TempDir()
	if err := os.WriteFile(filepath.Join(temp, ".env.e2e.backend"), []byte(fmt.Sprintf("E2E_ADMIN_PASSWORD=%s\n", fileValue)), 0o600); err != nil {
		t.Fatal(err)
	}
	chdirTemp(t, temp)
	t.Setenv("E2E_ADMIN_PASSWORD", "")

	got, err := resolveAdminPassword()
	if err != nil {
		t.Fatalf("kata sandi dari berkas uji ditolak: %v", err)
	}
	if got != fileValue {
		t.Fatal("kata sandi berkas tidak terbaca")
	}
}

func TestResolveAdminPasswordMissing(t *testing.T) {
	chdirTemp(t, t.TempDir())
	t.Setenv("E2E_ADMIN_PASSWORD", "")

	if _, err := resolveAdminPassword(); err == nil {
		t.Fatal("seed harus menolak bila kata sandi tidak disediakan")
	} else if strings.Contains(err.Error(), "E2E_ADMIN_PASSWORD=") {
		t.Fatal("galat membocorkan bentuk penugasan kata sandi")
	}
}

func chdirTemp(t *testing.T, dir string) {
	t.Helper()
	previous, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.Chdir(previous)
	})
}
