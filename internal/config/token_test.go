package config

import (
	"errors"
	"os"
	"runtime"
	"testing"

	"github.com/zalando/go-keyring"
)

func isolate(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	for _, k := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(k, dir)
	}
	t.Setenv("CODABLE_TOKEN", "")
}

func TestFileFallback(t *testing.T) {
	isolate(t)
	keyring.MockInitWithError(errors.New("pas de trousseau"))
	if _, err := Save("https://a", "sk_a"); err != nil {
		t.Fatal(err)
	}
	p, _ := filePath()
	info, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("droits %v", info.Mode())
	}
	if got, _ := Load("https://a"); got != "sk_a" {
		t.Fatalf("lu %q", got)
	}
	// Le token d'une adresse ne sort pas pour une autre.
	if _, err := Load("https://b"); !errors.Is(err, ErrNoToken) {
		t.Fatalf("autre adresse : %v", err)
	}
	if err := Delete("https://a"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("fichier encore là")
	}
}

func TestKeyring(t *testing.T) {
	isolate(t)
	keyring.MockInit()
	if _, err := Save("https://a", "sk_a"); err != nil {
		t.Fatal(err)
	}
	p, _ := filePath()
	if _, err := os.Stat(p); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("token aussi écrit dans un fichier")
	}
	if got, _ := Load("https://a"); got != "sk_a" {
		t.Fatalf("lu %q", got)
	}
	t.Setenv("CODABLE_TOKEN", "sk_env")
	if got, _ := Load("https://a"); got != "sk_env" {
		t.Fatalf("CODABLE_TOKEN ignorée : %q", got)
	}
	t.Setenv("CODABLE_TOKEN", "")
	if err := Delete("https://a"); err != nil {
		t.Fatal(err)
	}
	if _, err := Load("https://a"); !errors.Is(err, ErrNoToken) {
		t.Fatalf("après Delete : %v", err)
	}
}
