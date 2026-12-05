//go:build integration

package tui

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/thilob97/heddle-tui/internal/heddle"
)

// TestIntegrationGegenEchtesHeddle prüft die Lesepfade gegen ein echtes
// heddle. Der Pfad kommt aus HEDDLE_BIN; die CI baut ihn aus thilob97/heddle.
func TestIntegrationGegenEchtesHeddle(t *testing.T) {
	bin := os.Getenv("HEDDLE_BIN")
	if bin == "" {
		t.Skip("HEDDLE_BIN fehlt; Integrationstest übersprungen")
	}
	home := t.TempDir()
	userHome := t.TempDir()
	repo := t.TempDir()
	env := append(os.Environ(),
		"HEDDLE_HOME="+home,
		"HOME="+userHome,
		"HEDDLE_TICK_AUTOSTART=0",
	)
	client := &heddle.Client{Bin: bin, Env: env, Timeout: 30 * time.Second}
	ctx := context.Background()

	runGit(t, repo, "init", "-q", "-b", "main")
	runGit(t, repo, "config", "user.name", "Test")
	runGit(t, repo, "config", "user.email", "test@example.com")
	writeFile(t, filepath.Join(repo, "a.txt"), "hallo\n")
	runGit(t, repo, "add", "a.txt")
	runGit(t, repo, "commit", "-qm", "Anfang")

	if _, err := client.Run(ctx, "migrate"); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if _, err := client.Run(ctx, "new", "Erstes Ticket", "--repo", repo, "--no-wake"); err != nil {
		t.Fatalf("new: %v", err)
	}

	if err := heddle.EnsureVersion(ctx, client, heddle.MinimumVersion); err != nil {
		t.Fatalf("Version: %v", err)
	}
	catalog, err := LoadCatalog(ctx, client)
	if err != nil || len(catalog) == 0 {
		t.Fatalf("Katalog: %v (%d)", err, len(catalog))
	}

	source := NewCLISource(client)
	defer source.Close()
	snapshot, err := source.Load(ctx)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(snapshot.Index.Tickets) != 1 || snapshot.Index.Tickets[0].Title != "Erstes Ticket" {
		t.Fatalf("Tickets = %+v", snapshot.Index.Tickets)
	}
	if snapshot.Rev == 0 {
		t.Fatal("Rev fehlt")
	}

	ticket, err := source.LoadTicket(ctx, "T-1")
	if err != nil {
		t.Fatalf("Ticket: %v", err)
	}
	if ticket.ID != "T-1" || ticket.Status != "draft" {
		t.Fatalf("Ticket = %+v", ticket)
	}
	extras, err := source.LoadDetailExtras(ctx, "T-1", time.Now().UnixMilli())
	if err != nil {
		t.Fatalf("Zusatzdaten: %v", err)
	}
	if len(extras.Events) == 0 {
		t.Fatal("Ereignisse fehlen")
	}
	if extras.EventsErr != nil {
		t.Fatalf("Ereignisse: %v", extras.EventsErr)
	}

	// Eine neue Ablagezeile muss die Revision über die Dateiwache bewegen.
	before := source.rev
	if _, err := client.Run(ctx, "new", "Zweites Ticket", "--repo", repo, "--no-wake"); err != nil {
		t.Fatalf("new: %v", err)
	}
	if _, err := source.Rev(ctx); err != nil {
		t.Fatalf("Rev: %v", err)
	}
	if source.rev == before {
		t.Fatal("Rev blieb nach neuem Ticket gleich")
	}
	snapshot, err = source.Load(ctx)
	if err != nil || len(snapshot.Index.Tickets) != 2 {
		t.Fatalf("zweiter Load = %+v, %v", snapshot.Index.Tickets, err)
	}

	theme := NewTheme(false)
	model := NewModel(Options{
		Source: source, Catalog: catalog, Theme: &theme,
		Now: time.Now, PollInterval: time.Hour,
	})
	model.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	_, cmd := model.Update(model.loadIndexCmd()())
	runCommand(t, model, cmd)
	_, cmd = model.Update(keyRunes("3"))
	runCommand(t, model, cmd)
	if view := model.View(); !strings.Contains(view, "Zweites Ticket") {
		t.Fatalf("Ticket fehlt in der Ansicht:\n%s", view)
	}
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.com",
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}
