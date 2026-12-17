// Package hostword is the first-word check of the app's guard tests. The public-safety release screen reads a private
// host suffix when a message ends in a full stop and the next string starts with one of the words below, because a
// binary joins one string to the next. The guards keep every text they cover clear of those words.
package hostword

import "strings"

// IsPrivateHostWord reports whether word is one of the words the release screen reads as a private host suffix: local,
// internal, lan, or intranet.
func IsPrivateHostWord(word string) bool {
	switch word {
	case "local", "internal", "lan", "intranet":
		return true
	}
	return false
}

// LeadingWord returns the ASCII letters that text begins with, in lower case. Leading spaces are skipped.
func LeadingWord(text string) string {
	text = strings.TrimLeft(text, " ")
	end := 0
	for end < len(text) && (text[end] >= 'a' && text[end] <= 'z' || text[end] >= 'A' && text[end] <= 'Z') {
		end++
	}
	return strings.ToLower(text[:end])
}
