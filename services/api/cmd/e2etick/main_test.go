package main

import (
	"context"
	"errors"
	"testing"

	"github.com/chaosnicky/menuly/services/api/internal/platform/config"
)

// The clock is moved only on the throwaway database of the browser journeys.
func TestRefusesAnythingButTheJourneysDatabase(t *testing.T) {
	t.Parallel()
	const journeys, at = "postgres://u@localhost/menuly_e2e_1", "2026-01-01T10:00:00Z"
	for name, c := range map[string]struct {
		env, url, now string
		refused       bool // else another error: the time cannot be read
	}{
		"production":       {config.EnvProduction, journeys, at, true},
		"local":            {config.EnvLocal, journeys, at, true},
		"another database": {config.EnvTest, "postgres://u@localhost/menuly", at, true},
		// pgx lets a parameter of the URL name the database instead of its path.
		"another database by dbname":   {config.EnvTest, journeys + "?dbname=menuly", at, true},
		"another database by database": {config.EnvTest, journeys + "?database=menuly", at, true},
		"no time":                      {config.EnvTest, journeys, "", false},
		"not a time":                   {config.EnvTest, journeys, "tomorrow", false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			err := run(context.Background(), config.Config{Env: c.env, DatabaseURL: c.url}, []string{c.now})
			if err == nil || errors.Is(err, errRefused) != c.refused {
				t.Fatalf("run: %v, want refused %t", err, c.refused)
			}
		})
	}
}
