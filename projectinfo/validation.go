package projectinfo

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// ParseInfo normalizes and validates the same project fields in both consoles.
func ParseInfo(alias, description string) (Info, bool) {
	alias = strings.TrimSpace(alias)
	description = strings.TrimSpace(strings.ReplaceAll(description, "\r\n", "\n"))
	invalidNote := func(r rune) bool { return r != '\n' && unicode.IsControl(r) }
	valid := utf8.ValidString(alias) && utf8.RuneCountInString(alias) <= 80 && !strings.ContainsFunc(alias, unicode.IsControl) &&
		utf8.ValidString(description) && utf8.RuneCountInString(description) <= 500 && !strings.ContainsFunc(description, invalidNote)
	return Info{Alias: alias, Description: description}, valid
}
