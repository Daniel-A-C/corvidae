package memes

import (
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"

	"flashcards/internal/deck"
)

// VocabProfile captures the user's known, due, and marked Mandarin words from Corvidae's decks.
type VocabProfile struct {
	InDecks map[string]bool
	Known   map[string]bool
	Due     map[string]bool
	Marked  map[string]bool
}

// LoadVocabProfile scans decks/Mandarin (falling back to decksDir) and decks/marked.yaml.
func LoadVocabProfile(decksDir string, now time.Time) VocabProfile {
	vp := VocabProfile{
		InDecks: make(map[string]bool),
		Known:   make(map[string]bool),
		Due:     make(map[string]bool),
		Marked:  make(map[string]bool),
	}
	if decksDir == "" {
		return vp
	}
	if now.IsZero() {
		now = time.Now()
	}
	today := now.Format("2006-01-02")

	// Scan marked.yaml first
	markedPath := filepath.Join(decksDir, "marked.yaml")
	if md, err := deck.LoadDeck(markedPath); err == nil {
		for _, c := range md.Cards {
			ch := strings.TrimSpace(c.Character)
			if ch != "" {
				vp.Marked[ch] = true
				vp.InDecks[ch] = true
			}
		}
	}

	// Prefer Mandarin subdirectory if it exists
	scanRoot := filepath.Join(decksDir, "Mandarin")
	if info, err := os.Stat(scanRoot); err != nil || !info.IsDir() {
		scanRoot = decksDir
	}

	files, err := deck.GetAllDeckFiles(scanRoot, "")
	if err != nil {
		return vp
	}
	for _, rel := range files {
		if filepath.Base(rel) == "marked.yaml" {
			continue
		}
		d, err := deck.LoadDeck(filepath.Join(scanRoot, rel))
		if err != nil {
			continue
		}
		for _, c := range d.Cards {
			ch := strings.TrimSpace(c.Character)
			if ch == "" || !containsHan(ch) {
				continue
			}
			vp.InDecks[ch] = true
			if c.Reps > 0 {
				vp.Known[ch] = true
			}
			if c.IsDue(today) {
				vp.Due[ch] = true
			}
		}
	}

	return vp
}

// RankFeed filters, enriches, and scores memes for an engaging i+1 feed experience.
func RankFeed(all []Meme, progress *ProgressStore, vocab VocabProfile, opts FeedOptions, now time.Time) []FeedItem {
	if now.IsZero() {
		now = time.Now()
	}
	today := now.Format("2006-01-02")

	kindFilter := strings.ToLower(strings.TrimSpace(opts.Kind))
	levelFilter := strings.ToUpper(strings.TrimSpace(opts.Level))
	onlyFilter := strings.ToLower(strings.TrimSpace(opts.Only))

	items := make([]FeedItem, 0, len(all))
	for _, m := range all {
		if kindFilter != "" && kindFilter != "all" && strings.ToLower(m.Kind) != kindFilter {
			continue
		}
		if levelFilter != "" && levelFilter != "ALL" && strings.ToUpper(m.Level) != levelFilter {
			continue
		}

		var pe *ProgressEntry
		if progress != nil && progress.Entries != nil {
			pe = progress.Entries[m.ID]
		}
		views := 0
		lastSeen := ""
		reaction := ""
		if pe != nil {
			views = pe.Views
			lastSeen = pe.LastSeen
			reaction = pe.Reaction
		}

		if onlyFilter == "confused" && reaction != "confused" {
			continue
		}
		if onlyFilter == "unseen" && views > 0 {
			continue
		}

		// Enrich panels and compute vocab stats
		feedPanels := make([]FeedPanel, len(m.Panels))
		hanziWords := 0
		knownWords := 0
		dueMatches := 0
		markedMatches := 0
		seenWords := make(map[string]bool)

		for pi, p := range m.Panels {
			fp := FeedPanel{
				Label:  p.Label,
				Tokens: make([]FeedToken, len(p.Tokens)),
			}
			for ti, tok := range p.Tokens {
				inDecks := vocab.InDecks[tok.Hanzi]
				isMarked := vocab.Marked[tok.Hanzi]
				isDue := vocab.Due[tok.Hanzi]
				fp.Tokens[ti] = FeedToken{
					Token:    tok,
					InDecks:  inDecks,
					IsMarked: isMarked,
					IsDue:    isDue,
				}
				if containsHan(tok.Hanzi) && !seenWords[tok.Hanzi] {
					seenWords[tok.Hanzi] = true
					hanziWords++
					if vocab.Known[tok.Hanzi] || inDecks {
						knownWords++
					}
					if isDue {
						dueMatches++
					}
					if isMarked {
						markedMatches++
					}
				}
			}
			feedPanels[pi] = fp
		}

		knownRatio := 0.0
		if hanziWords > 0 {
			knownRatio = float64(knownWords) / float64(hanziWords)
		}

		score := computeFeedScore(views, lastSeen, reaction, knownRatio, dueMatches, markedMatches, today)

		items = append(items, FeedItem{
			ID:            m.ID,
			Kind:          m.Kind,
			Template:      m.Template,
			Image:         m.Image,
			Level:         m.Level,
			Tags:          m.Tags,
			Source:        m.Source,
			Panels:        feedPanels,
			Translation:   m.Translation,
			JokeNote:      m.JokeNote,
			Punchline:     m.Punchline,
			Views:         views,
			LastSeen:      lastSeen,
			Reaction:      reaction,
			KnownRatio:    math.Round(knownRatio*100) / 100,
			DueMatches:    dueMatches,
			MarkedMatches: markedMatches,
			Score:         math.Round(score*10) / 10,
		})
	}

	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Score != items[j].Score {
			return items[i].Score > items[j].Score
		}
		return items[i].ID < items[j].ID
	})

	return items
}

func computeFeedScore(views int, lastSeen, reaction string, knownRatio float64, dueMatches, markedMatches int, today string) float64 {
	score := 50.0

	// 1. Freshness: strongly favor unseen memes; push down memes already seen today.
	if views == 0 {
		score += 30.0
	} else {
		score -= math.Min(float64(views)*4.0, 20.0)
		if lastSeen == today {
			score -= 25.0
		}
	}

	// 2. Resurface "confused" memes once a new day starts.
	if reaction == "confused" && lastSeen != today {
		score += 18.0
	}

	// 3. i+1 Comprehensible Input sweet spot: 60%–90% known tokens.
	if knownRatio >= 0.60 && knownRatio <= 0.90 {
		score += 20.0
	} else if knownRatio > 0.30 {
		score += 10.0 * knownRatio
	}

	// 4. Boost memes containing the user's starred/marked or due deck words.
	score += math.Min(float64(markedMatches)*12.0, 24.0)
	score += math.Min(float64(dueMatches)*8.0, 16.0)

	return score
}

func containsHan(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}
