package ordering_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/chaosnicky/menuly/services/api/internal/identity"
)

// One address sends at most 60 orders, calls and answers a minute; reading is
// free. The other tests switch the limit off.
func TestAddressLimit(t *testing.T) {
	f := newFloor(t)
	bucket := identity.NewBucket(identity.PublicRequestRate, identity.PublicRequestBurst)
	at := time.Now()
	bucket.Now = func() time.Time { return at } // nothing refills meanwhile
	f.restart(bucket)
	key := newKey()
	for i := range 60 {
		rec := f.diner("alpha", key, http.MethodPost, "/api/public/table-phones/me/call-staff", nil)
		if rec.Code == http.StatusTooManyRequests {
			t.Fatalf("request %d throttled", i+1)
		}
	}
	expect(t, "the 61st", f.diner("alpha", key, http.MethodPost, "/api/public/table-phones/me/call-staff", nil),
		http.StatusTooManyRequests, "throttled")
	expect(t, "reading", f.diner("alpha", "", http.MethodGet, "/api/public/tables/"+f.code, nil), http.StatusOK, "")
}
