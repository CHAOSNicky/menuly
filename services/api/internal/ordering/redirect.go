package ordering

import (
	"errors"
	"net/http"
	"regexp"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/chaosnicky/menuly/services/api/internal/httpx"
	"github.com/chaosnicky/menuly/services/api/internal/ordering/store"
)

var codePattern = regexp.MustCompile(`^[a-z2-7]{12}$`)

// Redirect is GET /q/{code} on the main site: the printed code of a table goes
// to the restaurant's address of the day. An unknown or removed code is 404.
type Redirect struct {
	Public  *pgxpool.Pool // app_public
	Service *Service
}

func (h *Redirect) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	code := chi.URLParam(r, "code")
	if !codePattern.MatchString(code) {
		httpx.WriteStatus(w, r, http.StatusNotFound, "not_found")
		return
	}
	slug, err := store.New(h.Public).SlugOfTableCode(r.Context(), code)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.WriteStatus(w, r, http.StatusNotFound, "not_found")
		return
	}
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	//nolint:gosec // G710: the slug passes the database's slug check and the code passes codePattern; the host ends in our domain.
	http.Redirect(w, r, h.Service.menuOrigin(slug)+"/t/"+code, http.StatusFound)
}
