package identity

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
)

// user.invited and user.invitation_accepted accept either scope in the
// registry, so the call sites go through RecordInvitationEvent, which makes
// the scope explicit: a restaurant user's event needs a restaurant, an
// internal user's must not carry one. Both misuses fail before anything is
// written, so no transaction is needed.
func TestRecordInvitationEventRefusesAMisplacedScope(t *testing.T) {
	ev := audit.Event{Name: "user.invited", TargetType: "user", TargetID: uuid.New()}
	withRestaurant := ev
	withRestaurant.RestaurantID = uuid.New()
	for name, c := range map[string]struct {
		kind string
		e    audit.Event
	}{
		"restaurant user without a restaurant": {"restaurant", ev},
		"internal user with a restaurant":      {"internal", withRestaurant},
		"unknown kind":                         {"system", ev},
	} {
		if err := RecordInvitationEvent(context.Background(), nil, c.kind, c.e); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
