package suzume

/*
#include "suzume/suzume_c.h"
*/
import "C"

// Numeric codes returned by the C ABI are decoded into the public string labels
// here, so the analyzer library carries no per-morpheme formatting. The core
// owns the label text and exports it through the ABI, so the tables below are
// read from the loaded library once at startup instead of being restated in Go,
// where a second copy would drift from the analyzer without anything noticing.

// labelTableSize covers every value a uint8 code can take, which lets a lookup
// index the table directly.
const labelTableSize = 256

var (
	// posEnglishLabels maps a suzume_pos_t code to its English label.
	posEnglishLabels = readLabels(func(code uint8) *C.char {
		return C.suzume_pos_label(C.suzume_pos_t(code))
	})

	// posJapaneseLabels maps a suzume_pos_t code to its Japanese label.
	posJapaneseLabels = readLabels(func(code uint8) *C.char {
		return C.suzume_pos_label_ja(C.suzume_pos_t(code))
	})

	// extendedPOSLabels maps a suzume_extended_pos_t code to its stable code string.
	extendedPOSLabels = readLabels(func(code uint8) *C.char {
		return C.suzume_extended_pos_label(C.suzume_extended_pos_t(code))
	})

	// conjugationTypeLabels maps a suzume_conjugation_type_t code to its Japanese
	// label. Code 0 means "none" and decodes to the empty string.
	conjugationTypeLabels = readLabels(func(code uint8) *C.char {
		return C.suzume_conjugation_type_label(C.suzume_conjugation_type_t(code))
	})

	// conjugationFormLabels maps a suzume_conjugation_form_t code to its Japanese label.
	conjugationFormLabels = readLabels(func(code uint8) *C.char {
		return C.suzume_conjugation_form_label(C.suzume_conjugation_form_t(code))
	})
)

// readLabels materializes one C label table into Go strings. The label
// functions are total, so every code, known or not, has an entry.
func readLabels(label func(code uint8) *C.char) [labelTableSize]string {
	var table [labelTableSize]string
	for code := range table {
		table[code] = C.GoString(label(uint8(code)))
	}
	return table
}

// posEnglish decodes a numeric POS code to its English label.
func posEnglish(code uint8) string { return posEnglishLabels[code] }

// posJapanese decodes a numeric POS code to its Japanese label.
func posJapanese(code uint8) string { return posJapaneseLabels[code] }

// extendedPOS decodes a numeric ExtendedPOS code to its stable string code.
func extendedPOS(code uint8) string { return extendedPOSLabels[code] }

// conjugationType decodes a numeric conjugation-type code to its Japanese label,
// which is empty for "none" and for an unknown code.
func conjugationType(code uint8) string { return conjugationTypeLabels[code] }

// conjugationForm decodes a numeric conjugation-form code to its Japanese label,
// which is empty for an unknown code.
func conjugationForm(code uint8) string { return conjugationFormLabels[code] }
