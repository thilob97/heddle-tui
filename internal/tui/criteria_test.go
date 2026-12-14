package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/thilob97/heddle-tui/internal/evidence"
)

func exitCode(value int64) *int64 { return &value }

// criteriaCard ist eine Karte mit einem belegten Schritt- und einem offenen
// manuellen Kriterium.
func criteriaCard() *evidence.Card {
	return &evidence.Card{
		Schema: evidence.Schema, Head: "abcdef123456",
		BlockedBy: []evidence.Block{{Reason: "criterion", Criterion: "AC-2", State: "open", Text: "AC-2 offen"}},
		Criteria: []evidence.Criterion{
			{ID: "AC-1", Text: "PDF entsteht", Kind: "step", Step: "test", State: "met",
				Evidence: &evidence.Proof{Run: 7, Head: "abcdef123456", Exit: exitCode(0)}},
			{ID: "AC-2", Text: "Druck lesbar", Kind: "manual", State: "open", Reason: "nicht bestätigt"},
		},
	}
}

func criteriaModel(t *testing.T) (*Model, *fakeExecutor) {
	t.Helper()
	model, source, executor := detailModel(t)
	card := criteriaCard()
	if ticket := source.fakeSource.tickets["T-1"]; ticket != nil {
		ticket.Evidence = card
	}
	model.detail.Ticket.Evidence = card
	model.detail.mainCacheKey = ""
	return model, executor
}

func TestDetailZeigtAbnahmekriterienMitBelegen(t *testing.T) {
	model, _ := criteriaModel(t)
	view := allTicketLines(model)
	for _, want := range []string{
		"Abnahmekriterien 1/2 belegt", "HEAD abcdef1", "K bestätigt",
		"AC-1", "PDF entsteht", "erfüllt", "Lauf #7 · exit 0",
		"AC-2", "Druck lesbar", "offen", "manuell · noch nicht bestätigt",
		"Abnahme blockiert: AC-2 offen.",
	} {
		if !strings.Contains(view, want) {
			t.Fatalf("%q fehlt:\n%s", want, view)
		}
	}
	if strings.Contains(view, "Abnahmekriterien 1/2\n") {
		t.Fatal("alte Zählung aus dem Text statt der Karte")
	}
}

func TestKriteriumBestaetigenUeberOverlay(t *testing.T) {
	model, executor := criteriaModel(t)
	detailPressRun(t, model, keyRunes("K"))
	if model.overlay == nil || model.overlay.kind != overlayCriteria || len(model.overlay.options) != 1 {
		t.Fatalf("Kriterien-Overlay = %+v", model.overlay)
	}
	detailPressRun(t, model, tea.KeyMsg{Type: tea.KeyEnter})
	if model.overlay == nil || model.overlay.kind != overlayCriterionNote || !model.overlay.hasInput {
		t.Fatalf("Notiz-Overlay = %+v", model.overlay)
	}
	detailPressRun(t, model, tea.KeyMsg{Type: tea.KeyEnter})
	if model.overlay == nil || model.toast == nil || !model.toast.Err {
		t.Fatal("leere Notiz angenommen")
	}
	model.overlay.input.SetValue("Probedruck A5")
	detailPressRun(t, model, tea.KeyMsg{Type: tea.KeyEnter})
	detailLastCall(t, executor, "criterion confirm T-1 AC-2 --note Probedruck A5 --from mensch")
}

func TestAbnahmeMitOffenenKriterienVerlangtGrund(t *testing.T) {
	model, executor := criteriaModel(t)
	// Änderungen ansehen, damit das Diff-Gate offen ist.
	detailPressRun(t, model, keyRunes("x"), tea.KeyMsg{Type: tea.KeyEnter}, tea.KeyMsg{Type: tea.KeyEscape},
		keyRunes("j"), tea.KeyMsg{Type: tea.KeyEnter}, tea.KeyMsg{Type: tea.KeyEscape}, tea.KeyMsg{Type: tea.KeyEscape})
	if _, _, open := model.changeGate(); !open {
		t.Fatal("Diff-Gate nicht offen")
	}
	calls := len(executor.calls)
	detailPressRun(t, model, keyRunes("A"))
	if lines := strings.Join(model.acceptOverlayLines(model.overlay), "\n"); !strings.Contains(lines, "Kriterien nicht belegt: AC-2 offen") {
		t.Fatalf("Abnahme-Overlay ohne Kriterien:\n%s", lines)
	}
	detailPressRun(t, model, tea.KeyMsg{Type: tea.KeyEnter})
	if model.overlay == nil || model.overlay.kind != overlayAcceptForce || len(executor.calls) != calls {
		t.Fatalf("erwartet Grund-Abfrage, Overlay = %+v", model.overlay)
	}
	model.overlay.input.SetValue("Druck prüfe ich nach dem Merge")
	detailPressRun(t, model, tea.KeyMsg{Type: tea.KeyEnter})
	detailLastCall(t, executor, "accept T-1 --force --reason Druck prüfe ich nach dem Merge")
}

func TestKeineKriterienKeinOverlay(t *testing.T) {
	model, _, _ := detailModel(t)
	detailPressRun(t, model, keyRunes("K"))
	if model.overlay != nil || model.toast == nil {
		t.Fatalf("ohne Karte: Overlay %+v, Toast %+v", model.overlay, model.toast)
	}
}
