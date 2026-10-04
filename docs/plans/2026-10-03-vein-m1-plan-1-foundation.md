# Vein M1 Plan 1 — Foundation: Tenancy, Org Tree, Tracks, People and Eligibility Implementation Plan

> **For agentic workers:** implement this plan through the delivery workflow in `.claude/skills/implement/SKILL.md` (the `implement` skill in Claude Code). Each task below becomes one `VEIN-NNN` ticket in `docs/ticket/`. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A tested Go server module with:
- PostgreSQL tenant isolation;
- the org unit tree with trading boundaries;
- tracks and ranks;
- people with memberships;
- the structural eligibility engine, passing every AC-24 scenario.

**Architecture:**
- **Layout:** the Go module lives in `src/server`, packaged by domain under
  `internal/`.
- **Pure logic:** `org.Tree` and `eligibility.Evaluate` do no I/O and are
  tested in memory.
- **Stores:** plain functions that take a `pgx.Tx`, which `db.InOrg` has
  scoped to one organisation. Row-level security isolates tenants, not
  hand-written `WHERE` clauses.
- **HTTP:** no endpoints except `/healthz`. Plan 2 adds sign-in and
  permissions before any data is exposed.

**Tech Stack:** Go 1.25 (`go 1.25.0` in `go.mod`, which pgx v5.11
requires), PostgreSQL 17 through Docker Compose or any local PostgreSQL 16+
set up the same way, pgx v5.11, and the standard library's `net/http` and
`testing`.

**Read first:**
- Story: [`docs/stories/2026-10-03-vein-m1-design.md`](../stories/2026-10-03-vein-m1-design.md)
  (AC-01–03, AC-05, AC-22–24, AC-58).
- Roadmap: [`docs/plans/2026-10-03-vein-m1-roadmap.md`](2026-10-03-vein-m1-roadmap.md).
- Go standards: `.claude/skills/go-standards/SKILL.md`. In Claude Code, the
  repo's hook injects them on the first `.go` edit.

**Conventions:**
- Run every command from `src/server/` unless a step says otherwise.
- Tests that touch the database need PostgreSQL on `localhost:55432` with
  the roles and databases from Task 4. Start it with
  `docker compose up -d --wait`, or use a local server set up as Task 4
  describes. No step needs Docker. To use another server, set
  `VEIN_TEST_ADMIN_URL` and `VEIN_TEST_APP_URL`.
- A test that proves an AC carries the AC id in its name, so
  `.claude/scripts/ac_coverage.py` counts it. Name the whole test
  `TestAC24...`, or name one case of a table `AC-58/...`.
- Commit after every task. Each commit subject starts with the task's ticket
  id, followed by the message the task gives.
- The plan keeps the step-by-step plan format. Each task's ticket follows
  `.claude/schema/docs/03_task.md`.

**Branch:** the M1 story branch: the branch the session assigns, or
`feat/vein-m1` created from `main`. Every plan of the story lands on it.
Never commit to `main`.

---

## File structure

| File | Responsibility |
|---|---|
| `src/server/go.mod` | Module `github.com/ChanatpakornS/Vein/src/server` |
| `src/server/internal/httpapi/server.go` | HTTP handler; `GET /healthz` pings the database |
| `src/server/internal/org/tree.go` | Pure unit tree: depth, nearest boundary, containment, move checks |
| `src/server/internal/eligibility/eligibility.go` | Pure AC-22/23 structural checks with failure details |
| `src/server/compose.yaml`, `src/server/dev/initdb/01-roles.sql` | Local PostgreSQL with the owner role `vein`, app role `vein_app`, and test database `vein_test`; the init script also provisions a server without Docker |
| `src/server/internal/db/db.go` | `Open`, `InOrg` (tenant-scoped transaction), `ErrNotFound`, `ConstraintViolated` |
| `src/server/internal/db/migrate.go` | Embedded, forward-only, advisory-locked migrator |
| `src/server/internal/db/migrations/000N_*.sql` | Schema: tenancy, units, tracks and ranks, people |
| `src/server/internal/testdb/testdb.go` | Test helper: migrated test database, app-role pool, `InOrg` that fails the test |
| `src/server/internal/org/store.go` | `CreateOrg`, `GetUnit`, `LoadTree` |
| `src/server/internal/org/units.go` | `AddUnit`, `RenameUnit`, `MoveUnit`, `SetBoundary` |
| `src/server/internal/track/track.go` | Tracks with ordered ranks: `Create`, `List` |
| `src/server/internal/people/people.go` | People and memberships: `Create`, `AddSecondary`, `Get` |
| `src/server/cmd/vein-api/main.go` | Binary: `serve` (default) and `migrate` |
| `src/server/README.md` | How to run, the layout, and the tenancy rules every later table must follow |

Packages are split by domain, not by layer. A domain's pure logic and its
SQL live in the same package, because they change together.

---

### Task 1: Go module and health endpoint

**Files:**
- Create: `src/server/go.mod`
- Create: `src/server/internal/httpapi/server.go`
- Test: `src/server/internal/httpapi/server_test.go`

- [ ] **Step 1: Create the module**

Run from the repository root:

```bash
mkdir -p src/server && cd src/server && go mod init github.com/ChanatpakornS/Vein/src/server
go mod edit -go=1.25.0 && go version
```

Expected: `go: creating new go.mod: module github.com/ChanatpakornS/Vein/src/server`,
then `go version go1.25.0 <os>/<arch>`, or a newer Go if one is installed
locally.

`go mod init` writes the local Go version, so `go mod edit` pins the
roadmap's Go 1.25, which pgx v5.11 (Task 5) requires. With an older local
Go and the default `GOTOOLCHAIN=auto`, the first `go` command in the module
downloads Go 1.25.0. With `GOTOOLCHAIN=local`, install Go 1.25 first.

- [ ] **Step 2: Write the failing test**

Create `src/server/internal/httpapi/server_test.go`:

```go
package httpapi_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/httpapi"
)

type fakePinger struct{ err error }

func (f fakePinger) Ping(context.Context) error { return f.err }

func TestHealthz(t *testing.T) {
	tests := []struct {
		name       string
		pingErr    error
		wantStatus int
		wantBody   string
	}{
		{"database reachable", nil, http.StatusOK, `{"status":"ok"}`},
		{"database unreachable", errors.New("connection refused"), http.StatusServiceUnavailable, `{"status":"unavailable"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/healthz", nil)

			httpapi.New(fakePinger{err: tt.pingErr}).ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if got := strings.TrimSpace(rec.Body.String()); got != tt.wantBody {
				t.Errorf("body = %s, want %s", got, tt.wantBody)
			}
		})
	}
}

func TestHealthzRejectsOtherMethods(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/healthz", nil)

	httpapi.New(fakePinger{}).ServeHTTP(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
	}
}
```

- [ ] **Step 3: Run the test to verify that it fails**

Run: `go test ./internal/httpapi/`
Expected: FAIL with a build error, because the package doesn't exist yet
(`no non-test Go files` or `undefined: httpapi.New`).

- [ ] **Step 4: Write the implementation**

Create `src/server/internal/httpapi/server.go`:

```go
// Package httpapi exposes Vein over HTTP.
package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
)

// Pinger reports whether a dependency, such as the database, is reachable.
type Pinger interface {
	Ping(ctx context.Context) error
}

// New returns the HTTP handler for the Vein API.
func New(db Pinger) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", healthz(db))
	return mux
}

func healthz(db Pinger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := db.Ping(ctx); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	}
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	// The status line is already sent, so an encoding error cannot change the response.
	_ = json.NewEncoder(w).Encode(body)
}
```

- [ ] **Step 5: Run the test to verify that it passes**

Run: `go test ./internal/httpapi/ -v`
Expected: PASS for `TestHealthz/database_reachable`,
`TestHealthz/database_unreachable` and `TestHealthzRejectsOtherMethods`.

- [ ] **Step 6: Commit**

```bash
git add go.mod internal/httpapi
git commit -m "feat(server): add Go module and health endpoint"
```

---

### Task 2: Unit tree (AC-01, AC-02)

A pure, immutable snapshot of one organisation's units. The database loads
it, and eligibility and move checks read it.
- **Depth:** distance from the root; the root is 0.
- **Nearest boundary:** the first boundary at or above a unit. The root
  always counts as a boundary.

**Files:**
- Create: `src/server/internal/org/tree.go`
- Test: `src/server/internal/org/tree_test.go`

- [ ] **Step 1: Write the failing test**

Create `src/server/internal/org/tree_test.go`:

```go
package org_test

import (
	"errors"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
)

// sampleTree is Hospital → Surgery (boundary) → Ward 5A, Ward 5B → Team 5B-1,
// and Hospital → Medicine (not a boundary) → Ward 3A.
func sampleTree(t *testing.T) *org.Tree {
	t.Helper()
	tree, err := org.NewTree([]org.Unit{
		{ID: "hospital", Name: "Hospital", Boundary: true},
		{ID: "surgery", ParentID: "hospital", Name: "Surgery", Boundary: true},
		{ID: "ward-5a", ParentID: "surgery", Name: "Ward 5A"},
		{ID: "ward-5b", ParentID: "surgery", Name: "Ward 5B"},
		{ID: "team-5b1", ParentID: "ward-5b", Name: "Team 5B-1"},
		{ID: "medicine", ParentID: "hospital", Name: "Medicine"},
		{ID: "ward-3a", ParentID: "medicine", Name: "Ward 3A"},
	})
	if err != nil {
		t.Fatalf("NewTree: %v", err)
	}
	return tree
}

func TestAC01NewTreeRejectsInvalidShapes(t *testing.T) {
	tests := []struct {
		name  string
		units []org.Unit
	}{
		{"no root", []org.Unit{{ID: "a", ParentID: "b"}, {ID: "b", ParentID: "a"}}},
		{"two roots", []org.Unit{{ID: "a"}, {ID: "b"}}},
		{"unknown parent", []org.Unit{{ID: "root"}, {ID: "a", ParentID: "missing"}}},
		{"duplicate id", []org.Unit{{ID: "root"}, {ID: "a", ParentID: "root"}, {ID: "a", ParentID: "root"}}},
		{"cycle below root", []org.Unit{{ID: "root"}, {ID: "a", ParentID: "b"}, {ID: "b", ParentID: "a"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := org.NewTree(tt.units); !errors.Is(err, org.ErrInvalidTree) {
				t.Errorf("NewTree error = %v, want ErrInvalidTree", err)
			}
		})
	}
}

func TestAC01Depth(t *testing.T) {
	tree := sampleTree(t)
	tests := []struct {
		unit string
		want int
	}{
		{"hospital", 0},
		{"surgery", 1},
		{"ward-5a", 2},
		{"team-5b1", 3},
		{"ward-3a", 2},
	}
	for _, tt := range tests {
		t.Run(tt.unit, func(t *testing.T) {
			got, err := tree.Depth(tt.unit)
			if err != nil {
				t.Fatalf("Depth: %v", err)
			}
			if got != tt.want {
				t.Errorf("Depth(%s) = %d, want %d", tt.unit, got, tt.want)
			}
		})
	}
	if _, err := tree.Depth("missing"); !errors.Is(err, org.ErrUnknownUnit) {
		t.Errorf("Depth(missing) error = %v, want ErrUnknownUnit", err)
	}
}

func TestAC02NearestBoundary(t *testing.T) {
	tree := sampleTree(t)
	tests := []struct {
		name, unit, want string
	}{
		{"boundary is its own nearest", "surgery", "surgery"},
		{"ward uses its department", "ward-5a", "surgery"},
		{"team two levels down uses its department", "team-5b1", "surgery"},
		{"no boundary below the root falls back to the root", "ward-3a", "hospital"},
		{"root", "hospital", "hospital"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tree.NearestBoundary(tt.unit)
			if err != nil {
				t.Fatalf("NearestBoundary: %v", err)
			}
			if got != tt.want {
				t.Errorf("NearestBoundary(%s) = %s, want %s", tt.unit, got, tt.want)
			}
		})
	}
}

func TestAC02NearestBoundaryTreatsRootAsBoundaryWithoutFlag(t *testing.T) {
	tree, err := org.NewTree([]org.Unit{{ID: "root"}, {ID: "a", ParentID: "root"}})
	if err != nil {
		t.Fatalf("NewTree: %v", err)
	}
	got, err := tree.NearestBoundary("a")
	if err != nil || got != "root" {
		t.Errorf("NearestBoundary(a) = %q, %v; want root", got, err)
	}
}

func TestContains(t *testing.T) {
	tree := sampleTree(t)
	tests := []struct {
		name, ancestor, unit string
		want                 bool
	}{
		{"unit contains itself", "ward-5a", "ward-5a", true},
		{"department contains its ward", "surgery", "ward-5a", true},
		{"department contains a grandchild team", "surgery", "team-5b1", true},
		{"ward does not contain its parent", "ward-5a", "surgery", false},
		{"sibling departments are disjoint", "surgery", "ward-3a", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tree.Contains(tt.ancestor, tt.unit)
			if err != nil {
				t.Fatalf("Contains: %v", err)
			}
			if got != tt.want {
				t.Errorf("Contains(%s, %s) = %v, want %v", tt.ancestor, tt.unit, got, tt.want)
			}
		})
	}
}

func TestAC01CheckMove(t *testing.T) {
	tree := sampleTree(t)
	tests := []struct {
		name, unit, newParent string
		want                  error
	}{
		{"ward to another department", "ward-5a", "medicine", nil},
		{"team up to its department", "team-5b1", "surgery", nil},
		{"same parent is a no-op", "ward-5a", "surgery", nil},
		{"root cannot move", "hospital", "surgery", org.ErrMoveRoot},
		{"not under itself", "surgery", "surgery", org.ErrCycle},
		{"not under its descendant", "surgery", "team-5b1", org.ErrCycle},
		{"unknown unit", "missing", "surgery", org.ErrUnknownUnit},
		{"unknown parent", "ward-5a", "missing", org.ErrUnknownUnit},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tree.CheckMove(tt.unit, tt.newParent); !errors.Is(err, tt.want) {
				t.Errorf("CheckMove(%s, %s) = %v, want %v", tt.unit, tt.newParent, err, tt.want)
			}
		})
	}
}
```

- [ ] **Step 2: Run the test to verify that it fails**

Run: `go test ./internal/org/`
Expected: FAIL with a build error, because package `org` has no non-test files yet.

- [ ] **Step 3: Write the implementation**

Create `src/server/internal/org/tree.go`:

```go
// Package org models a tenant organisation as a tree of units with trading
// boundaries (AC-01, AC-02) and stores it in PostgreSQL.
package org

import (
	"errors"
	"fmt"
)

// Unit is one node of an organisation's tree: a hospital, department, ward or team.
type Unit struct {
	ID       string
	ParentID string // empty for the root
	Name     string
	Boundary bool // a trading boundary; the root is always one
}

// Errors returned by Tree.
var (
	ErrInvalidTree = errors.New("invalid unit tree")
	ErrUnknownUnit = errors.New("unknown unit")
	ErrMoveRoot    = errors.New("the root unit cannot be moved")
	ErrCycle       = errors.New("a unit cannot move under itself or its descendants")
)

// Tree is an immutable snapshot of an organisation's units.
type Tree struct {
	rootID string
	units  map[string]Unit
	depth  map[string]int
}

// NewTree builds a tree from units. It requires exactly one root, a known
// parent for every other unit, and no cycles.
func NewTree(units []Unit) (*Tree, error) {
	t := &Tree{units: make(map[string]Unit, len(units))}
	for _, u := range units {
		if _, dup := t.units[u.ID]; dup {
			return nil, fmt.Errorf("%w: duplicate unit %s", ErrInvalidTree, u.ID)
		}
		t.units[u.ID] = u
		if u.ParentID == "" {
			if t.rootID != "" {
				return nil, fmt.Errorf("%w: two roots %s and %s", ErrInvalidTree, t.rootID, u.ID)
			}
			t.rootID = u.ID
		}
	}
	if t.rootID == "" {
		return nil, fmt.Errorf("%w: no root", ErrInvalidTree)
	}
	for _, u := range t.units {
		if _, ok := t.units[u.ParentID]; u.ParentID != "" && !ok {
			return nil, fmt.Errorf("%w: unit %s has unknown parent %s", ErrInvalidTree, u.ID, u.ParentID)
		}
	}
	if err := t.computeDepths(); err != nil {
		return nil, err
	}
	return t, nil
}

// computeDepths walks each unit up to the first unit with a known depth and
// assigns depths back down the path. Revisiting a unit on the path is a cycle.
func (t *Tree) computeDepths() error {
	t.depth = make(map[string]int, len(t.units))
	for id := range t.units {
		var path []string
		onPath := make(map[string]bool)
		base := -1
		for cur := id; ; {
			if d, ok := t.depth[cur]; ok {
				base = d
				break
			}
			if onPath[cur] {
				return fmt.Errorf("%w: cycle through unit %s", ErrInvalidTree, cur)
			}
			onPath[cur] = true
			path = append(path, cur)
			if cur == t.rootID {
				break
			}
			cur = t.units[cur].ParentID
		}
		for i := len(path) - 1; i >= 0; i-- {
			base++
			t.depth[path[i]] = base
		}
	}
	return nil
}

// Root returns the root unit.
func (t *Tree) Root() Unit { return t.units[t.rootID] }

// Unit returns the unit with the given ID.
func (t *Tree) Unit(id string) (Unit, bool) {
	u, ok := t.units[id]
	return u, ok
}

// Depth returns a unit's distance from the root; the root has depth 0.
func (t *Tree) Depth(id string) (int, error) {
	d, ok := t.depth[id]
	if !ok {
		return 0, fmt.Errorf("%w: %s", ErrUnknownUnit, id)
	}
	return d, nil
}

// NearestBoundary returns the ID of the nearest trading boundary at or above
// the unit. The root counts as a boundary even if its flag is unset.
func (t *Tree) NearestBoundary(id string) (string, error) {
	u, ok := t.units[id]
	if !ok {
		return "", fmt.Errorf("%w: %s", ErrUnknownUnit, id)
	}
	for !u.Boundary && u.ID != t.rootID {
		u = t.units[u.ParentID]
	}
	return u.ID, nil
}

// Contains reports whether id is ancestorID itself or one of its descendants.
func (t *Tree) Contains(ancestorID, id string) (bool, error) {
	if _, ok := t.units[ancestorID]; !ok {
		return false, fmt.Errorf("%w: %s", ErrUnknownUnit, ancestorID)
	}
	u, ok := t.units[id]
	if !ok {
		return false, fmt.Errorf("%w: %s", ErrUnknownUnit, id)
	}
	for {
		if u.ID == ancestorID {
			return true, nil
		}
		if u.ID == t.rootID {
			return false, nil
		}
		u = t.units[u.ParentID]
	}
}

// CheckMove reports whether unit id may move under newParentID.
func (t *Tree) CheckMove(id, newParentID string) error {
	if _, ok := t.units[id]; !ok {
		return fmt.Errorf("%w: %s", ErrUnknownUnit, id)
	}
	if id == t.rootID {
		return ErrMoveRoot
	}
	inside, err := t.Contains(id, newParentID)
	if err != nil {
		return err
	}
	if inside {
		return ErrCycle
	}
	return nil
}
```

- [ ] **Step 4: Run the test to verify that it passes**

Run: `go test ./internal/org/ -v`
Expected: PASS for every subtest of `TestAC01NewTreeRejectsInvalidShapes`,
`TestAC01Depth`, `TestAC02NearestBoundary`, `TestContains` and
`TestAC01CheckMove`, and for
`TestAC02NearestBoundaryTreatsRootAsBoundaryWithoutFlag`. `TestContains`
carries no AC id: it tests a helper that AC-02 and AC-22 build on.

- [ ] **Step 5: Commit**

```bash
git add internal/org
git commit -m "feat(org): add unit tree with depth, boundaries and move checks"
```

---

### Task 3: Structural eligibility (AC-03, AC-22, AC-23, AC-24)

This task implements AC-22 checks 1–3: boundary, level, and track and rank.
Check 4, the rule engine, arrives in Plan 7 and adds to the same `Result`.
Evaluate reports every failing check with its limit and actual value,
because AC-25 shows them to staff.

**Files:**
- Create: `src/server/internal/eligibility/eligibility.go`
- Test: `src/server/internal/eligibility/scenarios_test.go`: the AC-24 fixture, shared with Task 10
- Test: `src/server/internal/eligibility/eligibility_test.go`

- [ ] **Step 1: Write the AC-24 fixture**

Create `src/server/internal/eligibility/scenarios_test.go`:

```go
package eligibility_test

// ac24Units is the AC-24 reference tree: Hospital → Surgery Department → Ward
// 5A, Ward 5B → Step-down Team, and Hospital → Medicine Department → Ward 3A.
// Surgery and Medicine are trading boundaries.
var ac24Units = []struct {
	key, parent, name string
	boundary          bool
}{
	{"surgery", "hospital", "Surgery Department", true},
	{"ward-5a", "surgery", "Ward 5A", false},
	{"ward-5b", "surgery", "Ward 5B", false},
	{"step-down", "ward-5b", "Step-down Team", false},
	{"medicine", "hospital", "Medicine Department", true},
	{"ward-3a", "medicine", "Ward 3A", false},
}

// ac24Homes maps each AC-24 person to their home unit. All three are RNs in
// the Nursing track.
var ac24Homes = map[string]string{
	"Ann": "ward-5a",
	"Cat": "ward-5b",
	"Dee": "surgery",
}

// ac24Cases are the AC-24 expected results, for an RN-minimum Nursing shift.
var ac24Cases = []struct {
	person, shiftUnit string
	allowed           bool
}{
	{"Ann", "ward-5a", true},
	{"Cat", "ward-5a", true},
	{"Dee", "ward-5a", true},
	{"Dee", "step-down", true},
	{"Ann", "step-down", true},
	{"Ann", "surgery", false},
	{"Cat", "ward-3a", false},
	{"Dee", "ward-3a", false},
}
```

- [ ] **Step 2: Write the failing test**

Create `src/server/internal/eligibility/eligibility_test.go`:

```go
package eligibility_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/eligibility"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
)

const (
	nursing  = "nursing"
	medicine = "medicine-track"
	rnLevel  = 2
)

// ac24Tree builds the AC-24 tree in memory, using each unit's key as its ID.
func ac24Tree(t *testing.T) *org.Tree {
	t.Helper()
	units := []org.Unit{{ID: "hospital", Name: "Hospital", Boundary: true}}
	for _, u := range ac24Units {
		units = append(units, org.Unit{ID: u.key, ParentID: u.parent, Name: u.name, Boundary: u.boundary})
	}
	tree, err := org.NewTree(units)
	if err != nil {
		t.Fatalf("NewTree: %v", err)
	}
	return tree
}

func rn(units ...string) eligibility.Person {
	return eligibility.Person{TrackID: nursing, RankLevel: rnLevel, UnitIDs: units}
}

func nursingShift(unit string) eligibility.Shift {
	return eligibility.Shift{UnitID: unit, TrackID: nursing, MinRankLevel: rnLevel}
}

func TestAC24ReferenceScenarios(t *testing.T) {
	tree := ac24Tree(t)
	for _, tc := range ac24Cases {
		t.Run(tc.person+" books "+tc.shiftUnit, func(t *testing.T) {
			got, err := eligibility.Evaluate(tree, rn(ac24Homes[tc.person]), nursingShift(tc.shiftUnit))
			if err != nil {
				t.Fatalf("Evaluate: %v", err)
			}
			if got.Allowed != tc.allowed {
				t.Errorf("Allowed = %v, want %v (failures %+v)", got.Allowed, tc.allowed, got.Failures)
			}
		})
	}
}

func TestAC22EvaluateReportsEachFailure(t *testing.T) {
	tree := ac24Tree(t)
	tests := []struct {
		name   string
		person eligibility.Person
		shift  eligibility.Shift
		want   []eligibility.Failure
	}{
		{
			name:   "above the person's level",
			person: rn("ward-5a"),
			shift:  nursingShift("surgery"),
			want:   []eligibility.Failure{{Check: eligibility.CheckLevel, UnitID: "ward-5a", Limit: "2", Actual: "1"}},
		},
		{
			name:   "across a trading boundary",
			person: rn("ward-5b"),
			shift:  nursingShift("ward-3a"),
			want:   []eligibility.Failure{{Check: eligibility.CheckBoundary, UnitID: "ward-5b", Limit: "surgery", Actual: "ward-3a"}},
		},
		{
			name:   "AC-03/another track skips the rank check",
			person: eligibility.Person{TrackID: medicine, RankLevel: 9, UnitIDs: []string{"ward-5a"}},
			shift:  nursingShift("ward-5a"),
			want:   []eligibility.Failure{{Check: eligibility.CheckTrack, Limit: nursing, Actual: medicine}},
		},
		{
			name:   "rank below the minimum",
			person: eligibility.Person{TrackID: nursing, RankLevel: 1, UnitIDs: []string{"ward-5a"}},
			shift:  nursingShift("ward-5a"),
			want:   []eligibility.Failure{{Check: eligibility.CheckRank, Limit: "2", Actual: "1"}},
		},
		{
			name:   "AC-23/every membership's failures when none reaches",
			person: eligibility.Person{TrackID: nursing, RankLevel: 1, UnitIDs: []string{"ward-5a", "ward-3a"}},
			shift:  nursingShift("surgery"),
			want: []eligibility.Failure{
				{Check: eligibility.CheckRank, Limit: "2", Actual: "1"},
				{Check: eligibility.CheckLevel, UnitID: "ward-5a", Limit: "2", Actual: "1"},
				{Check: eligibility.CheckBoundary, UnitID: "ward-3a", Limit: "medicine", Actual: "surgery"},
				{Check: eligibility.CheckLevel, UnitID: "ward-3a", Limit: "2", Actual: "1"},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := eligibility.Evaluate(tree, tt.person, tt.shift)
			if err != nil {
				t.Fatalf("Evaluate: %v", err)
			}
			if got.Allowed {
				t.Fatal("Allowed = true, want false")
			}
			if !reflect.DeepEqual(got.Failures, tt.want) {
				t.Errorf("Failures =\n%+v\nwant\n%+v", got.Failures, tt.want)
			}
		})
	}
}

func TestAC23SecondaryMembershipAddsScope(t *testing.T) {
	tree := ac24Tree(t)
	cat := rn("ward-5b", "medicine")

	got, err := eligibility.Evaluate(tree, cat, nursingShift("ward-3a"))
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if !got.Allowed || len(got.Failures) != 0 {
		t.Errorf("Result = %+v, want allowed with no failures", got)
	}
}

func TestEvaluateErrors(t *testing.T) {
	tree := ac24Tree(t)
	if _, err := eligibility.Evaluate(tree, rn(), nursingShift("ward-5a")); !errors.Is(err, eligibility.ErrNoMembership) {
		t.Errorf("no membership: error = %v, want ErrNoMembership", err)
	}
	if _, err := eligibility.Evaluate(tree, rn("ward-5a"), nursingShift("missing")); !errors.Is(err, org.ErrUnknownUnit) {
		t.Errorf("unknown shift unit: error = %v, want ErrUnknownUnit", err)
	}
	if _, err := eligibility.Evaluate(tree, rn("missing"), nursingShift("ward-5a")); !errors.Is(err, org.ErrUnknownUnit) {
		t.Errorf("unknown membership unit: error = %v, want ErrUnknownUnit", err)
	}
}
```

- [ ] **Step 3: Run the test to verify that it fails**

Run: `go test ./internal/eligibility/`
Expected: FAIL with a build error, because package `eligibility` has no non-test files yet.

- [ ] **Step 4: Write the implementation**

Create `src/server/internal/eligibility/eligibility.go`:

```go
// Package eligibility decides whether a person may book a shift (AC-22,
// AC-23). It covers the structural checks: trading boundary, level, track
// and rank. Rule checks are added by the rule engine.
package eligibility

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
)

// Check names one structural eligibility check.
type Check string

// The structural checks from AC-22.
const (
	CheckBoundary Check = "boundary" // shift unit is outside the person's nearest trading boundary
	CheckLevel    Check = "level"    // shift unit is above the person's unit in the tree
	CheckTrack    Check = "track"    // shift belongs to another profession track
	CheckRank     Check = "rank"     // person's rank is below the shift's minimum rank
)

// ErrNoMembership reports a person with no unit memberships.
var ErrNoMembership = errors.New("person has no unit membership")

// Person is the part of a person that eligibility needs.
type Person struct {
	TrackID   string
	RankLevel int
	UnitIDs   []string // home unit first, then secondary memberships
}

// Shift is the part of a shift that eligibility needs.
type Shift struct {
	UnitID       string
	TrackID      string
	MinRankLevel int
}

// Failure is one failing check, with the limit it broke and the actual value.
type Failure struct {
	Check  Check
	UnitID string // membership the failure belongs to; empty for track and rank
	Limit  string
	Actual string
}

// Result is the outcome of Evaluate. Failures is empty when Allowed.
type Result struct {
	Allowed  bool
	Failures []Failure
}

// Evaluate applies AC-22 checks 1–3. Each membership is evaluated on its own
// and any membership that reaches the shift is enough (AC-23). When none
// does, every failing check of every membership is reported.
func Evaluate(tree *org.Tree, p Person, s Shift) (Result, error) {
	if len(p.UnitIDs) == 0 {
		return Result{}, ErrNoMembership
	}
	shiftDepth, err := tree.Depth(s.UnitID)
	if err != nil {
		return Result{}, fmt.Errorf("shift unit: %w", err)
	}

	var failures []Failure
	switch {
	case p.TrackID != s.TrackID:
		failures = append(failures, Failure{Check: CheckTrack, Limit: s.TrackID, Actual: p.TrackID})
	case p.RankLevel < s.MinRankLevel:
		failures = append(failures, Failure{
			Check:  CheckRank,
			Limit:  strconv.Itoa(s.MinRankLevel),
			Actual: strconv.Itoa(p.RankLevel),
		})
	}

	var scope []Failure
	for _, unitID := range p.UnitIDs {
		fs, err := scopeFailures(tree, unitID, s.UnitID, shiftDepth)
		if err != nil {
			return Result{}, err
		}
		if len(fs) == 0 {
			scope = nil
			break
		}
		scope = append(scope, fs...)
	}
	failures = append(failures, scope...)

	return Result{Allowed: len(failures) == 0, Failures: failures}, nil
}

// scopeFailures checks whether one membership's unit reaches the shift's unit.
func scopeFailures(tree *org.Tree, memberUnitID, shiftUnitID string, shiftDepth int) ([]Failure, error) {
	boundary, err := tree.NearestBoundary(memberUnitID)
	if err != nil {
		return nil, fmt.Errorf("membership unit: %w", err)
	}
	inside, err := tree.Contains(boundary, shiftUnitID)
	if err != nil {
		return nil, fmt.Errorf("membership unit: %w", err)
	}
	memberDepth, err := tree.Depth(memberUnitID)
	if err != nil {
		return nil, fmt.Errorf("membership unit: %w", err)
	}

	var fs []Failure
	if !inside {
		fs = append(fs, Failure{Check: CheckBoundary, UnitID: memberUnitID, Limit: boundary, Actual: shiftUnitID})
	}
	if shiftDepth < memberDepth {
		fs = append(fs, Failure{
			Check:  CheckLevel,
			UnitID: memberUnitID,
			Limit:  strconv.Itoa(memberDepth),
			Actual: strconv.Itoa(shiftDepth),
		})
	}
	return fs, nil
}
```

- [ ] **Step 5: Run the test to verify that it passes**

Run: `go test ./internal/eligibility/ -v`
Expected: PASS for all 8 `TestAC24ReferenceScenarios` subtests, all 5
`TestAC22EvaluateReportsEachFailure` subtests (two of them also named
`AC-03/` and `AC-23/`), `TestAC23SecondaryMembershipAddsScope` and
`TestEvaluateErrors`.

- [ ] **Step 6: Commit**

```bash
git add internal/eligibility
git commit -m "feat(eligibility): add structural eligibility checks with AC-24 scenarios"
```

---

### Task 4: Local PostgreSQL

Two roles, because PostgreSQL row-level security doesn't apply to a table's
owner or to superusers:
- **`vein`:** the superuser that owns the schema and runs migrations.
- **`vein_app`:** what the server and tests connect as. Row-level security
  applies to it.

Port 55432 avoids clashing with a local PostgreSQL on 5432.

Verification status of this task (as of 2026-10-03):
- **Verified:** the Step 4 query, and every later task, on a local
  PostgreSQL 16.14 that has exactly these roles and databases.
  `docker compose config` accepts `compose.yaml`.
- **Unverified:** `docker compose up` and PostgreSQL 17, because no Docker
  daemon was available. Also unverified: the two Step 3 provisioning
  commands for a server without Docker, because that server already had
  the roles. Their statements were checked one by one, in a transaction
  that was rolled back.

**Files:**
- Create: `src/server/compose.yaml`
- Create: `src/server/dev/initdb/01-roles.sql`

- [ ] **Step 1: Write the Compose file**

Create `src/server/compose.yaml`:

```yaml
# Local PostgreSQL for development and tests. Start with: docker compose up -d --wait
services:
  postgres:
    image: postgres:17
    environment:
      POSTGRES_USER: vein
      POSTGRES_PASSWORD: vein
      POSTGRES_DB: vein
    ports:
      # Loopback only: the superuser's password is public.
      - "127.0.0.1:55432:5432"
    volumes:
      - ./dev/initdb:/docker-entrypoint-initdb.d:ro
      - pgdata:/var/lib/postgresql/data
    healthcheck:
      # TCP, not the socket: the image's init-time server listens only on the socket.
      test: ["CMD-SHELL", "pg_isready -h 127.0.0.1 -U vein -d vein"]
      interval: 2s
      timeout: 3s
      retries: 30

volumes:
  pgdata:
```

- [ ] **Step 2: Write the role and database init script**

Create `src/server/dev/initdb/01-roles.sql`:

```sql
-- Docker Compose runs this once, when the container's data volume is first
-- created. Without Docker, run it once as vein against a server that has
-- the superuser vein and the database vein.
-- vein (superuser, from POSTGRES_USER) owns the schema and runs migrations.
-- vein_app is the role the server connects as; row-level security applies to it.
CREATE ROLE vein_app LOGIN PASSWORD 'vein_app';
CREATE DATABASE vein_test OWNER vein;
```

- [ ] **Step 3: Start PostgreSQL**

Use either option. Every later step needs only a server on
`localhost:55432` with these roles and databases.

**With Docker:**

```bash
docker compose up -d --wait
```

Expected: `Container ... Healthy`.

**Without Docker:** use a local PostgreSQL 16 or newer that listens on
`127.0.0.1:55432`. If it already has the superuser `vein` (password
`vein`), the login role `vein_app` (password `vein_app`), and the databases
`vein` and `vein_test`, skip to Step 4. Otherwise, as any superuser of
that server (often `postgres`), create the owner and its database. Then
run the init script as `vein`:

```bash
psql -h 127.0.0.1 -p 55432 -U postgres -d postgres -c "CREATE ROLE vein SUPERUSER LOGIN PASSWORD 'vein'" -c 'CREATE DATABASE vein OWNER vein'
PGPASSWORD=vein psql -h 127.0.0.1 -p 55432 -U vein -d vein -v ON_ERROR_STOP=1 -f dev/initdb/01-roles.sql
```

Expected: `CREATE ROLE`, `CREATE DATABASE`, then `CREATE ROLE` and
`CREATE DATABASE` again.

- [ ] **Step 4: Verify the roles and databases**

With a `psql` client on the host, which works for both options:

```bash
PGPASSWORD=vein psql -h 127.0.0.1 -p 55432 -U vein -d vein -Atc "SELECT rolname FROM pg_roles WHERE rolname LIKE 'vein%' ORDER BY 1" -c "SELECT datname FROM pg_database WHERE datname LIKE 'vein%' ORDER BY 1"
```

With Docker and no host `psql`, run the same query inside the container:
`docker compose exec -T postgres psql -U vein -d vein -Atc "..." -c "..."`.

Expected: `vein`, `vein_app`, `vein`, `vein_test`, in that order. Other
databases whose names start with `vein` may appear as well. With Docker, if
`vein_app` is missing, the volume existed before the init script did. Run
`docker compose down -v` and start again.

- [ ] **Step 5: Commit**

```bash
git add compose.yaml dev
git commit -m "chore(server): add local PostgreSQL with owner and app roles"
```

---

### Task 5: Migrations and tenant scoping (AC-58)

**What this task builds:**
- **`db.Migrate`:** applies the embedded `migrations/*.sql` in name order,
  each in a transaction, and records them in `schema_migrations`.
- **Advisory lock:** serialises concurrent runs. `go test ./...` starts one
  process per package, and each process migrates the shared test database.
- **`db.InOrg`:** sets the transaction-local `app.org_id`. Every tenant
  policy compares rows against it through `current_org_id()`.
- **Test isolation:** tests stay independent without truncating tables,
  because each one creates its own organisations.

**Files:**
- Create: `src/server/internal/db/db.go`
- Create: `src/server/internal/db/migrate.go`
- Create: `src/server/internal/db/migrations/0001_tenancy.sql`
- Create: `src/server/internal/testdb/testdb.go`
- Test: `src/server/internal/db/db_test.go`

- [ ] **Step 1: Add the PostgreSQL driver**

Run: `go get github.com/jackc/pgx/v5@v5.11.0`
Expected: `go: added github.com/jackc/pgx/v5 v5.11.0`, among `go: added`
lines for its dependencies. `go.mod` keeps `go 1.25.0` from Task 1.

- [ ] **Step 2: Write the failing test**

Create `src/server/internal/db/db_test.go`:

```go
package db_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

func TestMigrateIsRepeatable(t *testing.T) {
	admin := testdb.Admin(t)
	ctx := context.Background()

	if err := db.Migrate(ctx, admin); err != nil {
		t.Fatalf("second Migrate: %v", err)
	}
	var applied bool
	err := admin.QueryRow(ctx,
		"SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = '0001_tenancy')").Scan(&applied)
	if err != nil || !applied {
		t.Errorf("0001_tenancy recorded = %v, err %v", applied, err)
	}
}

func TestAC58InOrgScopesRowsToTheOrganisation(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	orgA, orgB := newOrgID(t, pool), newOrgID(t, pool)
	for _, id := range []string{orgA, orgB} {
		testdb.InOrg(t, pool, id, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "INSERT INTO orgs (id, name) VALUES ($1, 'Hospital')", id)
			return err
		})
	}

	testdb.InOrg(t, pool, orgA, func(tx pgx.Tx) error {
		var visible []string
		rows, err := tx.Query(ctx, "SELECT id::text FROM orgs")
		if err != nil {
			return err
		}
		visible, err = pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		if len(visible) != 1 || visible[0] != orgA {
			t.Errorf("visible orgs = %v, want only %s", visible, orgA)
		}
		return nil
	})
}

func TestAC58OutsideInOrgNoTenantRowIsVisible(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	id := newOrgID(t, pool)
	testdb.InOrg(t, pool, id, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "INSERT INTO orgs (id, name) VALUES ($1, 'Hospital')", id)
		return err
	})

	var n int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM orgs").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("orgs visible without InOrg = %d, want 0", n)
	}
}

func TestAC58InOrgRejectsRowsForAnotherOrganisation(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	err := db.InOrg(ctx, pool, newOrgID(t, pool), func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "INSERT INTO orgs (id, name) VALUES (gen_random_uuid(), 'Other')")
		return err
	})
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
		t.Errorf("insert for another org: error = %v, want row-level security violation (42501)", err)
	}
}

// nonTenantTables hold no organisation's data, so they need no tenant policy.
var nonTenantTables = map[string]bool{"schema_migrations": true}

// AC-58: a table without row-level security would show every organisation's
// rows, so every table the migrations create must carry the tenant policy.
func TestAC58EveryTableHasTheTenantPolicy(t *testing.T) {
	admin := testdb.Admin(t)
	rows, err := admin.Query(context.Background(), `
		SELECT c.relname, c.relrowsecurity,
		       EXISTS (SELECT 1 FROM pg_policy p WHERE p.polrelid = c.oid AND p.polname = 'tenant_isolation')
		FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p')
		ORDER BY c.relname`)
	if err != nil {
		t.Fatal(err)
	}
	type table struct {
		name      string
		rls       bool
		hasPolicy bool
	}
	tables, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (table, error) {
		var tb table
		err := row.Scan(&tb.name, &tb.rls, &tb.hasPolicy)
		return tb, err
	})
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, tb := range tables {
		if nonTenantTables[tb.name] {
			continue
		}
		checked++
		if !tb.rls || !tb.hasPolicy {
			t.Errorf("table %s: row-level security = %v, tenant_isolation policy = %v; want both",
				tb.name, tb.rls, tb.hasPolicy)
		}
	}
	if checked == 0 {
		t.Error("no tenant tables found; did the migrations run?")
	}
}

func newOrgID(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	var id string
	if err := pool.QueryRow(context.Background(), "SELECT gen_random_uuid()::text").Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}
```

- [ ] **Step 3: Run the test to verify that it fails**

Run: `go test ./internal/db/`
Expected: FAIL with `[setup failed]` and
`no required module provides package .../internal/testdb`, because
packages `db` and `testdb` don't exist yet.

- [ ] **Step 4: Write the test helper**

Create `src/server/internal/testdb/testdb.go`:

```go
// Package testdb gives tests a connection to a migrated PostgreSQL database.
//
// Tests share one database. They stay independent because each test creates
// its own organisations, and row-level security hides every other tenant.
package testdb

import (
	"context"
	"os"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// Defaults match compose.yaml and dev/initdb/01-roles.sql.
const (
	defaultAdminURL = "postgres://vein:vein@localhost:55432/vein_test?sslmode=disable"
	defaultAppURL   = "postgres://vein_app:vein_app@localhost:55432/vein_test?sslmode=disable"
)

var (
	migrateOnce sync.Once
	migrateErr  error
)

// New returns a pool connected as the application role to the test database,
// migrating it first. Override the URLs with VEIN_TEST_ADMIN_URL and
// VEIN_TEST_APP_URL.
func New(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	migrateOnce.Do(func() { migrateErr = migrate(ctx) })
	if migrateErr != nil {
		t.Fatalf("test database: %v (is PostgreSQL up on localhost:55432? see compose.yaml, or set VEIN_TEST_ADMIN_URL and VEIN_TEST_APP_URL)", migrateErr)
	}
	pool, err := db.Open(ctx, env("VEIN_TEST_APP_URL", defaultAppURL))
	if err != nil {
		t.Fatalf("test database: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// Admin returns a pool connected as the schema owner, for tests of migrations.
func Admin(t *testing.T) *pgxpool.Pool {
	t.Helper()
	New(t)
	pool, err := db.Open(context.Background(), env("VEIN_TEST_ADMIN_URL", defaultAdminURL))
	if err != nil {
		t.Fatalf("test database: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// InOrg runs fn with db.InOrg and fails the test if it returns an error.
func InOrg(t *testing.T, pool *pgxpool.Pool, orgID string, fn func(pgx.Tx) error) {
	t.Helper()
	if err := db.InOrg(context.Background(), pool, orgID, fn); err != nil {
		t.Fatal(err)
	}
}

func migrate(ctx context.Context) error {
	admin, err := db.Open(ctx, env("VEIN_TEST_ADMIN_URL", defaultAdminURL))
	if err != nil {
		return err
	}
	defer admin.Close()
	return db.Migrate(ctx, admin)
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
```

- [ ] **Step 5: Write the connection and tenant scoping**

Create `src/server/internal/db/db.go`:

```go
// Package db connects to PostgreSQL, applies migrations, and scopes work to
// one organisation.
//
// Tenant isolation (AC-58) is enforced by row-level security. Every tenant
// table has an org_id column that defaults to current_org_id() and a policy
// that hides rows of other organisations. Run tenant queries inside InOrg; do
// not filter or insert org_id by hand.
package db

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrNotFound reports a row that does not exist or belongs to another organisation.
var ErrNotFound = errors.New("not found")

// Open connects to PostgreSQL and checks the connection.
func Open(ctx context.Context, url string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return pool, nil
}

// InOrg runs fn in a transaction scoped to one organisation. Row-level
// security limits every statement in fn to that organisation's rows, and new
// rows get its ID by default.
func InOrg(ctx context.Context, pool *pgxpool.Pool, orgID string, fn func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT set_config('app.org_id', $1, true)", orgID); err != nil {
			return fmt.Errorf("set organisation: %w", err)
		}
		return fn(tx)
	})
}

// ConstraintViolated reports whether err was raised by the named constraint or unique index.
func ConstraintViolated(err error, constraint string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.ConstraintName == constraint
}
```

- [ ] **Step 6: Write the migrator**

Create `src/server/internal/db/migrate.go`:

```go
package db

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var migrations embed.FS

// migrateLockID is the advisory lock key that serialises concurrent Migrate calls.
const migrateLockID = 5_830_241

// Migrate applies the embedded migrations that have not run yet, in file-name
// order, each in its own transaction. Migrations are forward-only. Connect as
// the schema owner, not the application role.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("migrate: acquire connection: %w", err)
	}
	defer conn.Release()

	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock($1)", migrateLockID); err != nil {
		return fmt.Errorf("migrate: lock: %w", err)
	}
	defer func() {
		// If the unlock fails, the lock ends with this session when the pool closes.
		_, _ = conn.Exec(context.Background(), "SELECT pg_advisory_unlock($1)", migrateLockID)
	}()

	if _, err := conn.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version    text PRIMARY KEY,
		applied_at timestamptz NOT NULL DEFAULT now()
	)`); err != nil {
		return fmt.Errorf("migrate: create schema_migrations: %w", err)
	}

	names, err := fs.Glob(migrations, "migrations/*.sql")
	if err != nil {
		return fmt.Errorf("migrate: list files: %w", err)
	}
	sort.Strings(names)

	for _, name := range names {
		version := strings.TrimSuffix(path.Base(name), ".sql")
		var applied bool
		if err := conn.QueryRow(ctx,
			"SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = $1)", version,
		).Scan(&applied); err != nil {
			return fmt.Errorf("migrate: check %s: %w", version, err)
		}
		if applied {
			continue
		}
		sql, err := migrations.ReadFile(name)
		if err != nil {
			return fmt.Errorf("migrate: read %s: %w", name, err)
		}
		err = pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, string(sql)); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, "INSERT INTO schema_migrations (version) VALUES ($1)", version)
			return err
		})
		if err != nil {
			return fmt.Errorf("migrate: apply %s: %w", version, err)
		}
	}
	return nil
}
```

- [ ] **Step 7: Write the first migration**

Create `src/server/internal/db/migrations/0001_tenancy.sql`:

```sql
-- The application role is provisioned outside migrations
-- (locally by dev/initdb/01-roles.sql). It gets data access to every table
-- this owner creates, and cannot change the schema.
GRANT USAGE ON SCHEMA public TO vein_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA public
    GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO vein_app;

-- current_org_id is the organisation set by db.InOrg for the current
-- transaction, or NULL outside one, which makes every tenant policy match
-- no rows.
CREATE FUNCTION current_org_id() RETURNS uuid
    LANGUAGE sql STABLE
    AS $$ SELECT NULLIF(current_setting('app.org_id', true), '')::uuid $$;

CREATE TABLE orgs (
    id         uuid PRIMARY KEY,
    name       text NOT NULL CHECK (btrim(name) <> ''),
    time_zone  text NOT NULL DEFAULT 'Asia/Bangkok',
    created_at timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE orgs ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON orgs
    USING (id = current_org_id())
    WITH CHECK (id = current_org_id());
```

- [ ] **Step 8: Run the test to verify that it passes**

Run: `go mod tidy && go test -count=1 ./internal/db/ -v`
Expected: PASS for `TestMigrateIsRepeatable`,
`TestAC58InOrgScopesRowsToTheOrganisation`,
`TestAC58OutsideInOrgNoTenantRowIsVisible`,
`TestAC58InOrgRejectsRowsForAnotherOrganisation` and
`TestAC58EveryTableHasTheTenantPolicy`.
If it fails with `connection refused`, start the database (Task 4,
Step 3).
- `TestMigrateIsRepeatable` carries no AC id, because it tests the
  migrator rather than tenant isolation.
- `TestAC58EveryTableHasTheTenantPolicy` guards every later migration. A
  new table without the `tenant_isolation` policy fails it. A table that
  holds no organisation's data goes in `nonTenantTables`, and the review
  checks why.

- [ ] **Step 9: Commit**

```bash
git add go.mod go.sum internal/db internal/testdb
git commit -m "feat(db): add migrator and row-level-security tenant scoping"
```

---

### Task 6: Organisations and the unit store (AC-01, AC-02, AC-58)

**What this task builds:**
- **`CreateOrg`:** creates the organisation and its root unit in one
  `InOrg` transaction. The ID is generated first, so the insert passes the
  `orgs` policy.
- **Root unit:** always a trading boundary. A `CHECK` constraint enforces
  this, and a partial unique index allows only one root per organisation.
- **Not found:** another tenant's unit reads as `db.ErrNotFound` (AC-58).

**Files:**
- Create: `src/server/internal/db/migrations/0002_units.sql`
- Create: `src/server/internal/org/store.go`
- Test: `src/server/internal/org/store_test.go`

- [ ] **Step 1: Write the failing test**

Create `src/server/internal/org/store_test.go`:

```go
package org_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

func createOrg(t *testing.T, pool *pgxpool.Pool, name string) org.Org {
	t.Helper()
	o, err := org.CreateOrg(context.Background(), pool, name)
	if err != nil {
		t.Fatalf("CreateOrg: %v", err)
	}
	return o
}

func TestCreateOrgMakesABoundaryRoot(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "  Siam Hospital ")

	if o.Name != "Siam Hospital" || o.TimeZone != "Asia/Bangkok" {
		t.Errorf("org = %+v, want trimmed name and Asia/Bangkok", o)
	}
	var root org.Unit
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		var err error
		root, err = org.GetUnit(ctx, tx, o.RootUnitID)
		return err
	})

	t.Run("AC-01/the organisation is the root unit", func(t *testing.T) {
		if root.ID != o.RootUnitID || root.ParentID != "" || root.Name != o.Name {
			t.Errorf("root = %+v, want unit %s with no parent, named %q", root, o.RootUnitID, o.Name)
		}
	})
	t.Run("AC-01/a second root is rejected", func(t *testing.T) {
		err := db.InOrg(ctx, pool, o.ID, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "INSERT INTO units (name, is_trading_boundary) VALUES ('Second Root', true)")
			return err
		})
		if !db.ConstraintViolated(err, "units_one_root") {
			t.Errorf("second root: error = %v, want a units_one_root violation", err)
		}
	})
	t.Run("AC-02/the root unit is a trading boundary", func(t *testing.T) {
		if !root.Boundary {
			t.Errorf("root = %+v, want a trading boundary", root)
		}
	})
}

func TestCreateOrgRequiresAName(t *testing.T) {
	pool := testdb.New(t)
	if _, err := org.CreateOrg(context.Background(), pool, "  "); !errors.Is(err, org.ErrEmptyName) {
		t.Errorf("error = %v, want ErrEmptyName", err)
	}
}

// AC-58: another organisation's data reads as not found.
func TestAC58AnotherOrganisationsUnitIsNotFound(t *testing.T) {
	pool := testdb.New(t)
	a := createOrg(t, pool, "Hospital A")
	b := createOrg(t, pool, "Hospital B")

	err := db.InOrg(context.Background(), pool, a.ID, func(tx pgx.Tx) error {
		_, err := org.GetUnit(context.Background(), tx, b.RootUnitID)
		return err
	})
	if !errors.Is(err, db.ErrNotFound) {
		t.Errorf("GetUnit of org B from org A: error = %v, want ErrNotFound", err)
	}
}

func TestAC58LoadTreeSeesOnlyTheCurrentOrganisation(t *testing.T) {
	pool := testdb.New(t)
	a := createOrg(t, pool, "Hospital A")
	createOrg(t, pool, "Hospital B")

	testdb.InOrg(t, pool, a.ID, func(tx pgx.Tx) error {
		tree, err := org.LoadTree(context.Background(), tx)
		if err != nil {
			return err
		}
		if tree.Root().ID != a.RootUnitID {
			t.Errorf("root = %s, want %s", tree.Root().ID, a.RootUnitID)
		}
		return nil
	})
}
```

- [ ] **Step 2: Run the test to verify that it fails**

Run: `go test ./internal/org/`
Expected: FAIL with build errors, starting with `undefined: org.Org` and
`undefined: org.CreateOrg`.

- [ ] **Step 3: Write the migration**

Create `src/server/internal/db/migrations/0002_units.sql`:

```sql
CREATE TABLE units (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              uuid NOT NULL DEFAULT current_org_id() REFERENCES orgs (id),
    parent_id           uuid,
    name                text NOT NULL CHECK (btrim(name) <> ''),
    is_trading_boundary boolean NOT NULL DEFAULT false,
    created_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT units_org_id_id_unique UNIQUE (org_id, id),
    -- Composite key: a parent must belong to the same organisation.
    CONSTRAINT units_parent_fk FOREIGN KEY (org_id, parent_id) REFERENCES units (org_id, id),
    CONSTRAINT units_sibling_name_unique UNIQUE (org_id, parent_id, name),
    CONSTRAINT units_root_is_boundary CHECK (parent_id IS NOT NULL OR is_trading_boundary),
    CONSTRAINT units_not_own_parent CHECK (parent_id <> id)
);

CREATE UNIQUE INDEX units_one_root ON units (org_id) WHERE parent_id IS NULL;

ALTER TABLE units ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON units
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());
```

- [ ] **Step 4: Write the store**

Create `src/server/internal/org/store.go`:

```go
package org

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// Org is a tenant: one hospital, or a group of hospitals.
type Org struct {
	ID         string
	Name       string
	TimeZone   string
	RootUnitID string
}

// Errors returned by the store.
var (
	ErrEmptyName     = errors.New("name is required")
	ErrDuplicateName = errors.New("a sibling unit already has this name")
	ErrRootBoundary  = errors.New("the root unit is always a trading boundary")
)

const unitColumns = "id, COALESCE(parent_id::text, ''), name, is_trading_boundary"

// CreateOrg creates an organisation and its root unit. The root takes the
// organisation's name and is always a trading boundary.
func CreateOrg(ctx context.Context, pool *pgxpool.Pool, name string) (Org, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Org{}, ErrEmptyName
	}
	var id string
	if err := pool.QueryRow(ctx, "SELECT gen_random_uuid()::text").Scan(&id); err != nil {
		return Org{}, fmt.Errorf("create organisation: generate id: %w", err)
	}
	o := Org{ID: id, Name: name}
	err := db.InOrg(ctx, pool, id, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx,
			"INSERT INTO orgs (id, name) VALUES ($1, $2) RETURNING time_zone", id, name,
		).Scan(&o.TimeZone); err != nil {
			return fmt.Errorf("insert organisation: %w", err)
		}
		if err := tx.QueryRow(ctx,
			"INSERT INTO units (name, is_trading_boundary) VALUES ($1, true) RETURNING id", name,
		).Scan(&o.RootUnitID); err != nil {
			return fmt.Errorf("insert root unit: %w", err)
		}
		return nil
	})
	if err != nil {
		return Org{}, fmt.Errorf("create organisation: %w", err)
	}
	return o, nil
}

// GetUnit returns one unit of the current organisation.
func GetUnit(ctx context.Context, tx pgx.Tx, id string) (Unit, error) {
	u, err := scanUnit(tx.QueryRow(ctx, "SELECT "+unitColumns+" FROM units WHERE id = $1", id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Unit{}, fmt.Errorf("unit %s: %w", id, db.ErrNotFound)
	}
	if err != nil {
		return Unit{}, fmt.Errorf("get unit %s: %w", id, err)
	}
	return u, nil
}

// LoadTree returns the current organisation's whole unit tree.
func LoadTree(ctx context.Context, tx pgx.Tx) (*Tree, error) {
	rows, err := tx.Query(ctx, "SELECT "+unitColumns+" FROM units")
	if err != nil {
		return nil, fmt.Errorf("load tree: %w", err)
	}
	units, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Unit, error) { return scanUnit(row) })
	if err != nil {
		return nil, fmt.Errorf("load tree: %w", err)
	}
	return NewTree(units)
}

func scanUnit(row pgx.Row) (Unit, error) {
	var u Unit
	err := row.Scan(&u.ID, &u.ParentID, &u.Name, &u.Boundary)
	return u, err
}
```

- [ ] **Step 5: Run the tests to verify that they pass**

Run: `go test -count=1 ./internal/org/ ./internal/db/ -v`
Expected: PASS for `TestCreateOrgMakesABoundaryRoot` and its 3 subtests
(`AC-01/...` and `AC-02/...`), `TestCreateOrgRequiresAName`,
`TestAC58AnotherOrganisationsUnitIsNotFound` and
`TestAC58LoadTreeSeesOnlyTheCurrentOrganisation`, plus every Task 2 tree
test and every Task 5 `db` test. `TestAC58EveryTableHasTheTenantPolicy`
now checks `units` too.

- [ ] **Step 6: Commit**

```bash
git add internal/db/migrations/0002_units.sql internal/org
git commit -m "feat(org): store organisations and units with a boundary root"
```

---

### Task 7: Unit edits: add, rename, move, boundary (AC-01, AC-02, AC-58)

**What this task builds:**
- **Move safety:** `MoveUnit` locks the organisation row, then checks the
  move against a freshly loaded tree. Without the lock, two concurrent
  moves (A under B, and B under A) could each pass their check and
  together form a cycle.
- **Sibling names:** must be unique.
- **Cross-tenant parents:** the composite foreign key rejects a parent from
  another organisation, which reads as not found.

**Files:**
- Create: `src/server/internal/org/units.go`
- Test: `src/server/internal/org/units_test.go`

- [ ] **Step 1: Write the failing test**

Create `src/server/internal/org/units_test.go`:

```go
package org_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

func addUnit(t *testing.T, tx pgx.Tx, parentID, name string) org.Unit {
	t.Helper()
	u, err := org.AddUnit(context.Background(), tx, parentID, name)
	if err != nil {
		t.Fatalf("AddUnit(%s): %v", name, err)
	}
	return u
}

func TestAC01AddUnitBuildsAnyDepth(t *testing.T) {
	pool := testdb.New(t)
	o := createOrg(t, pool, "Hospital")
	ctx := context.Background()

	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		surgery := addUnit(t, tx, o.RootUnitID, "Surgery")
		ward := addUnit(t, tx, surgery.ID, "Ward 5A")
		team := addUnit(t, tx, ward.ID, "Team 5A-1")
		bed := addUnit(t, tx, team.ID, "Bay 1")

		tree, err := org.LoadTree(ctx, tx)
		if err != nil {
			return err
		}
		if d, _ := tree.Depth(bed.ID); d != 4 {
			t.Errorf("depth of Bay 1 = %d, want 4", d)
		}
		if bed.Boundary {
			t.Error("new unit is a boundary, want not")
		}
		return nil
	})
}

func TestAddUnitErrors(t *testing.T) {
	pool := testdb.New(t)
	o := createOrg(t, pool, "Hospital A")
	other := createOrg(t, pool, "Hospital B")
	ctx := context.Background()
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		addUnit(t, tx, o.RootUnitID, "Surgery")
		return nil
	})

	tests := []struct {
		name, parent, unit string
		want               error
	}{
		{"empty name", o.RootUnitID, " ", org.ErrEmptyName},
		{"duplicate sibling name", o.RootUnitID, "Surgery", org.ErrDuplicateName},
		{"AC-58/parent in another organisation", other.RootUnitID, "Ward", db.ErrNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := db.InOrg(ctx, pool, o.ID, func(tx pgx.Tx) error {
				_, err := org.AddUnit(ctx, tx, tt.parent, tt.unit)
				return err
			})
			if !errors.Is(err, tt.want) {
				t.Errorf("AddUnit error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestAC01RenameUnit(t *testing.T) {
	pool := testdb.New(t)
	o := createOrg(t, pool, "Hospital")
	ctx := context.Background()
	var surgery, medicine org.Unit
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		surgery = addUnit(t, tx, o.RootUnitID, "Surgery")
		medicine = addUnit(t, tx, o.RootUnitID, "Medicine")
		return nil
	})

	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		if err := org.RenameUnit(ctx, tx, surgery.ID, "General Surgery"); err != nil {
			return err
		}
		got, err := org.GetUnit(ctx, tx, surgery.ID)
		if err != nil {
			return err
		}
		if got.Name != "General Surgery" {
			t.Errorf("name = %q, want General Surgery", got.Name)
		}
		return nil
	})

	err := db.InOrg(ctx, pool, o.ID, func(tx pgx.Tx) error {
		return org.RenameUnit(ctx, tx, medicine.ID, "General Surgery")
	})
	if !errors.Is(err, org.ErrDuplicateName) {
		t.Errorf("rename to a sibling's name: error = %v, want ErrDuplicateName", err)
	}
}

func TestAC01MoveUnit(t *testing.T) {
	pool := testdb.New(t)
	o := createOrg(t, pool, "Hospital")
	ctx := context.Background()
	var surgery, medicine, ward org.Unit
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		surgery = addUnit(t, tx, o.RootUnitID, "Surgery")
		medicine = addUnit(t, tx, o.RootUnitID, "Medicine")
		ward = addUnit(t, tx, surgery.ID, "Ward 5A")
		return nil
	})

	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		if err := org.MoveUnit(ctx, tx, ward.ID, medicine.ID); err != nil {
			return err
		}
		got, err := org.GetUnit(ctx, tx, ward.ID)
		if err != nil {
			return err
		}
		if got.ParentID != medicine.ID {
			t.Errorf("parent = %s, want Medicine %s", got.ParentID, medicine.ID)
		}
		return nil
	})

	tests := []struct {
		name, unit, parent string
		want               error
	}{
		{"root", o.RootUnitID, surgery.ID, org.ErrMoveRoot},
		{"under its own descendant", medicine.ID, ward.ID, org.ErrCycle},
		{"unknown parent", ward.ID, "00000000-0000-0000-0000-000000000000", db.ErrNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := db.InOrg(ctx, pool, o.ID, func(tx pgx.Tx) error {
				return org.MoveUnit(ctx, tx, tt.unit, tt.parent)
			})
			if !errors.Is(err, tt.want) {
				t.Errorf("MoveUnit error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestAC02SetBoundary(t *testing.T) {
	pool := testdb.New(t)
	o := createOrg(t, pool, "Hospital")
	ctx := context.Background()

	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		surgery := addUnit(t, tx, o.RootUnitID, "Surgery")
		ward := addUnit(t, tx, surgery.ID, "Ward 5A")
		if err := org.SetBoundary(ctx, tx, surgery.ID, true); err != nil {
			return err
		}
		tree, err := org.LoadTree(ctx, tx)
		if err != nil {
			return err
		}
		if got, _ := tree.NearestBoundary(ward.ID); got != surgery.ID {
			t.Errorf("nearest boundary of Ward 5A = %s, want Surgery %s", got, surgery.ID)
		}
		return nil
	})

	err := db.InOrg(ctx, pool, o.ID, func(tx pgx.Tx) error {
		return org.SetBoundary(ctx, tx, o.RootUnitID, false)
	})
	if !errors.Is(err, org.ErrRootBoundary) {
		t.Errorf("unset root boundary: error = %v, want ErrRootBoundary", err)
	}
}
```

- [ ] **Step 2: Run the test to verify that it fails**

Run: `go test ./internal/org/`
Expected: FAIL with a build error: `undefined: org.AddUnit`.

- [ ] **Step 3: Write the implementation**

Create `src/server/internal/org/units.go`:

```go
package org

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// AddUnit creates a unit under parentID in the current organisation (AC-01).
func AddUnit(ctx context.Context, tx pgx.Tx, parentID, name string) (Unit, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Unit{}, ErrEmptyName
	}
	u, err := scanUnit(tx.QueryRow(ctx,
		"INSERT INTO units (parent_id, name) VALUES ($1, $2) RETURNING "+unitColumns, parentID, name))
	switch {
	case db.ConstraintViolated(err, "units_parent_fk"):
		return Unit{}, fmt.Errorf("parent unit %s: %w", parentID, db.ErrNotFound)
	case db.ConstraintViolated(err, "units_sibling_name_unique"):
		return Unit{}, ErrDuplicateName
	case err != nil:
		return Unit{}, fmt.Errorf("add unit: %w", err)
	}
	return u, nil
}

// RenameUnit changes a unit's name (AC-01).
func RenameUnit(ctx context.Context, tx pgx.Tx, id, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return ErrEmptyName
	}
	tag, err := tx.Exec(ctx, "UPDATE units SET name = $2 WHERE id = $1", id, name)
	switch {
	case db.ConstraintViolated(err, "units_sibling_name_unique"):
		return ErrDuplicateName
	case err != nil:
		return fmt.Errorf("rename unit %s: %w", id, err)
	case tag.RowsAffected() == 0:
		return fmt.Errorf("unit %s: %w", id, db.ErrNotFound)
	}
	return nil
}

// MoveUnit puts a unit and its subtree under a new parent (AC-01). It
// refuses to move the root or to create a cycle.
func MoveUnit(ctx context.Context, tx pgx.Tx, id, newParentID string) error {
	// Lock the organisation row so concurrent moves are checked one at a time;
	// two moves checked in parallel could together form a cycle.
	if _, err := tx.Exec(ctx, "SELECT 1 FROM orgs WHERE id = current_org_id() FOR UPDATE"); err != nil {
		return fmt.Errorf("move unit: lock organisation: %w", err)
	}
	tree, err := LoadTree(ctx, tx)
	if err != nil {
		return fmt.Errorf("move unit: %w", err)
	}
	if err := tree.CheckMove(id, newParentID); errors.Is(err, ErrUnknownUnit) {
		return fmt.Errorf("move unit: %w: %w", db.ErrNotFound, err)
	} else if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "UPDATE units SET parent_id = $2 WHERE id = $1", id, newParentID)
	switch {
	case db.ConstraintViolated(err, "units_sibling_name_unique"):
		return ErrDuplicateName
	case err != nil:
		return fmt.Errorf("move unit %s: %w", id, err)
	}
	return nil
}

// SetBoundary marks or unmarks a unit as a trading boundary (AC-02).
func SetBoundary(ctx context.Context, tx pgx.Tx, id string, boundary bool) error {
	tag, err := tx.Exec(ctx, "UPDATE units SET is_trading_boundary = $2 WHERE id = $1", id, boundary)
	switch {
	case db.ConstraintViolated(err, "units_root_is_boundary"):
		return ErrRootBoundary
	case err != nil:
		return fmt.Errorf("set boundary on unit %s: %w", id, err)
	case tag.RowsAffected() == 0:
		return fmt.Errorf("unit %s: %w", id, db.ErrNotFound)
	}
	return nil
}
```

- [ ] **Step 4: Run the tests to verify that they pass**

Run: `go test -count=1 ./internal/org/ -v`
Expected: PASS for `TestAC01AddUnitBuildsAnyDepth`, `TestAddUnitErrors`
(its `AC-58/parent in another organisation` subtest included),
`TestAC01RenameUnit`, `TestAC01MoveUnit` and `TestAC02SetBoundary`, with all
their subtests, plus the earlier org tests.

- [ ] **Step 5: Commit**

```bash
git add internal/org
git commit -m "feat(org): add, rename and move units and set trading boundaries"
```

---

### Task 8: Tracks and ranks (AC-03, AC-58)

**What this task builds:**
- **Rank order:** ranks are stored with a `level`, where 1 is the lowest.
  `Create` takes rank names from lowest to highest.
- **Same-track foreign key:** ranks carry `UNIQUE (track_id, id)`, so the
  people table (Task 9) can require a person's rank to belong to their
  track.

**Files:**
- Create: `src/server/internal/db/migrations/0003_tracks.sql`
- Create: `src/server/internal/track/track.go`
- Test: `src/server/internal/track/track_test.go`

- [ ] **Step 1: Write the failing test**

Create `src/server/internal/track/track_test.go`:

```go
package track_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

func TestAC03CreateAndList(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o, err := org.CreateOrg(ctx, pool, "Hospital")
	if err != nil {
		t.Fatal(err)
	}

	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		if _, err := track.Create(ctx, tx, "Nursing", []string{"PN", "RN", "Senior RN"}); err != nil {
			return err
		}
		if _, err := track.Create(ctx, tx, "Medicine", []string{"Intern", "Resident", "Fellow", "Attending"}); err != nil {
			return err
		}
		tracks, err := track.List(ctx, tx)
		if err != nil {
			return err
		}
		if len(tracks) != 2 || tracks[0].Name != "Medicine" || tracks[1].Name != "Nursing" {
			t.Fatalf("tracks = %+v, want Medicine then Nursing", tracks)
		}
		var got []string
		for _, r := range tracks[1].Ranks {
			got = append(got, r.Name)
			if r.Level != len(got) {
				t.Errorf("rank %s level = %d, want %d", r.Name, r.Level, len(got))
			}
		}
		if len(got) != 3 || got[0] != "PN" || got[2] != "Senior RN" {
			t.Errorf("Nursing ranks = %v, want [PN RN Senior RN]", got)
		}
		return nil
	})
}

func TestCreateErrors(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o, err := org.CreateOrg(ctx, pool, "Hospital")
	if err != nil {
		t.Fatal(err)
	}
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		_, err := track.Create(ctx, tx, "Nursing", []string{"RN"})
		return err
	})

	tests := []struct {
		name  string
		track string
		ranks []string
		want  error
	}{
		{"empty track name", " ", []string{"RN"}, track.ErrEmptyName},
		{"no ranks", "Pharmacy", nil, track.ErrNoRanks},
		{"empty rank name", "Pharmacy", []string{"Pharmacist", " "}, track.ErrEmptyName},
		{"duplicate track", "Nursing", []string{"RN"}, track.ErrDuplicateName},
		{"duplicate rank", "Pharmacy", []string{"Pharmacist", "Pharmacist"}, track.ErrDuplicateRank},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := db.InOrg(ctx, pool, o.ID, func(tx pgx.Tx) error {
				_, err := track.Create(ctx, tx, tt.track, tt.ranks)
				return err
			})
			if !errors.Is(err, tt.want) {
				t.Errorf("Create error = %v, want %v", err, tt.want)
			}
		})
	}
}

// AC-58: each organisation has its own tracks. A name is unique only within
// one organisation, and another organisation's tracks are hidden.
func TestAC58EachOrganisationHasItsOwnTracks(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	var orgIDs, trackIDs []string
	for _, name := range []string{"Hospital A", "Hospital B"} {
		o, err := org.CreateOrg(ctx, pool, name)
		if err != nil {
			t.Fatal(err)
		}
		testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
			created, err := track.Create(ctx, tx, "Nursing", []string{"RN"})
			if err != nil {
				return err
			}
			trackIDs = append(trackIDs, created.ID)
			return nil
		})
		orgIDs = append(orgIDs, o.ID)
	}

	testdb.InOrg(t, pool, orgIDs[0], func(tx pgx.Tx) error {
		tracks, err := track.List(ctx, tx)
		if err != nil {
			return err
		}
		if len(tracks) != 1 || tracks[0].ID != trackIDs[0] {
			t.Errorf("tracks visible to Hospital A = %+v, want only its own %s", tracks, trackIDs[0])
		}
		return nil
	})
}
```

- [ ] **Step 2: Run the test to verify that it fails**

Run: `go test ./internal/track/`
Expected: FAIL with a build error, because package `track` has no
non-test files.

- [ ] **Step 3: Write the migration**

Create `src/server/internal/db/migrations/0003_tracks.sql`:

```sql
CREATE TABLE tracks (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id     uuid NOT NULL DEFAULT current_org_id() REFERENCES orgs (id),
    name       text NOT NULL CHECK (btrim(name) <> ''),
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT tracks_org_id_id_unique UNIQUE (org_id, id),
    CONSTRAINT tracks_name_unique UNIQUE (org_id, name)
);

-- level orders ranks within a track: 1 is the lowest.
CREATE TABLE ranks (
    id       uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id   uuid NOT NULL DEFAULT current_org_id() REFERENCES orgs (id),
    track_id uuid NOT NULL,
    name     text NOT NULL CHECK (btrim(name) <> ''),
    level    integer NOT NULL CHECK (level >= 1),
    CONSTRAINT ranks_track_fk FOREIGN KEY (org_id, track_id) REFERENCES tracks (org_id, id) ON DELETE CASCADE,
    CONSTRAINT ranks_track_id_id_unique UNIQUE (track_id, id),
    CONSTRAINT ranks_level_unique UNIQUE (track_id, level),
    CONSTRAINT ranks_name_unique UNIQUE (track_id, name)
);

ALTER TABLE tracks ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON tracks
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());

ALTER TABLE ranks ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON ranks
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());
```

- [ ] **Step 4: Write the implementation**

Create `src/server/internal/track/track.go`:

```go
// Package track stores profession tracks and their ordered rank ladders
// (AC-03). Ranks compare only within one track.
package track

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// Rank is one step of a track's ladder. Level 1 is the lowest.
type Rank struct {
	ID    string
	Name  string
	Level int
}

// Track is a profession, such as Nursing or Medicine, with its ranks in
// ascending order.
type Track struct {
	ID    string
	Name  string
	Ranks []Rank
}

// Errors returned by Create.
var (
	ErrEmptyName     = errors.New("track and rank names are required")
	ErrNoRanks       = errors.New("a track needs at least one rank")
	ErrDuplicateName = errors.New("a track with this name already exists")
	ErrDuplicateRank = errors.New("rank names must be unique within a track")
)

// Create adds a track to the current organisation. rankNames run from the
// lowest rank to the highest.
func Create(ctx context.Context, tx pgx.Tx, name string, rankNames []string) (Track, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Track{}, ErrEmptyName
	}
	if len(rankNames) == 0 {
		return Track{}, ErrNoRanks
	}
	t := Track{Name: name}
	err := tx.QueryRow(ctx, "INSERT INTO tracks (name) VALUES ($1) RETURNING id", name).Scan(&t.ID)
	switch {
	case db.ConstraintViolated(err, "tracks_name_unique"):
		return Track{}, ErrDuplicateName
	case err != nil:
		return Track{}, fmt.Errorf("create track: %w", err)
	}
	for i, rn := range rankNames {
		r := Rank{Name: strings.TrimSpace(rn), Level: i + 1}
		if r.Name == "" {
			return Track{}, ErrEmptyName
		}
		err := tx.QueryRow(ctx,
			"INSERT INTO ranks (track_id, name, level) VALUES ($1, $2, $3) RETURNING id",
			t.ID, r.Name, r.Level,
		).Scan(&r.ID)
		switch {
		case db.ConstraintViolated(err, "ranks_name_unique"):
			return Track{}, ErrDuplicateRank
		case err != nil:
			return Track{}, fmt.Errorf("create rank %s: %w", r.Name, err)
		}
		t.Ranks = append(t.Ranks, r)
	}
	return t, nil
}

// List returns the current organisation's tracks by name, each with its
// ranks in ascending order.
func List(ctx context.Context, tx pgx.Tx) ([]Track, error) {
	rows, err := tx.Query(ctx, `
		SELECT t.id, t.name, r.id, r.name, r.level
		FROM tracks t JOIN ranks r ON r.track_id = t.id
		ORDER BY t.name, t.id, r.level`)
	if err != nil {
		return nil, fmt.Errorf("list tracks: %w", err)
	}
	defer rows.Close()

	var tracks []Track
	for rows.Next() {
		var trackID, trackName string
		var r Rank
		if err := rows.Scan(&trackID, &trackName, &r.ID, &r.Name, &r.Level); err != nil {
			return nil, fmt.Errorf("list tracks: %w", err)
		}
		if n := len(tracks); n == 0 || tracks[n-1].ID != trackID {
			tracks = append(tracks, Track{ID: trackID, Name: trackName})
		}
		last := &tracks[len(tracks)-1]
		last.Ranks = append(last.Ranks, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list tracks: %w", err)
	}
	return tracks, nil
}
```

- [ ] **Step 5: Run the tests to verify that they pass**

Run: `go test -count=1 ./internal/track/ ./internal/db/ -v`
Expected: PASS for `TestAC03CreateAndList`, all 5 `TestCreateErrors`
subtests, and `TestAC58EachOrganisationHasItsOwnTracks`, plus the `db`
tests. `TestAC58EveryTableHasTheTenantPolicy` now checks `tracks` and
`ranks` too.

- [ ] **Step 6: Commit**

```bash
git add internal/db/migrations/0003_tracks.sql internal/track
git commit -m "feat(track): store profession tracks with ordered ranks"
```

---

### Task 9: People and memberships (AC-03, AC-05 data, AC-58)

**What this task builds:**
- **Persons:** one track and one rank each, with a foreign key that
  requires the rank to belong to the track.
- **Memberships:** one home unit per person (a partial unique index) plus
  any number of secondary units.
- **`Get`:** returns the person's rank level, which eligibility needs.

AC-05's import, invites and deactivation come in Plan 3.

**Files:**
- Create: `src/server/internal/db/migrations/0004_people.sql`
- Create: `src/server/internal/people/people.go`
- Test: `src/server/internal/people/people_test.go`

- [ ] **Step 1: Write the failing test**

Create `src/server/internal/people/people_test.go`:

```go
package people_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// fixture is an organisation with two wards and two tracks.
type fixture struct {
	org               org.Org
	ward5A, ward5B    org.Unit
	nursing, medTrack track.Track
}

func newFixture(t *testing.T, pool *pgxpool.Pool) fixture {
	t.Helper()
	ctx := context.Background()
	o, err := org.CreateOrg(ctx, pool, "Hospital")
	if err != nil {
		t.Fatal(err)
	}
	f := fixture{org: o}
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		if f.ward5A, err = org.AddUnit(ctx, tx, o.RootUnitID, "Ward 5A"); err != nil {
			return err
		}
		if f.ward5B, err = org.AddUnit(ctx, tx, o.RootUnitID, "Ward 5B"); err != nil {
			return err
		}
		if f.nursing, err = track.Create(ctx, tx, "Nursing", []string{"PN", "RN"}); err != nil {
			return err
		}
		f.medTrack, err = track.Create(ctx, tx, "Medicine", []string{"Intern", "Resident"})
		return err
	})
	return f
}

func (f fixture) rn(staffID, homeUnitID string) people.NewPerson {
	return people.NewPerson{
		StaffID:    staffID,
		Name:       "Nurse " + staffID,
		TrackID:    f.nursing.ID,
		RankID:     f.nursing.Ranks[1].ID,
		HomeUnitID: homeUnitID,
	}
}

func TestAC05CreateAndGet(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool)
	ctx := context.Background()

	in := f.rn("N001", f.ward5A.ID)
	in.StaffID, in.Name = " N001 ", " Nurse Ann "

	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		created, err := people.Create(ctx, tx, in)
		if err != nil {
			return err
		}
		if err := people.AddSecondary(ctx, tx, created.ID, f.ward5B.ID); err != nil {
			return err
		}
		got, err := people.Get(ctx, tx, created.ID)
		if err != nil {
			return err
		}
		want := people.Person{
			ID:               created.ID,
			StaffID:          "N001",
			Name:             "Nurse Ann",
			TrackID:          f.nursing.ID,
			RankID:           f.nursing.Ranks[1].ID,
			RankLevel:        2,
			Active:           true,
			HomeUnitID:       f.ward5A.ID,
			SecondaryUnitIDs: []string{f.ward5B.ID},
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("Get =\n%+v\nwant\n%+v", got, want)
		}
		if ids := got.UnitIDs(); len(ids) != 2 || ids[0] != f.ward5A.ID {
			t.Errorf("UnitIDs = %v, want home first", ids)
		}
		return nil
	})
}

func TestCreateErrors(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool)
	other := newFixture(t, pool)
	ctx := context.Background()
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		_, err := people.Create(ctx, tx, f.rn("N001", f.ward5A.ID))
		return err
	})

	wrongRank := f.rn("N002", f.ward5A.ID)
	wrongRank.RankID = f.medTrack.Ranks[0].ID
	otherTrack := f.rn("N003", f.ward5A.ID)
	otherTrack.TrackID, otherTrack.RankID = other.nursing.ID, other.nursing.Ranks[0].ID
	noName := f.rn("N004", f.ward5A.ID)
	noName.Name = " "

	tests := []struct {
		name string
		in   people.NewPerson
		want error
	}{
		{"missing name", noName, people.ErrMissingField},
		{"duplicate staff ID", f.rn("N001", f.ward5B.ID), people.ErrDuplicateStaffID},
		{"AC-03/rank from another track", wrongRank, people.ErrRankNotInTrack},
		{"AC-58/track from another organisation", otherTrack, db.ErrNotFound},
		{"AC-58/home unit from another organisation", f.rn("N005", other.ward5A.ID), db.ErrNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := db.InOrg(ctx, pool, f.org.ID, func(tx pgx.Tx) error {
				_, err := people.Create(ctx, tx, tt.in)
				return err
			})
			if !errors.Is(err, tt.want) {
				t.Errorf("Create error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestAC05AddSecondaryRejectsAnExistingMembership(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool)
	ctx := context.Background()

	err := db.InOrg(ctx, pool, f.org.ID, func(tx pgx.Tx) error {
		p, err := people.Create(ctx, tx, f.rn("N001", f.ward5A.ID))
		if err != nil {
			return err
		}
		return people.AddSecondary(ctx, tx, p.ID, f.ward5A.ID)
	})
	if !errors.Is(err, people.ErrAlreadyMember) {
		t.Errorf("AddSecondary on home unit: error = %v, want ErrAlreadyMember", err)
	}
}

func TestAC58AnotherOrganisationsPersonIsNotFound(t *testing.T) {
	pool := testdb.New(t)
	a, b := newFixture(t, pool), newFixture(t, pool)
	ctx := context.Background()
	var nurse people.Person
	testdb.InOrg(t, pool, b.org.ID, func(tx pgx.Tx) error {
		var err error
		nurse, err = people.Create(ctx, tx, b.rn("N001", b.ward5A.ID))
		return err
	})

	err := db.InOrg(ctx, pool, a.org.ID, func(tx pgx.Tx) error {
		_, err := people.Get(ctx, tx, nurse.ID)
		return err
	})
	if !errors.Is(err, db.ErrNotFound) {
		t.Errorf("Get of org B's person from org A: error = %v, want ErrNotFound", err)
	}
}
```

- [ ] **Step 2: Run the test to verify that it fails**

Run: `go test ./internal/people/`
Expected: FAIL with a build error, because package `people` has no
non-test files.

- [ ] **Step 3: Write the migration**

Create `src/server/internal/db/migrations/0004_people.sql`:

```sql
CREATE TABLE persons (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id     uuid NOT NULL DEFAULT current_org_id() REFERENCES orgs (id),
    staff_id   text NOT NULL CHECK (btrim(staff_id) <> ''),
    name       text NOT NULL CHECK (btrim(name) <> ''),
    track_id   uuid NOT NULL,
    rank_id    uuid NOT NULL,
    active     boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT persons_org_id_id_unique UNIQUE (org_id, id),
    CONSTRAINT persons_staff_id_unique UNIQUE (org_id, staff_id),
    CONSTRAINT persons_track_fk FOREIGN KEY (org_id, track_id) REFERENCES tracks (org_id, id),
    -- A person's rank must belong to their track (AC-03).
    CONSTRAINT persons_rank_in_track FOREIGN KEY (track_id, rank_id) REFERENCES ranks (track_id, id)
);

CREATE TABLE memberships (
    org_id    uuid NOT NULL DEFAULT current_org_id() REFERENCES orgs (id),
    person_id uuid NOT NULL,
    unit_id   uuid NOT NULL,
    is_home   boolean NOT NULL,
    CONSTRAINT memberships_pkey PRIMARY KEY (person_id, unit_id),
    CONSTRAINT memberships_person_fk FOREIGN KEY (org_id, person_id) REFERENCES persons (org_id, id) ON DELETE CASCADE,
    CONSTRAINT memberships_unit_fk FOREIGN KEY (org_id, unit_id) REFERENCES units (org_id, id)
);

-- At most one home unit per person; people.Create always adds exactly one.
CREATE UNIQUE INDEX memberships_one_home ON memberships (person_id) WHERE is_home;
CREATE INDEX memberships_unit ON memberships (org_id, unit_id);

ALTER TABLE persons ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON persons
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());

ALTER TABLE memberships ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON memberships
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());
```

- [ ] **Step 4: Write the implementation**

Create `src/server/internal/people/people.go`:

```go
// Package people stores staff and their unit memberships. Each person has
// one track and one rank (AC-03), one home unit, and any number of secondary
// units (AC-05).
package people

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// Person is a member of staff.
type Person struct {
	ID               string
	StaffID          string
	Name             string
	TrackID          string
	RankID           string
	RankLevel        int
	Active           bool
	HomeUnitID       string
	SecondaryUnitIDs []string
}

// UnitIDs returns the home unit followed by the secondary units.
func (p Person) UnitIDs() []string {
	return append([]string{p.HomeUnitID}, p.SecondaryUnitIDs...)
}

// NewPerson is the input to Create.
type NewPerson struct {
	StaffID    string
	Name       string
	TrackID    string
	RankID     string
	HomeUnitID string
}

// Errors returned by the store.
var (
	ErrMissingField     = errors.New("staff ID and name are required")
	ErrDuplicateStaffID = errors.New("staff ID is already in use")
	ErrRankNotInTrack   = errors.New("rank does not belong to the track")
	ErrAlreadyMember    = errors.New("person is already a member of this unit")
)

// Create adds a person with their home membership to the current organisation.
func Create(ctx context.Context, tx pgx.Tx, in NewPerson) (Person, error) {
	staffID, name := strings.TrimSpace(in.StaffID), strings.TrimSpace(in.Name)
	if staffID == "" || name == "" {
		return Person{}, ErrMissingField
	}
	var id string
	err := tx.QueryRow(ctx,
		"INSERT INTO persons (staff_id, name, track_id, rank_id) VALUES ($1, $2, $3, $4) RETURNING id",
		staffID, name, in.TrackID, in.RankID,
	).Scan(&id)
	switch {
	case db.ConstraintViolated(err, "persons_staff_id_unique"):
		return Person{}, ErrDuplicateStaffID
	case db.ConstraintViolated(err, "persons_track_fk"):
		return Person{}, fmt.Errorf("track %s: %w", in.TrackID, db.ErrNotFound)
	case db.ConstraintViolated(err, "persons_rank_in_track"):
		return Person{}, ErrRankNotInTrack
	case err != nil:
		return Person{}, fmt.Errorf("create person: %w", err)
	}
	if err := addMembership(ctx, tx, id, in.HomeUnitID, true); err != nil {
		return Person{}, err
	}
	return Get(ctx, tx, id)
}

// AddSecondary gives a person a secondary membership in a unit.
func AddSecondary(ctx context.Context, tx pgx.Tx, personID, unitID string) error {
	return addMembership(ctx, tx, personID, unitID, false)
}

func addMembership(ctx context.Context, tx pgx.Tx, personID, unitID string, home bool) error {
	_, err := tx.Exec(ctx,
		"INSERT INTO memberships (person_id, unit_id, is_home) VALUES ($1, $2, $3)",
		personID, unitID, home)
	switch {
	case db.ConstraintViolated(err, "memberships_pkey"):
		return ErrAlreadyMember
	case db.ConstraintViolated(err, "memberships_person_fk"):
		return fmt.Errorf("person %s: %w", personID, db.ErrNotFound)
	case db.ConstraintViolated(err, "memberships_unit_fk"):
		return fmt.Errorf("unit %s: %w", unitID, db.ErrNotFound)
	case err != nil:
		return fmt.Errorf("add membership: %w", err)
	}
	return nil
}

// Get returns a person of the current organisation with their memberships.
func Get(ctx context.Context, tx pgx.Tx, id string) (Person, error) {
	var p Person
	err := tx.QueryRow(ctx, `
		SELECT p.id, p.staff_id, p.name, p.track_id, p.rank_id, r.level, p.active
		FROM persons p JOIN ranks r ON r.id = p.rank_id
		WHERE p.id = $1`, id,
	).Scan(&p.ID, &p.StaffID, &p.Name, &p.TrackID, &p.RankID, &p.RankLevel, &p.Active)
	if errors.Is(err, pgx.ErrNoRows) {
		return Person{}, fmt.Errorf("person %s: %w", id, db.ErrNotFound)
	}
	if err != nil {
		return Person{}, fmt.Errorf("get person %s: %w", id, err)
	}

	rows, err := tx.Query(ctx,
		"SELECT unit_id, is_home FROM memberships WHERE person_id = $1 ORDER BY unit_id", id)
	if err != nil {
		return Person{}, fmt.Errorf("get memberships of %s: %w", id, err)
	}
	defer rows.Close()
	for rows.Next() {
		var unitID string
		var home bool
		if err := rows.Scan(&unitID, &home); err != nil {
			return Person{}, fmt.Errorf("get memberships of %s: %w", id, err)
		}
		if home {
			p.HomeUnitID = unitID
		} else {
			p.SecondaryUnitIDs = append(p.SecondaryUnitIDs, unitID)
		}
	}
	if err := rows.Err(); err != nil {
		return Person{}, fmt.Errorf("get memberships of %s: %w", id, err)
	}
	return p, nil
}
```

- [ ] **Step 5: Run the tests to verify that they pass**

Run: `go test -count=1 ./internal/people/ ./internal/db/ -v`
Expected: PASS for `TestAC05CreateAndGet`, all 5 `TestCreateErrors`
subtests (three named `AC-03/` or `AC-58/`),
`TestAC05AddSecondaryRejectsAnExistingMembership` and
`TestAC58AnotherOrganisationsPersonIsNotFound`, plus the `db` tests.
`TestAC58EveryTableHasTheTenantPolicy` now checks `persons` and
`memberships` too.

- [ ] **Step 6: Commit**

```bash
git add internal/db/migrations/0004_people.sql internal/people
git commit -m "feat(people): store staff with track, rank and memberships"
```

---

### Task 10: AC-23 and AC-24 against PostgreSQL

Acceptance tests that store the AC-24 organisation through the real stores,
load it back, and check eligibility. They cover the whole path from the
database to eligibility, and they add no production code.
- **AC-24:** every reference scenario.
- **AC-23:** a stored secondary membership is evaluated on its own. It
  reaches a unit that the person's home unit cannot reach.

**Files:**
- Test: `src/server/internal/eligibility/acceptance_test.go`

- [ ] **Step 1: Write the tests**

Create `src/server/internal/eligibility/acceptance_test.go`:

```go
package eligibility_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ChanatpakornS/Vein/src/server/internal/eligibility"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// storedOrg is the AC-24 organisation, stored through the real stores.
type storedOrg struct {
	id      string
	unitIDs map[string]string // AC-24 unit key → stored unit ID
	nursing track.Track
}

// storeAC24Org stores the AC-24 tree and a Nursing track in a new organisation.
func storeAC24Org(t *testing.T, pool *pgxpool.Pool) storedOrg {
	t.Helper()
	ctx := context.Background()
	o, err := org.CreateOrg(ctx, pool, "Hospital")
	if err != nil {
		t.Fatal(err)
	}
	s := storedOrg{id: o.ID, unitIDs: map[string]string{"hospital": o.RootUnitID}}
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		for _, u := range ac24Units {
			created, err := org.AddUnit(ctx, tx, s.unitIDs[u.parent], u.name)
			if err != nil {
				return err
			}
			if err := org.SetBoundary(ctx, tx, created.ID, u.boundary); err != nil {
				return err
			}
			s.unitIDs[u.key] = created.ID
		}
		s.nursing, err = track.Create(ctx, tx, "Nursing", []string{"PN", "RN", "Senior RN"})
		return err
	})
	return s
}

// addRN stores an RN with a home unit and any secondary units, given as AC-24
// unit keys, and returns the person's ID.
func (s storedOrg) addRN(t *testing.T, pool *pgxpool.Pool, name, home string, secondary ...string) string {
	t.Helper()
	ctx := context.Background()
	var id string
	testdb.InOrg(t, pool, s.id, func(tx pgx.Tx) error {
		p, err := people.Create(ctx, tx, people.NewPerson{
			StaffID:    name,
			Name:       name,
			TrackID:    s.nursing.ID,
			RankID:     s.nursing.Ranks[1].ID,
			HomeUnitID: s.unitIDs[home],
		})
		if err != nil {
			return err
		}
		for _, unit := range secondary {
			if err := people.AddSecondary(ctx, tx, p.ID, s.unitIDs[unit]); err != nil {
				return err
			}
		}
		id = p.ID
		return nil
	})
	return id
}

// evaluate loads the tree and the person back from the database, and checks
// whether the person may book an RN-minimum Nursing shift in the unit.
func (s storedOrg) evaluate(t *testing.T, pool *pgxpool.Pool, personID, shiftUnit string) eligibility.Result {
	t.Helper()
	ctx := context.Background()
	var got eligibility.Result
	testdb.InOrg(t, pool, s.id, func(tx pgx.Tx) error {
		tree, err := org.LoadTree(ctx, tx)
		if err != nil {
			return err
		}
		p, err := people.Get(ctx, tx, personID)
		if err != nil {
			return err
		}
		got, err = eligibility.Evaluate(tree,
			eligibility.Person{TrackID: p.TrackID, RankLevel: p.RankLevel, UnitIDs: p.UnitIDs()},
			eligibility.Shift{UnitID: s.unitIDs[shiftUnit], TrackID: s.nursing.ID, MinRankLevel: s.nursing.Ranks[1].Level})
		return err
	})
	return got
}

// TestAC24AgainstPostgres checks every AC-24 reference scenario against the
// stored organisation.
func TestAC24AgainstPostgres(t *testing.T) {
	pool := testdb.New(t)
	s := storeAC24Org(t, pool)
	personIDs := map[string]string{}
	for name, home := range ac24Homes {
		personIDs[name] = s.addRN(t, pool, name, home)
	}

	for _, tc := range ac24Cases {
		t.Run(tc.person+" books "+tc.shiftUnit, func(t *testing.T) {
			got := s.evaluate(t, pool, personIDs[tc.person], tc.shiftUnit)
			if got.Allowed != tc.allowed {
				t.Errorf("Allowed = %v, want %v (failures %+v)", got.Allowed, tc.allowed, got.Failures)
			}
		})
	}
}

// TestAC23SecondaryMembershipAgainstPostgres checks that a stored secondary
// membership reaches a unit that the home unit cannot.
func TestAC23SecondaryMembershipAgainstPostgres(t *testing.T) {
	pool := testdb.New(t)
	s := storeAC24Org(t, pool)
	tests := []struct {
		name     string
		personID string
		allowed  bool
	}{
		{"home in Ward 5B alone cannot book Ward 3A", s.addRN(t, pool, "Cat", "ward-5b"), false},
		{"a secondary membership in Medicine can book Ward 3A", s.addRN(t, pool, "Eve", "ward-5b", "medicine"), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := s.evaluate(t, pool, tt.personID, "ward-3a")
			if got.Allowed != tt.allowed {
				t.Errorf("Allowed = %v, want %v (failures %+v)", got.Allowed, tt.allowed, got.Failures)
			}
		})
	}
}
```

- [ ] **Step 2: Run them, and confirm that they can fail**

Run: `go test -count=1 ./internal/eligibility/ -run 'AgainstPostgres' -v`
Expected: PASS for all 8 `TestAC24AgainstPostgres` subtests and both
`TestAC23SecondaryMembershipAgainstPostgres` subtests.

Because these tests add no new code, prove that they aren't vacuous:
1. In `scenarios_test.go`, temporarily change `{"Ann", "surgery", false}`
   to `true`. In `acceptance_test.go`, temporarily remove `"medicine"` from
   Eve's `addRN` call.
2. Run the tests again. Confirm that `TestAC24AgainstPostgres/Ann_books_surgery`
   fails with a `level` failure. Confirm that the second AC-23 subtest
   fails with a `boundary` failure.
3. Revert both changes.

- [ ] **Step 3: Commit**

```bash
git add internal/eligibility/acceptance_test.go
git commit -m "test(eligibility): run AC-23 and AC-24 scenarios against PostgreSQL"
```

---

### Task 11: The `vein-api` command

**Commands:**
- **`vein-api`:** serves the API, connecting as the app role from
  `VEIN_DATABASE_URL`.
- **`vein-api migrate`:** applies migrations as the owner, from
  `VEIN_MIGRATE_URL`.

Migrations never run on serve, because the app role can't change the
schema. `main` stays thin: it does wiring only, and every piece of logic it
calls is tested in its own package.

**Files:**
- Create: `src/server/cmd/vein-api/main.go`

- [ ] **Step 1: Write the command**

Create `src/server/cmd/vein-api/main.go`:

```go
// Command vein-api runs the Vein HTTP API.
//
// Usage:
//
//	vein-api          serve the API on VEIN_ADDR (default :8080) using VEIN_DATABASE_URL
//	vein-api migrate  apply database migrations using VEIN_MIGRATE_URL
package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/httpapi"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "vein-api:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	switch {
	case len(args) == 0:
		return serve(ctx)
	case args[0] == "migrate":
		return migrate(ctx)
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func migrate(ctx context.Context) error {
	url, err := requireEnv("VEIN_MIGRATE_URL")
	if err != nil {
		return err
	}
	pool, err := db.Open(ctx, url)
	if err != nil {
		return err
	}
	defer pool.Close()
	return db.Migrate(ctx, pool)
}

func serve(ctx context.Context) error {
	url, err := requireEnv("VEIN_DATABASE_URL")
	if err != nil {
		return err
	}
	pool, err := db.Open(ctx, url)
	if err != nil {
		return err
	}
	defer pool.Close()

	addr := os.Getenv("VEIN_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	srv := &http.Server{
		Addr:              addr,
		Handler:           httpapi.New(pool),
		ReadHeaderTimeout: 5 * time.Second,
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()

	select {
	case err := <-errc:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("shutdown: %w", err)
	}
	return nil
}

func requireEnv(key string) (string, error) {
	v := os.Getenv(key)
	if v == "" {
		return "", fmt.Errorf("%s is required", key)
	}
	return v, nil
}
```

- [ ] **Step 2: Smoke-test it**

Run:

```bash
export VEIN_MIGRATE_URL='postgres://vein:vein@localhost:55432/vein?sslmode=disable'
export VEIN_DATABASE_URL='postgres://vein_app:vein_app@localhost:55432/vein?sslmode=disable'
export VEIN_ADDR=127.0.0.1:18080
go run ./cmd/vein-api migrate && echo migrated
bin="$(mktemp -d)/vein-api" && go build -o "$bin" ./cmd/vein-api
"$bin" & pid=$!
curl -s --retry 10 --retry-connrefused --retry-delay 1 http://127.0.0.1:18080/healthz
kill "$pid"; wait "$pid"; echo "serve exit=$?"
"$bin" bogus; echo "exit=$?"
```

Expected: `migrated`, then `{"status":"ok"}`, then `serve exit=0`, then
`vein-api: unknown command "bogus"` and `exit=1`.
- The server runs as a built binary rather than under `go run`, so `kill`
  reaches it directly and `serve exit=0` shows a clean shutdown.
- If port 18080 is taken, change `VEIN_ADDR` and the curl URL together.
- The smoke test needs no Docker, only the database from Task 4.

- [ ] **Step 3: Commit**

```bash
git add cmd
git commit -m "feat(server): add vein-api serve and migrate commands"
```

---

### Task 12: Server README and full verification

**Files:**
- Create: `src/server/README.md`

- [ ] **Step 1: Write the README**

Create `src/server/README.md`:

````markdown
# Vein server

The Vein API: a Go module backed by PostgreSQL. The design is in
[`docs/stories/2026-10-03-vein-m1-design.md`](../../docs/stories/2026-10-03-vein-m1-design.md)
and the delivery sequence in
[`docs/plans/2026-10-03-vein-m1-roadmap.md`](../../docs/plans/2026-10-03-vein-m1-roadmap.md).

## Run it

Requires Go 1.25 or newer and PostgreSQL on `localhost:55432`. With an
older Go, the default `GOTOOLCHAIN=auto` downloads Go 1.25. Run every
command from `src/server/`.

```sh
docker compose up -d --wait          # PostgreSQL 17 on localhost:55432
go test -race ./...                  # unit and database tests

export VEIN_MIGRATE_URL='postgres://vein:vein@localhost:55432/vein?sslmode=disable'
export VEIN_DATABASE_URL='postgres://vein_app:vein_app@localhost:55432/vein?sslmode=disable'
go run ./cmd/vein-api migrate        # apply migrations as the schema owner
go run ./cmd/vein-api                # serve on :8080 (VEIN_ADDR to change)
curl localhost:8080/healthz          # {"status":"ok"}
```

### Without Docker

Any PostgreSQL 16 or newer works if it listens on `127.0.0.1:55432` and
has what `compose.yaml` and `dev/initdb/01-roles.sql` create:
- the superuser `vein`, with password `vein`;
- the login role `vein_app`, with password `vein_app`;
- the databases `vein` and `vein_test`.

To set up a new server, run these as any superuser (often `postgres`):

```sh
psql -h 127.0.0.1 -p 55432 -U postgres -d postgres -c "CREATE ROLE vein SUPERUSER LOGIN PASSWORD 'vein'" -c 'CREATE DATABASE vein OWNER vein'
PGPASSWORD=vein psql -h 127.0.0.1 -p 55432 -U vein -d vein -v ON_ERROR_STOP=1 -f dev/initdb/01-roles.sql
```

### Test database

Tests use the `vein_test` database. To use another, set
`VEIN_TEST_ADMIN_URL` (the schema owner) and `VEIN_TEST_APP_URL` (the
application role). To start again from an empty test database:

```sh
PGPASSWORD=vein psql -h 127.0.0.1 -p 55432 -U vein -d vein -c 'DROP DATABASE IF EXISTS vein_test WITH (FORCE)' -c 'CREATE DATABASE vein_test OWNER vein'
```

With Docker, `docker compose down -v` resets everything.

## Layout

| Path | Holds |
|---|---|
| `cmd/vein-api` | The server binary: `serve` (default) and `migrate` |
| `internal/httpapi` | HTTP handlers |
| `internal/db` | Connection, migrations, tenant scoping (`InOrg`) |
| `internal/db/migrations` | Forward-only SQL migrations, applied in name order |
| `internal/org` | Organisations, the unit tree, trading boundaries |
| `internal/track` | Profession tracks and rank ladders |
| `internal/people` | Staff and unit memberships |
| `internal/eligibility` | Who may book a shift (structural checks) |
| `internal/testdb` | Test helper: a migrated database per test run |

## Tenancy rules

Every organisation's data lives in one database, isolated by PostgreSQL
row-level security (AC-58). For every new tenant table:

1. Add `org_id uuid NOT NULL DEFAULT current_org_id() REFERENCES orgs (id)`.
2. Make foreign keys to other tenant tables composite, `(org_id, x_id)`, so
   a row can never point into another organisation.
3. `ENABLE ROW LEVEL SECURITY` and add the `tenant_isolation` policy used by
   the existing tables.
4. Query it only inside `db.InOrg`, and never write `org_id` by hand.

`TestAC58EveryTableHasTheTenantPolicy` in `internal/db` fails for any table
that lacks the policy. A table that holds no organisation's data goes in
that test's `nonTenantTables`, with a review of why.

The server connects as `vein_app`, which row-level security applies to.
Migrations run as the schema owner. Never point `VEIN_DATABASE_URL` at the
owner role: as owner (and superuser locally) it bypasses every policy.
````

- [ ] **Step 2: Run the whole suite from a cold database**

Run:

```bash
PGPASSWORD=vein psql -h 127.0.0.1 -p 55432 -U vein -d vein -q -c 'DROP DATABASE IF EXISTS vein_test WITH (FORCE)' -c "CREATE DATABASE vein_test OWNER vein ENCODING 'UTF8' LOCALE_PROVIDER libc LOCALE 'C' TEMPLATE template0"
gofmt -l . && go vet ./... && go test -race -count=1 ./...
```

With Docker and no host `psql`, send the same two statements through
`docker compose exec -T postgres psql -U vein -d vein -q -c '...' -c '...'`.
The database must be UTF8, which the migrations' name checks need (see
`src/server/README.md`); `TEMPLATE template0` lets it be, whatever the
server's default encoding.

Expected:
- `gofmt` prints nothing.
- `go vet` prints nothing.
- Every package reports `ok`: `cmd/vein-api`, `db`, `eligibility`,
  `httpapi`, `names`, `org`, `people`, `testdb` and `track`.

*Corrected 2026-10-04 during Plan 2's system design: this step first
created `vein_test` without UTF8, and expected `[no test files]` for
`cmd/vein-api` and `testdb`, which VEIN-005, VEIN-011 and their QA rounds
gave tests. The README this task created (VEIN-012) supersedes the draft
in Step 1; `src/server/README.md` is the reference.*

Starting from a fresh `vein_test` proves that concurrent first-time
migration across packages works. `WITH (FORCE)` closes any connection
that a previous run left open.

- [ ] **Step 3: Check AC coverage for the plan**

Run, from the repository root:

```bash
(cd ../.. && python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --run --plan docs/plans/2026-10-03-vein-m1-plan-1-foundation.md --check)
```

Expected:
- The table lists AC-01, AC-02, AC-03, AC-05, AC-22, AC-23, AC-24 and AC-58.
- AC-23 and AC-24 are `pass`.
- The other six are `partial`, because their tickets defer the remaining
  parts to Plans 2, 3 and 7.
- The last line is `Check: PASS`.

This step reads the plan's ticket files in `docs/ticket/`, so it works
only after the design gate has created them.

- [ ] **Step 4: Commit**

```bash
git add README.md
git commit -m "docs(server): add README with run instructions and tenancy rules"
```

---

## Spec coverage

Tests named with each AC id are what `.claude/scripts/ac_coverage.py`
counts. Every AC below except AC-57 has such a test.

| AC | Covered here | Tests named with it | Remaining |
|---|---|---|---|
| AC-01 Unit tree | Any depth, one root, one parent each; add, rename and move with cycle and root protection (Tasks 2, 6, 7) | `TestAC01*`, `TestCreateOrgMakesABoundaryRoot/AC-01/*` | Admin UI (Plan 3) |
| AC-02 Trading boundary | Flag, nearest boundary, root always a boundary, enforced in code and by a `CHECK` (Tasks 2, 6, 7) | `TestAC02*`, `TestCreateOrgMakesABoundaryRoot/AC-02/*` | Admin UI (Plan 3) |
| AC-03 Tracks and ranks | Ordered ranks; one track and rank per person; the rank must be in the track; ranks compare within a track (Tasks 3, 8, 9) | `TestAC03CreateAndList`, `*/AC-03/*` | Editing and reordering ranks (Plan 3) |
| AC-05 People | Person with home and secondary memberships (Task 9) | `TestAC05*` | Import, invites, deactivation (Plan 3) |
| AC-22 Eligibility | Checks 1–3, every failure with its limit and actual value (Task 3) | `TestAC22EvaluateReportsEachFailure` | Check 4, rules (Plan 7) |
| AC-23 Memberships | Any membership is enough, in memory (Task 3) and on PostgreSQL (Task 10) | `TestAC23*`, `*/AC-23/*` | — |
| AC-24 Reference scenarios | In memory (Task 3) and on PostgreSQL (Task 10) | `TestAC24ReferenceScenarios`, `TestAC24AgainstPostgres` | — |
| AC-57 Time zone | Groundwork only: `orgs.time_zone` defaults to Asia/Bangkok (Task 5), checked by `TestCreateOrgMakesABoundaryRoot` | none; no Plan 1 ticket tracks AC-57 | Used for shift times (Plan 4) |
| AC-58 Tenant isolation | Row-level security, composite same-org keys, cross-tenant reads return `ErrNotFound`, for every table (Tasks 5–9) | `TestAC58*`, `*/AC-58/*` | HTTP 404 mapping and permission checks (Plan 2) |

## Not in this plan

- **Plan 2:** HTTP endpoints for organisations, units, tracks or people,
  added together with authentication.
- **Plan 4:** shifts and shift types.
- **Plan 2:** audit events. The writer arrives with authentication,
  because an event needs an actor.
- **Plan 6:** CI and deployment.
