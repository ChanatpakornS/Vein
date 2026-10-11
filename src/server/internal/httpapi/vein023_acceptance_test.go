package httpapi_test

// QA acceptance tests for VEIN-023 (AC-06, AC-50, AC-58), black-box through
// the exported server over real HTTP.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/httpapi"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// rbacOrg is an organisation Hospital → {Surgery → Ward, Medicine}, served
// by srv.
type rbacOrg struct {
	t                       *testing.T
	pool                    *db.AppPool
	srv                     string
	org                     org.Org
	surgery, ward, medicine org.Unit
	track                   track.Track
	host                    string
	n                       *int
}

func newRBACOrg(t *testing.T, pool *db.AppPool, srv string) rbacOrg {
	t.Helper()
	q := newQAOrg(t, pool) // root → "Ward" (unused) with a Nursing track
	o := rbacOrg{t: t, pool: pool, srv: srv, org: q.org, track: q.track, host: q.host, n: new(int)}
	testdb.InOrg(t, pool, o.org.ID, func(tx pgx.Tx) error {
		ctx := context.Background()
		var err error
		if o.surgery, err = org.AddUnit(ctx, tx, o.org.RootUnitID, "Surgery"); err != nil {
			return err
		}
		if o.ward, err = org.AddUnit(ctx, tx, o.surgery.ID, "Ward 5A"); err != nil {
			return err
		}
		o.medicine, err = org.AddUnit(ctx, tx, o.org.RootUnitID, "Medicine")
		return err
	})
	return o
}

// person commits a person at home in unit home.
func (o rbacOrg) person(name, home string) people.Person {
	o.t.Helper()
	*o.n++
	var p people.Person
	testdb.InOrg(o.t, o.pool, o.org.ID, func(tx pgx.Tx) error {
		var err error
		p, err = people.Create(context.Background(), tx, people.NewPerson{
			StaffID: fmt.Sprintf("Z%04d", *o.n), Name: name, TrackID: o.track.ID, RankID: o.track.Ranks[0].ID, HomeUnitID: home,
		})
		return err
	})
	return p
}

// role commits a custom role with perms and returns its ID.
func (o rbacOrg) role(name string, perms ...rbac.Permission) string {
	o.t.Helper()
	var r rbac.Role
	testdb.InOrg(o.t, o.pool, o.org.ID, func(tx pgx.Tx) error {
		var err error
		r, err = rbac.CreateRole(context.Background(), tx, name, perms)
		return err
	})
	return r.Ref.CustomID
}

// assign commits an assignment of ref to p at unit.
func (o rbacOrg) assign(personID, unit string, ref rbac.RoleRef) rbac.Assignment {
	o.t.Helper()
	var a rbac.Assignment
	testdb.InOrg(o.t, o.pool, o.org.ID, func(tx pgx.Tx) error {
		var err error
		a, err = rbac.Assign(context.Background(), tx, personID, unit, ref)
		return err
	})
	return a
}

// signIn signs p in over HTTP with a fresh code, sets a password, and
// returns the session token.
func (o rbacOrg) signIn(p people.Person) string {
	o.t.Helper()
	var code string
	testdb.InOrg(o.t, o.pool, o.org.ID, func(tx pgx.Tx) error {
		var err error
		code, _, err = auth.Invite(context.Background(), tx, qaHasher, p.ID, time.Now())
		return err
	})
	resp, body := qaDo(o.t, o.srv, http.MethodPost, o.host, "/api/v1/session/code", `{"staffId":"`+p.StaffID+`","code":"`+code+`"}`, "")
	if resp.StatusCode != http.StatusOK {
		o.t.Fatalf("code sign-in of %s = %d %s", p.StaffID, resp.StatusCode, body)
	}
	tok := qaToken(o.t, resp)
	if resp, body := qaDo(o.t, o.srv, http.MethodPut, o.host, "/api/v1/session/password", `{"password":"correct horse 1"}`, tok); resp.StatusCode != http.StatusOK {
		o.t.Fatalf("set password of %s = %d %s", p.StaffID, resp.StatusCode, body)
	}
	return tok
}

// with signs in a new person holding ref at unit and returns the token.
func (o rbacOrg) with(name, unit string, ref rbac.RoleRef) (people.Person, string) {
	o.t.Helper()
	p := o.person(name, o.ward.ID)
	o.assign(p.ID, unit, ref)
	return p, o.signIn(p)
}

// do sends a request with token at this organisation's host.
func (o rbacOrg) do(method, path, body, token string) (*http.Response, string) {
	o.t.Helper()
	return qaDo(o.t, o.srv, method, o.host, path, body, token)
}

// auditCount returns the number of the organisation's audit events.
func (o rbacOrg) auditCount() int {
	o.t.Helper()
	var n int
	testdb.InOrg(o.t, o.pool, o.org.ID, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), "SELECT count(*) FROM audit_events").Scan(&n)
	})
	return n
}

func assignJSON(personID, unitID, roleField, roleValue string) string {
	return fmt.Sprintf(`{"personId":%q,"unitId":%q,"role":{%q:%q}}`, personID, unitID, roleField, roleValue)
}

func newRBACServer(t *testing.T) (*db.AppPool, string) {
	t.Helper()
	pool := testdb.New(t)
	srv := httptest.NewServer(httpapi.NewServer(httpapi.Deps{Pool: pool, BaseDomain: qaBaseDomain, Hasher: qaHasher}))
	t.Cleanup(srv.Close)
	return pool, srv.URL
}

// AC-06: role, assignment and invite changes are authorised at their unit
// and refused when they would give more than the caller holds there.
func TestAC06RoleChangesAreCheckedForEscalationAtTheirUnit(t *testing.T) {
	pool, url := newRBACServer(t)
	a := newRBACOrg(t, pool, url)
	_, admin := a.with("Admin", a.org.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin})
	wardAdminRole := a.role("Ward admin", rbac.ManageRoles, rbac.ManagePeople, rbac.ViewRoster, rbac.Trade)
	_, wardAdmin := a.with("Wanda", a.surgery.ID, rbac.RoleRef{CustomID: wardAdminRole})
	viewer := a.role("Viewer", rbac.ViewRoster)
	rosterer := a.role("Rosterer", rbac.ManageRoster)

	t.Run("AC-06/a holder of roles.manage at the root cannot bundle a permission they lack into a new role", func(t *testing.T) {
		limited := a.role("Role keeper", rbac.ManageRoles, rbac.ViewRoster)
		_, keeper := a.with("Kim", a.org.RootUnitID, rbac.RoleRef{CustomID: limited})
		before := a.auditCount()
		resp, body := a.do(http.MethodPost, "/api/v1/roles", `{"name":"Big","permissions":["roster.view","roster.manage"]}`, keeper)
		qaWant(t, resp, body, http.StatusForbidden, "forbidden")
		resp, body = a.do(http.MethodPost, "/api/v1/roles", `{"name":"Org-wide","permissions":["org.manage"]}`, keeper)
		qaWant(t, resp, body, http.StatusForbidden, "forbidden")
		if n := a.auditCount(); n != before {
			t.Errorf("audit events %d → %d after refused role creations", before, n)
		}
		if resp, body := a.do(http.MethodPost, "/api/v1/roles", `{"name":"Small","permissions":["roster.view"]}`, keeper); resp.StatusCode != http.StatusCreated {
			t.Errorf("a role of only held permissions = %d %s, want 201", resp.StatusCode, body)
		}
	})

	t.Run("AC-06/a ward admin assigns only inside their unit's subtree", func(t *testing.T) {
		tara := a.person("Tara", a.ward.ID)
		for _, u := range []struct{ name, id string }{{"the root", a.org.RootUnitID}, {"the sibling Medicine", a.medicine.ID}} {
			resp, body := a.do(http.MethodPost, "/api/v1/role-assignments", assignJSON(tara.ID, u.id, "builtin", "staff"), wardAdmin)
			if resp.StatusCode != http.StatusForbidden || !strings.Contains(body, `"forbidden"`) {
				t.Errorf("assign Staff at %s = %d %s, want 403 forbidden", u.name, resp.StatusCode, body)
			}
		}
		for _, u := range []struct{ name, id string }{{"Surgery", a.surgery.ID}, {"Ward 5A below it", a.ward.ID}} {
			resp, body := a.do(http.MethodPost, "/api/v1/role-assignments", assignJSON(tara.ID, u.id, "builtin", "staff"), wardAdmin)
			if resp.StatusCode != http.StatusCreated {
				t.Errorf("assign Staff at %s = %d %s, want 201", u.name, resp.StatusCode, body)
			}
		}
	})

	t.Run("AC-06/a ward admin gives a custom role only if they hold all its permissions", func(t *testing.T) {
		tara := a.person("Tara", a.ward.ID)
		resp, body := a.do(http.MethodPost, "/api/v1/role-assignments", assignJSON(tara.ID, a.ward.ID, "customId", rosterer), wardAdmin)
		qaWant(t, resp, body, http.StatusForbidden, "forbidden")
		if resp, body := a.do(http.MethodPost, "/api/v1/role-assignments", assignJSON(tara.ID, a.ward.ID, "customId", viewer), wardAdmin); resp.StatusCode != http.StatusCreated {
			t.Errorf("assign Viewer = %d %s, want 201", resp.StatusCode, body)
		}
	})

	t.Run("AC-06/no one raises their own role", func(t *testing.T) {
		wanda, tok := a.with("Wendy", a.surgery.ID, rbac.RoleRef{CustomID: wardAdminRole})
		for _, r := range []string{"org_admin", "roster_manager", "approver", "rule_override"} {
			resp, body := a.do(http.MethodPost, "/api/v1/role-assignments", assignJSON(wanda.ID, a.surgery.ID, "builtin", r), tok)
			if resp.StatusCode != http.StatusForbidden {
				t.Errorf("self-assign %s at Surgery = %d %s, want 403", r, resp.StatusCode, body)
			}
		}
	})

	t.Run("AC-06/a ward admin cannot remove an assignment outside their subtree", func(t *testing.T) {
		mo := a.person("Mo", a.medicine.ID)
		as := a.assign(mo.ID, a.medicine.ID, rbac.RoleRef{Builtin: rbac.Staff})
		before := a.auditCount()
		resp, body := a.do(http.MethodDelete, "/api/v1/role-assignments/"+as.ID, "", wardAdmin)
		qaWant(t, resp, body, http.StatusForbidden, "forbidden")
		if n := a.auditCount(); n != before {
			t.Errorf("audit events %d → %d after a refused removal", before, n)
		}
		if resp, body := a.do(http.MethodDelete, "/api/v1/role-assignments/"+as.ID, "", admin); resp.StatusCode != http.StatusNoContent {
			t.Errorf("Org Admin removal = %d %s, want 204 (the refusal must have left it in place)", resp.StatusCode, body)
		}
	})

	t.Run("AC-06/a ward admin cannot remove a custom role they could not give", func(t *testing.T) {
		tara := a.person("Tara", a.ward.ID)
		as := a.assign(tara.ID, a.ward.ID, rbac.RoleRef{CustomID: rosterer})
		resp, body := a.do(http.MethodDelete, "/api/v1/role-assignments/"+as.ID, "", wardAdmin)
		qaWant(t, resp, body, http.StatusForbidden, "forbidden")
	})

	t.Run("AC-06/a role given at Surgery applies to Ward 5A but not to Medicine", func(t *testing.T) {
		_, tok := a.with("Pat", a.surgery.ID, rbac.RoleRef{Builtin: rbac.OrgAdmin})
		below, beside := a.person("Below", a.ward.ID), a.person("Beside", a.medicine.ID)
		if resp, body := a.do(http.MethodPost, "/api/v1/people/"+below.ID+"/invite", `{}`, tok); resp.StatusCode != http.StatusCreated {
			t.Errorf("invite in Ward 5A = %d %s, want 201", resp.StatusCode, body)
		}
		resp, body := a.do(http.MethodPost, "/api/v1/people/"+beside.ID+"/invite", `{}`, tok)
		qaWant(t, resp, body, http.StatusForbidden, "forbidden")
	})

	t.Run("AC-06/role list shows the built-in roles and the organisation's custom roles", func(t *testing.T) {
		resp, body := a.do(http.MethodGet, "/api/v1/roles", "", admin)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("list roles = %d %s", resp.StatusCode, body)
		}
		for _, want := range []string{`"builtin":"staff"`, `"builtin":"approver"`, `"builtin":"rule_override"`, `"builtin":"roster_manager"`, `"builtin":"org_admin"`, viewer} {
			if !strings.Contains(body, want) {
				t.Errorf("role list %s lacks %s", body, want)
			}
		}
	})
}

// AC-58: another organisation's data reads exactly as missing, even to a
// caller who would be refused on their own organisation's data.
func TestAC58RoleEndpointsKeepOrganisationsApart(t *testing.T) {
	pool, url := newRBACServer(t)
	a, b := newRBACOrg(t, pool, url), newRBACOrg(t, pool, url)
	_, admin := a.with("Admin", a.org.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin})
	_, staff := a.with("Sam", a.ward.ID, rbac.RoleRef{Builtin: rbac.Staff})
	mine := a.person("Mia", a.ward.ID)
	_, bAdminTok := b.with("Bea", b.org.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin})
	olga := b.person("Olga", b.ward.ID)
	olgaAssignment := b.assign(olga.ID, b.ward.ID, rbac.RoleRef{Builtin: rbac.Staff})
	bRole := b.role("B secret role", rbac.ViewRoster)
	const missing = "6f1c2a52-6a0e-4c47-9d1a-0b5f7f2b1e01"

	t.Run("AC-58/another organisation's custom role cannot be assigned and answers as a missing one", func(t *testing.T) {
		before := a.auditCount()
		ro, bo := a.do(http.MethodPost, "/api/v1/role-assignments", assignJSON(mine.ID, a.ward.ID, "customId", bRole), admin)
		rm, bm := a.do(http.MethodPost, "/api/v1/role-assignments", assignJSON(mine.ID, a.ward.ID, "customId", missing), admin)
		if ro.StatusCode != rm.StatusCode || bo != bm || ro.StatusCode < 400 {
			t.Errorf("other organisation's role = %d %s, missing role = %d %s; want the same refusal", ro.StatusCode, bo, rm.StatusCode, bm)
		}
		if n := a.auditCount(); n != before {
			t.Errorf("audit events %d → %d", before, n)
		}
	})

	t.Run("AC-58/the role list never shows another organisation's custom roles", func(t *testing.T) {
		resp, body := a.do(http.MethodGet, "/api/v1/roles", "", admin)
		if resp.StatusCode != http.StatusOK || strings.Contains(body, bRole) || strings.Contains(body, "B secret role") {
			t.Errorf("list roles = %d %s, want 200 without organisation B's role %s", resp.StatusCode, body, bRole)
		}
	})

	t.Run("AC-58/a caller without the permission gets 404, not 403, for another organisation's target", func(t *testing.T) {
		resp, body := a.do(http.MethodPost, "/api/v1/people/"+olga.ID+"/invite", `{}`, staff)
		qaWant(t, resp, body, http.StatusNotFound, "not_found")
		resp, body = a.do(http.MethodDelete, "/api/v1/role-assignments/"+olgaAssignment.ID, "", staff)
		qaWant(t, resp, body, http.StatusNotFound, "not_found")
		resp, body = a.do(http.MethodPost, "/api/v1/role-assignments", assignJSON(olga.ID, b.ward.ID, "builtin", "staff"), staff)
		qaWant(t, resp, body, http.StatusNotFound, "not_found")
	})

	t.Run("AC-58/a missing permission on the caller's own organisation is 403", func(t *testing.T) {
		resp, body := a.do(http.MethodPost, "/api/v1/people/"+mine.ID+"/invite", `{}`, staff)
		qaWant(t, resp, body, http.StatusForbidden, "forbidden")
		resp, body = a.do(http.MethodPost, "/api/v1/role-assignments", assignJSON(mine.ID, a.ward.ID, "builtin", "staff"), staff)
		qaWant(t, resp, body, http.StatusForbidden, "forbidden")
	})

	t.Run("AC-58/an admin's session does not reach another organisation's host", func(t *testing.T) {
		for _, c := range []struct{ method, path, body string }{
			{http.MethodGet, "/api/v1/roles", ""},
			{http.MethodPost, "/api/v1/roles", `{"name":"Hijack","permissions":["roster.view"]}`},
			{http.MethodPost, "/api/v1/role-assignments", assignJSON(olga.ID, b.org.RootUnitID, "builtin", "org_admin")},
			{http.MethodDelete, "/api/v1/role-assignments/" + olgaAssignment.ID, ""},
			{http.MethodPost, "/api/v1/people/" + olga.ID + "/invite", `{}`},
		} {
			resp, body := b.do(c.method, c.path, c.body, admin)
			if resp.StatusCode != http.StatusUnauthorized {
				t.Errorf("%s %s at B's host with A's session = %d %s, want 401", c.method, c.path, resp.StatusCode, body)
			}
		}
	})

	t.Run("AC-58/organisation A's refused attempts change nothing in organisation B", func(t *testing.T) {
		before := b.auditCount()
		a.do(http.MethodDelete, "/api/v1/role-assignments/"+olgaAssignment.ID, "", admin)
		a.do(http.MethodPost, "/api/v1/people/"+olga.ID+"/invite", `{}`, admin)
		a.do(http.MethodPost, "/api/v1/role-assignments", assignJSON(olga.ID, b.org.RootUnitID, "builtin", "org_admin"), admin)
		if n := b.auditCount(); n != before {
			t.Errorf("organisation B's audit events %d → %d", before, n)
		}
		// B's admin still removes Olga's assignment, so A's attempt left it.
		if resp, body := b.do(http.MethodDelete, "/api/v1/role-assignments/"+olgaAssignment.ID, "", bAdminTok); resp.StatusCode != http.StatusNoContent {
			t.Errorf("B's own removal = %d %s, want 204", resp.StatusCode, body)
		}
	})
}

// AC-58: every permitted route in the contract answers 403 to a caller who
// holds every permission but the route's one, at the target's unit, and to
// a caller with no role, on a target that exists in their organisation.
func TestAC58EveryPermittedRouteRefusesAMissingPermissionWith403(t *testing.T) {
	raw, err := os.ReadFile("openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Paths map[string]map[string]struct {
			Access     string `json:"x-vein-access"`
			Permission string `json:"x-vein-permission"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	pool, url := newRBACServer(t)
	a := newRBACOrg(t, pool, url)
	_, nobody := a.with("Nobody", a.ward.ID, rbac.RoleRef{Builtin: rbac.Staff})
	// Staff holds no management permission; a person with no assignment at
	// all is checked too.
	none := a.person("None", a.ward.ID)
	noneTok := a.signIn(none)
	allBut := map[string]string{}
	allButRole := func(perm string) string {
		if tok, ok := allBut[perm]; ok {
			return tok
		}
		var perms []rbac.Permission
		for _, p := range rbac.Permissions {
			if string(p) != perm {
				perms = append(perms, p)
			}
		}
		id := a.role("All but "+perm, perms...)
		_, tok := a.with("Allbut "+perm, a.org.RootUnitID, rbac.RoleRef{CustomID: id})
		allBut[perm] = tok
		return tok
	}

	var keys []string
	for path, ops := range doc.Paths {
		for method := range ops {
			keys = append(keys, strings.ToUpper(method)+" "+path)
		}
	}
	sort.Strings(keys)
	checked := 0
	for _, k := range keys {
		method, path, _ := strings.Cut(k, " ")
		op := doc.Paths[path][strings.ToLower(method)]
		if op.Access != "permitted" {
			continue
		}
		checked++
		t.Run("AC-58/"+k+" answers 403 without "+op.Permission, func(t *testing.T) {
			target := a.person("Target", a.ward.ID)
			full, body := "/api/v1"+path, ""
			switch k {
			case "GET /roles":
			case "POST /roles":
				body = `{"name":"Probe ` + target.StaffID + `","permissions":["roster.view"]}`
			case "POST /role-assignments":
				body = assignJSON(target.ID, a.ward.ID, "builtin", "staff")
			case "DELETE /role-assignments/{id}":
				as := a.assign(target.ID, a.ward.ID, rbac.RoleRef{Builtin: rbac.Staff})
				full = strings.ReplaceAll(full, "{id}", as.ID)
			case "POST /people/{id}/invite":
				full, body = strings.ReplaceAll(full, "{id}", target.ID), `{}`
			case "POST /units":
				body = `{"parentId":"` + a.ward.ID + `","name":"Probe ` + target.StaffID + `"}`
			case "PATCH /units/{id}":
				full, body = strings.ReplaceAll(full, "{id}", a.ward.ID), `{"name":"Probe `+target.StaffID+`"}`
			case "POST /tracks":
				body = `{"name":"Probe ` + target.StaffID + `","ranks":["R1"]}`
			case "GET /people", "GET /role-assignments", "GET /settings", "DELETE /settings/line", "GET /setup":
			case "PUT /setup/steps/{step}":
				full, body = strings.ReplaceAll(full, "{step}", "tree"), `{"done":true}`
			case "PUT /settings":
				body = `{"tradeCutoffHours":12,"defaultLanguage":"en"}`
			case "PUT /settings/line":
				body = `{"loginChannelId":"1234567890","loginChannelSecret":"0123456789abcdef0123456789abcdef","messagingAccessToken":"abcdefghijklmnopqrstuvwxyz"}`
			case "POST /people/{id}/memberships":
				full, body = strings.ReplaceAll(full, "{id}", target.ID), `{"unitId":"`+a.medicine.ID+`"}`
			case "DELETE /people/{id}/memberships/{unitId}":
				a.member(target.ID, a.medicine.ID)
				full = strings.NewReplacer("{id}", target.ID, "{unitId}", a.medicine.ID).Replace(full)
			case "GET /people/{id}/data", "POST /people/{id}/erase":
				full = strings.ReplaceAll(full, "{id}", target.ID)
			case "PUT /people/{id}/active":
				full, body = strings.ReplaceAll(full, "{id}", target.ID), `{"active":false}`
			case "POST /people/import":
				body = `{"file":""}`
			case "POST /shift-types", "PUT /shift-types/{id}":
				body = `{"code":"P` + target.StaffID + `","label":"Probe","start":"07:00","lengthMinutes":480,"colour":"#ffd700","trackId":"` + a.track.ID + `"}`
				if method == http.MethodPut {
					full = strings.ReplaceAll(full, "{id}", a.shiftType())
				}
			case "POST /units/{id}/rosters/{month}/shifts":
				full = strings.NewReplacer("{id}", a.ward.ID, "{month}", nextMonth(t)).Replace(full)
				body = `{"date":"` + nextMonth(t) + `-01","shiftTypeId":"` + a.shiftType() + `","holderId":"` + target.ID + `"}`
			case "PUT /shifts/{id}":
				full = strings.ReplaceAll(full, "{id}", a.shift(target))
				body = `{"date":"` + nextMonth(t) + `-02","shiftTypeId":"` + a.shiftType() + `","holderId":"` + target.ID + `"}`
			case "DELETE /shifts/{id}":
				full = strings.ReplaceAll(full, "{id}", a.shift(target))
			case "POST /units/{id}/rosters/{month}/import":
				full = strings.NewReplacer("{id}", a.ward.ID, "{month}", nextMonth(t)).Replace(full)
				body = `{"file":"","apply":false,"revision":0}`
			case "GET /units/{id}/rosters/{month}/template", "GET /units/{id}/rosters/{month}/export":
				full = strings.NewReplacer("{id}", a.ward.ID, "{month}", nextMonth(t)).Replace(full)
			case "POST /rosters/{id}/publish":
				full, body = strings.ReplaceAll(full, "{id}", a.draft()), `{"revision":1}`
			case "GET /rules":
				full += "?trackId=" + a.track.ID + "&unitId=" + a.ward.ID
			case "PUT /rules/{trackId}/defaults":
				full, body = strings.ReplaceAll(full, "{trackId}", a.track.ID), `{"defaults":"medicine"}`
			case "PUT /rules/{trackId}/{unitId}/{rule}", "DELETE /rules/{trackId}/{unitId}/{rule}":
				full = strings.NewReplacer("{trackId}", a.track.ID, "{unitId}", a.ward.ID, "{rule}", "rest").Replace(full)
				if method == http.MethodPut {
					body = `{"severity":"block","limit":600}`
				}
			case "GET /approvals", "GET /audit-events":
			case "GET /listings/{id}/decision":
				full = strings.ReplaceAll(full, "{id}", a.listing(target))
			case "POST /listings/{id}/approve", "POST /listings/{id}/reject":
				full, body = strings.ReplaceAll(full, "{id}", a.listing(target)), `{"requestId":"`+target.ID+`"}`
			case "POST /units/{id}/vacancies":
				full = strings.ReplaceAll(full, "{id}", a.ward.ID)
				body = `{"date":"` + nextMonth(t) + `-01","shiftTypeId":"` + a.shiftType() + `"}`
			case "GET /shifts/{id}/candidates":
				full = strings.ReplaceAll(full, "{id}", a.shift(target))
			case "POST /shifts/{id}/reassign":
				full, body = strings.ReplaceAll(full, "{id}", a.shift(target)), `{"personId":"`+target.ID+`","reason":"probe"}`
			default:
				t.Fatalf("no existing target known for %s: add one to this test", k)
			}
			for _, c := range []struct{ who, tok string }{
				{"Staff", nobody}, {"no role", noneTok}, {"every permission but " + op.Permission, allButRole(op.Permission)},
			} {
				resp, rb := a.do(method, full, body, c.tok)
				if resp.StatusCode != http.StatusForbidden || !strings.Contains(rb, `"code":"forbidden"`) {
					t.Errorf("%s by %s = %d %s, want 403 forbidden", k, c.who, resp.StatusCode, rb)
				}
			}
		})
	}
	if want := []string{"GET /roles", "POST /roles", "POST /role-assignments", "DELETE /role-assignments/{id}", "POST /people/{id}/invite"}; !slices.ContainsFunc(keys, func(s string) bool { return s == want[0] }) || checked < len(want) {
		t.Errorf("checked %d permitted routes of %v, want at least %v", checked, keys, want)
	}
}
