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

// RequiredFeatures sind Fähigkeiten aus `heddle version --json`, ohne die
// heddle-tui nicht startet. Optionale Fähigkeiten (etwa "criteria") prüft die
// Oberfläche selbst über Info.Has.
var RequiredFeatures = []string{}

// Info ist das Ergebnis des Handshakes mit heddle.
type Info struct {
	Version  string   `json:"version"`
	Commit   string   `json:"commit"`
	Schema   int      `json:"schema"`
	Contract string   `json:"contract"`
	Features []string `json:"features"`
	// FromJSON meldet, ob heddle `version --json` kannte.
	FromJSON bool `json:"-"`
}

// Has meldet eine Fähigkeit.
func (i Info) Has(feature string) bool {
	for _, item := range i.Features {
		if item == feature {
			return true
		}
	}
	return false
}

// ContractShort ist der Vertrags-Hash in Kurzform für Anzeigen.
func (i Info) ContractShort() string {
	if len(i.Contract) > 12 {
		return i.Contract[:12]
	}
	return i.Contract
}

// Handshake fragt `heddle version --json` (Version, Schema, Vertrags-Hash,
// Fähigkeiten) und prüft Mindestfassung und Pflicht-Fähigkeiten. Ein heddle
// ohne `version --json` fällt auf `--version` zurück; dann sind keine
// Fähigkeiten bekannt. Entwicklungsstände ohne Versionsnummer gelten als
// aktuell, wenn sie den Handshake kennen.
func Handshake(ctx context.Context, client *Client, minimum string) (Info, error) {
	var info Info
	if err := client.JSON(ctx, &info, "version", "--json"); err == nil {
		info.FromJSON = true
		if found, ok := ParseVersion(info.Version); ok {
			want, _ := ParseVersion(minimum)
			if !found.AtLeast(want) {
				return info, fmt.Errorf("heddle-tui benötigt heddle ≥ v%s, gefunden ist v%s. "+
					"Aktualisieren: heddle tui --install bzw. brew upgrade heddle oder "+
					"https://github.com/thilob97/heddle/releases", minimum, found.Text)
			}
		}
		missing := []string{}
		for _, feature := range RequiredFeatures {
			if !info.Has(feature) {
				missing = append(missing, feature)
			}
		}
		if len(missing) > 0 {
			return info, fmt.Errorf("heddle %s kennt nicht, was heddle-tui braucht (%s); heddle aktualisieren",
				info.Version, strings.Join(missing, ", "))
		}
		return info, nil
	}
	if err := EnsureVersion(ctx, client, minimum); err != nil {
		return Info{}, err
	}
	text, _ := client.Version(ctx)
	if found, ok := ParseVersion(text); ok {
		info.Version = found.Text
	}
	return info, nil
}
