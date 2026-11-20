// Package suzume provides Go bindings for the Suzume Japanese tokenizer.
//
// Suzume is a lightweight Japanese tokenizer that uses feature-based analysis
// with a small dictionary (<400KB), providing POS tags and base forms
// without requiring large dictionary files.
//
// This package requires cgo. Run `make lib` in the go-suzume checkout to build
// the static library and dictionaries from the pinned Suzume C++ source.
//
// Basic usage:
//
//	s, err := suzume.New()
//	if err != nil {
//	    log.Fatal(err)
//	}
//	defer s.Close()
//
//	morphemes, err := s.Analyze("東京都に住んでいます")
//	if err != nil {
//	    log.Fatal(err)
//	}
//	for _, m := range morphemes {
//	    fmt.Printf("%s\t%s\t%s\n", m.Surface, m.POS, m.BaseForm)
//	}
package suzume

/*
#include "suzume/suzume_c.h"
*/
import "C"

// Morpheme represents a single token in an analysis result.
type Morpheme struct {
	// Surface is the token's text in the normalized input.
	Surface string

	// POS is the part of speech in English (e.g. "NOUN", "VERB").
	POS string

	// BaseForm is the base (dictionary) form.
	BaseForm string

	// POSJa is the part of speech in Japanese (e.g. "名詞", "動詞").
	POSJa string

	// ConjType is the conjugation type in Japanese, empty unless
	// IsConjugatable is set. Some conjugatable morphemes carry no type.
	ConjType string

	// ConjForm is the conjugation form in Japanese, empty unless
	// IsConjugatable is set.
	ConjForm string

	// ExtendedPOS is the stable extended POS code (e.g. "VERB_連用").
	ExtendedPOS string

	// Start is the start offset, in code points, into the normalized text,
	// which AnalyzeWithNormalizedText returns alongside the morphemes.
	Start int

	// End is the exclusive end offset, in code points, into the normalized
	// text.
	End int

	// IsUserDict reports whether the morpheme came from a user dictionary.
	IsUserDict bool

	// IsFormalNoun reports whether the morpheme is a formal noun (形式名詞).
	IsFormalNoun bool

	// IsLowInfo reports whether the morpheme is a low information word.
	IsLowInfo bool

	// IsUnknown reports whether the morpheme is an unknown word.
	IsUnknown bool

	// IsFromDictionary reports whether the morpheme came from a dictionary.
	IsFromDictionary bool

	// IsConjugatable reports whether the morpheme conjugates, which is when
	// ConjType and ConjForm carry meaning.
	IsConjugatable bool

	// Score is the morpheme cost assigned by the analyzer; lower is more
	// likely. It is not comparable across inputs.
	Score float32
}

// AnalysisResult pairs the analyzed morphemes with the normalized text their
// Start and End offsets index into.
type AnalysisResult struct {
	// NormalizedText is the text the analyzer produced after normalization.
	NormalizedText string

	// Morphemes are the analyzed morphemes, in surface order.
	Morphemes []Morpheme
}

// Tag represents a generated tag from text analysis.
type Tag struct {
	// Tag is the extracted keyword/tag string.
	Tag string

	// POS is the part of speech in English (e.g. "NOUN", "VERB").
	POS string
}

// AnalysisMode selects how the analyzer segments text.
type AnalysisMode uint8

const (
	// ModeNormal is the default segmentation mode.
	ModeNormal AnalysisMode = C.SUZUME_MODE_NORMAL

	// ModeSearch favors finer segmentation and merges noun compounds,
	// suited for building search indices.
	ModeSearch AnalysisMode = C.SUZUME_MODE_SEARCH

	// ModeSplit produces the finest-grained segmentation.
	ModeSplit AnalysisMode = C.SUZUME_MODE_SPLIT

	// ModeInvalid is reported by Mode for an instance that has been closed.
	// It is not accepted as an input.
	ModeInvalid AnalysisMode = C.SUZUME_MODE_INVALID
)

// Options configures the Suzume analyzer.
//
// The zero value does not match the library defaults: it disables
// base-form correction and case/vu preservation. Start from DefaultOptions and
// override only the fields you need.
type Options struct {
	// PreserveVu preserves ヴ characters (don't normalize to ビ etc.)
	// (default: true).
	PreserveVu bool

	// PreserveCase preserves letter case (don't lowercase ASCII)
	// (default: true).
	PreserveCase bool

	// PreserveSymbols keeps punctuation-like symbol tokens in the output;
	// currency, unit and emoji code points are always emitted with POS "OTHER".
	PreserveSymbols bool

	// Mode selects the segmentation mode (default: ModeNormal).
	Mode AnalysisMode

	// Lemmatize replaces source base forms with corrected ones (default: true).
	// POS and conjugation annotations are computed either way.
	Lemmatize bool

	// MergeCompounds merges consecutive noun compounds into a single token.
	MergeCompounds bool

	// SkipBundledUserDictionary skips the automatic loading of the bundled
	// user dictionary. Dictionaries loaded through LoadUserDictionary are not
	// affected.
	SkipBundledUserDictionary bool

	// SkipCoreDictionary skips the automatic loading of the bundled core
	// dictionary.
	SkipCoreDictionary bool

	// ReportScorerConfig adds the scorer configuration to the diagnostics
	// reported by DictionaryWarnings.
	ReportScorerConfig bool

	// SkipEnvConfig ignores the analyzer's scorer configuration environment
	// variables.
	SkipEnvConfig bool

	// ScorerOptions overrides individual scorer parameters with a UTF-8 JSON
	// document, applied after any environment configuration. Invalid JSON
	// and unknown option keys cause NewWithOptions to return ErrorCodeParse.
	ScorerOptions string

	// DataDirectory loads dictionaries exclusively from this directory instead
	// of the dictionaries this package embeds. When it is empty and
	// SUZUME_DATA_DIR is set, the analyzer searches that variable's directory
	// and reports it in DictionaryWarnings.
	DataDirectory string
}

// DefaultOptions returns Options populated with the library default values.
// Use it as a starting point and override only the fields you need.
func DefaultOptions() Options {
	return Options{
		PreserveVu:   true,
		PreserveCase: true,
		Mode:         ModeNormal,
		Lemmatize:    true,
	}
}

// TagPOS is a bitmask of parts of speech for TagOptions.POSFilter.
type TagPOS uint8

// POS filter bits for TagOptions.POSFilter. POSNoun also admits pronouns.
const (
	POSNoun      TagPOS = C.SUZUME_TAG_POS_NOUN      // Keep nouns
	POSVerb      TagPOS = C.SUZUME_TAG_POS_VERB      // Keep verbs
	POSAdjective TagPOS = C.SUZUME_TAG_POS_ADJECTIVE // Keep adjectives
	POSAdverb    TagPOS = C.SUZUME_TAG_POS_ADVERB    // Keep adverbs
	POSParticle  TagPOS = C.SUZUME_TAG_POS_PARTICLE  // Keep particles
	POSAuxiliary TagPOS = C.SUZUME_TAG_POS_AUXILIARY // Keep auxiliaries
)

// TagOptions configures tag generation behavior.
//
// The zero value disables every exclusion filter, which differs from the
// library defaults. Start from DefaultTagOptions and override individual
// fields to keep the recommended filtering behavior.
type TagOptions struct {
	// POSFilter is a bitmask for POS filtering (0 = all filterable POS).
	// Use the POSNoun, POSVerb, POSAdjective, POSAdverb, POSParticle, and
	// POSAuxiliary constants. A POS named here is kept even when its
	// exclusion flag is set.
	POSFilter TagPOS

	// ExcludeBasic excludes basic words whose base form is hiragana-only.
	ExcludeBasic bool

	// UseBaseForm uses the base form instead of the surface for tags
	// (default: true).
	UseBaseForm bool

	// MinLength is the minimum tag length in characters (default: 2), from 0
	// to 4294967295.
	MinLength int

	// MaxTags is the maximum number of tags to return (0 = unlimited), from 0
	// to 4294967295.
	MaxTags int

	// ExcludeParticles excludes particles (助詞) unless POSFilter names them
	// (default: true).
	ExcludeParticles bool

	// ExcludeAuxiliaries excludes auxiliaries (助動詞) unless POSFilter names
	// them (default: true).
	ExcludeAuxiliaries bool

	// ExcludeFormalNouns excludes formal nouns (形式名詞) (default: true).
	ExcludeFormalNouns bool

	// ExcludeLowInfo excludes low information words (default: true).
	ExcludeLowInfo bool

	// RemoveDuplicates removes duplicate tags (default: true).
	RemoveDuplicates bool
}

// DefaultTagOptions returns TagOptions populated with the library default
// values. Use it as a starting point and override only the fields you need.
func DefaultTagOptions() TagOptions {
	return TagOptions{
		UseBaseForm:        true,
		MinLength:          2,
		ExcludeParticles:   true,
		ExcludeAuxiliaries: true,
		ExcludeFormalNouns: true,
		ExcludeLowInfo:     true,
		RemoveDuplicates:   true,
	}
}
