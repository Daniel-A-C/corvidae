package memeserver

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"flashcards/internal/deck"
	"flashcards/internal/stats"
)

func TestMemeServerAPI(t *testing.T) {
	tmp := t.TempDir()
	memesDir := filepath.Join(tmp, "memes")
	decksDir := filepath.Join(tmp, "decks")
	statsFile := filepath.Join(tmp, "stats.yaml")

	if err := os.MkdirAll(memesDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(decksDir, "Mandarin"), 0755); err != nil {
		t.Fatal(err)
	}

	memeYAML := `memes:
  - id: tpl-coffee-1
    kind: template
    template: drake
    level: HSK1
    panels:
      - label: reject
        tokens:
          - { hanzi: "早", pinyin: "zǎo", tone: 3, meaning: "early" }
          - { hanzi: "睡", pinyin: "shuì", tone: 4, meaning: "sleep" }
      - label: approve
        tokens:
          - { hanzi: "喝", pinyin: "hē", tone: 1, meaning: "drink" }
          - { hanzi: "咖啡", pinyin: "kāfēi", tone: 1, meaning: "coffee" }
    translation: "Sleep early? No. Drink coffee? Yes."
    joke_note: "Late night priorities."
`
	if err := os.WriteFile(filepath.Join(memesDir, "template_memes.yaml"), []byte(memeYAML), 0644); err != nil {
		t.Fatal(err)
	}

	srv, err := New(Config{
		MemesDir:  memesDir,
		DecksDir:  decksDir,
		StatsFile: statsFile,
		Port:      0,
	})
	if err != nil {
		t.Fatalf("New server failed: %v", err)
	}
	handler := srv.Handler()

	// 1. GET /api/feed
	req := httptest.NewRequest(http.MethodGet, "/api/feed", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/feed status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var feedResp struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
		Total int `json:"total"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &feedResp); err != nil {
		t.Fatal(err)
	}
	if feedResp.Total != 1 || len(feedResp.Items) != 1 || feedResp.Items[0].ID != "tpl-coffee-1" {
		t.Fatalf("unexpected feed response: %+v", feedResp)
	}

	// 2. POST /api/react -> updates progress.yaml and stats.yaml
	body := bytes.NewBufferString(`{"id":"tpl-coffee-1","reaction":"got_it"}`)
	req = httptest.NewRequest(http.MethodPost, "/api/react", body)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/react status = %d, body = %s", rec.Code, rec.Body.String())
	}
	st, err := stats.Load(statsFile)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Days) == 0 {
		t.Fatalf("expected stats.yaml to record meme view")
	}

	// 3. POST /api/mark -> adds to decks/marked.yaml, then toggles off
	markBody := bytes.NewBufferString(`{"character":"咖啡","pinyin":"kāfēi","meaning":"coffee","meme_id":"tpl-coffee-1"}`)
	req = httptest.NewRequest(http.MethodPost, "/api/mark", markBody)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/mark status = %d, body = %s", rec.Code, rec.Body.String())
	}
	md, err := deck.LoadDeck(filepath.Join(decksDir, "marked.yaml"))
	if err != nil || len(md.Cards) != 1 || md.Cards[0].Character != "咖啡" {
		t.Fatalf("expected 咖啡 in marked.yaml, got %+v (err=%v)", md.Cards, err)
	}

	// Toggle off
	markBody2 := bytes.NewBufferString(`{"character":"咖啡"}`)
	req = httptest.NewRequest(http.MethodPost, "/api/mark", markBody2)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/mark toggle-off status = %d", rec.Code)
	}
	if _, err := os.Stat(filepath.Join(decksDir, "marked.yaml")); !os.IsNotExist(err) {
		t.Fatalf("expected marked.yaml to be removed when empty")
	}

	// 4. POST /api/reload
	req = httptest.NewRequest(http.MethodPost, "/api/reload", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/reload status = %d", rec.Code)
	}
}
