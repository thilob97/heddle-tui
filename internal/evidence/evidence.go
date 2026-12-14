// Package evidence liest die Abnahme-Karte aus `heddle show --json`
// (Feld `evidence`, Schema heddle.evidence/1) und bereitet sie für die
// Oberfläche auf. Ohne Oberflächen-Abhängigkeiten, damit es testbar bleibt.
package evidence

import (
	"fmt"
	"regexp"
	"strings"
)

// Schema ist die Kennung der Karte.
const Schema = "heddle.evidence/1"

// Proof ist der Beleg eines Kriteriums.
type Proof struct {
	Run         int64  `json:"run"`
	Head        string `json:"head"`
	StepState   string `json:"step_state"`
	Exit        *int64 `json:"exit"`
	ConfirmedBy string `json:"confirmed_by"`
	Note        string `json:"note"`
}

// Criterion ist ein ausgewertetes Kriterium.
type Criterion struct {
	ID       string `json:"id"`
	Text     string `json:"text"`
	Kind     string `json:"kind"`
	Step     string `json:"step"`
	Rev      int    `json:"rev"`
	State    string `json:"state"`
	Reason   string `json:"reason"`
	Evidence *Proof `json:"evidence"`
}

// Block ist ein Grund gegen die Abnahme.
type Block struct {
	Reason    string `json:"reason"`
	Criterion string `json:"criterion"`
	State     string `json:"state"`
	Text      string `json:"text"`
}

// Card ist die Karte eines Tickets.
type Card struct {
	Schema     string      `json:"schema"`
	Head       string      `json:"head"`
	TreeDirty  bool        `json:"tree_dirty"`
	Closed     bool        `json:"closed"`
	Acceptable bool        `json:"acceptable"`
	BlockedBy  []Block     `json:"blocked_by"`
	Criteria   []Criterion `json:"criteria"`
}

// Words sind die Zustandswörter wie in `heddle show`.
var Words = map[string]string{"met": "erfüllt", "open": "offen", "missed": "verfehlt", "stale": "veraltet"}

// Row ist eine Zeile der Ansicht.
type Row struct {
	ID         string
	Text       string
	Manual     bool
	State      string
	Word       string
	Tone       string // good, warn, bad
	Proof      string
	Reason     string
	CanConfirm bool
}

// View ist die aufbereitete Karte.
type View struct {
	Rows       []Row
	Met        int
	Total      int
	Acceptable bool
	Closed     bool
	Head       string
	Dirty      bool
	Blocked    []string
	Summary    string
}

var stepMissing = regexp.MustCompile(`^Schritt .+ fehlt im Lauf$`)

// ShortReason kürzt lange Gründe für schmale Spalten.
func ShortReason(reason string) string {
	switch {
	case reason == "Prüfkommando weicht vom festgelegten ab":
		return "Kommando geändert"
	case stepMissing.MatchString(reason):
		return "fehlt im Lauf"
	case reason == "Schritt übersprungen":
		return "übersprungen"
	}
	return reason
}

func short(head string) string {
	if len(head) > 7 {
		return head[:7]
	}
	return head
}

func proof(item Criterion) string {
	p := item.Evidence
	if item.Kind == "manual" {
		if p == nil || p.ConfirmedBy == "" {
			return "noch nicht bestätigt"
		}
		text := "bestätigt von " + p.ConfirmedBy
		if item.State == "stale" {
			text += " @ " + short(p.Head)
		}
		return text
	}
	if p == nil || p.Run == 0 {
		if item.Reason != "" {
			return item.Reason
		}
		return "noch kein Prüflauf"
	}
	parts := []string{fmt.Sprintf("Lauf #%d", p.Run)}
	if p.Exit != nil {
		parts = append(parts, fmt.Sprintf("exit %d", *p.Exit))
	}
	if item.State == "stale" {
		parts = append(parts, "@ "+short(p.Head))
	}
	if item.State == "missed" || item.State == "open" {
		if reason := ShortReason(item.Reason); reason != "" {
			parts = append(parts, reason)
		}
	}
	return strings.Join(parts, " · ")
}

// BlockText ist ein Blockadegrund in Kurzform („AC-2 offen“).
func BlockText(block Block) string {
	if block.Reason == "criterion" {
		word := Words[block.State]
		if word == "" {
			word = block.State
		}
		return block.Criterion + " " + word
	}
	if block.Text != "" {
		return block.Text
	}
	return block.Reason
}

// Build bereitet die Karte auf; nil oder fremdes Schema ergibt nil.
func Build(card *Card, status string) *View {
	if card == nil || card.Schema != Schema {
		return nil
	}
	closed := card.Closed || status == "done" || status == "dropped"
	noWorktree := false
	for _, block := range card.BlockedBy {
		if block.Reason == "no_worktree" {
			noWorktree = true
		}
	}
	view := &View{Closed: closed, Head: short(card.Head), Dirty: card.TreeDirty}
	for _, item := range card.Criteria {
		manual := item.Kind == "manual"
		row := Row{
			ID: item.ID, Text: item.Text, Manual: manual, State: item.State,
			Word: Words[item.State], Reason: item.Reason,
		}
		if row.Word == "" {
			row.Word = item.State
		}
		switch item.State {
		case "met":
			row.Tone = "good"
			view.Met++
		case "stale":
			row.Tone = "warn"
		default:
			row.Tone = "bad"
		}
		if closed {
			if manual {
				row.Proof = "manuell"
			} else {
				row.Proof = "Schritt " + item.Step
			}
		} else {
			row.Proof = proof(item)
		}
		row.CanConfirm = !closed && manual && item.State != "met" && !noWorktree
		view.Rows = append(view.Rows, row)
	}
	view.Total = len(view.Rows)
	view.Acceptable = closed || card.Acceptable
	if !closed {
		for _, block := range card.BlockedBy {
			if text := BlockText(block); text != "" {
				view.Blocked = append(view.Blocked, text)
			}
		}
	}
	switch {
	case closed:
		view.Summary = "Ticket abgeschlossen; Belege werden nicht mehr ausgewertet."
	case view.Acceptable:
		view.Summary = "Alle Kriterien belegt."
	default:
		view.Summary = "Abnahme blockiert: " + strings.Join(view.Blocked, ", ") + "."
	}
	return view
}

// Blocked meldet, ob die Abnahme ohne --force verweigert würde.
func (v *View) IsBlocked() bool { return v != nil && !v.Closed && !v.Acceptable }

// Confirmable liefert die Kriterien, die der Mensch bestätigen kann.
func (v *View) Confirmable() []Row {
	if v == nil {
		return nil
	}
	out := []Row{}
	for _, row := range v.Rows {
		if row.CanConfirm {
			out = append(out, row)
		}
	}
	return out
}
