// Package memes manages Mandarin meme content, progress tracking, and vocab-aware feed ranking.
package memes

// ValidTemplates enumerates the built-in offline SVG meme templates supported by the web UI.
var ValidTemplates = map[string]bool{
	"drake":           true,
	"two_buttons":     true,
	"expanding_brain": true,
	"distracted":      true,
	"panda_react":     true,
	"doge":            true,
}

// Token represents a clickable Mandarin word or punctuation token inside a meme panel.
type Token struct {
	Hanzi   string `yaml:"hanzi" json:"hanzi"`
	Pinyin  string `yaml:"pinyin,omitempty" json:"pinyin,omitempty"`
	Tone    int    `yaml:"tone,omitempty" json:"tone,omitempty"` // 1-5; 0 for punctuation/non-Hanzi
	Meaning string `yaml:"meaning,omitempty" json:"meaning,omitempty"`
}

// Panel represents a caption slot or dialogue bubble inside a meme.
type Panel struct {
	Label  string  `yaml:"label,omitempty" json:"label,omitempty"`
	Tokens []Token `yaml:"tokens" json:"tokens"`
}

// Punchline defines an optional fill-in-the-blank challenge for one token in a meme.
type Punchline struct {
	PanelIndex int      `yaml:"panel_index" json:"panel_index"`
	TokenIndex int      `yaml:"token_index" json:"token_index"`
	Options    []string `yaml:"options" json:"options"`
}

// Meme represents either a template-based Mandarin meme or an ingested real Chinese meme/表情包.
type Meme struct {
	ID          string     `yaml:"id" json:"id"`
	Kind        string     `yaml:"kind" json:"kind"`                               // "template" | "real"
	Template    string     `yaml:"template,omitempty" json:"template,omitempty"`   // when kind == "template"
	Image       string     `yaml:"image,omitempty" json:"image,omitempty"`         // relative to memes dir when kind == "real"
	Level       string     `yaml:"level,omitempty" json:"level,omitempty"`         // "HSK1" | "HSK2" | "HSK3" | "HSK4+"
	Tags        []string   `yaml:"tags,omitempty" json:"tags,omitempty"`
	Source      string     `yaml:"source,omitempty" json:"source,omitempty"`
	Panels      []Panel    `yaml:"panels" json:"panels"`
	Translation string     `yaml:"translation" json:"translation"`
	JokeNote    string     `yaml:"joke_note,omitempty" json:"joke_note,omitempty"`
	Punchline   *Punchline `yaml:"punchline,omitempty" json:"punchline,omitempty"`
}

// MemeFile is the top-level YAML wrapper for meme collections.
type MemeFile struct {
	Memes []Meme `yaml:"memes"`
}

// FeedToken enriches a Token with the user's deck and marked-card status.
type FeedToken struct {
	Token
	InDecks  bool `json:"in_decks"`
	IsMarked bool `json:"is_marked"`
	IsDue    bool `json:"is_due"`
}

// FeedPanel holds enriched tokens for a meme panel.
type FeedPanel struct {
	Label  string      `json:"label,omitempty"`
	Tokens []FeedToken `json:"tokens"`
}

// FeedItem is the ranked, enriched meme payload served to the browser feed.
type FeedItem struct {
	ID            string      `json:"id"`
	Kind          string      `json:"kind"`
	Template      string      `json:"template,omitempty"`
	Image         string      `json:"image,omitempty"`
	Level         string      `json:"level,omitempty"`
	Tags          []string    `json:"tags,omitempty"`
	Source        string      `json:"source,omitempty"`
	Panels        []FeedPanel `json:"panels"`
	Translation   string      `json:"translation"`
	JokeNote      string      `json:"joke_note,omitempty"`
	Punchline     *Punchline  `json:"punchline,omitempty"`
	Views         int         `json:"views"`
	LastSeen      string      `json:"last_seen,omitempty"`
	Reaction      string      `json:"reaction,omitempty"`
	KnownRatio    float64     `json:"known_ratio"`
	DueMatches    int         `json:"due_matches"`
	MarkedMatches int         `json:"marked_matches"`
	Score         float64     `json:"score"`
}

// FeedOptions controls feed filtering.
type FeedOptions struct {
	Kind  string // "", "all", "template", "real"
	Level string // "", "all", "HSK1", "HSK2", "HSK3", "HSK4+"
	Only  string // "", "confused", "unseen"
}
