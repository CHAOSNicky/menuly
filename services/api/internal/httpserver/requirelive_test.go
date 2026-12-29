package httpserver

import (
	"strings"
	"testing"

	"github.com/chaosnicky/menuly/services/api/internal/livemenu"
	"github.com/chaosnicky/menuly/services/api/internal/publishing"
)

// A writer of the menu without a live menu stops the start of the API.
func TestRequireLive(t *testing.T) {
	t.Parallel()
	live := &publishing.Service{}
	if err := requireLive(map[string]livemenu.Hook{"catalog": live, "photos": live}); err != nil {
		t.Errorf("all wired: %v", err)
	}
	err := requireLive(map[string]livemenu.Hook{"catalog": live, "photos": nil})
	if err == nil || !strings.Contains(err.Error(), "photos") {
		t.Errorf("photos without a live menu: %v", err)
	}
}
