package deck

import (
	"path/filepath"
	"testing"
)

func TestNaturalLess(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"balatro2.yaml", "balatro10.yaml", true},
		{"balatro10.yaml", "balatro2.yaml", false},
		{"05_mirror.yaml", "06_hogwarts.yaml", true},
		{"06_hogwarts.yaml", "07_power.yaml", true},
		{"01_a/10_z.yaml", "02_b/01_a.yaml", true},
	}
	for _, tc := range cases {
		if got := NaturalLess(tc.a, tc.b); got != tc.want {
			t.Errorf("NaturalLess(%q, %q) = %v, want %v", tc.a, tc.b, got, tc.want)
		}
	}
}

func makeCards(prefix string, count int, reviewed bool) []Flashcard {
	cards := make([]Flashcard, count)
	for i := 0; i < count; i++ {
		c := Flashcard{
			Character: prefix + string(rune('A'+i)),
			Meaning:   "meaning",
			Interval:  1,
			Ease:      2.5,
		}
		if reviewed {
			c.Reps = 1
			c.NextReview = "2099-01-01"
		}
		cards[i] = c
	}
	return cards
}

func TestRecommendNewBatchNextSiblingAfterSelected(t *testing.T) {
	tmp := t.TempDir()

	// Folder with 01 (unlearned), 05 & 06 (selected & studied), 07 (unlearned - should be picked!)
	_ = SaveDeck(filepath.Join(tmp, "Mandarin/HP/01_intro.yaml"), Deck{
		Cards: makeCards("i", 5, false),
	})
	_ = SaveDeck(filepath.Join(tmp, "Mandarin/HP/05_mirror.yaml"), Deck{
		Selected: true,
		Cards:    makeCards("m", 5, true),
	})
	_ = SaveDeck(filepath.Join(tmp, "Mandarin/HP/06_rivalry.yaml"), Deck{
		Selected: true,
		Cards:    makeCards("r", 5, true),
	})
	_ = SaveDeck(filepath.Join(tmp, "Mandarin/HP/07_power.yaml"), Deck{
		Cards: makeCards("p", 12, false),
	})
	_ = SaveDeck(filepath.Join(tmp, "French/basics.yaml"), Deck{
		Cards: makeCards("f", 5, false),
	})

	batch, err := RecommendNewBatch(tmp, []string{"Mandarin/HP/05_mirror.yaml", "Mandarin/HP/06_rivalry.yaml"}, 10)
	if err != nil {
		t.Fatalf("RecommendNewBatch failed: %v", err)
	}
	if len(batch.Cards) != 10 {
		t.Fatalf("expected 10 cards, got %d", len(batch.Cards))
	}
	if batch.PrimaryDeckRel != "Mandarin/HP/07_power.yaml" {
		t.Fatalf("expected PrimaryDeckRel Mandarin/HP/07_power.yaml, got %q", batch.PrimaryDeckRel)
	}
	if batch.RemainingInDeck != 2 {
		t.Errorf("expected 2 remaining in deck, got %d", batch.RemainingInDeck)
	}
	if len(batch.NewlyAddedRels) != 1 || batch.NewlyAddedRels[0] != "Mandarin/HP/07_power.yaml" {
		t.Errorf("expected NewlyAddedRels=[Mandarin/HP/07_power.yaml], got %v", batch.NewlyAddedRels)
	}
}

func TestRecommendNewBatchContinuesSelectedDeckFirst(t *testing.T) {
	tmp := t.TempDir()

	cards := append(makeCards("s", 5, true), makeCards("n", 4, false)...)
	_ = SaveDeck(filepath.Join(tmp, "Mandarin/HP/07_power.yaml"), Deck{
		Selected: true,
		Cards:    cards,
	})
	_ = SaveDeck(filepath.Join(tmp, "Mandarin/HP/08_desire.yaml"), Deck{
		Cards: makeCards("d", 10, false),
	})

	// Request batch of 6 -> should take 4 remaining from 07_power + 2 from 08_desire
	batch, err := RecommendNewBatch(tmp, []string{"Mandarin/HP/07_power.yaml"}, 6)
	if err != nil {
		t.Fatalf("RecommendNewBatch failed: %v", err)
	}
	if len(batch.Cards) != 6 {
		t.Fatalf("expected 6 cards, got %d", len(batch.Cards))
	}
	if batch.PrimaryDeckRel != "Mandarin/HP/07_power.yaml" {
		t.Errorf("expected PrimaryDeckRel 07_power, got %q", batch.PrimaryDeckRel)
	}
	if batch.RemainingInDeck != 0 {
		t.Errorf("expected 0 remaining in 07_power, got %d", batch.RemainingInDeck)
	}
	// Only 08_desire should be newly added (07_power was already selected)
	if len(batch.NewlyAddedRels) != 1 || batch.NewlyAddedRels[0] != "Mandarin/HP/08_desire.yaml" {
		t.Errorf("expected NewlyAddedRels=[Mandarin/HP/08_desire.yaml], got %v", batch.NewlyAddedRels)
	}
}

func TestRecommendNewBatchNaturalOrderAndNoSelectedFallback(t *testing.T) {
	tmp := t.TempDir()

	// balatro2 studied, balatro3 and balatro10 unstudied, no decks selected
	_ = SaveDeck(filepath.Join(tmp, "Mandarin/Balatro/balatro2.yaml"), Deck{
		Cards: makeCards("b", 3, true),
	})
	_ = SaveDeck(filepath.Join(tmp, "Mandarin/Balatro/balatro3.yaml"), Deck{
		Cards: makeCards("c", 5, false),
	})
	_ = SaveDeck(filepath.Join(tmp, "Mandarin/Balatro/balatro10.yaml"), Deck{
		Cards: makeCards("d", 5, false),
	})

	batch, err := RecommendNewBatch(tmp, nil, 5)
	if err != nil {
		t.Fatalf("RecommendNewBatch failed: %v", err)
	}
	if batch.PrimaryDeckRel != "Mandarin/Balatro/balatro3.yaml" {
		t.Fatalf("expected balatro3.yaml after balatro2.yaml, got %q", batch.PrimaryDeckRel)
	}
}

func TestRecommendNewBatchAllLearned(t *testing.T) {
	tmp := t.TempDir()
	_ = SaveDeck(filepath.Join(tmp, "Mandarin/basics.yaml"), Deck{
		Selected: true,
		Cards:    makeCards("m", 4, true),
	})

	batch, err := RecommendNewBatch(tmp, []string{"Mandarin/basics.yaml"}, 10)
	if err != nil {
		t.Fatalf("RecommendNewBatch failed: %v", err)
	}
	if len(batch.Cards) != 0 || batch.TotalNewAvail != 0 {
		t.Fatalf("expected 0 new cards, got cards=%d avail=%d", len(batch.Cards), batch.TotalNewAvail)
	}
}
