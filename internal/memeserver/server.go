// Package memeserver serves Corvidae's local desktop browser Mandarin Meme Feed.
package memeserver

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"flashcards/internal/deck"
	"flashcards/internal/memes"
	"flashcards/internal/stats"
)

//go:embed web/*
var webFS embed.FS

// Config configures the local Mandarin Meme Feed HTTP server.
type Config struct {
	MemesDir  string
	DecksDir  string
	StatsFile string
	Port      int
}

// Server hosts the desktop browser vertical meme feed and JSON API.
type Server struct {
	cfg      Config
	mu       sync.Mutex
	allMemes []memes.Meme
	progress *memes.ProgressStore
	stats    *stats.Store
	vocab    memes.VocabProfile

	httpServer *http.Server
	addr       string
}

// New initializes a Server and loads memes, progress, decks, and stats from disk.
func New(cfg Config) (*Server, error) {
	if cfg.MemesDir == "" {
		cfg.MemesDir = "memes"
	}
	if cfg.DecksDir == "" {
		cfg.DecksDir = "decks"
	}
	if cfg.StatsFile == "" {
		cfg.StatsFile = "stats.yaml"
	}
	if cfg.Port <= 0 {
		cfg.Port = 8484
	}

	s := &Server{cfg: cfg}
	if err := s.Reload(); err != nil {
		return nil, err
	}
	return s, nil
}

// Reload re-reads memes/*.yaml, progress.yaml, decks/, and stats.yaml from disk.
func (s *Server) Reload() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	loaded, _ := memes.ValidateDir(s.cfg.MemesDir)
	ps, err := memes.LoadProgress(s.cfg.MemesDir)
	if err != nil {
		return err
	}
	st, err := stats.Load(s.cfg.StatsFile)
	if err != nil {
		st = stats.NewEmpty(s.cfg.StatsFile)
	}
	vp := memes.LoadVocabProfile(s.cfg.DecksDir, time.Now())

	s.allMemes = loaded
	s.progress = ps
	s.stats = st
	s.vocab = vp
	return nil
}

// MemeCount returns the number of currently loaded memes.
func (s *Server) MemeCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.allMemes)
}

// URL returns the running server URL (e.g. http://127.0.0.1:8484).
func (s *Server) URL() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.addr != "" {
		return "http://" + s.addr
	}
	return fmt.Sprintf("http://127.0.0.1:%d", s.cfg.Port)
}

// Handler builds the HTTP router for the meme feed UI, assets, and JSON API.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/feed", s.handleFeed)
	mux.HandleFunc("POST /api/react", s.handleReact)
	mux.HandleFunc("POST /api/mark", s.handleMark)
	mux.HandleFunc("POST /api/reload", s.handleReload)
	mux.HandleFunc("GET /api/stats", s.handleStats)

	// Serve real meme images from memes/assets/
	assetsDir := filepath.Join(s.cfg.MemesDir, "assets")
	mux.Handle("/assets/", http.StripPrefix("/assets/", http.FileServer(http.Dir(assetsDir))))

	// Serve embedded web UI
	sub, _ := fs.Sub(webFS, "web")
	fileServer := http.FileServer(http.FS(sub))
	mux.Handle("/", fileServer)

	return mux
}

// Start binds to 127.0.0.1:<Port> and begins serving in a background goroutine.
func (s *Server) Start() (string, error) {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", s.cfg.Port))
	if err != nil {
		return "", fmt.Errorf("listen on 127.0.0.1:%d: %w", s.cfg.Port, err)
	}

	s.mu.Lock()
	s.addr = ln.Addr().String()
	s.httpServer = &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	srv := s.httpServer
	url := "http://" + s.addr
	s.mu.Unlock()

	go func() {
		_ = srv.Serve(ln)
	}()

	return url, nil
}

// Stop gracefully shuts down the HTTP server.
func (s *Server) Stop(ctx context.Context) error {
	s.mu.Lock()
	srv := s.httpServer
	s.httpServer = nil
	s.mu.Unlock()
	if srv == nil {
		return nil
	}
	return srv.Shutdown(ctx)
}

func (s *Server) handleFeed(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	opts := memes.FeedOptions{
		Kind:  q.Get("kind"),
		Level: q.Get("level"),
		Only:  q.Get("only"),
	}

	s.mu.Lock()
	now := time.Now()
	items := memes.RankFeed(s.allMemes, s.progress, s.vocab, opts, now)
	resp := map[string]any{
		"items": items,
		"total": len(s.allMemes),
		"stats": s.statsSnapshotLocked(now),
	}
	s.mu.Unlock()

	writeJSON(w, http.StatusOK, resp)
}

type reactRequest struct {
	ID       string `json:"id"`
	Reaction string `json:"reaction"` // "got_it" | "confused" | "seen" | "clear"
}

func (s *Server) handleReact(w http.ResponseWriter, r *http.Request) {
	var req reactRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}
	req.ID = strings.TrimSpace(req.ID)
	if req.ID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing meme id"})
		return
	}

	s.mu.Lock()
	now := time.Now()
	if err := s.progress.Record(req.ID, req.Reaction, now); err != nil {
		s.mu.Unlock()
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if req.Reaction != "clear" {
		s.stats.RecordMemeView(now)
	}
	entry := s.progress.Entries[req.ID]
	snap := s.statsSnapshotLocked(now)
	s.mu.Unlock()

	writeJSON(w, http.StatusOK, map[string]any{
		"id":       req.ID,
		"views":    entry.Views,
		"reaction": entry.Reaction,
		"stats":    snap,
	})
}

type markRequest struct {
	Character string `json:"character"`
	Pinyin    string `json:"pinyin"`
	Meaning   string `json:"meaning"`
	MemeID    string `json:"meme_id"`
}

func (s *Server) handleMark(w http.ResponseWriter, r *http.Request) {
	var req markRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}
	req.Character = strings.TrimSpace(req.Character)
	if req.Character == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing character"})
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	markedPath := filepath.Join(s.cfg.DecksDir, "marked.yaml")
	d, err := deck.LoadDeck(markedPath)
	if err != nil {
		d = deck.Deck{}
	}

	// Toggle: remove if already present, otherwise append.
	foundIdx := -1
	for i, c := range d.Cards {
		if strings.TrimSpace(c.Character) == req.Character {
			foundIdx = i
			break
		}
	}

	marked := false
	if foundIdx >= 0 {
		d.Cards = append(d.Cards[:foundIdx], d.Cards[foundIdx+1:]...)
		delete(s.vocab.Marked, req.Character)
	} else {
		deckRef := "Mandarin/Memes"
		if req.MemeID != "" {
			deckRef = "Mandarin/Memes/" + req.MemeID
		}
		d.Cards = append(d.Cards, deck.Flashcard{
			Character: req.Character,
			Pinyin:    strings.TrimSpace(req.Pinyin),
			Meaning:   strings.TrimSpace(req.Meaning),
			Language:  "Mandarin",
			Deck:      deckRef,
		})
		s.vocab.Marked[req.Character] = true
		s.vocab.InDecks[req.Character] = true
		marked = true
	}

	if len(d.Cards) == 0 {
		_ = os.Remove(markedPath)
	} else {
		if err := os.MkdirAll(filepath.Dir(markedPath), 0755); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if err := deck.SaveDeck(markedPath, d); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"character":    req.Character,
		"marked":       marked,
		"marked_count": len(d.Cards),
	})
}

func (s *Server) handleReload(w http.ResponseWriter, r *http.Request) {
	if err := s.Reload(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	s.mu.Lock()
	now := time.Now()
	total := len(s.allMemes)
	snap := s.statsSnapshotLocked(now)
	s.mu.Unlock()

	writeJSON(w, http.StatusOK, map[string]any{
		"reloaded": true,
		"total":    total,
		"stats":    snap,
	})
}

func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	snap := s.statsSnapshotLocked(time.Now())
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) statsSnapshotLocked(now time.Time) map[string]any {
	todayKey := now.Format("2006-01-02")
	todayMemes := 0
	if s.stats != nil && s.stats.Days != nil {
		if d := s.stats.Days[todayKey]; d != nil {
			todayMemes = d.MemesViewed
		}
	}
	streak := 0
	if s.stats != nil {
		streak = s.stats.CurrentStreak(now)
	}
	return map[string]any{
		"today_memes":  todayMemes,
		"streak":       streak,
		"marked_count": len(s.vocab.Marked),
		"total_memes":  len(s.allMemes),
	}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
