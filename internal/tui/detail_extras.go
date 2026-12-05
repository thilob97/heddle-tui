// Zusatzdaten des Ticketdetails: Ereignisse aus `events`, Änderungen aus
// `diff`, Subagenten aus `subagents`. Alles läuft über die heddle-CLI; die
// Oberfläche schreibt nie.
package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	tea "github.com/charmbracelet/bubbletea"
)

// DetailExtras bündelt die Daten, die nicht im Ticket-Lesemodell stehen.
type DetailExtras struct {
	ID string

	Events    []EventItem
	EventsErr error

	Diff    *DiffSummary
	DiffErr error

	Sessions    []SubagentEntry
	SessionsErr error
}

// EventItem ist eine Zeile der Ereignistabelle.
type EventItem struct {
	At     int64  `json:"at"`
	Kind   string `json:"kind"`
	Ticket string `json:"ticket"`
	Actor  string `json:"actor"`
	Target string `json:"target"`
	Text   string `json:"text"`
	Reason string `json:"reason"`
}

// DiffSummary ist die Zusammenschau aus `diff ID --json`.
type DiffSummary struct {
	ID        string       `json:"id"`
	Base      string       `json:"base"`
	Branch    string       `json:"branch"`
	Head      string       `json:"head"`
	MergeBase string       `json:"merge_base"`
	Files     []DiffFile   `json:"files"`
	Commits   []DiffCommit `json:"commits"`
}

// DiffFile ist eine geänderte Datei.
type DiffFile struct {
	Path    string `json:"path"`
	Added   int    `json:"added"`
	Deleted int    `json:"deleted"`
	Binary  bool   `json:"binary"`
}

// DiffCommit ist ein Commit des Ticketbranches.
type DiffCommit struct {
	Hash    string `json:"hash"`
	Short   string `json:"short"`
	Subject string `json:"subject"`
	Author  string `json:"author"`
	At      string `json:"at"`
}

// extrasLoadedMsg bringt die Zusatzdaten eines Tickets.
type extrasLoadedMsg struct {
	id     string
	extras *DetailExtras
	err    error
}

// diffFileMsg bringt den Text einer einzelnen Diff-Datei.
type diffFileMsg struct {
	id   string
	path string
	text string
	err  error
}

// diffMainMsg bringt den Text einer Diff-Datei für den Diff-Reiter.
type diffMainMsg struct {
	id   string
	path string
	text string
	err  error
}

// openDoneMsg meldet das Öffnen eines Anhangs mit dem Systemöffner.
type openDoneMsg struct {
	path string
	err  error
}

// detailExtrasSource ist die optionale Fähigkeit einer Datenquelle, die
// Zusatzdaten zu liefern. Eine reine Source bleibt gültig; das Detail zeigt
// dann nur das Lesemodell.
type detailExtrasSource interface {
	LoadDetailExtras(ctx context.Context, id string, now int64) (DetailExtras, error)
}

// detailDiffSource liefert den Text einer Diff-Datei.
type detailDiffSource interface {
	LoadDiffFile(ctx context.Context, id, path string) (string, error)
}

// LoadDetailExtras liest Ereignisse, Änderungen und Subagenten. Fehler
// einzelner Bereiche bleiben im Ergebnis sichtbar, damit die übrigen
// Abschnitte trotzdem erscheinen.
func (s *CLISource) LoadDetailExtras(ctx context.Context, id string, now int64) (DetailExtras, error) {
	extras := DetailExtras{ID: id}
	if err := ctx.Err(); err != nil {
		return extras, err
	}

	var events []EventItem
	if err := s.client.JSON(ctx, &events, "events", id, "--json"); err != nil {
		extras.EventsErr = err
	} else {
		extras.Events = events
	}

	var diff DiffSummary
	if err := s.client.JSON(ctx, &diff, "diff", id, "--json"); err != nil {
		extras.DiffErr = err
	} else {
		extras.Diff = &diff
	}

	var entries []SubagentEntry
	if err := s.client.JSON(ctx, &entries, "subagents", id, "--json"); err != nil {
		extras.SessionsErr = err
	} else {
		extras.Sessions = entries
	}
	return extras, nil
}

// LoadDiffFile liest eine Datei aus dem Ticketdiff über
// `heddle diff ID --json --file=PATH`.
func (s *CLISource) LoadDiffFile(ctx context.Context, id, path string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	var payload struct {
		Path string `json:"path"`
		Diff string `json:"diff"`
	}
	if err := s.client.JSON(ctx, &payload, "diff", id, "--json", "--file="+path); err != nil {
		return "", err
	}
	return payload.Diff, nil
}

// loadExtrasCmd liest die Zusatzdaten, wenn die Quelle sie kennt.
func (m *Model) loadExtrasCmd(id string) tea.Cmd {
	source, ok := m.source.(detailExtrasSource)
	if !ok || source == nil {
		return nil
	}
	if m.detail != nil {
		m.detail.ExtrasLoading = true
		m.detail.ExtrasErr = nil
	}
	ctx, now := m.ctx, m.now().UnixMilli()
	return func() tea.Msg {
		extras, err := source.LoadDetailExtras(ctx, id, now)
		if err != nil {
			return extrasLoadedMsg{id: id, err: err}
		}
		return extrasLoadedMsg{id: id, extras: &extras}
	}
}

// detailLoadCmds lädt Lesemodell und Zusatzdaten zusammen.
func (m *Model) detailLoadCmds() tea.Cmd {
	if m.detail == nil {
		return nil
	}
	cmds := []tea.Cmd{m.loadTicketCmd(m.detail.ID), m.loadExtrasCmd(m.detail.ID)}
	return tea.Batch(cmds...)
}

// loadDiffFileCmd liest eine Diff-Datei im Hintergrund.
func (m *Model) loadDiffFileCmd(path string) tea.Cmd {
	source, ok := m.source.(detailDiffSource)
	if !ok || source == nil || m.detail == nil {
		m.setToast("Diff nicht verfügbar", true)
		return nil
	}
	ctx, id := m.ctx, m.detail.ID
	return func() tea.Msg {
		text, err := source.LoadDiffFile(ctx, id, path)
		return diffFileMsg{id: id, path: path, text: text, err: err}
	}
}

// selectDiffFile lädt die ausgewählte Datei in den Diff-Reiter.
func (m *Model) selectDiffFile() tea.Cmd {
	if m.detail == nil || m.detail.Extras == nil || m.detail.Extras.Diff == nil {
		return nil
	}
	files := m.detail.Extras.Diff.Files
	if len(files) == 0 {
		m.detail.DiffPath = ""
		m.detail.DiffText = ""
		return nil
	}
	m.diffCursor = clampInt(m.diffCursor, 0, len(files)-1)
	path := files[m.diffCursor].Path
	if path == m.detail.DiffPath && m.detail.DiffText != "" && m.detail.DiffErr == nil {
		return nil
	}
	m.detail.DiffPath = path
	m.detail.DiffText = ""
	m.detail.DiffErr = nil
	m.detail.DiffLoading = true
	m.detail.mainCacheKey = ""
	return m.loadDiffMainCmd(path)
}

// loadDiffMainCmd liest eine Diff-Datei für den Diff-Reiter.
func (m *Model) loadDiffMainCmd(path string) tea.Cmd {
	source, ok := m.source.(detailDiffSource)
	if !ok || source == nil || m.detail == nil {
		if m.detail != nil {
			m.detail.DiffLoading = false
			m.detail.DiffErr = errors.New("Diff nicht verfügbar")
		}
		return nil
	}
	ctx, id := m.ctx, m.detail.ID
	return func() tea.Msg {
		text, err := source.LoadDiffFile(ctx, id, path)
		return diffMainMsg{id: id, path: path, text: text, err: err}
	}
}

// openPathCmd öffnet einen Anhang mit dem Systemöffner.
func openPathCmd(path string) tea.Cmd {
	return func() tea.Msg {
		command, args, err := openerCommand(path)
		if err != nil {
			return openDoneMsg{path: path, err: err}
		}
		cmd := exec.Command(command, args...)
		if err := cmd.Start(); err != nil {
			return openDoneMsg{path: path, err: err}
		}
		_ = cmd.Process.Release()
		return openDoneMsg{path: path}
	}
}

// openerCommand liefert den Öffner des Systems.
func openerCommand(path string) (string, []string, error) {
	if _, err := os.Stat(path); err != nil {
		return "", nil, fmt.Errorf("Datei fehlt: %s", path)
	}
	switch runtime.GOOS {
	case "darwin":
		return "open", []string{path}, nil
	case "windows":
		return "rundll32", []string{"url.dll,FileProtocolHandler", path}, nil
	default:
		if _, err := exec.LookPath("xdg-open"); err == nil {
			return "xdg-open", []string{path}, nil
		}
		return "", nil, fmt.Errorf("kein Öffner gefunden")
	}
}

// resolveAttachmentPath sucht den Anhang, wenn der gespeicherte Pfad relativ
// ist, im Worktree und im Repo.
func (m *Model) resolveAttachmentPath(path string) string {
	path = expandHome(path)
	if fileExists(path) {
		return path
	}
	candidates := []string{}
	if m.detail != nil && m.detail.Ticket != nil {
		candidates = append(candidates, m.detail.Ticket.Worktree, m.detail.Ticket.Repo)
	}
	for _, root := range candidates {
		if root == "" {
			continue
		}
		candidate := filepath.Join(root, path)
		if fileExists(candidate) {
			return candidate
		}
	}
	return path
}

func expandHome(path string) string {
	if path == "~" || len(path) >= 2 && path[0] == '~' && (path[1] == '/' || path[1] == '\\') {
		if home, err := os.UserHomeDir(); err == nil {
			if path == "~" {
				return home
			}
			return filepath.Join(home, path[2:])
		}
	}
	return path
}

func fileExists(path string) bool {
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// markChangeViewed merkt eine angesehene Diff-Datei für das Abnahme-Gate.
func (m *Model) markChangeViewed(path string) {
	if m.detail == nil {
		return
	}
	if m.detail.Viewed == nil {
		m.detail.Viewed = map[string]bool{}
	}
	m.detail.Viewed[path] = true
	m.detail.mainCacheKey = ""
}

// changeGate zählt die angesehenen Änderungen. Ist kein Diff bekannt, ist
// das Tor offen; die CLI prüft die Abnahme ohnehin selbst.
func (m *Model) changeGate() (seen, total int, open bool) {
	if m.detail == nil || m.detail.Extras == nil || m.detail.Extras.Diff == nil {
		return 0, 0, true
	}
	for _, file := range m.detail.Extras.Diff.Files {
		total++
		if m.detail.Viewed != nil && m.detail.Viewed[file.Path] {
			seen++
		}
	}
	return seen, total, seen >= total
}
