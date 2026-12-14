package evidence

import (
	"encoding/json"
	"reflect"
	"testing"
)

const sample = `{"schema":"heddle.evidence/1","head":"9f2c1ab4e0d3","tree_dirty":false,"closed":false,
"acceptable":false,"blocked_by":[{"reason":"criterion","criterion":"AC-3","state":"open","text":"AC-3 offen (nicht bestätigt)"}],
"criteria":[
{"id":"AC-1","text":"Tests grün","kind":"step","step":"test","rev":1,"state":"met","reason":"Schritt grün",
 "evidence":{"run":3,"head":"9f2c1ab4e0d3","step_state":"pass","exit":0}},
{"id":"AC-2","text":"Formatiert","kind":"step","step":"format","rev":1,"state":"missed",
 "reason":"Prüfkommando weicht vom festgelegten ab","evidence":{"run":4,"head":"9f2c1ab4e0d3","exit":0}},
{"id":"AC-3","text":"Druck lesbar","kind":"manual","step":null,"rev":1,"state":"open","reason":"nicht bestätigt","evidence":null},
{"id":"AC-4","text":"Logs","kind":"manual","rev":1,"state":"stale","reason":"bestätigt auf anderem HEAD",
 "evidence":{"confirmed_by":"mensch","head":"41be0c7aaaa"}}]}`

func load(t *testing.T, text string) *Card {
	t.Helper()
	var card Card
	if err := json.Unmarshal([]byte(text), &card); err != nil {
		t.Fatal(err)
	}
	return &card
}

func TestBuildZustaendeUndBelege(t *testing.T) {
	view := Build(load(t, sample), "review")
	if view == nil || view.Total != 4 || view.Met != 1 || view.Head != "9f2c1ab" || !view.IsBlocked() {
		t.Fatalf("view %+v", view)
	}
	got := [][3]string{}
	for _, row := range view.Rows {
		got = append(got, [3]string{row.ID, row.Word, row.Proof})
	}
	want := [][3]string{
		{"AC-1", "erfüllt", "Lauf #3 · exit 0"},
		{"AC-2", "verfehlt", "Lauf #4 · exit 0 · Kommando geändert"},
		{"AC-3", "offen", "noch nicht bestätigt"},
		{"AC-4", "veraltet", "bestätigt von mensch @ 41be0c7"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Zeilen %v", got)
	}
	confirm := view.Confirmable()
	if len(confirm) != 2 || confirm[0].ID != "AC-3" || confirm[1].ID != "AC-4" {
		t.Fatalf("bestätigbar %+v", confirm)
	}
	if view.Summary != "Abnahme blockiert: AC-3 offen." {
		t.Fatalf("Summary %q", view.Summary)
	}
}

func TestBuildOhneWorktreeAbgeschlossenUndFremd(t *testing.T) {
	early := Build(load(t, `{"schema":"heddle.evidence/1","blocked_by":[{"reason":"no_worktree","text":"noch kein Worktree"}],
		"criteria":[{"id":"AC-1","text":"x","kind":"manual","state":"open"}]}`), "todo")
	if early.Rows[0].CanConfirm || early.Summary != "Abnahme blockiert: noch kein Worktree." {
		t.Fatalf("ohne Worktree %+v", early)
	}
	done := Build(load(t, sample), "done")
	if done.IsBlocked() || len(done.Blocked) != 0 || done.Rows[0].Proof != "Schritt test" || len(done.Confirmable()) != 0 {
		t.Fatalf("abgeschlossen %+v", done)
	}
	if Build(&Card{Schema: "anders/1"}, "review") != nil || Build(nil, "") != nil {
		t.Fatal("fremde Karte angenommen")
	}
	var none *View
	if none.IsBlocked() || none.Confirmable() != nil {
		t.Fatal("nil-View")
	}
}
