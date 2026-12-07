package ui

import (
	"context"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"flashcards/internal/memeserver"
	"flashcards/internal/stats"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// OpenBrowser opens url in the user's default desktop browser.
func OpenBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	return cmd.Start()
}

func (m Model) startMemesServer() (tea.Model, tea.Cmd) {
	if m.MemesServer != nil {
		_ = OpenBrowser(m.MemesServerURL)
		m.State = StateMemesServer
		return m, nil
	}

	memesDir := "memes"
	port := 8484
	statsFile := ""
	if m.Config != nil {
		if m.Config.MemesDir != "" {
			memesDir = m.Config.MemesDir
		}
		if m.Config.MemesPort > 0 {
			port = m.Config.MemesPort
		}
		statsFile = m.Config.StatsFile
	}

	srv, err := memeserver.New(memeserver.Config{
		MemesDir:  memesDir,
		DecksDir:  m.BaseDir,
		StatsFile: statsFile,
		Port:      port,
	})
	if err != nil {
		m.StatusMessage = fmt.Sprintf("Could not initialize Meme Feed: %v", err)
		return m, nil
	}

	url, err := srv.Start()
	if err != nil {
		m.StatusMessage = fmt.Sprintf("Could not start Meme Feed server: %v", err)
		return m, nil
	}

	m.MemesServer = srv
	m.MemesServerURL = url
	m.State = StateMemesServer
	_ = OpenBrowser(url)
	return m, nil
}

func (m *Model) stopMemesServer() {
	if m.MemesServer == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = m.MemesServer.Stop(ctx)
	m.MemesServer = nil
	m.MemesServerURL = ""
	// Refresh marked deck & stats in case the user starred words or scrolled memes in the browser.
	m.LoadMarkedDeck()
	if m.Config != nil && m.Config.StatsFile != "" {
		if st, err := stats.Load(m.Config.StatsFile); err == nil {
			m.Stats = st
		}
	}
}

func (m Model) updateMemesServer(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "o", "enter":
		if m.MemesServerURL != "" {
			_ = OpenBrowser(m.MemesServerURL)
			m.StatusMessage = "Opened Meme Feed in your browser."
		}
	case "r":
		if m.MemesServer != nil {
			if err := m.MemesServer.Reload(); err != nil {
				m.StatusMessage = fmt.Sprintf("Reload error: %v", err)
			} else {
				m.StatusMessage = fmt.Sprintf("Reloaded %d memes from disk.", m.MemesServer.MemeCount())
			}
		}
	case "esc", "q":
		m.stopMemesServer()
		m.StatusMessage = ""
		m.State = StateModeSelect
	}
	return m, nil
}

func (m Model) viewMemesServer() string {
	frameWidth := m.frameWidth()
	var b strings.Builder

	b.WriteString(renderSplitLine(
		SectionTitleStyle.Render("Mandarin Meme Feed (Browser)"),
		CorrectStyle.Render("● LIVE"),
		frameWidth,
	) + "\n")
	b.WriteString(renderDivider(frameWidth) + "\n\n")

	count := 0
	if m.MemesServer != nil {
		count = m.MemesServer.MemeCount()
	}

	b.WriteString("  Local Feed URL:  " + KeyStyle.Render(m.MemesServerURL) + "\n")
	b.WriteString(fmt.Sprintf("  Loaded Memes:    %s\n\n", CorrectStyle.Render(fmt.Sprintf("%d", count))))
	b.WriteString(HintStyle.Render("  Scroll with j/k or mouse wheel in your desktop browser.") + "\n")
	b.WriteString(HintStyle.Render("  Starred words sync straight to decks/marked.yaml and stats.yaml.") + "\n")
	b.WriteString(HintStyle.Render("  Drop real meme screenshots in memes/inbox/ and run the Antigravity ingest skill.") + "\n")

	if m.StatusMessage != "" {
		b.WriteString("\n  " + PinyinStyle.Render(m.StatusMessage) + "\n")
	}

	b.WriteString("\n" + renderDivider(frameWidth) + "\n")
	footerRaw := fmt.Sprintf("[%s] Open Browser  •  [%s] Reload YAML  •  [%s] Stop & Main Menu",
		KeyStyle.Render("o"), KeyStyle.Render("r"), KeyStyle.Render("Esc / q"))
	b.WriteString(lipgloss.NewStyle().Width(frameWidth).Align(lipgloss.Left).Render(HintStyle.Render(footerRaw)))
	return renderFrame(frameWidth, b.String())
}
