// Command heddle-tui öffnet die Terminal-Oberfläche für Posteingang,
// Tickets und Board. Gelesen und geschrieben wird ausschließlich über die
// heddle-CLI.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/thilob97/heddle-tui/internal/heddle"
	"github.com/thilob97/heddle-tui/internal/tui"
)

var (
	buildVersion = "dev"
	buildDate    = "unbekannt"
	buildCommit  = "ohne-Git"
)

func main() {
	flags := flag.NewFlagSet("heddle-tui", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	heddlePath := flags.String("heddle", "", "Pfad zum heddle-Programm")
	actor := flags.String("from", "mensch", "Akteur für schreibende Befehle")
	showVersion := flags.Bool("version", false, "Version ausgeben")
	flags.Usage = func() {
		fmt.Fprintln(os.Stderr, "Aufruf: heddle-tui [--heddle PFAD] [--from NAME] [--version]")
		flags.PrintDefaults()
	}
	args := os.Args[1:]
	if len(args) >= 1 && args[0] == "version" {
		printVersion()
		return
	}
	if err := flags.Parse(args); err != nil {
		os.Exit(2)
	}
	if *showVersion {
		printVersion()
		return
	}
	if flags.NArg() > 0 {
		fmt.Fprintf(os.Stderr, "Fehler: unbekannte Argumente: %s\n", strings.Join(flags.Args(), " "))
		os.Exit(2)
	}

	bin, err := heddle.Locate(heddle.LocateOptions{Explicit: *heddlePath})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Fehler: %v\n", err)
		fmt.Fprintln(os.Stderr, "Installieren: https://github.com/thilob97/heddle")
		os.Exit(1)
	}
	client := &heddle.Client{Bin: bin}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	info, versionErr := heddle.Handshake(ctx, client, heddle.MinimumVersion)
	cancel()
	if versionErr != nil {
		fmt.Fprintf(os.Stderr, "Fehler: %v\n", versionErr)
		os.Exit(1)
	}

	catalogCtx, catalogCancel := context.WithTimeout(context.Background(), 15*time.Second)
	catalog, err := tui.LoadCatalog(catalogCtx, client)
	catalogCancel()
	if err != nil {
		// Ohne Katalog bleiben Ansichten und Aktionen der Palette nutzbar.
		catalog = nil
	}

	source := tui.NewCLISource(client)
	defer source.Close()
	runner := &tui.Runner{Bin: bin, Actor: strings.TrimSpace(*actor)}
	if err := tui.Run(tui.Options{
		Source:   source,
		Executor: runner,
		Catalog:  catalog,
		Heddle:   info,
		In:       os.Stdin,
		Out:      os.Stdout,
	}); err != nil {
		fmt.Fprintf(os.Stderr, "Fehler: %v\n", err)
		os.Exit(1)
	}
}

func printVersion() {
	fmt.Printf("heddle-tui %s · %s · %s\n", buildVersion, buildDate, buildCommit)
}
