package heddle

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// LocateOptions steuert die Suche nach dem heddle-Programm. Die Nullwerte
// stehen für die echte Umgebung; Tests setzen die Felder.
type LocateOptions struct {
	Explicit   string
	Getenv     func(string) string
	GOOS       string
	Executable string
	LookPath   func(string) (string, error)
	Stat       func(string) (os.FileInfo, error)
	HomeDir    func() (string, error)
}

// Locate findet das heddle-Programm in fester Reihenfolge: --heddle,
// HEDDLE_BIN, neben heddle-tui, bekannte Installationsorte, PATH.
func Locate(opts LocateOptions) (string, error) {
	if opts.Getenv == nil {
		opts.Getenv = os.Getenv
	}
	if opts.GOOS == "" {
		opts.GOOS = runtime.GOOS
	}
	if opts.Stat == nil {
		opts.Stat = os.Stat
	}
	if opts.LookPath == nil {
		opts.LookPath = exec.LookPath
	}
	if opts.HomeDir == nil {
		opts.HomeDir = os.UserHomeDir
	}
	if opts.Executable == "" {
		if exe, err := os.Executable(); err == nil {
			opts.Executable = exe
		}
	}
	name := "heddle"
	if opts.GOOS == "windows" {
		name = "heddle.exe"
	}

	check := func(path string) (string, bool) {
		if path == "" {
			return "", false
		}
		if !strings.ContainsAny(path, `/\`) {
			if found, err := opts.LookPath(path); err == nil {
				return found, true
			}
			return "", false
		}
		info, err := opts.Stat(path)
		if err != nil || info.IsDir() {
			return "", false
		}
		return path, true
	}

	if explicit := strings.TrimSpace(opts.Explicit); explicit != "" {
		if path, ok := check(explicit); ok {
			return path, nil
		}
		return "", fmt.Errorf("heddle unter --heddle nicht gefunden: %s", explicit)
	}
	if env := strings.TrimSpace(opts.Getenv("HEDDLE_BIN")); env != "" {
		if path, ok := check(env); ok {
			return path, nil
		}
		return "", fmt.Errorf("HEDDLE_BIN zeigt auf kein ausführbares Programm: %s", env)
	}

	var candidates []string
	if opts.Executable != "" {
		candidates = append(candidates, filepath.Join(filepath.Dir(opts.Executable), name))
	}
	if opts.GOOS == "windows" {
		if local := strings.TrimSpace(opts.Getenv("LOCALAPPDATA")); local != "" {
			candidates = append(candidates, filepath.Join(local, "Programs", "heddle", name))
		}
	} else if home, err := opts.HomeDir(); err == nil {
		candidates = append(candidates,
			filepath.Join(home, ".local", "bin", name),
			"/opt/homebrew/bin/"+name,
			"/usr/local/bin/"+name,
			"/usr/bin/"+name,
		)
	}
	for _, candidate := range candidates {
		if path, ok := check(candidate); ok {
			return path, nil
		}
	}
	if path, err := opts.LookPath(name); err == nil {
		return path, nil
	}
	if opts.GOOS == "windows" {
		return "", errors.New("heddle.exe wurde nicht gefunden " +
			"(gesucht: HEDDLE_BIN, neben heddle-tui, %LOCALAPPDATA%\\Programs\\heddle\\heddle.exe, PATH)")
	}
	return "", errors.New("heddle wurde nicht gefunden " +
		"(gesucht: HEDDLE_BIN, neben heddle-tui, ~/.local/bin, /opt/homebrew/bin, /usr/local/bin, /usr/bin, PATH)")
}
