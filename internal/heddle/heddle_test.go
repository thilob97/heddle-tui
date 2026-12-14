package heddle

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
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

// TestHandshakeLiestVersionJSON prüft den Handshake mit neuem heddle, den
// Rückfall auf --version und die Ablehnungen.
func TestHandshakeLiestVersionJSON(t *testing.T) {
	base := []string{"HEDDLE_VERSION_HELPER=1"}
	client := &Client{
		Bin:     os.Args[0],
		Prefix:  []string{"-test.run=TestVersionHelperProcess", "--"},
		Timeout: 5 * time.Second,
	}
	ctx := context.Background()
	client.Env = append(os.Environ(), append(base,
		`HEDDLE_VERSION_JSON={"version":"v0.9.0","schema":6,"contract":"abcdef0123456789","features":["criteria","version_json"]}`)...)
	info, err := Handshake(ctx, client, MinimumVersion)
	if err != nil || !info.FromJSON || info.Schema != 6 || !info.Has("criteria") || info.ContractShort() != "abcdef012345" {
		t.Fatalf("Handshake = %+v, %v", info, err)
	}
	client.Env = append(os.Environ(), append(base, `HEDDLE_VERSION_JSON={"version":"devel","features":[]}`)...)
	if info, err := Handshake(ctx, client, MinimumVersion); err != nil || info.Has("criteria") {
		t.Fatalf("Entwicklungsstand: %+v, %v", info, err)
	}
	client.Env = append(os.Environ(), append(base, `HEDDLE_VERSION_JSON={"version":"v0.7.0","features":[]}`)...)
	if _, err := Handshake(ctx, client, MinimumVersion); err == nil || !strings.Contains(err.Error(), "heddle tui --install") {
		t.Fatalf("alte Fassung über JSON: %v", err)
	}
	saved := RequiredFeatures
	RequiredFeatures = []string{"zauberei"}
	client.Env = append(os.Environ(), append(base, `HEDDLE_VERSION_JSON={"version":"v0.9.0","features":["criteria"]}`)...)
	_, err = Handshake(ctx, client, MinimumVersion)
	RequiredFeatures = saved
	if err == nil || !strings.Contains(err.Error(), "zauberei") {
		t.Fatalf("fehlende Fähigkeit: %v", err)
	}
	// Altes heddle ohne `version --json`: Rückfall auf --version.
	client.Env = append(os.Environ(), base...)
	info, err = Handshake(ctx, client, MinimumVersion)
	if err != nil || info.FromJSON || info.Version != "0.8.0" || info.Has("criteria") {
		t.Fatalf("Rückfall: %+v, %v", info, err)
	}
}

// TestVersionHelperProcess antwortet auf `--version` wie heddle; mit
// HEDDLE_VERSION_JSON auch auf `version --json`, sonst wie ein altes heddle.
func TestVersionHelperProcess(t *testing.T) {
	if os.Getenv("HEDDLE_VERSION_HELPER") != "1" {
		return
	}
	args := os.Args
	for index, arg := range args {
		if arg == "--" {
			args = args[index+1:]
			break
		}
	}
	if len(args) >= 2 && args[0] == "version" && args[1] == "--json" {
		if text := os.Getenv("HEDDLE_VERSION_JSON"); text != "" {
			os.Stdout.WriteString(text + "\n")
			os.Exit(0)
		}
		os.Stderr.WriteString("Fehler: unbekannte Option: --json\n")
		os.Exit(2)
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
