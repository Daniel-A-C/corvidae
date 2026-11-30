package deck

import (
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// LearnBatch represents a recommended batch of new (never-reviewed) cards to introduce next.
type LearnBatch struct {
	Cards           []CardRef
	Decks           map[string]Deck
	SourceDeckRels  []string // Unique slash-normalized relative paths contributing cards, in priority order
	NewlyAddedRels  []string // Subset of SourceDeckRels that were not already selected
	PrimaryDeckRel  string   // First deck in SourceDeckRels
	RemainingInDeck int      // New cards still left in PrimaryDeckRel after taking this batch
	TotalNewAvail   int      // Total new cards available across all decks in baseDir
	Reason          string   // Short human-readable reason for the recommendation
}

type deckScan struct {
	rel        string // slash-normalized path relative to baseDir
	fullPath   string
	deck       Deck
	newIndices []int
	hasStudied bool
}

type candidateDeck struct {
	scan   *deckScan
	reason string
}

// RecommendNewBatch scans baseDir and intelligently selects up to batchSize new cards
// (Reps == 0 && NextReview == "") to learn next, prioritizing:
//
// When decks are selected:
//  1. Remaining new cards in currently selected decks
//  2. Next sequential sibling deck(s) in the same folder(s) after the highest selected deck
//  3. Earlier unlearned sibling deck(s) in the same folder(s)
//  4. Unlearned decks in ancestor folders (same topic/language), preferring sequential order
//  5. Any remaining deck with new cards across baseDir
//
// When no decks are selected:
//  1. Partially learned decks (already have some studied cards and still have new cards)
//  2. Next sequential sibling deck(s) after already-studied decks in the same folder
//  3. Unlearned decks in the same ancestor/language folders as studied decks
//  4. Any deck with new cards across baseDir
func RecommendNewBatch(baseDir string, selectedRelPaths []string, batchSize int) (LearnBatch, error) {
	result := LearnBatch{
		Decks: make(map[string]Deck),
	}
	if baseDir == "" {
		return result, nil
	}
	if batchSize <= 0 {
		batchSize = 10
	}

	allFiles, err := GetAllDeckFiles(baseDir, "")
	if err != nil {
		return result, err
	}

	var scans []*deckScan
	scanByRel := make(map[string]*deckScan)
	for _, rel := range allFiles {
		if filepath.Base(rel) == "marked.yaml" {
			continue
		}
		normRel := filepath.ToSlash(rel)
		fullPath := filepath.Join(baseDir, rel)
		d, loadErr := LoadDeck(fullPath)
		if loadErr != nil {
			continue
		}
		s := &deckScan{
			rel:      normRel,
			fullPath: fullPath,
			deck:     d,
		}
		for i, c := range d.Cards {
			if c.IsNew() {
				s.newIndices = append(s.newIndices, i)
			} else {
				s.hasStudied = true
			}
		}
		result.TotalNewAvail += len(s.newIndices)
		scans = append(scans, s)
		scanByRel[normRel] = s
	}

	if result.TotalNewAvail == 0 {
		return result, nil
	}

	sort.Slice(scans, func(i, j int) bool {
		return NaturalLess(scans[i].rel, scans[j].rel)
	})

	selectedSet := make(map[string]bool)
	for _, raw := range selectedRelPaths {
		norm := normalizeRelPath(baseDir, raw)
		if norm != "" {
			if _, ok := scanByRel[norm]; ok {
				selectedSet[norm] = true
			}
		}
	}

	var ordered []candidateDeck
	added := make(map[string]bool)
	addCandidate := func(s *deckScan, reason string) {
		if s == nil || len(s.newIndices) == 0 || added[s.rel] {
			return
		}
		added[s.rel] = true
		ordered = append(ordered, candidateDeck{scan: s, reason: reason})
	}

	if len(selectedSet) > 0 {
		// Tier 1: Remaining new cards in currently selected decks
		for _, s := range scans {
			if selectedSet[s.rel] {
				addCandidate(s, "Continue selected deck")
			}
		}

		// Group selected decks by immediate folder and find highest selected deck per folder
		selectedDirs := make(map[string]string) // dir -> highest selected rel in that dir
		for _, s := range scans {
			if !selectedSet[s.rel] {
				continue
			}
			dir := path.Dir(s.rel)
			if cur, ok := selectedDirs[dir]; !ok || NaturalLess(cur, s.rel) {
				selectedDirs[dir] = s.rel
			}
		}
		var dirList []string
		for dir := range selectedDirs {
			dirList = append(dirList, dir)
		}
		sort.Slice(dirList, func(i, j int) bool {
			return NaturalLess(dirList[i], dirList[j])
		})

		// Tier 2a: Sibling decks in the same folder(s) coming AFTER the highest selected deck
		for _, dir := range dirList {
			anchor := selectedDirs[dir]
			for _, s := range scans {
				if !selectedSet[s.rel] && path.Dir(s.rel) == dir && NaturalLess(anchor, s.rel) {
					addCandidate(s, "Next deck in "+friendlyDirName(dir))
				}
			}
		}
		// Tier 2b: Earlier sibling decks in the same folder(s)
		for _, dir := range dirList {
			anchor := selectedDirs[dir]
			for _, s := range scans {
				if !selectedSet[s.rel] && path.Dir(s.rel) == dir && NaturalLess(s.rel, anchor) {
					addCandidate(s, "Unlearned deck in "+friendlyDirName(dir))
				}
			}
		}

		// Tier 3: Walk up ancestor folders (e.g. Mandarin/HarryPotter -> Mandarin)
		for _, dir := range dirList {
			cur := dir
			for cur != "." && cur != "/" && cur != "" {
				parent := path.Dir(cur)
				if parent == cur || parent == "." {
					break
				}
				prefix := parent + "/"
				// Tier 3a: Decks in parent subtree coming AFTER cur
				for _, s := range scans {
					if !selectedSet[s.rel] && strings.HasPrefix(s.rel, prefix) && NaturalLess(cur+"/", s.rel) {
						addCandidate(s, "Next topic in "+friendlyDirName(parent))
					}
				}
				// Tier 3b: Earlier decks in parent subtree
				for _, s := range scans {
					if !selectedSet[s.rel] && strings.HasPrefix(s.rel, prefix) {
						addCandidate(s, "Unlearned deck in "+friendlyDirName(parent))
					}
				}
				cur = parent
			}
		}

		// Tier 4: Any remaining deck anywhere with new cards
		for _, s := range scans {
			addCandidate(s, "New deck available")
		}
	} else {
		// No decks selected:
		// Tier 1: Partially studied decks that still have new cards
		for _, s := range scans {
			if s.hasStudied && len(s.newIndices) > 0 {
				addCandidate(s, "Continue partially learned deck")
			}
		}

		// Tier 2: Next sequential sibling after any studied deck
		studiedDirs := make(map[string]string)
		for _, s := range scans {
			if !s.hasStudied {
				continue
			}
			dir := path.Dir(s.rel)
			if cur, ok := studiedDirs[dir]; !ok || NaturalLess(cur, s.rel) {
				studiedDirs[dir] = s.rel
			}
		}
		var studiedDirList []string
		for dir := range studiedDirs {
			studiedDirList = append(studiedDirList, dir)
		}
		sort.Slice(studiedDirList, func(i, j int) bool {
			return NaturalLess(studiedDirList[i], studiedDirList[j])
		})

		for _, dir := range studiedDirList {
			anchor := studiedDirs[dir]
			for _, s := range scans {
				if path.Dir(s.rel) == dir && NaturalLess(anchor, s.rel) {
					addCandidate(s, "Next deck in "+friendlyDirName(dir))
				}
			}
		}
		for _, dir := range studiedDirList {
			for _, s := range scans {
				if path.Dir(s.rel) == dir {
					addCandidate(s, "Unlearned deck in "+friendlyDirName(dir))
				}
			}
		}

		// Tier 3: Same ancestor/language folder as studied decks
		for _, dir := range studiedDirList {
			cur := dir
			for cur != "." && cur != "/" && cur != "" {
				parent := path.Dir(cur)
				if parent == cur || parent == "." {
					break
				}
				prefix := parent + "/"
				for _, s := range scans {
					if strings.HasPrefix(s.rel, prefix) && NaturalLess(cur+"/", s.rel) {
						addCandidate(s, "Next topic in "+friendlyDirName(parent))
					}
				}
				for _, s := range scans {
					if strings.HasPrefix(s.rel, prefix) {
						addCandidate(s, "Unlearned deck in "+friendlyDirName(parent))
					}
				}
				cur = parent
			}
		}

		// Tier 4: Any deck with new cards
		for _, s := range scans {
			addCandidate(s, "Start learning new deck")
		}
	}

	// Collect up to batchSize cards from the ordered candidate decks
	sourceSeen := make(map[string]bool)
	primaryTaken := 0
	var primaryScan *deckScan

	for _, cand := range ordered {
		if len(result.Cards) >= batchSize {
			break
		}
		s := cand.scan
		needed := batchSize - len(result.Cards)
		take := len(s.newIndices)
		if take > needed {
			take = needed
		}
		if take <= 0 {
			continue
		}

		if primaryScan == nil {
			primaryScan = s
			result.PrimaryDeckRel = s.rel
			result.Reason = cand.reason
			primaryTaken = take
		}

		result.Decks[s.fullPath] = s.deck
		if !sourceSeen[s.rel] {
			sourceSeen[s.rel] = true
			result.SourceDeckRels = append(result.SourceDeckRels, s.rel)
			if !selectedSet[s.rel] {
				result.NewlyAddedRels = append(result.NewlyAddedRels, s.rel)
			}
		}

		for i := 0; i < take; i++ {
			result.Cards = append(result.Cards, CardRef{
				Filename: s.fullPath,
				OrigIdx:  s.newIndices[i],
			})
		}
	}

	if primaryScan != nil {
		result.RemainingInDeck = len(primaryScan.newIndices) - primaryTaken
	}

	return result, nil
}

func normalizeRelPath(baseDir, raw string) string {
	if raw == "" {
		return ""
	}
	if filepath.IsAbs(raw) && baseDir != "" {
		if rel, err := filepath.Rel(baseDir, raw); err == nil {
			raw = rel
		}
	}
	return filepath.ToSlash(filepath.Clean(raw))
}

func friendlyDirName(dir string) string {
	if dir == "" || dir == "." {
		return "Decks"
	}
	return strings.ReplaceAll(dir, "/", " › ")
}

// NaturalLess compares two strings using natural numeric ordering so that
// "balatro2.yaml" sorts before "balatro10.yaml" and "06_a.yaml" before "07_b.yaml".
func NaturalLess(a, b string) bool {
	ia, ib := 0, 0
	for ia < len(a) && ib < len(b) {
		ca, cb := a[ia], b[ib]
		aDigit := ca >= '0' && ca <= '9'
		bDigit := cb >= '0' && cb <= '9'

		if aDigit && bDigit {
			// Skip leading zeros for numeric value comparison, but remember start
			za, zb := ia, ib
			for ia < len(a) && a[ia] == '0' {
				ia++
			}
			for ib < len(b) && b[ib] == '0' {
				ib++
			}
			na, nb := ia, ib
			for ia < len(a) && a[ia] >= '0' && a[ia] <= '9' {
				ia++
			}
			for ib < len(b) && b[ib] >= '0' && b[ib] <= '9' {
				ib++
			}
			lenA, lenB := ia-na, ib-nb
			if lenA != lenB {
				return lenA < lenB
			}
			if a[na:ia] != b[nb:ib] {
				return a[na:ia] < b[nb:ib]
			}
			// Equal numeric value; tie-break by total digit length (more leading zeros first)
			if ia-za != ib-zb {
				return (ia - za) > (ib - zb)
			}
			continue
		}

		la, lb := toLowerASCII(ca), toLowerASCII(cb)
		if la != lb {
			return la < lb
		}
		if ca != cb {
			return ca < cb
		}
		ia++
		ib++
	}
	return len(a) < len(b)
}

func toLowerASCII(b byte) byte {
	if b >= 'A' && b <= 'Z' {
		return b + ('a' - 'A')
	}
	return b
}
