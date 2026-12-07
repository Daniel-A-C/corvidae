package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"flashcards/internal/config"
	"flashcards/internal/memes"
	"flashcards/internal/memeserver"
	"flashcards/internal/ui"
	tea "github.com/charmbracelet/bubbletea"
)

func main() {
	var configPath string
	flag.StringVar(&configPath, "config", config.DefaultConfigPath, "path to persistent config.yaml")
	flag.StringVar(&configPath, "c", config.DefaultConfigPath, "path to persistent config.yaml (shorthand)")

	var decksDir string
	flag.StringVar(&decksDir, "decks", config.DefaultDecksDir, "path to the decks directory")
	flag.StringVar(&decksDir, "d", config.DefaultDecksDir, "path to the decks directory (shorthand)")

	var textsDir string
	flag.StringVar(&textsDir, "texts", config.DefaultTextsDir, "path to the memorization texts directory")
	flag.StringVar(&textsDir, "t", config.DefaultTextsDir, "path to the memorization texts directory (shorthand)")

	var readingDir string
	flag.StringVar(&readingDir, "reading", config.DefaultReadingDir, "path to the reading translation texts directory")
	flag.StringVar(&readingDir, "r", config.DefaultReadingDir, "path to the reading translation texts directory (shorthand)")

	var forgeDir string
	flag.StringVar(&forgeDir, "forge", config.DefaultForgeDir, "path to the Morpheme Forge lexicon & progress directory")
	flag.StringVar(&forgeDir, "f", config.DefaultForgeDir, "path to the Morpheme Forge lexicon & progress directory (shorthand)")

	var memesDir string
	flag.StringVar(&memesDir, "memes-dir", config.DefaultMemesDir, "path to the Mandarin memes directory")

	var launchMemes bool
	flag.BoolVar(&launchMemes, "memes", false, "launch the Mandarin Meme Feed local web server and open the browser")

	var memesPort int
	flag.IntVar(&memesPort, "port", config.DefaultMemesPort, "port for the Mandarin Meme Feed local web server")

	var noOpen bool
	flag.BoolVar(&noOpen, "no-open", false, "do not automatically open the browser when using --memes")

	var validateMemes bool
	flag.BoolVar(&validateMemes, "validate-memes", false, "validate all YAML files in the memes directory and exit")

	var memorizeOptions int
	flag.IntVar(&memorizeOptions, "options", 5, "number of choices in Memorize by Options mode (2-5)")
	flag.IntVar(&memorizeOptions, "o", 5, "number of choices in Memorize by Options mode (2-5) (shorthand)")

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: %s [options]\n\nOptions:\n", filepath.Base(os.Args[0]))
		flag.PrintDefaults()
	}
	flag.Parse()

	cfg, err := config.Load(configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warning: could not load %s: %v (using defaults)\n", configPath, err)
		cfg = config.Default()
		cfg.FilePath = configPath
	}

	explicitFlags := make(map[string]bool)
	flag.Visit(func(f *flag.Flag) {
		explicitFlags[f.Name] = true
	})

	if explicitFlags["decks"] || explicitFlags["d"] {
		cfg.DecksDir = decksDir
	}
	if explicitFlags["texts"] || explicitFlags["t"] {
		cfg.TextsDir = textsDir
	}
	if explicitFlags["reading"] || explicitFlags["r"] {
		cfg.ReadingDir = readingDir
	}
	if explicitFlags["forge"] || explicitFlags["f"] {
		cfg.ForgeDir = forgeDir
	}
	if explicitFlags["memes-dir"] {
		cfg.MemesDir = memesDir
	}
	if explicitFlags["port"] && memesPort > 0 && memesPort <= 65535 {
		cfg.MemesPort = memesPort
	}
	if (explicitFlags["options"] || explicitFlags["o"]) && memorizeOptions >= 2 && memorizeOptions <= 5 {
		cfg.MemorizeOptions = memorizeOptions
	}

	if validateMemes {
		loaded, errs := memes.ValidateDir(cfg.MemesDir)
		if len(errs) > 0 {
			for _, e := range errs {
				fmt.Fprintf(os.Stderr, "INVALID: %v\n", e)
			}
			os.Exit(1)
		}
		fmt.Printf("OK: validated %d memes in %s\n", len(loaded), cfg.MemesDir)
		return
	}

	if launchMemes {
		srv, err := memeserver.New(memeserver.Config{
			MemesDir:  cfg.MemesDir,
			DecksDir:  cfg.DecksDir,
			StatsFile: cfg.StatsFile,
			Port:      cfg.MemesPort,
		})
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error starting Mandarin Meme Feed: %v\n", err)
			os.Exit(1)
		}
		url, err := srv.Start()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error listening for Mandarin Meme Feed: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Corvidae Mandarin Meme Feed running at %s (%d memes loaded)\n", url, srv.MemeCount())
		fmt.Println("Press Ctrl+C to stop.")
		if !noOpen {
			_ = ui.OpenBrowser(url)
		}
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
		<-sigCh
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Stop(ctx)
		return
	}

	initialModel := ui.NewWithConfig(cfg)
	if (explicitFlags["options"] || explicitFlags["o"]) && memorizeOptions >= 2 && memorizeOptions <= 5 {
		initialModel.SetMemorizeOptionCount(memorizeOptions)
	}

	p := tea.NewProgram(initialModel, tea.WithMouseCellMotion())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error running Corvidae: %v\n", err)
		os.Exit(1)
	}
}
