package suzume

/*
#cgo CFLAGS: -I${SRCDIR}/csuzume/include -DSUZUME_STATIC
#cgo LDFLAGS: -L${SRCDIR}/csuzume/build/lib -lsuzume -lstdc++ -lm
#cgo darwin LDFLAGS: -framework CoreFoundation
#include "suzume/suzume_c.h"
#include <stdlib.h>
*/
import "C"
import (
	"fmt"
	"math"
	"runtime"
	"unsafe"
)

// init refuses to run against a library built from a different revision of the
// C ABI. A layout change is invisible at link time, since the symbols still
// resolve, and the binding would then read every result struct at the wrong
// offsets.
func init() {
	header := uint32(C.SUZUME_ABI_VERSION)
	if library := uint32(C.suzume_abi_version()); library != header {
		panic(fmt.Sprintf(
			"suzume: C ABI mismatch: headers describe revision %d, libsuzume.a provides revision %d; run 'make lib' to rebuild",
			header, library))
	}
}

// ErrorCode is a stable failure code reported by the Suzume C API.
type ErrorCode uint8

// Error codes carried by *Error.
const (
	ErrorCodeSuccess              ErrorCode = C.SUZUME_ERROR_SUCCESS
	ErrorCodeInvalidUTF8          ErrorCode = C.SUZUME_ERROR_INVALID_UTF8
	ErrorCodeDictionaryLoadFailed ErrorCode = C.SUZUME_ERROR_DICTIONARY_LOAD_FAILED
	ErrorCodeFileNotFound         ErrorCode = C.SUZUME_ERROR_FILE_NOT_FOUND
	ErrorCodeParse                ErrorCode = C.SUZUME_ERROR_PARSE
	ErrorCodeOutOfMemory          ErrorCode = C.SUZUME_ERROR_OUT_OF_MEMORY
	ErrorCodeInvalidInput         ErrorCode = C.SUZUME_ERROR_INVALID_INPUT
	ErrorCodeInternal             ErrorCode = C.SUZUME_ERROR_INTERNAL

	// ErrorCodeUnknown stands in for a code the library reported that this
	// binding does not know.
	ErrorCodeUnknown ErrorCode = 255
)

// Error is every failure this package reports. Use errors.As to reach Code
// when the failure needs to be handled by kind rather than by message.
type Error struct {
	// Code is the stable error code for this failure.
	Code ErrorCode

	// Op is the operation that failed: one of "create", "analyze",
	// "generate_tags", "load_user_dictionary", "load_binary_dictionary",
	// "clear_user_dictionaries" or "mode".
	Op string

	// Message is the library diagnostic, unchanged, or "<Op> failed" when the
	// library gave none.
	Message string

	released bool
}

// Error implements the error interface and returns Message.
func (e *Error) Error() string { return e.Message }

// Is reports whether e is a use of a released instance when target is
// ErrClosed.
func (e *Error) Is(target error) bool {
	return target == ErrClosed && e.released
}

// releasedMessage is the text every binding reports for a released instance.
const releasedMessage = "Suzume instance has been released"

// ErrClosed matches, through errors.Is, the error any method reports when
// called after Close.
var ErrClosed error = &Error{Code: ErrorCodeInvalidInput, Message: releasedMessage, released: true}

func releasedError(op string) *Error {
	return &Error{Code: ErrorCodeInvalidInput, Op: op, Message: releasedMessage, released: true}
}

func invalidInput(op, message string) *Error {
	return &Error{Code: ErrorCodeInvalidInput, Op: op, Message: message}
}

// lastError builds an Error from the diagnostic the C API left behind. Call it
// only from a goroutine pinned to the OS thread that made the failing call.
func lastError(op string) *Error {
	code := ErrorCode(C.suzume_last_error_code())
	message := C.GoString(C.suzume_last_error())
	switch {
	case code == ErrorCodeSuccess:
		// A failed call that left no code is an internal failure; its text, if
		// any, belongs to an earlier call.
		code, message = ErrorCodeInternal, ""
	case code > ErrorCodeInternal:
		code = ErrorCodeUnknown
	}
	if message == "" {
		message = op + " failed"
	}
	return &Error{Code: code, Op: op, Message: message}
}

// pinned runs a C entry point that reports failure through the C API
// diagnostic. The goroutine is pinned for the call because that diagnostic is
// thread-local, and an unpinned goroutine can be rescheduled onto a different
// OS thread between making the call and reading the failure.
func pinned(op string, call func() bool) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if call() {
		return nil
	}
	return lastError(op)
}

// newHandle wraps a C constructor, reading a failure back from the thread that
// produced it.
func newHandle(create func() C.suzume_t) (*Suzume, error) {
	var h C.suzume_t
	if err := pinned("create", func() bool {
		h = create()
		return h != nil
	}); err != nil {
		return nil, err
	}
	s := &Suzume{handle: h}
	runtime.SetFinalizer(s, (*Suzume).Close)
	return s, nil
}

// cBool converts a Go bool to the C uint8 convention (1 = true, 0 = false).
func cBool(b bool) C.uint8_t {
	if b {
		return 1
	}
	return 0
}

// emptyText backs the pointer handed to the C API for empty input, which
// rejects a NULL text even when the length is zero.
var emptyText [1]C.char

// cText exposes a Go string to the C API as a pointer/length pair without
// copying it. The analyzer only reads the bytes for the duration of the call,
// which is what the cgo rules require of Go memory passed to C. Callers must
// keep the string alive across the call.
func cText(text string) (*C.char, C.size_t) {
	if text == "" {
		return &emptyText[0], 0
	}
	return (*C.char)(unsafe.Pointer(unsafe.StringData(text))), C.size_t(len(text))
}

// cBytes exposes data to the C API like cText. Empty data passes NULL with a
// zero size, which the loaders report as an empty source.
func cBytes(data []byte) (unsafe.Pointer, C.size_t) {
	if len(data) == 0 {
		return nil, 0
	}
	return unsafe.Pointer(&data[0]), C.size_t(len(data))
}

// validateMode rejects a mode outside the SUZUME_MODE_* values.
func validateMode(op string, mode AnalysisMode) error {
	switch mode {
	case ModeNormal, ModeSearch, ModeSplit:
		return nil
	}
	return invalidInput(op, fmt.Sprintf("invalid mode: %d (expected one of: normal, search, split)", mode))
}

// validateSize rejects a size option outside the range every binding accepts.
func validateSize(op, name string, value int) error {
	if value < 0 || uint64(value) > math.MaxUint32 {
		return invalidInput(op, fmt.Sprintf("invalid %s: %d (expected an integer from 0 to %d)", name, value, uint64(math.MaxUint32)))
	}
	return nil
}

// allTagPOS is the union of the POS-filter bits.
const allTagPOS = POSNoun | POSVerb | POSAdjective | POSAdverb | POSParticle | POSAuxiliary

// validateTagPOS rejects a POS filter carrying a bit outside the six.
func validateTagPOS(op string, filter TagPOS) error {
	if filter&^allTagPOS != 0 {
		return invalidInput(op, fmt.Sprintf("invalid pos_filter: %d (expected one of: NOUN, VERB, ADJ, ADV, PARTICLE, AUX)", filter))
	}
	return nil
}

// Suzume is a Japanese tokenizer instance. An instance is not safe for
// concurrent use; use one per goroutine or serialize calls.
type Suzume struct {
	handle C.suzume_t
}

// New creates a new Suzume instance with default options.
func New() (*Suzume, error) {
	return NewWithOptions(DefaultOptions())
}

// NewWithOptions creates a new Suzume instance with the given options.
//
// Prefer starting from DefaultOptions, since the zero value of Options does
// not match the library defaults.
func NewWithOptions(opts Options) (*Suzume, error) {
	if err := validateMode("create", opts.Mode); err != nil {
		return nil, err
	}

	var copts C.suzume_options_t
	// Initialize defaults, then override every field from opts so the Go struct
	// is the single source of truth for the caller.
	C.suzume_init_options(&copts)
	copts.preserve_vu = cBool(opts.PreserveVu)
	copts.preserve_case = cBool(opts.PreserveCase)
	copts.preserve_symbols = cBool(opts.PreserveSymbols)
	copts.mode = C.suzume_mode_t(opts.Mode)
	copts.lemmatize = cBool(opts.Lemmatize)
	copts.merge_compounds = cBool(opts.MergeCompounds)
	copts.skip_bundled_user_dictionary = cBool(opts.SkipBundledUserDictionary)
	copts.skip_core_dictionary = cBool(opts.SkipCoreDictionary)
	copts.report_scorer_config = cBool(opts.ReportScorerConfig)
	copts.skip_env_config = cBool(opts.SkipEnvConfig)

	// The C API borrows both strings for the duration of the create call only,
	// and reads NULL as "unset".
	if opts.ScorerOptions != "" {
		cjson := C.CString(opts.ScorerOptions)
		defer C.free(unsafe.Pointer(cjson))
		copts.scorer_options_json = cjson
	}
	dataDir := opts.DataDirectory
	if dataDir == "" {
		dataDir = defaultDataDirectory()
	}
	if dataDir != "" {
		cdir := C.CString(dataDir)
		defer C.free(unsafe.Pointer(cdir))
		copts.data_directory = cdir
	}

	return newHandle(func() C.suzume_t {
		return C.suzume_create_with_options(&copts)
	})
}

// Close destroys the Suzume instance and frees resources.
// Safe to call multiple times.
func (s *Suzume) Close() {
	if s.handle != nil {
		C.suzume_destroy(s.handle)
		s.handle = nil
		runtime.SetFinalizer(s, nil)
	}
}

// Mode returns the analysis mode currently in effect, or ModeInvalid for a
// closed instance.
func (s *Suzume) Mode() AnalysisMode {
	if s.handle == nil {
		return ModeInvalid
	}
	return AnalysisMode(C.suzume_mode(s.handle))
}

// SetMode changes the analysis mode of an existing instance without reloading
// its dictionaries.
func (s *Suzume) SetMode(mode AnalysisMode) error {
	if s.handle == nil {
		return releasedError("mode")
	}
	if err := validateMode("mode", mode); err != nil {
		return err
	}
	return pinned("mode", func() bool {
		return C.suzume_set_mode(s.handle, C.suzume_mode_t(mode)) != 0
	})
}

// Analyze tokenizes the given Japanese text.
func (s *Suzume) Analyze(text string) ([]Morpheme, error) {
	result, err := s.AnalyzeWithNormalizedText(text)
	return result.Morphemes, err
}

// AnalyzeWithNormalizedText tokenizes text and also returns
// the normalized text that Morpheme.Start and Morpheme.End index into.
func (s *Suzume) AnalyzeWithNormalizedText(text string) (AnalysisResult, error) {
	var out AnalysisResult
	if s.handle == nil {
		return out, releasedError("analyze")
	}

	var result *C.suzume_result_t
	err := pinned("analyze", func() bool {
		ctext, csize := cText(text)
		result = C.suzume_analyze_n(s.handle, ctext, csize)
		runtime.KeepAlive(text)
		return result != nil
	})
	if err != nil {
		return out, err
	}
	defer C.suzume_result_free(result)

	if result.normalized_text != nil {
		out.NormalizedText = C.GoStringN(result.normalized_text, C.int(result.normalized_text_size))
	}

	count := int(result.count)
	if count == 0 {
		return out, nil
	}

	out.Morphemes = make([]Morpheme, count)
	cMorphemes := unsafe.Slice(result.morphemes, count)

	for i := range cMorphemes {
		cm := &cMorphemes[i]
		pos := uint8(cm.pos)
		flags := uint8(cm.flags)
		m := Morpheme{
			Surface:          C.GoStringN(cm.surface, C.int(cm.surface_size)),
			POS:              posEnglish(pos),
			BaseForm:         C.GoStringN(cm.base_form, C.int(cm.base_form_size)),
			POSJa:            posJapanese(pos),
			ExtendedPOS:      extendedPOS(uint8(cm.extended_pos)),
			Start:            int(cm.start),
			End:              int(cm.end),
			IsUserDict:       flags&uint8(C.SUZUME_MORPHEME_USER_DICT) != 0,
			IsFormalNoun:     flags&uint8(C.SUZUME_MORPHEME_FORMAL_NOUN) != 0,
			IsLowInfo:        flags&uint8(C.SUZUME_MORPHEME_LOW_INFO) != 0,
			IsUnknown:        flags&uint8(C.SUZUME_MORPHEME_UNKNOWN) != 0,
			IsFromDictionary: flags&uint8(C.SUZUME_MORPHEME_FROM_DICTIONARY) != 0,
			IsConjugatable:   flags&uint8(C.SUZUME_MORPHEME_CONJUGATABLE) != 0,
			Score:            float32(cm.score),
		}
		// The analyzer flags every morpheme whose conjugation fields carry
		// meaning, which covers auxiliaries as well as verbs and adjectives;
		// the remaining parts of speech leave those fields empty.
		if m.IsConjugatable {
			m.ConjType = conjugationType(uint8(cm.conjugation_type))
			m.ConjForm = conjugationForm(uint8(cm.conjugation_form))
		}
		out.Morphemes[i] = m
	}

	return out, nil
}

// GenerateTags extracts keyword tags from the given Japanese text with the
// library default options.
func (s *Suzume) GenerateTags(text string) ([]Tag, error) {
	if s.handle == nil {
		return nil, releasedError("generate_tags")
	}
	return s.generateTags(text, nil)
}

// GenerateTagsWithOptions extracts keyword tags with the given options.
func (s *Suzume) GenerateTagsWithOptions(text string, opts TagOptions) ([]Tag, error) {
	const op = "generate_tags"
	if s.handle == nil {
		return nil, releasedError(op)
	}
	if err := validateTagPOS(op, opts.POSFilter); err != nil {
		return nil, err
	}
	if err := validateSize(op, "min_length", opts.MinLength); err != nil {
		return nil, err
	}
	if err := validateSize(op, "max_tags", opts.MaxTags); err != nil {
		return nil, err
	}

	var copts C.suzume_tag_options_t
	// Seed the C defaults so a field this binding does not expose yet keeps its
	// documented value, then override everything opts covers.
	C.suzume_init_tag_options(&copts)
	copts.pos_filter = C.suzume_tag_pos_t(opts.POSFilter)
	copts.exclude_basic = cBool(opts.ExcludeBasic)
	copts.use_base_form = cBool(opts.UseBaseForm)
	copts.min_length = C.size_t(opts.MinLength)
	copts.max_tags = C.size_t(opts.MaxTags)
	copts.exclude_particles = cBool(opts.ExcludeParticles)
	copts.exclude_auxiliaries = cBool(opts.ExcludeAuxiliaries)
	copts.exclude_formal_nouns = cBool(opts.ExcludeFormalNouns)
	copts.exclude_low_info = cBool(opts.ExcludeLowInfo)
	copts.remove_duplicates = cBool(opts.RemoveDuplicates)

	return s.generateTags(text, &copts)
}

// generateTags runs tag generation on an open instance; nil options select the
// library defaults.
func (s *Suzume) generateTags(text string, copts *C.suzume_tag_options_t) ([]Tag, error) {
	var result *C.suzume_tags_t
	err := pinned("generate_tags", func() bool {
		ctext, csize := cText(text)
		result = C.suzume_generate_tags_with_options_n(s.handle, ctext, csize, copts)
		runtime.KeepAlive(text)
		return result != nil
	})
	if err != nil {
		return nil, err
	}
	defer C.suzume_tags_free(result)

	return convertTags(result), nil
}

// LoadUserDictionary loads user dictionary entries from memory and reports how
// many were installed. Each row has a surface form, POS, optional conjugation
// type, and optional base form, separated by tabs. After conjugation expansion,
// each surface and base form can use up to 255 UTF-8 bytes. Surfaces must be
// free of NUL bytes.
// Loads accumulate until ClearUserDictionaries is called. A failed load
// leaves earlier ones installed.
func (s *Suzume) LoadUserDictionary(data []byte) (int, error) {
	const op = "load_user_dictionary"
	if s.handle == nil {
		return 0, releasedError(op)
	}

	var installed C.size_t
	err := pinned(op, func() bool {
		cdata, csize := cBytes(data)
		installed = C.suzume_load_user_dictionary(s.handle, (*C.char)(cdata), csize)
		runtime.KeepAlive(data)
		// Both loaders report a source with no entries as a failure, so a zero
		// count always comes with a diagnostic.
		return installed > 0
	})
	if err != nil {
		return 0, err
	}
	return int(installed), nil
}

// LoadBinaryDictionary loads a binary .dic format dictionary from memory and
// reports how many entries were installed. Loads accumulate, and a failed load
// leaves the existing dictionaries intact.
func (s *Suzume) LoadBinaryDictionary(data []byte) (int, error) {
	const op = "load_binary_dictionary"
	if s.handle == nil {
		return 0, releasedError(op)
	}

	var installed C.size_t
	err := pinned(op, func() bool {
		cdata, csize := cBytes(data)
		installed = C.suzume_load_binary_dictionary(s.handle, (*C.uint8_t)(cdata), csize)
		runtime.KeepAlive(data)
		return installed > 0
	})
	if err != nil {
		return 0, err
	}
	return int(installed), nil
}

// ClearUserDictionaries removes the dictionaries loaded through this instance.
// The bundled user dictionary the analyzer loads on its own stays installed.
func (s *Suzume) ClearUserDictionaries() error {
	const op = "clear_user_dictionaries"
	if s.handle == nil {
		return releasedError(op)
	}
	return pinned(op, func() bool {
		return C.suzume_clear_user_dictionaries(s.handle) != 0
	})
}

// HasCoreDictionary reports whether the instance loaded the binary core
// dictionary. It is false when the dictionary could not be found, which
// degrades segmentation quality rather than failing outright, and for a closed
// instance.
func (s *Suzume) HasCoreDictionary() bool {
	if s.handle == nil {
		return false
	}
	return C.suzume_has_core_dictionary(s.handle) != 0
}

// DictionaryWarnings returns diagnostics from instance creation and subsequent
// dictionary loads. It returns nil when there are none and for a closed instance.
func (s *Suzume) DictionaryWarnings() []string {
	if s.handle == nil {
		return nil
	}
	count := int(C.suzume_dictionary_warning_count(s.handle))
	if count == 0 {
		return nil
	}
	warnings := make([]string, 0, count)
	for i := 0; i < count; i++ {
		w := C.suzume_dictionary_warning(s.handle, C.size_t(i))
		if w == nil {
			continue
		}
		warnings = append(warnings, C.GoString(w))
	}
	return warnings
}

// Version returns the Suzume library version string.
func Version() string {
	return C.GoString(C.suzume_version())
}

// convertTags converts a C suzume_tags_t to a Go []Tag slice.
func convertTags(result *C.suzume_tags_t) []Tag {
	count := int(result.count)
	if count == 0 {
		return nil
	}

	tags := make([]Tag, count)
	cTags := unsafe.Slice(result.tags, count)
	cPOS := unsafe.Slice(result.pos, count)

	for i := 0; i < count; i++ {
		tags[i] = Tag{
			Tag: C.GoString(cTags[i]),
			POS: posEnglish(uint8(cPOS[i])),
		}
	}
	return tags
}
