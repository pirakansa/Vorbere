package taskrun

import (
	"slices"
	"strings"
)

// SuggestTask offers a correction only if a single task is a close match.
func SuggestTask(name string, knownTasks []string) string {
	var suggestion string
	for _, task := range knownTasks {
		if task == "" || !isTaskTypo(name, task) {
			continue
		}
		if suggestion != "" {
			return ""
		}
		suggestion = task
	}
	return suggestion
}

// isTaskTypo matches a case difference or one edit, including adjacent swaps.
func isTaskTypo(name, candidate string) bool {
	if strings.EqualFold(name, candidate) {
		return true
	}
	left, right := []rune(name), []rune(candidate)
	if len(left) > len(right) {
		left, right = right, left
	}
	if len(right)-len(left) > 1 {
		return false
	}
	for i, character := range left {
		if character == right[i] {
			continue
		}
		if len(left) < len(right) {
			return slices.Equal(left[i:], right[i+1:])
		}
		if slices.Equal(left[i+1:], right[i+1:]) {
			return true
		}
		return i+1 < len(left) && left[i] == right[i+1] &&
			left[i+1] == right[i] && slices.Equal(left[i+2:], right[i+2:])
	}
	return len(left) != len(right)
}
