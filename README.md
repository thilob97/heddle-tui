# heddle-tui

<p align="center"><img src="docs/assets/heddle-logo.svg" width="360" alt="heddle: türkiser Pixel-Planet mit Bernstein-Monden"></p>

Terminal-Oberfläche für [heddle](https://github.com/thilob97/heddle): Posteingang, Tickets,
Board, Diffs und Autopilot in einem LazyGit-artigen Layout. `heddle-tui` öffnet
die heddle-Ablage ausschließlich über die heddle-CLI – gelesen wird mit
`list`, `inbox`, `show`, `events`, `subagents`, `diff`, `roster`,
`autopilot status`, `template list`, `issue list`, `config show` und
`commands`; geschrieben wird mit denselben Befehlen wie auf der Kommandozeile.

![Posteingang mit Ticketdetail](docs/screenshots/tui-inbox.png)

![Rundgang durch die Oberfläche](docs/videos/tui.gif)

| Board | Diff |
| --- | --- |
| ![Board](docs/screenshots/tui-board.png) | ![Diff](docs/screenshots/tui-diff.png) |

| Kommandopalette | Autopilot |
| --- | --- |
| ![Kommandopalette](docs/screenshots/tui-palette.png) | ![Autopilot](docs/screenshots/tui-autopilot.png) |

## Voraussetzungen

- **heddle ≥ v0.8.0** im PATH oder über `HEDDLE_BIN` bzw. `--heddle` erreichbar.
  Fehlt heddle oder ist es zu alt, bricht `heddle-tui` mit einer deutschen
  Fehlermeldung ab.
- Ein Terminal mit mindestens 80×24 Zeichen; schmalere Fenster stapeln
  Seitenleiste und Hauptfenster.
- macOS, Linux oder Windows (amd64/arm64).

## Installation

### macOS und Linux

```sh
curl -fsSL https://raw.githubusercontent.com/thilob97/heddle-tui/main/install.sh | sh
```

Der Installer lädt das passende Archiv aus dem neuesten Release, prüft die
SHA-256-Summe und legt `heddle-tui` atomar nach `~/.local/bin`. Mit
`--version v0.1.0` wird ein bestimmtes Release installiert, mit `--dir` ein
anderer Zielordner.

### Homebrew

```sh
brew install thilob97/heddle/heddle-tui
```

### Windows

```powershell
irm https://raw.githubusercontent.com/thilob97/heddle-tui/main/install.ps1 | iex
```

Der Installer legt `heddle-tui.exe` nach `%LOCALAPPDATA%\Programs\heddle-tui`
und ergänzt den Ordner im PATH des Benutzers.

### Aus dem Quelltext

```sh
go install github.com/thilob97/heddle-tui/cmd/heddle-tui@latest
```

## Update

Ein erneuter Lauf des Installers ist das Update:

```sh
curl -fsSL https://raw.githubusercontent.com/thilob97/heddle-tui/main/install.sh | sh
# oder
brew upgrade heddle-tui
```

## Deinstallation

```sh
sh install.sh --uninstall
# oder
brew uninstall heddle-tui
```

Die heddle-Daten bleiben in jedem Fall erhalten.

## Aufruf

```sh
heddle-tui [--heddle PFAD] [--from NAME] [--version]
```

- `--heddle PFAD` wählt das heddle-Programm aus.
- `--from NAME` setzt den Akteur schreibender Befehle (Standard `mensch`).
- `--version` zeigt die Fassung von heddle-tui.

`heddle tui` aus dem heddle-Hauptprogramm startet denselben Stand und reicht
alle Argumente weiter; `heddle tui --install` installiert oder aktualisiert
heddle-tui neben heddle.

Beim Start prüft heddle-tui `heddle version --json`: Mindestfassung, Schema,
Vertrags-Hash und Fähigkeiten (etwa `criteria`). Ein zu altes heddle meldet es
mit dem Weg zum Update, statt fehlerhafte Ausgaben zu zeigen; ein heddle ohne
`version --json` prüft es wie bisher über `--version`. Die Hilfe (`?`) zeigt
Version, Schema und Vertrags-Hash des verbundenen heddle.

### heddle finden

`heddle-tui` sucht in dieser Reihenfolge:

1. `--heddle PFAD`
2. `HEDDLE_BIN`
3. neben der ausführbaren Datei `heddle-tui`
4. `~/.local/bin/heddle`, `/opt/homebrew/bin/heddle`, `/usr/local/bin/heddle`,
   `/usr/bin/heddle`
5. `PATH`

Unter Windows gilt `%LOCALAPPDATA%\Programs\heddle\heddle.exe` statt der
Unix-Orte.

## Bedienung

| Taste | Wirkung |
| --- | --- |
| `1` … `5` | Status, Posteingang, Tickets, Agenten, Autopilot fokussieren |
| `tab` / `shift+tab` | nächste / vorige Ansicht |
| `j` `k` / `↑` `↓` | bewegen |
| `h` `l` / `←` `→` | Spalte bzw. Filterwert wechseln |
| `g` `G` | Anfang / Ende |
| `enter` | öffnen, Hauptfenster fokussieren |
| `esc` | zurück |
| `f` | Filter (Fabric, Team, Repo, Zuständige) |
| `/` | Suche |
| `r` | neu laden |
| `]` `[` | Reiter im Hauptfenster: Ticket, Verlauf, Änderungen, Diff |
| `@` | Befehlsprotokoll |
| `:` | Kommandopalette (Ansichten, Aktionen, alle heddle-Befehle) |
| `n` | neues Ticket (Satz, Vorlage oder GitHub-Issue) |
| `ctrl+a` | Autopilot |
| `?` | Hilfe |
| `q` / `ctrl+c` | beenden |

Im Ticketdetail:

| Taste | Wirkung |
| --- | --- |
| `c` | kommentieren |
| `s` / `a` | Status setzen / zuweisen |
| `v` / `d` / `w` | prüfen / beauftragen / wecken |
| `A` / `R` / `D` | abnehmen / zurückweisen / verwerfen |
| `x` | Diff-Betrachter; die Abnahme ist erst frei, wenn jede Datei angesehen wurde |
| `o` | Anhänge öffnen |
| `V` / `C` | Vorschläge / letzten Prüflauf ansehen |
| `K` | manuelles Abnahmekriterium mit Notiz bestätigen |

Das Ticket zeigt festgelegte Abnahmekriterien mit Zustand (erfüllt, offen,
verfehlt, veraltet) und Beleg aus `heddle show --json`. Die Abnahme (`A`) fragt
vorher nach; `p` schaltet zwischen vollständigem Merge und reinem PR
(`--pr-only`). Sind Kriterien nicht belegt, fragt sie nach einem Grund und ruft
`heddle accept --force --reason`. Jede schreibende Aktion startet die heddle-CLI und
erscheint danach im Befehlsprotokoll.

## Wie es liest

`heddle-tui` öffnet `heddle.db` nie selbst. Es ruft die CLI auf, dekodiert deren
JSON typisiert und lädt neu, sobald sich Größe oder Änderungszeit von
`<home>/heddle.db` bzw. `heddle.db-wal` ändern. Geprüft wird jede Sekunde; alle
zehn Sekunden lädt ein Sicherheitslauf vollständig neu. Den Ablageordner liest
`config show --json` (Schlüssel `home`).

## Entwicklung

```sh
make build                 # bin/heddle-tui
make test                  # gofmt, go vet, Unit-Tests mit Ersatz-heddle
make integration HEDDLE_BIN=/pfad/zu/heddle
make demo                  # Screenshots und Video aus docs/tapes/ (VHS, Docker)
```

Der Integrationstest baut in der CI `thilob97/heddle` aus `main` und prüft die
Lesepfade gegen ein echtes heddle. Die Demo-Ablage entsteht ausschließlich in
einem Docker-Volume; echte Daten bleiben unberührt.

Mehr zur Schichtung: [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md).

## Lizenz

MIT – siehe [LICENSE](LICENSE).
