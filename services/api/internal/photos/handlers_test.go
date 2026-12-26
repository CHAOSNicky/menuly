package photos_test

import (
	"testing"

	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/photos"
)

// TestMayAdd: every capability of its side, and no one of them alone.
func TestMayAdd(t *testing.T) {
	restaurant := []authz.Capability{authz.PhotosSuppliedUpload, authz.PhotosApprove, authz.PhotosRightsConfirm}
	team := []authz.Capability{authz.RestaurantsPhotosUpload, authz.RestaurantsPhotosRightsRecord}
	for name, c := range map[string]struct {
		kind string
		caps []authz.Capability
		want bool
	}{
		"restaurant with all":                   {"restaurant", restaurant, true},
		"restaurant without upload":             {"restaurant", []authz.Capability{authz.PhotosApprove, authz.PhotosRightsConfirm}, false},
		"restaurant without approval":           {"restaurant", []authz.Capability{authz.PhotosSuppliedUpload, authz.PhotosRightsConfirm}, false},
		"restaurant without rights":             {"restaurant", []authz.Capability{authz.PhotosSuppliedUpload, authz.PhotosApprove}, false},
		"restaurant with the team's":            {"restaurant", team, false},
		"team with both":                        {"internal", team, true},
		"team without the rights record":        {"internal", team[:1], false},
		"team without upload":                   {"internal", team[1:], false},
		"team with the restaurant's":            {"internal", restaurant, false},
		"a Photographer's photography job only": {"internal", []authz.Capability{authz.PhotographyVersionUpload}, false},
	} {
		if got := photos.MayAdd(authz.Principal{Kind: c.kind, Capabilities: c.caps}); got != c.want {
			t.Errorf("%s: %t", name, got)
		}
	}
}
