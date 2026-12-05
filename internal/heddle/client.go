// Package heddle spricht mit der heddle-CLI. Die Oberfläche liest und
// schreibt ausschließlich über dieses Programm; die Ablage selbst bleibt
// unangetastet.
package heddle

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// DefaultTimeout gilt für lesende Aufrufe.
const DefaultTimeout = 30 * time.Second

// Error beschreibt einen fehlgeschlagenen heddle-Aufruf.
type Error struct {
	Args     []string
	ExitCode int
	Stderr   string
	Err      error
}

func (e *Error) Error() string {
	text := strings.TrimSpace(e.Stderr)
	if text == "" && e.Err != nil {
		text = e.Err.Error()
	}
	if text == "" {
		text = "heddle ist fehlgeschlagen"
	}
	return text
}

func (e *Error) Unwrap() error { return e.Err }

// Client führt heddle-Aufrufe aus.
type Client struct {
	// Bin ist der Pfad des heddle-Programms.
	Bin string
	// Env überschreibt die Umgebung; nil erbt os.Environ.
	Env []string
	// Dir ist das Arbeitsverzeichnis; leer erbt den aktuellen Ordner.
	Dir string
	// Timeout gilt für einen Aufruf.
	Timeout time.Duration
	// Prefix sind Argumente vor den eigentlichen Argumenten (Tests).
	Prefix []string
}

// Run führt `heddle args…` aus und liefert stdout.
func (c *Client) Run(ctx context.Context, args ...string) ([]byte, error) {
	if c == nil || c.Bin == "" {
		return nil, errors.New("heddle-Programm nicht gefunden")
	}
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	full := append([]string{}, c.Prefix...)
	full = append(full, args...)
	cmd := exec.CommandContext(runCtx, c.Bin, full...)
	if c.Env != nil {
		cmd.Env = c.Env
	}
	if c.Dir != "" {
		cmd.Dir = c.Dir
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return stdout.Bytes(), &Error{
				Args: args, ExitCode: exit.ExitCode(),
				Stderr: strings.TrimSpace(stderr.String()), Err: err,
			}
		}
		return stdout.Bytes(), &Error{Args: args, Err: err}
	}
	return stdout.Bytes(), nil
}

// JSON führt einen Aufruf aus und dekodiert die Ausgabe typisiert.
func (c *Client) JSON(ctx context.Context, out any, args ...string) error {
	data, err := c.Run(ctx, args...)
	if err != nil {
		return err
	}
	text := bytes.TrimSpace(data)
	if len(text) == 0 {
		return fmt.Errorf("heddle %s lieferte kein JSON", strings.Join(args, " "))
	}
	if err := json.Unmarshal(text, out); err != nil {
		return fmt.Errorf("heddle %s lieferte kein gültiges JSON: %w", strings.Join(args, " "), err)
	}
	return nil
}

// Version ruft `heddle --version` ab.
func (c *Client) Version(ctx context.Context) (string, error) {
	data, err := c.Run(ctx, "--version")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(data)), nil
}

// EnvFor ergänzt HEDDLE_BIN für ein Kindprogramm.
func EnvFor(bin string) []string {
	env := os.Environ()
	out := make([]string, 0, len(env)+1)
	for _, item := range env {
		if strings.HasPrefix(item, "HEDDLE_BIN=") {
			continue
		}
		out = append(out, item)
	}
	return append(out, "HEDDLE_BIN="+bin)
}
