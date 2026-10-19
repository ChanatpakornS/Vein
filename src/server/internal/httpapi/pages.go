package httpapi

import (
	"encoding/base64"
	"encoding/json"
	"strconv"

	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
)

// pageLimit is how many items a page of a paged list holds unless ?limit=
// asks for fewer or more, up to maxPageLimit (AC-72, AC-73).
const (
	pageLimit    = 50
	maxPageLimit = 100
)

// pageOf reads a paged list's ?limit=, pageLimit when absent, and ?after=,
// a cursor that pageCursor made with n parts, returning its parts, or nil
// when absent for the first page. A limit outside 1 to maxPageLimit, or
// any other cursor, is errBadRequest: a cursor is opaque to the client.
func (c *call) pageOf(n int) (int, []string, error) {
	q := c.r.URL.Query()
	limit := pageLimit
	if s := q.Get("limit"); s != "" {
		var err error
		if limit, err = strconv.Atoi(s); err != nil || limit < 1 || limit > maxPageLimit {
			return 0, nil, errBadRequest
		}
	}
	s := q.Get("after")
	if s == "" {
		return limit, nil, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return 0, nil, errBadRequest
	}
	var key []string
	if err := json.Unmarshal(raw, &key); err != nil || len(key) != n {
		return 0, nil, errBadRequest
	}
	return limit, key, nil
}

// pageCursor returns key, where the last item of a page sorts, as the
// cursor ?after= takes to read the page after it: the values themselves,
// so the next page starts where this one ended, whatever happens to that
// item in between.
func pageCursor(key ...string) string {
	raw, _ := json.Marshal(key) // a []string always marshals
	return base64.RawURLEncoding.EncodeToString(raw)
}

// unitsAllowing returns the units where the caller's grants allow p: the
// units a paged list of what lives in units filters by in SQL, so a page
// reads only what the caller may see.
func (c *call) unitsAllowing(p rbac.Permission) ([]string, error) {
	tree, err := c.loadTree()
	if err != nil {
		return nil, err
	}
	var out []string
	for _, u := range tree.Units() {
		ok, err := c.grants.Allows(tree, p, u.ID)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, u.ID)
		}
	}
	return out, nil
}
