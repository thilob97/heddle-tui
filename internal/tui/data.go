// Datenzugriff der Oberfläche. Gelesen wird ausschließlich über die
// heddle-CLI; die Ablage wird nie direkt geöffnet. Änderungen erkennt die
// Oberfläche am Stand von heddle.db und heddle.db-wal.
package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/thilob97/heddle-tui/internal/heddle"
)

// ErrTicketNotFound meldet ein fehlendes Ticket.
var ErrTicketNotFound = errors.New("Ticket nicht gefunden")

// safetyPoll ist der längste Abstand zwischen zwei vollständigen Reloads.
const safetyPoll = 10 * time.Second

// Snapshot ist ein gelesener Stand von `list` und `inbox` samt Revision.
type Snapshot struct {
	Index Index
	Rev   int64
}

// Source liefert Lesemodelle und die Revision der Ablage.
type Source interface {
	Load(ctx context.Context) (Snapshot, error)
	Rev(ctx context.Context) (int64, error)
	LoadTicket(ctx context.Context, id string) (*TicketDetail, error)
	Close() error
}

// CLISource liest über `heddle list`, `inbox`, `roster`, `show` und `diff`.
type CLISource struct {
	client *heddle.Client
	now    func() time.Time

	mu        sync.Mutex
	rev       int64
	lastStamp string
	lastLoad  time.Time
	home      string
}

// NewCLISource bindet die heddle-CLI.
func NewCLISource(client *heddle.Client) *CLISource {
	return &CLISource{client: client, now: time.Now, lastLoad: time.Now()}
}

// rosterPayload ist die Ausgabe von `heddle roster --json`.
type rosterPayload struct {
	Agents  []RosterAgent `json:"agents"`
	Teams   []Team        `json:"teams"`
	Fabrics []struct {
		Name string `json:"name"`
	} `json:"fabrics"`
}

// configPayload ist die Ausgabe von `heddle config show --json`.
type configPayload struct {
	Values []struct {
		Key   string `json:"key"`
		Value string `json:"value"`
	} `json:"values"`
}

// Load liest Tickets, Posteingang und Roster über die CLI.
func (s *CLISource) Load(ctx context.Context) (Snapshot, error) {
	// Der Stand vor dem Lesen bleibt die Vergleichsbasis: Änderungen während
	// des Lesens erkennt der nächste Tick und lädt erneut.
	stamp, _ := s.databaseStamp(ctx)

	var tickets []TicketEntry
	if err := s.client.JSON(ctx, &tickets, "list", "--json"); err != nil {
		return Snapshot{}, err
	}
	var inbox []InboxEntry
	if err := s.client.JSON(ctx, &inbox, "inbox", "--json"); err != nil {
		return Snapshot{}, err
	}
	index := Index{Tickets: tickets, Inbox: inbox}

	var roster rosterPayload
	// Eine frische Ablage ohne Roster ist kein Fehler; `roster` meldet ihn.
	if err := s.client.JSON(ctx, &roster, "roster", "--json"); err == nil {
		index.Roster = roster.Agents
		index.Teams = roster.Teams
		for _, fabric := range roster.Fabrics {
			if name := strings.TrimSpace(fabric.Name); name != "" {
				index.Fabrics = append(index.Fabrics, name)
			}
		}
		// `list --json` lässt Team und Fabric leer; sie gehören zum Roster.
		applyTeams(index.Tickets, roster.Teams)
	}

	var status autopilotStatus
	if err := s.client.JSON(ctx, &status, "autopilot", "status", "--json"); err == nil {
		index.Paused = status.State == "paused"
	}

	s.mu.Lock()
	s.lastStamp = stamp
	s.lastLoad = s.now()
	if s.rev == 0 {
		s.rev = 1
	}
	rev := s.rev
	s.mu.Unlock()
	return Snapshot{Index: index, Rev: rev}, nil
}

// Rev liefert eine bei jeder Änderung steigende Revision. Grundlage sind
// Größe und Änderungszeit von heddle.db und heddle.db-wal; spätestens nach
// zehn Sekunden erzwingt ein Sicherheitslauf ein Neuladen.
func (s *CLISource) Rev(ctx context.Context) (int64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	stamp, _ := s.databaseStamp(ctx)
	s.mu.Lock()
	defer s.mu.Unlock()
	changed := false
	if stamp != s.lastStamp {
		s.lastStamp = stamp
		changed = true
	}
	if s.now().Sub(s.lastLoad) >= safetyPoll {
		changed = true
		s.lastLoad = s.now()
	}
	if changed {
		s.rev++
		if s.rev == 0 {
			s.rev = 1
		}
	}
	return s.rev, nil
}

// databaseStamp fasst Größe und Änderungszeit der Ablagedateien zusammen.
func (s *CLISource) databaseStamp(ctx context.Context) (string, error) {
	home, err := s.homeDir(ctx)
	if err != nil {
		return "", err
	}
	var parts []string
	for _, name := range []string{"heddle.db", "heddle.db-wal"} {
		info, err := os.Stat(filepath.Join(home, name))
		if errors.Is(err, os.ErrNotExist) {
			parts = append(parts, name+"=fehlt")
			continue
		}
		if err != nil {
			return "", err
		}
		parts = append(parts, fmt.Sprintf("%s=%d:%d", name, info.Size(), info.ModTime().UnixNano()))
	}
	return strings.Join(parts, "|"), nil
}

// homeDir liest den Ablageordner aus `heddle config show --json`.
func (s *CLISource) homeDir(ctx context.Context) (string, error) {
	s.mu.Lock()
	if s.home != "" {
		home := s.home
		s.mu.Unlock()
		return home, nil
	}
	s.mu.Unlock()
	var config configPayload
	err := s.client.JSON(ctx, &config, "config", "show", "--json")
	home := ""
	if err == nil {
		for _, value := range config.Values {
			if value.Key == "home" {
				home = strings.TrimSpace(value.Value)
				break
			}
		}
		if home == "" {
			err = errors.New("config show nennt keinen Ablageordner (home)")
		}
	}
	s.mu.Lock()
	if err == nil {
		s.home = home
	}
	s.mu.Unlock()
	return home, err
}

// applyTeams ergänzt Team und Fabric aus dem Roster. Die CLI lässt beide
// Felder in `list --json` leer; die Zuordnung läuft wie in der
// VS-Code-Erweiterung über den exakten Repo-Pfad.
func applyTeams(tickets []TicketEntry, teams []Team) {
	for index := range tickets {
		team, fabric := teamOfRepo(teams, tickets[index].Repo)
		if tickets[index].Team == "" {
			tickets[index].Team = team
		}
		if tickets[index].Fabric == "" {
			tickets[index].Fabric = fabric
		}
	}
}

// teamOfRepo liefert Team und Fabric eines Repos; unbekannte Repos bleiben leer.
func teamOfRepo(teams []Team, repo string) (string, string) {
	target := strings.TrimSpace(repo)
	if target == "" {
		return "", ""
	}
	for _, team := range teams {
		for _, candidate := range team.Repos {
			if strings.TrimSpace(candidate) == target {
				return team.Name, team.Fabric
			}
		}
	}
	return "", ""
}

// LoadTicket liest ein Ticket über `heddle show ID --json`.
func (s *CLISource) LoadTicket(ctx context.Context, id string) (*TicketDetail, error) {
	var ticket TicketDetail
	if err := s.client.JSON(ctx, &ticket, "show", id, "--json"); err != nil {
		var call *heddle.Error
		if errors.As(err, &call) && strings.Contains(call.Stderr, "gibt es nicht") {
			return nil, ErrTicketNotFound
		}
		return nil, err
	}
	return &ticket, nil
}

// Close gibt es nichts zu schließen; die CLI hält keine Verbindung.
func (s *CLISource) Close() error { return nil }

// Catalog liest den Befehlskatalog aus `heddle commands --json`.
func LoadCatalog(ctx context.Context, client *heddle.Client) ([]CatalogEntry, error) {
	var entries []CatalogEntry
	if err := client.JSON(ctx, &entries, "commands", "--json"); err != nil {
		return nil, err
	}
	return entries, nil
}
