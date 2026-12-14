# Architektur

Die Terminal-Oberfläche ist eine eigenständige Oberfläche neben den
Herdr-Mods und der VS-Code-Erweiterung. Sie öffnet die Ablage nie selbst:
Gelesen wird über die heddle-CLI, geschrieben über dieselben Befehle wie auf
der Kommandozeile. Damit bleibt die Ablageformatierung allein bei heddle.

## Schichten

| Datei | Aufgabe |
| --- | --- |
| `cmd/heddle-tui/main.go` | Flags, heddle finden, Version prüfen, Katalog laden, TUI starten |
| `internal/heddle/locate.go` | Suchreihenfolge für das heddle-Programm |
| `internal/heddle/version.go` | Handshake über `heddle version --json` (Fassung, Schema, Vertrags-Hash, Fähigkeiten), Rückfall auf `heddle --version` |
| `internal/evidence/evidence.go` | Abnahme-Karte (`heddle.evidence/1`) aus `show --json` für Anzeige und Abnahme aufbereiten |
| `internal/heddle/client.go` | Aufrufe ausführen, Ausgabe und Fehler einsammeln, JSON dekodieren |
| `internal/tui/model.go` | Wurzelmodell, Fokus der Seitenleisten, Tasten, Laden, Toasts |
| `internal/tui/data.go` | `Source`-Schnittstelle und `CLISource` (list, inbox, roster, show, config) |
| `internal/tui/models.go` | typisierte Lesemodelle, Status- und Inbox-Gruppen, Sortierung |
| `internal/tui/filters.go` | Filter (Fabric, Team, Repo, Zuständige, Suche) |
| `internal/tui/action.go` | `Action`, `Runner` (heddle-Aufruf mit Zeitlimit), Argumentbauer |
| `internal/tui/keys.go` | `KeyMap` und Hilfeabschnitte |
| `internal/tui/theme.go` | Farben, Agentenfarben c1…c6, Statusfarben |
| `internal/tui/layout.go` | Bildschirm: Rahmen, Maße, Kopf- und Statuszeile, gestapelte Leisten |
| `internal/tui/panels.go` | Inhalt der Leisten: Status, Posteingang, Tickets, Agenten, Autopilot |
| `internal/tui/mainpanel.go` | Hauptfenster: Reiter, Ticketübersicht, Verlauf, Änderungen, Diff, Agenten- und Statuskontext |
| `internal/tui/popup.go` | Mittige Popups: Hilfe, Filter, Suche, Kommentar, Aktionen, Palette, Formular, Pager, Befehlsprotokoll |
| `internal/tui/views.go` | `View`, Hilfezeilen und Filterzeilen |
| `internal/tui/board.go` | Statusspalten, Karten mit Prüf-/Urteilspunkten, Wartemarke und Alter (Vollbild mit `b`) |
| `internal/tui/detail_sections.go` | Detailabschnitte: Kopf, Liegezeiten, Blocker, Prüflauf, Vorschläge, Text, Verlauf, Sitzungen, Anhänge, Änderungen |
| `internal/tui/detail_extras.go` | Zusatzdaten über CLI (`events`, `diff`, `subagents`), Diff-Dateien, Anhänge öffnen |
| `internal/tui/detail_actions.go` | Detailtasten und modale Flächen: Status, Zuweisen, Prüfen, Beauftragen, Wecken, Abnahme, Zurückweisen, Verwerfen, Vorschläge, Anhänge, Prüflauf, Diff-Betrachter |
| `internal/tui/subagents.go` | Vertragsform von `heddle subagents --json` |
| `internal/tui/markdown.go` | Markdown über goldmark-AST und Lip Gloss, ohne Syntaxhervorhebung |
| `internal/tui/newticket.go` | Formular für Satz, Vorlage oder Issue samt Repo- und Weckwahl |
| `internal/tui/autopilot.go` | Autopilot-Panel: Status, Log, Start/Ziel, Stopp, Fortsetzen |
| `internal/tui/palette.go` | Kommandopalette (`:`) und Pager für Befehlsausgaben |
| `internal/tui/flowmsg.go` | Nachrichten der Flüsse vor dem allgemeinen Update |
| `internal/tui/util.go` | Breite, Kürzen, Auffüllen, Zeitangaben |

Die Leisten liegen in `layout.go` und `panels.go`; ihre Nummern sind die
Sprungtasten. Das Hauptfenster zeigt immer den Kontext der fokussierten Leiste:
bei Posteingang und Tickets das gewählte Ticket, bei Agenten dessen Sitzungen
und Subagenten, bei Status die Lage und beim Autopilot Status und Log. Die
Auswahl folgt dem Cursor, bevor `enter` das Hauptfenster fokussiert.

## Datenfluss

```
heddle list --json ─────┐
heddle inbox --json ────┤
heddle roster --json ───┼── CLISource.Load ── indexLoadedMsg
heddle autopilot … ─────┘                          │
                                                   ▼
                                   Update ──► Model.snapshot / Model.detail
                                                   │
heddle show ID --json ────── LoadTicket ───────────┤
heddle events ID --json ────┐                      │
heddle diff ID --json ──────┼── LoadDetailExtras ──┤
heddle subagents ID --json ─┘                      ▼
                                                 View
```

- `CLISource.Load` ruft `list`, `inbox`, `roster` und `autopilot status` auf.
  Eine frische Ablage ohne Roster ist kein Fehler: `roster` scheitert dann,
  die übrigen Daten erscheinen trotzdem. Team und Fabric fehlen in
  `list --json`; sie werden wie in der VS-Code-Erweiterung über den exakten
  Repo-Pfad aus `roster.teams[].repos` ergänzt und tragen Detailkopf, Filter
  und Board.
- Die Revision kommt aus Größe und Änderungszeit von
  `<home>/heddle.db` und `heddle.db-wal` (`heddle config show --json`,
  Schlüssel `home`). Jede Sekunde wird verglichen; ändert sich der Stand, lädt
  die Oberfläche neu. Nach zehn Sekunden ohne erkannte Änderung erzwingt ein
  Sicherheitslauf einen vollständigen Reload.
- Schreibende Aktionen laufen über `Runner` (die gefundene heddle-Datei) und
  erhöhen die Revision in der Ablage; die Ansicht folgt über die Dateiwache.
  Danach lädt `actionDoneMsg` Index und Ticket neu und hängt den Lauf an das
  Befehlsprotokoll (`@`).
- Der Befehlskatalog der Palette kommt aus `heddle commands --json` und wird
  beim Start einmal geladen (`Options.Catalog`).
- Filter und Suche wirken nur auf die Anzeige, nie auf die Ablage.

## Nachrichten

| Typ | Bedeutung |
| --- | --- |
| `pollTickMsg` | eine Sekunde vergangen; Revision abfragen |
| `revMsg` | Revision gelesen (oder Fehler) |
| `indexLoadedMsg` | `Snapshot` geladen |
| `ticketLoadedMsg` | `show ID` geladen |
| `extrasLoadedMsg` | `events`, `diff`, `subagents` geladen |
| `actionDoneMsg` | heddle-Aufruf beendet; `Result` mit Ausgabe, Exit-Code, Dauer |
| `diffMainMsg` / `diffFileMsg` | Diff-Datei geladen |
| `tea.WindowSizeMsg` | Größe geändert; Ansichten rechnen neu |
| `tea.KeyMsg` | Taste; zuerst Overlays, dann Seite |

Alle Zustandsübergänge laufen durch `Update`. Ein Test kann deshalb ohne
Terminal Tasten senden und `View()` prüfen.

## Eine Ansicht hinzufügen

1. Neuen `panelKind`-Wert in `model.go` anlegen und in `panelCount`,
   `label`, `Focus` und `sidebarHeights` aufnehmen.
2. `func (m *Model) xPanelLines(width, height int) []string` schreiben; die
   Leiste rahmt und beschneidet selbst, die Funktion liefert nur Innenzeilen.
3. In `sidebarPanelView`, `mainLines` und `handleKey` einen Zweig ergänzen.
4. Tasten in `keys.go` als Binding aufnehmen und in `HelpSections` nennen.
5. Test: Fixture in `Snapshot` legen, `newTestModel`, Tasten senden und
   Cursor-/Fokuszustand prüfen; `layout_test.go` prüft die Maße.

Längere Inhalte bekommen eine eigene Zeilenliste mit `Scroll` im Zustand (siehe
`detailState`); die Ansicht schneidet daraus ein Fenster.

## Eine Aktion hinzufügen

1. In `action.go` einen Konstruktor bauen, der exakt die CLI-Argumente liefert.
   `UseActor` nur setzen, wenn der Befehl `--from` kennt; lange Läufe
   (`verify`, `accept`) setzen `Timeout: DefaultLongTimeout`.
2. Im Modell `m.startAction(action)` aufrufen. Während der Laufzeit zeigt die
   Statuszeile den Spinner, danach `actionDoneMsg` die erste Ausgabezeile
   (Fehler in Rot). Bei Erfolg wird der Index neu geladen.
3. Destruktive oder mehrstufige Aktionen nie im TUI nachbauen. Neue
   Schreibwege gehören zuerst in die heddle-CLI.
4. Test in `action_test.go` für die Argumente; der `Runner` wird über den
   Testbinary-Helfer ohne echtes heddle geprüft.

Der Akteur kommt aus `heddle-tui --from NAME` (Standard `mensch`) und wird vom
`Runner` an Befehle mit `--from` gehängt.

## Lesen und Schreiben

`internal/heddle/client.go` startet heddle mit Zeitlimit, fängt beide
Ausgabeströme ein und dekodiert JSON typisiert. Ein fehlendes Ticket erkennt
`CLISource.LoadTicket` an der CLI-Meldung „gibt es nicht“ und liefert
`ErrTicketNotFound`. Alle übrigen Fehler bleiben sichtbar; die Detailabschnitte
zeigen Teilfehler getrennt (`EventsErr`, `DiffErr`, `SessionsErr`).

`CLISource` hält keine Datenbankverbindung: `Close` ist leer. Die einzige
Verbindung zur Ablage ist der Dateistand für die Änderungserkennung.

## Gestaltung und Grenzen

- Deutsch, ruhig, dicht; Statusfarben und Agentenfarben c1…c6 wie im Board.
  Aktive Leisten haben grünen Rahmen und fetten Titel, inaktive bleiben grau.
- `NO_COLOR` und `TERM=dumb` schalten Farben ab; die Markdown-Ausgabe wird
  dann von Steuerzeichen befreit.
- Mindestens 80×24; unter 72 Spalten stehen Leiste und Hauptfenster
  untereinander (Porträt), bei knapper Höhe zeigt die Leiste nur das aktive
  Panel. Das Board zeigt alle sechs Statusspalten; unter 72 Spalten schiebt
  `h`/`l` ein Fenster aus kompakten Spalten.
- Maus ist nicht belegt; die Tastatur deckt alle Funktionen ab.
- Die Abnahme ist erst möglich, wenn jede Diff-Datei im Betrachter geöffnet
  wurde (`changeGate`), und fragt vorher nach (`A`, `p` wechselt `--pr-only`).
- Anhänge öffnet der Systemöffner; ihr Pfad kommt aus `show --json` und wird
  bei Bedarf im Worktree bzw. Repo aufgelöst.
