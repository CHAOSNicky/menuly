package main

import (
	"context"
	"testing"

	"github.com/chaosnicky/menuly/services/api/internal/platform/config"
)

// The clock is moved only on the throwaway database of the browser journeys.
func TestRefusesAnythingButTheJourneysDatabase(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		env, url, now string
	}{
		"production":       {config.EnvProduction, "postgres://u@localhost/menuly_e2e_1", "2026-01-01T10:00:00Z"},
		"local":            {config.EnvLocal, "postgres://u@localhost/menuly_e2e_1", "2026-01-01T10:00:00Z"},
		"another database": {config.EnvTest, "postgres://u@localhost/menuly", "2026-01-01T10:00:00Z"},
		"no time":          {config.EnvTest, "postgres://u@localhost/menuly_e2e_1", ""},
		"not a time":       {config.EnvTest, "postgres://u@localhost/menuly_e2e_1", "tomorrow"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			err := run(context.Background(), config.Config{Env: c.env, DatabaseURL: c.url}, []string{c.now})
			if err == nil {
				t.Fatal("want a refusal")
			}
		})
	}
}
