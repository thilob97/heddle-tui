package tui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/thilob97/heddle-tui/internal/heddle"
)

// fakeHeddle baut einen Client, dessen Aufrufe das Testbinary als kleines
// Ersatz-heddle ausführt. Die Antworten liegen als JSON im Fixture-Ordner.
func fakeHeddle(t *testing.T) (*heddle.Client, string) {
	t.Helper()
	dir := t.TempDir()
	client := &heddle.Client{
		Bin:    os.Args[0],
		Prefix: []string{"-test.run=TestHeddleHelperProcess", "--"},
		Env: append(os.Environ(),
			"TUI_HEDDLE_HELPER=1",
			"TUI_HEDDLE_FIXTURE="+dir,
		),
		Timeout: 10 * time.Second,
	}
	return client, dir
}

func writeFixture(t *testing.T, dir, name, text string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("Fixture-Ordner: %v", err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatalf("Fixture %s: %v", name, err)
	}
}

func TestCLISourceLiestTypisierteModelle(t *testing.T) {
	client, dir := fakeHeddle(t)
	home := t.TempDir()
	writeFixture(t, dir, "config.json",
		`{"values":[{"key":"home","value":`+strconv.Quote(home)+`}]}`)
	writeFixture(t, dir, "list.json", `[
		{"id":"T-1","title":"PDF","status":"todo","parent":null,"assignee":null,
		 "repo":"/tmp/kasse","branch":null,"updated_at":10,"comment_count":0,
		 "waiting":[],"blocked_by":[],"checks":null,"verdict":null,"stall":null,
		 "last_comment":null,"sessions":[]},
		{"id":"T-2","title":"Runden","status":"review","assignee":"ada",
		 "repo":"/tmp/kasse","updated_at":20,"comment_count":1,
		 "waiting":["mensch"],"blocked_by":["T-1"],"checks":"pass","verdict":"pass",
		 "last_comment":{"author":"ada","at":20,"text":"Gut","mentions":[]},
		 "sessions":[{"agent":"ada","name":"kasse-1","terminal":"t1"}],
		 "cost":{"currency":"USD","total":1.5,"today":0.5,"agents":{"ada":1.5}},
		 "waits":{"total_ms":100,"stages":[{"key":"review","label":"Prüfung","ms":100,"open":true}]}}
	]`)
	writeFixture(t, dir, "inbox.json", `[
		{"id":"review:T-2:20","kind":"review","ticket":"T-2","at":20,"from":"ada","text":"Gut"}
	]`)
	writeFixture(t, dir, "roster.json", `{
		"reviewer":"ada",
		"agents":[{"name":"zap","role":"umsetzer","color":"c1","teams":["kasse"]}],
		"teams":[{"name":"kasse","fabric":"standard","repos":["/tmp/kasse"],"reviewer":"ada"}],
		"fabrics":[{"name":"standard"}]
	}`)
	writeFixture(t, dir, "autopilot.json", `{"state":"paused","reason":"Mittag"}`)
	writeFixture(t, dir, "commands.json",
		`[{"path":["status"],"help":"Status setzen","danger":false}]`)

	source := NewCLISource(client)
	snapshot, err := source.Load(context.Background())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if snapshot.Rev == 0 {
		t.Fatal("Rev fehlt")
	}
	index := snapshot.Index
	if len(index.Tickets) != 2 || len(index.Inbox) != 1 {
		t.Fatalf("Index = %+v", index)
	}
	if index.Tickets[1].Cost == nil || index.Tickets[1].Cost.Agents["ada"] != 1.5 {
		t.Fatalf("Kosten = %+v", index.Tickets[1].Cost)
	}
	if index.Tickets[1].Waits == nil || index.Tickets[1].Waits.Stages[0].Open != true {
		t.Fatalf("Liegezeiten = %+v", index.Tickets[1].Waits)
	}
	if len(index.Roster) != 1 || index.Roster[0].Name != "zap" {
		t.Fatalf("Roster = %+v", index.Roster)
	}
	if len(index.Teams) != 1 || index.Teams[0].Repos[0] != "/tmp/kasse" {
		t.Fatalf("Teams = %+v", index.Teams)
	}
	if len(index.Fabrics) != 1 || index.Fabrics[0] != "standard" {
		t.Fatalf("Fabrics = %+v", index.Fabrics)
	}
	if !index.Paused {
		t.Fatal("Autopilot-Pause fehlt")
	}
	catalog, err := LoadCatalog(context.Background(), client)
	if err != nil || len(catalog) != 1 || catalog[0].Path[0] != "status" {
		t.Fatalf("Katalog = %+v, %v", catalog, err)
	}
}

func TestCLISourceTicketUndZusatzdaten(t *testing.T) {
	client, dir := fakeHeddle(t)
	writeFixture(t, dir, "tickets/T-3.json", `{
		"id":"T-3","title":"Tausenderpunkt","status":"review","body":"## Auftrag",
		"parent":null,"repo":"/tmp/kasse","base":"main","branch":"t-3",
		"worktree":"/tmp/kasse-t-3","assignee":"zap","blocked_by":[],"waiting":["mensch"],
		"created_at":1,"updated_at":2,"created_by":"mensch",
		"comments":[{"n":1,"at":2,"author":"zap","text":"Fertig","mentions":[]}],
		"sessions":[{"agent":"zap","name":"kasse-1","terminal":"t1"}],
		"checks":{"state":"pass","head":"abc","at":2,"tail":"ok","run_id":7},
		"verdict":{"state":"pass","by":"ada","head":"abc","summary":"gut","at":2},
		"issue":null,"max_cost":null,
		"attachments":[{"name":"beleg.png","path":"/tmp/cache/beleg.png","at":2}],
		"waits":{"total_ms":5,"stages":[{"key":"review","label":"Prüfung","ms":5,"open":true}]}
	}`)
	writeFixture(t, dir, "events.json",
		`[{"at":1,"kind":"created","ticket":"T-3","actor":"mensch","target":"","text":"Titel","reason":""}]`)
	writeFixture(t, dir, "diff.json", `{
		"id":"T-3","base":"main","branch":"t-3","head":"abc","merge_base":"def",
		"files":[{"path":"src/format.go","added":3,"deleted":1,"binary":false}],
		"commits":[{"hash":"abc","short":"abc","subject":"Format","author":"zap","at":"2026-12-05T10:00:00+01:00"}],
		"proofs":[]
	}`)
	writeFixture(t, dir, "difffile.json", `{"path":"src/format.go","diff":"+neu\n"}`)
	writeFixture(t, dir, "subagents.json", `[
		{"ticket":"T-3","team":"kasse","agent":"zap","session":"kasse-1","program":"claude",
		 "subagents":[{"id":"s1","name":"tests","status":"running","started_at":1,
		   "updated_at":2,"ended_at":null,"summary":"prüft","children":[]}]}
	]`)

	ctx := context.Background()
	source := NewCLISource(client)
	ticket, err := source.LoadTicket(ctx, "T-3")
	if err != nil {
		t.Fatalf("Ticket: %v", err)
	}
	if ticket.Title != "Tausenderpunkt" || len(ticket.Comments) != 1 ||
		ticket.Checks == nil || ticket.Checks.RunID != 7 {
		t.Fatalf("Ticket = %+v", ticket)
	}
	if len(ticket.Attachments) != 1 || ticket.Attachments[0].Path != "/tmp/cache/beleg.png" {
		t.Fatalf("Anhänge = %+v", ticket.Attachments)
	}

	extras, err := source.LoadDetailExtras(ctx, "T-3", 3)
	if err != nil {
		t.Fatalf("Zusatzdaten: %v", err)
	}
	if len(extras.Events) != 1 || extras.Events[0].Kind != "created" {
		t.Fatalf("Ereignisse = %+v", extras.Events)
	}
	if extras.Diff == nil || len(extras.Diff.Files) != 1 ||
		extras.Diff.Files[0].Path != "src/format.go" || extras.Diff.Files[0].Added != 3 {
		t.Fatalf("Diff = %+v", extras.Diff)
	}
	if len(extras.Sessions) != 1 || extras.Sessions[0].Subagents[0].Name != "tests" {
		t.Fatalf("Subagenten = %+v", extras.Sessions)
	}
	text, err := source.LoadDiffFile(ctx, "T-3", "src/format.go")
	if err != nil {
		t.Fatalf("Dateidiff: %v", err)
	}
	if !strings.Contains(text, "+neu") {
		t.Fatalf("Diff-Text = %q", text)
	}
}

func TestCLISourceMeldetFehlendesTicket(t *testing.T) {
	client, _ := fakeHeddle(t)
	source := NewCLISource(client)
	if _, err := source.LoadTicket(context.Background(), "T-9"); !errors.Is(err, ErrTicketNotFound) {
		t.Fatalf("Fehler = %v", err)
	}
}

func TestCLISourceRevFolgtAblageUndSicherheitslauf(t *testing.T) {
	client, dir := fakeHeddle(t)
	home := t.TempDir()
	writeFixture(t, dir, "config.json",
		`{"values":[{"key":"home","value":`+strconv.Quote(home)+`}]}`)
	db := filepath.Join(home, "heddle.db")
	if err := os.WriteFile(db, []byte("eins"), 0o644); err != nil {
		t.Fatal(err)
	}
	clock := time.Unix(1_000, 0)
	source := NewCLISource(client)
	source.now = func() time.Time { return clock }
	source.lastLoad = clock
	if _, err := source.Rev(context.Background()); err != nil {
		t.Fatalf("Rev: %v", err)
	}
	first := source.rev
	if err := os.WriteFile(db, []byte("eins und zwei"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := source.Rev(context.Background()); err != nil {
		t.Fatalf("Rev: %v", err)
	}
	if source.rev == first {
		t.Fatal("Änderung an heddle.db blieb unbemerkt")
	}
	changed := source.rev
	clock = clock.Add(11 * time.Second)
	if _, err := source.Rev(context.Background()); err != nil {
		t.Fatalf("Rev: %v", err)
	}
	if source.rev == changed {
		t.Fatal("Sicherheitslauf nach zehn Sekunden fehlt")
	}
}

func TestUpdateMitEchterQuelle(t *testing.T) {
	client, dir := fakeHeddle(t)
	writeFixture(t, dir, "list.json", `[
		{"id":"T-1","title":"Kassenzettel als PDF","status":"todo","assignee":"zap",
		 "repo":"/tmp/kasse","updated_at":10,"waiting":[],"blocked_by":[],
		 "sessions":[],"last_comment":null}
	]`)
	writeFixture(t, dir, "tickets/T-1.json", `{
		"id":"T-1","title":"Kassenzettel als PDF","status":"todo","body":"Bitte A5.",
		"assignee":"zap","repo":"/tmp/kasse","created_at":1,"updated_at":2,
		"comments":[],"sessions":[],"waiting":[],"blocked_by":[]
	}`)
	writeFixture(t, dir, "inbox.json", `[]`)
	writeFixture(t, dir, "roster.json", `{"agents":[],"teams":[],"fabrics":[]}`)
	writeFixture(t, dir, "autopilot.json", `{}`)
	source := NewCLISource(client)
	executor := &fakeExecutor{}
	theme := NewTheme(false)
	model := NewModel(Options{
		Source:       source,
		Executor:     executor,
		Theme:        &theme,
		Now:          func() time.Time { return time.UnixMilli(10_000) },
		PollInterval: time.Hour,
	})
	model.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	_, cmd := model.Update(model.loadIndexCmd()())
	runCommand(t, model, cmd)
	if model.loadErr != nil {
		t.Fatalf("Load: %v", model.loadErr)
	}
	_, cmd = model.Update(keyRunes("3"))
	runCommand(t, model, cmd)
	view := model.View()
	if !strings.Contains(view, "Kassenzettel als PDF") {
		t.Fatalf("Ticket fehlt in der Ansicht:\n%s", view)
	}
}

func TestTeamUndFabricAusRoster(t *testing.T) {
	client, dir := fakeHeddle(t)
	writeFixture(t, dir, "list.json", `[
		{"id":"T-1","title":"Kasse","status":"todo","repo":"/tmp/kasse","updated_at":1,
		 "waiting":[],"blocked_by":[],"sessions":[],"last_comment":null},
		{"id":"T-2","title":"Laden","status":"doing","repo":"/tmp/laden","updated_at":2,
		 "waiting":[],"blocked_by":[],"sessions":[],"last_comment":null},
		{"id":"T-3","title":"Fremd","status":"todo","repo":"/tmp/fremd","updated_at":3,
		 "waiting":[],"blocked_by":[],"sessions":[],"last_comment":null}
	]`)
	writeFixture(t, dir, "tickets/T-1.json", `{
		"id":"T-1","title":"Kasse","status":"todo","body":"Text","repo":"/tmp/kasse",
		"assignee":"zap","created_at":1,"updated_at":1,"comments":[],"sessions":[],
		"waiting":[],"blocked_by":[]
	}`)
	writeFixture(t, dir, "inbox.json", `[]`)
	writeFixture(t, dir, "roster.json", `{
		"agents":[],
		"teams":[
			{"name":"kasse","fabric":"standard","repos":["/tmp/kasse"],"reviewer":"ada"},
			{"name":"laden","fabric":"regional","repos":["/tmp/laden"],"reviewer":"ada"}
		],
		"fabrics":[{"name":"standard"},{"name":"regional"}]
	}`)
	writeFixture(t, dir, "autopilot.json", `{}`)

	source := NewCLISource(client)
	snapshot, err := source.Load(context.Background())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	tickets := snapshot.Index.Tickets
	if tickets[0].Team != "kasse" || tickets[0].Fabric != "standard" {
		t.Fatalf("T-1 = Team %q Fabric %q", tickets[0].Team, tickets[0].Fabric)
	}
	if tickets[1].Team != "laden" || tickets[1].Fabric != "regional" {
		t.Fatalf("T-2 = Team %q Fabric %q", tickets[1].Team, tickets[1].Fabric)
	}
	if tickets[2].Team != "" || tickets[2].Fabric != "" {
		t.Fatalf("unbekanntes Repo bekam %q/%q", tickets[2].Team, tickets[2].Fabric)
	}
	values := snapshot.Index.Values()
	if strings.Join(values.Teams, ",") != "kasse,laden" ||
		strings.Join(values.Fabrics, ",") != "regional,standard" {
		t.Fatalf("Filterwerte = %+v", values)
	}

	theme := NewTheme(false)
	model := NewModel(Options{
		Source: source, Theme: &theme,
		Now: func() time.Time { return time.UnixMilli(10_000) },
	})
	model.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	_, cmd := model.Update(model.loadIndexCmd()())
	runCommand(t, model, cmd)
	model.filter.Team = "laden"
	if got := model.filteredTickets(); len(got) != 1 || got[0].ID != "T-2" {
		t.Fatalf("Teamfilter = %+v", got)
	}
	if got := model.boardTickets("doing"); len(got) != 1 || got[0].ID != "T-2" {
		t.Fatalf("Board = %+v", got)
	}
	model.filter.Team = ""
	runCommand(t, model, model.openTicket("T-1"))
	view := model.View()
	if !strings.Contains(view, "Team kasse") || !strings.Contains(view, "Fabric standard") {
		t.Fatalf("Detailkopf ohne Team/Fabric:\n%s", view)
	}
}

// TestHeddleHelperProcess ist das Ersatz-heddle für die Tests. Er liest die
// Argumente hinter `--` und antwortet aus dem Fixture-Ordner.
func TestHeddleHelperProcess(t *testing.T) {
	if os.Getenv("TUI_HEDDLE_HELPER") != "1" {
		return
	}
	dir := os.Getenv("TUI_HEDDLE_FIXTURE")
	args := os.Args
	for index, arg := range args {
		if arg == "--" {
			args = args[index+1:]
			break
		}
	}
	read := func(name string) bool {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return false
		}
		os.Stdout.Write(data)
		return true
	}
	fail := func(message string) {
		os.Stderr.WriteString(message + "\n")
		os.Exit(1)
	}
	if len(args) == 1 && args[0] == "--version" {
		os.Stdout.WriteString("heddle v0.8.0 · test\n")
		os.Exit(0)
	}
	if len(args) < 1 {
		fail("Fehler: keine Argumente")
	}
	switch args[0] {
	case "list", "inbox":
		if !read(args[0] + ".json") {
			fail("Fehler: Fixture fehlt")
		}
	case "roster":
		if !read("roster.json") {
			fail("Fehler: Roster fehlt: heddle.db/config.roster; heddle roster init anlegen")
		}
	case "autopilot":
		if !read("autopilot.json") {
			os.Stdout.WriteString("{}")
		}
	case "commands":
		if !read("commands.json") {
			os.Stdout.WriteString("[]")
		}
	case "config":
		if !read("config.json") {
			fail("Fehler: config fehlt")
		}
	case "show":
		if len(args) < 2 || !read(filepath.Join("tickets", args[1]+".json")) {
			id := "?"
			if len(args) >= 2 {
				id = args[1]
			}
			fail("Fehler: Ticket " + id + " gibt es nicht")
		}
	case "events":
		if !read("events.json") {
			os.Stdout.WriteString("[]")
		}
	case "subagents":
		if !read("subagents.json") {
			os.Stdout.WriteString("[]")
		}
	case "diff":
		file := ""
		for _, arg := range args[2:] {
			if strings.HasPrefix(arg, "--file=") {
				file = strings.TrimPrefix(arg, "--file=")
			}
		}
		if file != "" {
			if !read("difffile.json") {
				fail("Fehler: Datei nicht im Diff: " + file)
			}
			break
		}
		if !read("diff.json") {
			fail("Fehler: Diff nicht lesbar")
		}
	default:
		fail("Fehler: unbekannter Befehl " + args[0])
	}
	os.Exit(0)
}
