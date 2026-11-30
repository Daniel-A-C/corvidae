package deck

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// GetDeckDirectories retrieves all non-hidden subdirectories in the specified deck base directory.
func GetDeckDirectories(baseDir string) ([]string, error) {
	if baseDir == "" {
		baseDir = "decks"
	}
	entries, err := os.ReadDir(baseDir)
	if err != nil {
		if os.IsNotExist(err) {
			return []string{}, nil
		}
		return nil, err
	}
	var dirs []string
	for _, entry := range entries {
		if entry.IsDir() && !strings.HasPrefix(entry.Name(), ".") {
			dirs = append(dirs, entry.Name())
		}
	}
	sort.Strings(dirs)
	return dirs, nil
}

// GetDeckFiles retrieves all YAML deck files inside the given language subdirectory.
func GetDeckFiles(baseDir, dir string) ([]string, error) {
	if baseDir == "" {
		baseDir = "decks"
	}
	dirPath := filepath.Join(baseDir, dir)
	entries, err := os.ReadDir(dirPath)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".yaml") && !strings.HasPrefix(entry.Name(), ".") {
			files = append(files, entry.Name())
		}
	}
	sort.Strings(files)
	return files, nil
}

// GetAllDeckFiles recursively retrieves all YAML deck files inside the given directory tree,
// returning their paths relative to dir.
func GetAllDeckFiles(baseDir, dir string) ([]string, error) {
	if baseDir == "" {
		baseDir = "decks"
	}
	dirPath := filepath.Join(baseDir, dir)
	var files []string
	err := filepath.WalkDir(dirPath, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if strings.HasPrefix(d.Name(), ".") && path != dirPath {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(d.Name(), ".yaml") && !strings.HasPrefix(d.Name(), ".") {
			rel, relErr := filepath.Rel(dirPath, path)
			if relErr != nil {
				return relErr
			}
			files = append(files, rel)
		}
		return nil
	})
	if err != nil {
		if os.IsNotExist(err) {
			return []string{}, nil
		}
		return nil, err
	}
	sort.Strings(files)
	return files, nil
}

// CountDecksInDir counts the number of YAML decks present in a directory (including subdirectories).
func CountDecksInDir(baseDir, dir string) int {
	files, err := GetAllDeckFiles(baseDir, dir)
	if err != nil {
		return 0
	}
	return len(files)
}

// CountDueInDeckFile returns the number of due cards and total cards in a single deck YAML file.
func CountDueInDeckFile(filePath, today string) (dueCards, totalCards int) {
	d, err := LoadDeck(filePath)
	if err != nil {
		return 0, 0
	}
	return d.CountDue(today), len(d.Cards)
}

// CountDueInDir recursively counts due cards and decks with at least one due card in dir (excluding marked.yaml).
func CountDueInDir(baseDir, dir, today string) (dueCards, dueDecks int) {
	files, err := GetAllDeckFiles(baseDir, dir)
	if err != nil {
		return 0, 0
	}
	for _, rel := range files {
		if filepath.Base(rel) == "marked.yaml" {
			continue
		}
		fullPath := filepath.Join(baseDir, dir, rel)
		due, _ := CountDueInDeckFile(fullPath, today)
		if due > 0 {
			dueCards += due
			dueDecks++
		}
	}
	return dueCards, dueDecks
}

// LoadDeck reads and unmarshals a YAML deck file from disk.
func LoadDeck(filePath string) (Deck, error) {
	var deck Deck
	data, err := os.ReadFile(filePath)
	if err != nil {
		return deck, err
	}
	err = yaml.Unmarshal(data, &deck)
	return deck, err
}

// SaveDeck serializes and writes a Deck to disk, creating parent directories if needed.
func SaveDeck(filePath string, d Deck) error {
	dir := filepath.Dir(filePath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	data, err := yaml.Marshal(d)
	if err != nil {
		return err
	}
	return os.WriteFile(filePath, data, 0644)
}
