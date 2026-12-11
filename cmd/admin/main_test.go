package main

import (
	"bytes"
	"context"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AmeenKhan12345/Eventrail/internal/account"
	"github.com/AmeenKhan12345/Eventrail/internal/auth"
	"github.com/AmeenKhan12345/Eventrail/internal/platform/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	testDBURL string
	testPool  *pgxpool.Pool
)

func TestMain(m *testing.M) {
	testDBURL = os.Getenv("TEST_DATABASE_URL")
	if testDBURL == "" {
		log.Fatal("TEST_DATABASE_URL is required")
	}
	root, err := moduleRoot()
	if err != nil {
		log.Fatal(err)
	}
	if err := os.Chdir(root); err != nil {
		log.Fatal(err)
	}
	if err := os.Setenv("RUN_MIGRATIONS", "true"); err != nil {
		log.Fatal(err)
	}
	if err := postgres.RunMigrations(testDBURL); err != nil {
		log.Fatal(err)
	}
	testPool, err = postgres.NewPool(context.Background(), testDBURL)
	if err != nil {
		log.Fatal(err)
	}
	code := m.Run()
	testPool.Close()
	os.Exit(code)
}

func TestPromoteAndDemoteOperator(t *testing.T) {
	truncateUsers(t)
	seedUser(t, "admin-cli@example.com")

	var stdout, stderr bytes.Buffer
	code := run([]string{"promote-operator", "--email", "Admin-CLI@example.com"}, &stdout, &stderr, testDBURL)
	if code != 0 {
		t.Fatalf("promote exit = %d stderr %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "promoted admin-cli@example.com to operator") {
		t.Fatalf("stdout = %q", stdout.String())
	}
	assertOperator(t, "admin-cli@example.com", true)

	stdout.Reset()
	stderr.Reset()
	code = run([]string{"demote-operator", "--email", "admin-cli@example.com"}, &stdout, &stderr, testDBURL)
	if code != 0 {
		t.Fatalf("demote exit = %d stderr %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "demoted admin-cli@example.com from operator") {
		t.Fatalf("stdout = %q", stdout.String())
	}
	assertOperator(t, "admin-cli@example.com", false)
}

func TestPromoteUnknownEmail(t *testing.T) {
	truncateUsers(t)
	var stdout, stderr bytes.Buffer
	code := run([]string{"promote-operator", "--email", "missing@example.com"}, &stdout, &stderr, testDBURL)
	if code != 1 {
		t.Fatalf("exit = %d", code)
	}
	if !strings.Contains(stderr.String(), `no user with email "missing@example.com"`) {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func truncateUsers(t *testing.T) {
	t.Helper()
	if _, err := testPool.Exec(context.Background(), `TRUNCATE tenants CASCADE`); err != nil {
		t.Fatalf("truncate: %v", err)
	}
}

func seedUser(t *testing.T, email string) {
	t.Helper()
	hash, err := auth.HashPassword("password123")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	store := account.NewStore(testPool)
	_, _, err = store.CreateOwnerWithTenant(context.Background(), "CLI Co", strings.ToLower(email), hash)
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
}

func assertOperator(t *testing.T, email string, want bool) {
	t.Helper()
	var got bool
	err := testPool.QueryRow(context.Background(), `
		SELECT is_operator FROM users WHERE email = $1
	`, strings.ToLower(email)).Scan(&got)
	if err != nil {
		t.Fatalf("select: %v", err)
	}
	if got != want {
		t.Fatalf("is_operator = %v, want %v", got, want)
	}
}

func moduleRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", os.ErrNotExist
		}
		dir = parent
	}
}
