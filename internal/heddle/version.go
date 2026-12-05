package heddle

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

// MinimumVersion ist die kleinste heddle-Version, deren CLI heddle-tui nutzt.
const MinimumVersion = "0.8.0"

// Version ist eine gelesene Fassung von heddle.
type Version struct {
	Major int
	Minor int
	Patch int
	Text  string
}

// ParseVersion liest die erste Fassung der Form v1.2.3 aus einer Ausgabe.
// Vorabkennungen wie -rc1 bleiben unberücksichtigt.
func ParseVersion(text string) (Version, bool) {
	for _, field := range strings.Fields(text) {
		field = strings.TrimPrefix(strings.TrimSpace(field), "v")
		field = strings.TrimSuffix(field, ",")
		parts := strings.Split(field, ".")
		if len(parts) < 3 {
			continue
		}
		major, err := strconv.Atoi(parts[0])
		if err != nil {
			continue
		}
		minor, err := strconv.Atoi(parts[1])
		if err != nil {
			continue
		}
		patchText := parts[2]
		if cut := strings.IndexAny(patchText, "-+"); cut >= 0 {
			patchText = patchText[:cut]
		}
		patch, err := strconv.Atoi(patchText)
		if err != nil {
			continue
		}
		return Version{Major: major, Minor: minor, Patch: patch, Text: field}, true
	}
	return Version{}, false
}

// AtLeast meldet, ob die Fassung mindestens want ist.
func (v Version) AtLeast(want Version) bool {
	if v.Major != want.Major {
		return v.Major > want.Major
	}
	if v.Minor != want.Minor {
		return v.Minor > want.Minor
	}
	return v.Patch >= want.Patch
}

// EnsureVersion prüft `heddle --version` gegen die Mindestfassung und liefert
// eine deutsche Fehlermeldung, wenn sie fehlt oder zu alt ist.
func EnsureVersion(ctx context.Context, client *Client, minimum string) error {
	text, err := client.Version(ctx)
	if err != nil {
		return fmt.Errorf("heddle-Version ließ sich nicht lesen (%s --version): %w", client.Bin, err)
	}
	found, ok := ParseVersion(text)
	if !ok {
		return fmt.Errorf("heddle-Version ließ sich nicht lesen: %q", strings.TrimSpace(text))
	}
	want, _ := ParseVersion(minimum)
	if !found.AtLeast(want) {
		return fmt.Errorf("heddle-tui benötigt heddle ≥ v%s, gefunden ist v%s. "+
			"Aktualisieren: brew upgrade heddle oder https://github.com/thilob97/heddle/releases",
			minimum, found.Text)
	}
	return nil
}
