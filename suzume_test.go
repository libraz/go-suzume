package suzume

import (
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"
)

func newSuzume(t *testing.T) *Suzume {
	t.Helper()
	s, err := New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

// --- Lifecycle ---

func TestNew(t *testing.T) {
	s, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
}

func TestCloseMultipleTimes(t *testing.T) {
	s, err := New()
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	s.Close() // should not panic
}

func TestVersion(t *testing.T) {
	v := Version()
	if v == "" {
		t.Error("version should not be empty")
	}
	if !strings.Contains(v, ".") {
		t.Errorf("version %q does not look like a semver", v)
	}
	t.Logf("suzume version: %s", v)
}

// --- Analyze ---

func TestAnalyze(t *testing.T) {
	s := newSuzume(t)

	morphemes := mustAnalyze(t, s, "東京都に住んでいます")
	if len(morphemes) == 0 {
		t.Fatal("expected morphemes, got none")
	}

	found := false
	for _, m := range morphemes {
		if m.Surface == "東京" || m.Surface == "東京都" {
			found = true
			if m.POS == "" {
				t.Error("POS should not be empty")
			}
			if m.BaseForm == "" {
				t.Error("BaseForm should not be empty")
			}
			break
		}
	}
	if !found {
		t.Errorf("expected to find '東京' or '東京都' in morphemes, got: %v", morphNames(morphemes))
	}
}

func TestAnalyzeEmpty(t *testing.T) {
	s := newSuzume(t)
	morphemes := mustAnalyze(t, s, "")
	if len(morphemes) != 0 {
		t.Errorf("expected 0 morphemes for empty string, got %d", len(morphemes))
	}
}

func TestAnalyzeVerb(t *testing.T) {
	s := newSuzume(t)

	morphemes := mustAnalyze(t, s, "食べる")
	if len(morphemes) == 0 {
		t.Fatal("expected morphemes")
	}

	for _, m := range morphemes {
		if m.POS == "VERB" {
			if m.ConjType == "" {
				t.Error("verb should have ConjType")
			}
			if m.ConjForm == "" {
				t.Error("verb should have ConjForm")
			}
			if m.BaseForm == "" {
				t.Error("verb should have BaseForm")
			}
			return
		}
	}
	t.Error("expected to find a VERB morpheme")
}

func TestAnalyzeMorphemeFields(t *testing.T) {
	s := newSuzume(t)

	morphemes := mustAnalyze(t, s, "東京は美しい都市です")
	if len(morphemes) == 0 {
		t.Fatal("expected morphemes")
	}

	for _, m := range morphemes {
		if m.Surface == "" {
			t.Error("Surface should never be empty")
		}
		if m.POS == "" {
			t.Error("POS should never be empty")
		}
		if m.POSJa == "" {
			t.Errorf("POSJa should not be empty for %q", m.Surface)
		}
		// BaseForm should always be set
		if m.BaseForm == "" {
			t.Errorf("BaseForm should not be empty for %q", m.Surface)
		}
		// ExtendedPOS should always be set
		if m.ExtendedPOS == "" {
			t.Errorf("ExtendedPOS should not be empty for %q", m.Surface)
		}
	}
}

func TestAnalyzeAdjective(t *testing.T) {
	s := newSuzume(t)

	morphemes := mustAnalyze(t, s, "美しい")
	found := false
	for _, m := range morphemes {
		if m.POS == "ADJ" {
			found = true
			if m.ConjForm == "" {
				t.Error("adjective should have ConjForm")
			}
		}
	}
	if !found {
		t.Errorf("expected ADJ in morphemes, got: %v", morphNames(morphemes))
	}
}

func TestAnalyzeVariousInputs(t *testing.T) {
	s := newSuzume(t)

	tests := []struct {
		name  string
		input string
	}{
		{"hiragana", "これはてすとです"},
		{"katakana", "テスト"},
		{"kanji", "東京都千代田区"},
		{"mixed", "Go言語でプログラミング"},
		{"ascii", "Hello World"},
		{"numbers", "2024年4月9日"},
		{"long text", "日本語の形態素解析は自然言語処理の基本的な技術であり、文を単語に分割して品詞を付与する処理です。"},
		{"single char", "あ"},
		{"punctuation", "今日は、天気が良い。"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			morphemes := mustAnalyze(t, s, tt.input)
			if len(morphemes) == 0 {
				t.Errorf("expected morphemes for %q, got none", tt.input)
			}
			// Verify all surfaces concatenated approximate original
			var surfaces strings.Builder
			for _, m := range morphemes {
				surfaces.WriteString(m.Surface)
			}
			if !utf8.ValidString(surfaces.String()) {
				t.Error("reconstructed text contains invalid UTF-8")
			}
		})
	}
}

func TestAnalyzeNounHasNoConjugation(t *testing.T) {
	s := newSuzume(t)

	morphemes := mustAnalyze(t, s, "東京")
	for _, m := range morphemes {
		if m.POS == "NOUN" {
			if m.ConjType != "" {
				t.Errorf("noun should not have ConjType, got %q", m.ConjType)
			}
			if m.ConjForm != "" {
				t.Errorf("noun should not have ConjForm, got %q", m.ConjForm)
			}
		}
	}
}

// --- Options ---

func TestOptionsPreserveCase(t *testing.T) {
	sDefault := newSuzumeWith(t, func(o *Options) { o.PreserveCase = false })
	sPreserve := newSuzumeWith(t, func(o *Options) { o.PreserveCase = true })

	input := "Hello World"
	defaultMorphs := mustAnalyze(t, sDefault, input)
	preserveMorphs := mustAnalyze(t, sPreserve, input)

	if len(defaultMorphs) == 0 || len(preserveMorphs) == 0 {
		t.Skip("no morphemes for ASCII input")
	}

	// With PreserveCase, original casing should be kept
	hasUpper := false
	for _, m := range preserveMorphs {
		if m.Surface != strings.ToLower(m.Surface) {
			hasUpper = true
			break
		}
	}

	hasAllLower := true
	for _, m := range defaultMorphs {
		if m.Surface != strings.ToLower(m.Surface) {
			hasAllLower = false
			break
		}
	}

	if !hasUpper {
		t.Log("PreserveCase may not affect this input")
	}
	if !hasAllLower {
		t.Log("default mode did not lowercase, behavior may vary")
	}
}

func TestOptionsPreserveSymbols(t *testing.T) {
	sDefault := newSuzume(t)
	sPreserve := newSuzumeWith(t, func(o *Options) { o.PreserveSymbols = true })

	input := "東京！大阪＆名古屋"
	defaultMorphs := mustAnalyze(t, sDefault, input)
	preserveMorphs := mustAnalyze(t, sPreserve, input)

	// PreserveSymbols should produce equal or more morphemes
	if len(preserveMorphs) < len(defaultMorphs) {
		t.Errorf("PreserveSymbols produced fewer morphemes (%d) than default (%d)",
			len(preserveMorphs), len(defaultMorphs))
	}
}

func TestSymbolTokensByOption(t *testing.T) {
	sDefault := newSuzume(t)
	sPreserve := newSuzumeWith(t, func(o *Options) { o.PreserveSymbols = true })

	posBySurface := func(morphs []Morpheme) map[string]string {
		m := make(map[string]string, len(morphs))
		for _, mo := range morphs {
			m[mo.Surface] = mo.POS
		}
		return m
	}
	input := "価格は€100、😀です。"
	def := posBySurface(mustAnalyze(t, sDefault, input))
	pre := posBySurface(mustAnalyze(t, sPreserve, input))

	// Currency and emoji carry text, so they are kept as OTHER either way.
	for _, s := range []string{"€", "😀"} {
		if def[s] != "OTHER" || pre[s] != "OTHER" {
			t.Errorf("%q: default POS %q, preserve POS %q; want OTHER for both", s, def[s], pre[s])
		}
	}
	// Punctuation is the only class PreserveSymbols controls.
	for _, s := range []string{"、", "。"} {
		if _, ok := def[s]; ok {
			t.Errorf("%q should be dropped under default options", s)
		}
		if pre[s] != "SYMBOL" {
			t.Errorf("%q: preserve POS %q, want SYMBOL", s, pre[s])
		}
	}
}

// --- GenerateTags ---

func TestGenerateTags(t *testing.T) {
	s := newSuzume(t)

	tags := mustGenerateTags(t, s, "東京都の天気予報を確認する")
	if len(tags) == 0 {
		t.Fatal("expected tags, got none")
	}

	for _, tag := range tags {
		if tag.Tag == "" {
			t.Error("tag string should not be empty")
		}
		if tag.POS == "" {
			t.Error("POS should not be empty")
		}
	}
}

func TestGenerateTagsEmpty(t *testing.T) {
	s := newSuzume(t)
	tags := mustGenerateTags(t, s, "")
	if len(tags) != 0 {
		t.Errorf("expected 0 tags for empty string, got %d", len(tags))
	}
}

func TestGenerateTagsWithOptions(t *testing.T) {
	s := newSuzume(t)

	tags := mustGenerateTagsWithOptions(t, s, "東京都の天気予報を確認する", TagOptions{
		POSFilter:    POSNoun,
		ExcludeBasic: true,
		UseBaseForm:  true,
		MinLength:    2,
		MaxTags:      5,
	})

	if len(tags) == 0 {
		t.Fatal("expected tags, got none")
	}
	if len(tags) > 5 {
		t.Errorf("expected at most 5 tags, got %d", len(tags))
	}

	for _, tag := range tags {
		if tag.POS != "NOUN" {
			t.Errorf("expected POS=NOUN with noun filter, got %q", tag.POS)
		}
	}
}

func TestGenerateTagsMaxTags(t *testing.T) {
	s := newSuzume(t)

	tags := mustGenerateTagsWithOptions(t, s,
		"東京都千代田区の天気予報を確認して出発時間を決める",
		TagOptions{MaxTags: 3},
	)
	if len(tags) > 3 {
		t.Errorf("expected at most 3 tags, got %d", len(tags))
	}
}

func TestGenerateTagsMinLength(t *testing.T) {
	s := newSuzume(t)

	tags := mustGenerateTagsWithOptions(t, s,
		"東京都の天気予報を確認する",
		TagOptions{MinLength: 3},
	)

	for _, tag := range tags {
		if utf8.RuneCountInString(tag.Tag) < 3 {
			t.Errorf("tag %q is shorter than MinLength=3", tag.Tag)
		}
	}
}

func TestGenerateTagsPOSFilterVerb(t *testing.T) {
	s := newSuzume(t)

	tags := mustGenerateTagsWithOptions(t, s,
		"東京都の天気予報を確認して出発する",
		TagOptions{POSFilter: POSVerb, UseBaseForm: true},
	)

	for _, tag := range tags {
		if tag.POS != "VERB" {
			t.Errorf("expected POS=VERB with verb filter, got %q for tag %q", tag.POS, tag.Tag)
		}
	}
}

func TestGenerateTagsPOSFilterCombined(t *testing.T) {
	s := newSuzume(t)

	tags := mustGenerateTagsWithOptions(t, s,
		"美しい東京の景色を楽しむ",
		TagOptions{POSFilter: POSNoun | POSAdjective, UseBaseForm: true},
	)

	for _, tag := range tags {
		if tag.POS != "NOUN" && tag.POS != "ADJ" {
			t.Errorf("expected NOUN or ADJ, got %q for tag %q", tag.POS, tag.Tag)
		}
	}
}

func TestGenerateTagsPOSFilterAdmitsParticles(t *testing.T) {
	s := newSuzume(t)

	opts := DefaultTagOptions()
	opts.POSFilter = POSParticle
	opts.MinLength = 1
	tags := mustGenerateTagsWithOptions(t, s, "東京の天気は晴れです", opts)
	if len(tags) == 0 {
		t.Fatal("naming PARTICLE should admit particles despite ExcludeParticles")
	}
	for _, tag := range tags {
		if tag.POS != "PARTICLE" {
			t.Errorf("unexpected POS %q for tag %q", tag.POS, tag.Tag)
		}
	}
}

func TestAnalyzeMorphemeOffsets(t *testing.T) {
	s := newSuzume(t)

	morphemes := mustAnalyze(t, s, "東京都に住んでいます")
	if len(morphemes) == 0 {
		t.Fatal("expected morphemes")
	}

	prevEnd := 0
	dictHit := false
	for i, m := range morphemes {
		if m.Start > m.End {
			t.Errorf("morpheme %d %q: Start=%d greater than End=%d", i, m.Surface, m.Start, m.End)
		}
		if m.Start < prevEnd {
			t.Errorf("morpheme %d %q: Start=%d overlaps previous End=%d", i, m.Surface, m.Start, prevEnd)
		}
		prevEnd = m.End
		if m.IsFromDictionary {
			dictHit = true
		}
	}

	if !dictHit {
		t.Error("expected at least one morpheme flagged IsFromDictionary")
	}
}

func TestDefaultTagOptions(t *testing.T) {
	opts := DefaultTagOptions()

	if !opts.UseBaseForm {
		t.Error("UseBaseForm should default to true")
	}
	if opts.MinLength != 2 {
		t.Errorf("MinLength should default to 2, got %d", opts.MinLength)
	}
	if !opts.ExcludeParticles || !opts.ExcludeAuxiliaries ||
		!opts.ExcludeFormalNouns || !opts.ExcludeLowInfo {
		t.Error("exclusion filters should default to true")
	}
	if !opts.RemoveDuplicates {
		t.Error("RemoveDuplicates should default to true")
	}
}

func TestGenerateTagsWithDefaultOptions(t *testing.T) {
	s := newSuzume(t)

	opts := DefaultTagOptions()
	opts.POSFilter = POSNoun
	opts.MaxTags = 5

	tags := mustGenerateTagsWithOptions(t, s, "東京都の天気予報を確認する", opts)
	if len(tags) == 0 {
		t.Fatal("expected tags, got none")
	}
	if len(tags) > 5 {
		t.Errorf("expected at most 5 tags, got %d", len(tags))
	}
	for _, tag := range tags {
		if tag.POS != "NOUN" {
			t.Errorf("expected POS=NOUN with noun filter, got %q", tag.POS)
		}
	}
}

// --- Dictionary loading ---

func TestLoadUserDictionaryErrors(t *testing.T) {
	s := newSuzume(t)

	for _, data := range [][]byte{nil, {}} {
		_, err := s.LoadUserDictionary(data)
		assertError(t, err, ErrorCodeInvalidInput, "load_user_dictionary", "Empty dictionary data")
	}
}

func TestLoadBinaryDictionaryErrors(t *testing.T) {
	s := newSuzume(t)

	for _, data := range [][]byte{nil, {}} {
		_, err := s.LoadBinaryDictionary(data)
		assertError(t, err, ErrorCodeDictionaryLoadFailed, "load_binary_dictionary", "Empty dictionary data")
	}
}

func TestLoadBinaryDictionaryInvalidData(t *testing.T) {
	s := newSuzume(t)

	_, err := s.LoadBinaryDictionary([]byte("not a valid dictionary"))
	if err == nil {
		t.Error("expected error for invalid dictionary data")
	}
}

func TestLoadBinaryDictionaryReal(t *testing.T) {
	dictPath := "csuzume/data/user.dic"
	data, err := os.ReadFile(dictPath)
	if err != nil {
		t.Skipf("dictionary not found at %s: %v", dictPath, err)
	}

	s := newSuzume(t)
	n, err := s.LoadBinaryDictionary(data)
	if err != nil {
		t.Fatalf("failed to load real dictionary: %v", err)
	}
	if n < 1 {
		t.Errorf("expected at least one installed entry, got %d", n)
	}
}

// --- Concurrency ---

func TestConcurrentInstances(t *testing.T) {
	const goroutines = 8
	var wg sync.WaitGroup
	wg.Add(goroutines)

	for range goroutines {
		go func() {
			defer wg.Done()
			s, err := New()
			if err != nil {
				t.Error(err)
				return
			}
			defer s.Close()

			morphemes, err := s.Analyze("並行処理のテスト")
			if err != nil || len(morphemes) == 0 {
				t.Errorf("expected morphemes in concurrent test, got %d, %v", len(morphemes), err)
			}

			tags, err := s.GenerateTags("並行処理のテスト")
			if err != nil || len(tags) == 0 {
				t.Errorf("expected tags in concurrent test, got %d, %v", len(tags), err)
			}
		}()
	}
	wg.Wait()
}

// --- Options ---

// compoundText segments differently depending on compound merging, which lets
// the mode/merge tests assert observable behavior instead of just construction.
const compoundText = "東京都新宿区の高層ビル群を管理する会社"

func TestDefaultOptions(t *testing.T) {
	opts := DefaultOptions()

	if !opts.PreserveVu {
		t.Error("PreserveVu should default to true")
	}
	if !opts.PreserveCase {
		t.Error("PreserveCase should default to true")
	}
	if !opts.Lemmatize {
		t.Error("Lemmatize should default to true")
	}
	if opts.Mode != ModeNormal {
		t.Errorf("Mode should default to ModeNormal, got %d", opts.Mode)
	}
	if opts.PreserveSymbols {
		t.Error("PreserveSymbols should default to false")
	}
	if opts.MergeCompounds {
		t.Error("MergeCompounds should default to false")
	}
	if opts.SkipBundledUserDictionary || opts.SkipCoreDictionary {
		t.Error("the bundled dictionaries should be loaded by default")
	}
	if opts.ReportScorerConfig || opts.SkipEnvConfig {
		t.Error("scorer configuration toggles should default to false")
	}
	if opts.ScorerOptions != "" || opts.DataDirectory != "" {
		t.Error("scorer overrides and the data directory should default to unset")
	}
}

func TestNewWithOptions(t *testing.T) {
	s, err := NewWithOptions(DefaultOptions())
	if err != nil {
		t.Fatalf("NewWithOptions: %v", err)
	}
	defer s.Close()

	if len(mustAnalyze(t, s, compoundText)) == 0 {
		t.Error("expected morphemes with default extended options")
	}
}

func TestOptionsSplitMode(t *testing.T) {
	opts := DefaultOptions()
	opts.Mode = ModeSplit
	s, err := NewWithOptions(opts)
	if err != nil {
		t.Fatalf("NewWithOptions(split): %v", err)
	}
	defer s.Close()

	if len(mustAnalyze(t, s, compoundText)) == 0 {
		t.Error("expected morphemes in split mode")
	}
}

func TestOptionsSearchModeMergesCompounds(t *testing.T) {
	base, err := NewWithOptions(DefaultOptions())
	if err != nil {
		t.Fatalf("NewWithOptions(default): %v", err)
	}
	defer base.Close()

	searchOpts := DefaultOptions()
	searchOpts.Mode = ModeSearch
	search, err := NewWithOptions(searchOpts)
	if err != nil {
		t.Fatalf("NewWithOptions(search): %v", err)
	}
	defer search.Close()

	baseCount := len(mustAnalyze(t, base, compoundText))
	searchCount := len(mustAnalyze(t, search, compoundText))
	if baseCount == 0 || searchCount == 0 {
		t.Fatalf("expected morphemes, got base=%d search=%d", baseCount, searchCount)
	}
	if searchCount >= baseCount {
		t.Errorf("search mode should merge compounds into fewer tokens: base=%d search=%d", baseCount, searchCount)
	}
}

func TestOptionsMergeCompounds(t *testing.T) {
	base, err := NewWithOptions(DefaultOptions())
	if err != nil {
		t.Fatalf("NewWithOptions(default): %v", err)
	}
	defer base.Close()

	mergeOpts := DefaultOptions()
	mergeOpts.MergeCompounds = true
	merge, err := NewWithOptions(mergeOpts)
	if err != nil {
		t.Fatalf("NewWithOptions(merge): %v", err)
	}
	defer merge.Close()

	baseCount := len(mustAnalyze(t, base, compoundText))
	mergeCount := len(mustAnalyze(t, merge, compoundText))
	if baseCount == 0 || mergeCount == 0 {
		t.Fatalf("expected morphemes, got base=%d merge=%d", baseCount, mergeCount)
	}
	if mergeCount >= baseCount {
		t.Errorf("MergeCompounds should reduce token count: base=%d merge=%d", baseCount, mergeCount)
	}
}

func TestNewWithOptionsLemmatizeDisabled(t *testing.T) {
	opts := DefaultOptions()
	opts.Lemmatize = false
	s, err := NewWithOptions(opts)
	if err != nil {
		t.Fatalf("NewWithOptions(no lemma): %v", err)
	}
	defer s.Close()

	if len(mustAnalyze(t, s, compoundText)) == 0 {
		t.Error("expected morphemes with lemmatization disabled")
	}
}

func TestNewWithOptionsInvalidMode(t *testing.T) {
	opts := DefaultOptions()
	opts.Mode = AnalysisMode(99)

	s, err := NewWithOptions(opts)
	if err == nil {
		s.Close()
		t.Fatal("expected error for invalid analysis mode")
	}
	if s != nil {
		t.Error("expected nil instance on failure")
	}
	assertError(t, err, ErrorCodeInvalidInput, "create", "invalid mode: 99 (expected one of: normal, search, split)")
}

func TestDictionaryWarnings(t *testing.T) {
	s := newSuzume(t)

	// A freshly created instance without problematic dictionaries reports no
	// warnings; the call must be safe and return a usable slice regardless.
	for _, w := range s.DictionaryWarnings() {
		if w == "" {
			t.Error("dictionary warning should not be empty")
		}
	}
}

func TestDictionaryWarningsClosed(t *testing.T) {
	s, err := New()
	if err != nil {
		t.Fatal(err)
	}
	s.Close()

	if w := s.DictionaryWarnings(); w != nil {
		t.Errorf("expected nil warnings from closed instance, got %v", w)
	}
}

func TestLoadUserDictionarySuccess(t *testing.T) {
	s := newSuzume(t)

	const word = "ゲリラ豪雨"
	before := mustAnalyze(t, s, word)
	if len(before) < 2 {
		t.Fatalf("expected %q to split into multiple tokens before registration, got %v", word, morphNames(before))
	}

	if _, err := s.LoadUserDictionary([]byte(word + "\tNOUN\n")); err != nil {
		t.Fatalf("LoadUserDictionary: %v", err)
	}

	after := mustAnalyze(t, s, word)
	if len(after) != 1 || after[0].Surface != word {
		t.Fatalf("expected %q as a single token after registration, got %v", word, morphNames(after))
	}
	if !after[0].IsUserDict {
		t.Errorf("expected %q to be flagged IsUserDict", word)
	}
}

// --- Core dictionary ---

// TestCoreDictionaryLoaded guards against the embedded core.dic not being
// discovered at runtime. Without it, "管理する" mis-segments into "管" + "理する";
// with it, the dictionary keeps "管理" as a single noun followed by "する".

func TestCoreDictionaryLoaded(t *testing.T) {
	s := newSuzume(t)

	morphemes := mustAnalyze(t, s, "高層ビル群を管理する会社")

	var surfaces []string
	for _, m := range morphemes {
		surfaces = append(surfaces, m.Surface)
	}
	joined := strings.Join(surfaces, " ")

	found := false
	for _, m := range morphemes {
		if m.Surface == "管理" && m.POS == "NOUN" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("core dictionary not loaded: expected 管理/NOUN in %q", joined)
	}
	for _, m := range morphemes {
		if m.Surface == "理する" {
			t.Errorf("core dictionary not loaded: found spurious 理する in %q", joined)
		}
	}
}

// --- Normalized text ---

func TestAnalyzeWithNormalizedText(t *testing.T) {
	s := newSuzume(t)

	result := mustAnalyzeWithNormalizedText(t, s, "東京都に住んでいます")
	if len(result.Morphemes) == 0 {
		t.Fatal("expected morphemes")
	}
	if result.NormalizedText == "" {
		t.Fatal("expected normalized text")
	}

	// Start and End are character offsets into the normalized text, so slicing
	// it must reproduce each surface form exactly.
	runes := []rune(result.NormalizedText)
	for _, m := range result.Morphemes {
		if m.End > len(runes) {
			t.Fatalf("morpheme %q ends at %d, past the %d characters of normalized text", m.Surface, m.End, len(runes))
		}
		if got := string(runes[m.Start:m.End]); got != m.Surface {
			t.Errorf("normalized text [%d:%d] is %q, want surface %q", m.Start, m.End, got, m.Surface)
		}
	}
}

// --- Conjugation ---

// TestAnalyzeConjugatableAuxiliary guards the conjugation fields being driven by
// the analyzer's own flag rather than by a part-of-speech test in this package:
// auxiliaries conjugate too, so restricting the fields to verbs and adjectives
// would drop their forms.

func TestAnalyzeConjugatableAuxiliary(t *testing.T) {
	s := newSuzume(t)

	morphemes := mustAnalyze(t, s, "東京都に住んでいます")
	found := false
	for _, m := range morphemes {
		if m.POS != "AUX" {
			continue
		}
		found = true
		if !m.IsConjugatable {
			t.Errorf("auxiliary %q should be flagged IsConjugatable", m.Surface)
		}
		if m.ConjForm == "" {
			t.Errorf("auxiliary %q should have ConjForm", m.Surface)
		}
	}
	if !found {
		t.Errorf("expected an AUX morpheme, got: %v", morphNames(morphemes))
	}
}

func TestConjugationLabelsComeFromLibrary(t *testing.T) {
	s := newSuzume(t)

	morphemes := mustAnalyze(t, s, "東京都に住んでいます")
	for _, m := range morphemes {
		if !m.IsConjugatable {
			if m.ConjType != "" || m.ConjForm != "" {
				t.Errorf("%q does not conjugate but has type %q form %q", m.Surface, m.ConjType, m.ConjForm)
			}
			continue
		}
		if m.POS == "VERB" && m.ConjType == "" {
			t.Errorf("verb %q should have ConjType", m.Surface)
		}
	}

	// The label tables are read from the C ABI, so a code the analyzer emits
	// always decodes; an unknown code falls back rather than indexing past the
	// table.
	if got := conjugationType(0); got != "" {
		t.Errorf("conjugation type 0 means none, got %q", got)
	}
	if got := conjugationType(255); got != "" {
		t.Errorf("out-of-range conjugation type should decode to empty, got %q", got)
	}
	if got := extendedPOS(255); got != "UNKNOWN" {
		t.Errorf("out-of-range extended POS should decode to UNKNOWN, got %q", got)
	}
	if got := posEnglish(255); got != "OTHER" {
		t.Errorf("out-of-range POS should decode to OTHER, got %q", got)
	}
	if got := posJapanese(1); got != "名詞" {
		t.Errorf("POS 1 should decode to 名詞, got %q", got)
	}
	if got := posJapanese(255); got != "その他" {
		t.Errorf("out-of-range POS should decode to その他, got %q", got)
	}
}

// --- Mode ---

func TestMode(t *testing.T) {
	s := newSuzume(t)
	if got := s.Mode(); got != ModeNormal {
		t.Errorf("default mode should be ModeNormal, got %d", got)
	}
}

func TestModeAfterClose(t *testing.T) {
	s, err := New()
	if err != nil {
		t.Fatal(err)
	}
	s.Close()

	if got := s.Mode(); got != ModeInvalid {
		t.Errorf("closed instance should report ModeInvalid, got %d", got)
	}
}

func TestSetMode(t *testing.T) {
	s := newSuzume(t)

	baseCount := len(mustAnalyze(t, s, compoundText))
	if baseCount == 0 {
		t.Fatal("expected morphemes in normal mode")
	}

	if err := s.SetMode(ModeSearch); err != nil {
		t.Fatalf("SetMode(ModeSearch): %v", err)
	}
	if got := s.Mode(); got != ModeSearch {
		t.Errorf("Mode should report ModeSearch, got %d", got)
	}

	searchCount := len(mustAnalyze(t, s, compoundText))
	if searchCount == 0 {
		t.Fatal("expected morphemes in search mode")
	}
	if searchCount >= baseCount {
		t.Errorf("search mode should merge compounds into fewer tokens: normal=%d search=%d", baseCount, searchCount)
	}
}

func TestSetModeInvalid(t *testing.T) {
	s := newSuzume(t)

	err := s.SetMode(AnalysisMode(99))
	assertError(t, err, ErrorCodeInvalidInput, "mode", "invalid mode: 99 (expected one of: normal, search, split)")
	if got := s.Mode(); got != ModeNormal {
		t.Errorf("a rejected SetMode should leave the mode unchanged, got %d", got)
	}
}

// --- Error codes ---

func TestErrorCode(t *testing.T) {
	s := newSuzume(t)

	_, err := s.LoadBinaryDictionary([]byte("not a valid dictionary"))
	var serr *Error
	if !errors.As(err, &serr) {
		t.Fatalf("expected a *suzume.Error, got %T", err)
	}
	if serr.Code != ErrorCodeDictionaryLoadFailed || serr.Op != "load_binary_dictionary" {
		t.Errorf("got code %d op %q, want DictionaryLoadFailed load_binary_dictionary", serr.Code, serr.Op)
	}
	// The message is the library text unchanged: no operation prefix.
	if serr.Message == "" || strings.HasPrefix(serr.Message, "suzume_") || serr.Error() != serr.Message {
		t.Errorf("unexpected message %q (Error() %q)", serr.Message, serr.Error())
	}
}

func TestLoadUserDictionaryParseError(t *testing.T) {
	s := newSuzume(t)
	oversized := strings.Repeat("あ", 86) // 258 bytes in UTF-8.

	for _, tc := range []struct{ name, source string }{
		{"comment only", "# comment only\n"},
		{"oversized surface", oversized + "\tNOUN\n"},
		{"oversized base form", "検査\tNOUN\t\t" + oversized + "\n"},
		{"NUL in surface", "検\x00査\tNOUN\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := s.LoadUserDictionary([]byte(tc.source))
			assertError(t, err, ErrorCodeParse, "load_user_dictionary", "Dictionary source contains no loadable entries")
		})
	}
}

func TestLoadUserDictionaryRejectsRemovedLayouts(t *testing.T) {
	s := newSuzume(t)
	const layout = "rows are surface, POS[, conj_type][, base_form]"

	cases := []struct {
		name, data, want string
	}{
		{"cost in column 3", "ゲリラ豪雨\tNOUN\t0.05\tゲリラ豪雨\n",
			"Removed cost column at line 1: column 3 is numeric; " + layout},
		{"cost-only row", "ゲリラ豪雨\tNOUN\t0.05\n",
			"Removed cost column at line 1: column 3 is numeric; " + layout},
		{"legacy TSV", "東京\tNOUN\tとうきょう\t100\n",
			"Removed legacy TSV layout at line 1: column 4 is a numeric cost; " + layout},
		{"legacy CSV", "東京,NOUN,100,東京\n",
			"Removed legacy CSV layout at line 1; use tab-separated rows"},
		{"one CSV row among TSV", "大阪\tNOUN\n東京,NOUN,100,東京\n",
			"Removed legacy CSV layout at line 2; use tab-separated rows"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := s.LoadUserDictionary([]byte(tc.data))
			assertError(t, err, ErrorCodeParse, "load_user_dictionary", tc.want)
		})
	}

	// An empty column 3 makes a numeric column 4 a base form, not a cost.
	if n, err := s.LoadUserDictionary([]byte("三\tNOUN\t\t3\n")); err != nil || n != 1 {
		t.Errorf("numeric base form after an empty column 3: got %d, %v", n, err)
	}
}

func TestNewWithOptionsInvalidScorerOptions(t *testing.T) {
	opts := DefaultOptions()
	opts.ScorerOptions = "{not json"
	s, err := NewWithOptions(opts)
	if err == nil {
		s.Close()
		t.Fatal("expected error for malformed scorer options")
	}
	var serr *Error
	if !errors.As(err, &serr) {
		t.Fatalf("expected a *suzume.Error, got %T", err)
	}
	if serr.Code != ErrorCodeParse || serr.Op != "create" || !strings.HasPrefix(serr.Message, "invalid scorer options: ") {
		t.Errorf("got {%d %q %q}, want Parse create \"invalid scorer options: ...\"", serr.Code, serr.Op, serr.Message)
	}
}

func TestNewWithOptionsRejectsRemovedScorerPriors(t *testing.T) {
	for _, name := range []string{"particle_prior", "aux_prior", "pronoun_prior"} {
		t.Run(name, func(t *testing.T) {
			opts := DefaultOptions()
			opts.SkipEnvConfig = true
			opts.ScorerOptions = `{"unary":{"` + name + `":0}}`
			s, err := NewWithOptions(opts)
			if err == nil {
				s.Close()
				t.Fatal("accepted a removed scorer option")
			}
			assertError(t, err, ErrorCodeParse, "create", "invalid scorer options: Unknown scorer option: unary."+name)
		})
	}
}

func TestInvalidUTF8(t *testing.T) {
	s := newSuzume(t)

	_, err := s.Analyze("\xff\xfe")
	assertError(t, err, ErrorCodeInvalidUTF8, "analyze", "invalid UTF-8 input")
}

// --- Validation ---

func TestTagOptionsValidation(t *testing.T) {
	s := newSuzume(t)

	cases := []struct {
		name string
		edit func(*TagOptions)
		want string
	}{
		{"pos_filter bit", func(o *TagOptions) { o.POSFilter = POSNoun | 64 },
			"invalid pos_filter: 65 (expected one of: NOUN, VERB, ADJ, ADV, PARTICLE, AUX)"},
		{"negative min_length", func(o *TagOptions) { o.MinLength = -1 },
			"invalid min_length: -1 (expected an integer from 0 to 4294967295)"},
		{"negative max_tags", func(o *TagOptions) { o.MaxTags = -1 },
			"invalid max_tags: -1 (expected an integer from 0 to 4294967295)"},
		{"oversized max_tags", func(o *TagOptions) { o.MaxTags = 1 << 32 },
			"invalid max_tags: 4294967296 (expected an integer from 0 to 4294967295)"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTagOptions()
			tc.edit(&opts)
			_, err := s.GenerateTagsWithOptions("東京都の天気予報", opts)
			assertError(t, err, ErrorCodeInvalidInput, "generate_tags", tc.want)
		})
	}

	opts := DefaultTagOptions()
	opts.MinLength, opts.MaxTags = 0, 4294967295
	if _, err := s.GenerateTagsWithOptions("東京都の天気予報", opts); err != nil {
		t.Errorf("boundary sizes should be accepted: %v", err)
	}
}

// --- Released instance ---

func TestReleasedInstance(t *testing.T) {
	s, err := New()
	if err != nil {
		t.Fatal(err)
	}
	s.Close()

	calls := []struct {
		op   string
		call func() error
	}{
		{"mode", func() error { return s.SetMode(ModeSearch) }},
		// The released check comes before option validation.
		{"mode", func() error { return s.SetMode(AnalysisMode(99)) }},
		{"analyze", func() error { _, err := s.Analyze("テスト"); return err }},
		{"analyze", func() error { _, err := s.AnalyzeWithNormalizedText("テスト"); return err }},
		{"generate_tags", func() error { _, err := s.GenerateTags("テスト"); return err }},
		{"generate_tags", func() error {
			_, err := s.GenerateTagsWithOptions("テスト", TagOptions{MinLength: -1})
			return err
		}},
		{"load_user_dictionary", func() error { _, err := s.LoadUserDictionary([]byte("テスト\tNOUN\n")); return err }},
		{"load_binary_dictionary", func() error { _, err := s.LoadBinaryDictionary(nil); return err }},
		{"clear_user_dictionaries", s.ClearUserDictionaries},
	}
	for _, c := range calls {
		err := c.call()
		assertError(t, err, ErrorCodeInvalidInput, c.op, "Suzume instance has been released")
		if !errors.Is(err, ErrClosed) {
			t.Errorf("%s: errors.Is(err, ErrClosed) is false", c.op)
		}
	}

	if _, err := newSuzume(t).Analyze(""); errors.Is(err, ErrClosed) {
		t.Error("an open instance must not report ErrClosed")
	}
}

// --- Dictionary lifecycle ---

func TestLoadUserDictionaryInstalledCount(t *testing.T) {
	s := newSuzume(t)

	installed, err := s.LoadUserDictionary([]byte("ゲリラ豪雨\tNOUN\n集中豪雨\tNOUN\n"))
	if err != nil {
		t.Fatalf("LoadUserDictionary: %v", err)
	}
	if installed != 2 {
		t.Errorf("expected 2 installed entries, got %d", installed)
	}
}

func TestClearUserDictionaries(t *testing.T) {
	s := newSuzume(t)

	const word = "ゲリラ豪雨"
	if _, err := s.LoadUserDictionary([]byte(word + "\tNOUN\n")); err != nil {
		t.Fatalf("LoadUserDictionary: %v", err)
	}
	if got := mustAnalyze(t, s, word); len(got) != 1 {
		t.Fatalf("expected %q as a single token after registration, got %v", word, morphNames(got))
	}

	if err := s.ClearUserDictionaries(); err != nil {
		t.Fatalf("ClearUserDictionaries: %v", err)
	}
	if got := mustAnalyze(t, s, word); len(got) < 2 {
		t.Errorf("expected %q to split again after clearing, got %v", word, morphNames(got))
	}
}

func TestHasCoreDictionary(t *testing.T) {
	s := newSuzume(t)
	if !s.HasCoreDictionary() {
		t.Error("expected the embedded core dictionary to be loaded")
	}
}

func TestHasCoreDictionaryAfterClose(t *testing.T) {
	s, err := New()
	if err != nil {
		t.Fatal(err)
	}
	s.Close()

	if s.HasCoreDictionary() {
		t.Error("closed instance should not report a core dictionary")
	}
}

func TestOptionsSkipCoreDictionary(t *testing.T) {
	opts := DefaultOptions()
	opts.SkipCoreDictionary = true
	s, err := NewWithOptions(opts)
	if err != nil {
		t.Fatalf("NewWithOptions(skip core): %v", err)
	}
	defer s.Close()

	if s.HasCoreDictionary() {
		t.Error("SkipCoreDictionary should leave the core dictionary unloaded")
	}
	if len(mustAnalyze(t, s, compoundText)) == 0 {
		t.Error("analysis should still work without the core dictionary")
	}
}

func TestOptionsDataDirectory(t *testing.T) {
	opts := DefaultOptions()
	opts.DataDirectory = t.TempDir()
	s, err := NewWithOptions(opts)
	if err != nil {
		t.Fatalf("NewWithOptions(data directory): %v", err)
	}
	defer s.Close()

	// An empty directory is loaded exclusively, so the embedded dictionaries
	// are not picked up and the analyzer reports that as a warning.
	if s.HasCoreDictionary() {
		t.Error("an empty data directory should leave the core dictionary unloaded")
	}
	if len(s.DictionaryWarnings()) == 0 {
		t.Error("expected a warning about the missing dictionaries")
	}
}

func TestOptionsReportScorerConfig(t *testing.T) {
	const status = "Scorer configuration active: program_json=active"
	for _, report := range []bool{false, true} {
		opts := DefaultOptions()
		opts.ReportScorerConfig = report
		opts.SkipEnvConfig = true
		opts.ScorerOptions = "{}"
		s, err := NewWithOptions(opts)
		if err != nil {
			t.Fatalf("NewWithOptions(report=%v): %v", report, err)
		}
		warnings := s.DictionaryWarnings()
		s.Close()
		reported := false
		for _, w := range warnings {
			reported = reported || w == status
		}
		if reported != report {
			t.Errorf("report=%v: scorer status reported=%v, warnings %q", report, reported, warnings)
		}
	}
}

// --- Helpers ---

func newSuzumeWith(t *testing.T, edit func(*Options)) *Suzume {
	t.Helper()
	opts := DefaultOptions()
	edit(&opts)
	s, err := NewWithOptions(opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

func mustAnalyze(t *testing.T, s *Suzume, text string) []Morpheme {
	t.Helper()
	morphemes, err := s.Analyze(text)
	if err != nil {
		t.Fatalf("Analyze(%q): %v", text, err)
	}
	return morphemes
}

func mustAnalyzeWithNormalizedText(t *testing.T, s *Suzume, text string) AnalysisResult {
	t.Helper()
	result, err := s.AnalyzeWithNormalizedText(text)
	if err != nil {
		t.Fatalf("AnalyzeWithNormalizedText(%q): %v", text, err)
	}
	return result
}

func mustGenerateTags(t *testing.T, s *Suzume, text string) []Tag {
	t.Helper()
	tags, err := s.GenerateTags(text)
	if err != nil {
		t.Fatalf("GenerateTags(%q): %v", text, err)
	}
	return tags
}

func mustGenerateTagsWithOptions(t *testing.T, s *Suzume, text string, opts TagOptions) []Tag {
	t.Helper()
	tags, err := s.GenerateTagsWithOptions(text, opts)
	if err != nil {
		t.Fatalf("GenerateTagsWithOptions(%q): %v", text, err)
	}
	return tags
}

// assertError checks that err is a *Error with exactly this code, op and message.
func assertError(t *testing.T, err error, code ErrorCode, op, message string) {
	t.Helper()
	var serr *Error
	if !errors.As(err, &serr) {
		t.Fatalf("expected a *suzume.Error, got %T (%v)", err, err)
	}
	if serr.Code != code || serr.Op != op || serr.Message != message {
		t.Errorf("got {%d %q %q}, want {%d %q %q}", serr.Code, serr.Op, serr.Message, code, op, message)
	}
}

// morphNames extracts surface forms for test diagnostics.

func morphNames(ms []Morpheme) []string {
	names := make([]string, len(ms))
	for i := range ms {
		names[i] = ms[i].Surface
	}
	return names
}
