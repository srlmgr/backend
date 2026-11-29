package models

import "testing"

func TestIsResultEntryExcluded(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		entry *ResultEntry
		want  bool
	}{
		{name: "nil", entry: nil, want: false},
		{name: "normal", entry: &ResultEntry{State: "normal"}, want: false},
		{name: "dq", entry: &ResultEntry{State: ResultEntryStateDQ}, want: true},
		{name: "ignore", entry: &ResultEntry{State: ResultEntryStateIgnore}, want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := IsResultEntryExcluded(tt.entry); got != tt.want {
				t.Fatalf("unexpected excluded result: got %t want %t", got, tt.want)
			}
		})
	}
}
