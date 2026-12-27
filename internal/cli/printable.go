// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Stored text is largely written by agents, and a terminal obeys the control
// sequences in it: they can hide or fake lines, or write the clipboard. So it is
// escaped where it is shown. These two keep what a terminal only displays, such
// as the joiners in emoji.

// printableLine returns s for a place that holds one line, such as a table cell.
func printableLine(s string) string {
	return escapeControls(s, false)
}

// printableText returns s with its line breaks and tabs kept. The caller indents
// the later lines, so that they cannot pass for output of its own.
func printableText(s string) string {
	return escapeControls(strings.ReplaceAll(s, "\r\n", "\n"), true)
}

// indented is printableText with the later lines indented.
func indented(s string) string {
	return strings.ReplaceAll(printableText(s), "\n", "\n    ")
}

func escapeControls(s string, multiline bool) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == utf8.RuneError && size == 1:
			// A lone byte such as 0x9b is a control to some terminals.
			fmt.Fprintf(&b, `\x%02x`, s[i])
		case multiline && (r == '\n' || r == '\t'):
			b.WriteRune(r)
		case unicode.IsControl(r), unicode.Is(unicode.Bidi_Control, r), !multiline && (r == '\u2028' || r == '\u2029'):
			b.WriteString(strings.Trim(strconv.QuoteRune(r), "'"))
		default:
			b.WriteRune(r)
		}
		i += size
	}
	return b.String()
}
