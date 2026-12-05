package heddle

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestParseVersion(t *testing.T) {
	cases := map[string]Version{
		"heddle v0.8.0 · 2026-12-02 · 8b5b88a": {Major: 0, Minor: 8, Patch: 0, Text: "0.8.0"},
		"v1.2.3":                               {Major: 1, Minor: 2, Patch: 3, Text: "1.2.3"},
		"heddle v0.9.0-rc1":                    {Major: 0, Minor: 9, Patch: 0, Text: "0.9.0-rc1"},
	}
	for text, want := range cases {
		got, ok := ParseVersion(text)
		if !ok || got.Major != want.Major || got.Minor != want.Minor ||
			got.Patch != want.Patch || got.Text != want.Text {
			t.Fatalf("ParseVersion(%q) = %+v, %v", text, got, ok)
		}
	}
	if _, ok := ParseVersion("heddle dev"); ok {
		t.Fatal("unbekannte Fassung wurde gelesen")
	}
}

func TestLocateReihenfolge(t *testing.T) {
	home := t.TempDir()
	local := filepath.Join(home, ".local", "bin", "heddle")
	explicit := filepath.Join(t.TempDir(), "eigenes-heddle")
	if err := os.MkdirAll(filepath.Dir(local), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{local, explicit} {
		if err := os.WriteFile(path, []byte("x"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	opts := LocateOptions{
		GOOS:     "darwin",
		HomeDir:  func() (string, error) { return home, nil },
		Getenv:   func(string) string { return "" },
		LookPath: func(string) (string, error) { return "", os.ErrNotExist },
	}
	if got, err := Locate(opts); err != nil || got != local {
		t.Fatalf("Locate = %q, %v", got, err)
	}
	opts.Explicit = explicit
	if got, err := Locate(opts); err != nil || got != explicit {
		t.Fatalf("Locate mit --heddle = %q, %v", got, err)
	}
	opts.Explicit = ""
	opts.Getenv = func(key string) string {
		if key == "HEDDLE_BIN" {
			return explicit
		}
		return ""
	}
	if got, err := Locate(opts); err != nil || got != explicit {
		t.Fatalf("Locate mit HEDDLE_BIN = %q, %v", got, err)
	}
}

func TestEnsureVersionMitErsatzHeddle(t *testing.T) {
	client := &Client{
		Bin:     os.Args[0],
		Prefix:  []string{"-test.run=TestVersionHelperProcess", "--"},
		Env:     append(os.Environ(), "HEDDLE_VERSION_HELPER=1"),
		Timeout: 5 * time.Second,
	}
	ctx := context.Background()
	if err := EnsureVersion(ctx, client, MinimumVersion); err != nil {
		t.Fatalf("aktuelle Fassung abgelehnt: %v", err)
	}
	client.Env = append(os.Environ(), "HEDDLE_VERSION_HELPER=1", "HEDDLE_VERSION_TEXT=heddle v0.7.1")
	if err := EnsureVersion(ctx, client, MinimumVersion); err == nil {
		t.Fatal("alte Fassung akzeptiert")
	}
	client.Env = append(os.Environ(), "HEDDLE_VERSION_HELPER=1", "HEDDLE_VERSION_CODE=1", "HEDDLE_VERSION_STDERR=kaputt")
	if err := EnsureVersion(ctx, client, MinimumVersion); err == nil {
		t.Fatal("fehlendes heddle akzeptiert")
	}
}

// TestVersionHelperProcess antwortet auf `--version` wie heddle.
func TestVersionHelperProcess(t *testing.T) {
	if os.Getenv("HEDDLE_VERSION_HELPER") != "1" {
		return
	}
	if text := os.Getenv("HEDDLE_VERSION_TEXT"); text != "" {
		os.Stdout.WriteString(text + "\n")
	} else {
		os.Stdout.WriteString("heddle v0.8.0 · test\n")
	}
	if code := os.Getenv("HEDDLE_VERSION_CODE"); code != "" {
		value, _ := strconv.Atoi(code)
		os.Stderr.WriteString(os.Getenv("HEDDLE_VERSION_STDERR") + "\n")
		os.Exit(value)
	}
	os.Exit(0)
}
