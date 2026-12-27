// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package db

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Control characters are escaped on save, for readers that do not escape what
// they show. Output is escaped too, as older rows and direct writes are not
// covered.

// Escape returns s with its invalid bytes, and the runes unsafe picks, written
// as visible escapes. It leaves its own result unchanged.
func Escape(s string, unsafe func(rune) bool) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == utf8.RuneError && size == 1:
			// A lone byte such as 0x9b is a control to some terminals.
			fmt.Fprintf(&b, `\x%02x`, s[i])
		case unsafe(r):
			b.WriteString(strings.Trim(strconv.QuoteRune(r), "'"))
		default:
			b.WriteRune(r)
		}
		i += size
	}
	return b.String()
}

// unsafeToStore picks controls, and the bidi embeddings, overrides and
// isolates. The bidi marks are left, as right-to-left text needs them.
func unsafeToStore(r rune) bool {
	return unicode.IsControl(r) || (r >= '\u202a' && r <= '\u202e') || (r >= '\u2066' && r <= '\u2069')
}

var lineBreaks = regexp.MustCompile(`[\t\n\r\x{2028}\x{2029}]+`)

// storedLine is the form in which a one-line value is saved: trimmed, with line
// breaks and tabs as spaces.
func storedLine(s string) string {
	return Escape(strings.TrimSpace(lineBreaks.ReplaceAllString(s, " ")), unsafeToStore)
}

// storedText is the form in which a multi-line value is saved.
func storedText(s string) string {
	return Escape(strings.ReplaceAll(s, "\r\n", "\n"), func(r rune) bool {
		return r != '\n' && r != '\t' && unsafeToStore(r)
	})
}
