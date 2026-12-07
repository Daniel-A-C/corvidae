package memes

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const ProgressFileName = "progress.yaml"

// LoadAll reads and validates all meme YAML files in memesDir (excluding progress.yaml).
func LoadAll(memesDir string) ([]Meme, error) {
	memes, errs := ValidateDir(memesDir)
	if len(errs) > 0 {
		return memes, errs[0]
	}
	return memes, nil
}

// ValidateDir loads all meme YAML files in memesDir and returns every loaded meme plus any validation errors.
func ValidateDir(memesDir string) ([]Meme, []error) {
	if memesDir == "" {
		return nil, []error{fmt.Errorf("memes directory is empty")}
	}
	entries, err := os.ReadDir(memesDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, []error{fmt.Errorf("read memes dir %s: %w", memesDir, err)}
	}

	var files []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if name == ProgressFileName {
			continue
		}
		ext := strings.ToLower(filepath.Ext(name))
		if ext == ".yaml" || ext == ".yml" {
			files = append(files, filepath.Join(memesDir, name))
		}
	}
	sort.Strings(files)

	var all []Meme
	var errs []error
	seenIDs := make(map[string]string)

	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", filepath.Base(path), err))
			continue
		}
		if strings.TrimSpace(string(data)) == "" {
			continue
		}
		var mf MemeFile
		if err := yaml.Unmarshal(data, &mf); err != nil {
			errs = append(errs, fmt.Errorf("%s: invalid YAML: %w", filepath.Base(path), err))
			continue
		}
		for i, m := range mf.Memes {
			prefix := fmt.Sprintf("%s[%d]", filepath.Base(path), i)
			if m.ID != "" {
				prefix = fmt.Sprintf("%s(%s)", filepath.Base(path), m.ID)
			}
			mErrs := ValidateMeme(m, memesDir)
			for _, me := range mErrs {
				errs = append(errs, fmt.Errorf("%s: %w", prefix, me))
			}
			if m.ID != "" {
				if prev, dup := seenIDs[m.ID]; dup {
					errs = append(errs, fmt.Errorf("%s: duplicate meme id %q (already in %s)", prefix, m.ID, prev))
					continue
				}
				seenIDs[m.ID] = filepath.Base(path)
			}
			if len(mErrs) == 0 {
				all = append(all, m)
			}
		}
	}

	return all, errs
}

// ValidateMeme checks a single Meme entry for structural correctness.
func ValidateMeme(m Meme, memesDir string) []error {
	var errs []error
	if strings.TrimSpace(m.ID) == "" {
		errs = append(errs, fmt.Errorf("missing id"))
	}
	switch m.Kind {
	case "template":
		if !ValidTemplates[m.Template] {
			errs = append(errs, fmt.Errorf("invalid or missing template %q", m.Template))
		}
	case "real":
		if strings.TrimSpace(m.Image) == "" {
			errs = append(errs, fmt.Errorf("real meme missing image path"))
		} else if memesDir != "" {
			imgPath := filepath.Join(memesDir, filepath.FromSlash(m.Image))
			if _, err := os.Stat(imgPath); err != nil {
				errs = append(errs, fmt.Errorf("image file not found: %s", m.Image))
			}
		}
	default:
		errs = append(errs, fmt.Errorf("invalid kind %q (must be 'template' or 'real')", m.Kind))
	}
	if len(m.Panels) == 0 {
		errs = append(errs, fmt.Errorf("must have at least one panel"))
	}
	for pi, p := range m.Panels {
		if len(p.Tokens) == 0 {
			errs = append(errs, fmt.Errorf("panel %d has no tokens", pi))
		}
		for ti, tok := range p.Tokens {
			if strings.TrimSpace(tok.Hanzi) == "" {
				errs = append(errs, fmt.Errorf("panel %d token %d missing hanzi", pi, ti))
			}
		}
	}
	if strings.TrimSpace(m.Translation) == "" {
		errs = append(errs, fmt.Errorf("missing translation"))
	}
	if m.Punchline != nil {
		if m.Punchline.PanelIndex < 0 || m.Punchline.PanelIndex >= len(m.Panels) {
			errs = append(errs, fmt.Errorf("punchline panel_index %d out of range", m.Punchline.PanelIndex))
		} else if m.Punchline.TokenIndex < 0 || m.Punchline.TokenIndex >= len(m.Panels[m.Punchline.PanelIndex].Tokens) {
			errs = append(errs, fmt.Errorf("punchline token_index %d out of range", m.Punchline.TokenIndex))
		} else {
			answer := m.Panels[m.Punchline.PanelIndex].Tokens[m.Punchline.TokenIndex].Hanzi
			found := false
			for _, opt := range m.Punchline.Options {
				if opt == answer {
					found = true
					break
				}
			}
			if len(m.Punchline.Options) < 2 {
				errs = append(errs, fmt.Errorf("punchline must provide at least 2 options"))
			}
			if !found {
				errs = append(errs, fmt.Errorf("punchline options must include answer %q", answer))
			}
		}
	}
	return errs
}

// ProgressEntry tracks how often and recently a meme has been viewed or reacted to.
type ProgressEntry struct {
	Views    int    `yaml:"views,omitempty"`
	LastSeen string `yaml:"last_seen,omitempty"` // YYYY-MM-DD
	Reaction string `yaml:"reaction,omitempty"`  // "got_it" | "confused" | ""
}

// ProgressStore persists per-meme view and reaction history in memes/progress.yaml.
type ProgressStore struct {
	Entries  map[string]*ProgressEntry `yaml:"entries"`
	FilePath string                    `yaml:"-"`
}

// LoadProgress reads memes/progress.yaml. If absent, returns an empty ProgressStore without error.
func LoadProgress(memesDir string) (*ProgressStore, error) {
	path := filepath.Join(memesDir, ProgressFileName)
	ps := &ProgressStore{
		Entries:  make(map[string]*ProgressEntry),
		FilePath: path,
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return ps, nil
		}
		return ps, fmt.Errorf("read meme progress %s: %w", path, err)
	}
	if err := yaml.Unmarshal(data, ps); err != nil {
		return ps, fmt.Errorf("parse meme progress %s: %w", path, err)
	}
	if ps.Entries == nil {
		ps.Entries = make(map[string]*ProgressEntry)
	}
	ps.FilePath = path
	return ps, nil
}

// Save writes the ProgressStore to disk.
func (ps *ProgressStore) Save() error {
	if ps == nil || ps.FilePath == "" {
		return nil
	}
	dir := filepath.Dir(ps.FilePath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return err
		}
	}
	data, err := yaml.Marshal(ps)
	if err != nil {
		return err
	}
	return os.WriteFile(ps.FilePath, data, 0644)
}

// Record updates view count, last_seen date, and optional reaction ("got_it", "confused", "seen") for a meme ID.
func (ps *ProgressStore) Record(id, reaction string, now time.Time) error {
	if ps == nil || id == "" {
		return nil
	}
	if ps.Entries == nil {
		ps.Entries = make(map[string]*ProgressEntry)
	}
	if now.IsZero() {
		now = time.Now()
	}
	entry, ok := ps.Entries[id]
	if !ok || entry == nil {
		entry = &ProgressEntry{}
		ps.Entries[id] = entry
	}
	entry.Views++
	entry.LastSeen = now.Format("2006-01-02")
	switch reaction {
	case "got_it", "confused":
		entry.Reaction = reaction
	case "clear":
		entry.Reaction = ""
	}
	return ps.Save()
}
