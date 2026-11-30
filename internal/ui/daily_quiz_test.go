package ui

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"flashcards/internal/config"
	"flashcards/internal/deck"
	"flashcards/internal/sm2"

	tea "github.com/charmbracelet/bubbletea"
)

func setupDailyQuizTempModel(t *testing.T, selected bool) (Model, string, string) {
	t.Helper()
	tmp := t.TempDir()
	decksDir := filepath.Join(tmp, "decks")

	today := time.Now().Format("2006-01-02")
	future := time.Now().AddDate(0, 0, 10).Format("2006-01-02")

	mandarinPath := filepath.Join(decksDir, "Mandarin", "basics.yaml")
	mandarinDeck := deck.Deck{
		Selected: selected,
		Cards: []deck.Flashcard{
			{Character: "水", Pinyin: "shuǐ", Meaning: "Water", NextReview: today},
			{Character: "火", Pinyin: "huǒ", Meaning: "Fire", NextReview: ""},
			{Character: "山", Pinyin: "shān", Meaning: "Mountain", Reps: 3, Interval: 12, Ease: 2.5, NextReview: future},
			{Character: "风", Pinyin: "fēng", Meaning: "Wind", Reps: 2, Interval: 6, Ease: 2.5, NextReview: future},
		},
	}
	if err := deck.SaveDeck(mandarinPath, mandarinDeck); err != nil {
		t.Fatalf("SaveDeck mandarin failed: %v", err)
	}

	frenchPath := filepath.Join(decksDir, "French", "travel.yaml")
	frenchDeck := deck.Deck{
		Selected: false,
		Cards: []deck.Flashcard{
			{Character: "Bonjour", Meaning: "Hello", NextReview: today},
			{Character: "Merci", Meaning: "Thank you", Reps: 2, Interval: 6, Ease: 2.5, NextReview: future},
		},
	}
	if err := deck.SaveDeck(frenchPath, frenchDeck); err != nil {
		t.Fatalf("SaveDeck french failed: %v", err)
	}

	cfg := config.Default()
	cfg.FilePath = filepath.Join(tmp, "config.yaml")
	cfg.DecksDir = decksDir
	cfg.TextsDir = filepath.Join(tmp, "texts")
	cfg.ReadingDir = filepath.Join(tmp, "reading")
	cfg.StatsFile = filepath.Join(tmp, "stats.yaml")
	cfg.QuizSM2Sync = false // Daily Quiz must sync SM-2 even when QuizSM2Sync is false

	m := NewWithConfig(cfg)
	m.Width = 100
	m.Height = 40
	return m, mandarinPath, frenchPath
}

func TestDailyQuizDefaultActionSelectedDecks(t *testing.T) {
	m, _, _ := setupDailyQuizTempModel(t, true)

	if m.Mode != ModeDailyQuiz {
		t.Fatalf("expected default mode ModeDailyQuiz, got %d", m.Mode)
	}
	if m.DailyDue.SelectedDueCards != 2 || m.DailyDue.SelectedDueDecks != 1 {
		t.Fatalf("expected 2 selected due cards across 1 deck, got %+v", m.DailyDue)
	}

	mainView := m.View()
	if !strings.Contains(mainView, "Daily Quiz (SM-2)") || !strings.Contains(mainView, "2 due") {
		t.Errorf("expected Main Menu to display Daily Quiz and '2 due', got:\n%s", mainView)
	}

	// Pressing Enter immediately starts Daily Quiz with only the 2 due cards from selected deck
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if m.State != StateQuiz || !m.QuizIsDaily {
		t.Fatalf("expected StateQuiz with QuizIsDaily=true, got state=%d daily=%v", m.State, m.QuizIsDaily)
	}
	if len(m.ActiveCards) != 2 {
		t.Fatalf("expected 2 due cards in Daily Quiz, got %d", len(m.ActiveCards))
	}
	quizView := m.View()
	if !strings.Contains(quizView, "DAILY SM-2") {
		t.Errorf("expected DAILY SM-2 badge in quiz header, got:\n%s", quizView)
	}
}

func TestDailyQuizFallbackToAllDueDecksWhenNoneSelected(t *testing.T) {
	m, _, _ := setupDailyQuizTempModel(t, false)

	if m.hasAnySelectedDeck() {
		t.Fatalf("expected no selected decks")
	}
	if m.DailyDue.AllDueCards != 3 || m.DailyDue.AllDueDecks != 2 {
		t.Fatalf("expected 3 total due cards across 2 decks, got %+v", m.DailyDue)
	}

	// Enter falls back to all due decks (2 in Mandarin + 1 in French = 3 due cards)
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if m.State != StateQuiz || !m.QuizIsDaily || !m.QuizFallbackAllDecks {
		t.Fatalf("expected Daily Quiz fallback mode, got state=%d daily=%v fallback=%v", m.State, m.QuizIsDaily, m.QuizFallbackAllDecks)
	}
	if len(m.ActiveCards) != 3 {
		t.Fatalf("expected 3 due cards across all decks, got %d", len(m.ActiveCards))
	}
}

func TestDailyQuizAdaptiveGradingFastEasyAndNormalGood(t *testing.T) {
	m, mandarinPath, _ := setupDailyQuizTempModel(t, true)

	// Start Daily Quiz
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)

	// Card 1: Fast correct answer (< QuizEasyThreshold) -> GradeEasy
	m.QuizQuestionStart = time.Now()
	ref1 := m.ActiveCards[m.CurrentIndex]
	correctKey := IndexToKey(m.CorrectIndex)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(correctKey)})
	m = updated.(Model)

	if !m.ShowFeedback || !m.IsCorrect {
		t.Fatalf("expected correct feedback for card 1")
	}
	if m.QuizLastGrade != sm2.GradeEasy || m.QuizEasyCount != 1 {
		t.Fatalf("expected GradeEasy and QuizEasyCount=1, got grade=%d easyCount=%d", m.QuizLastGrade, m.QuizEasyCount)
	}
	if !strings.Contains(m.View(), "Easy (fast!)") {
		t.Errorf("expected feedback to display 'Easy (fast!)'")
	}

	// Verify persisted SM-2 update on disk (GradeEasy keeps ease at 2.5, reps=1)
	d, err := deck.LoadDeck(mandarinPath)
	if err != nil {
		t.Fatalf("LoadDeck failed: %v", err)
	}
	if d.Cards[ref1.OrigIdx].Reps != 1 || d.Cards[ref1.OrigIdx].Ease != 2.5 {
		t.Errorf("expected GradeEasy persisted (Reps=1, Ease=2.5), got Reps=%d Ease=%.2f", d.Cards[ref1.OrigIdx].Reps, d.Cards[ref1.OrigIdx].Ease)
	}

	// Advance to Card 2
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeySpace})
	m = updated.(Model)

	// Card 2: Normal speed correct answer (> QuizEasyThreshold) -> GradeGood
	m.QuizQuestionStart = time.Now().Add(-5 * time.Second)
	ref2 := m.ActiveCards[m.CurrentIndex]
	correctKey = IndexToKey(m.CorrectIndex)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(correctKey)})
	m = updated.(Model)

	if m.QuizLastGrade != sm2.GradeGood {
		t.Fatalf("expected GradeGood for slower answer, got grade=%d", m.QuizLastGrade)
	}
	d, err = deck.LoadDeck(mandarinPath)
	if err != nil {
		t.Fatalf("LoadDeck failed: %v", err)
	}
	if d.Cards[ref2.OrigIdx].Reps != 1 || d.Cards[ref2.OrigIdx].Ease >= 2.5 {
		t.Errorf("expected GradeGood persisted (Reps=1, Ease<2.5), got Reps=%d Ease=%.2f", d.Cards[ref2.OrigIdx].Reps, d.Cards[ref2.OrigIdx].Ease)
	}
}

func TestDailyQuizRequeueAndRetryMastery(t *testing.T) {
	m, mandarinPath, _ := setupDailyQuizTempModel(t, true)

	// Start Daily Quiz (2 due cards)
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if len(m.ActiveCards) != 2 {
		t.Fatalf("expected 2 active cards, got %d", len(m.ActiveCards))
	}

	// Answer Card 1 WRONGLY -> should grade GradeWrong and re-queue Card 1
	missedRef := m.ActiveCards[0]
	wrongIdx := (m.CorrectIndex + 1) % len(m.QuizOptions)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(IndexToKey(wrongIdx))})
	m = updated.(Model)

	if len(m.ActiveCards) != 3 {
		t.Fatalf("expected missed card to be re-queued (len=3), got len=%d", len(m.ActiveCards))
	}
	if m.QuizRequeuedCount != 1 {
		t.Fatalf("expected QuizRequeuedCount=1, got %d", m.QuizRequeuedCount)
	}
	if !strings.Contains(m.View(), "re-queued for retry") {
		t.Errorf("expected feedback to mention re-queued for retry")
	}

	// Advance to Card 2 and answer correctly
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeySpace})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(IndexToKey(m.CorrectIndex))})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeySpace})
	m = updated.(Model)

	// Now on Card 3 (the re-queued copy of missedRef)
	if m.ActiveCards[m.CurrentIndex] != missedRef {
		t.Fatalf("expected re-queued card %+v at index 2, got %+v", missedRef, m.ActiveCards[m.CurrentIndex])
	}
	if !strings.Contains(m.View(), "↻ RETRY") {
		t.Errorf("expected RETRY badge on re-queued card")
	}

	// Answer retry correctly -> should NOT promote SM-2 Reps above 0
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(IndexToKey(m.CorrectIndex))})
	m = updated.(Model)
	if !strings.Contains(m.View(), "Retry mastered") {
		t.Errorf("expected 'Retry mastered' in feedback")
	}

	d, err := deck.LoadDeck(mandarinPath)
	if err != nil {
		t.Fatalf("LoadDeck failed: %v", err)
	}
	if d.Cards[missedRef.OrigIdx].Reps != 0 {
		t.Errorf("expected missed-then-retried card to keep Reps=0 for tomorrow's review, got %d", d.Cards[missedRef.OrigIdx].Reps)
	}
}

func TestDailyQuizMisclickOverrideUndoesRequeue(t *testing.T) {
	m, mandarinPath, _ := setupDailyQuizTempModel(t, true)

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	ref := m.ActiveCards[0]

	// Answer wrongly -> re-queues (len 2 -> 3)
	wrongIdx := (m.CorrectIndex + 1) % len(m.QuizOptions)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(IndexToKey(wrongIdx))})
	m = updated.(Model)
	if len(m.ActiveCards) != 3 {
		t.Fatalf("expected len=3 after wrong answer, got %d", len(m.ActiveCards))
	}

	// Press 'k' ("I knew it") -> should remove re-queued copy and roll back SM-2 to GradeGood
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'k'}})
	m = updated.(Model)
	if len(m.ActiveCards) != 2 {
		t.Fatalf("expected re-queued card removed after 'k' override (len=2), got %d", len(m.ActiveCards))
	}
	if m.QuizRequeuedCount != 0 {
		t.Fatalf("expected QuizRequeuedCount=0 after override, got %d", m.QuizRequeuedCount)
	}

	d, err := deck.LoadDeck(mandarinPath)
	if err != nil {
		t.Fatalf("LoadDeck failed: %v", err)
	}
	if d.Cards[ref.OrigIdx].Reps != 1 {
		t.Errorf("expected Reps=1 after 'k' rollback, got %d", d.Cards[ref.OrigIdx].Reps)
	}
}

func TestDailyQuizCaughtUpAndDeckBrowserDueBadges(t *testing.T) {
	tmp := t.TempDir()
	decksDir := filepath.Join(tmp, "decks")
	future := time.Now().AddDate(0, 0, 7).Format("2006-01-02")

	deckPath := filepath.Join(decksDir, "Mandarin", "done.yaml")
	d := deck.Deck{
		Selected: true,
		Cards: []deck.Flashcard{
			{Character: "水", Pinyin: "shuǐ", Meaning: "Water", Reps: 2, Interval: 6, Ease: 2.5, NextReview: future},
		},
	}
	if err := deck.SaveDeck(deckPath, d); err != nil {
		t.Fatalf("SaveDeck failed: %v", err)
	}

	cfg := config.Default()
	cfg.FilePath = filepath.Join(tmp, "config.yaml")
	cfg.DecksDir = decksDir
	cfg.StatsFile = filepath.Join(tmp, "stats.yaml")

	m := NewWithConfig(cfg)
	m.Width = 100
	m.Height = 40

	// Starting Daily Quiz when 0 due shows caught-up screen
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if !strings.Contains(m.View(), "All caught up for today!") {
		t.Errorf("expected caught-up message, got:\n%s", m.View())
	}

	// Pressing 'b' opens DirSelect in ModeDailyQuiz
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'b'}})
	m = updated.(Model)
	if m.State != StateDirSelect || m.Mode != ModeDailyQuiz {
		t.Fatalf("expected StateDirSelect in ModeDailyQuiz, got state=%d mode=%d", m.State, m.Mode)
	}

	// Enter Mandarin -> DeckSelect should show "caught up"
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if m.State != StateDeckSelect {
		t.Fatalf("expected StateDeckSelect, got %d", m.State)
	}
	if !strings.Contains(m.View(), "caught up") {
		t.Errorf("expected 'caught up' badge in DeckSelect, got:\n%s", m.View())
	}
}

func TestLearnNewFromDailyQuizCompleteAndAutoSelect(t *testing.T) {
	tmp := t.TempDir()
	decksDir := filepath.Join(tmp, "decks")
	today := time.Now().Format("2006-01-02")
	future := time.Now().AddDate(0, 0, 7).Format("2006-01-02")

	// Deck 01 is selected with 1 due card (and 1 future card)
	deck01Path := filepath.Join(decksDir, "Mandarin", "Story", "01_part1.yaml")
	if err := deck.SaveDeck(deck01Path, deck.Deck{
		Selected: true,
		Cards: []deck.Flashcard{
			{Character: "水", Pinyin: "shuǐ", Meaning: "Water", Reps: 1, Interval: 1, Ease: 2.5, NextReview: today},
			{Character: "火", Pinyin: "huǒ", Meaning: "Fire", Reps: 2, Interval: 6, Ease: 2.5, NextReview: future},
		},
	}); err != nil {
		t.Fatalf("SaveDeck 01 failed: %v", err)
	}

	// Deck 02 is NOT selected and has 5 brand-new cards
	deck02Path := filepath.Join(decksDir, "Mandarin", "Story", "02_part2.yaml")
	if err := deck.SaveDeck(deck02Path, deck.Deck{
		Selected: false,
		Cards: []deck.Flashcard{
			{Character: "山", Pinyin: "shān", Meaning: "Mountain"},
			{Character: "风", Pinyin: "fēng", Meaning: "Wind"},
			{Character: "云", Pinyin: "yún", Meaning: "Cloud"},
			{Character: "雨", Pinyin: "yǔ", Meaning: "Rain"},
			{Character: "雪", Pinyin: "xuě", Meaning: "Snow"},
		},
	}); err != nil {
		t.Fatalf("SaveDeck 02 failed: %v", err)
	}

	cfg := config.Default()
	cfg.FilePath = filepath.Join(tmp, "config.yaml")
	cfg.DecksDir = decksDir
	cfg.StatsFile = filepath.Join(tmp, "stats.yaml")
	cfg.LearnBatchSize = 3

	m := NewWithConfig(cfg)
	m.Width = 100
	m.Height = 40

	// 1. Start Daily Quiz (1 due card from 01_part1)
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if len(m.ActiveCards) != 1 {
		t.Fatalf("expected 1 due card, got %d", len(m.ActiveCards))
	}

	// Answer correctly and advance to Daily Quiz Complete screen
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(IndexToKey(m.CorrectIndex))})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeySpace})
	m = updated.(Model)

	completeView := m.View()
	if !strings.Contains(completeView, "Daily Quiz complete!") {
		t.Fatalf("expected Daily Quiz complete screen, got:\n%s", completeView)
	}
	if !strings.Contains(completeView, "02_part2.yaml") || !strings.Contains(completeView, "Learn 3 new cards") {
		t.Errorf("expected complete screen to preview 3 new cards from 02_part2.yaml, got:\n%s", completeView)
	}

	// 2. Press 'n' to launch Learn New Things Mode
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	m = updated.(Model)
	if m.State != StateQuiz || !m.QuizIsLearnNew {
		t.Fatalf("expected StateQuiz with QuizIsLearnNew=true, got state=%d learnNew=%v", m.State, m.QuizIsLearnNew)
	}
	if len(m.ActiveCards) != 3 {
		t.Fatalf("expected batch of 3 new cards, got %d", len(m.ActiveCards))
	}
	if !strings.Contains(m.View(), "✦ LEARN NEW") {
		t.Errorf("expected LEARN NEW badge in header, got:\n%s", m.View())
	}

	// Verify 02_part2.yaml was automatically selected and persisted on disk
	d02, err := deck.LoadDeck(deck02Path)
	if err != nil {
		t.Fatalf("LoadDeck 02 failed: %v", err)
	}
	if !d02.Selected {
		t.Errorf("expected 02_part2.yaml to be persisted with selected: true")
	}

	// 3. Complete all 3 new cards
	for i := 0; i < 3; i++ {
		updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(IndexToKey(m.CorrectIndex))})
		m = updated.(Model)
		updated, _ = m.Update(tea.KeyMsg{Type: tea.KeySpace})
		m = updated.(Model)
	}

	learnDoneView := m.View()
	if !strings.Contains(learnDoneView, "New cards learned! SM-2 updated.") {
		t.Fatalf("expected Learn New complete title, got:\n%s", learnDoneView)
	}
	if !strings.Contains(learnDoneView, "Added to active decks") {
		t.Errorf("expected 'Added to active decks' notice, got:\n%s", learnDoneView)
	}
	if !strings.Contains(learnDoneView, "Learn 2 more new") {
		t.Errorf("expected prompt for remaining 2 new cards, got:\n%s", learnDoneView)
	}

	// Verify 3 cards in 02_part2 now have SM-2 Reps=1 and 2 remain new
	d02, err = deck.LoadDeck(deck02Path)
	if err != nil {
		t.Fatalf("LoadDeck 02 failed: %v", err)
	}
	if d02.CountNew() != 2 {
		t.Errorf("expected 2 new cards remaining in 02_part2, got %d", d02.CountNew())
	}

	// 4. Press 'n' again to learn the final 2 cards
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	m = updated.(Model)
	if !m.QuizIsLearnNew || len(m.ActiveCards) != 2 {
		t.Fatalf("expected second batch of 2 new cards, got learnNew=%v len=%d", m.QuizIsLearnNew, len(m.ActiveCards))
	}
	for i := 0; i < 2; i++ {
		updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(IndexToKey(m.CorrectIndex))})
		m = updated.(Model)
		updated, _ = m.Update(tea.KeyMsg{Type: tea.KeySpace})
		m = updated.(Model)
	}

	// No new cards left anywhere -> pressing 'n' should show "All cards learned!"
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	m = updated.(Model)
	if !strings.Contains(m.View(), "All cards learned!") {
		t.Errorf("expected 'All cards learned!' screen when 0 new cards remain, got:\n%s", m.View())
	}
}

func TestLearnNewFromCaughtUpAndMainMenu(t *testing.T) {
	tmp := t.TempDir()
	decksDir := filepath.Join(tmp, "decks")
	future := time.Now().AddDate(0, 0, 7).Format("2006-01-02")

	// Selected deck is caught up
	if err := deck.SaveDeck(filepath.Join(decksDir, "Mandarin", "01_done.yaml"), deck.Deck{
		Selected: true,
		Cards: []deck.Flashcard{
			{Character: "水", Pinyin: "shuǐ", Meaning: "Water", Reps: 2, Interval: 6, Ease: 2.5, NextReview: future},
		},
	}); err != nil {
		t.Fatalf("SaveDeck failed: %v", err)
	}
	// Sibling deck has new cards
	if err := deck.SaveDeck(filepath.Join(decksDir, "Mandarin", "02_next.yaml"), deck.Deck{
		Selected: false,
		Cards: []deck.Flashcard{
			{Character: "火", Pinyin: "huǒ", Meaning: "Fire"},
			{Character: "山", Pinyin: "shān", Meaning: "Mountain"},
		},
	}); err != nil {
		t.Fatalf("SaveDeck failed: %v", err)
	}

	cfg := config.Default()
	cfg.FilePath = filepath.Join(tmp, "config.yaml")
	cfg.DecksDir = decksDir
	cfg.StatsFile = filepath.Join(tmp, "stats.yaml")

	m := NewWithConfig(cfg)
	m.Width = 100
	m.Height = 40

	// Main Menu shows Learn New option
	mainView := m.View()
	if !strings.Contains(mainView, "Learn New") {
		t.Errorf("expected Main Menu to show Learn New shortcut, got:\n%s", mainView)
	}

	// Enter Daily Quiz -> Caught Up screen shows [n] Learn 2 new cards
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	caughtUpView := m.View()
	if !strings.Contains(caughtUpView, "All caught up for today!") || !strings.Contains(caughtUpView, "Learn 2 new cards") {
		t.Fatalf("expected caught-up screen with Learn 2 new cards, got:\n%s", caughtUpView)
	}

	// Press 'n' from caught-up screen -> enters Learn New Things Mode
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	m = updated.(Model)
	if m.State != StateQuiz || !m.QuizIsLearnNew || len(m.ActiveCards) != 2 {
		t.Fatalf("expected Learn New session with 2 cards, got state=%d learnNew=%v len=%d", m.State, m.QuizIsLearnNew, len(m.ActiveCards))
	}
}
