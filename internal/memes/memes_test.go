package memes

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoadAndValidateMemes(t *testing.T) {
	dir := t.TempDir()
	validYAML := `memes:
  - id: tpl-test-1
    kind: template
    template: drake
    level: HSK1
    tags: [coffee]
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
    punchline:
      panel_index: 1
      token_index: 1
      options: ["咖啡", "水", "猫", "茶"]
`
	if err := os.WriteFile(filepath.Join(dir, "template_memes.yaml"), []byte(validYAML), 0644); err != nil {
		t.Fatal(err)
	}

	loaded, errs := ValidateDir(dir)
	if len(errs) != 0 {
		t.Fatalf("expected 0 validation errors, got %v", errs)
	}
	if len(loaded) != 1 || loaded[0].ID != "tpl-test-1" {
		t.Fatalf("unexpected loaded memes: %+v", loaded)
	}
}

func TestValidateDetectsErrors(t *testing.T) {
	dir := t.TempDir()
	badYAML := `memes:
  - id: bad-1
    kind: template
    template: unknown_tpl
    panels: []
    translation: ""
  - id: bad-real
    kind: real
    image: assets/missing.png
    panels:
      - tokens:
          - { hanzi: "哈哈", pinyin: "hāhā", tone: 1, meaning: "haha" }
    translation: "haha"
`
	if err := os.WriteFile(filepath.Join(dir, "bad.yaml"), []byte(badYAML), 0644); err != nil {
		t.Fatal(err)
	}

	_, errs := ValidateDir(dir)
	if len(errs) < 3 {
		t.Fatalf("expected at least 3 validation errors, got %d: %v", len(errs), errs)
	}
}

func TestProgressStoreAndRankFeed(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 7, 13, 0, 0, 0, time.UTC)

	ps, err := LoadProgress(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := ps.Record("m1", "got_it", now); err != nil {
		t.Fatal(err)
	}
	if err := ps.Record("m2", "confused", now.AddDate(0, 0, -1)); err != nil {
		t.Fatal(err)
	}

	reloaded, err := LoadProgress(dir)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Entries["m1"].Views != 1 || reloaded.Entries["m1"].Reaction != "got_it" {
		t.Fatalf("unexpected progress entry for m1: %+v", reloaded.Entries["m1"])
	}

	all := []Meme{
		{
			ID: "m1", Kind: "template", Template: "drake", Level: "HSK1",
			Panels:      []Panel{{Tokens: []Token{{Hanzi: "你好"}}}},
			Translation: "Hello",
		},
		{
			ID: "m2", Kind: "template", Template: "doge", Level: "HSK2",
			Panels:      []Panel{{Tokens: []Token{{Hanzi: "咖啡"}, {Hanzi: "好喝"}}}},
			Translation: "Coffee is tasty",
		},
		{
			ID: "m3", Kind: "template", Template: "panda_react", Level: "HSK1",
			Panels:      []Panel{{Tokens: []Token{{Hanzi: "咖啡"}, {Hanzi: "为什么"}}}},
			Translation: "Why coffee",
		},
	}

	vocab := VocabProfile{
		InDecks: map[string]bool{"咖啡": true, "你好": true},
		Known:   map[string]bool{"咖啡": true, "你好": true},
		Marked:  map[string]bool{"为什么": true},
		Due:     map[string]bool{"咖啡": true},
	}

	feed := RankFeed(all, reloaded, vocab, FeedOptions{}, now)
	if len(feed) != 3 {
		t.Fatalf("expected 3 items, got %d", len(feed))
	}
	// m3 is unseen + has both a marked word and a due word -> should rank #1
	if feed[0].ID != "m3" {
		t.Fatalf("expected m3 ranked first, got %s (scores: %+v)", feed[0].ID, feed)
	}
	// m1 was already seen today -> should rank last
	if feed[2].ID != "m1" {
		t.Fatalf("expected m1 ranked last, got %s", feed[2].ID)
	}

	// Test "confused" filter
	confused := RankFeed(all, reloaded, vocab, FeedOptions{Only: "confused"}, now)
	if len(confused) != 1 || confused[0].ID != "m2" {
		t.Fatalf("expected only m2 for confused filter, got %+v", confused)
	}
}
