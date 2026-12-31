package fuzzysearch

import (
	"strings"
)

// Match checks if a line matches the search criteria
// The criteria is split by spaces and all words must be found in the line
func Match(line string, criteria string) bool {
	return matches(line, strings.Fields(strings.ToLower(criteria)))
}

func matches(line string, words []string) bool {
	lineLower := strings.ToLower(line)
	// Check if all words are present in the line
	for _, word := range words {
		if !strings.Contains(lineLower, word) {
			return false
		}
	}

	return true
}

// Filter filters a slice of strings based on the search criteria
func Filter(lines []string, criteria string) []string {
	if criteria == "" {
		// Return a copy of all lines
		result := make([]string, len(lines))
		copy(result, lines)
		return result
	}

	words := strings.Fields(strings.ToLower(criteria))
	var filtered []string
	for _, line := range lines {
		if matches(line, words) {
			filtered = append(filtered, line)
		}
	}

	return filtered
}
