// Package ui implements the terminal user interface for Corvidae using Bubble Tea and Lip Gloss.
package ui

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"flashcards/internal/arabic"
	"flashcards/internal/config"
	"flashcards/internal/deck"
	"flashcards/internal/forge"
	"flashcards/internal/memeserver"
	"flashcards/internal/memorize"
	"flashcards/internal/quiz"
	"flashcards/internal/reading"
	"flashcards/internal/sm2"
	"flashcards/internal/stats"
)

const (
	StateModeSelect = iota
	StateDirSelect
	StateDeckSelect
	StateReview
	StateQuiz
	StateArabicMenu
	StateArabicExplorer
	StateArabicDrill
	StateArabicStages
	StateArabicStageView
	StateMemorizeSelectText
	StateMemorizePortionSelect
	StateMemorize
	StateMemorizeComplete
	StateReadingSelectText
	StateReading
	StateReadingWordDetail
	StateReadingDiscussion
	StateReadingComplete
	StateMatch
	StateDashboard
	StateSettings
	StateForgeMenu
	StateForgePlay
	StateForgeProve
	StateForgeShop
	StateForgeRunOver
	StateMemesServer
)

const (
	ModeDailyQuiz = iota
	ModeReview
	ModeQuiz
	ModeArabic
	ModeMemorize
	ModeReading
	ModeMatch
	ModeForge
	ModeMemes
)

// QuizEasyThreshold is the response time threshold within which a first-try correct
// Daily Quiz answer is automatically promoted from Good to Easy.
const QuizEasyThreshold = 3 * time.Second

// DailyDueSummary caches due-card counts for the Main Menu so View() does no disk I/O.
type DailyDueSummary struct {
	SelectedDueCards int
	SelectedDueDecks int
	AllDueCards      int
	AllDueDecks      int
}

// LearnPreview caches the next recommended Learn New batch so View() does no disk I/O.
type LearnPreview struct {
	CardCount       int
	PrimaryDeckRel  string
	PrimaryDeckName string
	RemainingInDeck int
	TotalNewAvail   int
	Reason          string
	WillAddNewDeck  bool
}

// MatchBatchSize is the maximum number of card pairs displayed per matching game round.
const MatchBatchSize = 5

// MatchItem represents a single selectable item on either side of the matching board.
type MatchItem struct {
	CardRef deck.CardRef
	Card    deck.Flashcard
	PairID  int
	Matched bool
}

// Model represents the Bubble Tea state model for Corvidae.
type Model struct {
	BaseDir         string
	State           int
	Mode            int
	Dirs            []string
	DirCursor       int
	SelectedDir     string
	DeckFiles       []string
	Cursor          int
	SelectedFiles   map[string]bool

	Decks           map[string]deck.Deck
	ActiveCards     []deck.CardRef
	CurrentIndex    int
	ShowAnswer      bool
	ShowExplanation bool
	ReviewGrades    [6]int

	// Quiz state
	DailyDue             DailyDueSummary
	NextLearnPreview     LearnPreview
	QuizIsDaily          bool
	QuizIsLearnNew       bool
	QuizFallbackAllDecks bool
	LearnAddedDecks      []string
	LearnSourceDeck      string
	LearnReason          string
	QuizOptions          []string
	CorrectIndex         int
	QuizSelectedIdx      int
	ShowFeedback         bool
	IsCorrect            bool
	QuizCorrect          int
	QuizStreak           int
	QuizPrevStreak       int
	QuizBestStreak       int
	QuizLastCardSnapshot *deck.Flashcard
	QuizQuestionStart    time.Time
	QuizLastGrade        int
	QuizLastNextInterval int
	QuizLastNextReview   string
	QuizLastWasRetry     bool
	QuizLastRequeuedIdx  int
	QuizMissedInSession  map[string]bool
	QuizRequeuedCount    int
	QuizInitialDueCount  int
	QuizPassedFirstTry   int
	QuizEasyCount        int

	// Arabic Academy state
	ArabicMenuCursor    int
	ArabicLetterCursor  int // 0 to 27 in arabic.Letters
	ArabicExplorerTab   int // 0: Letters, 1: Auxiliary & Harakat
	ArabicAuxCursor     int // index into arabic.AuxiliaryItems
	ArabicStageCursor   int // 0 to 7 in arabic.Stages
	ArabicDrillType     arabic.DrillType
	ArabicQuestions     []arabic.DrillQuestion
	ArabicQuestionIdx   int
	ArabicScore         int
	ArabicShowFeedback  bool
	ArabicIsCorrect     bool

	// Marked cards state
	MarkedCards       []deck.Flashcard
	PlayingMarkedDeck bool
	StatusMessage     string

	// Memorize by Options state
	TextsDir               string
	MemorizeTexts          []memorize.TextHeader
	MemorizeCursor         int
	MemorizeActiveText     *memorize.Text
	MemorizeSections       []memorize.Section
	PortionStartSection    int // 0-based index into MemorizeSections
	PortionEndSection      int // 0-based index into MemorizeSections (inclusive)
	PortionFocus           int // 0: Start, 1: End
	PortionStartWordIdx    int
	PortionEndWordIdx      int
	PortionCompletedMsg         string
	MemorizeOptionCount         int // Number of options per word: 2 to 5 (default 5)
	MemorizeOptionCountExplicit bool
	MemorizeTypingMode          bool // false = Options, true = First-Letter Typing
	MemorizeTypedWrong          string
	MemorizeCurrentIndex        int
	MemorizeCurrentOptions []string
	MemorizeCorrectIndex   int
	MemorizeSelectedOption int
	MemorizeMistakes       int
	MemorizeStreak         int
	MemorizePrevStreak     int
	MemorizeBestStreak     int
	MemorizeShowFeedback   bool
	MemorizeIsCorrect      bool

	// Learn by Reading state
	ReadingDir          string
	ReadingProgress     *reading.ReadingProgress
	ReadingTexts        []reading.TextHeader
	ReadingCursor       int
	ReadingSession      *reading.Session
	ReadingWordFeedback string

	// Matching Game state
	MatchRoundStart     int
	MatchLeftItems      []MatchItem
	MatchRightItems     []MatchItem
	MatchSelectedLeft   int
	MatchSelectedRight  int
	MatchMismatchLeft   int
	MatchMismatchRight  int
	MatchPairsMatched   int
	MatchAttempts       int
	MatchMistakes       int
	MatchStreak         int
	MatchBestStreak     int
	MatchHidePinyin     bool
	MatchLastFeedback   string
	MatchLastIsError    bool
	MatchLastCard       *deck.CardRef
	MatchCardHadMistake map[int]bool

	// Config, Stats, Dashboard & Settings
	Config            *config.Config
	Stats             *stats.Store
	DashboardMaturity stats.DeckMaturity
	SettingsCursor    int

	// Morpheme Forge (Mandarin Roguelike) state
	ForgeDir           string
	ForgeLexicon       *forge.Lexicon
	ForgeProgress      *forge.ProgressStore
	ForgeRun           *forge.Run
	ForgeMenuCursor    int
	ForgeShowBreakdown bool
	ForgeMissPause     bool
	ForgeShowInfo      bool
	ForgeLastReward    int

	// Mandarin Meme Feed (Browser) server state
	MemesServer    *memeserver.Server
	MemesServerURL string

	ShowHelp bool

	Err    error
	Width  int
	Height int
}

// New initializes and returns a new Model using default directories.
func New(baseDir string) Model {
	return NewWithOptions(baseDir, "memorizationTexts", "readingTranslationTexts")
}

// NewWithOptions initializes and returns a new Model with specified deck, text, and reading directories.
func NewWithOptions(baseDir, textsDir string, readingDir ...string) Model {
	cfg := config.Default()
	cfg.FilePath = "" // Avoid creating a config.yaml in tests or programmatic callers unless NewWithConfig is used
	if baseDir != "" {
		cfg.DecksDir = baseDir
	}
	if textsDir != "" {
		cfg.TextsDir = textsDir
	}
	if len(readingDir) > 0 && readingDir[0] != "" {
		cfg.ReadingDir = readingDir[0]
	}
	cfg.StatsFile = ""
	return NewWithConfig(cfg)
}

// NewWithConfig initializes and returns a new Model configured from cfg.
func NewWithConfig(cfg *config.Config) Model {
	if cfg == nil {
		cfg = config.Default()
	}
	cfgCopy := *cfg
	filePath := cfgCopy.FilePath
	statsFile := cfgCopy.StatsFile
	cfgCopy.Normalize()
	cfgCopy.FilePath = filePath
	cfgCopy.StatsFile = statsFile

	dirs, err := deck.GetDeckDirectories(cfgCopy.DecksDir)
	prog, _ := reading.LoadProgress(filepath.Join(cfgCopy.ReadingDir, "reading_progress.yaml"))

	var st *stats.Store
	if statsFile != "" {
		st, _ = stats.Load(statsFile)
	} else {
		st = stats.NewEmpty("")
		st.FilePath = ""
	}

	m := Model{
		BaseDir:             cfgCopy.DecksDir,
		TextsDir:            cfgCopy.TextsDir,
		ReadingDir:          cfgCopy.ReadingDir,
		ForgeDir:            cfgCopy.ForgeDir,
		ReadingProgress:     prog,
		Config:              &cfgCopy,
		Stats:               st,
		State:               StateModeSelect,
		Mode:                ModeDailyQuiz,
		Dirs:                dirs,
		SelectedFiles:       make(map[string]bool),
		QuizLastGrade:       -1,
		QuizLastRequeuedIdx: -1,
		MemorizeOptionCount: cfgCopy.MemorizeOptions,
		MemorizeTypingMode:  cfgCopy.MemorizeMode == config.MemorizeModeTyping,
		MatchHidePinyin:     cfgCopy.MatchHidePinyin,
		MatchCardHadMistake: make(map[int]bool),
		Err:                 err,
	}
	m.LoadMarkedDeck()
	m.LoadPersistedSelectedDecks()
	m.refreshDueSummary()
	return m
}

// saveConfig persists current Config to disk if a FilePath is configured.
func (m *Model) saveConfig() {
	if m.Config != nil && m.Config.FilePath != "" {
		_ = m.Config.Save()
	}
}

// syncCardSM2 applies SM-2 grade to a card in m.Decks and saves the deck file.
// Returns the pre-update card snapshot so callers (e.g. Quiz "I knew it") can roll back if needed.
func (m *Model) syncCardSM2(ref deck.CardRef, grade int) *deck.Flashcard {
	d, ok := m.Decks[ref.Filename]
	if !ok || ref.OrigIdx < 0 || ref.OrigIdx >= len(d.Cards) {
		return nil
	}
	snapshot := d.Cards[ref.OrigIdx]
	d.Cards[ref.OrigIdx] = sm2.CalculateSM2(d.Cards[ref.OrigIdx], grade, time.Now())
	m.Decks[ref.Filename] = d
	_ = deck.SaveDeck(ref.Filename, d)
	return &snapshot
}

// restoreCardAndSyncSM2 restores a pre-answer snapshot and applies a corrected SM-2 grade.
func (m *Model) restoreCardAndSyncSM2(ref deck.CardRef, snapshot *deck.Flashcard, grade int) {
	if snapshot == nil {
		return
	}
	d, ok := m.Decks[ref.Filename]
	if !ok || ref.OrigIdx < 0 || ref.OrigIdx >= len(d.Cards) {
		return
	}
	d.Cards[ref.OrigIdx] = sm2.CalculateSM2(*snapshot, grade, time.Now())
	m.Decks[ref.Filename] = d
	_ = deck.SaveDeck(ref.Filename, d)
}

// MarkWordAsFlashcard adds a vocabulary word from reading mode to the Marked Cards deck.
func (m *Model) MarkWordAsFlashcard(w reading.WordTranslation) bool {
	card := deck.Flashcard{
		Character:     w.Target,
		Pinyin:        w.Pinyin,
		Pronunciation: w.Pronunciation,
		Meaning:       w.Meaning,
		Explanation:   w.Explanation,
		Language:      w.Language,
		Interval:      1,
		Ease:          2.5,
		Reps:          0,
		NextReview:    time.Now().Format("2006-01-02"),
	}
	for _, c := range m.MarkedCards {
		if SameCard(c, card) {
			return false
		}
	}
	m.MarkedCards = append(m.MarkedCards, card)
	m.saveMarkedDeck()
	return true
}

// Init sets up the terminal alternate screen on launch.
func (m Model) Init() tea.Cmd {
	return tea.EnterAltScreen
}

// LoadSelectedDecks loads all currently marked decks into memory across any directories.
func (m *Model) LoadSelectedDecks() error {
	m.Decks = make(map[string]deck.Deck)
	loadedPaths := make(map[string]bool)
	for key, isSelected := range m.SelectedFiles {
		if !isSelected {
			continue
		}
		var fullPath string
		if filepath.IsAbs(key) {
			fullPath = key
		} else {
			candidate1 := filepath.Join(m.BaseDir, key)
			if _, err := os.Stat(candidate1); err == nil {
				fullPath = candidate1
			} else if m.SelectedDir != "" {
				candidate2 := filepath.Join(m.BaseDir, m.SelectedDir, key)
				if _, err := os.Stat(candidate2); err == nil {
					fullPath = candidate2
				}
			}
		}
		if fullPath != "" && !loadedPaths[fullPath] {
			loaded, err := deck.LoadDeck(fullPath)
			if err != nil {
				return err
			}
			m.Decks[fullPath] = loaded
			loadedPaths[fullPath] = true
		}
	}
	return nil
}

// isDeckSelected reports whether a deck file in the current SelectedDir is marked as selected.
func (m Model) isDeckSelected(file string) bool {
	relPath := file
	if m.SelectedDir != "" && !strings.HasPrefix(file, m.SelectedDir) {
		relPath = filepath.Join(m.SelectedDir, file)
	}
	return m.SelectedFiles[relPath] || m.SelectedFiles[file]
}

// hasAnySelectedDeck reports whether at least one deck is selected across all directories.
func (m Model) hasAnySelectedDeck() bool {
	for _, selected := range m.SelectedFiles {
		if selected {
			return true
		}
	}
	return false
}

// countSelectedDecks returns the number of uniquely selected deck files across all directories.
func (m Model) countSelectedDecks() int {
	count := 0
	for _, selected := range m.SelectedFiles {
		if selected {
			count++
		}
	}
	return count
}

// countSelectedDecksInDir returns the number of selected decks and total decks in the given directory path.
// The dirRelPath is relative to m.BaseDir (e.g. "Mandarin" or "Mandarin/Disney").
func (m Model) countSelectedDecksInDir(dirRelPath string) (selectedCount, totalCount int) {
	files, err := deck.GetAllDeckFiles(m.BaseDir, dirRelPath)
	if err != nil {
		return 0, 0
	}
	var validFiles []string
	for _, f := range files {
		if filepath.Base(f) != "marked.yaml" {
			validFiles = append(validFiles, f)
		}
	}
	totalCount = len(validFiles)
	for _, f := range validFiles {
		deckRelPath := f
		if dirRelPath != "" {
			deckRelPath = filepath.Join(dirRelPath, f)
		}
		if m.isDeckPathSelected(deckRelPath, f) {
			selectedCount++
		}
	}
	return selectedCount, totalCount
}

// isDeckPathSelected reports whether a deck path is selected in SelectedFiles.
func (m Model) isDeckPathSelected(deckRelPath, f string) bool {
	if m.SelectedFiles[deckRelPath] || m.SelectedFiles[f] {
		return true
	}
	if filepath.IsAbs(deckRelPath) {
		rel, err := filepath.Rel(m.BaseDir, deckRelPath)
		if err == nil && m.SelectedFiles[rel] {
			return true
		}
	} else {
		full := filepath.Join(m.BaseDir, deckRelPath)
		if m.SelectedFiles[full] {
			return true
		}
	}
	return false
}

// toggleDirectorySelection toggles the selection status of all decks within the directory at index idx in m.Dirs.
func (m Model) toggleDirectorySelection(idx int) (tea.Model, tea.Cmd) {
	if idx < 0 || idx >= len(m.Dirs) {
		return m, nil
	}
	m.DirCursor = idx
	dirName := m.Dirs[idx]
	var targetDir string
	if m.SelectedDir == "" {
		targetDir = dirName
	} else {
		targetDir = filepath.Join(m.SelectedDir, dirName)
	}
	return m.toggleDirectorySelectionByPath(targetDir)
}

// toggleDirectorySelectionByPath toggles the selection status of all decks in targetDir.
// If all decks are currently selected, it unselects them all. Otherwise, it selects all of them.
func (m Model) toggleDirectorySelectionByPath(targetDir string) (tea.Model, tea.Cmd) {
	selectedCount, totalCount := m.countSelectedDecksInDir(targetDir)
	if totalCount == 0 {
		dirName := filepath.Base(targetDir)
		if targetDir == "" {
			dirName = "current"
		}
		m.StatusMessage = fmt.Sprintf("No decks found in %s", dirName)
		return m, nil
	}

	selectAll := selectedCount < totalCount

	deckFiles, err := deck.GetAllDeckFiles(m.BaseDir, targetDir)
	if err != nil {
		m.Err = err
		return m, nil
	}

	for _, rel := range deckFiles {
		if filepath.Base(rel) == "marked.yaml" {
			continue
		}
		deckRelPath := rel
		if targetDir != "" {
			deckRelPath = filepath.Join(targetDir, rel)
		}
		if selectAll {
			m.SelectedFiles[deckRelPath] = true
		} else {
			delete(m.SelectedFiles, deckRelPath)
			delete(m.SelectedFiles, rel)
		}
		m.saveDeckSelection(deckRelPath, rel, selectAll)
	}

	dirName := filepath.Base(targetDir)
	if targetDir == "" {
		dirName = "all"
	}
	if selectAll {
		m.StatusMessage = fmt.Sprintf("Selected entire folder %s (%d decks)", dirName, totalCount)
	} else {
		m.StatusMessage = fmt.Sprintf("Deselected folder %s", dirName)
	}

	return m, nil
}

// toggleDeck toggles the selection status of a deck file within the current directory and persists it.
func (m *Model) toggleDeck(file string) {
	relPath := file
	if m.SelectedDir != "" && !strings.HasPrefix(file, m.SelectedDir) {
		relPath = filepath.Join(m.SelectedDir, file)
	}
	wasSelected := m.isDeckSelected(file)
	newSelected := !wasSelected
	if wasSelected {
		delete(m.SelectedFiles, relPath)
		delete(m.SelectedFiles, file)
	} else {
		m.SelectedFiles[relPath] = true
	}
	m.saveDeckSelection(relPath, file, newSelected)
}

// LoadPersistedSelectedDecks scans deck files in BaseDir and marks any with selected: true in SelectedFiles.
func (m *Model) LoadPersistedSelectedDecks() {
	if m.SelectedFiles == nil {
		m.SelectedFiles = make(map[string]bool)
	}
	if m.BaseDir == "" {
		return
	}
	allFiles, err := deck.GetAllDeckFiles(m.BaseDir, "")
	if err != nil {
		return
	}
	for _, rel := range allFiles {
		if filepath.Base(rel) == "marked.yaml" {
			continue
		}
		fullPath := filepath.Join(m.BaseDir, rel)
		d, err := deck.LoadDeck(fullPath)
		if err != nil {
			continue
		}
		if d.IsSelected() {
			m.SelectedFiles[rel] = true
		}
	}
}

func (m Model) resolveDeckPath(relPath, file string) string {
	candidates := []string{
		relPath,
		filepath.Join(m.BaseDir, relPath),
		file,
		filepath.Join(m.BaseDir, file),
	}
	if m.SelectedDir != "" {
		candidates = append(candidates, filepath.Join(m.BaseDir, m.SelectedDir, file))
		candidates = append(candidates, filepath.Join(m.BaseDir, m.SelectedDir, relPath))
	}
	for _, c := range candidates {
		if c == "" {
			continue
		}
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	return ""
}

func (m *Model) saveDeckSelection(relPath, file string, selected bool) {
	fullPath := m.resolveDeckPath(relPath, file)
	if fullPath == "" {
		return
	}
	d, err := deck.LoadDeck(fullPath)
	if err != nil {
		return
	}
	d.Selected = selected
	d.QuizSelected = false
	_ = deck.SaveDeck(fullPath, d)

	if m.Decks != nil {
		if cur, ok := m.Decks[fullPath]; ok {
			cur.Selected = selected
			cur.QuizSelected = false
			m.Decks[fullPath] = cur
		}
	}
}

// DeselectAll unselects all currently selected decks across all folders and updates the persisted YAML files.
func (m *Model) DeselectAll() {
	for key, isSelected := range m.SelectedFiles {
		if !isSelected {
			continue
		}
		fullPath := m.resolveDeckPath(key, key)
		if fullPath != "" {
			d, err := deck.LoadDeck(fullPath)
			if err == nil && d.IsSelected() {
				d.Selected = false
				d.QuizSelected = false
				_ = deck.SaveDeck(fullPath, d)
			}
			if m.Decks != nil {
				if cur, ok := m.Decks[fullPath]; ok {
					cur.Selected = false
					cur.QuizSelected = false
					m.Decks[fullPath] = cur
				}
			}
		}
	}
	m.SelectedFiles = make(map[string]bool)
	m.StatusMessage = "All decks deselected"
}

// SetupReview prepares cards scheduled for today or unreviewed cards.
func (m *Model) SetupReview() {
	today := time.Now().Format("2006-01-02")
	var due []deck.CardRef

	for file, d := range m.Decks {
		for i, card := range d.Cards {
			if card.NextReview == "" || card.NextReview <= today {
				due = append(due, deck.CardRef{Filename: file, OrigIdx: i})
			}
		}
	}

	rand.Shuffle(len(due), func(i, j int) { due[i], due[j] = due[j], due[i] })

	m.ActiveCards = due
	m.CurrentIndex = 0
	m.ShowAnswer = false
	m.ShowExplanation = false
	m.ReviewGrades = [6]int{}
}

// SetupQuiz prepares all cards in the selected decks for a quiz session.
func (m *Model) SetupQuiz() {
	var all []deck.CardRef
	for file, d := range m.Decks {
		for i := range d.Cards {
			all = append(all, deck.CardRef{Filename: file, OrigIdx: i})
		}
	}

	rand.Shuffle(len(all), func(i, j int) { all[i], all[j] = all[j], all[i] })
	m.ActiveCards = all
	m.CurrentIndex = 0
	m.QuizIsDaily = false
	m.QuizIsLearnNew = false
	m.QuizFallbackAllDecks = false
	m.QuizSelectedIdx = -1
	m.ShowFeedback = false
	m.IsCorrect = false
	m.QuizCorrect = 0
	m.QuizStreak = 0
	m.QuizPrevStreak = 0
	m.QuizBestStreak = 0
	m.QuizLastCardSnapshot = nil
	m.QuizLastGrade = -1
	m.QuizLastNextInterval = 0
	m.QuizLastNextReview = ""
	m.QuizLastWasRetry = false
	m.QuizLastRequeuedIdx = -1
	m.QuizMissedInSession = nil
	m.QuizRequeuedCount = 0
	m.QuizInitialDueCount = len(all)
	m.QuizPassedFirstTry = 0
	m.QuizEasyCount = 0
	m.QuizQuestionStart = time.Now()
	m.GenerateQuizOptions()
}

// SetupDailyQuiz prepares only due SM-2 cards from m.Decks for an adaptive Daily Quiz session.
func (m *Model) SetupDailyQuiz() {
	today := time.Now().Format("2006-01-02")
	var due []deck.CardRef
	for file, d := range m.Decks {
		for i, card := range d.Cards {
			if card.IsDue(today) {
				due = append(due, deck.CardRef{Filename: file, OrigIdx: i})
			}
		}
	}

	rand.Shuffle(len(due), func(i, j int) { due[i], due[j] = due[j], due[i] })
	m.ActiveCards = due
	m.CurrentIndex = 0
	m.QuizIsDaily = true
	m.QuizIsLearnNew = false
	m.QuizSelectedIdx = -1
	m.ShowFeedback = false
	m.IsCorrect = false
	m.QuizCorrect = 0
	m.QuizStreak = 0
	m.QuizPrevStreak = 0
	m.QuizBestStreak = 0
	m.QuizLastCardSnapshot = nil
	m.QuizLastGrade = -1
	m.QuizLastNextInterval = 0
	m.QuizLastNextReview = ""
	m.QuizLastWasRetry = false
	m.QuizLastRequeuedIdx = -1
	m.QuizMissedInSession = make(map[string]bool)
	m.QuizRequeuedCount = 0
	m.QuizInitialDueCount = len(due)
	m.QuizPassedFirstTry = 0
	m.QuizEasyCount = 0
	m.QuizQuestionStart = time.Now()
	if len(due) == 0 {
		m.refreshLearnPreview()
	}
	m.GenerateQuizOptions()
}

// SetupLearnNewQuiz prepares a focused batch of brand-new cards for an adaptive SM-2 Learn New session.
func (m *Model) SetupLearnNewQuiz(cards []deck.CardRef) {
	shuffled := make([]deck.CardRef, len(cards))
	copy(shuffled, cards)
	rand.Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })

	m.ActiveCards = shuffled
	m.CurrentIndex = 0
	m.QuizIsDaily = false
	m.QuizIsLearnNew = true
	m.QuizFallbackAllDecks = false
	m.QuizSelectedIdx = -1
	m.ShowFeedback = false
	m.IsCorrect = false
	m.QuizCorrect = 0
	m.QuizStreak = 0
	m.QuizPrevStreak = 0
	m.QuizBestStreak = 0
	m.QuizLastCardSnapshot = nil
	m.QuizLastGrade = -1
	m.QuizLastNextInterval = 0
	m.QuizLastNextReview = ""
	m.QuizLastWasRetry = false
	m.QuizLastRequeuedIdx = -1
	m.QuizMissedInSession = make(map[string]bool)
	m.QuizRequeuedCount = 0
	m.QuizInitialDueCount = len(shuffled)
	m.QuizPassedFirstTry = 0
	m.QuizEasyCount = 0
	m.QuizQuestionStart = time.Now()
	m.GenerateQuizOptions()
}

// isQuizAdaptive reports whether the current quiz session uses adaptive SM-2 grading and wrong-answer re-queuing.
func (m Model) isQuizAdaptive() bool {
	return m.QuizIsDaily || m.QuizIsLearnNew
}

// isQuizSM2Active reports whether quiz answers should update SM-2 scheduling.
func (m Model) isQuizSM2Active() bool {
	return m.isQuizAdaptive() || (m.Config != nil && m.Config.QuizSM2Sync)
}

// selectedDeckRelPaths returns the list of currently selected deck keys.
func (m Model) selectedDeckRelPaths() []string {
	var rels []string
	for k, sel := range m.SelectedFiles {
		if sel {
			rels = append(rels, k)
		}
	}
	return rels
}

// learnBatchSize returns the configured batch size for Learn New Things Mode.
func (m Model) learnBatchSize() int {
	if m.Config != nil && m.Config.LearnBatchSize > 0 {
		return m.Config.LearnBatchSize
	}
	return config.DefaultLearnBatchSize
}

// refreshLearnPreview computes and caches the next recommended batch of new cards so View() does no disk I/O.
func (m *Model) refreshLearnPreview() {
	var preview LearnPreview
	if m.BaseDir == "" {
		m.NextLearnPreview = preview
		return
	}
	batch, err := deck.RecommendNewBatch(m.BaseDir, m.selectedDeckRelPaths(), m.learnBatchSize())
	if err != nil || len(batch.Cards) == 0 {
		m.NextLearnPreview = preview
		return
	}
	baseName := strings.TrimSuffix(filepath.Base(batch.PrimaryDeckRel), ".yaml")
	preview = LearnPreview{
		CardCount:       len(batch.Cards),
		PrimaryDeckRel:  batch.PrimaryDeckRel,
		PrimaryDeckName: baseName,
		RemainingInDeck: batch.RemainingInDeck,
		TotalNewAvail:   batch.TotalNewAvail,
		Reason:          batch.Reason,
		WillAddNewDeck:  len(batch.NewlyAddedRels) > 0,
	}
	m.NextLearnPreview = preview
}

// quizCardKey returns a stable identifier for a CardRef within a quiz session.
func quizCardKey(ref deck.CardRef) string {
	return fmt.Sprintf("%s#%d", ref.Filename, ref.OrigIdx)
}

// LoadAllDueDecks loads every deck in BaseDir (excluding marked.yaml) that has at least one due card.
func (m *Model) LoadAllDueDecks() error {
	m.Decks = make(map[string]deck.Deck)
	if m.BaseDir == "" {
		return nil
	}
	today := time.Now().Format("2006-01-02")
	allFiles, err := deck.GetAllDeckFiles(m.BaseDir, "")
	if err != nil {
		return err
	}
	for _, rel := range allFiles {
		if filepath.Base(rel) == "marked.yaml" {
			continue
		}
		fullPath := filepath.Join(m.BaseDir, rel)
		loaded, err := deck.LoadDeck(fullPath)
		if err != nil {
			continue
		}
		if loaded.CountDue(today) > 0 {
			m.Decks[fullPath] = loaded
		}
	}
	return nil
}

// refreshDueSummary scans BaseDir to update cached due-card counts for the Main Menu.
func (m *Model) refreshDueSummary() {
	var summary DailyDueSummary
	if m.BaseDir == "" {
		m.DailyDue = summary
		return
	}
	today := time.Now().Format("2006-01-02")
	allFiles, err := deck.GetAllDeckFiles(m.BaseDir, "")
	if err != nil {
		m.DailyDue = summary
		return
	}
	for _, rel := range allFiles {
		if filepath.Base(rel) == "marked.yaml" {
			continue
		}
		fullPath := filepath.Join(m.BaseDir, rel)
		due, _ := deck.CountDueInDeckFile(fullPath, today)
		if due > 0 {
			summary.AllDueCards += due
			summary.AllDueDecks++
			if m.isDeckPathSelected(rel, filepath.Base(rel)) {
				summary.SelectedDueCards += due
				summary.SelectedDueDecks++
			}
		}
	}
	m.DailyDue = summary
	m.refreshLearnPreview()
}

// GenerateQuizOptions generates random multiple-choice distractors for the current question,
// ensuring distractors are primarily pulled from the same marked cards or the same language deck.
func (m *Model) GenerateQuizOptions() {
	if m.CurrentIndex >= len(m.ActiveCards) {
		return
	}

	ref := m.ActiveCards[m.CurrentIndex]
	targetCard := m.Decks[ref.Filename].Cards[ref.OrigIdx]
	targetLang := m.DetectCardLanguage(targetCard)

	// 1. Gather all candidate cards from currently loaded decks that match targetLang
	var candidateCards []deck.Flashcard
	for _, d := range m.Decks {
		for _, c := range d.Cards {
			if targetLang == "" || m.DetectCardLanguage(c) == targetLang {
				candidateCards = append(candidateCards, c)
			}
		}
	}

	// 2. If fewer than 6 candidate cards are in loaded decks:
	if len(candidateCards) < 6 {
		if targetLang != "" {
			// Supplement strictly from the same language deck(s)
			preferredDeck := targetCard.Deck
			if preferredDeck == "" && ref.Filename != m.getMarkedDeckPath() {
				if rel, err := filepath.Rel(m.BaseDir, ref.Filename); err == nil {
					preferredDeck = filepath.ToSlash(rel)
				}
			}
			extraCards := m.getLanguageDistractorCards(targetLang, preferredDeck, 6-len(candidateCards))
			candidateCards = append(candidateCards, extraCards...)
		} else {
			// Language unknown: supplement from any available deck
			extraCards := m.getExtraDistractorCards(6 - len(candidateCards))
			candidateCards = append(candidateCards, extraCards...)
		}
	}

	m.QuizOptions, m.CorrectIndex = quiz.GenerateOptions(targetCard, candidateCards, 5)
}

// SetupMatch prepares all cards in the selected decks for a matching game session.
func (m *Model) SetupMatch() {
	var all []deck.CardRef
	for file, d := range m.Decks {
		for i := range d.Cards {
			all = append(all, deck.CardRef{Filename: file, OrigIdx: i})
		}
	}

	rand.Shuffle(len(all), func(i, j int) { all[i], all[j] = all[j], all[i] })
	m.ActiveCards = all
	m.MatchRoundStart = 0
	m.MatchPairsMatched = 0
	m.MatchAttempts = 0
	m.MatchMistakes = 0
	m.MatchStreak = 0
	m.MatchBestStreak = 0
	m.MatchLastFeedback = ""
	m.MatchLastIsError = false
	m.MatchLastCard = nil
	m.SetupMatchRound()
}

// SetupMatchRound deals the current batch of up to MatchBatchSize cards onto the left and right columns.
func (m *Model) SetupMatchRound() {
	m.MatchSelectedLeft = -1
	m.MatchSelectedRight = -1
	m.MatchMismatchLeft = -1
	m.MatchMismatchRight = -1
	m.MatchCardHadMistake = make(map[int]bool)

	if m.MatchRoundStart >= len(m.ActiveCards) {
		m.MatchLeftItems = nil
		m.MatchRightItems = nil
		return
	}

	end := m.MatchRoundStart + MatchBatchSize
	if end > len(m.ActiveCards) {
		end = len(m.ActiveCards)
	}

	batch := m.ActiveCards[m.MatchRoundStart:end]
	left := make([]MatchItem, len(batch))
	right := make([]MatchItem, len(batch))
	for i, ref := range batch {
		card := m.Decks[ref.Filename].Cards[ref.OrigIdx]
		item := MatchItem{
			CardRef: ref,
			Card:    card,
			PairID:  i,
			Matched: false,
		}
		left[i] = item
		right[i] = item
	}

	rand.Shuffle(len(left), func(i, j int) { left[i], left[j] = left[j], left[i] })
	rand.Shuffle(len(right), func(i, j int) { right[i], right[j] = right[j], right[i] })

	if len(right) > 1 {
		allAligned := true
		for i := range left {
			if left[i].PairID != right[i].PairID {
				allAligned = false
				break
			}
		}
		if allAligned {
			right[0], right[1] = right[1], right[0]
		}
	}

	m.MatchLeftItems = left
	m.MatchRightItems = right
}

// SetupArabicDrill prepares question sets for the chosen Arabic drill type.
func (m *Model) SetupArabicDrill(dType arabic.DrillType, stageIdx int) {
	m.ArabicDrillType = dType
	m.ArabicQuestionIdx = 0
	m.ArabicScore = 0
	m.ArabicShowFeedback = false
	m.ArabicIsCorrect = false

	switch dType {
	case arabic.DrillPositionalForms:
		m.ArabicQuestions = arabic.GeneratePositionalFormQuestions(10)
	case arabic.DrillLetterSounds:
		m.ArabicQuestions = arabic.GenerateLetterSoundQuestions(10)
	case arabic.DrillConnectors:
		m.ArabicQuestions = arabic.GenerateConnectorQuestions(10)
	case arabic.DrillSunMoon:
		m.ArabicQuestions = arabic.GenerateSunMoonQuestions(10)
	case arabic.DrillConfusables:
		m.ArabicQuestions = arabic.GenerateConfusableQuestions(10)
	case arabic.DrillStage:
		if stageIdx >= 0 && stageIdx < len(arabic.Stages) {
			m.ArabicQuestions = arabic.GenerateStageQuestions(arabic.Stages[stageIdx], 8)
		}
	}
}

// SetMemorizeOptionCount sets the number of options (2 to 5) shown in Memorize mode.
func (m *Model) SetMemorizeOptionCount(count int) {
	if count < 2 {
		count = 2
	} else if count > 5 {
		count = 5
	}
	m.MemorizeOptionCount = count
	m.MemorizeOptionCountExplicit = true
	if m.Config != nil {
		m.Config.MemorizeOptions = count
		m.saveConfig()
	}
	if m.MemorizeActiveText != nil {
		m.MemorizeActiveText.OptionsCount = count
	}
}

// ToggleMemorizeTypingMode switches between Multiple-Choice Options and First-Letter Typing recitation.
func (m *Model) ToggleMemorizeTypingMode() {
	m.MemorizeTypingMode = !m.MemorizeTypingMode
	m.MemorizeTypedWrong = ""
	if m.Config != nil {
		if m.MemorizeTypingMode {
			m.Config.MemorizeMode = config.MemorizeModeTyping
		} else {
			m.Config.MemorizeMode = config.MemorizeModeOpts
		}
		m.saveConfig()
	}
}

// CycleMemorizeOptionCount cycles the number of options through 2 -> 3 -> 4 -> 5 -> 2.
func (m *Model) CycleMemorizeOptionCount() {
	next := m.MemorizeOptionCount + 1
	if next > 5 || next < 2 {
		next = 2
	}
	m.SetMemorizeOptionCount(next)
}

// SetupMemorizeWord configures options for the active word in Memorize mode.
func (m *Model) SetupMemorizeWord() {
	if m.MemorizeActiveText == nil || m.MemorizeCurrentIndex >= len(m.MemorizeActiveText.Words) {
		m.State = StateMemorizeComplete
		return
	}
	optCount := m.MemorizeOptionCount
	if optCount < 2 || optCount > 5 {
		optCount = 5
		m.MemorizeOptionCount = 5
	}
	item := m.MemorizeActiveText.Words[m.MemorizeCurrentIndex]
	m.MemorizeCurrentOptions, m.MemorizeCorrectIndex = memorize.ShuffleOptions(item, optCount)
	m.MemorizeShowFeedback = false
	m.MemorizeSelectedOption = -1
	m.MemorizeIsCorrect = false
}

// SelectMemorizeText loads the chosen text, extracts sections, and transitions to portion selection.
func (m *Model) SelectMemorizeText(filePath string) error {
	loaded, err := memorize.LoadText(filePath)
	if err != nil {
		return err
	}
	m.MemorizeActiveText = loaded
	if !m.MemorizeOptionCountExplicit && loaded.OptionsCount >= 2 && loaded.OptionsCount <= 5 {
		m.MemorizeOptionCount = loaded.OptionsCount
	}
	m.MemorizeSections = loaded.GetSections()
	m.PortionStartSection = 0
	if len(m.MemorizeSections) > 0 {
		m.PortionEndSection = len(m.MemorizeSections) - 1
	} else {
		m.PortionEndSection = 0
	}
	m.PortionFocus = 0
	m.PortionCompletedMsg = ""
	m.State = StateMemorizePortionSelect
	return nil
}

// StartMemorizePortion begins practicing the continuous portion between startSec and endSec.
func (m *Model) StartMemorizePortion(startSec, endSec int) {
	if len(m.MemorizeSections) == 0 {
		return
	}
	if startSec < 0 {
		startSec = 0
	}
	if endSec >= len(m.MemorizeSections) {
		endSec = len(m.MemorizeSections) - 1
	}
	if startSec > endSec {
		startSec = endSec
	}

	m.PortionStartSection = startSec
	m.PortionEndSection = endSec
	m.PortionStartWordIdx = m.MemorizeSections[startSec].StartIdx
	m.PortionEndWordIdx = m.MemorizeSections[endSec].EndIdx

	m.MemorizeCurrentIndex = m.PortionStartWordIdx
	m.MemorizeMistakes = 0
	m.MemorizeStreak = 0
	m.MemorizeBestStreak = 0
	m.PortionCompletedMsg = ""
	m.State = StateMemorize
	m.SetupMemorizeWord()
}

// StartMemorizeSession loads the chosen text and starts the full session.
func (m *Model) StartMemorizeSession(filePath string) error {
	if err := m.SelectMemorizeText(filePath); err != nil {
		return err
	}
	m.StartMemorizePortion(0, len(m.MemorizeSections)-1)
	return nil
}
