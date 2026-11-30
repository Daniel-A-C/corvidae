// Package deck provides flashcard and deck data models and disk persistence.
package deck

import "fmt"

// Flashcard represents an individual flashcard item with spaced repetition metadata.
type Flashcard struct {
	Character     string  `yaml:"character"`
	Pinyin        string  `yaml:"pinyin,omitempty"`
	Pronunciation string  `yaml:"pronunciation,omitempty"`
	Meaning       string  `yaml:"meaning"`
	Explanation   string  `yaml:"explanation,omitempty"`
	Interval      int     `yaml:"interval,omitempty"`
	Ease          float64 `yaml:"ease,omitempty"`
	Reps          int     `yaml:"reps,omitempty"`
	NextReview    string  `yaml:"next_review,omitempty"`
	Language      string  `yaml:"language,omitempty"`
	Deck          string  `yaml:"deck,omitempty"`
}

// Deck represents a collection of flashcards stored in a YAML deck file.
type Deck struct {
	Selected     bool        `yaml:"selected,omitempty"`
	QuizSelected bool        `yaml:"quiz_selected,omitempty"`
	Cards        []Flashcard `yaml:"cards"`
}

// IsSelected reports whether the deck has been marked as selected in YAML.
func (d Deck) IsSelected() bool {
	return d.Selected || d.QuizSelected
}

// IsNew reports whether the flashcard has never been reviewed yet.
func (f Flashcard) IsNew() bool {
	return f.Reps == 0 && f.NextReview == ""
}

// IsDue reports whether the flashcard is due for review on or before today (YYYY-MM-DD).
func (f Flashcard) IsDue(today string) bool {
	return f.NextReview == "" || f.NextReview <= today
}

// CountNew returns the number of unlearned (never reviewed) cards in the deck.
func (d Deck) CountNew() int {
	n := 0
	for _, c := range d.Cards {
		if c.IsNew() {
			n++
		}
	}
	return n
}

// CountDue returns the number of cards in the deck due on or before today (YYYY-MM-DD).
func (d Deck) CountDue(today string) int {
	due := 0
	for _, c := range d.Cards {
		if c.IsDue(today) {
			due++
		}
	}
	return due
}

// CardRef maps an active card back to its originating deck file and card index.
type CardRef struct {
	Filename string
	OrigIdx  int
}

// FormatQuizOption returns a formatted string representation suitable for multiple-choice quiz options.
func (f Flashcard) FormatQuizOption() string {
	phonetic := f.Pinyin
	if phonetic == "" {
		phonetic = f.Pronunciation
	}
	if phonetic != "" {
		return fmt.Sprintf("%s - %s", phonetic, f.Meaning)
	}
	return f.Meaning
}

// FormatMatchOption returns a formatted string representation suitable for the matching game,
// optionally hiding the pinyin or pronunciation.
func (f Flashcard) FormatMatchOption(hidePinyin bool) string {
	if hidePinyin {
		return f.Meaning
	}
	return f.FormatQuizOption()
}
