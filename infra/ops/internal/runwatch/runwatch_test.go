package runwatch

import (
	"testing"
	"time"
)

func TestAgeMinutes(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	modified := now.Add(-5 * time.Minute)
	cases := []struct {
		name  string
		value string
		want  float64
	}{
		{"started_at", `{"run_id":"r1","phase":"prepared","started_at":"2026-12-11T10:30:00Z"}`, 90},
		{"missing started_at", `{"run_id":"r1"}`, 5},
		{"corrupt", `not json`, 5},
		{"future started_at", `{"started_at":"2026-12-11T13:00:00Z"}`, 5},
	}
	for _, c := range cases {
		if got := AgeMinutes(now, c.value, modified); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}
