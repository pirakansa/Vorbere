package taskrun

import "testing"

func TestSuggestTask(t *testing.T) {
	tests := []struct {
		name  string
		tasks []string
		want  string
	}{
		{"biuld", []string{"build", "test"}, "build"},
		{"buil", []string{"build"}, "build"},
		{"buuild", []string{"build"}, "build"},
		{"buidl", []string{"build"}, "build"},
		{"buill", []string{"build"}, "build"},
		{"BUILD", []string{"build"}, "build"},
		{"préparer", []string{"preparer"}, "preparer"},
		{"lint", []string{"build"}, ""},
		{"bu", []string{"build"}, ""},
		{"buid", []string{"build", "bud"}, ""},
	}
	for _, tc := range tests {
		if got := SuggestTask(tc.name, tc.tasks); got != tc.want {
			t.Errorf("SuggestTask(%q, %v) = %q, want %q", tc.name, tc.tasks, got, tc.want)
		}
	}
}
