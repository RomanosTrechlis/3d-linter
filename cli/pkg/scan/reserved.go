package scan

// IsReserved reports whether text, compared case-sensitively as written, is a
// hard reserved word of lang (a Language value): a word that can never be an
// identifier. Contextual words (record, type, var) and builtins (error, list)
// are not reserved.
func IsReserved(lang, text string) bool {
	return false // stub: #31 implements
}
