# Vein M1 Plan 3 — Admin Setup Implementation Plan

> **For agentic workers:** implement this plan through the delivery workflow in `.claude/skills/implement/SKILL.md` (the `implement` skill in Claude Code). Each task below becomes one `VEIN-NNN` ticket in `docs/ticket/`, in order, after VEIN-027. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** an Org Admin opens admin home in the browser and completes the
setup checklist: they build the unit tree with its trading boundaries,
define tracks with ordered ranks and shift types, import the staff list
from Excel, add secondary units, invite and deactivate people, give roles
at units, review the rules and set the trade cutoff, the LINE Official
Account and the default language. Each step shows whether it is done, and
any step can be reopened (AC-01 to AC-08).

**Architecture:**
- **Server first, then screens.** Tasks 1–8 add the JSON API the screens
  need, each route in the route table with its access and its contract in
  `openapi.json`, as Plan 2 set up. Tasks 9–13 add the screens, one
  setup step or two per task; Task 14 drives the whole checklist through
  the real server and database.
- **Stores stay by domain.** `org` gains the depth-first unit list, the
  settings and the checklist; `people` the import, the list and
  memberships; new packages `shifttype` (types and which one a code means
  at a unit) and `staffimport` (reading an `.xlsx` list, no database);
  `line` the organisation's channels.
- **Every write is checked and audited where it acts.** Unit and shift-type
  changes need `org.manage` at the unit (and at a new parent or unit);
  people changes need `people.manage` at the person's home, plus the cover
  rule Plan 2 uses for invites when a change can lock someone out;
  settings and the checklist need `org.manage` at the root. Each change
  writes its audit event in its own transaction; an import writes all its
  events in one statement (`audit.RecordAll`).
- **The import is all or nothing.** The file travels as base64 in a JSON
  body on the one route allowed 4 MiB; every row is checked before
  anything is written, and a list with any problem answers every problem
  (the first 200) with its line and column. A valid list of up to 5,000
  people is written with set-based statements in one savepoint.
- **The app.** The setup screens live under `app/(member)/admin`, one
  `page.tsx` per step that renders a screen from `src/screens`; their
  TanStack Query hooks are in `src/api/admin.ts`. No new library: plain
  forms, tables and `<select>`s, Tailwind classes, SVG for colours (the
  CSP refuses inline styles).

**Tech stack:** as Plan 2 (Go 1.25, pgx v5, PostgreSQL 16 or newer;
Next.js 16 static export, React 19, TanStack Query, react-i18next, Tailwind
4, Vitest). New: `github.com/xuri/excelize/v2` v2.11.0 for `.xlsx`
(Task 4), as the roadmap names.

**Read first:**
- Story: [`docs/stories/2026-10-03-vein-m1-design.md`](../stories/2026-10-03-vein-m1-design.md)
  (AC-01 to AC-08, and AC-44 for the rules step).
- Roadmap: [`docs/plans/2026-10-03-vein-m1-roadmap.md`](2026-10-03-vein-m1-roadmap.md).
- Plan 2, whose conventions this plan keeps:
  [`2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md`](2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md),
  and the frontend decision
  [`docs/raw/2026-10-08-frontend-nextjs-decision.md`](../raw/2026-10-08-frontend-nextjs-decision.md).
- `src/server/README.md`: its tenancy rules bind migrations 0011 to 0014,
  and its API rules every handler.
- Standards: `.claude/skills/go-standards/SKILL.md`,
  `.claude/skills/sql-standards/SKILL.md`,
  `.claude/skills/typescript-standards/SKILL.md`.

**Conventions:**
- Run Go commands from `src/server/` and web commands from `src/web/`,
  unless a step says otherwise.
- Database tests need PostgreSQL on `127.0.0.1:55432` as
  `src/server/README.md` says, or `VEIN_TEST_ADMIN_URL` and
  `VEIN_TEST_APP_URL`.
- A test that proves an AC carries its id: `TestAC05…` or a subtest
  `AC-05/…` in Go; a `describe` or `it` title containing `AC-05` in Vitest.
- Every migration is a new file with its pin in `migrationPins`
  (`internal/db/migration_pins_test.go`). The pins below are of the files
  exactly as this plan gives them.
- Every new permitted route gets a case in
  `TestAC58EveryPermittedRouteRefusesAMissingPermissionWith403`
  (`vein023_acceptance_test.go`); the test fails until it has one.
- A task that changes `openapi.json` regenerates the app's types with
  `pnpm gen:api` in `src/web` and commits `src/web/src/api/schema.ts` with
  it, so `pnpm check:api` passes after every task. The generated file is
  not shown here.
- Texts go in both `th.json` and `en.json`; every error code a screen can
  meet has a text in both.
- Commit after every task. Each commit subject starts with the task's
  ticket id, followed by the message the task gives.

**Branch:** the M1 story branch the session assigns. Never commit to
`main`.

**Verification:** every code block below was compiled and run in a
throwaway copy of the repository at VEIN-027's state, task by task, on
PostgreSQL 16 with a scratch database: after Task 8 `go vet ./...` and
`go test -race -count=1 ./...` passed; after each of Tasks 9–13
`pnpm typecheck`, `lint`, `test`, `format:check`, `build` and `check:api`
passed (108 Vitest tests at the end); after Task 14 the whole Go suite
passed again with `-race`. The failing runs of each red step were not
recorded; the expected failures are the compile and import errors the
missing names cause.

---

## Decisions

Under the gate waiver of 2026-10-04 the orchestrator adopts the
recommended answer of each and records it.

| # | Question | Decision | Why |
|---|---|---|---|
| D1 | Do staff IDs match ignoring case, at sign-in and in an import? | **Yes, for A to Z only** (Task 1): a generated key column `lower(staff_id COLLATE "C")` with a unique constraint, and `people.StaffIDKey` in Go. The stored ID keeps the case it was created with. | Staff lists are typed by hand and `n001` versus `N001` would create a second person; a sign-in refused for case is a support call. Lowering only ASCII keeps Thai IDs exact and matches the database whatever its locale. Reversible by one migration (Open questions). |
| D2 | How does the `.xlsx` file reach the API? | **Base64 in a JSON body**, `POST /people/import`, the only route allowed 4 MiB. | Keeps the API JSON-only, so its origin and media-type checks, its error shape and the typed client apply unchanged; a 5,000-row list is far below 3 MiB. A multipart route would need its own parsing and contract. |
| D3 | Import preview? | **No:** all or nothing, with every problem listed by line and column. | The smallest flow that meets AC-05. Running the import again after fixing the file is the preview. |
| D4 | Does an import reactivate or deactivate people? | **No.** It creates and updates; `PUT /people/{id}/active` alone switches people on and off. | A list that omits a person must not lock them out, and a list that names a switched-off person must not let them back in by accident. |
| D5 | Where do LINE's credentials live? | **`line_channels`, a tenant table, one row per organisation** (Task 7): LINE Login channel ID and secret, Messaging API token; the API never answers the secret or the token. The server's `VEIN_LINE_CHANNEL_*` channel stays as the fallback while an organisation has none. | LINE user IDs are per provider, so pushes (Plan 9) need the organisation's own channel (Plan 2's note). Keeping the fallback lets the pilot (Plan 6) run before its LINE account is set up. Encryption at rest is Open questions. |
| D6 | Is a checklist step's state derived from the data or marked? | **Marked** by the Org Admin, in `setup_steps` (Task 8). | "Every step can be reopened" means the admin decides when a step is finished; a derived state (for example "a track exists") could never be reopened and would call a half-built tree done. |
| D7 | The rules step, before the rule engine | **Read-only AC-44 defaults** (Task 13), the cutoff read from the settings. | Rule settings are Plan 7's (AC-41 to AC-46); AC-07 needs the step in the checklist. |
| D8 | Who reads units, tracks and shift types? | **Any member**; writes need `org.manage` at the scope. | Plans 4 and 5 show them to every member (rosters, listings); hiding them now would only be undone. |
| D9 | New web libraries (shadcn/ui, nuqs) | **None.** | The screens are forms and tables; the TypeScript standards add them "once a screen needs them", and none does yet. |

## Carry-overs

| From | Item | Task |
|---|---|---|
| VEIN-025 (left, product question) | A page-level 404 at an address no organisation uses: the app now shows only the notice there. The HTTP status stays 200, since the static pages are the same for every host; the API's 404 is what the app reads. | 9 |
| VEIN-026 (left) | Clear member queries when another person signs in, now that member data exists beyond the session | 9 |
| VEIN-026 (left) | A session-less return from LINE lands on sign-in without its result: the gate now passes `?next=` and sign-in returns there | 9 |
| Plan 2, "Also settled here" | Each organisation's LINE channel from Settings (AC-08) | 7 |
| Found in system design | PostgreSQL refuses a regular expression with a repetition count over 255, so the LINE token's length is a separate check | 7 |
| Found in system design | `TestAC58EveryRouteChecksAccess` sent no body with `PATCH`, so a `PATCH` route answered 415 before its access check | 2 |

---

## Tasks and tickets

| Task | Title | ACs (deferred part → where) | Depends on |
|---|---|---|---|
| 1 | Match staff IDs ignoring case | AC-05 (→ 5, 11) | VEIN-027 |
| 2 | Edit units and tracks over the API | AC-01, AC-02, AC-03 (screens → 10); AC-06 (→ 12) | 1 |
| 3 | Define shift types | AC-04 (screen → 10) | 2 |
| 4 | Read staff lists from Excel | AC-05 (→ 5, 11) | 1 |
| 5 | Import people over the API | AC-05 (→ 6, 11); AC-06 (→ 12) | 3, 4 |
| 6 | Manage people and list role assignments | AC-05 (→ 11); AC-06 (→ 12) | 5 |
| 7 | Store the settings and the LINE channel | AC-08 (→ 9, 13) | 6 |
| 8 | Track the setup checklist | AC-07 (→ 9, 13, 14) | 7 |
| 9 | Open admin home with the checklist | AC-07 (→ 13, 14); AC-08 (→ 13) | 8 |
| 10 | Edit the tree, tracks and shift types in the browser | AC-01, AC-02, AC-03, AC-04 finished | 9 |
| 11 | Import and manage people in the browser | AC-05 finished | 10 |
| 12 | Assign roles in the browser | AC-06 finished | 11 |
| 13 | Show the rules and edit settings in the browser | AC-08 finished; AC-07 (→ 14) | 12 |
| 14 | Prove the setup journey end to end | AC-07 finished | 13 |

Tickets run one at a time, in this order: migrations are numbered in
sequence (0011, 0012, 0013 and 0014 in Tasks 1, 3, 7 and 8), each server
task extends `routes.go`, `errors.go`, `openapi.json` and the access test
the task before changed, and each web task extends `src/api/admin.ts` and
the text files.

---

## File structure

| File | Responsibility | Task |
|---|---|---|
| `src/server/internal/db/migrations/0011_staff_id_case.sql`, `internal/people/people.go`, `internal/auth/store.go` | Staff IDs one whatever their case | 1 |
| `src/server/internal/org/tree.go` | `Tree.Units`, depth first | 2 |
| `src/server/internal/httpapi/structure.go` | Units and tracks over the API | 2 |
| `src/server/internal/db/migrations/0012_shift_types.sql`, `internal/shifttype/shifttype.go`, `internal/httpapi/shifttypes.go` | Shift types | 3 |
| `src/server/internal/staffimport/staffimport.go` | Reading and matching an `.xlsx` staff list | 4 |
| `src/server/internal/people/import.go`, `internal/audit/audit.go` (`RecordAll`), `internal/httpapi/people.go`, `internal/httpapi/api.go` (`route.maxBody`) | The import | 5 |
| `src/server/internal/people/manage.go`, `internal/auth/store.go` (`EndSessions`), `internal/rbac/store.go` (`ListAssignments`), `internal/httpapi/people.go`, `roles.go` | People list, memberships, deactivation; assignment list | 6 |
| `src/server/internal/db/migrations/0013_settings.sql`, `internal/org/settings.go`, `internal/line/channel.go`, `internal/httpapi/settings.go`, `line.go`, `api.go` (`Deps.NewLINE`) | Settings and the organisation's LINE channel | 7 |
| `src/server/internal/db/migrations/0014_setup_steps.sql`, `internal/org/setup.go`, `internal/httpapi/setup.go` | The setup checklist | 8 |
| `src/server/internal/httpapi/routes.go`, `errors.go`, `openapi.json`, `vein023_acceptance_test.go` | Each task's routes, error codes, contract and access case | 2–8 |
| `src/web/src/api/admin.ts` | The setup screens' query hooks | 9–13 |
| `src/web/src/components/Frame.tsx`, `SessionGate.tsx`, `src/web/src/screens/SignInScreen.tsx`, `src/web/src/api/queries.ts`, `src/web/src/i18n/index.ts` | Plan 2 leftovers and the default language | 9 |
| `src/web/app/(member)/admin/**/page.tsx`, `src/web/src/screens/*Screen.tsx` | Admin home and one screen per step | 9–13 |
| `src/web/src/components/AdminPage.tsx`, `UnitSelect.tsx` | Shared setup pieces | 9, 10 |
| `src/web/src/i18n/th.json`, `en.json` | Texts and error codes | 9–13 |
| `src/server/cmd/vein-api/setup_journey_test.go`, `src/server/README.md`, `src/web/README.md` | The end-to-end proof and the docs | 14 |

---

### Task 1: Match staff IDs ignoring case (AC-05 in part)

Staff IDs become one ID whatever the case of their letters A to Z, at
sign-in and, from Task 5, in an import: `n001` and `N001` are one person.
This is the product question in Open questions, answered with the
recommended default and kept in one place so it can be reversed.

- **Key:** `persons.staff_id_key` is a stored generated column,
  `lower(staff_id COLLATE "C")`, which lowers A to Z only, whatever the
  database's locale; `persons_staff_id_key_unique (org_id, staff_id_key)`
  refuses a second ID that differs only in case. `people.StaffIDKey` is the
  same function in Go, and a test compares the two on Thai and accented IDs.
- **Existing rows:** the migration first refuses, with the new constraint's
  name, any organisation that already holds two such IDs, so it fails before
  it changes anything; a test runs it against such data.
- **Sign-in:** `auth.lockCredentials` looks the person up by the key.
- **To reverse it:** a new migration drops `persons_staff_id_key_unique`
  (and the column), and `StaffIDKey` returns its argument; the tests named
  for case would then fail by design and be removed with it.

**Files:**
- Create: `src/server/internal/db/migrations/0011_staff_id_case.sql`
- Modify: `src/server/internal/db/migration_pins_test.go`, `src/server/internal/people/people.go`, `src/server/internal/auth/store.go`
- Test: `src/server/internal/people/staffid_test.go`, `src/server/internal/auth/staffid_case_test.go`, `src/server/internal/people/schema_test.go`

- [ ] **Step 1: Write the failing tests**

Create `src/server/internal/people/staffid_test.go`:

```go
package people_test

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-05: a staff ID matches another that differs only in the case of A to
// Z, so an organisation cannot hold both.
func TestAC05StaffIDsDifferingOnlyInCaseAreOnePerson(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool)
	if err := createThenCommit(t, pool, f.org.ID, f.rn("N001", f.ward5A.ID)); err != nil {
		t.Fatal(err)
	}
	err := createThenCommit(t, pool, f.org.ID, f.rn("n001", f.ward5B.ID))
	if !errors.Is(err, people.ErrDuplicateStaffID) {
		t.Errorf("create n001 beside N001: error = %v, want ErrDuplicateStaffID", err)
	}
	// The staff ID is kept as typed.
	if got := staffIDsOf(t, pool, f.org.ID); len(got) != 1 || got[0] != "N001" {
		t.Errorf("staff IDs = %q, want [N001]", got)
	}
}

// AC-05: StaffIDKey lowers A to Z and nothing else, as the database's
// staff_id_key does, whatever the database's locale.
func TestAC05StaffIDKeyMatchesTheDatabase(t *testing.T) {
	pool := testdb.Admin(t)
	for _, id := range []string{"N001", "n001", "AbC-12", "ÉCOLE", "พยาบาล01", "ǅ", "İ1", "ß"} {
		var want string
		if err := pool.QueryRow(context.Background(), `SELECT lower($1::text COLLATE "C")`, id).Scan(&want); err != nil {
			t.Fatal(err)
		}
		if got := people.StaffIDKey(id); got != want {
			t.Errorf("StaffIDKey(%q) = %q, the database's key is %q", id, got, want)
		}
	}
}

// AC-05: migration 0011 refuses a database where two people of one
// organisation have staff IDs that differ only in case, naming the
// problem, and passes one where none do.
func TestAC05TheCaseMigrationRefusesCaseDuplicates(t *testing.T) {
	app := testdb.New(t)
	f := newFixture(t, app)
	if err := createThenCommit(t, app, f.org.ID, f.rn("N001", f.ward5A.ID)); err != nil {
		t.Fatal(err)
	}
	migration, err := os.ReadFile("../db/migrations/0011_staff_id_case.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, other string
		refused     bool
	}{
		{"a case duplicate", "n001", true},
		{"no duplicate", "N002", false},
	} {
		t.Run("AC-05/"+c.name, func(t *testing.T) {
			ctx := context.Background()
			tx, err := testdb.Admin(t).Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(ctx) }()
			// Back to the schema before 0011, in this transaction only. The
			// row below needs no home unit: replica mode runs no trigger,
			// so no check is queued for the migration's ALTER to trip on.
			for _, sql := range []string{"ALTER TABLE persons DROP COLUMN staff_id_key", "SET LOCAL session_replication_role = replica"} {
				if _, err := tx.Exec(ctx, sql); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO persons (org_id, staff_id, name, track_id, rank_id) VALUES ($1, $2, 'Other', $3, $4)`,
				f.org.ID, c.other, f.nursing.ID, f.nursing.Ranks[0].ID); err != nil {
				t.Fatal(err)
			}
			_, err = tx.Exec(ctx, string(migration), pgx.QueryExecModeSimpleProtocol)
			switch {
			case c.refused && !db.ConstraintViolated(err, "persons_staff_id_key_unique"):
				t.Errorf("migrate with %s beside N001: error = %v, want persons_staff_id_key_unique", c.other, err)
			case !c.refused && err != nil:
				t.Errorf("migrate with %s beside N001: %v", c.other, err)
			}
		})
	}
}
```

Create `src/server/internal/auth/staffid_case_test.go`:

```go
package auth_test

import (
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-09: a person signs in with their staff ID typed in any case of A to Z,
// with their one-time code and then their password.
func TestAC09SignInIgnoresTheCaseOfTheStaffID(t *testing.T) {
	f := newFixture(t, testdb.New(t), "A0001")
	f.staffID = "a0001"
	if _, err := f.withCode(t, f.invite(t, t0), t0); err != nil {
		t.Errorf("sign in as a0001 with A0001's code: %v", err)
	}
}
```

Modify `src/server/internal/people/schema_test.go`:

```diff
diff --git a/src/server/internal/people/schema_test.go b/src/server/internal/people/schema_test.go
index 889a235..c0dfa7a 100644
--- a/src/server/internal/people/schema_test.go
+++ b/src/server/internal/people/schema_test.go
@@ -196,11 +196,11 @@ func TestAC03APersonsRankIsOneOfTheirTracksRanks(t *testing.T) {
 			_, err := tx.Exec(ctx, insertPersonSQL, "N001", "Nurse Bea", f.nursing.ID, rn, f.ward5B.ID)
 			return err
 		}, "23505", "persons_staff_id_unique"},
-		{"staff IDs are case-sensitive", func(t *testing.T, tx pgx.Tx) error {
+		{"AC-05/staff IDs that differ only in case are one staff ID", func(t *testing.T, tx pgx.Tx) error {
 			insertPerson(t, tx, "N001", f.nursing.ID, rn, f.ward5A.ID)
-			insertPerson(t, tx, "n001", f.nursing.ID, rn, f.ward5B.ID)
-			return nil
-		}, "", ""},
+			_, err := tx.Exec(ctx, insertPersonSQL, "n001", "Nurse Bea", f.nursing.ID, rn, f.ward5B.ID)
+			return err
+		}, "23505", "persons_staff_id_key_unique"},
 	}
 	for _, tc := range tests {
 		t.Run(tc.name, func(t *testing.T) {
@@ -550,6 +550,7 @@ func TestPeopleKeysLeadWithTheOrganisation(t *testing.T) {
 		"persons_org_id_fkey: FOREIGN KEY (org_id) REFERENCES orgs(id)",
 		"persons_pkey: PRIMARY KEY (org_id, id)",
 		"persons_rank_in_track: FOREIGN KEY (org_id, track_id, rank_id) REFERENCES ranks(org_id, track_id, id)",
+		"persons_staff_id_key_unique: UNIQUE (org_id, staff_id_key)",
 		"persons_staff_id_unique: UNIQUE (org_id, staff_id)",
 		"persons_track_fk: FOREIGN KEY (org_id, track_id) REFERENCES tracks(org_id, id)",
 	}
```

- [ ] **Step 2: Run them and watch them fail**

Run (in `src/server`): `go test -count=1 -run 'AC05StaffID|AC05TheCase|AC09SignInIgnores' ./internal/people/ ./internal/auth/`

Expected: FAIL; the packages fail to compile: `people.StaffIDKey` does not exist yet.

- [ ] **Step 3: Implement**

Create `src/server/internal/db/migrations/0011_staff_id_case.sql`:

```sql
-- Staff IDs match ignoring the case of ASCII letters (AC-05, AC-09): an
-- import row "n001" updates the person "N001", and "n001" signs that person
-- in. This is the recommended answer to an open product question
-- (Plan 3); this file and people.StaffIDKey are the whole of it, so a later
-- migration that drops persons_staff_id_key_unique, with StaffIDKey
-- returning its argument, reverses it.
--
-- staff_id keeps what the organisation typed. staff_id_key is the form two
-- staff IDs are compared in: staff_id with A to Z lowered and every other
-- character as it is. lower() under the C collation lowers only A to Z, in
-- every database whatever its locale, which people.StaffIDKey matches in
-- Go. Thai has no case.
--
-- A database where two people of one organisation already differ only in
-- case is refused, with a message that says so, rather than with the
-- duplicate-key error the constraint would raise. persons is locked against
-- writes first, so no case duplicate can be added between the check and the
-- constraint.
LOCK TABLE persons IN SHARE ROW EXCLUSIVE MODE;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM public.persons
               GROUP BY org_id, lower(staff_id COLLATE "C") HAVING count(*) > 1) THEN
        RAISE EXCEPTION 'two people of one organisation have staff IDs that differ only in case; change one before migrating'
            USING ERRCODE = 'unique_violation', CONSTRAINT = 'persons_staff_id_key_unique';
    END IF;
END
$$;

ALTER TABLE persons ADD COLUMN staff_id_key text
    GENERATED ALWAYS AS (lower(staff_id COLLATE "C")) STORED;
ALTER TABLE persons ADD CONSTRAINT persons_staff_id_key_unique UNIQUE (org_id, staff_id_key);
```

Modify `src/server/internal/db/migration_pins_test.go`:

```diff
diff --git a/src/server/internal/db/migration_pins_test.go b/src/server/internal/db/migration_pins_test.go
index c0f280e..ec4d462 100644
--- a/src/server/internal/db/migration_pins_test.go
+++ b/src/server/internal/db/migration_pins_test.go
@@ -26,6 +26,7 @@ var migrationPins = map[string]string{
 	"0008_audit.sql":          "c88b5033a42aac499be4f2968c47cb1441f2ee17fe2560d28886e86dc638fd85",
 	"0009_rbac.sql":           "f1eb0722940d21b77aa2d3ddf66963791333314b7879574ca94348f67dbb6d73",
 	"0010_line.sql":           "67ed21dbf2418a2b4884d84aa78c0dd53b544a09305e3d921349823ba846bc84",
+	"0011_staff_id_case.sql":  "6607f5c027dafbafd03b7533ddfbaa88d05508cb92f65dbf4e91a41206eb5812",
 }
 
 func TestEmbeddedMigrationsMatchTheirPins(t *testing.T) {
```

Modify `src/server/internal/people/people.go`:

```diff
diff --git a/src/server/internal/people/people.go b/src/server/internal/people/people.go
index 88e4844..f2dba82 100644
--- a/src/server/internal/people/people.go
+++ b/src/server/internal/people/people.go
@@ -125,6 +125,20 @@ func CleanStaffID(staffID string) (string, error) {
 	return staffID, nil
 }
 
+// StaffIDKey returns the form in which two staff IDs are compared: staffID
+// with the ASCII letters A to Z lowered and every other character as it is,
+// so that N001 and n001 are one person (AC-05) and sign in alike (AC-09).
+// It matches persons.staff_id_key, lower(staff_id COLLATE "C"), from
+// migration 0011, which is unique within an organisation.
+func StaffIDKey(staffID string) string {
+	return strings.Map(func(r rune) rune {
+		if 'A' <= r && r <= 'Z' {
+			return r + ('a' - 'A')
+		}
+		return r
+	}, staffID)
+}
+
 // Create adds a person with their home membership to the organisation tx is
 // scoped to, and returns them as Get does (AC-03, AC-05).
 //
@@ -345,7 +359,7 @@ func get(ctx context.Context, tx pgx.Tx, id string) (Person, error) {
 // the check and the schema came to disagree.
 func writeError(err error) error {
 	switch {
-	case db.ConstraintViolated(err, "persons_staff_id_unique"):
+	case db.ConstraintViolated(err, "persons_staff_id_unique"), db.ConstraintViolated(err, "persons_staff_id_key_unique"):
 		return ErrDuplicateStaffID
 	case db.ConstraintViolated(err, "persons_rank_in_track"):
 		return ErrRankNotInTrack
```

Modify `src/server/internal/auth/store.go`:

```diff
diff --git a/src/server/internal/auth/store.go b/src/server/internal/auth/store.go
index 626935d..6e9ea89 100644
--- a/src/server/internal/auth/store.go
+++ b/src/server/internal/auth/store.go
@@ -336,11 +336,12 @@ func (c credentialsRow) checkLock(h Hasher, secret string, now time.Time) error
 }
 
 // lockCredentials returns, locked until tx ends, the credentials of the
-// active person whose staff ID is staffID, so concurrent attempts are
-// counted one after another. A staff ID that names no active person with
-// credentials returns ErrInvalidCredentials after spending a hash's time on
-// secret, which callers pass through hashable first, and a locked person a
-// *LockedError after spending the same.
+// active person whose staff ID is staffID, compared as people.StaffIDKey
+// compares them, so concurrent attempts are counted one after another. A
+// staff ID that names no active person with credentials returns
+// ErrInvalidCredentials after spending a hash's time on secret, which
+// callers pass through hashable first, and a locked person a *LockedError
+// after spending the same.
 func lockCredentials(ctx context.Context, tx pgx.Tx, h Hasher, staffID, secret string, now time.Time) (credentialsRow, error) {
 	staffID, err := people.CleanStaffID(staffID)
 	if err != nil {
@@ -351,8 +352,8 @@ func lockCredentials(ctx context.Context, tx pgx.Tx, h Hasher, staffID, secret s
 	err = tx.QueryRow(ctx, `
 		SELECT c.person_id::text, c.password_hash, c.code_hash, c.code_expires_at, c.failed_attempts, c.locked_until
 		FROM persons p JOIN credentials c ON c.org_id = p.org_id AND c.person_id = p.id
-		WHERE p.staff_id = $1 AND p.active
-		FOR UPDATE OF c`, staffID,
+		WHERE p.staff_id_key = $1 AND p.active
+		FOR UPDATE OF c`, people.StaffIDKey(staffID),
 	).Scan(&c.personID, &c.passwordHash, &c.codeHash, &c.codeExpiresAt, &c.failed, &c.lockedUntil)
 	if errors.Is(err, pgx.ErrNoRows) {
 		h.Waste(secret)
```

- [ ] **Step 4: Run every check**

Run in `src/server`:

```sh
gofmt -l . && go vet ./...
go test -count=1 ./internal/people/ ./internal/auth/ ./internal/db/
go test -race -count=1 ./...
```

Expected: `gofmt` prints nothing and every command exits 0.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add src/server/internal/people/staffid_test.go \
  src/server/internal/auth/staffid_case_test.go \
  src/server/internal/people/schema_test.go \
  src/server/internal/db/migrations/0011_staff_id_case.sql \
  src/server/internal/db/migration_pins_test.go \
  src/server/internal/people/people.go \
  src/server/internal/auth/store.go
git commit -m "<ticket> feat: match staff IDs ignoring the case of A to Z"
```

---

### Task 2: Edit units and tracks over the API (AC-01, AC-02, AC-03, AC-06 in part)

The unit tree and the tracks, over the JSON API, so the admin screens
(Task 10) can edit them. The stores already exist from Plan 1; this task
adds the routes, their checks and their audit events.

- **Routes:** `GET /units` and `GET /tracks` for any member, since later
  listing screens need the tree and the ranks; `POST /units`,
  `PATCH /units/{id}` and `POST /tracks` need `org.manage`.
- **Scope (AC-06):** adding a unit is checked at its parent; a change at the
  unit and, for a move, at the new parent too; a track at the root.
- **`PATCH /units/{id}`** takes any of `name`, `parentId` and `boundary`
  and changes each one given, in one transaction, with one
  `unit.updated` event holding before and after; an empty body is 400.
- **`org.Tree.Units`** lists the tree depth first from the root, children
  by name, so every screen shows one order.
- The generic access test now sends a body with `PATCH`, as with `POST`
  and `PUT`.

**Files:**
- Create: `src/server/internal/httpapi/structure.go`
- Modify: `src/server/internal/org/tree.go`, `src/server/internal/httpapi/routes.go`, `src/server/internal/httpapi/errors.go`, `src/server/internal/httpapi/openapi.json`
- Test: `src/server/internal/org/tree_units_test.go`, `src/server/internal/httpapi/admin_fixture_test.go`, `src/server/internal/httpapi/structure_test.go`, `src/server/internal/httpapi/roles_test.go`, `src/server/internal/httpapi/vein023_acceptance_test.go`
- Regenerate: `src/web/src/api/schema.ts` (`pnpm gen:api`)

- [ ] **Step 1: Write the failing tests**

Create `src/server/internal/org/tree_units_test.go`:

```go
package org_test

import (
	"slices"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
)

// AC-01: Units lists the whole tree depth first from the root, children by
// name, so a screen can draw it as it stands.
func TestAC01UnitsListsTheTreeDepthFirst(t *testing.T) {
	var got []string
	for _, u := range sampleTree(t).Units() {
		got = append(got, u.ID)
	}
	want := []string{"hospital", "medicine", "ward-3a", "surgery", "ward-5a", "ward-5b", "team-5b1"}
	if !slices.Equal(got, want) {
		t.Errorf("Units = %v, want %v", got, want)
	}
	var none *org.Tree
	if us := none.Units(); us != nil {
		t.Errorf("nil Tree's Units = %v, want nil", us)
	}
}
```

Create `src/server/internal/httpapi/admin_fixture_test.go`:

```go
package httpapi

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// auditEvent is an audit_events row as the admin tests read it.
type auditEvent struct {
	ActorPersonID, Action, TargetType, TargetID, TargetLabel, ScopeUnitID string
	Before, After                                                         map[string]string
}

// events returns the organisation's audit events with action, oldest
// first.
func (f orgFixture) events(t *testing.T, action string) []auditEvent {
	t.Helper()
	var out []auditEvent
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		rows, err := tx.Query(context.Background(), `
			SELECT coalesce(actor_person_id::text, ''), action, target_type, coalesce(target_id::text, ''),
			       target_label, coalesce(scope_unit_id::text, ''), coalesce(before, 'null'), coalesce(after, 'null')
			FROM audit_events WHERE action = $1 ORDER BY occurred_at`, action)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (auditEvent, error) {
			var e auditEvent
			var before, after []byte
			err := row.Scan(&e.ActorPersonID, &e.Action, &e.TargetType, &e.TargetID, &e.TargetLabel, &e.ScopeUnitID, &before, &after)
			if err == nil {
				e.Before, e.After = decodeBody[map[string]string](t, before), decodeBody[map[string]string](t, after)
			}
			return e, err
		})
		return err
	})
	return out
}

// auditCount returns how many audit events the organisation has.
func (f orgFixture) auditCount(t *testing.T) int {
	t.Helper()
	var n int
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), "SELECT count(*) FROM audit_events").Scan(&n)
	})
	return n
}
```

Create `src/server/internal/httpapi/structure_test.go`:

```go
package httpapi

import (
	"net/http"
	"slices"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-01: an Org Admin adds, renames and moves units at any depth; the root
// is the organisation, and every other unit has exactly one parent.
func TestAC01AnOrgAdminEditsTheUnitTree(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	team := decodeBody[unitBody](t, s.admin.mustDo(http.MethodPost, "/api/v1/units",
		map[string]string{"parentId": s.ward.ID, "name": "Team 1"}, http.StatusCreated))
	sub := decodeBody[unitBody](t, s.admin.mustDo(http.MethodPost, "/api/v1/units",
		map[string]string{"parentId": team.ID, "name": "Sub-team"}, http.StatusCreated))
	if team.ParentID != s.ward.ID || sub.ParentID != team.ID || team.Boundary {
		t.Errorf("added %+v and %+v, want Team 1 under Ward 5A and Sub-team under it, neither a boundary", team, sub)
	}
	t.Run("AC-01/rename", func(t *testing.T) {
		got := decodeBody[unitBody](t, s.admin.mustDo(http.MethodPatch, "/api/v1/units/"+team.ID,
			map[string]string{"name": "Step-down Team"}, http.StatusOK))
		if got.Name != "Step-down Team" || got.ParentID != s.ward.ID {
			t.Errorf("renamed = %+v", got)
		}
	})
	t.Run("AC-01/move with its subtree", func(t *testing.T) {
		got := decodeBody[unitBody](t, s.admin.mustDo(http.MethodPatch, "/api/v1/units/"+team.ID,
			map[string]string{"parentId": s.surgery.ID}, http.StatusOK))
		if got.ParentID != s.surgery.ID {
			t.Errorf("moved = %+v, want under Surgery", got)
		}
	})
	t.Run("AC-01/the tree: the root first, every other unit with one parent", func(t *testing.T) {
		units := decodeBody[[]unitBody](t, s.staff.mustDo(http.MethodGet, "/api/v1/units", nil, http.StatusOK))
		if len(units) != 5 || units[0].ID != s.org.RootUnitID || units[0].ParentID != "" || !units[0].Boundary {
			t.Fatalf("units = %+v, want the root first, a boundary with no parent, then 4 more", units)
		}
		parent := map[string]string{}
		for _, u := range units[1:] {
			parent[u.ID] = u.ParentID
		}
		if parent[sub.ID] != team.ID || parent[team.ID] != s.surgery.ID {
			t.Errorf("parents = %v; Sub-team stays under its team, which is under Surgery", parent)
		}
	})
	for _, c := range []struct {
		name, id string
		body     map[string]any
		status   int
		code     string
	}{
		{"AC-01/the root cannot move", s.org.RootUnitID, map[string]any{"parentId": s.ward.ID}, http.StatusConflict, "move_root"},
		{"AC-01/no unit moves under its own subtree", s.surgery.ID, map[string]any{"parentId": s.ward.ID}, http.StatusConflict, "move_cycle"},
		{"AC-01/siblings have different names", team.ID, map[string]any{"name": "Ward 5A"}, http.StatusConflict, "unit_name_taken"},
		{"AC-01/a name needs a visible character", team.ID, map[string]any{"name": " "}, http.StatusUnprocessableEntity, "name_required"},
		{"AC-01/a change names something to change", team.ID, map[string]any{}, http.StatusBadRequest, "bad_request"},
	} {
		t.Run(c.name, func(t *testing.T) {
			before := s.auditCount(t)
			expectError(t, s.admin.do(http.MethodPatch, "/api/v1/units/"+c.id, c.body), c.status, c.code)
			if n := s.auditCount(t); n != before {
				t.Errorf("a refused change wrote %d audit events", n-before)
			}
		})
	}
}

// AC-02: an Org Admin marks and unmarks trading boundaries; the root always
// is one.
func TestAC02AnOrgAdminMarksTradingBoundaries(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	got := decodeBody[unitBody](t, s.admin.mustDo(http.MethodPatch, "/api/v1/units/"+s.surgery.ID,
		map[string]bool{"boundary": true}, http.StatusOK))
	if !got.Boundary {
		t.Errorf("Surgery = %+v, want a boundary", got)
	}
	got = decodeBody[unitBody](t, s.admin.mustDo(http.MethodPatch, "/api/v1/units/"+s.surgery.ID,
		map[string]bool{"boundary": false}, http.StatusOK))
	if got.Boundary {
		t.Errorf("Surgery = %+v, want no boundary", got)
	}
	expectError(t, s.admin.do(http.MethodPatch, "/api/v1/units/"+s.org.RootUnitID, map[string]bool{"boundary": false}),
		http.StatusConflict, "root_boundary")
}

// AC-03: an Org Admin defines a track with ordered ranks; any member reads
// the tracks.
func TestAC03AnOrgAdminDefinesATrackWithOrderedRanks(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	med := decodeBody[trackBody](t, s.admin.mustDo(http.MethodPost, "/api/v1/tracks",
		map[string]any{"name": "Medicine", "ranks": []string{"Intern", "Resident", "Consultant"}}, http.StatusCreated))
	var levels []int
	for _, r := range med.Ranks {
		levels = append(levels, r.Level)
	}
	if med.Name != "Medicine" || !slices.Equal(levels, []int{1, 2, 3}) || med.Ranks[2].Name != "Consultant" {
		t.Errorf("track = %+v, want Medicine with Intern, Resident, Consultant at levels 1 to 3", med)
	}
	tracks := decodeBody[[]trackBody](t, s.staff.mustDo(http.MethodGet, "/api/v1/tracks", nil, http.StatusOK))
	if len(tracks) != 2 || tracks[0].Name != "Medicine" || tracks[1].Name != "Nursing" {
		t.Errorf("tracks = %+v, want Medicine and Nursing", tracks)
	}
	for _, c := range []struct {
		name   string
		body   map[string]any
		status int
		code   string
	}{
		{"AC-03/a track needs a rank", map[string]any{"name": "Pharmacy", "ranks": []string{}}, http.StatusUnprocessableEntity, "no_ranks"},
		{"AC-03/track names differ", map[string]any{"name": "Nursing", "ranks": []string{"RN"}}, http.StatusConflict, "track_name_taken"},
		{"AC-03/rank names differ within a track", map[string]any{"name": "Pharmacy", "ranks": []string{"PH", "PH"}}, http.StatusUnprocessableEntity, "rank_name_repeated"},
	} {
		t.Run(c.name, func(t *testing.T) {
			expectError(t, s.admin.do(http.MethodPost, "/api/v1/tracks", c.body), c.status, c.code)
		})
	}
}

// AC-06: org.manage held at a unit lets its holder edit that unit's subtree
// and nothing above it.
func TestAC06OrgManageAppliesToItsSubtree(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	ed := s.addPerson(t, "E0001", "Editor", s.ward.ID)
	s.assign(t, ed.ID, s.surgery.ID, rbac.RoleRef{CustomID: customRoleID(t, s, "Unit editor", rbac.ManageOrg)})
	c := s.signedIn(t, ed)
	team := decodeBody[unitBody](t, c.mustDo(http.MethodPost, "/api/v1/units",
		map[string]string{"parentId": s.ward.ID, "name": "Team 1"}, http.StatusCreated))
	expectError(t, c.do(http.MethodPost, "/api/v1/units", map[string]string{"parentId": s.org.RootUnitID, "name": "Pharmacy"}),
		http.StatusForbidden, "forbidden")
	expectError(t, c.do(http.MethodPatch, "/api/v1/units/"+team.ID, map[string]string{"parentId": s.org.RootUnitID}),
		http.StatusForbidden, "forbidden")
	expectError(t, c.do(http.MethodPost, "/api/v1/tracks", map[string]any{"name": "Pharmacy", "ranks": []string{"PH"}}),
		http.StatusForbidden, "forbidden")
}

// AC-50: every unit and track change writes an audit event with the values
// before and after.
func TestAC50UnitAndTrackChangesAreAudited(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	team := decodeBody[unitBody](t, s.admin.mustDo(http.MethodPost, "/api/v1/units",
		map[string]string{"parentId": s.ward.ID, "name": "Team 1"}, http.StatusCreated))
	s.admin.mustDo(http.MethodPatch, "/api/v1/units/"+team.ID, map[string]any{"name": "Team One", "boundary": true}, http.StatusOK)
	s.admin.mustDo(http.MethodPost, "/api/v1/tracks", map[string]any{"name": "Medicine", "ranks": []string{"Intern"}}, http.StatusCreated)

	created := s.events(t, "unit.created")
	updated := s.events(t, "unit.updated")
	tracks := s.events(t, "track.created")
	if len(created) != 1 || created[0].ActorPersonID != s.adminID || created[0].TargetID != team.ID ||
		created[0].After["name"] != "Team 1" || created[0].After["parentId"] != s.ward.ID {
		t.Errorf("unit.created = %+v", created)
	}
	if len(updated) != 1 || updated[0].Before["name"] != "Team 1" || updated[0].After["name"] != "Team One" ||
		updated[0].Before["boundary"] != "false" || updated[0].After["boundary"] != "true" {
		t.Errorf("unit.updated = %+v", updated)
	}
	if len(tracks) != 1 || tracks[0].After["ranks"] != `["Intern"]` || tracks[0].ScopeUnitID != s.org.RootUnitID {
		t.Errorf("track.created = %+v", tracks)
	}
}

// AC-58: another organisation's unit reads as missing.
func TestAC58AnotherOrganisationsUnitIsNotFound(t *testing.T) {
	pool := testdb.New(t)
	s := setUpStaffed(t, newOrgFixture(t, pool, nil))
	other := newOrgFixture(t, pool, nil)
	expectError(t, s.admin.do(http.MethodPost, "/api/v1/units", map[string]string{"parentId": other.ward.ID, "name": "X"}),
		http.StatusNotFound, "not_found")
	expectError(t, s.admin.do(http.MethodPatch, "/api/v1/units/"+other.ward.ID, map[string]string{"name": "X"}),
		http.StatusNotFound, "not_found")
	expectError(t, s.admin.do(http.MethodPatch, "/api/v1/units/"+s.ward.ID, map[string]string{"parentId": other.surgery.ID}),
		http.StatusNotFound, "not_found")
}
```

Modify `src/server/internal/httpapi/roles_test.go`:

```diff
diff --git a/src/server/internal/httpapi/roles_test.go b/src/server/internal/httpapi/roles_test.go
index ef7aea0..2e31616 100644
--- a/src/server/internal/httpapi/roles_test.go
+++ b/src/server/internal/httpapi/roles_test.go
@@ -383,7 +383,7 @@ func TestAC58EveryRouteChecksAccess(t *testing.T) {
 	for _, rt := range routes {
 		path := strings.ReplaceAll(rt.path, "{id}", id)
 		var body any
-		if rt.method == http.MethodPost || rt.method == http.MethodPut {
+		if rt.method == http.MethodPost || rt.method == http.MethodPut || rt.method == http.MethodPatch {
 			body = map[string]any{}
 		}
 		if rt.access != public && rt.failTo == "" {
```

Modify `src/server/internal/httpapi/vein023_acceptance_test.go`:

```diff
diff --git a/src/server/internal/httpapi/vein023_acceptance_test.go b/src/server/internal/httpapi/vein023_acceptance_test.go
index 87e9a55..23f7109 100644
--- a/src/server/internal/httpapi/vein023_acceptance_test.go
+++ b/src/server/internal/httpapi/vein023_acceptance_test.go
@@ -411,6 +411,12 @@ func TestAC58EveryPermittedRouteRefusesAMissingPermissionWith403(t *testing.T) {
 				full = strings.ReplaceAll(full, "{id}", as.ID)
 			case "POST /people/{id}/invite":
 				full, body = strings.ReplaceAll(full, "{id}", target.ID), `{}`
+			case "POST /units":
+				body = `{"parentId":"` + a.ward.ID + `","name":"Probe ` + target.StaffID + `"}`
+			case "PATCH /units/{id}":
+				full, body = strings.ReplaceAll(full, "{id}", a.ward.ID), `{"name":"Probe `+target.StaffID+`"}`
+			case "POST /tracks":
+				body = `{"name":"Probe ` + target.StaffID + `","ranks":["R1"]}`
 			default:
 				t.Fatalf("no existing target known for %s: add one to this test", k)
 			}
```

- [ ] **Step 2: Run them and watch them fail**

Run (in `src/server`): `go test -count=1 -run 'AC01|AC02|AC03|AC06OrgManage|AC50UnitAndTrack|AC58AnotherOrganisationsUnit' ./internal/org/ ./internal/httpapi/`

Expected: FAIL; the packages fail to compile: `Tree.Units`, `unitBody` and `trackBody` do not exist yet.

- [ ] **Step 3: Implement**

Modify `src/server/internal/org/tree.go`:

```diff
diff --git a/src/server/internal/org/tree.go b/src/server/internal/org/tree.go
index 30478dd..86d92d8 100644
--- a/src/server/internal/org/tree.go
+++ b/src/server/internal/org/tree.go
@@ -3,8 +3,11 @@
 package org
 
 import (
+	"cmp"
 	"errors"
 	"fmt"
+	"slices"
+	"strings"
 )
 
 // Unit is one node of an organisation's tree: a hospital, department, ward or team.
@@ -193,3 +196,32 @@ func (t *Tree) CheckMove(id, newParentID string) error {
 	}
 	return nil
 }
+
+// Units returns every unit of the tree, depth first from the root, with the
+// children of each unit ordered by name, then by ID. A nil or zero Tree has
+// none.
+func (t *Tree) Units() []Unit {
+	if t == nil || t.rootID == "" {
+		return nil
+	}
+	children := make(map[string][]Unit, len(t.units))
+	for _, u := range t.units {
+		if u.ParentID != "" {
+			children[u.ParentID] = append(children[u.ParentID], u)
+		}
+	}
+	out := make([]Unit, 0, len(t.units))
+	var walk func(u Unit)
+	walk = func(u Unit) {
+		out = append(out, u)
+		kids := children[u.ID]
+		slices.SortFunc(kids, func(a, b Unit) int {
+			return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(a.ID, b.ID))
+		})
+		for _, k := range kids {
+			walk(k)
+		}
+	}
+	walk(t.units[t.rootID])
+	return out
+}
```

Create `src/server/internal/httpapi/structure.go`:

```go
package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// unitBody is a unit as the API shows it; the root has no parentId.
type unitBody struct {
	ID       string `json:"id"`
	ParentID string `json:"parentId,omitempty"`
	Name     string `json:"name"`
	Boundary bool   `json:"boundary"`
}

func unitOf(u org.Unit) unitBody {
	return unitBody{ID: u.ID, ParentID: u.ParentID, Name: u.Name, Boundary: u.Boundary}
}

// listUnits returns the whole unit tree, depth first from the root, to any
// member: every screen that names a unit needs it (AC-01).
func listUnits(c *call) (int, any, error) {
	tree, err := c.loadTree()
	if err != nil {
		return 0, nil, err
	}
	out := []unitBody{}
	for _, u := range tree.Units() {
		out = append(out, unitOf(u))
	}
	return http.StatusOK, out, nil
}

type newUnitBody struct {
	ParentID string `json:"parentId"`
	Name     string `json:"name"`
}

// createUnit adds a unit under a parent, at any depth (AC-01). It needs
// org.manage at the parent.
func createUnit(c *call) (int, any, error) {
	in := c.body.(*newUnitBody)
	if err := c.authorize(in.ParentID); err != nil {
		return 0, nil, err
	}
	u, err := org.AddUnit(c.ctx, c.tx, in.ParentID, in.Name)
	if err != nil {
		return 0, nil, err
	}
	if err := c.record(audit.Event{Action: "unit.created", TargetType: "unit", TargetID: u.ID, TargetLabel: u.Name,
		ScopeUnitID: u.ID, After: unitValues(u)}); err != nil {
		return 0, nil, err
	}
	return http.StatusCreated, unitOf(u), nil
}

// unitChangeBody is a change to a unit: each field set is changed.
type unitChangeBody struct {
	Name     *string `json:"name"`
	ParentID *string `json:"parentId"`
	Boundary *bool   `json:"boundary"`
}

// updateUnit renames a unit, moves it with its subtree, or marks or unmarks
// it as a trading boundary (AC-01, AC-02). It needs org.manage at the unit
// and, for a move, at the new parent too. The changes apply together or not
// at all.
func updateUnit(c *call) (int, any, error) {
	in := c.body.(*unitChangeBody)
	if in.Name == nil && in.ParentID == nil && in.Boundary == nil {
		return 0, nil, errBadRequest
	}
	before, err := org.GetUnit(c.ctx, c.tx, c.r.PathValue("id"))
	if err != nil {
		return 0, nil, err
	}
	if err := c.authorize(before.ID); err != nil {
		return 0, nil, err
	}
	if in.ParentID != nil {
		if err := c.authorize(*in.ParentID); err != nil {
			return 0, nil, err
		}
	}
	if in.Name != nil {
		if err := org.RenameUnit(c.ctx, c.tx, before.ID, *in.Name); err != nil {
			return 0, nil, err
		}
	}
	if in.ParentID != nil {
		if err := org.MoveUnit(c.ctx, c.tx, before.ID, *in.ParentID); err != nil {
			return 0, nil, err
		}
	}
	if in.Boundary != nil {
		if err := org.SetBoundary(c.ctx, c.tx, before.ID, *in.Boundary); err != nil {
			return 0, nil, err
		}
	}
	after, err := org.GetUnit(c.ctx, c.tx, before.ID)
	if err != nil {
		return 0, nil, err
	}
	if err := c.record(audit.Event{Action: "unit.updated", TargetType: "unit", TargetID: after.ID, TargetLabel: after.Name,
		ScopeUnitID: after.ID, Before: unitValues(before), After: unitValues(after)}); err != nil {
		return 0, nil, err
	}
	return http.StatusOK, unitOf(after), nil
}

// unitValues are a unit's fields as an audit event's flat values.
func unitValues(u org.Unit) map[string]string {
	return map[string]string{"name": u.Name, "parentId": u.ParentID, "boundary": strconv.FormatBool(u.Boundary)}
}

// trackBody is a track with its ranks from the lowest (level 1) up.
type trackBody struct {
	ID    string     `json:"id"`
	Name  string     `json:"name"`
	Ranks []rankBody `json:"ranks"`
}

type rankBody struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Level int    `json:"level"`
}

func trackOf(t track.Track) trackBody {
	b := trackBody{ID: t.ID, Name: t.Name, Ranks: []rankBody{}}
	for _, r := range t.Ranks {
		b.Ranks = append(b.Ranks, rankBody{ID: r.ID, Name: r.Name, Level: r.Level})
	}
	return b
}

// listTracks returns the tracks with their ranks, by name, to any member
// (AC-03).
func listTracks(c *call) (int, any, error) {
	tracks, err := track.List(c.ctx, c.tx)
	if err != nil {
		return 0, nil, err
	}
	out := []trackBody{}
	for _, t := range tracks {
		out = append(out, trackOf(t))
	}
	return http.StatusOK, out, nil
}

type newTrackBody struct {
	Name string `json:"name"`
	// Ranks run from the lowest to the highest.
	Ranks []string `json:"ranks"`
}

// createTrack adds a track with its ordered ranks (AC-03). A track applies
// across the organisation, so it needs org.manage at the root.
func createTrack(c *call) (int, any, error) {
	in := c.body.(*newTrackBody)
	root, err := c.root()
	if err != nil {
		return 0, nil, err
	}
	if err := c.authorize(root); err != nil {
		return 0, nil, err
	}
	t, err := track.Create(c.ctx, c.tx, in.Name, in.Ranks)
	if err != nil {
		return 0, nil, err
	}
	names := make([]string, len(t.Ranks))
	for i, r := range t.Ranks {
		names[i] = r.Name
	}
	// The error is ignored because a []string always marshals.
	ranks, _ := json.Marshal(names)
	if err := c.record(audit.Event{Action: "track.created", TargetType: "track", TargetID: t.ID, TargetLabel: t.Name,
		ScopeUnitID: root, After: map[string]string{"name": t.Name, "ranks": string(ranks)}}); err != nil {
		return 0, nil, err
	}
	return http.StatusCreated, trackOf(t), nil
}
```

Modify `src/server/internal/httpapi/routes.go`:

```diff
diff --git a/src/server/internal/httpapi/routes.go b/src/server/internal/httpapi/routes.go
index 2e6d4e0..f793412 100644
--- a/src/server/internal/httpapi/routes.go
+++ b/src/server/internal/httpapi/routes.go
@@ -25,6 +25,11 @@ var routes = []route{
 	{method: http.MethodPost, path: "/api/v1/role-assignments", access: permitted, perm: rbac.ManageRoles, body: bodyOf[newAssignmentBody], handle: assignRole},
 	{method: http.MethodDelete, path: "/api/v1/role-assignments/{id}", access: permitted, perm: rbac.ManageRoles, handle: unassignRole},
 	{method: http.MethodPost, path: "/api/v1/people/{id}/invite", access: permitted, perm: rbac.ManagePeople, handle: invitePerson},
+	{method: http.MethodGet, path: "/api/v1/units", access: member, handle: listUnits},
+	{method: http.MethodPost, path: "/api/v1/units", access: permitted, perm: rbac.ManageOrg, body: bodyOf[newUnitBody], handle: createUnit},
+	{method: http.MethodPatch, path: "/api/v1/units/{id}", access: permitted, perm: rbac.ManageOrg, body: bodyOf[unitChangeBody], handle: updateUnit},
+	{method: http.MethodGet, path: "/api/v1/tracks", access: member, handle: listTracks},
+	{method: http.MethodPost, path: "/api/v1/tracks", access: permitted, perm: rbac.ManageOrg, body: bodyOf[newTrackBody], handle: createTrack},
 	{method: http.MethodPost, path: "/api/v1/line/link", access: member, body: bodyOf[startLinkBody], handle: startLineLink},
 	{method: http.MethodGet, path: "/api/v1/line/callback", access: member, handle: finishLineLink, failTo: lineFailed},
 	{method: http.MethodDelete, path: "/api/v1/line/link", access: member, handle: unlinkLine},
```

Modify `src/server/internal/httpapi/errors.go`:

```diff
diff --git a/src/server/internal/httpapi/errors.go b/src/server/internal/httpapi/errors.go
index e2f9d14..76b9d2d 100644
--- a/src/server/internal/httpapi/errors.go
+++ b/src/server/internal/httpapi/errors.go
@@ -9,7 +9,9 @@ import (
 	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
 	"github.com/ChanatpakornS/Vein/src/server/internal/db"
 	"github.com/ChanatpakornS/Vein/src/server/internal/names"
+	"github.com/ChanatpakornS/Vein/src/server/internal/org"
 	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
+	"github.com/ChanatpakornS/Vein/src/server/internal/track"
 )
 
 // apiError is an error the API answers with a status and a stable code, which
@@ -69,6 +71,13 @@ var refusals = []refusal{
 	{rbac.ErrDuplicateRoleName, &apiError{status: http.StatusConflict, code: "role_name_taken"}},
 	{rbac.ErrAlreadyAssigned, &apiError{status: http.StatusConflict, code: "already_assigned"}},
 	{rbac.ErrLastOrgAdmin, &apiError{status: http.StatusConflict, code: "last_org_admin"}},
+	{org.ErrDuplicateName, &apiError{status: http.StatusConflict, code: "unit_name_taken"}},
+	{org.ErrRootBoundary, &apiError{status: http.StatusConflict, code: "root_boundary"}},
+	{org.ErrMoveRoot, &apiError{status: http.StatusConflict, code: "move_root"}},
+	{org.ErrCycle, &apiError{status: http.StatusConflict, code: "move_cycle"}},
+	{track.ErrNoRanks, &apiError{status: http.StatusUnprocessableEntity, code: "no_ranks"}},
+	{track.ErrDuplicateName, &apiError{status: http.StatusConflict, code: "track_name_taken"}},
+	{track.ErrDuplicateRank, &apiError{status: http.StatusUnprocessableEntity, code: "rank_name_repeated"}},
 	{names.ErrEmpty, &apiError{status: http.StatusUnprocessableEntity, code: "name_required"}},
 	{names.ErrInvalid, &apiError{status: http.StatusUnprocessableEntity, code: "name_invalid"}},
 	{db.ErrNotFound, errNotFound},
```

Modify `src/server/internal/httpapi/openapi.json`:

```diff
diff --git a/src/server/internal/httpapi/openapi.json b/src/server/internal/httpapi/openapi.json
index f6891c8..dab6a6a 100644
--- a/src/server/internal/httpapi/openapi.json
+++ b/src/server/internal/httpapi/openapi.json
@@ -163,6 +163,83 @@
         }
       }
     },
+    "/units": {
+      "get": {
+        "operationId": "listUnits",
+        "x-vein-access": "member",
+        "summary": "The unit tree, depth first from the root, children by name (AC-01)",
+        "responses": {
+          "200": { "description": "The units", "content": { "application/json": { "schema": { "type": "array", "items": { "$ref": "#/components/schemas/Unit" } } } } },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" }
+        }
+      },
+      "post": {
+        "operationId": "createUnit",
+        "x-vein-access": "permitted",
+        "x-vein-permission": "org.manage",
+        "summary": "Add a unit under a parent, at any depth (AC-01); needs org.manage at the parent",
+        "requestBody": { "required": true, "content": { "application/json": { "schema": { "$ref": "#/components/schemas/NewUnit" } } } },
+        "responses": {
+          "201": { "description": "The unit", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Unit" } } } },
+          "400": { "$ref": "#/components/responses/Error" },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" },
+          "404": { "$ref": "#/components/responses/Error" },
+          "409": { "$ref": "#/components/responses/Error" },
+          "413": { "$ref": "#/components/responses/Error" },
+          "422": { "$ref": "#/components/responses/Error" }
+        }
+      }
+    },
+    "/units/{id}": {
+      "patch": {
+        "operationId": "updateUnit",
+        "x-vein-access": "permitted",
+        "x-vein-permission": "org.manage",
+        "summary": "Rename a unit, move it with its subtree, or mark or unmark it as a trading boundary (AC-01, AC-02); needs org.manage at the unit and, to move it, at the new parent. The root cannot move and is always a boundary (409).",
+        "parameters": [{ "name": "id", "in": "path", "required": true, "schema": { "type": "string", "format": "uuid" } }],
+        "requestBody": { "required": true, "content": { "application/json": { "schema": { "$ref": "#/components/schemas/UnitChange" } } } },
+        "responses": {
+          "200": { "description": "The unit", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Unit" } } } },
+          "400": { "$ref": "#/components/responses/Error" },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" },
+          "404": { "$ref": "#/components/responses/Error" },
+          "409": { "$ref": "#/components/responses/Error" },
+          "413": { "$ref": "#/components/responses/Error" },
+          "422": { "$ref": "#/components/responses/Error" }
+        }
+      }
+    },
+    "/tracks": {
+      "get": {
+        "operationId": "listTracks",
+        "x-vein-access": "member",
+        "summary": "The tracks by name, each with its ranks from the lowest (AC-03)",
+        "responses": {
+          "200": { "description": "The tracks", "content": { "application/json": { "schema": { "type": "array", "items": { "$ref": "#/components/schemas/Track" } } } } },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" }
+        }
+      },
+      "post": {
+        "operationId": "createTrack",
+        "x-vein-access": "permitted",
+        "x-vein-permission": "org.manage",
+        "summary": "Add a track with its ranks, lowest first (AC-03); needs org.manage at the root",
+        "requestBody": { "required": true, "content": { "application/json": { "schema": { "$ref": "#/components/schemas/NewTrack" } } } },
+        "responses": {
+          "201": { "description": "The track", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Track" } } } },
+          "400": { "$ref": "#/components/responses/Error" },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" },
+          "409": { "$ref": "#/components/responses/Error" },
+          "413": { "$ref": "#/components/responses/Error" },
+          "422": { "$ref": "#/components/responses/Error" }
+        }
+      }
+    },
     "/line/link": {
       "post": {
         "operationId": "startLineLink",
@@ -328,6 +405,52 @@
         "required": ["code", "expiresAt"],
         "properties": { "code": { "type": "string" }, "expiresAt": { "type": "string", "format": "date-time" } }
       },
+      "Unit": {
+        "type": "object",
+        "required": ["id", "name", "boundary"],
+        "properties": {
+          "id": { "type": "string", "format": "uuid" },
+          "parentId": { "type": "string", "format": "uuid", "description": "Absent for the root" },
+          "name": { "type": "string" },
+          "boundary": { "type": "boolean", "description": "A trading boundary (AC-02); the root always is" }
+        }
+      },
+      "NewUnit": {
+        "type": "object",
+        "required": ["parentId", "name"],
+        "additionalProperties": false,
+        "properties": { "parentId": { "type": "string", "format": "uuid" }, "name": { "type": "string" } }
+      },
+      "UnitChange": {
+        "type": "object",
+        "description": "Each field present is changed; at least one is required.",
+        "additionalProperties": false,
+        "properties": {
+          "name": { "type": "string" },
+          "parentId": { "type": "string", "format": "uuid" },
+          "boundary": { "type": "boolean" }
+        }
+      },
+      "Rank": {
+        "type": "object",
+        "required": ["id", "name", "level"],
+        "properties": { "id": { "type": "string", "format": "uuid" }, "name": { "type": "string" }, "level": { "type": "integer", "minimum": 1 } }
+      },
+      "Track": {
+        "type": "object",
+        "required": ["id", "name", "ranks"],
+        "properties": {
+          "id": { "type": "string", "format": "uuid" },
+          "name": { "type": "string" },
+          "ranks": { "type": "array", "items": { "$ref": "#/components/schemas/Rank" } }
+        }
+      },
+      "NewTrack": {
+        "type": "object",
+        "required": ["name", "ranks"],
+        "additionalProperties": false,
+        "properties": { "name": { "type": "string" }, "ranks": { "type": "array", "items": { "type": "string" }, "minItems": 1 } }
+      },
       "StartLineLink": {
         "type": "object",
         "required": ["consent"],
```

- [ ] **Step 4: Run every check**

Run in `src/server`:

```sh
gofmt -l . && go vet ./...
go test -count=1 ./internal/org/ ./internal/httpapi/
go test -race -count=1 ./...
```

Then in `src/web`: `pnpm gen:api && pnpm check:api && pnpm typecheck && pnpm test`.

Expected: `gofmt` prints nothing and every command exits 0.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add src/server/internal/org/tree_units_test.go \
  src/server/internal/httpapi/admin_fixture_test.go \
  src/server/internal/httpapi/structure_test.go \
  src/server/internal/httpapi/roles_test.go \
  src/server/internal/httpapi/vein023_acceptance_test.go \
  src/server/internal/org/tree.go \
  src/server/internal/httpapi/structure.go \
  src/server/internal/httpapi/routes.go \
  src/server/internal/httpapi/errors.go \
  src/server/internal/httpapi/openapi.json \
  src/web/src/api/schema.ts
git commit -m "<ticket> feat: edit units and tracks over the API"
```

---

### Task 3: Define shift types (AC-04)

Shift types (AC-04): a code, a label, a start time, a length, a colour,
a track and an optional unit. The roster import (Plan 4) maps a code to a
type with `shifttype.Match`.

- **Table:** `shift_types` (migration 0012) stores the start as minutes
  after local midnight and the length in minutes (1 to 1440), so a type may
  cross midnight; a code is unique per track and unit, an
  organisation-wide type counting as one unit (`NULLS NOT DISTINCT`).
- **`Match`:** the nearest unit's type at or above the unit, else the
  organisation-wide one; a type of the root counts as a unit's.
- **API:** `GET /shift-types` for any member; `POST /shift-types` and
  `PUT /shift-types/{id}` (every field) need `org.manage` where the type
  applies, at the root for an organisation-wide type, and where it will
  apply after a change. No delete in M1: Plan 4's roster will reference
  types.

**Files:**
- Create: `src/server/internal/db/migrations/0012_shift_types.sql`, `src/server/internal/shifttype/shifttype.go`, `src/server/internal/httpapi/shifttypes.go`
- Modify: `src/server/internal/db/migration_pins_test.go`, `src/server/internal/httpapi/routes.go`, `src/server/internal/httpapi/errors.go`, `src/server/internal/httpapi/openapi.json`
- Test: `src/server/internal/shifttype/shifttype_test.go`, `src/server/internal/httpapi/admin_qa_helpers_test.go`, `src/server/internal/httpapi/shifttypes_test.go`, `src/server/internal/httpapi/vein023_acceptance_test.go`
- Regenerate: `src/web/src/api/schema.ts` (`pnpm gen:api`)

- [ ] **Step 1: Write the failing tests**

Create `src/server/internal/shifttype/shifttype_test.go`:

```go
package shifttype_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/names"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// fixture is Hospital → Ward 5A, with a Nursing track.
type fixture struct {
	pool    *db.AppPool
	org     org.Org
	ward    org.Unit
	nursing track.Track
}

func newFixture(t *testing.T, pool *db.AppPool) fixture {
	t.Helper()
	ctx := context.Background()
	o, err := org.CreateOrg(ctx, pool, "Hospital")
	if err != nil {
		t.Fatal(err)
	}
	f := fixture{pool: pool, org: o}
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		if f.ward, err = org.AddUnit(ctx, tx, o.RootUnitID, "Ward 5A"); err != nil {
			return err
		}
		f.nursing, err = track.Create(ctx, tx, "Nursing", []string{"RN"})
		return err
	})
	return f
}

// create commits a shift type and returns it, or the refusal.
func (f fixture) create(t *testing.T, in shifttype.Fields) (shifttype.Type, error) {
	t.Helper()
	var st shifttype.Type
	var refused error
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		st, refused = shifttype.Create(context.Background(), tx, in)
		return nil
	})
	return st, refused
}

func (f fixture) morning() shifttype.Fields {
	return shifttype.Fields{Code: "ช", Label: "Morning", Start: 7 * 60, Length: 8 * 60, Colour: "#FFD700", TrackID: f.nursing.ID}
}

// AC-04: an Org Admin defines a shift type with code, label, start time,
// length, colour, track and an optional unit; a type may cross midnight.
func TestAC04ShiftTypesAreStoredAndListed(t *testing.T) {
	f := newFixture(t, testdb.New(t))
	morning, err := f.create(t, f.morning())
	if err != nil {
		t.Fatal(err)
	}
	if morning.Colour != "#ffd700" || morning.UnitID != "" || morning.CrossesMidnight() {
		t.Errorf("morning = %+v, want the colour in lower case, no unit, within the day", morning)
	}
	night, err := f.create(t, shifttype.Fields{Code: "ด", Label: "Night", Start: 20 * 60, Length: 12 * 60, Colour: "#000080",
		TrackID: f.nursing.ID, UnitID: f.ward.ID})
	if err != nil {
		t.Fatal(err)
	}
	if !night.CrossesMidnight() || night.UnitID != f.ward.ID {
		t.Errorf("night = %+v, want it to cross midnight in Ward 5A", night)
	}
	t.Run("AC-04/the same code at a unit stands beside the organisation's", func(t *testing.T) {
		in := f.morning()
		in.UnitID, in.Start = f.ward.ID, 6*60+30
		if _, err := f.create(t, in); err != nil {
			t.Error(err)
		}
	})
	t.Run("AC-04/a code is unique per track and unit", func(t *testing.T) {
		if _, err := f.create(t, f.morning()); !errors.Is(err, shifttype.ErrDuplicateCode) {
			t.Errorf("a second organisation-wide ช = %v, want ErrDuplicateCode", err)
		}
	})
	t.Run("AC-04/update", func(t *testing.T) {
		in := f.morning()
		in.Label, in.Length = "Morning (long)", 12*60
		testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
			got, err := shifttype.Update(context.Background(), tx, morning.ID, in)
			if err == nil && (got.Label != "Morning (long)" || got.Length != 720) {
				t.Errorf("updated = %+v", got)
			}
			return err
		})
	})
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		types, err := shifttype.List(context.Background(), tx)
		if err == nil && len(types) != 3 {
			t.Errorf("List = %+v, want 3 types", types)
		}
		return err
	})
}

// AC-04: a shift type's fields are checked before the database is reached.
func TestAC04ShiftTypeFieldsAreChecked(t *testing.T) {
	f := newFixture(t, testdb.New(t))
	for _, c := range []struct {
		name string
		edit func(*shifttype.Fields)
		want error
	}{
		{"AC-04/an empty code", func(in *shifttype.Fields) { in.Code = " " }, shifttype.ErrInvalidCode},
		{"AC-04/a code of two words", func(in *shifttype.Fields) { in.Code = "a b" }, shifttype.ErrInvalidCode},
		{"AC-04/a code over 16 characters", func(in *shifttype.Fields) { in.Code = "ABCDEFGHIJKLMNOPQ" }, shifttype.ErrInvalidCode},
		{"AC-04/an empty label", func(in *shifttype.Fields) { in.Label = "" }, names.ErrEmpty},
		{"AC-04/a start at 24:00", func(in *shifttype.Fields) { in.Start = 24 * 60 }, shifttype.ErrInvalidStart},
		{"AC-04/no length", func(in *shifttype.Fields) { in.Length = 0 }, shifttype.ErrInvalidLength},
		{"AC-04/longer than a day", func(in *shifttype.Fields) { in.Length = 24*60 + 1 }, shifttype.ErrInvalidLength},
		{"AC-04/a colour by name", func(in *shifttype.Fields) { in.Colour = "gold" }, shifttype.ErrInvalidColour},
		{"AC-04/an unknown track", func(in *shifttype.Fields) { in.TrackID = "6f1c2a52-6a0e-4c47-9d1a-0b5f7f2b1e01" }, db.ErrNotFound},
		{"AC-04/an unknown unit", func(in *shifttype.Fields) { in.UnitID = "6f1c2a52-6a0e-4c47-9d1a-0b5f7f2b1e01" }, db.ErrNotFound},
	} {
		t.Run(c.name, func(t *testing.T) {
			in := f.morning()
			c.edit(&in)
			if _, err := f.create(t, in); !errors.Is(err, c.want) {
				t.Errorf("Create = %v, want %v", err, c.want)
			}
		})
	}
	for clock, want := range map[string]int{"00:00": 0, "07:30": 450, "23:59": 1439} {
		if got, err := shifttype.ParseClock(clock); err != nil || got != want || shifttype.Clock(got) != clock {
			t.Errorf("ParseClock(%q) = %d, %v; want %d", clock, got, err, want)
		}
	}
	for _, bad := range []string{"24:00", "7:30", "07:60", "0730", ""} {
		if _, err := shifttype.ParseClock(bad); !errors.Is(err, shifttype.ErrInvalidStart) {
			t.Errorf("ParseClock(%q) = %v, want ErrInvalidStart", bad, err)
		}
	}
}

// AC-04: a roster's code maps to the type of the nearest unit at or above
// the roster's unit, for the person's track, else to the organisation's.
func TestAC04MatchPicksTheNearestUnitsType(t *testing.T) {
	tree, err := org.NewTree([]org.Unit{
		{ID: "hospital", Name: "Hospital"},
		{ID: "surgery", ParentID: "hospital", Name: "Surgery"},
		{ID: "ward-5a", ParentID: "surgery", Name: "Ward 5A"},
		{ID: "team", ParentID: "ward-5a", Name: "Team"},
		{ID: "ward-3a", ParentID: "hospital", Name: "Ward 3A"},
	})
	if err != nil {
		t.Fatal(err)
	}
	types := []shifttype.Type{
		{ID: "org-wide", Code: "ช", TrackID: "nursing"},
		{ID: "at-root", Code: "บ", TrackID: "nursing", UnitID: "hospital"},
		{ID: "org-wide-b", Code: "บ", TrackID: "nursing"},
		{ID: "surgery", Code: "ช", TrackID: "nursing", UnitID: "surgery"},
		{ID: "ward-5a", Code: "ช", TrackID: "nursing", UnitID: "ward-5a"},
		{ID: "medicine", Code: "ช", TrackID: "medicine"},
	}
	for _, c := range []struct {
		code, track, unit, want string
	}{
		{"ช", "nursing", "ward-5a", "ward-5a"},
		{"ช", "nursing", "team", "ward-5a"},
		{"ช", "nursing", "surgery", "surgery"},
		{"ช", "nursing", "ward-3a", "org-wide"},
		{"ช", "medicine", "ward-5a", "medicine"},
		{"บ", "nursing", "ward-3a", "at-root"},
		{"ด", "nursing", "ward-5a", ""},
		{"ช", "pharmacy", "ward-5a", ""},
	} {
		got, ok := shifttype.Match(tree, types, c.code, c.track, c.unit)
		if ok != (c.want != "") || got.ID != c.want {
			t.Errorf("Match(%s, %s, %s) = %q, %v; want %q", c.code, c.track, c.unit, got.ID, ok, c.want)
		}
	}
}

// AC-58: another organisation's track, unit and shift type read as missing.
func TestAC58AnotherOrganisationsShiftTypeIsNotFound(t *testing.T) {
	pool := testdb.New(t)
	f, other := newFixture(t, pool), newFixture(t, pool)
	theirs, err := other.create(t, other.morning())
	if err != nil {
		t.Fatal(err)
	}
	in := f.morning()
	in.TrackID = other.nursing.ID
	if _, err := f.create(t, in); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("with another organisation's track = %v, want ErrNotFound", err)
	}
	in = f.morning()
	in.UnitID = other.ward.ID
	if _, err := f.create(t, in); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("at another organisation's unit = %v, want ErrNotFound", err)
	}
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		if _, err := shifttype.Get(context.Background(), tx, theirs.ID); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("Get another organisation's type = %v, want ErrNotFound", err)
		}
		if _, err := shifttype.Update(context.Background(), tx, theirs.ID, f.morning()); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("Update another organisation's type = %v, want ErrNotFound", err)
		}
		return nil
	})
}
```

Create `src/server/internal/httpapi/admin_qa_helpers_test.go`:

```go
package httpapi_test

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// shiftType commits an organisation-wide shift type of the organisation's
// track and returns its ID.
func (o rbacOrg) shiftType() string {
	o.t.Helper()
	*o.n++
	var st shifttype.Type
	testdb.InOrg(o.t, o.pool, o.org.ID, func(tx pgx.Tx) error {
		var err error
		st, err = shifttype.Create(context.Background(), tx, shifttype.Fields{Code: fmt.Sprintf("T%d", *o.n), Label: "Probe",
			Start: 7 * 60, Length: 8 * 60, Colour: "#ffd700", TrackID: o.track.ID})
		return err
	})
	return st.ID
}
```

Create `src/server/internal/httpapi/shifttypes_test.go`:

```go
package httpapi

import (
	"net/http"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-04: an Org Admin defines and changes shift types over the API; any
// member reads them.
func TestAC04AnOrgAdminDefinesShiftTypes(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	night := decodeBody[shiftTypeBody](t, s.admin.mustDo(http.MethodPost, "/api/v1/shift-types", map[string]any{
		"code": "ด", "label": "Night", "start": "20:00", "lengthMinutes": 720, "colour": "#000080", "trackId": s.track.ID,
	}, http.StatusCreated))
	if night.ID == "" || night.Start != "20:00" || night.LengthMinutes != 720 || night.UnitID != "" {
		t.Errorf("night = %+v", night)
	}
	ward := decodeBody[shiftTypeBody](t, s.admin.mustDo(http.MethodPost, "/api/v1/shift-types", map[string]any{
		"code": "ด", "label": "Night (5A)", "start": "21:00", "lengthMinutes": 600, "colour": "#000080", "trackId": s.track.ID,
		"unitId": s.ward.ID,
	}, http.StatusCreated))
	changed := decodeBody[shiftTypeBody](t, s.admin.mustDo(http.MethodPut, "/api/v1/shift-types/"+ward.ID, map[string]any{
		"code": "ด", "label": "Night (5A)", "start": "22:00", "lengthMinutes": 600, "colour": "#000080", "trackId": s.track.ID,
		"unitId": s.ward.ID,
	}, http.StatusOK))
	if changed.Start != "22:00" {
		t.Errorf("changed = %+v, want it to start at 22:00", changed)
	}
	types := decodeBody[[]shiftTypeBody](t, s.staff.mustDo(http.MethodGet, "/api/v1/shift-types", nil, http.StatusOK))
	if len(types) != 2 {
		t.Errorf("types = %+v, want 2", types)
	}
	for _, c := range []struct {
		name   string
		body   map[string]any
		status int
		code   string
	}{
		{"AC-04/a code once per track and unit", map[string]any{"code": "ด", "label": "Again", "start": "20:00", "lengthMinutes": 60,
			"colour": "#000080", "trackId": s.track.ID}, http.StatusConflict, "shift_code_taken"},
		{"AC-04/a start time is HH:MM", map[string]any{"code": "บ", "label": "Evening", "start": "25:00", "lengthMinutes": 60,
			"colour": "#000080", "trackId": s.track.ID}, http.StatusUnprocessableEntity, "shift_start_invalid"},
		{"AC-04/a shift lasts at most a day", map[string]any{"code": "บ", "label": "Evening", "start": "16:00", "lengthMinutes": 1441,
			"colour": "#000080", "trackId": s.track.ID}, http.StatusUnprocessableEntity, "shift_length_invalid"},
		{"AC-04/a colour is #rrggbb", map[string]any{"code": "บ", "label": "Evening", "start": "16:00", "lengthMinutes": 480,
			"colour": "blue", "trackId": s.track.ID}, http.StatusUnprocessableEntity, "colour_invalid"},
	} {
		t.Run(c.name, func(t *testing.T) {
			expectError(t, s.admin.do(http.MethodPost, "/api/v1/shift-types", c.body), c.status, c.code)
		})
	}
	t.Run("AC-50/creating and changing a type is audited", func(t *testing.T) {
		created, updated := s.events(t, "shift_type.created"), s.events(t, "shift_type.updated")
		if len(created) != 2 || created[1].After["unitId"] != s.ward.ID || created[0].After["start"] != "20:00" {
			t.Errorf("shift_type.created = %+v", created)
		}
		if len(updated) != 1 || updated[0].Before["start"] != "21:00" || updated[0].After["start"] != "22:00" {
			t.Errorf("shift_type.updated = %+v", updated)
		}
	})
}

// AC-06: org.manage at a unit covers that unit's shift types and no
// organisation-wide one.
func TestAC06ShiftTypesAreManagedWhereTheyApply(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	ed := s.addPerson(t, "E0001", "Editor", s.ward.ID)
	s.assign(t, ed.ID, s.surgery.ID, rbac.RoleRef{CustomID: customRoleID(t, s, "Unit editor", rbac.ManageOrg)})
	c := s.signedIn(t, ed)
	body := map[string]any{"code": "ช", "label": "Morning", "start": "07:00", "lengthMinutes": 480, "colour": "#ffd700",
		"trackId": s.track.ID, "unitId": s.ward.ID}
	mine := decodeBody[shiftTypeBody](t, c.mustDo(http.MethodPost, "/api/v1/shift-types", body, http.StatusCreated))
	delete(body, "unitId")
	expectError(t, c.do(http.MethodPost, "/api/v1/shift-types", body), http.StatusForbidden, "forbidden")
	expectError(t, c.do(http.MethodPut, "/api/v1/shift-types/"+mine.ID, body), http.StatusForbidden, "forbidden")
}

// AC-58: another organisation's shift type, track and unit read as missing.
func TestAC58AnotherOrganisationsShiftTypesAreNotFound(t *testing.T) {
	pool := testdb.New(t)
	s := setUpStaffed(t, newOrgFixture(t, pool, nil))
	other := setUpStaffed(t, newOrgFixture(t, pool, nil))
	theirs := decodeBody[shiftTypeBody](t, other.admin.mustDo(http.MethodPost, "/api/v1/shift-types", map[string]any{
		"code": "ช", "label": "Morning", "start": "07:00", "lengthMinutes": 480, "colour": "#ffd700", "trackId": other.track.ID,
	}, http.StatusCreated))
	mine := map[string]any{"code": "ช", "label": "Morning", "start": "07:00", "lengthMinutes": 480, "colour": "#ffd700", "trackId": s.track.ID}
	expectError(t, s.admin.do(http.MethodPut, "/api/v1/shift-types/"+theirs.ID, mine), http.StatusNotFound, "not_found")
	mine["trackId"] = other.track.ID
	expectError(t, s.admin.do(http.MethodPost, "/api/v1/shift-types", mine), http.StatusNotFound, "not_found")
	mine["trackId"], mine["unitId"] = s.track.ID, other.ward.ID
	expectError(t, s.admin.do(http.MethodPost, "/api/v1/shift-types", mine), http.StatusNotFound, "not_found")
	if got := decodeBody[[]shiftTypeBody](t, s.admin.mustDo(http.MethodGet, "/api/v1/shift-types", nil, http.StatusOK)); len(got) != 0 {
		t.Errorf("shift types = %+v, want none of the other organisation's", got)
	}
}
```

Modify `src/server/internal/httpapi/vein023_acceptance_test.go`:

```diff
diff --git a/src/server/internal/httpapi/vein023_acceptance_test.go b/src/server/internal/httpapi/vein023_acceptance_test.go
index 23f7109..052d3e3 100644
--- a/src/server/internal/httpapi/vein023_acceptance_test.go
+++ b/src/server/internal/httpapi/vein023_acceptance_test.go
@@ -417,6 +417,11 @@ func TestAC58EveryPermittedRouteRefusesAMissingPermissionWith403(t *testing.T) {
 				full, body = strings.ReplaceAll(full, "{id}", a.ward.ID), `{"name":"Probe `+target.StaffID+`"}`
 			case "POST /tracks":
 				body = `{"name":"Probe ` + target.StaffID + `","ranks":["R1"]}`
+			case "POST /shift-types", "PUT /shift-types/{id}":
+				body = `{"code":"P` + target.StaffID + `","label":"Probe","start":"07:00","lengthMinutes":480,"colour":"#ffd700","trackId":"` + a.track.ID + `"}`
+				if method == http.MethodPut {
+					full = strings.ReplaceAll(full, "{id}", a.shiftType())
+				}
 			default:
 				t.Fatalf("no existing target known for %s: add one to this test", k)
 			}
```

- [ ] **Step 2: Run them and watch them fail**

Run (in `src/server`): `go test -count=1 ./internal/shifttype/ ./internal/httpapi/`

Expected: FAIL; the packages fail to compile: package `shifttype` and `shiftTypeBody` do not exist yet.

- [ ] **Step 3: Implement**

Create `src/server/internal/db/migrations/0012_shift_types.sql`:

```sql
-- Shift types (AC-04): what a code in the roster means, such as ช for a
-- morning shift. A type has a code, a label, a start time and a length, a
-- colour, the track whose staff work it, and optionally a unit. Without a
-- unit it applies across the organisation; with one, in that unit and its
-- subtree, where it stands in for an organisation-wide type with the same
-- code (shifttype.Match). The roster import (Plan 4) maps each cell's code to
-- a type this way. This table follows the server README's tenancy rules.
--
-- start_minute is the local time the shift starts, in minutes after
-- midnight in the organisation's time zone (AC-57); length_minutes runs from
-- there, so a type may cross midnight (a night shift starting at 20:00 for
-- 720 minutes ends at 08:00 the next day). code is one word of at most 16
-- characters; shifttype.CleanCode refuses more in Go.
--
-- A code is unique per track and unit, an organisation-wide type counting as
-- one unit (NULLS NOT DISTINCT, PostgreSQL 15 or newer), so a code, a track
-- and a unit name at most one type.
CREATE TABLE shift_types (
    id             uuid NOT NULL DEFAULT gen_random_uuid(),
    org_id         uuid NOT NULL DEFAULT current_org_id() CONSTRAINT shift_types_org_id_fkey REFERENCES orgs (id),
    code           text NOT NULL CONSTRAINT shift_types_code_check CHECK (public.name_has_visible_char(code)),
    label          text NOT NULL CONSTRAINT shift_types_label_check CHECK (public.name_has_visible_char(label)),
    start_minute   integer NOT NULL CONSTRAINT shift_types_start_check CHECK (start_minute BETWEEN 0 AND 1439),
    length_minutes integer NOT NULL CONSTRAINT shift_types_length_check CHECK (length_minutes BETWEEN 1 AND 1440),
    colour         text NOT NULL CONSTRAINT shift_types_colour_format CHECK (colour ~ '^#[0-9a-f]{6}$'),
    track_id       uuid NOT NULL,
    unit_id        uuid,
    created_at     timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT shift_types_pkey PRIMARY KEY (org_id, id),
    CONSTRAINT shift_types_track_fk FOREIGN KEY (org_id, track_id) REFERENCES tracks (org_id, id),
    CONSTRAINT shift_types_unit_fk FOREIGN KEY (org_id, unit_id) REFERENCES units (org_id, id),
    CONSTRAINT shift_types_code_unique UNIQUE NULLS NOT DISTINCT (org_id, track_id, unit_id, code),
    CONSTRAINT shift_types_code_length CHECK (char_length(code) <= 16),
    CONSTRAINT shift_types_label_length CHECK (char_length(label) <= 200)
);

-- What shift_types_unit_fk looks up when a unit is deleted.
CREATE INDEX shift_types_unit ON shift_types (org_id, unit_id);

ALTER TABLE shift_types ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON shift_types
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());
```

Modify `src/server/internal/db/migration_pins_test.go`:

```diff
diff --git a/src/server/internal/db/migration_pins_test.go b/src/server/internal/db/migration_pins_test.go
index ec4d462..6bb3839 100644
--- a/src/server/internal/db/migration_pins_test.go
+++ b/src/server/internal/db/migration_pins_test.go
@@ -27,6 +27,7 @@ var migrationPins = map[string]string{
 	"0009_rbac.sql":           "f1eb0722940d21b77aa2d3ddf66963791333314b7879574ca94348f67dbb6d73",
 	"0010_line.sql":           "67ed21dbf2418a2b4884d84aa78c0dd53b544a09305e3d921349823ba846bc84",
 	"0011_staff_id_case.sql":  "6607f5c027dafbafd03b7533ddfbaa88d05508cb92f65dbf4e91a41206eb5812",
+	"0012_shift_types.sql":    "573f0b5d4ebdca2d7b3a42b73434205509352ee8dc4c405ebb2e865a801510e3",
 }
 
 func TestEmbeddedMigrationsMatchTheirPins(t *testing.T) {
```

Create `src/server/internal/shifttype/shifttype.go`:

```go
// Package shifttype stores the shift types an organisation's rosters use
// (AC-04): what a code such as ช means, when it starts and for how long, in
// which colour it shows, which track works it, and optionally the unit it
// belongs to.
package shifttype

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/names"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
)

// MinutesPerDay is the length of a day, and the longest a shift type lasts.
const MinutesPerDay = 24 * 60

// MaxCodeLength is the most characters a code may have, as
// shift_types_code_length caps it.
const MaxCodeLength = 16

// Type is a shift type.
type Type struct {
	ID    string
	Code  string
	Label string
	// Start is the local time the shift starts, in minutes after midnight in
	// the organisation's time zone.
	Start int
	// Length is how long the shift lasts, in minutes; Start plus Length may
	// pass midnight.
	Length int
	// Colour is #rrggbb, in lower case.
	Colour  string
	TrackID string
	// UnitID is the unit the type belongs to, or empty for one that applies
	// across the organisation.
	UnitID string
}

// CrossesMidnight reports whether the shift ends on the day after it starts.
func (t Type) CrossesMidnight() bool { return t.Start+t.Length > MinutesPerDay }

// Fields are what Create and Update set.
type Fields struct {
	Code, Label   string
	Start, Length int
	Colour        string
	TrackID       string
	UnitID        string // empty: across the organisation
}

// Errors returned by the store, besides db.ErrNotFound and the name errors
// for a label.
var (
	ErrInvalidCode   = errors.New("a code is one word of 1 to 16 visible characters")
	ErrInvalidStart  = errors.New("a start time is HH:MM, from 00:00 to 23:59")
	ErrInvalidLength = errors.New("a shift lasts from 1 minute to 24 hours")
	ErrInvalidColour = errors.New("a colour is #rrggbb")
	ErrDuplicateCode = errors.New("another shift type of the track and unit has this code")
)

var (
	colourFormat = regexp.MustCompile(`^#[0-9a-f]{6}$`)
	clockFormat  = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)
)

// ParseClock returns the minutes after midnight of a time written HH:MM, or
// ErrInvalidStart.
func ParseClock(s string) (int, error) {
	if !clockFormat.MatchString(s) {
		return 0, ErrInvalidStart
	}
	return int(s[0]-'0')*600 + int(s[1]-'0')*60 + int(s[3]-'0')*10 + int(s[4]-'0'), nil
}

// Clock returns minutes after midnight written HH:MM.
func Clock(minutes int) string { return fmt.Sprintf("%02d:%02d", minutes/60, minutes%60) }

// CleanCode returns code trimmed as a name is, or ErrInvalidCode if nothing
// is left, it is longer than MaxCodeLength characters, or a character of it
// is not visible (see names.Visible).
func CleanCode(code string) (string, error) {
	if !utf8.ValidString(code) {
		return "", ErrInvalidCode
	}
	code = names.Trim(code)
	if code == "" || utf8.RuneCountInString(code) > MaxCodeLength {
		return "", ErrInvalidCode
	}
	for _, r := range code {
		if !names.Visible(r) {
			return "", ErrInvalidCode
		}
	}
	return code, nil
}

// clean checks and cleans f, before the database is reached.
func clean(f Fields) (Fields, error) {
	var err error
	if f.Code, err = CleanCode(f.Code); err != nil {
		return Fields{}, err
	}
	if f.Label, err = names.Clean(f.Label); err != nil {
		return Fields{}, err
	}
	if f.Start < 0 || f.Start >= MinutesPerDay {
		return Fields{}, ErrInvalidStart
	}
	if f.Length < 1 || f.Length > MinutesPerDay {
		return Fields{}, ErrInvalidLength
	}
	f.Colour = strings.ToLower(f.Colour)
	if !colourFormat.MatchString(f.Colour) {
		return Fields{}, ErrInvalidColour
	}
	if err := db.CheckID(f.TrackID); err != nil {
		return Fields{}, fmt.Errorf("track: %w", err)
	}
	if f.UnitID != "" {
		if err := db.CheckID(f.UnitID); err != nil {
			return Fields{}, fmt.Errorf("unit: %w", err)
		}
	}
	return f, nil
}

const columns = "id::text, code, label, start_minute, length_minutes, colour, track_id::text, coalesce(unit_id::text, '')"

func scan(row pgx.Row) (Type, error) {
	var t Type
	err := row.Scan(&t.ID, &t.Code, &t.Label, &t.Start, &t.Length, &t.Colour, &t.TrackID, &t.UnitID)
	return t, err
}

// Create adds a shift type to the organisation tx is scoped to (AC-04). A
// track or unit that is not the organisation's returns an error wrapping
// db.ErrNotFound; a code the track already has at the same unit, or across
// the organisation when f has no unit, one wrapping ErrDuplicateCode. It
// writes in a savepoint, so a refusal leaves tx usable.
func Create(ctx context.Context, tx pgx.Tx, f Fields) (Type, error) {
	f, err := clean(f)
	if err != nil {
		return Type{}, fmt.Errorf("create shift type: %w", err)
	}
	var t Type
	err = db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		var err error
		t, err = scan(sp.QueryRow(ctx, `
			INSERT INTO shift_types (code, label, start_minute, length_minutes, colour, track_id, unit_id)
			VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, '')::uuid) RETURNING `+columns,
			f.Code, f.Label, f.Start, f.Length, f.Colour, f.TrackID, f.UnitID))
		return writeError(err)
	})
	if err != nil {
		return Type{}, fmt.Errorf("create shift type: %w", err)
	}
	return t, nil
}

// Update sets every field of shift type id to f, with Create's checks and
// refusals; a type that is not the organisation's returns an error wrapping
// db.ErrNotFound.
func Update(ctx context.Context, tx pgx.Tx, id string, f Fields) (Type, error) {
	if err := db.CheckID(id); err != nil {
		return Type{}, fmt.Errorf("update shift type: %w", err)
	}
	f, err := clean(f)
	if err != nil {
		return Type{}, fmt.Errorf("update shift type: %w", err)
	}
	var t Type
	err = db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		var err error
		t, err = scan(sp.QueryRow(ctx, `
			UPDATE shift_types SET code = $2, label = $3, start_minute = $4, length_minutes = $5, colour = $6,
			       track_id = $7, unit_id = NULLIF($8, '')::uuid
			WHERE id = $1 RETURNING `+columns,
			id, f.Code, f.Label, f.Start, f.Length, f.Colour, f.TrackID, f.UnitID))
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("shift type %q: %w", id, db.ErrNotFound)
		}
		return writeError(err)
	})
	if err != nil {
		return Type{}, fmt.Errorf("update shift type: %w", err)
	}
	return t, nil
}

// Get returns shift type id of the organisation tx is scoped to, or an
// error wrapping db.ErrNotFound.
func Get(ctx context.Context, tx pgx.Tx, id string) (Type, error) {
	if err := db.CheckID(id); err != nil {
		return Type{}, fmt.Errorf("shift type: %w", err)
	}
	t, err := scan(tx.QueryRow(ctx, "SELECT "+columns+" FROM shift_types WHERE id = $1", id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Type{}, fmt.Errorf("shift type %q: %w", id, db.ErrNotFound)
	}
	if err != nil {
		return Type{}, fmt.Errorf("get shift type: %w", err)
	}
	return t, nil
}

// List returns the organisation's shift types by code, then start, then ID.
func List(ctx context.Context, tx pgx.Tx) ([]Type, error) {
	rows, err := tx.Query(ctx, "SELECT "+columns+" FROM shift_types ORDER BY code, start_minute, id")
	if err != nil {
		return nil, fmt.Errorf("list shift types: %w", err)
	}
	types, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Type, error) { return scan(row) })
	if err != nil {
		return nil, fmt.Errorf("list shift types: %w", err)
	}
	return types, nil
}

// Match returns the type a roster of unit unitID means by code for a person
// of track trackID (AC-04): of the track's types with that code, the one of
// the nearest unit at or above unitID, or else the organisation-wide one. A
// type of a unit that is not unitID or one of its ancestors does not match.
func Match(tree *org.Tree, types []Type, code, trackID, unitID string) (Type, bool) {
	var best Type
	bestDepth, found := -1, false
	for _, t := range types {
		if t.Code != code || t.TrackID != trackID {
			continue
		}
		depth := 0 // an organisation-wide type ranks with the root
		if t.UnitID != "" {
			inside, err := tree.Contains(t.UnitID, unitID)
			if err != nil || !inside {
				continue
			}
			if depth, err = tree.Depth(t.UnitID); err != nil {
				continue
			}
			depth++ // a type of the root still beats an organisation-wide one
		}
		if depth > bestDepth {
			best, bestDepth, found = t, depth, true
		}
	}
	return best, found
}

// writeError returns the package's error for a write the table's
// constraints refused, nil for nil, and err itself otherwise, which callers
// log and never show.
func writeError(err error) error {
	switch {
	case err == nil:
		return nil
	case db.ConstraintViolated(err, "shift_types_code_unique"):
		return ErrDuplicateCode
	case db.ConstraintViolated(err, "shift_types_track_fk"):
		return fmt.Errorf("track: %w", db.ErrNotFound)
	case db.ConstraintViolated(err, "shift_types_unit_fk"):
		return fmt.Errorf("unit: %w", db.ErrNotFound)
	case db.ConstraintViolated(err, "shift_types_org_id_fkey"):
		return fmt.Errorf("organisation: %w", db.ErrNotFound)
	}
	return err
}
```

Create `src/server/internal/httpapi/shifttypes.go`:

```go
package httpapi

import (
	"net/http"
	"strconv"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
)

// shiftTypeBody is a shift type as the API shows and takes it (AC-04). start
// is the local time HH:MM; unitId is absent for a type that applies across
// the organisation.
type shiftTypeBody struct {
	ID            string `json:"id,omitempty"`
	Code          string `json:"code"`
	Label         string `json:"label"`
	Start         string `json:"start"`
	LengthMinutes int    `json:"lengthMinutes"`
	Colour        string `json:"colour"`
	TrackID       string `json:"trackId"`
	UnitID        string `json:"unitId,omitempty"`
}

func shiftTypeOf(t shifttype.Type) shiftTypeBody {
	return shiftTypeBody{ID: t.ID, Code: t.Code, Label: t.Label, Start: shifttype.Clock(t.Start), LengthMinutes: t.Length,
		Colour: t.Colour, TrackID: t.TrackID, UnitID: t.UnitID}
}

// fields returns b as the store takes it.
func (b shiftTypeBody) fields() (shifttype.Fields, error) {
	start, err := shifttype.ParseClock(b.Start)
	if err != nil {
		return shifttype.Fields{}, err
	}
	return shifttype.Fields{Code: b.Code, Label: b.Label, Start: start, Length: b.LengthMinutes, Colour: b.Colour,
		TrackID: b.TrackID, UnitID: b.UnitID}, nil
}

// listShiftTypes returns every shift type to any member: the roster and the
// listing views show them.
func listShiftTypes(c *call) (int, any, error) {
	types, err := shifttype.List(c.ctx, c.tx)
	if err != nil {
		return 0, nil, err
	}
	out := []shiftTypeBody{}
	for _, t := range types {
		out = append(out, shiftTypeOf(t))
	}
	return http.StatusOK, out, nil
}

// createShiftType adds a shift type (AC-04). It needs org.manage at its unit,
// or at the root for one that applies across the organisation.
func createShiftType(c *call) (int, any, error) {
	in := c.body.(*shiftTypeBody)
	if err := c.authorizeTypeUnit(in.UnitID); err != nil {
		return 0, nil, err
	}
	f, err := in.fields()
	if err != nil {
		return 0, nil, err
	}
	t, err := shifttype.Create(c.ctx, c.tx, f)
	if err != nil {
		return 0, nil, err
	}
	if err := c.record(audit.Event{Action: "shift_type.created", TargetType: "shift_type", TargetID: t.ID,
		TargetLabel: t.Code + " " + t.Label, ScopeUnitID: t.UnitID, After: shiftTypeValues(t)}); err != nil {
		return 0, nil, err
	}
	return http.StatusCreated, shiftTypeOf(t), nil
}

// updateShiftType changes every field of a shift type. It needs org.manage
// where the type applies now and where it will apply.
func updateShiftType(c *call) (int, any, error) {
	in := c.body.(*shiftTypeBody)
	before, err := shifttype.Get(c.ctx, c.tx, c.r.PathValue("id"))
	if err != nil {
		return 0, nil, err
	}
	if err := c.authorizeTypeUnit(before.UnitID); err != nil {
		return 0, nil, err
	}
	if err := c.authorizeTypeUnit(in.UnitID); err != nil {
		return 0, nil, err
	}
	f, err := in.fields()
	if err != nil {
		return 0, nil, err
	}
	after, err := shifttype.Update(c.ctx, c.tx, before.ID, f)
	if err != nil {
		return 0, nil, err
	}
	if err := c.record(audit.Event{Action: "shift_type.updated", TargetType: "shift_type", TargetID: after.ID,
		TargetLabel: after.Code + " " + after.Label, ScopeUnitID: after.UnitID,
		Before: shiftTypeValues(before), After: shiftTypeValues(after)}); err != nil {
		return 0, nil, err
	}
	return http.StatusOK, shiftTypeOf(after), nil
}

// authorizeTypeUnit authorizes the call at unitID, or at the root when a
// type has no unit.
func (c *call) authorizeTypeUnit(unitID string) error {
	if unitID == "" {
		root, err := c.root()
		if err != nil {
			return err
		}
		unitID = root
	}
	return c.authorize(unitID)
}

// shiftTypeValues are a shift type's fields as an audit event's flat values.
func shiftTypeValues(t shifttype.Type) map[string]string {
	return map[string]string{"code": t.Code, "label": t.Label, "start": shifttype.Clock(t.Start),
		"lengthMinutes": strconv.Itoa(t.Length), "colour": t.Colour, "trackId": t.TrackID, "unitId": t.UnitID}
}
```

Modify `src/server/internal/httpapi/routes.go`:

```diff
diff --git a/src/server/internal/httpapi/routes.go b/src/server/internal/httpapi/routes.go
index f793412..0423d2c 100644
--- a/src/server/internal/httpapi/routes.go
+++ b/src/server/internal/httpapi/routes.go
@@ -30,6 +30,9 @@ var routes = []route{
 	{method: http.MethodPatch, path: "/api/v1/units/{id}", access: permitted, perm: rbac.ManageOrg, body: bodyOf[unitChangeBody], handle: updateUnit},
 	{method: http.MethodGet, path: "/api/v1/tracks", access: member, handle: listTracks},
 	{method: http.MethodPost, path: "/api/v1/tracks", access: permitted, perm: rbac.ManageOrg, body: bodyOf[newTrackBody], handle: createTrack},
+	{method: http.MethodGet, path: "/api/v1/shift-types", access: member, handle: listShiftTypes},
+	{method: http.MethodPost, path: "/api/v1/shift-types", access: permitted, perm: rbac.ManageOrg, body: bodyOf[shiftTypeBody], handle: createShiftType},
+	{method: http.MethodPut, path: "/api/v1/shift-types/{id}", access: permitted, perm: rbac.ManageOrg, body: bodyOf[shiftTypeBody], handle: updateShiftType},
 	{method: http.MethodPost, path: "/api/v1/line/link", access: member, body: bodyOf[startLinkBody], handle: startLineLink},
 	{method: http.MethodGet, path: "/api/v1/line/callback", access: member, handle: finishLineLink, failTo: lineFailed},
 	{method: http.MethodDelete, path: "/api/v1/line/link", access: member, handle: unlinkLine},
```

Modify `src/server/internal/httpapi/errors.go`:

```diff
diff --git a/src/server/internal/httpapi/errors.go b/src/server/internal/httpapi/errors.go
index 76b9d2d..d79d70e 100644
--- a/src/server/internal/httpapi/errors.go
+++ b/src/server/internal/httpapi/errors.go
@@ -11,6 +11,7 @@ import (
 	"github.com/ChanatpakornS/Vein/src/server/internal/names"
 	"github.com/ChanatpakornS/Vein/src/server/internal/org"
 	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
+	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
 	"github.com/ChanatpakornS/Vein/src/server/internal/track"
 )
 
@@ -78,6 +79,12 @@ var refusals = []refusal{
 	{track.ErrNoRanks, &apiError{status: http.StatusUnprocessableEntity, code: "no_ranks"}},
 	{track.ErrDuplicateName, &apiError{status: http.StatusConflict, code: "track_name_taken"}},
 	{track.ErrDuplicateRank, &apiError{status: http.StatusUnprocessableEntity, code: "rank_name_repeated"}},
+	{shifttype.ErrInvalidCode, &apiError{status: http.StatusUnprocessableEntity, code: "shift_code_invalid",
+		params: map[string]any{"max": shifttype.MaxCodeLength}}},
+	{shifttype.ErrInvalidStart, &apiError{status: http.StatusUnprocessableEntity, code: "shift_start_invalid"}},
+	{shifttype.ErrInvalidLength, &apiError{status: http.StatusUnprocessableEntity, code: "shift_length_invalid"}},
+	{shifttype.ErrInvalidColour, &apiError{status: http.StatusUnprocessableEntity, code: "colour_invalid"}},
+	{shifttype.ErrDuplicateCode, &apiError{status: http.StatusConflict, code: "shift_code_taken"}},
 	{names.ErrEmpty, &apiError{status: http.StatusUnprocessableEntity, code: "name_required"}},
 	{names.ErrInvalid, &apiError{status: http.StatusUnprocessableEntity, code: "name_invalid"}},
 	{db.ErrNotFound, errNotFound},
```

Modify `src/server/internal/httpapi/openapi.json`:

```diff
diff --git a/src/server/internal/httpapi/openapi.json b/src/server/internal/httpapi/openapi.json
index dab6a6a..343df41 100644
--- a/src/server/internal/httpapi/openapi.json
+++ b/src/server/internal/httpapi/openapi.json
@@ -240,6 +240,55 @@
         }
       }
     },
+    "/shift-types": {
+      "get": {
+        "operationId": "listShiftTypes",
+        "x-vein-access": "member",
+        "summary": "The shift types, by code (AC-04)",
+        "responses": {
+          "200": { "description": "The shift types", "content": { "application/json": { "schema": { "type": "array", "items": { "$ref": "#/components/schemas/ShiftType" } } } } },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" }
+        }
+      },
+      "post": {
+        "operationId": "createShiftType",
+        "x-vein-access": "permitted",
+        "x-vein-permission": "org.manage",
+        "summary": "Add a shift type (AC-04); needs org.manage at its unit, or at the root when it has none. A code is unique per track and unit.",
+        "requestBody": { "required": true, "content": { "application/json": { "schema": { "$ref": "#/components/schemas/ShiftType" } } } },
+        "responses": {
+          "201": { "description": "The shift type", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/ShiftType" } } } },
+          "400": { "$ref": "#/components/responses/Error" },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" },
+          "404": { "$ref": "#/components/responses/Error" },
+          "409": { "$ref": "#/components/responses/Error" },
+          "413": { "$ref": "#/components/responses/Error" },
+          "422": { "$ref": "#/components/responses/Error" }
+        }
+      }
+    },
+    "/shift-types/{id}": {
+      "put": {
+        "operationId": "updateShiftType",
+        "x-vein-access": "permitted",
+        "x-vein-permission": "org.manage",
+        "summary": "Change every field of a shift type (AC-04); needs org.manage where it applies and where it will apply",
+        "parameters": [{ "name": "id", "in": "path", "required": true, "schema": { "type": "string", "format": "uuid" } }],
+        "requestBody": { "required": true, "content": { "application/json": { "schema": { "$ref": "#/components/schemas/ShiftType" } } } },
+        "responses": {
+          "200": { "description": "The shift type", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/ShiftType" } } } },
+          "400": { "$ref": "#/components/responses/Error" },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" },
+          "404": { "$ref": "#/components/responses/Error" },
+          "409": { "$ref": "#/components/responses/Error" },
+          "413": { "$ref": "#/components/responses/Error" },
+          "422": { "$ref": "#/components/responses/Error" }
+        }
+      }
+    },
     "/line/link": {
       "post": {
         "operationId": "startLineLink",
@@ -451,6 +500,21 @@
         "additionalProperties": false,
         "properties": { "name": { "type": "string" }, "ranks": { "type": "array", "items": { "type": "string" }, "minItems": 1 } }
       },
+      "ShiftType": {
+        "type": "object",
+        "required": ["code", "label", "start", "lengthMinutes", "colour", "trackId"],
+        "additionalProperties": false,
+        "properties": {
+          "id": { "type": "string", "format": "uuid", "description": "Set in responses; ignored in requests" },
+          "code": { "type": "string", "maxLength": 16 },
+          "label": { "type": "string" },
+          "start": { "type": "string", "pattern": "^([01][0-9]|2[0-3]):[0-5][0-9]$", "description": "Local start time in the organisation's time zone" },
+          "lengthMinutes": { "type": "integer", "minimum": 1, "maximum": 1440, "description": "May run past midnight" },
+          "colour": { "type": "string", "pattern": "^#[0-9a-fA-F]{6}$" },
+          "trackId": { "type": "string", "format": "uuid" },
+          "unitId": { "type": "string", "format": "uuid", "description": "Absent for a type that applies across the organisation" }
+        }
+      },
       "StartLineLink": {
         "type": "object",
         "required": ["consent"],
```

- [ ] **Step 4: Run every check**

Run in `src/server`:

```sh
gofmt -l . && go vet ./...
go test -count=1 ./internal/shifttype/ ./internal/httpapi/ ./internal/db/
go test -race -count=1 ./...
```

Then in `src/web`: `pnpm gen:api && pnpm check:api && pnpm typecheck && pnpm test`.

Expected: `gofmt` prints nothing and every command exits 0.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add src/server/internal/shifttype/shifttype_test.go \
  src/server/internal/httpapi/admin_qa_helpers_test.go \
  src/server/internal/httpapi/shifttypes_test.go \
  src/server/internal/httpapi/vein023_acceptance_test.go \
  src/server/internal/db/migrations/0012_shift_types.sql \
  src/server/internal/db/migration_pins_test.go \
  src/server/internal/shifttype/shifttype.go \
  src/server/internal/httpapi/shifttypes.go \
  src/server/internal/httpapi/routes.go \
  src/server/internal/httpapi/errors.go \
  src/server/internal/httpapi/openapi.json \
  src/web/src/api/schema.ts
git commit -m "<ticket> feat: define shift types"
```

---

### Task 4: Read staff lists from Excel (AC-05 in part)

The pure half of the import: read an `.xlsx` staff list and match its
tracks, ranks and units, with no database.

- **Layout:** the first sheet; a header row; then staff ID, name, track,
  rank and home unit in columns A to E. Blank rows are skipped. At most
  `MaxRows` (5,000) people; excelize's unzip limits are 64 MiB, so a small
  file cannot expand without bound.
- **`Resolve`** returns the people to write or every problem, each with its
  line, column and code: a missing or invalid staff ID or name, a staff ID
  on two lines (compared by `StaffIDKey`), an unknown track, a rank not in
  the row's track, and a home unit that no unit or more than one unit
  names. A unit is named by its name or by a path ending in it, such as
  `Medicine / Ward 5`.

**Files:**
- Create: `src/server/internal/staffimport/staffimport.go`
- Modify: `src/server/go.mod`, `src/server/go.sum`
- Test: `src/server/internal/staffimport/staffimport_test.go`

- [ ] **Step 1: Add the dependency**

Run: `go get github.com/xuri/excelize/v2@v2.11.0 && go mod tidy`; expected `go.mod` and `go.sum` changes are in Step 3.

- [ ] **Step 2: Write the failing tests**

Create `src/server/internal/staffimport/staffimport_test.go`:

```go
package staffimport_test

import (
	"bytes"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/staffimport"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// workbook returns an .xlsx file whose first sheet holds rows.
func workbook(t *testing.T, rows ...[]any) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	for i, r := range rows {
		if err := f.SetSheetRow("Sheet1", fmt.Sprintf("A%d", i+1), &r); err != nil {
			t.Fatal(err)
		}
	}
	var b bytes.Buffer
	if err := f.Write(&b); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

var header = []any{"Staff ID", "Name", "Track", "Rank", "Home unit"}

// AC-05: the staff list is read from the first sheet, after its header, one
// person per row, skipping blank rows.
func TestAC05ReadTakesOnePersonPerRow(t *testing.T) {
	rows, err := staffimport.Read(bytes.NewReader(workbook(t,
		header,
		[]any{"N001", "Ann", "Nursing", "RN", "Ward 5A"},
		[]any{},
		[]any{1002, " Bea ", "Nursing", "PN", "Surgery / Ward 5B"},
	)))
	if err != nil {
		t.Fatal(err)
	}
	want := []staffimport.Row{
		{Line: 2, StaffID: "N001", Name: "Ann", Track: "Nursing", Rank: "RN", HomeUnit: "Ward 5A"},
		{Line: 4, StaffID: "1002", Name: " Bea ", Track: "Nursing", Rank: "PN", HomeUnit: "Surgery / Ward 5B"},
	}
	if !reflect.DeepEqual(rows, want) {
		t.Errorf("rows = %+v, want %+v", rows, want)
	}
}

// AC-05: a file that is not a workbook, lists no one or lists too many is
// refused whole.
func TestAC05ReadRefusesWhatIsNotAStaffList(t *testing.T) {
	many := [][]any{header}
	for i := range staffimport.MaxRows + 1 {
		many = append(many, []any{fmt.Sprintf("N%05d", i), "Name", "Nursing", "RN", "Ward 5A"})
	}
	for _, c := range []struct {
		name string
		file []byte
		want error
	}{
		{"AC-05/not a workbook", []byte("staff id,name\nN001,Ann\n"), staffimport.ErrUnreadable},
		{"AC-05/only a header", workbook(t, header), staffimport.ErrNoRows},
		{"AC-05/more than 5,000 people", workbook(t, many...), staffimport.ErrTooManyRows},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, err := staffimport.Read(bytes.NewReader(c.file)); !errors.Is(err, c.want) {
				t.Errorf("Read = %v, want %v", err, c.want)
			}
		})
	}
}

// fixtureTree is Hospital → Surgery → Ward 5A, Ward 5B; Hospital →
// Medicine → Ward 5A.
func fixtureTree(t *testing.T) *org.Tree {
	t.Helper()
	tree, err := org.NewTree([]org.Unit{
		{ID: "hospital", Name: "Hospital"},
		{ID: "surgery", ParentID: "hospital", Name: "Surgery"},
		{ID: "s-5a", ParentID: "surgery", Name: "Ward 5A"},
		{ID: "s-5b", ParentID: "surgery", Name: "Ward 5B"},
		{ID: "medicine", ParentID: "hospital", Name: "Medicine"},
		{ID: "m-5a", ParentID: "medicine", Name: "Ward 5A"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

var tracks = []track.Track{
	{ID: "nursing", Name: "Nursing", Ranks: []track.Rank{{ID: "pn", Name: "PN", Level: 1}, {ID: "rn", Name: "RN", Level: 2}}},
	{ID: "medicine", Name: "Medicine", Ranks: []track.Rank{{ID: "intern", Name: "Intern", Level: 1}}},
}

// AC-05: each row resolves to a person with one track, one rank of that
// track and one home unit.
func TestAC05ResolveMatchesTracksRanksAndUnits(t *testing.T) {
	got, problems := staffimport.Resolve([]staffimport.Row{
		{Line: 2, StaffID: " N001 ", Name: "Ann", Track: "Nursing", Rank: "RN", HomeUnit: "Ward 5B"},
		{Line: 3, StaffID: "N002", Name: "Bea", Track: "Nursing", Rank: "PN", HomeUnit: "Surgery / Ward 5A"},
		{Line: 4, StaffID: "D001", Name: "Dee", Track: "Medicine", Rank: "Intern", HomeUnit: "Hospital/Medicine/Ward 5A"},
	}, tracks, fixtureTree(t))
	want := []people.NewPerson{
		{StaffID: "N001", Name: "Ann", TrackID: "nursing", RankID: "rn", HomeUnitID: "s-5b"},
		{StaffID: "N002", Name: "Bea", TrackID: "nursing", RankID: "pn", HomeUnitID: "s-5a"},
		{StaffID: "D001", Name: "Dee", TrackID: "medicine", RankID: "intern", HomeUnitID: "m-5a"},
	}
	if len(problems) > 0 || !reflect.DeepEqual(got, want) {
		t.Errorf("Resolve = %+v, %+v; want %+v and no problem", got, problems, want)
	}
}

// AC-05: every problem is reported with its line and column, and a row with
// one is left out.
func TestAC05ResolveReportsEveryProblem(t *testing.T) {
	got, problems := staffimport.Resolve([]staffimport.Row{
		{Line: 2, StaffID: "N001", Name: "Ann", Track: "Nursing", Rank: "RN", HomeUnit: "Ward 5B"},
		{Line: 3, StaffID: "n001", Name: "Ann again", Track: "Nursing", Rank: "RN", HomeUnit: "Ward 5B"},
		{Line: 4, StaffID: "", Name: " ", Track: "Pharmacy", Rank: "RN", HomeUnit: "Ward 9"},
		{Line: 5, StaffID: "N 3", Name: strings.Repeat("x", 201), Track: "Medicine", Rank: "RN", HomeUnit: "Ward 5A"},
		{Line: 6, StaffID: "N004", Name: "Dee", Track: "Nursing", Rank: "RN", HomeUnit: "Surgery//Ward 5A"},
	}, tracks, fixtureTree(t))
	want := []staffimport.Problem{
		{Line: 3, Column: "staffId", Code: "staff_id_repeated"},
		{Line: 4, Column: "staffId", Code: "staff_id_missing"},
		{Line: 4, Column: "name", Code: "name_missing"},
		{Line: 4, Column: "track", Code: "track_unknown"},
		{Line: 4, Column: "homeUnit", Code: "unit_unknown"},
		{Line: 5, Column: "staffId", Code: "staff_id_invalid"},
		{Line: 5, Column: "name", Code: "name_invalid"},
		{Line: 5, Column: "rank", Code: "rank_unknown"},
		{Line: 5, Column: "homeUnit", Code: "unit_ambiguous"},
		{Line: 6, Column: "homeUnit", Code: "unit_unknown"},
	}
	if len(got) != 1 || got[0].StaffID != "N001" || !reflect.DeepEqual(problems, want) {
		t.Errorf("Resolve = %+v,\n%+v;\nwant only N001 and\n%+v", got, problems, want)
	}
}
```

- [ ] **Step 3: Run them and watch them fail**

Run (in `src/server`): `go test -count=1 ./internal/staffimport/`

Expected: FAIL; the package fails to compile: `staffimport.Read` and `Resolve` do not exist yet.

- [ ] **Step 4: Implement**

Modify `src/server/go.mod`:

```diff
diff --git a/src/server/go.mod b/src/server/go.mod
index 3e880a2..7f1f20c 100644
--- a/src/server/go.mod
+++ b/src/server/go.mod
@@ -6,6 +6,7 @@ toolchain go1.25.14
 
 require (
 	github.com/jackc/pgx/v5 v5.11.0
+	github.com/xuri/excelize/v2 v2.11.0
 	golang.org/x/crypto v0.55.0
 )
 
@@ -13,6 +14,12 @@ require (
 	github.com/jackc/pgpassfile v1.0.0 // indirect
 	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
 	github.com/jackc/puddle/v2 v2.2.2 // indirect
+	github.com/richardlehane/mscfb v1.0.7 // indirect
+	github.com/richardlehane/msoleps v1.0.6 // indirect
+	github.com/tiendc/go-deepcopy v1.7.2 // indirect
+	github.com/xuri/efp v0.0.1 // indirect
+	github.com/xuri/nfp v0.0.2-0.20250530014748-2ddeb826f9a9 // indirect
+	golang.org/x/net v0.57.0 // indirect
 	golang.org/x/sync v0.22.0 // indirect
 	golang.org/x/sys v0.47.0 // indirect
 	golang.org/x/text v0.41.0 // indirect
```

`src/server/go.sum` gains the checksums `go mod tidy` writes for excelize and its dependencies:

```diff
diff --git a/src/server/go.sum b/src/server/go.sum
index f54551a..1eeb78d 100644
--- a/src/server/go.sum
+++ b/src/server/go.sum
@@ -11,13 +11,29 @@ github.com/jackc/puddle/v2 v2.2.2 h1:PR8nw+E/1w0GLuRFSmiioY6UooMp6KJv0/61nB7icHo
 github.com/jackc/puddle/v2 v2.2.2/go.mod h1:vriiEXHvEE654aYKXXjOvZM39qJ0q+azkZFrfEOc3H4=
 github.com/pmezard/go-difflib v1.0.0 h1:4DBwDE0NGyQoBHbLQYPwSUPoCMWR5BEzIk/f1lZbAQM=
 github.com/pmezard/go-difflib v1.0.0/go.mod h1:iKH77koFhYxTK1pcRnkKkqfTogsbg7gZNVY4sRDYZ/4=
+github.com/richardlehane/mscfb v1.0.7 h1:oeoiM0WE79vHwE8RpIYYvIAc8ajTH2mb6UZm55/+EB0=
+github.com/richardlehane/mscfb v1.0.7/go.mod h1:pe0+IUIc0AHh0+teNzBlJCtSyZdFOGgV4ZK9bsoV+Jo=
+github.com/richardlehane/msoleps v1.0.6 h1:9BvkpjvD+iUBalUY4esMwv6uBkfOip/Lzvd93jvR9gg=
+github.com/richardlehane/msoleps v1.0.6/go.mod h1:BWev5JBpU9Ko2WAgmZEuiz4/u3ZYTKbjLycmwiWUfWg=
 github.com/stretchr/objx v0.1.0/go.mod h1:HFkY916IF+rwdDfMAkV7OtwuqBVzrE8GR6GFx+wExME=
 github.com/stretchr/testify v1.3.0/go.mod h1:M5WIy9Dh21IEIfnGCwXGc5bZfKNJtfHm1UVUgZn+9EI=
 github.com/stretchr/testify v1.7.0/go.mod h1:6Fq8oRcR53rry900zMqJjRRixrwX3KX962/h/Wwjteg=
 github.com/stretchr/testify v1.11.1 h1:7s2iGBzp5EwR7/aIZr8ao5+dra3wiQyKjjFuvgVKu7U=
 github.com/stretchr/testify v1.11.1/go.mod h1:wZwfW3scLgRK+23gO65QZefKpKQRnfz6sD981Nm4B6U=
+github.com/tiendc/go-deepcopy v1.7.2 h1:Ut2yYR7W9tWjTQitganoIue4UGxZwCcJy3orjrrIj44=
+github.com/tiendc/go-deepcopy v1.7.2/go.mod h1:4bKjNC2r7boYOkD2IOuZpYjmlDdzjbpTRyCx+goBCJQ=
+github.com/xuri/efp v0.0.1 h1:fws5Rv3myXyYni8uwj2qKjVaRP30PdjeYe2Y6FDsCL8=
+github.com/xuri/efp v0.0.1/go.mod h1:ybY/Jr0T0GTCnYjKqmdwxyxn2BQf2RcQIIvex5QldPI=
+github.com/xuri/excelize/v2 v2.11.0 h1:HxaEFl6sRN2+8J5a8HaKq+0M4FsjBGMnWWtjOCPSG88=
+github.com/xuri/excelize/v2 v2.11.0/go.mod h1:jxFLbzaIwGQ5ufFNvYfUOHqXhfPaNmP14KWfmNz2Uak=
+github.com/xuri/nfp v0.0.2-0.20250530014748-2ddeb826f9a9 h1:+C0TIdyyYmzadGaL/HBLbf3WdLgC29pgyhTjAT/0nuE=
+github.com/xuri/nfp v0.0.2-0.20250530014748-2ddeb826f9a9/go.mod h1:WwHg+CVyzlv/TX9xqBFXEZAuxOPxn2k1GNHwG41IIUQ=
 golang.org/x/crypto v0.55.0 h1:+KWHjbgOaAQ66dh/YlkZKHlz9ZUlq61AFirAR9ntP8M=
 golang.org/x/crypto v0.55.0/go.mod h1:uq0V9dE/fzQuJtbnL+2EhWOE63vo164FY8xqEnV9xis=
+golang.org/x/image v0.38.0 h1:5l+q+Y9JDC7mBOMjo4/aPhMDcxEptsX+Tt3GgRQRPuE=
+golang.org/x/image v0.38.0/go.mod h1:/3f6vaXC+6CEanU4KJxbcUZyEePbyKbaLoDOe4ehFYY=
+golang.org/x/net v0.57.0 h1:K5+3DljvIuDG9/Jv9rvyMywYNFCQ9RSUY6OOTTkT+tE=
+golang.org/x/net v0.57.0/go.mod h1:KpXc8iv+r3XplLAG/f7Jsf9RPszJzdR0f58q9vGOuEU=
 golang.org/x/sync v0.22.0 h1:SZjpbeLmrCk4xhRSZFNZW5gFUeCeFgjekvI/+gfScek=
 golang.org/x/sync v0.22.0/go.mod h1:9xrNwdLfx4jkKbNva9FpL6vEN7evnE43NNNJQ2LF3+0=
 golang.org/x/sys v0.47.0 h1:o7XGOvZQCADBQQ4Y7VNq2dRWQR7JmOUW8Kxx4ZsNgWs=
```

Create `src/server/internal/staffimport/staffimport.go`:

```go
// Package staffimport reads an organisation's staff list from an Excel file
// and matches each row to a track, a rank and a home unit (AC-05). It reads
// and checks only; people.Import writes.
//
// The list is the first sheet of an .xlsx file. Its first row is a header,
// and each later row is one person, in the columns A to E: staff ID, name,
// track, rank and home unit. A home unit is named by its name, or, where
// two units share a name, by its path from any ancestor, separated by "/",
// such as "Surgery / Ward 5A". Blank rows are skipped.
package staffimport

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/xuri/excelize/v2"

	"github.com/ChanatpakornS/Vein/src/server/internal/names"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// MaxRows is the most people one file may list: Vein serves organisations
// of up to 5,000 staff (AC-59).
const MaxRows = 5000

// unzipLimit bounds what reading a file may unpack, so a small file that
// expands into a huge one is refused.
const unzipLimit = 64 << 20

// Errors returned by Read.
var (
	// ErrUnreadable reports a file that is not an .xlsx workbook.
	ErrUnreadable = errors.New("the file is not an Excel workbook (.xlsx)")
	// ErrNoRows reports a file with no person in it.
	ErrNoRows = errors.New("the file lists no one")
	// ErrTooManyRows reports a file with more than MaxRows people.
	ErrTooManyRows = errors.New("the file lists too many people")
)

// Row is one person as the file types them.
type Row struct {
	// Line is the row's number in the sheet, from 1 for the header.
	Line                                 int
	StaffID, Name, Track, Rank, HomeUnit string
}

// Read returns the people the first sheet of the workbook r lists.
func Read(r io.Reader) ([]Row, error) {
	f, err := excelize.OpenReader(r, excelize.Options{UnzipSizeLimit: unzipLimit, UnzipXMLSizeLimit: unzipLimit})
	if err != nil {
		return nil, fmt.Errorf("read staff list: %w", ErrUnreadable)
	}
	defer f.Close()
	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return nil, fmt.Errorf("read staff list: %w", ErrNoRows)
	}
	cells, err := f.GetRows(sheets[0])
	if err != nil {
		return nil, fmt.Errorf("read staff list: %w", ErrUnreadable)
	}
	var rows []Row
	for i, c := range cells {
		if i == 0 || blank(c) {
			continue // the header, or an empty row
		}
		if len(rows) == MaxRows {
			return nil, fmt.Errorf("read staff list: %w", ErrTooManyRows)
		}
		rows = append(rows, Row{Line: i + 1, StaffID: cell(c, 0), Name: cell(c, 1), Track: cell(c, 2), Rank: cell(c, 3),
			HomeUnit: cell(c, 4)})
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("read staff list: %w", ErrNoRows)
	}
	return rows, nil
}

func cell(row []string, i int) string {
	if i < len(row) {
		return row[i]
	}
	return ""
}

func blank(row []string) bool {
	for _, c := range row {
		if names.Trim(c) != "" {
			return false
		}
	}
	return true
}

// Problem is why one row cannot be imported: its line, the column at fault,
// and a stable code the app translates.
type Problem struct {
	Line   int    `json:"line"`
	Column string `json:"column"`
	Code   string `json:"code"`
}

// The columns a Problem names.
const (
	ColumnStaffID  = "staffId"
	ColumnName     = "name"
	ColumnTrack    = "track"
	ColumnRank     = "rank"
	ColumnHomeUnit = "homeUnit"
)

// Resolve matches each row to the organisation's tracks, ranks and units,
// and returns the people to import, in the file's order. Each row with a
// problem is left out and reported, at most once per column; the caller
// imports nothing unless there are none. A staff ID that an earlier row has,
// compared as people.StaffIDKey compares them, is a problem of the later
// row.
func Resolve(rows []Row, tracks []track.Track, tree *org.Tree) ([]people.NewPerson, []Problem) {
	byName := make(map[string]track.Track, len(tracks))
	for _, t := range tracks {
		byName[t.Name] = t
	}
	units := tree.Units()
	seen := make(map[string]bool, len(rows))
	var out []people.NewPerson
	var problems []Problem
	for _, r := range rows {
		var p people.NewPerson
		var bad []Problem
		problem := func(column, code string) { bad = append(bad, Problem{Line: r.Line, Column: column, Code: code}) }

		staffID, err := people.CleanStaffID(r.StaffID)
		switch {
		case errors.Is(err, people.ErrMissingField):
			problem(ColumnStaffID, "staff_id_missing")
		case err != nil:
			problem(ColumnStaffID, "staff_id_invalid")
		case seen[people.StaffIDKey(staffID)]:
			problem(ColumnStaffID, "staff_id_repeated")
		default:
			seen[people.StaffIDKey(staffID)] = true
			p.StaffID = staffID
		}
		name, err := names.Clean(r.Name)
		switch {
		case errors.Is(err, names.ErrEmpty):
			problem(ColumnName, "name_missing")
		case err != nil:
			problem(ColumnName, "name_invalid")
		default:
			p.Name = name
		}
		if t, ok := byName[names.Trim(r.Track)]; !ok {
			problem(ColumnTrack, "track_unknown")
		} else if rank, ok := rankNamed(t, names.Trim(r.Rank)); !ok {
			problem(ColumnRank, "rank_unknown")
		} else {
			p.TrackID, p.RankID = t.ID, rank.ID
		}
		switch matches := unitsAt(tree, units, r.HomeUnit); len(matches) {
		case 0:
			problem(ColumnHomeUnit, "unit_unknown")
		case 1:
			p.HomeUnitID = matches[0].ID
		default:
			problem(ColumnHomeUnit, "unit_ambiguous")
		}

		if len(bad) > 0 {
			problems = append(problems, bad...)
			continue
		}
		out = append(out, p)
	}
	return out, problems
}

func rankNamed(t track.Track, name string) (track.Rank, bool) {
	for _, r := range t.Ranks {
		if r.Name == name {
			return r, true
		}
	}
	return track.Rank{}, false
}

// unitsAt returns the units that path names: each unit whose name is the
// path's last part, and whose parent, grandparent and so on are named by the
// parts before it, in order.
func unitsAt(tree *org.Tree, units []org.Unit, path string) []org.Unit {
	parts := strings.Split(path, "/")
	for i, p := range parts {
		parts[i] = names.Trim(p)
		if parts[i] == "" {
			return nil
		}
	}
	var out []org.Unit
	for _, u := range units {
		cur, ok := u, true
		for i := len(parts) - 1; i >= 0; i-- {
			if !ok || cur.Name != parts[i] {
				ok = false
				break
			}
			if i > 0 {
				cur, ok = tree.Unit(cur.ParentID)
			}
		}
		if ok {
			out = append(out, u)
		}
	}
	return out
}
```

- [ ] **Step 5: Run every check**

Run in `src/server`:

```sh
gofmt -l . && go vet ./...
go test -count=1 ./internal/staffimport/
go test -race -count=1 ./...
```

Expected: `gofmt` prints nothing and every command exits 0.

- [ ] **Step 6: Commit**

From the repository root:

```sh
git add src/server/internal/staffimport/staffimport_test.go \
  src/server/go.mod \
  src/server/go.sum \
  src/server/internal/staffimport/staffimport.go
git commit -m "<ticket> feat: read staff lists from Excel"
```

---

### Task 5: Import people over the API (AC-05 in part, AC-06 in part)

`POST /people/import` (AC-05): each row creates or updates one person
with exactly one home membership; a list with any problem imports nothing.

- **Body:** `{"file": "<base64 of the .xlsx>"}`, so the API stays JSON-only
  and keeps its origin and media-type checks; the route alone takes up to
  4 MiB (`route.maxBody`), every other route still 64 KiB.
- **Plan, then apply:** `people.PlanImport` matches rows to people by
  `StaffIDKey` and sorts them into created, updated and unchanged; an
  update keeps the stored staff ID. `people.ApplyImport` writes them in one
  savepoint with set-based statements, so 5,000 people import in one
  request (about half a second on the test database). A changed home unit
  replaces the home membership, removing a secondary one at the new home.
  An import never changes whether a person is active.
- **Scope (AC-06):** `people.manage` at the home unit of every person it
  creates, and at the old and new home of every person it changes.
- **Audit:** `audit.RecordAll` writes every `person.created` and
  `person.updated` event in one statement, in order.
- **Refusals:** 422 `import_invalid` with `params.count` and the first 200
  `params.problems`; `import_unreadable`, `import_empty`, `import_too_large`;
  409 `staff_id_taken` when another request took a staff ID first.

**Files:**
- Create: `src/server/internal/people/import.go`, `src/server/internal/httpapi/people.go`
- Modify: `src/server/internal/audit/audit.go`, `src/server/internal/httpapi/api.go`, `src/server/internal/httpapi/routes.go`, `src/server/internal/httpapi/errors.go`, `src/server/internal/httpapi/openapi.json`
- Test: `src/server/internal/people/import_test.go`, `src/server/internal/audit/recordall_test.go`, `src/server/internal/httpapi/people_test.go`, `src/server/internal/httpapi/vein023_acceptance_test.go`
- Regenerate: `src/web/src/api/schema.ts` (`pnpm gen:api`)

- [ ] **Step 1: Write the failing tests**

Create `src/server/internal/people/import_test.go`:

```go
package people_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-05: each row creates or updates one person, matched by staff ID
// ignoring case, with exactly one home membership; a row that changes
// nothing leaves the person as they are.
func TestAC05AnImportCreatesUpdatesAndLeavesPeople(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	f := newFixture(t, pool)
	ann := f.rn("N001", f.ward5A.ID)
	bea := f.rn("N002", f.ward5A.ID)
	var annID, beaID string
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		a, err := people.Create(ctx, tx, ann)
		if err != nil {
			return err
		}
		b, err := people.Create(ctx, tx, bea)
		if err != nil {
			return err
		}
		annID, beaID = a.ID, b.ID
		// Bea is also a member of Ward 5B, which becomes her home.
		return people.AddSecondary(ctx, tx, beaID, f.ward5B.ID)
	})

	moved := f.rn("n002", f.ward5B.ID)
	moved.Name, moved.RankID = "Bea Renamed", f.nursing.Ranks[0].ID
	list := []people.NewPerson{ann, moved, f.rn("N003", f.ward5B.ID)}
	var im people.Import
	var created []string
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		var err error
		if im, err = people.PlanImport(ctx, tx, list); err != nil {
			return err
		}
		created, err = people.ApplyImport(ctx, tx, im)
		return err
	})
	if im.Unchanged != 1 || len(im.Updated) != 1 || len(im.Created) != 1 || len(created) != 1 {
		t.Fatalf("import = %+v, created %v; want Ann unchanged, Bea updated, N003 created", im, created)
	}
	if u := im.Updated[0]; u.ID != beaID || u.After.StaffID != "N002" || u.Before.Name != bea.Name || u.After.Name != "Bea Renamed" {
		t.Errorf("update = %+v; want Bea's, keeping her stored staff ID", u)
	}
	got := get(t, pool, f.org.ID, beaID)
	if got.Name != "Bea Renamed" || got.RankID != f.nursing.Ranks[0].ID || got.HomeUnitID != f.ward5B.ID || got.SecondaryUnitIDs != nil {
		t.Errorf("Bea = %+v; want renamed, a PN, at home in Ward 5B and nowhere else", got)
	}
	if n := get(t, pool, f.org.ID, created[0]); n.StaffID != "N003" || n.HomeUnitID != f.ward5B.ID {
		t.Errorf("N003 = %+v", n)
	}
	if a := get(t, pool, f.org.ID, annID); a.HomeUnitID != f.ward5A.ID {
		t.Errorf("Ann = %+v, want her unchanged", a)
	}

	t.Run("AC-05/the same list again changes nothing", func(t *testing.T) {
		testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
			again, err := people.PlanImport(ctx, tx, []people.NewPerson{ann, moved, f.rn("N003", f.ward5B.ID)})
			if err == nil && (again.Unchanged != 3 || len(again.Created)+len(again.Updated) != 0) {
				t.Errorf("again = %+v, want all three unchanged", again)
			}
			return err
		})
	})
}

// AC-05: a staff ID another transaction took since the plan is refused, and
// the import writes nothing.
func TestAC05AnImportRacedForAStaffIDWritesNothing(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	f := newFixture(t, pool)
	err := testdb.InOrgRolledBack(t, pool, f.org.ID, func(tx pgx.Tx) error {
		im, err := people.PlanImport(ctx, tx, []people.NewPerson{f.rn("N001", f.ward5A.ID), f.rn("N002", f.ward5A.ID)})
		if err != nil {
			return err
		}
		if _, err := people.Create(ctx, tx, f.rn("n002", f.ward5B.ID)); err != nil {
			return err
		}
		_, err = people.ApplyImport(ctx, tx, im)
		if !errors.Is(err, people.ErrDuplicateStaffID) {
			t.Errorf("ApplyImport = %v, want ErrDuplicateStaffID", err)
		}
		var n int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM persons").Scan(&n); err != nil || n != 1 {
			t.Errorf("people = %d, %v; want only the one created outside the import", n, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// AC-05: an organisation of 5,000 staff imports in one go.
func TestAC05AnImportOf5000People(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	f := newFixture(t, pool)
	list := make([]people.NewPerson, 5000)
	for i := range list {
		list[i] = f.rn(fmt.Sprintf("N%04d", i), f.ward5A.ID)
	}
	start := time.Now()
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		im, err := people.PlanImport(ctx, tx, list)
		if err != nil {
			return err
		}
		_, err = people.ApplyImport(ctx, tx, im)
		return err
	})
	t.Logf("imported 5,000 people in %v", time.Since(start))
	if ids := staffIDsOf(t, pool, f.org.ID); len(ids) != 5000 || !slices.IsSorted(ids) {
		t.Errorf("imported %d people, want 5,000", len(ids))
	}
}
```

Create `src/server/internal/audit/recordall_test.go`:

```go
package audit_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-50: RecordAll writes many events in one statement, in their order, each
// as Record would; refused, it writes none.
func TestAC50RecordAllWritesEveryEventInOrder(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o, ann := newOrgWithPerson(t, pool)
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		return audit.RecordAll(ctx, tx, audit.Person(ann.ID), []audit.Event{
			{Action: "person.created", TargetType: "person", TargetID: ann.ID, TargetLabel: "One", After: map[string]string{"name": "One"}},
			{Action: "person.updated", TargetType: "person", TargetID: ann.ID, TargetLabel: "Two", ScopeUnitID: o.RootUnitID,
				Before: map[string]string{"name": "One"}, After: map[string]string{"name": "Two"}},
		})
	})
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		es := entries(t, tx)
		if len(es) != 2 || es[0].TargetLabel != "One" || es[0].Before != nil || es[1].TargetLabel != "Two" ||
			es[1].Before["name"] != "One" || es[1].After["name"] != "Two" || es[1].ScopeUnitID != o.RootUnitID ||
			es[0].ActorName != ann.Name || !es[0].OccurredAt.Before(es[1].OccurredAt) {
			t.Errorf("events = %+v", es)
		}
		return nil
	})
	_, stranger := newOrgWithPerson(t, pool)
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		err := audit.RecordAll(ctx, tx, audit.Person(stranger.ID), []audit.Event{{Action: "person.created", TargetType: "person"}})
		if !errors.Is(err, db.ErrNotFound) {
			t.Errorf("another organisation's actor = %v, want ErrNotFound", err)
		}
		if n := len(entries(t, tx)); n != 2 {
			t.Errorf("events = %d, want the 2 from before", n)
		}
		return nil
	})
}
```

Create `src/server/internal/httpapi/people_test.go`:

```go
package httpapi

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/xuri/excelize/v2"

	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// staffList returns an .xlsx staff list: a header, then rows.
func staffList(t *testing.T, rows ...[]any) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	all := append([][]any{{"Staff ID", "Name", "Track", "Rank", "Home unit"}}, rows...)
	for i, r := range all {
		if err := f.SetSheetRow("Sheet1", fmt.Sprintf("A%d", i+1), &r); err != nil {
			t.Fatal(err)
		}
	}
	var b bytes.Buffer
	if err := f.Write(&b); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// personByStaffID returns the committed person whose staff ID is staffID.
func (f orgFixture) personByStaffID(t *testing.T, staffID string) people.Person {
	t.Helper()
	var p people.Person
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		var id string
		if err := tx.QueryRow(context.Background(), "SELECT id::text FROM persons WHERE staff_id = $1", staffID).Scan(&id); err != nil {
			return err
		}
		var err error
		p, err = people.Get(context.Background(), tx, id)
		return err
	})
	return p
}

// AC-05: an Org Admin imports a staff list: each row creates or updates one
// person with exactly one home membership, and the result says how many.
func TestAC05AnOrgAdminImportsAStaffList(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	file := staffList(t,
		[]any{"N100", "Nok", "Nursing", "Senior RN", "Ward 5A"},
		[]any{"s0001", "Staff Renamed", "Nursing", "RN", s.org.Name + " / Surgery"},
		[]any{"A0001", "Admin", "Nursing", "RN", s.org.Name},
	)
	got := decodeBody[importResultBody](t, s.admin.mustDo(http.MethodPost, "/api/v1/people/import",
		map[string]any{"file": file}, http.StatusOK))
	if got != (importResultBody{Created: 1, Updated: 1, Unchanged: 1}) {
		t.Errorf("result = %+v, want 1 created, 1 updated, 1 unchanged", got)
	}
	nok := s.personByStaffID(t, "N100")
	if nok.Name != "Nok" || nok.RankID != s.track.Ranks[1].ID || nok.HomeUnitID != s.ward.ID {
		t.Errorf("N100 = %+v", nok)
	}
	if staff := s.personByStaffID(t, "S0001"); staff.Name != "Staff Renamed" || staff.HomeUnitID != s.surgery.ID {
		t.Errorf("S0001 = %+v, want renamed and at home in Surgery", staff)
	}
	t.Run("AC-50/every person created or changed is audited", func(t *testing.T) {
		created, updated := s.events(t, "person.created"), s.events(t, "person.updated")
		if len(created) != 1 || created[0].TargetID != nok.ID || created[0].After["staffId"] != "N100" || created[0].ActorPersonID != s.adminID {
			t.Errorf("person.created = %+v", created)
		}
		if len(updated) != 1 || updated[0].Before["name"] != "S0001" || updated[0].After["name"] != "Staff Renamed" ||
			updated[0].After["homeUnitId"] != s.surgery.ID {
			t.Errorf("person.updated = %+v", updated)
		}
	})
	t.Run("AC-05/importing the same list again changes nothing", func(t *testing.T) {
		got := decodeBody[importResultBody](t, s.admin.mustDo(http.MethodPost, "/api/v1/people/import",
			map[string]any{"file": file}, http.StatusOK))
		if got != (importResultBody{Unchanged: 3}) {
			t.Errorf("again = %+v, want 3 unchanged", got)
		}
	})
}

// AC-05: a list with a problem imports nothing, and the refusal names every
// problem's line and column.
func TestAC05AListWithProblemsImportsNothing(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	before := s.auditCount(t)
	resp := s.admin.do(http.MethodPost, "/api/v1/people/import", map[string]any{"file": staffList(t,
		[]any{"N100", "Nok", "Nursing", "RN", "Ward 5A"},
		[]any{"N101", "Noi", "Pharmacy", "RN", "Ward 9"},
	)})
	e := expectError(t, resp, http.StatusUnprocessableEntity, "import_invalid")
	problems, _ := e.Params["problems"].([]any)
	if e.Params["count"] != float64(2) || len(problems) != 2 {
		t.Errorf("params = %+v, want the 2 problems of line 3", e.Params)
	}
	if first, _ := problems[0].(map[string]any); first["line"] != float64(3) || first["column"] != "track" || first["code"] != "track_unknown" {
		t.Errorf("first problem = %+v", problems[0])
	}
	testdb.InOrg(t, s.pool, s.org.ID, func(tx pgx.Tx) error {
		var n int
		err := tx.QueryRow(context.Background(), "SELECT count(*) FROM persons WHERE staff_id = 'N100'").Scan(&n)
		if n != 0 {
			t.Errorf("N100 was imported from a list with a problem")
		}
		return err
	})
	if n := s.auditCount(t); n != before {
		t.Errorf("a refused import wrote %d audit events", n-before)
	}
	for _, c := range []struct {
		name string
		file []byte
		code string
	}{
		{"AC-05/a file that is not a workbook", []byte("N100,Nok"), "import_unreadable"},
		{"AC-05/a list of no one", staffList(t), "import_empty"},
	} {
		t.Run(c.name, func(t *testing.T) {
			expectError(t, s.admin.do(http.MethodPost, "/api/v1/people/import", map[string]any{"file": c.file}),
				http.StatusUnprocessableEntity, c.code)
		})
	}
}

// AC-06: people.manage held at a unit lets its holder import the people of
// that unit's subtree, and refuses a list that reaches beyond it.
func TestAC06AnImportIsCheckedAtEveryHomeUnit(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	// wardAdmin holds people.manage at Surgery.
	s.wardAdmin.mustDo(http.MethodPost, "/api/v1/people/import", map[string]any{"file": staffList(t,
		[]any{"N100", "Nok", "Nursing", "RN", "Ward 5A"},
	)}, http.StatusOK)
	expectError(t, s.wardAdmin.do(http.MethodPost, "/api/v1/people/import", map[string]any{"file": staffList(t,
		[]any{"N101", "Noi", "Nursing", "RN", "Ward 5A"},
		[]any{"N102", "Nan", "Nursing", "RN", s.org.Name},
	)}), http.StatusForbidden, "forbidden")
	// The admin is at home at the root, outside Surgery: changing them is
	// refused too.
	expectError(t, s.wardAdmin.do(http.MethodPost, "/api/v1/people/import", map[string]any{"file": staffList(t,
		[]any{"A0001", "Admin", "Nursing", "RN", "Ward 5A"},
	)}), http.StatusForbidden, "forbidden")
}

// AC-58: a staff ID another organisation uses creates a person of the
// caller's organisation and leaves the other's alone.
func TestAC58AnImportStaysInItsOrganisation(t *testing.T) {
	pool := testdb.New(t)
	s := setUpStaffed(t, newOrgFixture(t, pool, nil))
	other := newOrgFixture(t, pool, nil)
	olga := other.addPerson(t, "O0001", "Olga", other.ward.ID)
	got := decodeBody[importResultBody](t, s.admin.mustDo(http.MethodPost, "/api/v1/people/import", map[string]any{"file": staffList(t,
		[]any{"O0001", "Someone Else", "Nursing", "RN", "Ward 5A"},
	)}, http.StatusOK))
	if got.Created != 1 {
		t.Errorf("result = %+v, want O0001 created in the caller's organisation", got)
	}
	if o := other.personByStaffID(t, "O0001"); o.ID != olga.ID || o.Name != "Olga" {
		t.Errorf("the other organisation's O0001 = %+v, want Olga unchanged", o)
	}
}

// AC-05: an organisation of 5,000 staff imports its list in one request,
// whose body is larger than other routes take; a body over the import's
// limit is refused.
func TestAC05AListOf5000PeopleImportsInOneRequest(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	rows := make([][]any, 5000)
	for i := range rows {
		rows[i] = []any{fmt.Sprintf("N%04d", i), fmt.Sprintf("Nurse %d", i), "Nursing", "RN", "Ward 5A"}
	}
	file := staffList(t, rows...)
	if len(file)*4/3 <= maxBodyBytes {
		t.Fatalf("premise: the list is %d bytes, which other routes would take too", len(file))
	}
	got := decodeBody[importResultBody](t, s.admin.mustDo(http.MethodPost, "/api/v1/people/import",
		map[string]any{"file": file}, http.StatusOK))
	if got.Created != 5000 {
		t.Errorf("result = %+v, want 5,000 created", got)
	}
	expectError(t, s.admin.do(http.MethodPost, "/api/v1/people/import", map[string]any{"file": make([]byte, maxImportBytes)}),
		http.StatusRequestEntityTooLarge, "payload_too_large")
}
```

Modify `src/server/internal/httpapi/vein023_acceptance_test.go`:

```diff
diff --git a/src/server/internal/httpapi/vein023_acceptance_test.go b/src/server/internal/httpapi/vein023_acceptance_test.go
index 052d3e3..78d1c56 100644
--- a/src/server/internal/httpapi/vein023_acceptance_test.go
+++ b/src/server/internal/httpapi/vein023_acceptance_test.go
@@ -417,6 +417,8 @@ func TestAC58EveryPermittedRouteRefusesAMissingPermissionWith403(t *testing.T) {
 				full, body = strings.ReplaceAll(full, "{id}", a.ward.ID), `{"name":"Probe `+target.StaffID+`"}`
 			case "POST /tracks":
 				body = `{"name":"Probe ` + target.StaffID + `","ranks":["R1"]}`
+			case "POST /people/import":
+				body = `{"file":""}`
 			case "POST /shift-types", "PUT /shift-types/{id}":
 				body = `{"code":"P` + target.StaffID + `","label":"Probe","start":"07:00","lengthMinutes":480,"colour":"#ffd700","trackId":"` + a.track.ID + `"}`
 				if method == http.MethodPut {
```

- [ ] **Step 2: Run them and watch them fail**

Run (in `src/server`): `go test -count=1 ./internal/people/ ./internal/audit/ ./internal/httpapi/`

Expected: FAIL; the packages fail to compile: `PlanImport`, `ApplyImport`, `RecordAll` and `importBody` do not exist yet.

- [ ] **Step 3: Implement**

Create `src/server/internal/people/import.go`:

```go
package people

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// Import is what importing a staff list will do (AC-05): each entry either
// creates a person with their home membership, updates the person whose
// staff ID it names, compared as StaffIDKey compares them, or leaves that
// person as they are.
type Import struct {
	Created   []NewPerson
	Updated   []Update
	Unchanged int
}

// Update is one person an import changes: their name, track, rank or home
// unit. After keeps the person's stored staff ID, whatever case the list
// typed it in.
type Update struct {
	ID            string
	Before, After NewPerson
}

// PlanImport returns what importing list into the organisation tx is
// scoped to will do. The entries are clean and their IDs the organisation's
// own, as staffimport.Resolve returns them, with no staff ID twice; nothing
// is written.
func PlanImport(ctx context.Context, tx pgx.Tx, list []NewPerson) (Import, error) {
	rows, err := tx.Query(ctx, `
		SELECT p.id::text, p.staff_id, p.name, p.track_id::text, p.rank_id::text, m.unit_id::text
		FROM persons p
		JOIN memberships m ON m.org_id = p.org_id AND m.person_id = p.id AND m.is_home`)
	if err != nil {
		return Import{}, fmt.Errorf("plan import: %w", err)
	}
	type stored struct {
		id string
		NewPerson
	}
	existing, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (stored, error) {
		var s stored
		err := row.Scan(&s.id, &s.StaffID, &s.Name, &s.TrackID, &s.RankID, &s.HomeUnitID)
		return s, err
	})
	if err != nil {
		return Import{}, fmt.Errorf("plan import: %w", err)
	}
	byKey := make(map[string]stored, len(existing))
	for _, s := range existing {
		byKey[StaffIDKey(s.StaffID)] = s
	}
	var im Import
	for _, p := range list {
		s, found := byKey[StaffIDKey(p.StaffID)]
		switch {
		case !found:
			im.Created = append(im.Created, p)
		case s.Name == p.Name && s.TrackID == p.TrackID && s.RankID == p.RankID && s.HomeUnitID == p.HomeUnitID:
			im.Unchanged++
		default:
			p.StaffID = s.StaffID
			im.Updated = append(im.Updated, Update{ID: s.id, Before: s.NewPerson, After: p})
		}
	}
	return im, nil
}

// ApplyImport writes im, which PlanImport returned in the same transaction,
// and returns the IDs of the people it created, in im.Created's order. A
// person whose home unit changes leaves any secondary membership of the new
// home unit, which becomes their home. It writes in one savepoint, so a
// refusal leaves tx usable and writes nothing: a staff ID another
// transaction has taken since returns an error wrapping ErrDuplicateStaffID.
func ApplyImport(ctx context.Context, tx pgx.Tx, im Import) ([]string, error) {
	var created []string
	err := db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		var err error
		if created, err = insertAll(ctx, sp, im.Created); err != nil {
			return err
		}
		return updateAll(ctx, sp, im.Updated)
	})
	if err != nil {
		return nil, fmt.Errorf("apply import: %w", err)
	}
	return created, nil
}

// insertAll adds people with their home memberships, in two statements; the
// deferred persons_home_required finds every person with a home at commit.
func insertAll(ctx context.Context, tx pgx.Tx, list []NewPerson) ([]string, error) {
	if len(list) == 0 {
		return nil, nil
	}
	staffIDs, nms, tracks, ranks, homes := columnsOf(list)
	rows, err := tx.Query(ctx, `
		INSERT INTO persons (staff_id, name, track_id, rank_id)
		SELECT * FROM unnest($1::text[], $2::text[], $3::uuid[], $4::uuid[])
		RETURNING staff_id, id::text`, staffIDs, nms, tracks, ranks)
	if err != nil {
		return nil, writeError(err)
	}
	idOf := map[string]string{}
	var staffID, id string
	if _, err := pgx.ForEachRow(rows, []any{&staffID, &id}, func() error { idOf[staffID] = id; return nil }); err != nil {
		return nil, writeError(err)
	}
	ids := make([]string, len(list))
	for i, p := range list {
		ids[i] = idOf[p.StaffID]
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO memberships (person_id, unit_id, is_home)
		SELECT person_id, unit_id, true FROM unnest($1::uuid[], $2::uuid[]) AS m(person_id, unit_id)`, ids, homes); err != nil {
		return nil, writeError(err)
	}
	return ids, nil
}

// updateAll changes people's names, tracks, ranks and home units.
func updateAll(ctx context.Context, tx pgx.Tx, updates []Update) error {
	if len(updates) == 0 {
		return nil
	}
	after := make([]NewPerson, len(updates))
	ids := make([]string, len(updates))
	for i, u := range updates {
		after[i], ids[i] = u.After, u.ID
	}
	_, nms, tracks, ranks, homes := columnsOf(after)
	for _, sql := range []string{`
		UPDATE persons p SET name = u.name, track_id = u.track_id, rank_id = u.rank_id
		FROM unnest($1::uuid[], $2::text[], $3::uuid[], $4::uuid[], $5::uuid[]) AS u(id, name, track_id, rank_id, home)
		WHERE p.id = u.id`, `
		DELETE FROM memberships m
		USING unnest($1::uuid[], $2::text[], $3::uuid[], $4::uuid[], $5::uuid[]) AS u(id, name, track_id, rank_id, home)
		WHERE m.person_id = u.id AND m.unit_id = u.home AND NOT m.is_home`, `
		UPDATE memberships m SET unit_id = u.home
		FROM unnest($1::uuid[], $2::text[], $3::uuid[], $4::uuid[], $5::uuid[]) AS u(id, name, track_id, rank_id, home)
		WHERE m.person_id = u.id AND m.is_home AND m.unit_id <> u.home`,
	} {
		if _, err := tx.Exec(ctx, sql, ids, nms, tracks, ranks, homes); err != nil {
			return writeError(err)
		}
	}
	return nil
}

func columnsOf(list []NewPerson) (staffIDs, nms, tracks, ranks, homes []string) {
	for _, p := range list {
		staffIDs = append(staffIDs, p.StaffID)
		nms = append(nms, p.Name)
		tracks = append(tracks, p.TrackID)
		ranks = append(ranks, p.RankID)
		homes = append(homes, p.HomeUnitID)
	}
	return staffIDs, nms, tracks, ranks, homes
}
```

Modify `src/server/internal/audit/audit.go`:

```diff
diff --git a/src/server/internal/audit/audit.go b/src/server/internal/audit/audit.go
index 026b9ca..0627143 100644
--- a/src/server/internal/audit/audit.go
+++ b/src/server/internal/audit/audit.go
@@ -85,13 +85,27 @@ var (
 // db.ErrNotFound, as does a transaction no organisation scopes. Record
 // writes in a savepoint, so a refusal leaves tx usable.
 func Record(ctx context.Context, tx pgx.Tx, actor Actor, ev Event) error {
-	if !actionFormat.MatchString(ev.Action) || !targetTypeFormat.MatchString(ev.TargetType) {
-		return fmt.Errorf("record audit event: action or target type: %w", ErrInvalidEvent)
-	}
-	for _, id := range []string{ev.TargetID, ev.ScopeUnitID} {
-		if id != "" && db.CheckID(id) != nil {
-			return fmt.Errorf("record audit event: ID: %w", ErrInvalidEvent)
+	return RecordAll(ctx, tx, actor, []Event{ev})
+}
+
+// RecordAll appends evs, all made by actor, in their order, as Record
+// appends one, in one statement: an import's thousands of events cost one
+// round trip. It records all of them or, refused, none.
+func RecordAll(ctx context.Context, tx pgx.Tx, actor Actor, evs []Event) error {
+	n := len(evs)
+	actions, types, targets, labels, scopes := make([]string, n), make([]string, n), make([]string, n), make([]string, n), make([]string, n)
+	befores, afters := make([][]byte, n), make([][]byte, n)
+	for i, ev := range evs {
+		if !actionFormat.MatchString(ev.Action) || !targetTypeFormat.MatchString(ev.TargetType) {
+			return fmt.Errorf("record audit event: action or target type: %w", ErrInvalidEvent)
 		}
+		for _, id := range []string{ev.TargetID, ev.ScopeUnitID} {
+			if id != "" && db.CheckID(id) != nil {
+				return fmt.Errorf("record audit event: ID: %w", ErrInvalidEvent)
+			}
+		}
+		actions[i], types[i], targets[i], labels[i], scopes[i] = ev.Action, ev.TargetType, ev.TargetID, ev.TargetLabel, ev.ScopeUnitID
+		befores[i], afters[i] = marshal(ev.Before), marshal(ev.After)
 	}
 	switch actor.Kind {
 	case ActorPerson:
@@ -109,25 +123,30 @@ func Record(ctx context.Context, tx pgx.Tx, actor Actor, ev Event) error {
 	default:
 		return fmt.Errorf("record audit event: actor kind: %w", ErrInvalidEvent)
 	}
-	before, after := marshal(ev.Before), marshal(ev.After)
+	if n == 0 {
+		return nil
+	}
 	err := db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
 		// For a person, the name is copied from their row, which row-level
-		// security shows only if they are the organisation's.
+		// security shows only if they are the organisation's. The events go
+		// in in their order, so their clock_timestamp() times keep it.
 		tag, err := sp.Exec(ctx, `
 			INSERT INTO audit_events (actor_kind, actor_person_id, actor_name, action, target_type,
 			                          target_id, target_label, scope_unit_id, before, after)
-			SELECT $1, p.id, coalesce(p.name, $3), $4, $5, NULLIF($6, '')::uuid, $7, NULLIF($8, '')::uuid, $9, $10
-			FROM (SELECT 1) AS one
+			SELECT $1, p.id, coalesce(p.name, $3), e.action, e.target_type, NULLIF(e.target_id, '')::uuid, e.label,
+			       NULLIF(e.scope, '')::uuid, e.before, e.after
+			FROM unnest($4::text[], $5::text[], $6::text[], $7::text[], $8::text[], $9::jsonb[], $10::jsonb[])
+			     WITH ORDINALITY AS e(action, target_type, target_id, label, scope, before, after, n)
 			LEFT JOIN persons p ON p.id = NULLIF($2, '')::uuid
-			WHERE current_org_id() IS NOT NULL AND ($1 = 'person') = (p.id IS NOT NULL)`,
-			string(actor.Kind), actor.PersonID, actor.Name, ev.Action, ev.TargetType,
-			ev.TargetID, ev.TargetLabel, ev.ScopeUnitID, before, after)
+			WHERE current_org_id() IS NOT NULL AND ($1 = 'person') = (p.id IS NOT NULL)
+			ORDER BY e.n`,
+			string(actor.Kind), actor.PersonID, actor.Name, actions, types, targets, labels, scopes, befores, afters)
 		if err != nil {
 			return writeError(err)
 		}
-		// No row: the person is not the organisation's, or no organisation
-		// scopes tx.
-		if tag.RowsAffected() == 0 {
+		// Fewer rows: the person is not the organisation's, or no
+		// organisation scopes tx.
+		if tag.RowsAffected() != int64(n) {
 			return fmt.Errorf("actor or organisation: %w", db.ErrNotFound)
 		}
 		return nil
```

Modify `src/server/internal/httpapi/api.go`:

```diff
diff --git a/src/server/internal/httpapi/api.go b/src/server/internal/httpapi/api.go
index 4635b7d..aae6f0c 100644
--- a/src/server/internal/httpapi/api.go
+++ b/src/server/internal/httpapi/api.go
@@ -136,8 +136,11 @@ type route struct {
 	// body returns a pointer to a new value of the route's request body, a
 	// JSON object, for a route that reads one; serve decodes it into
 	// call.body before the transaction begins.
-	body   func() any
-	handle func(c *call) (status int, body any, err error)
+	body func() any
+	// maxBody is the largest body the route reads, in bytes; zero means
+	// maxBodyBytes.
+	maxBody int64
+	handle  func(c *call) (status int, body any, err error)
 	// failTo, for a route a browser navigates to, is the app page a caller
 	// the route's access refuses is sent to, with 303, instead of a JSON
 	// error.
@@ -194,7 +197,11 @@ func (s *server) serve(w http.ResponseWriter, r *http.Request, rt *route) {
 		// Read the whole body before taking a database connection, so a
 		// client that sends it slowly holds none.
 		c.body = rt.body()
-		if err := s.decode(w, r, c.body); err != nil {
+		limit := rt.maxBody
+		if limit == 0 {
+			limit = maxBodyBytes
+		}
+		if err := s.decode(w, r, c.body, limit); err != nil {
 			s.fail(ctx, w, r, rt, err)
 			return
 		}
@@ -342,17 +349,17 @@ func (c *call) authorizeAnywhere() error {
 }
 
 // decode reads r's body, a JSON object, into v, within BodyTimeout. A body
-// over maxBodyBytes returns errPayloadTooLarge; one that is not a single JSON
+// over limit bytes returns errPayloadTooLarge; one that is not a single JSON
 // object, with no unknown field, errBadRequest. A failure to read it, such
 // as the deadline passing, is returned as it is.
-func (s *server) decode(w http.ResponseWriter, r *http.Request, v any) error {
+func (s *server) decode(w http.ResponseWriter, r *http.Request, v any, limit int64) error {
 	// A ResponseWriter that is not a connection's, as in tests, has no read
 	// deadline to set; any other failure is the server's.
 	err := http.NewResponseController(w).SetReadDeadline(time.Now().Add(s.BodyTimeout))
 	if err != nil && !errors.Is(err, http.ErrNotSupported) {
 		return fmt.Errorf("set the body's read deadline: %w", err)
 	}
-	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
+	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
 	var tooLarge *http.MaxBytesError
 	if errors.As(err, &tooLarge) {
 		return errPayloadTooLarge
```

Create `src/server/internal/httpapi/people.go`:

```go
package httpapi

import (
	"bytes"
	"net/http"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/staffimport"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// maxImportBytes bounds an import's body: an .xlsx of up to 3 MiB in
// base64, far more than 5,000 people take.
const maxImportBytes = 4 << 20

type importBody struct {
	// File is the .xlsx file, in base64.
	File []byte `json:"file"`
}

type importResultBody struct {
	Created   int `json:"created"`
	Updated   int `json:"updated"`
	Unchanged int `json:"unchanged"`
}

// maxProblems is the most problems an import answers with; the count says
// how many there were.
const maxProblems = 200

// importPeople imports a staff list (AC-05): each row creates or updates
// one person, with exactly one home membership, or the whole list is
// refused with every row's problems. The caller needs people.manage at the
// home unit of everyone the list creates or changes, before and after.
func importPeople(c *call) (int, any, error) {
	in := c.body.(*importBody)
	if err := c.authorizeAnywhere(); err != nil {
		return 0, nil, err
	}
	rows, err := staffimport.Read(bytes.NewReader(in.File))
	if err != nil {
		return 0, nil, err
	}
	tree, err := c.loadTree()
	if err != nil {
		return 0, nil, err
	}
	tracks, err := track.List(c.ctx, c.tx)
	if err != nil {
		return 0, nil, err
	}
	list, problems := staffimport.Resolve(rows, tracks, tree)
	if len(problems) > 0 {
		return 0, nil, importInvalid(problems)
	}
	im, err := people.PlanImport(c.ctx, c.tx, list)
	if err != nil {
		return 0, nil, err
	}
	for _, p := range im.Created {
		if err := c.authorize(p.HomeUnitID); err != nil {
			return 0, nil, err
		}
	}
	for _, u := range im.Updated {
		if err := c.authorize(u.Before.HomeUnitID); err != nil {
			return 0, nil, err
		}
		if err := c.authorize(u.After.HomeUnitID); err != nil {
			return 0, nil, err
		}
	}
	created, err := people.ApplyImport(c.ctx, c.tx, im)
	if err != nil {
		return 0, nil, err
	}
	events := make([]audit.Event, 0, len(created)+len(im.Updated))
	for i, p := range im.Created {
		events = append(events, audit.Event{Action: "person.created", TargetType: "person", TargetID: created[i],
			TargetLabel: p.Name, ScopeUnitID: p.HomeUnitID, After: personValues(p)})
	}
	for _, u := range im.Updated {
		events = append(events, audit.Event{Action: "person.updated", TargetType: "person", TargetID: u.ID,
			TargetLabel: u.After.Name, ScopeUnitID: u.After.HomeUnitID, Before: personValues(u.Before), After: personValues(u.After)})
	}
	if err := audit.RecordAll(c.ctx, c.tx, audit.Person(c.principal.PersonID), events); err != nil {
		return 0, nil, err
	}
	return http.StatusOK, importResultBody{Created: len(im.Created), Updated: len(im.Updated), Unchanged: im.Unchanged}, nil
}

// importInvalid is the refusal of a list with problems: the first
// maxProblems of them, and how many there were.
func importInvalid(problems []staffimport.Problem) *apiError {
	shown := problems[:min(len(problems), maxProblems)]
	return &apiError{status: http.StatusUnprocessableEntity, code: "import_invalid",
		params: map[string]any{"count": len(problems), "problems": shown}}
}

// personValues are a person's imported fields as an audit event's flat
// values.
func personValues(p people.NewPerson) map[string]string {
	return map[string]string{"staffId": p.StaffID, "name": p.Name, "trackId": p.TrackID, "rankId": p.RankID,
		"homeUnitId": p.HomeUnitID}
}
```

Modify `src/server/internal/httpapi/routes.go`:

```diff
diff --git a/src/server/internal/httpapi/routes.go b/src/server/internal/httpapi/routes.go
index 0423d2c..a6a3710 100644
--- a/src/server/internal/httpapi/routes.go
+++ b/src/server/internal/httpapi/routes.go
@@ -33,6 +33,8 @@ var routes = []route{
 	{method: http.MethodGet, path: "/api/v1/shift-types", access: member, handle: listShiftTypes},
 	{method: http.MethodPost, path: "/api/v1/shift-types", access: permitted, perm: rbac.ManageOrg, body: bodyOf[shiftTypeBody], handle: createShiftType},
 	{method: http.MethodPut, path: "/api/v1/shift-types/{id}", access: permitted, perm: rbac.ManageOrg, body: bodyOf[shiftTypeBody], handle: updateShiftType},
+	{method: http.MethodPost, path: "/api/v1/people/import", access: permitted, perm: rbac.ManagePeople, body: bodyOf[importBody],
+		maxBody: maxImportBytes, handle: importPeople},
 	{method: http.MethodPost, path: "/api/v1/line/link", access: member, body: bodyOf[startLinkBody], handle: startLineLink},
 	{method: http.MethodGet, path: "/api/v1/line/callback", access: member, handle: finishLineLink, failTo: lineFailed},
 	{method: http.MethodDelete, path: "/api/v1/line/link", access: member, handle: unlinkLine},
```

Modify `src/server/internal/httpapi/errors.go`:

```diff
diff --git a/src/server/internal/httpapi/errors.go b/src/server/internal/httpapi/errors.go
index d79d70e..98c4c7e 100644
--- a/src/server/internal/httpapi/errors.go
+++ b/src/server/internal/httpapi/errors.go
@@ -10,8 +10,10 @@ import (
 	"github.com/ChanatpakornS/Vein/src/server/internal/db"
 	"github.com/ChanatpakornS/Vein/src/server/internal/names"
 	"github.com/ChanatpakornS/Vein/src/server/internal/org"
+	"github.com/ChanatpakornS/Vein/src/server/internal/people"
 	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
 	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
+	"github.com/ChanatpakornS/Vein/src/server/internal/staffimport"
 	"github.com/ChanatpakornS/Vein/src/server/internal/track"
 )
 
@@ -85,6 +87,11 @@ var refusals = []refusal{
 	{shifttype.ErrInvalidLength, &apiError{status: http.StatusUnprocessableEntity, code: "shift_length_invalid"}},
 	{shifttype.ErrInvalidColour, &apiError{status: http.StatusUnprocessableEntity, code: "colour_invalid"}},
 	{shifttype.ErrDuplicateCode, &apiError{status: http.StatusConflict, code: "shift_code_taken"}},
+	{staffimport.ErrUnreadable, &apiError{status: http.StatusUnprocessableEntity, code: "import_unreadable"}},
+	{staffimport.ErrNoRows, &apiError{status: http.StatusUnprocessableEntity, code: "import_empty"}},
+	{staffimport.ErrTooManyRows, &apiError{status: http.StatusUnprocessableEntity, code: "import_too_large",
+		params: map[string]any{"max": staffimport.MaxRows}}},
+	{people.ErrDuplicateStaffID, &apiError{status: http.StatusConflict, code: "staff_id_taken"}},
 	{names.ErrEmpty, &apiError{status: http.StatusUnprocessableEntity, code: "name_required"}},
 	{names.ErrInvalid, &apiError{status: http.StatusUnprocessableEntity, code: "name_invalid"}},
 	{db.ErrNotFound, errNotFound},
```

Modify `src/server/internal/httpapi/openapi.json`:

```diff
diff --git a/src/server/internal/httpapi/openapi.json b/src/server/internal/httpapi/openapi.json
index 343df41..a1b3e1e 100644
--- a/src/server/internal/httpapi/openapi.json
+++ b/src/server/internal/httpapi/openapi.json
@@ -147,6 +147,24 @@
         }
       }
     },
+    "/people/import": {
+      "post": {
+        "operationId": "importPeople",
+        "x-vein-access": "permitted",
+        "x-vein-permission": "people.manage",
+        "summary": "Import a staff list (AC-05): the first sheet of an .xlsx file, a header row, then staff ID, name, track, rank and home unit in columns A to E, at most 5,000 people. Each row creates or updates one person, matched by staff ID ignoring the case of A to Z, with exactly one home membership; a list with any problem imports nothing and answers 422 import_invalid with params.problems (line, column, code) and params.count. Needs people.manage at the home unit of everyone it creates or changes, before and after. The body may be up to 4 MiB.",
+        "requestBody": { "required": true, "content": { "application/json": { "schema": { "$ref": "#/components/schemas/ImportPeople" } } } },
+        "responses": {
+          "200": { "description": "What the import did", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/ImportResult" } } } },
+          "400": { "$ref": "#/components/responses/Error" },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" },
+          "409": { "$ref": "#/components/responses/Error" },
+          "413": { "$ref": "#/components/responses/Error" },
+          "422": { "$ref": "#/components/responses/Error" }
+        }
+      }
+    },
     "/people/{id}/invite": {
       "post": {
         "operationId": "invitePerson",
@@ -515,6 +533,27 @@
           "unitId": { "type": "string", "format": "uuid", "description": "Absent for a type that applies across the organisation" }
         }
       },
+      "ImportPeople": {
+        "type": "object",
+        "required": ["file"],
+        "additionalProperties": false,
+        "properties": { "file": { "type": "string", "contentEncoding": "base64", "description": "The .xlsx file" } }
+      },
+      "ImportResult": {
+        "type": "object",
+        "required": ["created", "updated", "unchanged"],
+        "properties": { "created": { "type": "integer" }, "updated": { "type": "integer" }, "unchanged": { "type": "integer" } }
+      },
+      "ImportProblem": {
+        "type": "object",
+        "description": "One problem of an import_invalid refusal's params.problems",
+        "required": ["line", "column", "code"],
+        "properties": {
+          "line": { "type": "integer" },
+          "column": { "type": "string", "enum": ["staffId", "name", "track", "rank", "homeUnit"] },
+          "code": { "type": "string", "enum": ["staff_id_missing", "staff_id_invalid", "staff_id_repeated", "name_missing", "name_invalid", "track_unknown", "rank_unknown", "unit_unknown", "unit_ambiguous"] }
+        }
+      },
       "StartLineLink": {
         "type": "object",
         "required": ["consent"],
```

- [ ] **Step 4: Run every check**

Run in `src/server`:

```sh
gofmt -l . && go vet ./...
go test -count=1 ./internal/people/ ./internal/audit/ ./internal/httpapi/
go test -race -count=1 ./...
```

Then in `src/web`: `pnpm gen:api && pnpm check:api && pnpm typecheck && pnpm test`.

Expected: `gofmt` prints nothing and every command exits 0.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add src/server/internal/people/import_test.go \
  src/server/internal/audit/recordall_test.go \
  src/server/internal/httpapi/people_test.go \
  src/server/internal/httpapi/vein023_acceptance_test.go \
  src/server/internal/people/import.go \
  src/server/internal/audit/audit.go \
  src/server/internal/httpapi/api.go \
  src/server/internal/httpapi/people.go \
  src/server/internal/httpapi/routes.go \
  src/server/internal/httpapi/errors.go \
  src/server/internal/httpapi/openapi.json \
  src/web/src/api/schema.ts
git commit -m "<ticket> feat: import people over the API"
```

---

### Task 6: Manage people and list role assignments (AC-05 in part, AC-06 in part)

The rest of AC-05's server side, and the list the roles screen needs.

- **`GET /people`:** the people at home where the caller holds
  `people.manage`, with their secondary units.
- **Memberships:** `POST /people/{id}/memberships` and
  `DELETE /people/{id}/memberships/{unitId}`, checked at the person's home
  and at the unit; the home membership cannot be removed (409
  `home_membership`).
- **`PUT /people/{id}/active`:** deactivating needs the same cover as an
  invite (every permission of each of the person's roles), refuses the last
  Org Admin (409 `last_org_admin`) and ends their sessions
  (`auth.EndSessions`); `person.deactivated` and `person.reactivated` are
  audited. Invites already exist (`POST /people/{id}/invite`, Plan 2).
- **`GET /role-assignments`:** the assignments at units where the caller
  holds `roles.manage`, with each person's staff ID and name.

**Files:**
- Create: `src/server/internal/people/manage.go`
- Modify: `src/server/internal/auth/store.go`, `src/server/internal/rbac/store.go`, `src/server/internal/httpapi/people.go`, `src/server/internal/httpapi/roles.go`, `src/server/internal/httpapi/routes.go`, `src/server/internal/httpapi/errors.go`, `src/server/internal/httpapi/openapi.json`
- Test: `src/server/internal/people/manage_test.go`, `src/server/internal/auth/end_sessions_test.go`, `src/server/internal/httpapi/admin_qa_helpers_test.go`, `src/server/internal/httpapi/manage_people_test.go`, `src/server/internal/httpapi/vein023_acceptance_test.go`
- Regenerate: `src/web/src/api/schema.ts` (`pnpm gen:api`)

- [ ] **Step 1: Write the failing tests**

Create `src/server/internal/people/manage_test.go`:

```go
package people_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-05: List returns every person with their memberships; a secondary
// membership can be ended, the home one cannot; a person can be
// deactivated and reactivated.
func TestAC05PeopleAreListedAndManaged(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	f := newFixture(t, pool)
	var ann people.Person
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		var err error
		if ann, err = people.Create(ctx, tx, f.rn("N002", f.ward5A.ID)); err != nil {
			return err
		}
		if _, err = people.Create(ctx, tx, f.rn("N001", f.ward5B.ID)); err != nil {
			return err
		}
		return people.AddSecondary(ctx, tx, ann.ID, f.ward5B.ID)
	})
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		list, err := people.List(ctx, tx)
		if err != nil {
			return err
		}
		if len(list) != 2 || list[0].StaffID != "N001" || list[0].SecondaryUnitIDs != nil ||
			list[1].ID != ann.ID || list[1].HomeUnitID != f.ward5A.ID || len(list[1].SecondaryUnitIDs) != 1 || !list[1].Active {
			t.Errorf("List = %+v", list)
		}
		return nil
	})
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		if err := people.RemoveSecondary(ctx, tx, ann.ID, f.ward5A.ID); !errors.Is(err, people.ErrHomeMembership) {
			t.Errorf("remove the home unit = %v, want ErrHomeMembership", err)
		}
		if err := people.RemoveSecondary(ctx, tx, ann.ID, f.org.RootUnitID); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("remove a unit she is not in = %v, want ErrNotFound", err)
		}
		return people.RemoveSecondary(ctx, tx, ann.ID, f.ward5B.ID)
	})
	if got := get(t, pool, f.org.ID, ann.ID); got.SecondaryUnitIDs != nil {
		t.Errorf("after removing Ward 5B: %+v", got)
	}
	for _, c := range []struct {
		active, changed bool
	}{{false, true}, {false, false}, {true, true}} {
		testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
			changed, err := people.SetActive(ctx, tx, ann.ID, c.active)
			if err == nil && changed != c.changed {
				t.Errorf("SetActive(%v) changed = %v, want %v", c.active, changed, c.changed)
			}
			return err
		})
		if got := get(t, pool, f.org.ID, ann.ID); got.Active != c.active {
			t.Errorf("active = %v, want %v", got.Active, c.active)
		}
	}
}

// AC-58: another organisation's person reads as missing.
func TestAC58AnotherOrganisationsPersonCannotBeManaged(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	f, other := newFixture(t, pool), newFixture(t, pool)
	var theirs people.Person
	testdb.InOrg(t, pool, other.org.ID, func(tx pgx.Tx) error {
		var err error
		theirs, err = people.Create(ctx, tx, other.rn("N001", other.ward5A.ID))
		if err == nil {
			err = people.AddSecondary(ctx, tx, theirs.ID, other.ward5B.ID)
		}
		return err
	})
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		if _, err := people.SetActive(ctx, tx, theirs.ID, false); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("SetActive = %v, want ErrNotFound", err)
		}
		if err := people.RemoveSecondary(ctx, tx, theirs.ID, other.ward5B.ID); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("RemoveSecondary = %v, want ErrNotFound", err)
		}
		list, err := people.List(ctx, tx)
		if err == nil && len(list) != 0 {
			t.Errorf("List = %+v, want none of the other organisation's", list)
		}
		return err
	})
	if got := get(t, pool, other.org.ID, theirs.ID); !got.Active || len(got.SecondaryUnitIDs) != 1 {
		t.Errorf("the other organisation's person = %+v, want them unchanged", got)
	}
}
```

Create `src/server/internal/auth/end_sessions_test.go`:

```go
package auth_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-05: EndSessions ends every session of a person, as deactivating them
// does, so reactivating them later brings none back.
func TestAC05EndSessionsEndsAPersonsSessions(t *testing.T) {
	f := newFixture(t, testdb.New(t), "A0001")
	s, err := f.withCode(t, f.invite(t, t0), t0)
	if err != nil {
		t.Fatal(err)
	}
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		return auth.EndSessions(context.Background(), tx, f.person.ID)
	})
	if _, err := f.lookup(t, s.Token, t0); !errors.Is(err, auth.ErrNoSession) {
		t.Errorf("Lookup after EndSessions = %v, want ErrNoSession", err)
	}
}
```

Modify `src/server/internal/httpapi/admin_qa_helpers_test.go`:

```diff
diff --git a/src/server/internal/httpapi/admin_qa_helpers_test.go b/src/server/internal/httpapi/admin_qa_helpers_test.go
index 8f39d11..85144e5 100644
--- a/src/server/internal/httpapi/admin_qa_helpers_test.go
+++ b/src/server/internal/httpapi/admin_qa_helpers_test.go
@@ -6,6 +6,7 @@ import (
 
 	"github.com/jackc/pgx/v5"
 
+	"github.com/ChanatpakornS/Vein/src/server/internal/people"
 	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
 	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
 )
@@ -24,3 +25,11 @@ func (o rbacOrg) shiftType() string {
 	})
 	return st.ID
 }
+
+// member commits a secondary membership of person personID in unit unitID.
+func (o rbacOrg) member(personID, unitID string) {
+	o.t.Helper()
+	testdb.InOrg(o.t, o.pool, o.org.ID, func(tx pgx.Tx) error {
+		return people.AddSecondary(context.Background(), tx, personID, unitID)
+	})
+}
```

Create `src/server/internal/httpapi/manage_people_test.go`:

```go
package httpapi

import (
	"net/http"
	"slices"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-05: an Org Admin lists people, adds and removes secondary memberships,
// and deactivates and reactivates people; each change is audited.
func TestAC05AnOrgAdminManagesPeople(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	list := decodeBody[[]personListBody](t, s.admin.mustDo(http.MethodGet, "/api/v1/people", nil, http.StatusOK))
	var staffID string
	var staffIDs []string
	for _, p := range list {
		staffIDs = append(staffIDs, p.StaffID)
		if p.StaffID == "S0001" {
			staffID = p.ID
		}
	}
	if !slices.Equal(staffIDs, []string{"A0001", "P0001", "S0001", "W0001", "X0001"}) {
		t.Fatalf("people = %v", staffIDs)
	}
	path := "/api/v1/people/" + staffID
	t.Run("AC-05/add and remove a secondary membership", func(t *testing.T) {
		p := decodeBody[personListBody](t, s.admin.mustDo(http.MethodPost, path+"/memberships",
			map[string]string{"unitId": s.surgery.ID}, http.StatusOK))
		if !slices.Equal(p.SecondaryUnitIDs, []string{s.surgery.ID}) || p.HomeUnitID != s.ward.ID {
			t.Errorf("after adding Surgery: %+v", p)
		}
		expectError(t, s.admin.do(http.MethodPost, path+"/memberships", map[string]string{"unitId": s.surgery.ID}),
			http.StatusConflict, "already_member")
		expectError(t, s.admin.do(http.MethodDelete, path+"/memberships/"+s.ward.ID, nil), http.StatusConflict, "home_membership")
		p = decodeBody[personListBody](t, s.admin.mustDo(http.MethodDelete, path+"/memberships/"+s.surgery.ID, nil, http.StatusOK))
		if len(p.SecondaryUnitIDs) != 0 {
			t.Errorf("after removing Surgery: %+v", p)
		}
	})
	t.Run("AC-05/deactivate ends their sessions and sign-in; reactivate", func(t *testing.T) {
		p := decodeBody[personListBody](t, s.admin.mustDo(http.MethodPut, path+"/active", map[string]bool{"active": false}, http.StatusOK))
		if p.Active {
			t.Errorf("after deactivating: %+v", p)
		}
		expectError(t, s.staff.do(http.MethodGet, "/api/v1/session", nil), http.StatusUnauthorized, "no_session")
		expectError(t, s.client(t).do(http.MethodPost, "/api/v1/session", map[string]string{"staffId": "S0001", "password": testPassword}),
			http.StatusUnauthorized, "invalid_credentials")
		s.admin.mustDo(http.MethodPut, path+"/active", map[string]bool{"active": true}, http.StatusOK)
		s.client(t).mustDo(http.MethodPost, "/api/v1/session", map[string]string{"staffId": "S0001", "password": testPassword}, http.StatusOK)
	})
	t.Run("AC-50/every change is audited", func(t *testing.T) {
		for action, n := range map[string]int{"person.membership_added": 1, "person.membership_removed": 1,
			"person.deactivated": 1, "person.reactivated": 1} {
			if got := s.events(t, action); len(got) != n || got[0].TargetID != staffID || got[0].ActorPersonID != s.adminID {
				t.Errorf("%s = %+v", action, got)
			}
		}
		if d := s.events(t, "person.deactivated"); d[0].Before["active"] != "true" || d[0].After["active"] != "false" {
			t.Errorf("person.deactivated = %+v", d)
		}
	})
	t.Run("AC-05/the last Org Admin cannot be deactivated", func(t *testing.T) {
		expectError(t, s.admin.do(http.MethodPut, "/api/v1/people/"+s.adminID+"/active", map[string]bool{"active": false}),
			http.StatusConflict, "last_org_admin")
	})
}

// AC-06: people.manage at a unit covers the people at home in its subtree,
// and not a person who holds more than the caller.
func TestAC06PeopleAreManagedWithinScope(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	// wardAdmin holds roles.manage and people.manage at Surgery.
	list := decodeBody[[]personListBody](t, s.wardAdmin.mustDo(http.MethodGet, "/api/v1/people", nil, http.StatusOK))
	ids := map[string]string{}
	for _, p := range list {
		ids[p.StaffID] = p.ID
	}
	if _, ok := ids["A0001"]; ok || len(ids) != 4 {
		t.Errorf("wardAdmin sees %v, want the four at home in Ward 5A and not the admin", ids)
	}
	expectError(t, s.wardAdmin.do(http.MethodPost, "/api/v1/people/"+ids["S0001"]+"/memberships",
		map[string]string{"unitId": s.org.RootUnitID}), http.StatusForbidden, "forbidden")
	// The approver holds trade.approve at Surgery, which wardAdmin does not.
	expectError(t, s.wardAdmin.do(http.MethodPut, "/api/v1/people/"+ids["P0001"]+"/active",
		map[string]bool{"active": false}), http.StatusForbidden, "forbidden")
	s.wardAdmin.mustDo(http.MethodPut, "/api/v1/people/"+ids["X0001"]+"/active", map[string]bool{"active": false}, http.StatusOK)

	assignments := decodeBody[[]listedAssignmentBody](t, s.wardAdmin.mustDo(http.MethodGet, "/api/v1/role-assignments", nil, http.StatusOK))
	all := decodeBody[[]listedAssignmentBody](t, s.admin.mustDo(http.MethodGet, "/api/v1/role-assignments", nil, http.StatusOK))
	if len(all) != 4 || len(assignments) != 3 {
		t.Errorf("assignments: admin sees %d, wardAdmin %d; want 4 and the 3 below Surgery", len(all), len(assignments))
	}
	for _, a := range assignments {
		if a.UnitID == s.org.RootUnitID || a.PersonName == "" || a.StaffID == "" {
			t.Errorf("wardAdmin sees %+v", a)
		}
	}
}

// AC-58: another organisation's person and unit read as missing.
func TestAC58AnotherOrganisationsPeopleAreNotFound(t *testing.T) {
	pool := testdb.New(t)
	s := setUpStaffed(t, newOrgFixture(t, pool, nil))
	other := newOrgFixture(t, pool, nil)
	olga := other.addPerson(t, "O0001", "Olga", other.ward.ID)
	mine := s.addPerson(t, "M0001", "Mia", s.ward.ID)
	expectError(t, s.admin.do(http.MethodPut, "/api/v1/people/"+olga.ID+"/active", map[string]bool{"active": false}),
		http.StatusNotFound, "not_found")
	expectError(t, s.admin.do(http.MethodPost, "/api/v1/people/"+olga.ID+"/memberships", map[string]string{"unitId": s.surgery.ID}),
		http.StatusNotFound, "not_found")
	expectError(t, s.admin.do(http.MethodPost, "/api/v1/people/"+mine.ID+"/memberships", map[string]string{"unitId": other.surgery.ID}),
		http.StatusNotFound, "not_found")
	for _, p := range decodeBody[[]personListBody](t, s.admin.mustDo(http.MethodGet, "/api/v1/people", nil, http.StatusOK)) {
		if p.ID == olga.ID {
			t.Errorf("the list shows the other organisation's Olga")
		}
	}
}
```

Modify `src/server/internal/httpapi/vein023_acceptance_test.go`:

```diff
diff --git a/src/server/internal/httpapi/vein023_acceptance_test.go b/src/server/internal/httpapi/vein023_acceptance_test.go
index 78d1c56..893979d 100644
--- a/src/server/internal/httpapi/vein023_acceptance_test.go
+++ b/src/server/internal/httpapi/vein023_acceptance_test.go
@@ -417,6 +417,14 @@ func TestAC58EveryPermittedRouteRefusesAMissingPermissionWith403(t *testing.T) {
 				full, body = strings.ReplaceAll(full, "{id}", a.ward.ID), `{"name":"Probe `+target.StaffID+`"}`
 			case "POST /tracks":
 				body = `{"name":"Probe ` + target.StaffID + `","ranks":["R1"]}`
+			case "GET /people", "GET /role-assignments":
+			case "POST /people/{id}/memberships":
+				full, body = strings.ReplaceAll(full, "{id}", target.ID), `{"unitId":"`+a.medicine.ID+`"}`
+			case "DELETE /people/{id}/memberships/{unitId}":
+				a.member(target.ID, a.medicine.ID)
+				full = strings.NewReplacer("{id}", target.ID, "{unitId}", a.medicine.ID).Replace(full)
+			case "PUT /people/{id}/active":
+				full, body = strings.ReplaceAll(full, "{id}", target.ID), `{"active":false}`
 			case "POST /people/import":
 				body = `{"file":""}`
 			case "POST /shift-types", "PUT /shift-types/{id}":
```

- [ ] **Step 2: Run them and watch them fail**

Run (in `src/server`): `go test -count=1 ./internal/people/ ./internal/auth/ ./internal/httpapi/`

Expected: FAIL; the packages fail to compile: `people.List`, `auth.EndSessions` and the new response bodies do not exist yet.

- [ ] **Step 3: Implement**

Create `src/server/internal/people/manage.go`:

```go
package people

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// ErrHomeMembership reports removing a person's home membership, which
// every person keeps (AC-05); an import or a new home replaces it.
var ErrHomeMembership = errors.New("a person's home unit cannot be removed")

// List returns every person of the organisation tx is scoped to, by staff
// ID, each as Get returns them.
func List(ctx context.Context, tx pgx.Tx) ([]Person, error) {
	rows, err := tx.Query(ctx, `
		SELECT p.id::text, p.staff_id, p.name, p.track_id::text, p.rank_id::text, r.level, p.active,
		       coalesce(h.unit_id::text, ''),
		       coalesce(array_agg(s.unit_id::text ORDER BY s.unit_id) FILTER (WHERE s.unit_id IS NOT NULL), '{}')
		FROM persons p
		JOIN ranks r ON r.org_id = p.org_id AND r.track_id = p.track_id AND r.id = p.rank_id
		LEFT JOIN memberships h ON h.org_id = p.org_id AND h.person_id = p.id AND h.is_home
		LEFT JOIN memberships s ON s.org_id = p.org_id AND s.person_id = p.id AND NOT s.is_home
		GROUP BY p.id, p.staff_id, p.name, p.track_id, p.rank_id, r.level, p.active, h.unit_id
		ORDER BY p.staff_id, p.id`)
	if err != nil {
		return nil, fmt.Errorf("list people: %w", err)
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Person, error) {
		var p Person
		err := row.Scan(&p.ID, &p.StaffID, &p.Name, &p.TrackID, &p.RankID, &p.RankLevel, &p.Active, &p.HomeUnitID, &p.SecondaryUnitIDs)
		if len(p.SecondaryUnitIDs) == 0 {
			p.SecondaryUnitIDs = nil
		}
		return p, err
	})
	if err != nil {
		return nil, fmt.Errorf("list people: %w", err)
	}
	return list, nil
}

// RemoveSecondary ends person personID's secondary membership of unit
// unitID (AC-05). A person, unit or membership that is not the
// organisation's returns an error wrapping db.ErrNotFound, and the person's
// home unit one wrapping ErrHomeMembership.
func RemoveSecondary(ctx context.Context, tx pgx.Tx, personID, unitID string) error {
	for _, id := range []string{personID, unitID} {
		if err := db.CheckID(id); err != nil {
			return fmt.Errorf("remove secondary unit: %w", err)
		}
	}
	var home *bool
	err := tx.QueryRow(ctx, `
		WITH gone AS (
			DELETE FROM memberships WHERE person_id = $1 AND unit_id = $2 AND NOT is_home RETURNING is_home
		)
		SELECT coalesce((SELECT is_home FROM gone), (SELECT is_home FROM memberships WHERE person_id = $1 AND unit_id = $2))`,
		personID, unitID).Scan(&home)
	switch {
	case err != nil:
		return fmt.Errorf("remove secondary unit: %w", err)
	case home == nil:
		return fmt.Errorf("remove secondary unit: membership: %w", db.ErrNotFound)
	case *home:
		return fmt.Errorf("remove secondary unit: %w", ErrHomeMembership)
	}
	return nil
}

// SetActive activates or deactivates person id (AC-05) and reports whether
// that changed anything. An inactive person cannot sign in, and their
// sessions stop working; the caller ends them, and checks first that the
// organisation keeps an Org Admin (rbac.CheckNotLastOrgAdmin). A person who
// is not the organisation's returns an error wrapping db.ErrNotFound.
func SetActive(ctx context.Context, tx pgx.Tx, id string, active bool) (bool, error) {
	if err := db.CheckID(id); err != nil {
		return false, fmt.Errorf("set active: %w", err)
	}
	var was bool
	err := tx.QueryRow(ctx, `
		UPDATE persons p SET active = $2 FROM persons old
		WHERE p.id = $1 AND old.org_id = p.org_id AND old.id = p.id
		RETURNING old.active`, id, active).Scan(&was)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, fmt.Errorf("set active: person %q: %w", id, db.ErrNotFound)
	}
	if err != nil {
		return false, fmt.Errorf("set active: %w", err)
	}
	return was != active, nil
}
```

Modify `src/server/internal/auth/store.go`:

```diff
diff --git a/src/server/internal/auth/store.go b/src/server/internal/auth/store.go
index 6e9ea89..24b2f6e 100644
--- a/src/server/internal/auth/store.go
+++ b/src/server/internal/auth/store.go
@@ -418,3 +418,15 @@ func writeError(err error) error {
 	}
 	return err
 }
+
+// EndSessions ends every session of person personID in the organisation tx
+// is scoped to, as deactivating them does (AC-05).
+func EndSessions(ctx context.Context, tx pgx.Tx, personID string) error {
+	if err := db.CheckID(personID); err != nil {
+		return nil
+	}
+	if _, err := tx.Exec(ctx, "DELETE FROM sessions WHERE person_id = $1", personID); err != nil {
+		return fmt.Errorf("end sessions: %w", err)
+	}
+	return nil
+}
```

Modify `src/server/internal/rbac/store.go`:

```diff
diff --git a/src/server/internal/rbac/store.go b/src/server/internal/rbac/store.go
index ec784bf..168ba5e 100644
--- a/src/server/internal/rbac/store.go
+++ b/src/server/internal/rbac/store.go
@@ -454,3 +454,35 @@ func writeError(err error) error {
 	}
 	return err
 }
+
+// Listed is an assignment with its person's staff ID and name, as a list of
+// assignments shows it.
+type Listed struct {
+	Assignment
+	StaffID, PersonName string
+}
+
+// ListAssignments returns every assignment of the organisation tx is scoped
+// to, by unit, then the person's staff ID.
+func ListAssignments(ctx context.Context, tx pgx.Tx) ([]Listed, error) {
+	rows, err := tx.Query(ctx, `
+		SELECT ra.id::text, ra.person_id::text, ra.unit_id::text, coalesce(ra.builtin_role, ''), coalesce(ra.role_id::text, ''),
+		       p.staff_id, p.name
+		FROM role_assignments ra
+		JOIN persons p ON p.org_id = ra.org_id AND p.id = ra.person_id
+		ORDER BY ra.unit_id, p.staff_id, ra.id`)
+	if err != nil {
+		return nil, fmt.Errorf("list assignments: %w", err)
+	}
+	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Listed, error) {
+		var l Listed
+		var builtin string
+		err := row.Scan(&l.ID, &l.PersonID, &l.UnitID, &builtin, &l.Role.CustomID, &l.StaffID, &l.PersonName)
+		l.Role.Builtin = BuiltinRole(builtin)
+		return l, err
+	})
+	if err != nil {
+		return nil, fmt.Errorf("list assignments: %w", err)
+	}
+	return list, nil
+}
```

Modify `src/server/internal/httpapi/people.go`:

```diff
diff --git a/src/server/internal/httpapi/people.go b/src/server/internal/httpapi/people.go
index fbf6f24..ebb5389 100644
--- a/src/server/internal/httpapi/people.go
+++ b/src/server/internal/httpapi/people.go
@@ -3,9 +3,13 @@ package httpapi
 import (
 	"bytes"
 	"net/http"
+	"strconv"
+	"strings"
 
 	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
+	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
 	"github.com/ChanatpakornS/Vein/src/server/internal/people"
+	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
 	"github.com/ChanatpakornS/Vein/src/server/internal/staffimport"
 	"github.com/ChanatpakornS/Vein/src/server/internal/track"
 )
@@ -104,3 +108,177 @@ func personValues(p people.NewPerson) map[string]string {
 	return map[string]string{"staffId": p.StaffID, "name": p.Name, "trackId": p.TrackID, "rankId": p.RankID,
 		"homeUnitId": p.HomeUnitID}
 }
+
+// personListBody is a person as the people screen shows them.
+type personListBody struct {
+	ID               string   `json:"id"`
+	StaffID          string   `json:"staffId"`
+	Name             string   `json:"name"`
+	TrackID          string   `json:"trackId"`
+	RankID           string   `json:"rankId"`
+	HomeUnitID       string   `json:"homeUnitId"`
+	SecondaryUnitIDs []string `json:"secondaryUnitIds"`
+	Active           bool     `json:"active"`
+}
+
+func personListOf(p people.Person) personListBody {
+	secondary := p.SecondaryUnitIDs
+	if secondary == nil {
+		secondary = []string{}
+	}
+	return personListBody{ID: p.ID, StaffID: p.StaffID, Name: p.Name, TrackID: p.TrackID, RankID: p.RankID,
+		HomeUnitID: p.HomeUnitID, SecondaryUnitIDs: secondary, Active: p.Active}
+}
+
+// listPeople returns, by staff ID, the people whose home unit the caller
+// holds people.manage at (AC-05).
+func listPeople(c *call) (int, any, error) {
+	if err := c.authorizeAnywhere(); err != nil {
+		return 0, nil, err
+	}
+	tree, err := c.loadTree()
+	if err != nil {
+		return 0, nil, err
+	}
+	all, err := people.List(c.ctx, c.tx)
+	if err != nil {
+		return 0, nil, err
+	}
+	out := []personListBody{}
+	for _, p := range all {
+		ok, err := c.grants.Allows(tree, rbac.ManagePeople, p.HomeUnitID)
+		if err != nil {
+			return 0, nil, err
+		}
+		if ok {
+			out = append(out, personListOf(p))
+		}
+	}
+	return http.StatusOK, out, nil
+}
+
+type membershipBody struct {
+	UnitID string `json:"unitId"`
+}
+
+// addMembership gives a person a secondary unit (AC-05, AC-23). It needs
+// people.manage at the person's home unit and at the new unit.
+func addMembership(c *call) (int, any, error) {
+	in := c.body.(*membershipBody)
+	p, err := c.managedPerson()
+	if err != nil {
+		return 0, nil, err
+	}
+	if err := c.authorize(in.UnitID); err != nil {
+		return 0, nil, err
+	}
+	if err := people.AddSecondary(c.ctx, c.tx, p.ID, in.UnitID); err != nil {
+		return 0, nil, err
+	}
+	return c.membershipChanged("person.membership_added", p, nil, map[string]string{"unitId": strings.ToLower(in.UnitID)})
+}
+
+// removeMembership ends a secondary membership; it needs people.manage at
+// the person's home unit and at the unit.
+func removeMembership(c *call) (int, any, error) {
+	p, err := c.managedPerson()
+	if err != nil {
+		return 0, nil, err
+	}
+	unitID := c.r.PathValue("unitId")
+	if err := c.authorize(unitID); err != nil {
+		return 0, nil, err
+	}
+	if err := people.RemoveSecondary(c.ctx, c.tx, p.ID, unitID); err != nil {
+		return 0, nil, err
+	}
+	return c.membershipChanged("person.membership_removed", p, map[string]string{"unitId": strings.ToLower(unitID)}, nil)
+}
+
+// membershipChanged records a membership change and answers the person as
+// they are now.
+func (c *call) membershipChanged(action string, p people.Person, before, after map[string]string) (int, any, error) {
+	if err := c.record(audit.Event{Action: action, TargetType: "person", TargetID: p.ID, TargetLabel: p.Name,
+		ScopeUnitID: p.HomeUnitID, Before: before, After: after}); err != nil {
+		return 0, nil, err
+	}
+	now, err := people.Get(c.ctx, c.tx, p.ID)
+	if err != nil {
+		return 0, nil, err
+	}
+	return http.StatusOK, personListOf(now), nil
+}
+
+type activeBody struct {
+	Active *bool `json:"active"`
+}
+
+// setPersonActive deactivates or reactivates a person (AC-05). It needs
+// people.manage at their home unit and, like an invite, every permission of
+// each of their roles at its unit (AC-06). Deactivating ends their sessions,
+// and is refused for the organisation's last Org Admin.
+func setPersonActive(c *call) (int, any, error) {
+	in := c.body.(*activeBody)
+	if in.Active == nil {
+		return 0, nil, errBadRequest
+	}
+	p, err := c.managedPerson()
+	if err != nil {
+		return 0, nil, err
+	}
+	if err := c.checkCoversPerson(p.ID); err != nil {
+		return 0, nil, err
+	}
+	if !*in.Active {
+		if err := rbac.CheckNotLastOrgAdmin(c.ctx, c.tx, p.ID); err != nil {
+			return 0, nil, err
+		}
+	}
+	changed, err := people.SetActive(c.ctx, c.tx, p.ID, *in.Active)
+	if err != nil {
+		return 0, nil, err
+	}
+	if changed {
+		action := "person.reactivated"
+		if !*in.Active {
+			action = "person.deactivated"
+			if err := auth.EndSessions(c.ctx, c.tx, p.ID); err != nil {
+				return 0, nil, err
+			}
+		}
+		if err := c.record(audit.Event{Action: action, TargetType: "person", TargetID: p.ID, TargetLabel: p.Name,
+			ScopeUnitID: p.HomeUnitID, Before: map[string]string{"active": strconv.FormatBool(!*in.Active)},
+			After: map[string]string{"active": strconv.FormatBool(*in.Active)}}); err != nil {
+			return 0, nil, err
+		}
+	}
+	p.Active = *in.Active
+	return http.StatusOK, personListOf(p), nil
+}
+
+// managedPerson finds the person the path names and authorizes the call at
+// their home unit.
+func (c *call) managedPerson() (people.Person, error) {
+	p, err := people.Get(c.ctx, c.tx, c.r.PathValue("id"))
+	if err != nil {
+		return people.Person{}, err
+	}
+	if err := c.authorize(p.HomeUnitID); err != nil {
+		return people.Person{}, err
+	}
+	return p, nil
+}
+
+// checkCoversPerson refuses, with ErrEscalation, acting on a person who
+// holds a permission the caller lacks where they hold it.
+func (c *call) checkCoversPerson(personID string) error {
+	held, err := rbac.GrantsOf(c.ctx, c.tx, personID)
+	if err != nil {
+		return err
+	}
+	tree, err := c.loadTree()
+	if err != nil {
+		return err
+	}
+	return c.grants.CheckCovers(tree, held)
+}
```

Modify `src/server/internal/httpapi/roles.go`:

```diff
diff --git a/src/server/internal/httpapi/roles.go b/src/server/internal/httpapi/roles.go
index fd58c1e..ef43f9a 100644
--- a/src/server/internal/httpapi/roles.go
+++ b/src/server/internal/httpapi/roles.go
@@ -219,15 +219,7 @@ func invitePerson(c *call) (int, any, error) {
 	if err := c.authorize(p.HomeUnitID); err != nil {
 		return 0, nil, err
 	}
-	held, err := rbac.GrantsOf(c.ctx, c.tx, p.ID)
-	if err != nil {
-		return 0, nil, err
-	}
-	tree, err := c.loadTree()
-	if err != nil {
-		return 0, nil, err
-	}
-	if err := c.grants.CheckCovers(tree, held); err != nil {
+	if err := c.checkCoversPerson(p.ID); err != nil {
 		return 0, nil, err
 	}
 	code, expires, err := auth.Invite(c.ctx, c.tx, c.srv.Hasher, p.ID, c.now)
@@ -256,6 +248,41 @@ func (c *call) record(ev audit.Event) error {
 	return audit.Record(c.ctx, c.tx, audit.Person(c.principal.PersonID), ev)
 }
 
+// listedAssignmentBody is an assignment with its person's staff ID and
+// name.
+type listedAssignmentBody struct {
+	assignmentBody
+	StaffID    string `json:"staffId"`
+	PersonName string `json:"personName"`
+}
+
+// listAssignments returns the assignments at the units the caller holds
+// roles.manage at (AC-06), by unit, then staff ID.
+func listAssignments(c *call) (int, any, error) {
+	if err := c.authorizeAnywhere(); err != nil {
+		return 0, nil, err
+	}
+	tree, err := c.loadTree()
+	if err != nil {
+		return 0, nil, err
+	}
+	all, err := rbac.ListAssignments(c.ctx, c.tx)
+	if err != nil {
+		return 0, nil, err
+	}
+	out := []listedAssignmentBody{}
+	for _, a := range all {
+		ok, err := c.grants.Allows(tree, rbac.ManageRoles, a.UnitID)
+		if err != nil {
+			return 0, nil, err
+		}
+		if ok {
+			out = append(out, listedAssignmentBody{assignmentBody: assignmentOf(a.Assignment), StaffID: a.StaffID, PersonName: a.PersonName})
+		}
+	}
+	return http.StatusOK, out, nil
+}
+
 // recordAssignment records a change to assignment a, labelled with its
 // person's name.
 func (c *call) recordAssignment(action string, a rbac.Assignment, personName string, before, after map[string]string) error {
```

Modify `src/server/internal/httpapi/routes.go`:

```diff
diff --git a/src/server/internal/httpapi/routes.go b/src/server/internal/httpapi/routes.go
index a6a3710..5a604bc 100644
--- a/src/server/internal/httpapi/routes.go
+++ b/src/server/internal/httpapi/routes.go
@@ -22,6 +22,7 @@ var routes = []route{
 	{method: http.MethodPut, path: "/api/v1/session/password", access: signedIn, body: bodyOf[setPasswordBody], handle: setPassword},
 	{method: http.MethodGet, path: "/api/v1/roles", access: permitted, perm: rbac.ManageRoles, handle: listRoles},
 	{method: http.MethodPost, path: "/api/v1/roles", access: permitted, perm: rbac.ManageRoles, body: bodyOf[newRoleBody], handle: createRole},
+	{method: http.MethodGet, path: "/api/v1/role-assignments", access: permitted, perm: rbac.ManageRoles, handle: listAssignments},
 	{method: http.MethodPost, path: "/api/v1/role-assignments", access: permitted, perm: rbac.ManageRoles, body: bodyOf[newAssignmentBody], handle: assignRole},
 	{method: http.MethodDelete, path: "/api/v1/role-assignments/{id}", access: permitted, perm: rbac.ManageRoles, handle: unassignRole},
 	{method: http.MethodPost, path: "/api/v1/people/{id}/invite", access: permitted, perm: rbac.ManagePeople, handle: invitePerson},
@@ -33,6 +34,10 @@ var routes = []route{
 	{method: http.MethodGet, path: "/api/v1/shift-types", access: member, handle: listShiftTypes},
 	{method: http.MethodPost, path: "/api/v1/shift-types", access: permitted, perm: rbac.ManageOrg, body: bodyOf[shiftTypeBody], handle: createShiftType},
 	{method: http.MethodPut, path: "/api/v1/shift-types/{id}", access: permitted, perm: rbac.ManageOrg, body: bodyOf[shiftTypeBody], handle: updateShiftType},
+	{method: http.MethodGet, path: "/api/v1/people", access: permitted, perm: rbac.ManagePeople, handle: listPeople},
+	{method: http.MethodPost, path: "/api/v1/people/{id}/memberships", access: permitted, perm: rbac.ManagePeople, body: bodyOf[membershipBody], handle: addMembership},
+	{method: http.MethodDelete, path: "/api/v1/people/{id}/memberships/{unitId}", access: permitted, perm: rbac.ManagePeople, handle: removeMembership},
+	{method: http.MethodPut, path: "/api/v1/people/{id}/active", access: permitted, perm: rbac.ManagePeople, body: bodyOf[activeBody], handle: setPersonActive},
 	{method: http.MethodPost, path: "/api/v1/people/import", access: permitted, perm: rbac.ManagePeople, body: bodyOf[importBody],
 		maxBody: maxImportBytes, handle: importPeople},
 	{method: http.MethodPost, path: "/api/v1/line/link", access: member, body: bodyOf[startLinkBody], handle: startLineLink},
```

Modify `src/server/internal/httpapi/errors.go`:

```diff
diff --git a/src/server/internal/httpapi/errors.go b/src/server/internal/httpapi/errors.go
index 98c4c7e..cd894d3 100644
--- a/src/server/internal/httpapi/errors.go
+++ b/src/server/internal/httpapi/errors.go
@@ -92,6 +92,8 @@ var refusals = []refusal{
 	{staffimport.ErrTooManyRows, &apiError{status: http.StatusUnprocessableEntity, code: "import_too_large",
 		params: map[string]any{"max": staffimport.MaxRows}}},
 	{people.ErrDuplicateStaffID, &apiError{status: http.StatusConflict, code: "staff_id_taken"}},
+	{people.ErrAlreadyMember, &apiError{status: http.StatusConflict, code: "already_member"}},
+	{people.ErrHomeMembership, &apiError{status: http.StatusConflict, code: "home_membership"}},
 	{names.ErrEmpty, &apiError{status: http.StatusUnprocessableEntity, code: "name_required"}},
 	{names.ErrInvalid, &apiError{status: http.StatusUnprocessableEntity, code: "name_invalid"}},
 	{db.ErrNotFound, errNotFound},
```

Modify `src/server/internal/httpapi/openapi.json`:

```diff
diff --git a/src/server/internal/httpapi/openapi.json b/src/server/internal/httpapi/openapi.json
index a1b3e1e..0a0ff02 100644
--- a/src/server/internal/httpapi/openapi.json
+++ b/src/server/internal/httpapi/openapi.json
@@ -113,6 +113,17 @@
       }
     },
     "/role-assignments": {
+      "get": {
+        "operationId": "listAssignments",
+        "x-vein-access": "permitted",
+        "x-vein-permission": "roles.manage",
+        "summary": "The assignments at the units where the caller holds roles.manage, by unit, then staff ID (AC-06)",
+        "responses": {
+          "200": { "description": "The assignments", "content": { "application/json": { "schema": { "type": "array", "items": { "$ref": "#/components/schemas/ListedAssignment" } } } } },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" }
+        }
+      },
       "post": {
         "operationId": "assignRole",
         "x-vein-access": "permitted",
@@ -147,6 +158,76 @@
         }
       }
     },
+    "/people": {
+      "get": {
+        "operationId": "listPeople",
+        "x-vein-access": "permitted",
+        "x-vein-permission": "people.manage",
+        "summary": "The people at home in units where the caller holds people.manage, by staff ID (AC-05)",
+        "responses": {
+          "200": { "description": "The people", "content": { "application/json": { "schema": { "type": "array", "items": { "$ref": "#/components/schemas/PersonDetail" } } } } },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" }
+        }
+      }
+    },
+    "/people/{id}/memberships": {
+      "post": {
+        "operationId": "addMembership",
+        "x-vein-access": "permitted",
+        "x-vein-permission": "people.manage",
+        "summary": "Give a person a secondary unit (AC-05); needs people.manage at their home unit and at the unit",
+        "parameters": [{ "name": "id", "in": "path", "required": true, "schema": { "type": "string", "format": "uuid" } }],
+        "requestBody": { "required": true, "content": { "application/json": { "schema": { "$ref": "#/components/schemas/NewMembership" } } } },
+        "responses": {
+          "200": { "description": "The person", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/PersonDetail" } } } },
+          "400": { "$ref": "#/components/responses/Error" },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" },
+          "404": { "$ref": "#/components/responses/Error" },
+          "409": { "$ref": "#/components/responses/Error" },
+          "413": { "$ref": "#/components/responses/Error" }
+        }
+      }
+    },
+    "/people/{id}/memberships/{unitId}": {
+      "delete": {
+        "operationId": "removeMembership",
+        "x-vein-access": "permitted",
+        "x-vein-permission": "people.manage",
+        "summary": "End a secondary membership (AC-05); needs people.manage at the person's home unit and at the unit. The home unit cannot be removed (409 home_membership). Takes no body.",
+        "parameters": [
+          { "name": "id", "in": "path", "required": true, "schema": { "type": "string", "format": "uuid" } },
+          { "name": "unitId", "in": "path", "required": true, "schema": { "type": "string", "format": "uuid" } }
+        ],
+        "responses": {
+          "200": { "description": "The person", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/PersonDetail" } } } },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" },
+          "404": { "$ref": "#/components/responses/Error" },
+          "409": { "$ref": "#/components/responses/Error" }
+        }
+      }
+    },
+    "/people/{id}/active": {
+      "put": {
+        "operationId": "setPersonActive",
+        "x-vein-access": "permitted",
+        "x-vein-permission": "people.manage",
+        "summary": "Deactivate or reactivate a person (AC-05); needs people.manage at their home unit and every permission of each of their roles at its unit (AC-06). Deactivating ends their sessions; the last Org Admin cannot be deactivated (409 last_org_admin).",
+        "parameters": [{ "name": "id", "in": "path", "required": true, "schema": { "type": "string", "format": "uuid" } }],
+        "requestBody": { "required": true, "content": { "application/json": { "schema": { "$ref": "#/components/schemas/SetActive" } } } },
+        "responses": {
+          "200": { "description": "The person", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/PersonDetail" } } } },
+          "400": { "$ref": "#/components/responses/Error" },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" },
+          "404": { "$ref": "#/components/responses/Error" },
+          "409": { "$ref": "#/components/responses/Error" },
+          "413": { "$ref": "#/components/responses/Error" }
+        }
+      }
+    },
     "/people/import": {
       "post": {
         "operationId": "importPeople",
@@ -554,6 +635,44 @@
           "code": { "type": "string", "enum": ["staff_id_missing", "staff_id_invalid", "staff_id_repeated", "name_missing", "name_invalid", "track_unknown", "rank_unknown", "unit_unknown", "unit_ambiguous"] }
         }
       },
+      "PersonDetail": {
+        "type": "object",
+        "required": ["id", "staffId", "name", "trackId", "rankId", "homeUnitId", "secondaryUnitIds", "active"],
+        "properties": {
+          "id": { "type": "string", "format": "uuid" },
+          "staffId": { "type": "string" },
+          "name": { "type": "string" },
+          "trackId": { "type": "string", "format": "uuid" },
+          "rankId": { "type": "string", "format": "uuid" },
+          "homeUnitId": { "type": "string", "format": "uuid" },
+          "secondaryUnitIds": { "type": "array", "items": { "type": "string", "format": "uuid" } },
+          "active": { "type": "boolean" }
+        }
+      },
+      "NewMembership": {
+        "type": "object",
+        "required": ["unitId"],
+        "additionalProperties": false,
+        "properties": { "unitId": { "type": "string", "format": "uuid" } }
+      },
+      "SetActive": {
+        "type": "object",
+        "required": ["active"],
+        "additionalProperties": false,
+        "properties": { "active": { "type": "boolean" } }
+      },
+      "ListedAssignment": {
+        "type": "object",
+        "required": ["id", "personId", "unitId", "role", "staffId", "personName"],
+        "properties": {
+          "id": { "type": "string", "format": "uuid" },
+          "personId": { "type": "string", "format": "uuid" },
+          "unitId": { "type": "string", "format": "uuid" },
+          "role": { "$ref": "#/components/schemas/RoleRef" },
+          "staffId": { "type": "string" },
+          "personName": { "type": "string" }
+        }
+      },
       "StartLineLink": {
         "type": "object",
         "required": ["consent"],
```

- [ ] **Step 4: Run every check**

Run in `src/server`:

```sh
gofmt -l . && go vet ./...
go test -count=1 ./internal/people/ ./internal/auth/ ./internal/rbac/ ./internal/httpapi/
go test -race -count=1 ./...
```

Then in `src/web`: `pnpm gen:api && pnpm check:api && pnpm typecheck && pnpm test`.

Expected: `gofmt` prints nothing and every command exits 0.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add src/server/internal/people/manage_test.go \
  src/server/internal/auth/end_sessions_test.go \
  src/server/internal/httpapi/admin_qa_helpers_test.go \
  src/server/internal/httpapi/manage_people_test.go \
  src/server/internal/httpapi/vein023_acceptance_test.go \
  src/server/internal/people/manage.go \
  src/server/internal/auth/store.go \
  src/server/internal/rbac/store.go \
  src/server/internal/httpapi/people.go \
  src/server/internal/httpapi/roles.go \
  src/server/internal/httpapi/routes.go \
  src/server/internal/httpapi/errors.go \
  src/server/internal/httpapi/openapi.json \
  src/web/src/api/schema.ts
git commit -m "<ticket> feat: manage people and list role assignments"
```

---

### Task 7: Store the settings and the LINE channel (AC-08 in part)

Settings (AC-08) on the server: the trade cutoff, the default language
and the organisation's LINE Official Account.

- **Cutoff and language** are columns of `orgs` (migration 0013), 24 hours
  (1 to 720) and `th` by default, so a new organisation has them with no
  row to create. `GET /org` now also answers `defaultLanguage`, which the
  app starts in before anyone signs in (Task 9).
- **LINE:** `line_channels` holds the organisation's LINE Login channel ID
  and secret and its Messaging API channel access token, one row per
  organisation. The API answers only whether it is connected, the channel
  ID and since when; the audit records the channel ID only. PostgreSQL caps
  a regular expression's repetition count at 255, so the token's length is
  a separate check.
- **Linking uses it:** `startLineLink` and the callback build LINE Login
  from the organisation's channel (`Deps.NewLINE`), and fall back to the
  server's `VEIN_LINE_CHANNEL_*` channel while it has none.
- **Routes:** `GET` and `PUT /settings`, `PUT` and `DELETE /settings/line`,
  all needing `org.manage` at the root.

**Files:**
- Create: `src/server/internal/db/migrations/0013_settings.sql`, `src/server/internal/org/settings.go`, `src/server/internal/line/channel.go`, `src/server/internal/httpapi/settings.go`
- Modify: `src/server/internal/db/migration_pins_test.go`, `src/server/internal/httpapi/api.go`, `src/server/internal/httpapi/line.go`, `src/server/internal/httpapi/routes.go`, `src/server/internal/httpapi/errors.go`, `src/server/internal/httpapi/openapi.json`
- Test: `src/server/internal/org/settings_test.go`, `src/server/internal/line/channel_test.go`, `src/server/internal/httpapi/settings_test.go`, `src/server/internal/httpapi/vein023_acceptance_test.go`, `src/server/cmd/vein-api/serve_api_test.go`
- Regenerate: `src/web/src/api/schema.ts` (`pnpm gen:api`)

- [ ] **Step 1: Write the failing tests**

Create `src/server/internal/org/settings_test.go`:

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

// AC-08: a new organisation's trade cutoff is 24 hours and its language
// Thai; an Org Admin changes both, within their bounds.
func TestAC08SettingsDefaultsAndChanges(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "Hospital")
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		s, err := org.GetSettings(ctx, tx)
		if err == nil && s != (org.Settings{TradeCutoffHours: 24, DefaultLanguage: "th"}) {
			t.Errorf("new organisation's settings = %+v, want 24 hours and th", s)
		}
		return err
	})
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		for _, c := range []struct {
			in   org.Settings
			want error
		}{
			{org.Settings{TradeCutoffHours: 0, DefaultLanguage: "th"}, org.ErrInvalidCutoff},
			{org.Settings{TradeCutoffHours: 721, DefaultLanguage: "th"}, org.ErrInvalidCutoff},
			{org.Settings{TradeCutoffHours: 12, DefaultLanguage: "fr"}, org.ErrInvalidLanguage},
		} {
			if err := org.UpdateSettings(ctx, tx, c.in); !errors.Is(err, c.want) {
				t.Errorf("UpdateSettings(%+v) = %v, want %v", c.in, err, c.want)
			}
		}
		return org.UpdateSettings(ctx, tx, org.Settings{TradeCutoffHours: 720, DefaultLanguage: "en"})
	})
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		s, err := org.GetSettings(ctx, tx)
		if err == nil && s != (org.Settings{TradeCutoffHours: 720, DefaultLanguage: "en"}) {
			t.Errorf("settings = %+v, want 720 hours and en", s)
		}
		return err
	})
}

// AC-58: settings are read and written only in a transaction scoped to an
// organisation, and only that organisation's.
func TestAC58SettingsAreTheOrganisationsOwn(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	a, b := createOrg(t, pool, "A"), createOrg(t, pool, "B")
	testdb.InOrg(t, pool, a.ID, func(tx pgx.Tx) error {
		return org.UpdateSettings(ctx, tx, org.Settings{TradeCutoffHours: 6, DefaultLanguage: "en"})
	})
	testdb.InOrg(t, pool, b.ID, func(tx pgx.Tx) error {
		s, err := org.GetSettings(ctx, tx)
		if err == nil && s.TradeCutoffHours != 24 {
			t.Errorf("B's settings = %+v, want its own defaults", s)
		}
		return err
	})
	if err := testdb.InOrgRolledBack(t, pool, "6f1c2a52-6a0e-4c47-9d1a-0b5f7f2b1e01", func(tx pgx.Tx) error {
		return org.UpdateSettings(ctx, tx, org.Settings{TradeCutoffHours: 6, DefaultLanguage: "en"})
	}); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("an organisation that does not exist = %v, want ErrNotFound", err)
	}
}
```

Create `src/server/internal/line/channel_test.go`:

```go
package line_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

func validChannel() line.Channel {
	return line.Channel{LoginChannelID: "1650000000", LoginChannelSecret: "0123456789abcdef0123456789abcdef",
		MessagingToken: "eyJhbGciOiJIUzI1NiJ9.token+/=", ConnectedAt: t0}
}

// AC-08: an organisation connects its LINE Official Account, replaces it
// and disconnects it; another organisation never sees it.
func TestAC08AnOrganisationConnectsItsLINEChannel(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	a, b := newSignedIn(t, pool), newSignedIn(t, pool)
	testdb.InOrg(t, pool, a.org.ID, func(tx pgx.Tx) error {
		if _, err := line.GetChannel(ctx, tx); !errors.Is(err, line.ErrNoChannel) {
			t.Errorf("before connecting: %v, want ErrNoChannel", err)
		}
		ch := validChannel()
		if err := line.SaveChannel(ctx, tx, ch); err != nil {
			return err
		}
		ch.LoginChannelID = "1650000001"
		return line.SaveChannel(ctx, tx, ch)
	})
	testdb.InOrg(t, pool, a.org.ID, func(tx pgx.Tx) error {
		ch, err := line.GetChannel(ctx, tx)
		if err == nil && (ch.LoginChannelID != "1650000001" || !ch.ConnectedAt.Equal(t0)) {
			t.Errorf("channel = %+v, want the replacement", ch)
		}
		return err
	})
	testdb.InOrg(t, pool, b.org.ID, func(tx pgx.Tx) error {
		if _, err := line.GetChannel(ctx, tx); !errors.Is(err, line.ErrNoChannel) {
			t.Errorf("AC-58: B sees a channel: %v", err)
		}
		if removed, err := line.RemoveChannel(ctx, tx); err != nil || removed {
			t.Errorf("AC-58: B removed %v, %v; want nothing", removed, err)
		}
		return nil
	})
	testdb.InOrg(t, pool, a.org.ID, func(tx pgx.Tx) error {
		removed, err := line.RemoveChannel(ctx, tx)
		if err == nil && !removed {
			t.Error("A's channel was not removed")
		}
		return err
	})
	for _, bad := range []func(*line.Channel){
		func(c *line.Channel) { c.LoginChannelID = "abc" },
		func(c *line.Channel) { c.LoginChannelSecret = "0123456789ABCDEF0123456789ABCDEF" },
		func(c *line.Channel) { c.MessagingToken = "short" },
		func(c *line.Channel) { c.MessagingToken = "a token with spaces in it" },
	} {
		ch := validChannel()
		bad(&ch)
		testdb.InOrg(t, pool, a.org.ID, func(tx pgx.Tx) error {
			if err := line.SaveChannel(ctx, tx, ch); !errors.Is(err, line.ErrInvalidChannel) {
				t.Errorf("SaveChannel(%+v) = %v, want ErrInvalidChannel", ch, err)
			}
			return nil
		})
	}
}
```

Create `src/server/internal/httpapi/settings_test.go`:

```go
package httpapi

import (
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-08: an Org Admin sets the trade cutoff and the default language; the
// organisation's public face carries the language the app starts in.
func TestAC08AnOrgAdminChangesTheSettings(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	got := decodeBody[settingsBody](t, s.admin.mustDo(http.MethodGet, "/api/v1/settings", nil, http.StatusOK))
	if got.TradeCutoffHours != 24 || got.DefaultLanguage != "th" || got.Line.Connected {
		t.Errorf("defaults = %+v, want 24 hours, th, LINE not connected", got)
	}
	got = decodeBody[settingsBody](t, s.admin.mustDo(http.MethodPut, "/api/v1/settings",
		map[string]any{"tradeCutoffHours": 12, "defaultLanguage": "en"}, http.StatusOK))
	if got.TradeCutoffHours != 12 || got.DefaultLanguage != "en" {
		t.Errorf("after the change = %+v", got)
	}
	if o := decodeBody[orgBody](t, s.client(t).mustDo(http.MethodGet, "/api/v1/org", nil, http.StatusOK)); o.DefaultLanguage != "en" {
		t.Errorf("org = %+v, want the default language en", o)
	}
	expectError(t, s.admin.do(http.MethodPut, "/api/v1/settings", map[string]any{"tradeCutoffHours": 0, "defaultLanguage": "th"}),
		http.StatusUnprocessableEntity, "cutoff_invalid")
	expectError(t, s.admin.do(http.MethodPut, "/api/v1/settings", map[string]any{"tradeCutoffHours": 24, "defaultLanguage": "fr"}),
		http.StatusUnprocessableEntity, "language_invalid")
	// An approver of a unit does not manage the organisation's settings.
	expectError(t, s.approver.do(http.MethodGet, "/api/v1/settings", nil), http.StatusForbidden, "forbidden")
	if ev := s.events(t, "org.settings_changed"); len(ev) != 1 || ev[0].Before["tradeCutoffHours"] != "24" ||
		ev[0].After["tradeCutoffHours"] != "12" || ev[0].After["defaultLanguage"] != "en" {
		t.Errorf("org.settings_changed = %+v", ev)
	}
}

// channelLINE is fakeLINE for one channel: its consent screen names the
// channel, as LINE's does with client_id.
type channelLINE struct {
	fakeLINE
	channelID string
}

func (c channelLINE) AuthorizeURL(state, redirectURI string) string {
	return fakeLINE{}.AuthorizeURL(state, redirectURI) + "&" + url.Values{"client_id": {c.channelID}}.Encode()
}

var lineConnect = map[string]string{"loginChannelId": "1650000000", "loginChannelSecret": "0123456789abcdef0123456789abcdef",
	"messagingAccessToken": "eyJhbGciOiJIUzI1NiJ9.secret-token"}

// AC-08: an Org Admin connects the organisation's LINE Official Account;
// linking then goes through its own LINE Login channel, and the secret and
// token are never answered or audited.
func TestAC08LinkingUsesTheOrganisationsLINEChannel(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	var mu sync.Mutex
	var made []string
	s.srv = newServer(Deps{Pool: s.pool, BaseDomain: testBaseDomain, Hasher: fastHasher, Now: s.clock.Now,
		NewLINE: func(id, secret string) line.Provider {
			mu.Lock()
			defer mu.Unlock()
			made = append(made, id+":"+secret)
			return channelLINE{channelID: id}
		}}, routes)
	staff := s.signedIn(t, s.addPerson(t, "L0001", "Lin", s.ward.ID))
	expectError(t, staff.do(http.MethodPost, "/api/v1/line/link", map[string]bool{"consent": true}),
		http.StatusServiceUnavailable, "line_unavailable")

	b := s.admin.mustDo(http.MethodPut, "/api/v1/settings/line", lineConnect, http.StatusOK)
	if strings.Contains(string(b), lineConnect["loginChannelSecret"]) || strings.Contains(string(b), "secret-token") {
		t.Errorf("the answer carries a credential: %s", b)
	}
	if got := decodeBody[settingsBody](t, b); !got.Line.Connected || got.Line.LoginChannelID != "1650000000" || got.Line.ConnectedAt == nil {
		t.Errorf("settings = %+v, want LINE connected with channel 1650000000", got)
	}
	u := decodeBody[authorizeBody](t, staff.mustDo(http.MethodPost, "/api/v1/line/link", map[string]bool{"consent": true}, http.StatusOK))
	if !strings.Contains(u.AuthorizeURL, "client_id=1650000000") {
		t.Errorf("authorize URL = %s, want the organisation's channel", u.AuthorizeURL)
	}
	if len(made) == 0 || made[0] != "1650000000:0123456789abcdef0123456789abcdef" {
		t.Errorf("LINE Login made for %v, want the organisation's channel and secret", made)
	}
	ev := s.events(t, "org.line_connected")
	if len(ev) != 1 || ev[0].After["loginChannelId"] != "1650000000" || len(ev[0].After) != 1 {
		t.Errorf("org.line_connected = %+v, want the channel ID only", ev)
	}
	s.admin.mustDo(http.MethodDelete, "/api/v1/settings/line", nil, http.StatusNoContent)
	expectError(t, staff.do(http.MethodPost, "/api/v1/line/link", map[string]bool{"consent": true}),
		http.StatusServiceUnavailable, "line_unavailable")
	expectError(t, s.admin.do(http.MethodPut, "/api/v1/settings/line", map[string]string{"loginChannelId": "x",
		"loginChannelSecret": "y", "messagingAccessToken": "z"}), http.StatusUnprocessableEntity, "line_channel_invalid")
	if ev := s.events(t, "org.line_disconnected"); len(ev) != 1 {
		t.Errorf("org.line_disconnected = %+v", ev)
	}
}
```

Modify `src/server/internal/httpapi/vein023_acceptance_test.go`:

```diff
diff --git a/src/server/internal/httpapi/vein023_acceptance_test.go b/src/server/internal/httpapi/vein023_acceptance_test.go
index 893979d..5490d9b 100644
--- a/src/server/internal/httpapi/vein023_acceptance_test.go
+++ b/src/server/internal/httpapi/vein023_acceptance_test.go
@@ -417,7 +417,11 @@ func TestAC58EveryPermittedRouteRefusesAMissingPermissionWith403(t *testing.T) {
 				full, body = strings.ReplaceAll(full, "{id}", a.ward.ID), `{"name":"Probe `+target.StaffID+`"}`
 			case "POST /tracks":
 				body = `{"name":"Probe ` + target.StaffID + `","ranks":["R1"]}`
-			case "GET /people", "GET /role-assignments":
+			case "GET /people", "GET /role-assignments", "GET /settings", "DELETE /settings/line":
+			case "PUT /settings":
+				body = `{"tradeCutoffHours":12,"defaultLanguage":"en"}`
+			case "PUT /settings/line":
+				body = `{"loginChannelId":"1234567890","loginChannelSecret":"0123456789abcdef0123456789abcdef","messagingAccessToken":"abcdefghijklmnopqrstuvwxyz"}`
 			case "POST /people/{id}/memberships":
 				full, body = strings.ReplaceAll(full, "{id}", target.ID), `{"unitId":"`+a.medicine.ID+`"}`
 			case "DELETE /people/{id}/memberships/{unitId}":
```

Modify `src/server/cmd/vein-api/serve_api_test.go`:

```diff
diff --git a/src/server/cmd/vein-api/serve_api_test.go b/src/server/cmd/vein-api/serve_api_test.go
index c51c326..2d5957d 100644
--- a/src/server/cmd/vein-api/serve_api_test.go
+++ b/src/server/cmd/vein-api/serve_api_test.go
@@ -39,7 +39,7 @@ func TestServeAnswersTheAPIAtAnOrganisationsSubdomain(t *testing.T) {
 	}
 	req.Host = slug + ".vein.example"
 	a := do(client, req)
-	if a.err != nil || a.status != http.StatusOK || a.body != `{"name":"Serve Hospital","slug":"`+slug+`"}` {
+	if a.err != nil || a.status != http.StatusOK || a.body != `{"name":"Serve Hospital","slug":"`+slug+`","defaultLanguage":"th"}` {
 		t.Errorf("GET /api/v1/org at %s = %d %q (error %v), want %s", req.Host, a.status, a.body, a.err, o.Name)
 	}
 	req.Host = slug + ".localhost"
```

- [ ] **Step 2: Run them and watch them fail**

Run (in `src/server`): `go test -count=1 ./internal/org/ ./internal/line/ ./internal/httpapi/`

Expected: FAIL; the packages fail to compile: `org.GetSettings`, `line.SaveChannel` and `settingsBody` do not exist yet.

- [ ] **Step 3: Implement**

Create `src/server/internal/db/migrations/0013_settings.sql`:

```sql
-- Organisation settings (AC-08): the trade cutoff in hours (default 24,
-- which the rule engine and trading read from Plan 7), the default
-- language of the app (Thai), and the organisation's own LINE channels.
--
-- The two settings are columns of orgs, one value per organisation; the
-- organisation's row already exists, so a new organisation has the
-- defaults with no row to create. 720 hours (30 days) bounds the cutoff.
ALTER TABLE orgs
    ADD COLUMN trade_cutoff_hours integer NOT NULL DEFAULT 24
        CONSTRAINT orgs_trade_cutoff_check CHECK (trade_cutoff_hours BETWEEN 1 AND 720),
    ADD COLUMN default_language text NOT NULL DEFAULT 'th'
        CONSTRAINT orgs_default_language_check CHECK (default_language IN ('th', 'en'));

-- line_channels holds the organisation's connection to its LINE Official
-- Account: the LINE Login channel people link LINE through (AC-09), and the
-- Messaging API channel access token notifications will be pushed with
-- (Plan 9). Both channels belong to the organisation's own LINE provider,
-- so the user ID a link records is the one its Official Account pushes to.
-- The secret and the token are credentials: the API never answers them,
-- the audit log never records them, and only the server reads them. One row
-- per organisation; disconnecting deletes it. PostgreSQL caps a regular
-- expression's repetition count at 255, so the token's length is a
-- separate check. This table follows the server
-- README's tenancy rules.
CREATE TABLE line_channels (
    org_id                 uuid NOT NULL DEFAULT current_org_id() CONSTRAINT line_channels_org_id_fkey REFERENCES orgs (id),
    login_channel_id       text NOT NULL CONSTRAINT line_channels_login_id_format CHECK (login_channel_id ~ '^[0-9]{6,20}$'),
    login_channel_secret   text NOT NULL CONSTRAINT line_channels_login_secret_format CHECK (login_channel_secret ~ '^[0-9a-f]{32}$'),
    messaging_access_token text NOT NULL CONSTRAINT line_channels_token_format CHECK (
                               messaging_access_token ~ '^[A-Za-z0-9+/=._-]+$'
                               AND char_length(messaging_access_token) BETWEEN 20 AND 1000),
    connected_at           timestamptz NOT NULL,
    CONSTRAINT line_channels_pkey PRIMARY KEY (org_id)
);

ALTER TABLE line_channels ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON line_channels
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());
```

Modify `src/server/internal/db/migration_pins_test.go`:

```diff
diff --git a/src/server/internal/db/migration_pins_test.go b/src/server/internal/db/migration_pins_test.go
index 6bb3839..789cf27 100644
--- a/src/server/internal/db/migration_pins_test.go
+++ b/src/server/internal/db/migration_pins_test.go
@@ -28,6 +28,7 @@ var migrationPins = map[string]string{
 	"0010_line.sql":           "67ed21dbf2418a2b4884d84aa78c0dd53b544a09305e3d921349823ba846bc84",
 	"0011_staff_id_case.sql":  "6607f5c027dafbafd03b7533ddfbaa88d05508cb92f65dbf4e91a41206eb5812",
 	"0012_shift_types.sql":    "573f0b5d4ebdca2d7b3a42b73434205509352ee8dc4c405ebb2e865a801510e3",
+	"0013_settings.sql":       "6232d6f53d191326f94378134aae7c6bb12bfe4520f35b71f5d34cf9123d15cb",
 }
 
 func TestEmbeddedMigrationsMatchTheirPins(t *testing.T) {
```

Create `src/server/internal/org/settings.go`:

```go
package org

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// Settings are an organisation's own choices (AC-08).
type Settings struct {
	// TradeCutoffHours is how long before a shift starts trading on it
	// stops.
	TradeCutoffHours int
	// DefaultLanguage is the app's language until a person picks one: th or
	// en.
	DefaultLanguage string
}

// The bounds and defaults of Settings, as migration 0013 sets them.
const (
	DefaultTradeCutoffHours = 24
	MaxTradeCutoffHours     = 720
	DefaultLanguage         = "th"
)

// Languages are the languages the app speaks.
var Languages = []string{"th", "en"}

// Errors returned by UpdateSettings.
var (
	ErrInvalidCutoff   = errors.New("the trade cutoff is 1 to 720 hours")
	ErrInvalidLanguage = errors.New("the language is th or en")
)

// GetSettings returns the settings of the organisation tx is scoped to, or
// an error wrapping db.ErrNotFound without one.
func GetSettings(ctx context.Context, tx pgx.Tx) (Settings, error) {
	var s Settings
	err := tx.QueryRow(ctx, "SELECT trade_cutoff_hours, default_language FROM orgs WHERE id = current_org_id()").
		Scan(&s.TradeCutoffHours, &s.DefaultLanguage)
	if errors.Is(err, pgx.ErrNoRows) {
		return Settings{}, fmt.Errorf("settings: %w", db.ErrNotFound)
	}
	if err != nil {
		return Settings{}, fmt.Errorf("get settings: %w", err)
	}
	return s, nil
}

// UpdateSettings sets the settings of the organisation tx is scoped to. A
// cutoff outside 1 to MaxTradeCutoffHours returns ErrInvalidCutoff, and a
// language not in Languages ErrInvalidLanguage, before the database is
// reached. It writes in a savepoint, so a refusal leaves tx usable.
func UpdateSettings(ctx context.Context, tx pgx.Tx, s Settings) error {
	if s.TradeCutoffHours < 1 || s.TradeCutoffHours > MaxTradeCutoffHours {
		return ErrInvalidCutoff
	}
	if !slices.Contains(Languages, s.DefaultLanguage) {
		return ErrInvalidLanguage
	}
	return db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		tag, err := sp.Exec(ctx, "UPDATE orgs SET trade_cutoff_hours = $1, default_language = $2 WHERE id = current_org_id()",
			s.TradeCutoffHours, s.DefaultLanguage)
		if err != nil {
			return fmt.Errorf("update settings: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return fmt.Errorf("settings: %w", db.ErrNotFound)
		}
		return nil
	})
}
```

Create `src/server/internal/line/channel.go`:

```go
package line

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// Channel is an organisation's connection to its LINE Official Account
// (AC-08): the LINE Login channel people link LINE through, and the
// Messaging API channel access token notifications are sent with. The
// secret and the token are credentials: never answer, log or audit them.
type Channel struct {
	LoginChannelID     string
	LoginChannelSecret string
	MessagingToken     string
	ConnectedAt        time.Time
}

// Errors about an organisation's channel.
var (
	// ErrNoChannel reports an organisation that has not connected LINE.
	ErrNoChannel = errors.New("the organisation has not connected LINE")
	// ErrInvalidChannel reports a channel ID, secret or token that is not
	// in the form LINE gives it.
	ErrInvalidChannel = errors.New("the LINE channel ID, secret or token is not in LINE's form")
)

var (
	channelIDFormat = regexp.MustCompile(`^[0-9]{6,20}$`)
	secretFormat    = regexp.MustCompile(`^[0-9a-f]{32}$`)
	tokenFormat     = regexp.MustCompile(`^[A-Za-z0-9+/=._-]+$`)
)

// SaveChannel connects the organisation tx is scoped to to LINE with ch,
// replacing any channel it had, as connected at ch.ConnectedAt. A malformed
// field returns ErrInvalidChannel before the database is reached.
func SaveChannel(ctx context.Context, tx pgx.Tx, ch Channel) error {
	if !channelIDFormat.MatchString(ch.LoginChannelID) || !secretFormat.MatchString(ch.LoginChannelSecret) ||
		!tokenFormat.MatchString(ch.MessagingToken) ||
		len(ch.MessagingToken) < 20 || len(ch.MessagingToken) > 1000 {
		return fmt.Errorf("save LINE channel: %w", ErrInvalidChannel)
	}
	return db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		_, err := sp.Exec(ctx, `
			INSERT INTO line_channels (login_channel_id, login_channel_secret, messaging_access_token, connected_at)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (org_id) DO UPDATE SET login_channel_id = EXCLUDED.login_channel_id,
			    login_channel_secret = EXCLUDED.login_channel_secret,
			    messaging_access_token = EXCLUDED.messaging_access_token, connected_at = EXCLUDED.connected_at`,
			ch.LoginChannelID, ch.LoginChannelSecret, ch.MessagingToken, ch.ConnectedAt)
		if db.ConstraintViolated(err, "line_channels_org_id_fkey") {
			return fmt.Errorf("save LINE channel: organisation: %w", db.ErrNotFound)
		}
		if err != nil {
			return fmt.Errorf("save LINE channel: %w", err)
		}
		return nil
	})
}

// GetChannel returns the channel of the organisation tx is scoped to, or
// ErrNoChannel.
func GetChannel(ctx context.Context, tx pgx.Tx) (Channel, error) {
	var ch Channel
	err := tx.QueryRow(ctx,
		"SELECT login_channel_id, login_channel_secret, messaging_access_token, connected_at FROM line_channels").
		Scan(&ch.LoginChannelID, &ch.LoginChannelSecret, &ch.MessagingToken, &ch.ConnectedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Channel{}, ErrNoChannel
	}
	if err != nil {
		return Channel{}, fmt.Errorf("get LINE channel: %w", err)
	}
	return ch, nil
}

// RemoveChannel disconnects the organisation tx is scoped to from LINE and
// reports whether it was connected.
func RemoveChannel(ctx context.Context, tx pgx.Tx) (bool, error) {
	tag, err := tx.Exec(ctx, "DELETE FROM line_channels")
	if err != nil {
		return false, fmt.Errorf("remove LINE channel: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}
```

Create `src/server/internal/httpapi/settings.go`:

```go
package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
)

// settingsBody is the organisation's settings (AC-08). Line says whether
// the LINE Official Account is connected, never its secret or token.
type settingsBody struct {
	TradeCutoffHours int             `json:"tradeCutoffHours"`
	DefaultLanguage  string          `json:"defaultLanguage"`
	Line             lineChannelBody `json:"line"`
}

type lineChannelBody struct {
	Connected      bool       `json:"connected"`
	LoginChannelID string     `json:"loginChannelId,omitempty"`
	ConnectedAt    *time.Time `json:"connectedAt,omitempty"`
}

type settingsChangeBody struct {
	TradeCutoffHours int    `json:"tradeCutoffHours"`
	DefaultLanguage  string `json:"defaultLanguage"`
}

type lineConnectBody struct {
	LoginChannelID       string `json:"loginChannelId"`
	LoginChannelSecret   string `json:"loginChannelSecret"`
	MessagingAccessToken string `json:"messagingAccessToken"`
}

// authorizeRoot authorizes the call at the root: settings are the whole
// organisation's.
func (c *call) authorizeRoot() (string, error) {
	root, err := c.root()
	if err != nil {
		return "", err
	}
	return root, c.authorize(root)
}

// settings returns the body for the organisation's settings.
func (c *call) settings() (settingsBody, error) {
	s, err := org.GetSettings(c.ctx, c.tx)
	if err != nil {
		return settingsBody{}, err
	}
	b := settingsBody{TradeCutoffHours: s.TradeCutoffHours, DefaultLanguage: s.DefaultLanguage}
	ch, err := line.GetChannel(c.ctx, c.tx)
	switch {
	case err == nil:
		at := ch.ConnectedAt.UTC()
		b.Line = lineChannelBody{Connected: true, LoginChannelID: ch.LoginChannelID, ConnectedAt: &at}
	case !errors.Is(err, line.ErrNoChannel):
		return settingsBody{}, err
	}
	return b, nil
}

func getSettings(c *call) (int, any, error) {
	if _, err := c.authorizeRoot(); err != nil {
		return 0, nil, err
	}
	b, err := c.settings()
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, b, nil
}

// updateSettings sets the trade cutoff and the default language (AC-08).
func updateSettings(c *call) (int, any, error) {
	in := c.body.(*settingsChangeBody)
	root, err := c.authorizeRoot()
	if err != nil {
		return 0, nil, err
	}
	before, err := org.GetSettings(c.ctx, c.tx)
	if err != nil {
		return 0, nil, err
	}
	after := org.Settings{TradeCutoffHours: in.TradeCutoffHours, DefaultLanguage: in.DefaultLanguage}
	if err := org.UpdateSettings(c.ctx, c.tx, after); err != nil {
		return 0, nil, err
	}
	if before != after {
		if err := c.record(audit.Event{Action: "org.settings_changed", TargetType: "org", TargetID: c.orgID,
			TargetLabel: c.tree.Root().Name, ScopeUnitID: root, Before: settingsValues(before), After: settingsValues(after)}); err != nil {
			return 0, nil, err
		}
	}
	b, err := c.settings()
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, b, nil
}

func settingsValues(s org.Settings) map[string]string {
	return map[string]string{"tradeCutoffHours": strconv.Itoa(s.TradeCutoffHours), "defaultLanguage": s.DefaultLanguage}
}

// connectLine connects the organisation's LINE Official Account (AC-08):
// its LINE Login channel, which linking uses from then on, and its
// Messaging API token. The event records the channel ID only.
func connectLine(c *call) (int, any, error) {
	in := c.body.(*lineConnectBody)
	root, err := c.authorizeRoot()
	if err != nil {
		return 0, nil, err
	}
	if err := line.SaveChannel(c.ctx, c.tx, line.Channel{LoginChannelID: in.LoginChannelID,
		LoginChannelSecret: in.LoginChannelSecret, MessagingToken: in.MessagingAccessToken, ConnectedAt: c.now}); err != nil {
		return 0, nil, err
	}
	if err := c.record(audit.Event{Action: "org.line_connected", TargetType: "org", TargetID: c.orgID,
		TargetLabel: c.tree.Root().Name, ScopeUnitID: root,
		After: map[string]string{"loginChannelId": in.LoginChannelID}}); err != nil {
		return 0, nil, err
	}
	b, err := c.settings()
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, b, nil
}

// disconnectLine forgets the organisation's LINE channels.
func disconnectLine(c *call) (int, any, error) {
	root, err := c.authorizeRoot()
	if err != nil {
		return 0, nil, err
	}
	ch, err := line.GetChannel(c.ctx, c.tx)
	if errors.Is(err, line.ErrNoChannel) {
		return http.StatusNoContent, nil, nil
	}
	if err != nil {
		return 0, nil, err
	}
	if _, err := line.RemoveChannel(c.ctx, c.tx); err != nil {
		return 0, nil, err
	}
	if err := c.record(audit.Event{Action: "org.line_disconnected", TargetType: "org", TargetID: c.orgID,
		TargetLabel: c.tree.Root().Name, ScopeUnitID: root,
		Before: map[string]string{"loginChannelId": ch.LoginChannelID}}); err != nil {
		return 0, nil, err
	}
	return http.StatusNoContent, nil, nil
}

// lineProvider returns LINE Login for this organisation: its own channel
// once it has connected one, otherwise the server's channel, if it has one,
// otherwise nil.
func (c *call) lineProvider() (line.Provider, error) {
	ch, err := line.GetChannel(c.ctx, c.tx)
	switch {
	case errors.Is(err, line.ErrNoChannel):
		return c.srv.LINE, nil
	case err != nil:
		return nil, err
	}
	return c.srv.NewLINE(ch.LoginChannelID, ch.LoginChannelSecret), nil
}
```

Modify `src/server/internal/httpapi/api.go`:

```diff
diff --git a/src/server/internal/httpapi/api.go b/src/server/internal/httpapi/api.go
index aae6f0c..4915f9f 100644
--- a/src/server/internal/httpapi/api.go
+++ b/src/server/internal/httpapi/api.go
@@ -55,9 +55,13 @@ type Deps struct {
 	// BodyTimeout bounds reading a request body, which happens before the
 	// request takes a database connection; zero means defaultBodyTimeout.
 	BodyTimeout time.Duration
-	// LINE is LINE Login, for linking accounts; nil answers linking with 503
-	// line_unavailable.
+	// LINE is LINE Login for linking accounts at an organisation that has
+	// not connected its own channel (AC-08); nil answers linking there with
+	// 503 line_unavailable.
 	LINE line.Provider
+	// NewLINE returns LINE Login for an organisation's own channel; nil
+	// means a line.LoginClient.
+	NewLINE func(channelID, channelSecret string) line.Provider
 	// Web answers every path the API and /healthz do not take: the app,
 	// from NewWebApp or, in development, NewWebDevProxy. nil serves no app.
 	Web http.Handler
@@ -87,6 +91,9 @@ func newServer(d Deps, table []route) http.Handler {
 	if d.BodyTimeout == 0 {
 		d.BodyTimeout = defaultBodyTimeout
 	}
+	if d.NewLINE == nil {
+		d.NewLINE = func(id, secret string) line.Provider { return &line.LoginClient{ChannelID: id, ChannelSecret: secret} }
+	}
 	d.BaseDomain = strings.ToLower(d.BaseDomain)
 	s := &server{Deps: d, routes: table}
 	mux := http.NewServeMux()
```

Modify `src/server/internal/httpapi/line.go`:

```diff
diff --git a/src/server/internal/httpapi/line.go b/src/server/internal/httpapi/line.go
index 03d80fd..a814944 100644
--- a/src/server/internal/httpapi/line.go
+++ b/src/server/internal/httpapi/line.go
@@ -37,14 +37,18 @@ func startLineLink(c *call) (int, any, error) {
 	if !in.Consent {
 		return 0, nil, errConsentRequired
 	}
-	if c.srv.LINE == nil {
+	provider, err := c.lineProvider()
+	if err != nil {
+		return 0, nil, err
+	}
+	if provider == nil {
 		return 0, nil, errLINEUnavailable
 	}
 	state, err := line.Begin(c.ctx, c.tx, c.principal.PersonID, c.principal.SessionID, c.now)
 	if err != nil {
 		return 0, nil, err
 	}
-	return http.StatusOK, authorizeBody{AuthorizeURL: c.srv.LINE.AuthorizeURL(state, c.lineRedirectURI())}, nil
+	return http.StatusOK, authorizeBody{AuthorizeURL: provider.AuthorizeURL(state, c.lineRedirectURI())}, nil
 }
 
 // finishLineLink is where LINE sends the browser back. It claims the
@@ -56,7 +60,11 @@ func startLineLink(c *call) (int, any, error) {
 // goes to the log.
 func finishLineLink(c *call) (int, any, error) {
 	q := c.r.URL.Query()
-	if c.srv.LINE == nil {
+	provider, err := c.lineProvider()
+	if err != nil {
+		return 0, nil, err
+	}
+	if provider == nil {
 		return back(lineFailed)
 	}
 	req, err := line.Claim(c.ctx, c.tx, c.principal.SessionID, q.Get("state"), c.now)
@@ -73,7 +81,7 @@ func finishLineLink(c *call) (int, any, error) {
 	if q.Get("error") != "" || q.Get("code") == "" {
 		return back(lineCancelled)
 	}
-	c.after = func() (int, any, error) { return c.confirmLink(req, q.Get("code")) }
+	c.after = func() (int, any, error) { return c.confirmLink(provider, req, q.Get("code")) }
 	return back(lineFailed) // replaced by after's answer
 }
 
@@ -83,8 +91,8 @@ func back(to string) (int, any, error) { return http.StatusSeeOther, redirect{lo
 // confirmLink has LINE turn code into the person's LINE user ID, with no
 // transaction held, then links them under the consent req records and
 // audits it in a transaction of its own.
-func (c *call) confirmLink(req line.Request, code string) (int, any, error) {
-	userID, err := c.srv.LINE.UserID(c.ctx, code, c.lineRedirectURI())
+func (c *call) confirmLink(provider line.Provider, req line.Request, code string) (int, any, error) {
+	userID, err := provider.UserID(c.ctx, code, c.lineRedirectURI())
 	if err != nil {
 		slog.WarnContext(c.ctx, "api: LINE did not confirm a link", "route", c.route.path, "person", req.PersonID, "err", err)
 		return back(lineFailed)
```

Modify `src/server/internal/httpapi/routes.go`:

```diff
diff --git a/src/server/internal/httpapi/routes.go b/src/server/internal/httpapi/routes.go
index 5a604bc..edf035f 100644
--- a/src/server/internal/httpapi/routes.go
+++ b/src/server/internal/httpapi/routes.go
@@ -40,6 +40,10 @@ var routes = []route{
 	{method: http.MethodPut, path: "/api/v1/people/{id}/active", access: permitted, perm: rbac.ManagePeople, body: bodyOf[activeBody], handle: setPersonActive},
 	{method: http.MethodPost, path: "/api/v1/people/import", access: permitted, perm: rbac.ManagePeople, body: bodyOf[importBody],
 		maxBody: maxImportBytes, handle: importPeople},
+	{method: http.MethodGet, path: "/api/v1/settings", access: permitted, perm: rbac.ManageOrg, handle: getSettings},
+	{method: http.MethodPut, path: "/api/v1/settings", access: permitted, perm: rbac.ManageOrg, body: bodyOf[settingsChangeBody], handle: updateSettings},
+	{method: http.MethodPut, path: "/api/v1/settings/line", access: permitted, perm: rbac.ManageOrg, body: bodyOf[lineConnectBody], handle: connectLine},
+	{method: http.MethodDelete, path: "/api/v1/settings/line", access: permitted, perm: rbac.ManageOrg, handle: disconnectLine},
 	{method: http.MethodPost, path: "/api/v1/line/link", access: member, body: bodyOf[startLinkBody], handle: startLineLink},
 	{method: http.MethodGet, path: "/api/v1/line/callback", access: member, handle: finishLineLink, failTo: lineFailed},
 	{method: http.MethodDelete, path: "/api/v1/line/link", access: member, handle: unlinkLine},
@@ -48,10 +52,12 @@ var routes = []route{
 // bodyOf returns a new *T, for a route's body field.
 func bodyOf[T any]() any { return new(T) }
 
-// orgBody is the public face of the organisation the host names.
+// orgBody is the public face of the organisation the host names, with the
+// language the app starts in (AC-08).
 type orgBody struct {
-	Name string `json:"name"`
-	Slug string `json:"slug"`
+	Name            string `json:"name"`
+	Slug            string `json:"slug"`
+	DefaultLanguage string `json:"defaultLanguage"`
 }
 
 func getOrg(c *call) (int, any, error) {
@@ -59,7 +65,11 @@ func getOrg(c *call) (int, any, error) {
 	if err != nil {
 		return 0, nil, err
 	}
-	return http.StatusOK, orgBody{Name: o.Name, Slug: o.Slug}, nil
+	s, err := org.GetSettings(c.ctx, c.tx)
+	if err != nil {
+		return 0, nil, err
+	}
+	return http.StatusOK, orgBody{Name: o.Name, Slug: o.Slug, DefaultLanguage: s.DefaultLanguage}, nil
 }
 
 // sessionBody is the signed-in person, as the app needs them.
```

Modify `src/server/internal/httpapi/errors.go`:

```diff
diff --git a/src/server/internal/httpapi/errors.go b/src/server/internal/httpapi/errors.go
index cd894d3..650fe52 100644
--- a/src/server/internal/httpapi/errors.go
+++ b/src/server/internal/httpapi/errors.go
@@ -8,6 +8,7 @@ import (
 
 	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
 	"github.com/ChanatpakornS/Vein/src/server/internal/db"
+	"github.com/ChanatpakornS/Vein/src/server/internal/line"
 	"github.com/ChanatpakornS/Vein/src/server/internal/names"
 	"github.com/ChanatpakornS/Vein/src/server/internal/org"
 	"github.com/ChanatpakornS/Vein/src/server/internal/people"
@@ -94,6 +95,10 @@ var refusals = []refusal{
 	{people.ErrDuplicateStaffID, &apiError{status: http.StatusConflict, code: "staff_id_taken"}},
 	{people.ErrAlreadyMember, &apiError{status: http.StatusConflict, code: "already_member"}},
 	{people.ErrHomeMembership, &apiError{status: http.StatusConflict, code: "home_membership"}},
+	{org.ErrInvalidCutoff, &apiError{status: http.StatusUnprocessableEntity, code: "cutoff_invalid",
+		params: map[string]any{"max": org.MaxTradeCutoffHours}}},
+	{org.ErrInvalidLanguage, &apiError{status: http.StatusUnprocessableEntity, code: "language_invalid"}},
+	{line.ErrInvalidChannel, &apiError{status: http.StatusUnprocessableEntity, code: "line_channel_invalid"}},
 	{names.ErrEmpty, &apiError{status: http.StatusUnprocessableEntity, code: "name_required"}},
 	{names.ErrInvalid, &apiError{status: http.StatusUnprocessableEntity, code: "name_invalid"}},
 	{db.ErrNotFound, errNotFound},
```

Modify `src/server/internal/httpapi/openapi.json`:

```diff
diff --git a/src/server/internal/httpapi/openapi.json b/src/server/internal/httpapi/openapi.json
index 0a0ff02..e9c22c9 100644
--- a/src/server/internal/httpapi/openapi.json
+++ b/src/server/internal/httpapi/openapi.json
@@ -388,6 +388,62 @@
         }
       }
     },
+    "/settings": {
+      "get": {
+        "operationId": "getSettings",
+        "x-vein-access": "permitted",
+        "x-vein-permission": "org.manage",
+        "summary": "The organisation's settings (AC-08); needs org.manage at the root",
+        "responses": {
+          "200": { "description": "The settings", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Settings" } } } },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" }
+        }
+      },
+      "put": {
+        "operationId": "updateSettings",
+        "x-vein-access": "permitted",
+        "x-vein-permission": "org.manage",
+        "summary": "Set the trade cutoff (1 to 720 hours) and the default language (AC-08); needs org.manage at the root",
+        "requestBody": { "required": true, "content": { "application/json": { "schema": { "$ref": "#/components/schemas/SettingsChange" } } } },
+        "responses": {
+          "200": { "description": "The settings", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Settings" } } } },
+          "400": { "$ref": "#/components/responses/Error" },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" },
+          "413": { "$ref": "#/components/responses/Error" },
+          "422": { "$ref": "#/components/responses/Error" }
+        }
+      }
+    },
+    "/settings/line": {
+      "put": {
+        "operationId": "connectLine",
+        "x-vein-access": "permitted",
+        "x-vein-permission": "org.manage",
+        "summary": "Connect the organisation's LINE Official Account (AC-08): its LINE Login channel, which linking uses from then on, and its Messaging API channel access token. The secret and token are never answered or audited. Needs org.manage at the root.",
+        "requestBody": { "required": true, "content": { "application/json": { "schema": { "$ref": "#/components/schemas/LineConnect" } } } },
+        "responses": {
+          "200": { "description": "The settings", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Settings" } } } },
+          "400": { "$ref": "#/components/responses/Error" },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" },
+          "413": { "$ref": "#/components/responses/Error" },
+          "422": { "$ref": "#/components/responses/Error" }
+        }
+      },
+      "delete": {
+        "operationId": "disconnectLine",
+        "x-vein-access": "permitted",
+        "x-vein-permission": "org.manage",
+        "summary": "Disconnect the organisation's LINE Official Account; needs org.manage at the root. Takes no body.",
+        "responses": {
+          "204": { "description": "Disconnected, or never connected" },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" }
+        }
+      }
+    },
     "/line/link": {
       "post": {
         "operationId": "startLineLink",
@@ -453,9 +509,14 @@
       },
       "Org": {
         "type": "object",
-        "required": ["name", "slug"],
-        "properties": { "name": { "type": "string" }, "slug": { "type": "string" } }
+        "required": ["name", "slug", "defaultLanguage"],
+        "properties": {
+          "name": { "type": "string" },
+          "slug": { "type": "string" },
+          "defaultLanguage": { "$ref": "#/components/schemas/Language" }
+        }
       },
+      "Language": { "type": "string", "enum": ["th", "en"] },
       "Person": {
         "type": "object",
         "required": ["id", "staffId", "name"],
@@ -673,6 +734,42 @@
           "personName": { "type": "string" }
         }
       },
+      "Settings": {
+        "type": "object",
+        "required": ["tradeCutoffHours", "defaultLanguage", "line"],
+        "properties": {
+          "tradeCutoffHours": { "type": "integer", "minimum": 1, "maximum": 720 },
+          "defaultLanguage": { "$ref": "#/components/schemas/Language" },
+          "line": {
+            "type": "object",
+            "required": ["connected"],
+            "properties": {
+              "connected": { "type": "boolean" },
+              "loginChannelId": { "type": "string" },
+              "connectedAt": { "type": "string", "format": "date-time" }
+            }
+          }
+        }
+      },
+      "SettingsChange": {
+        "type": "object",
+        "required": ["tradeCutoffHours", "defaultLanguage"],
+        "additionalProperties": false,
+        "properties": {
+          "tradeCutoffHours": { "type": "integer", "minimum": 1, "maximum": 720 },
+          "defaultLanguage": { "$ref": "#/components/schemas/Language" }
+        }
+      },
+      "LineConnect": {
+        "type": "object",
+        "required": ["loginChannelId", "loginChannelSecret", "messagingAccessToken"],
+        "additionalProperties": false,
+        "properties": {
+          "loginChannelId": { "type": "string", "pattern": "^[0-9]{6,20}$" },
+          "loginChannelSecret": { "type": "string", "pattern": "^[0-9a-f]{32}$" },
+          "messagingAccessToken": { "type": "string" }
+        }
+      },
       "StartLineLink": {
         "type": "object",
         "required": ["consent"],
```

- [ ] **Step 4: Run every check**

Run in `src/server`:

```sh
gofmt -l . && go vet ./...
go test -count=1 ./internal/org/ ./internal/line/ ./internal/httpapi/ ./internal/db/ ./cmd/vein-api/
go test -race -count=1 ./...
```

Then in `src/web`: `pnpm gen:api && pnpm check:api && pnpm typecheck && pnpm test`.

Expected: `gofmt` prints nothing and every command exits 0.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add src/server/internal/org/settings_test.go \
  src/server/internal/line/channel_test.go \
  src/server/internal/httpapi/settings_test.go \
  src/server/internal/httpapi/vein023_acceptance_test.go \
  src/server/cmd/vein-api/serve_api_test.go \
  src/server/internal/db/migrations/0013_settings.sql \
  src/server/internal/db/migration_pins_test.go \
  src/server/internal/org/settings.go \
  src/server/internal/line/channel.go \
  src/server/internal/httpapi/settings.go \
  src/server/internal/httpapi/api.go \
  src/server/internal/httpapi/line.go \
  src/server/internal/httpapi/routes.go \
  src/server/internal/httpapi/errors.go \
  src/server/internal/httpapi/openapi.json \
  src/web/src/api/schema.ts
git commit -m "<ticket> feat: store the settings and the organisation's LINE channel"
```

---

### Task 8: Track the setup checklist (AC-07 in part)

The setup checklist's state (AC-07): tree, tracks and ranks, shift
types, people, roles, rules, settings, each done or open.

- **Explicit marks:** the Org Admin marks a step done and can reopen it;
  `setup_steps` (migration 0014) holds a row per done step, and reopening
  deletes it. Marking a done step again keeps its first time. Who marked
  it is in the audit log (`org.setup_step_done`,
  `org.setup_step_reopened`).
- **Routes:** `GET /setup` and `PUT /setup/steps/{step}` `{"done": bool}`,
  needing `org.manage` at the root; an unknown step is 404.

**Files:**
- Create: `src/server/internal/db/migrations/0014_setup_steps.sql`, `src/server/internal/org/setup.go`, `src/server/internal/httpapi/setup.go`
- Modify: `src/server/internal/db/migration_pins_test.go`, `src/server/internal/httpapi/routes.go`, `src/server/internal/httpapi/openapi.json`
- Test: `src/server/internal/org/setup_test.go`, `src/server/internal/httpapi/setup_test.go`, `src/server/internal/httpapi/vein023_acceptance_test.go`
- Regenerate: `src/web/src/api/schema.ts` (`pnpm gen:api`)

- [ ] **Step 1: Write the failing tests**

Create `src/server/internal/org/setup_test.go`:

```go
package org_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// stepState returns each step's name and whether it is done, in order.
func stepState(t *testing.T, tx pgx.Tx) []string {
	t.Helper()
	steps, err := org.Checklist(context.Background(), tx)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, s := range steps {
		state := s.Name + " open"
		if s.DoneAt != nil {
			state = s.Name + " done"
		}
		got = append(got, state)
	}
	return got
}

// AC-07: a new organisation's checklist runs tree, tracks and ranks, shift
// types, people, roles, rules, settings, all open; a step is marked done,
// keeps its first time when marked again, and can be reopened.
func TestAC07TheChecklistRecordsAndReopensSteps(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "Hospital")
	first := time.Date(2026, 10, 8, 9, 0, 0, 0, time.UTC)
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		want := []string{"tree open", "tracks open", "shift_types open", "people open", "roles open", "rules open", "settings open"}
		if got := stepState(t, tx); !slices.Equal(got, want) {
			t.Errorf("new checklist = %v, want %v", got, want)
		}
		for _, c := range []struct {
			step        string
			done        bool
			at          time.Time
			wantChanged bool
		}{
			{"tree", true, first, true},
			{"tree", true, first.Add(time.Hour), false},
			{"people", true, first, true},
			{"people", false, first, true},
			{"people", false, first, false},
		} {
			changed, err := org.MarkStep(ctx, tx, c.step, c.done, c.at)
			if err != nil || changed != c.wantChanged {
				t.Errorf("MarkStep(%s, %v) = %v, %v, want %v", c.step, c.done, changed, err, c.wantChanged)
			}
		}
		if _, err := org.MarkStep(ctx, tx, "payroll", true, first); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("MarkStep(payroll) = %v, want db.ErrNotFound", err)
		}
		steps, err := org.Checklist(ctx, tx)
		if err != nil {
			return err
		}
		if steps[0].DoneAt == nil || !steps[0].DoneAt.Equal(first) || steps[3].DoneAt != nil {
			t.Errorf("checklist = %+v, want the tree done at %v and people open", steps, first)
		}
		return nil
	})
	other := createOrg(t, pool, "Other")
	testdb.InOrg(t, pool, other.ID, func(tx pgx.Tx) error {
		if got := stepState(t, tx); got[0] != "tree open" {
			t.Errorf("another organisation's checklist = %v, want its tree open (AC-58)", got)
		}
		return nil
	})
}
```

Create `src/server/internal/httpapi/setup_test.go`:

```go
package httpapi

import (
	"net/http"
	"slices"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-07: admin home's checklist runs tree, tracks and ranks, shift types,
// people, roles, rules, settings, each with its completion state; an Org
// Admin marks a step done and reopens it, and both are audited.
func TestAC07AnOrgAdminWorksThroughTheChecklist(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	got := decodeBody[setupBody](t, s.admin.mustDo(http.MethodGet, "/api/v1/setup", nil, http.StatusOK))
	var order []string
	for _, st := range got.Steps {
		order = append(order, st.Step)
		if st.Done || st.DoneAt != nil {
			t.Errorf("new organisation's step %+v, want open", st)
		}
	}
	if want := []string{"tree", "tracks", "shift_types", "people", "roles", "rules", "settings"}; !slices.Equal(order, want) {
		t.Errorf("steps = %v, want %v", order, want)
	}
	got = decodeBody[setupBody](t, s.admin.mustDo(http.MethodPut, "/api/v1/setup/steps/tracks", map[string]any{"done": true}, http.StatusOK))
	if st := got.Steps[1]; !st.Done || st.DoneAt == nil {
		t.Errorf("tracks after marking = %+v, want done with its time", st)
	}
	s.admin.mustDo(http.MethodPut, "/api/v1/setup/steps/tracks", map[string]any{"done": true}, http.StatusOK)
	got = decodeBody[setupBody](t, s.admin.mustDo(http.MethodPut, "/api/v1/setup/steps/tracks", map[string]any{"done": false}, http.StatusOK))
	if st := got.Steps[1]; st.Done || st.DoneAt != nil {
		t.Errorf("tracks after reopening = %+v, want open", st)
	}
	expectError(t, s.admin.do(http.MethodPut, "/api/v1/setup/steps/payroll", map[string]any{"done": true}), http.StatusNotFound, "not_found")
	expectError(t, s.admin.do(http.MethodPut, "/api/v1/setup/steps/tree", map[string]any{}), http.StatusBadRequest, "bad_request")
	// An approver of a unit does not set the organisation up.
	expectError(t, s.approver.do(http.MethodGet, "/api/v1/setup", nil), http.StatusForbidden, "forbidden")
	if done, reopened := s.events(t, "org.setup_step_done"), s.events(t, "org.setup_step_reopened"); len(done) != 1 ||
		done[0].After["step"] != "tracks" || len(reopened) != 1 || reopened[0].After["step"] != "tracks" {
		t.Errorf("events = %+v and %+v, want one done and one reopened, both of tracks", done, reopened)
	}
}
```

Modify `src/server/internal/httpapi/vein023_acceptance_test.go`:

```diff
diff --git a/src/server/internal/httpapi/vein023_acceptance_test.go b/src/server/internal/httpapi/vein023_acceptance_test.go
index 5490d9b..18d434c 100644
--- a/src/server/internal/httpapi/vein023_acceptance_test.go
+++ b/src/server/internal/httpapi/vein023_acceptance_test.go
@@ -417,7 +417,9 @@ func TestAC58EveryPermittedRouteRefusesAMissingPermissionWith403(t *testing.T) {
 				full, body = strings.ReplaceAll(full, "{id}", a.ward.ID), `{"name":"Probe `+target.StaffID+`"}`
 			case "POST /tracks":
 				body = `{"name":"Probe ` + target.StaffID + `","ranks":["R1"]}`
-			case "GET /people", "GET /role-assignments", "GET /settings", "DELETE /settings/line":
+			case "GET /people", "GET /role-assignments", "GET /settings", "DELETE /settings/line", "GET /setup":
+			case "PUT /setup/steps/{step}":
+				full, body = strings.ReplaceAll(full, "{step}", "tree"), `{"done":true}`
 			case "PUT /settings":
 				body = `{"tradeCutoffHours":12,"defaultLanguage":"en"}`
 			case "PUT /settings/line":
```

- [ ] **Step 2: Run them and watch them fail**

Run (in `src/server`): `go test -count=1 -run 'AC07|AC58EveryPermitted' ./internal/org/ ./internal/httpapi/`

Expected: FAIL; the packages fail to compile: `org.Checklist`, `org.MarkStep` and `setupBody` do not exist yet.

- [ ] **Step 3: Implement**

Create `src/server/internal/db/migrations/0014_setup_steps.sql`:

```sql
-- The setup checklist (AC-07): the steps of an organisation's setup an Org
-- Admin has marked done, one row per step. A step without a row is open;
-- reopening a step deletes its row. Who marked it, and when it was
-- reopened, is in the audit log (org.setup_step_done and
-- org.setup_step_reopened). The step names and their order are
-- org.SetupSteps. This table follows the server README's tenancy rules.
CREATE TABLE setup_steps (
    org_id  uuid NOT NULL DEFAULT current_org_id() CONSTRAINT setup_steps_org_id_fkey REFERENCES orgs (id),
    step    text NOT NULL CONSTRAINT setup_steps_step_check
                CHECK (step IN ('tree', 'tracks', 'shift_types', 'people', 'roles', 'rules', 'settings')),
    done_at timestamptz NOT NULL,
    CONSTRAINT setup_steps_pkey PRIMARY KEY (org_id, step)
);

ALTER TABLE setup_steps ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON setup_steps
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());
```

Modify `src/server/internal/db/migration_pins_test.go`:

```diff
diff --git a/src/server/internal/db/migration_pins_test.go b/src/server/internal/db/migration_pins_test.go
index 789cf27..e7c6641 100644
--- a/src/server/internal/db/migration_pins_test.go
+++ b/src/server/internal/db/migration_pins_test.go
@@ -29,6 +29,7 @@ var migrationPins = map[string]string{
 	"0011_staff_id_case.sql":  "6607f5c027dafbafd03b7533ddfbaa88d05508cb92f65dbf4e91a41206eb5812",
 	"0012_shift_types.sql":    "573f0b5d4ebdca2d7b3a42b73434205509352ee8dc4c405ebb2e865a801510e3",
 	"0013_settings.sql":       "6232d6f53d191326f94378134aae7c6bb12bfe4520f35b71f5d34cf9123d15cb",
+	"0014_setup_steps.sql":    "90633fb3b16d3989ba9aa1c65c7c28bbb689e4187805d29a6a6f9c6bc1c4cb21",
 }
 
 func TestEmbeddedMigrationsMatchTheirPins(t *testing.T) {
```

Create `src/server/internal/org/setup.go`:

```go
package org

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// SetupSteps are the steps of the setup checklist, in the order an Org
// Admin takes them (AC-07). Migration 0014 allows these names only.
var SetupSteps = []string{"tree", "tracks", "shift_types", "people", "roles", "rules", "settings"}

// SetupStep is one step of the checklist and its completion state.
type SetupStep struct {
	Name string
	// DoneAt is when the step was marked done, nil while it is open.
	DoneAt *time.Time
}

// Checklist returns every step of the organisation tx is scoped to, in the
// order of SetupSteps. A new organisation's steps are all open.
func Checklist(ctx context.Context, tx pgx.Tx) ([]SetupStep, error) {
	rows, err := tx.Query(ctx, "SELECT step, done_at FROM setup_steps")
	if err != nil {
		return nil, fmt.Errorf("checklist: %w", err)
	}
	done := map[string]time.Time{}
	var step string
	var at time.Time
	if _, err := pgx.ForEachRow(rows, []any{&step, &at}, func() error {
		done[step] = at
		return nil
	}); err != nil {
		return nil, fmt.Errorf("checklist: %w", err)
	}
	steps := make([]SetupStep, len(SetupSteps))
	for i, name := range SetupSteps {
		steps[i].Name = name
		if at, ok := done[name]; ok {
			steps[i].DoneAt = &at
		}
	}
	return steps, nil
}

// MarkStep marks step done at at, or reopens it when done is false, and
// reports whether its state changed: marking a done step again keeps its
// first time. A name not in SetupSteps returns an error wrapping
// db.ErrNotFound before the database is reached.
func MarkStep(ctx context.Context, tx pgx.Tx, step string, done bool, at time.Time) (bool, error) {
	if !slices.Contains(SetupSteps, step) {
		return false, fmt.Errorf("setup step %q: %w", step, db.ErrNotFound)
	}
	q := "DELETE FROM setup_steps WHERE step = $1"
	args := []any{step}
	if done {
		q = "INSERT INTO setup_steps (step, done_at) VALUES ($1, $2) ON CONFLICT (org_id, step) DO NOTHING"
		args = append(args, at)
	}
	tag, err := tx.Exec(ctx, q, args...)
	if err != nil {
		return false, fmt.Errorf("mark setup step %q: %w", step, err)
	}
	return tag.RowsAffected() == 1, nil
}
```

Create `src/server/internal/httpapi/setup.go`:

```go
package httpapi

import (
	"net/http"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
)

// setupStepBody is one step of the setup checklist (AC-07).
type setupStepBody struct {
	Step   string     `json:"step"`
	Done   bool       `json:"done"`
	DoneAt *time.Time `json:"doneAt,omitempty"`
}

type setupBody struct {
	Steps []setupStepBody `json:"steps"`
}

type stepChangeBody struct {
	Done *bool `json:"done"`
}

// checklist returns the body for the organisation's setup checklist.
func (c *call) checklist() (setupBody, error) {
	steps, err := org.Checklist(c.ctx, c.tx)
	if err != nil {
		return setupBody{}, err
	}
	b := setupBody{Steps: make([]setupStepBody, len(steps))}
	for i, s := range steps {
		b.Steps[i] = setupStepBody{Step: s.Name, Done: s.DoneAt != nil}
		if s.DoneAt != nil {
			at := s.DoneAt.UTC()
			b.Steps[i].DoneAt = &at
		}
	}
	return b, nil
}

func getSetup(c *call) (int, any, error) {
	if _, err := c.authorizeRoot(); err != nil {
		return 0, nil, err
	}
	b, err := c.checklist()
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, b, nil
}

// markSetupStep marks a step of the checklist done, or reopens it (AC-07).
func markSetupStep(c *call) (int, any, error) {
	in := c.body.(*stepChangeBody)
	if in.Done == nil {
		return 0, nil, errBadRequest
	}
	root, err := c.authorizeRoot()
	if err != nil {
		return 0, nil, err
	}
	step := c.r.PathValue("step")
	changed, err := org.MarkStep(c.ctx, c.tx, step, *in.Done, c.now)
	if err != nil {
		return 0, nil, err
	}
	if changed {
		action := "org.setup_step_reopened"
		if *in.Done {
			action = "org.setup_step_done"
		}
		if err := c.record(audit.Event{Action: action, TargetType: "org", TargetID: c.orgID,
			TargetLabel: c.tree.Root().Name, ScopeUnitID: root, After: map[string]string{"step": step}}); err != nil {
			return 0, nil, err
		}
	}
	b, err := c.checklist()
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, b, nil
}
```

Modify `src/server/internal/httpapi/routes.go`:

```diff
diff --git a/src/server/internal/httpapi/routes.go b/src/server/internal/httpapi/routes.go
index edf035f..d1bd51d 100644
--- a/src/server/internal/httpapi/routes.go
+++ b/src/server/internal/httpapi/routes.go
@@ -44,6 +44,8 @@ var routes = []route{
 	{method: http.MethodPut, path: "/api/v1/settings", access: permitted, perm: rbac.ManageOrg, body: bodyOf[settingsChangeBody], handle: updateSettings},
 	{method: http.MethodPut, path: "/api/v1/settings/line", access: permitted, perm: rbac.ManageOrg, body: bodyOf[lineConnectBody], handle: connectLine},
 	{method: http.MethodDelete, path: "/api/v1/settings/line", access: permitted, perm: rbac.ManageOrg, handle: disconnectLine},
+	{method: http.MethodGet, path: "/api/v1/setup", access: permitted, perm: rbac.ManageOrg, handle: getSetup},
+	{method: http.MethodPut, path: "/api/v1/setup/steps/{step}", access: permitted, perm: rbac.ManageOrg, body: bodyOf[stepChangeBody], handle: markSetupStep},
 	{method: http.MethodPost, path: "/api/v1/line/link", access: member, body: bodyOf[startLinkBody], handle: startLineLink},
 	{method: http.MethodGet, path: "/api/v1/line/callback", access: member, handle: finishLineLink, failTo: lineFailed},
 	{method: http.MethodDelete, path: "/api/v1/line/link", access: member, handle: unlinkLine},
```

Modify `src/server/internal/httpapi/openapi.json`:

```diff
diff --git a/src/server/internal/httpapi/openapi.json b/src/server/internal/httpapi/openapi.json
index e9c22c9..5d40d2e 100644
--- a/src/server/internal/httpapi/openapi.json
+++ b/src/server/internal/httpapi/openapi.json
@@ -444,6 +444,37 @@
         }
       }
     },
+    "/setup": {
+      "get": {
+        "operationId": "getSetup",
+        "x-vein-access": "permitted",
+        "x-vein-permission": "org.manage",
+        "summary": "The setup checklist, each step in order with its completion state (AC-07); needs org.manage at the root",
+        "responses": {
+          "200": { "description": "The checklist", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Setup" } } } },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" }
+        }
+      }
+    },
+    "/setup/steps/{step}": {
+      "put": {
+        "operationId": "markSetupStep",
+        "x-vein-access": "permitted",
+        "x-vein-permission": "org.manage",
+        "summary": "Mark a step of the setup checklist done, or reopen it (AC-07); needs org.manage at the root. An unknown step answers 404.",
+        "parameters": [{ "name": "step", "in": "path", "required": true, "schema": { "$ref": "#/components/schemas/SetupStepName" } }],
+        "requestBody": { "required": true, "content": { "application/json": { "schema": { "$ref": "#/components/schemas/StepChange" } } } },
+        "responses": {
+          "200": { "description": "The checklist", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Setup" } } } },
+          "400": { "$ref": "#/components/responses/Error" },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" },
+          "404": { "$ref": "#/components/responses/Error" },
+          "413": { "$ref": "#/components/responses/Error" }
+        }
+      }
+    },
     "/line/link": {
       "post": {
         "operationId": "startLineLink",
@@ -770,6 +801,29 @@
           "messagingAccessToken": { "type": "string" }
         }
       },
+      "SetupStepName": { "type": "string", "enum": ["tree", "tracks", "shift_types", "people", "roles", "rules", "settings"] },
+      "SetupStep": {
+        "type": "object",
+        "required": ["step", "done"],
+        "additionalProperties": false,
+        "properties": {
+          "step": { "$ref": "#/components/schemas/SetupStepName" },
+          "done": { "type": "boolean" },
+          "doneAt": { "type": "string", "format": "date-time" }
+        }
+      },
+      "Setup": {
+        "type": "object",
+        "required": ["steps"],
+        "additionalProperties": false,
+        "properties": { "steps": { "type": "array", "items": { "$ref": "#/components/schemas/SetupStep" } } }
+      },
+      "StepChange": {
+        "type": "object",
+        "required": ["done"],
+        "additionalProperties": false,
+        "properties": { "done": { "type": "boolean" } }
+      },
       "StartLineLink": {
         "type": "object",
         "required": ["consent"],
```

- [ ] **Step 4: Run every check**

Run in `src/server`:

```sh
gofmt -l . && go vet ./...
go test -count=1 ./internal/org/ ./internal/httpapi/ ./internal/db/
go test -race -count=1 ./...
```

Then in `src/web`: `pnpm gen:api && pnpm check:api && pnpm typecheck && pnpm test`.

Expected: `gofmt` prints nothing and every command exits 0.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add src/server/internal/org/setup_test.go \
  src/server/internal/httpapi/setup_test.go \
  src/server/internal/httpapi/vein023_acceptance_test.go \
  src/server/internal/db/migrations/0014_setup_steps.sql \
  src/server/internal/db/migration_pins_test.go \
  src/server/internal/org/setup.go \
  src/server/internal/httpapi/setup.go \
  src/server/internal/httpapi/routes.go \
  src/server/internal/httpapi/openapi.json \
  src/web/src/api/schema.ts
git commit -m "<ticket> feat: track the setup checklist"
```

---

### Task 9: Open admin home with the checklist (AC-07 in part, AC-08 in part)

Admin home in the browser, and the three Plan 2 leftovers that the
admin screens make real.

- **Admin home (`/admin`):** the checklist in order, each step with its
  state, a link to its screen and a button to mark it done or reopen it
  (AC-07). Home links to it for a person with `org.manage` anywhere; the
  API decides the rest. `src/api/admin.ts` holds the setup screens' hooks;
  `AdminPage` gives each setup screen its title and a way back. Under
  `/admin` the frame is wider, for tables; elsewhere it stays at 360 px
  (AC-12).
- **Default language (AC-08):** the frame applies the organisation's
  `defaultLanguage` unless this browser has kept a choice, and keeps
  nothing, so a later change reaches it.
- **Leftover (VEIN-025):** at an address no organisation uses, the notice is
  the whole page; the screen below it no longer renders.
- **Leftover (VEIN-026):** signing in as another person, or with nothing
  saying whose the cache's data is, forgets every query but the
  organisation and the session.
- **Leftover (VEIN-026):** the session gate sends a visitor to
  `/sign-in?next=<this page and its query>`, and sign-in returns there, so
  a return from LINE keeps its `?result=`. Only a path of this app is
  followed (`safeNext`). The member layout and the sign-in page render
  inside `<Suspense>`, since both read the query string.

**Files:**
- Create: `src/web/src/api/admin.ts`, `src/web/src/components/AdminPage.tsx`, `src/web/src/screens/AdminHomeScreen.tsx`, `src/web/app/(member)/admin/page.tsx`
- Modify: `src/web/src/i18n/index.ts`, `src/web/src/api/queries.ts`, `src/web/src/components/Frame.tsx`, `src/web/src/components/SessionGate.tsx`, `src/web/app/(member)/layout.tsx`, `src/web/src/screens/SignInScreen.tsx`, `src/web/app/sign-in/page.tsx`, `src/web/src/screens/HomeScreen.tsx`, `src/web/src/i18n/en.json`, `src/web/src/i18n/th.json`
- Test: `src/web/src/i18n/index.test.ts`, `src/web/src/components/Frame.test.tsx`, `src/web/src/components/SessionGate.test.tsx`, `src/web/src/screens/SignInScreen.test.tsx`, `src/web/src/screens/LinkLineScreen.test.tsx`, `src/web/src/screens/HomeScreen.test.tsx`, `src/web/src/screens/AdminHomeScreen.test.tsx`, `src/web/src/test/session.ts`

- [ ] **Step 1: Write the failing tests**

Modify `src/web/src/i18n/index.test.ts`:

```diff
diff --git a/src/web/src/i18n/index.test.ts b/src/web/src/i18n/index.test.ts
index 013ce28..953598e 100644
--- a/src/web/src/i18n/index.test.ts
+++ b/src/web/src/i18n/index.test.ts
@@ -1,4 +1,4 @@
-import { applyStoredLanguage, i18n, setLanguage } from '.';
+import { applyDefaultLanguage, applyStoredLanguage, i18n, setLanguage } from '.';
 
 // Storage that refuses every read and write, as LINE's in-app browser and
 // Safari do when the person blocks site data.
@@ -38,3 +38,19 @@ describe('the language choice', () => {
     expect(i18n.language).toBe('th');
   });
 });
+
+describe("AC-08 the organisation's default language", () => {
+  it('applies where this browser has kept no choice, and is not kept', () => {
+    localStorage.clear();
+    applyDefaultLanguage('en');
+    expect(i18n.language).toBe('en');
+    expect(document.documentElement.lang).toBe('en');
+    expect(localStorage.getItem('vein.language')).toBeNull();
+  });
+
+  it("gives way to this browser's own choice", () => {
+    setLanguage('th');
+    applyDefaultLanguage('en');
+    expect(i18n.language).toBe('th');
+  });
+});
```

Modify `src/web/src/components/Frame.test.tsx`:

```diff
diff --git a/src/web/src/components/Frame.test.tsx b/src/web/src/components/Frame.test.tsx
index 7882fe1..8561b98 100644
--- a/src/web/src/components/Frame.test.tsx
+++ b/src/web/src/components/Frame.test.tsx
@@ -25,10 +25,23 @@ describe('the app frame', () => {
     expect(await screen.findByRole('heading', { name: 'เข้าสู่ระบบ' })).toBeInTheDocument();
   });
 
-  it('says so when no hospital uses the address', async () => {
+  it('says so when no hospital uses the address, and shows nothing else', async () => {
     mockFetch({ 'GET /api/v1/org': () => apiError(404, 'not_found') });
     renderAt(<SignInScreen />, '/sign-in');
     expect(await screen.findByRole('alert')).toHaveTextContent('ไม่พบโรงพยาบาลของที่อยู่นี้');
+    expect(screen.queryByRole('heading', { name: 'เข้าสู่ระบบ' })).not.toBeInTheDocument();
+    expect(screen.queryByRole('main')).not.toBeInTheDocument();
+  });
+
+  it("AC-08 speaks the hospital's default language until this browser picks one", async () => {
+    localStorage.clear();
+    mockFetch({
+      'GET /api/v1/org': () =>
+        json({ name: 'Wattana Hospital', slug: 'wattana', defaultLanguage: 'en' }),
+    });
+    renderAt(<SignInScreen />, '/sign-in');
+    expect(await screen.findByRole('heading', { name: 'Sign in' })).toBeInTheDocument();
+    expect(localStorage.getItem('vein.language')).toBeNull();
   });
 
   describe('when the hospital cannot be loaded', () => {
```

Modify `src/web/src/components/SessionGate.test.tsx`:

```diff
diff --git a/src/web/src/components/SessionGate.test.tsx b/src/web/src/components/SessionGate.test.tsx
index 602bda3..f69f4f4 100644
--- a/src/web/src/components/SessionGate.test.tsx
+++ b/src/web/src/components/SessionGate.test.tsx
@@ -17,6 +17,14 @@ describe('AC-09 first sign-in: the session gate', () => {
     expect(screen.queryByText('member page')).not.toBeInTheDocument();
   });
 
+  it('sends a visitor without a session to sign in, and back to this page after', async () => {
+    serve({ 'GET /api/v1/session': () => apiError(401, 'no_session') });
+    renderAt(<SessionGate>member page</SessionGate>, '/link-line?result=failed');
+    await waitFor(() => {
+      expect(location()).toBe('/sign-in?next=%2Flink-line%3Fresult%3Dfailed');
+    });
+  });
+
   it('sends a person who has no password yet to set one', async () => {
     serve({ 'GET /api/v1/session': () => json(session({ passwordSet: false })) });
     renderAt(<SessionGate>member page</SessionGate>, '/link-line');
```

Modify `src/web/src/screens/SignInScreen.test.tsx`:

```diff
diff --git a/src/web/src/screens/SignInScreen.test.tsx b/src/web/src/screens/SignInScreen.test.tsx
index 72734bd..4028fe0 100644
--- a/src/web/src/screens/SignInScreen.test.tsx
+++ b/src/web/src/screens/SignInScreen.test.tsx
@@ -1,11 +1,13 @@
-import { screen, waitFor } from '@testing-library/react';
+import { QueryClientProvider } from '@tanstack/react-query';
+import { render, screen, waitFor } from '@testing-library/react';
 import userEvent from '@testing-library/user-event';
+import { keys, newQueryClient } from '../api/queries';
 import { setLanguage } from '../i18n';
 import { apiError, json } from '../test/fetch';
 import { location } from '../test/navigation';
 import { renderAt } from '../test/render';
 import { serve, session } from '../test/session';
-import { SignInScreen } from './SignInScreen';
+import { SignInScreen, safeNext } from './SignInScreen';
 
 describe('signing in with a password', () => {
   it('signs in with staff ID and password and goes home', async () => {
@@ -24,6 +26,46 @@ describe('signing in with a password', () => {
     });
   });
 
+  it('opens the page the person was sent from, and only a page of this app', async () => {
+    serve({ 'POST /api/v1/session': () => json(session()) });
+    renderAt(<SignInScreen />, '/sign-in?next=%2Flink-line%3Fresult%3Dfailed');
+    await userEvent.type(await screen.findByLabelText('รหัสพนักงาน'), 'A0001');
+    await userEvent.type(screen.getByLabelText('รหัสผ่าน'), 'correct horse 1');
+    await userEvent.click(screen.getByRole('button', { name: 'เข้าสู่ระบบ' }));
+    await waitFor(() => {
+      expect(location()).toBe('/link-line?result=failed');
+    });
+    for (const next of ['//evil.example/', '/\\evil.example', 'https://evil.example/', null]) {
+      expect(safeNext(next)).toBe('/');
+    }
+  });
+
+  it('forgets what was loaded for another person', async () => {
+    serve({
+      'POST /api/v1/session': () =>
+        json(
+          session({
+            person: { id: '0b5f7f2b-0000-4c47-9d1a-6f1c2a526a0e', staffId: 'B0002', name: 'B' },
+          }),
+        ),
+    });
+    const client = newQueryClient();
+    client.setQueryData(keys.session, null);
+    client.setQueryData(['setup'], { steps: [] });
+    render(
+      <QueryClientProvider client={client}>
+        <SignInScreen />
+      </QueryClientProvider>,
+    );
+    await userEvent.type(await screen.findByLabelText('รหัสพนักงาน'), 'B0002');
+    await userEvent.type(screen.getByLabelText('รหัสผ่าน'), 'correct horse 1');
+    await userEvent.click(screen.getByRole('button', { name: 'เข้าสู่ระบบ' }));
+    await waitFor(() => {
+      expect(location()).toBe('/');
+    });
+    expect(client.getQueryData(['setup'])).toBeUndefined();
+  });
+
   it('says when sign-in is locked, and until when', async () => {
     serve({
       'POST /api/v1/session': () => apiError(429, 'locked', { until: '2026-10-04T09:15:00Z' }),
```

Modify `src/web/src/screens/LinkLineScreen.test.tsx`:

```diff
diff --git a/src/web/src/screens/LinkLineScreen.test.tsx b/src/web/src/screens/LinkLineScreen.test.tsx
index 36577a2..be9ecae 100644
--- a/src/web/src/screens/LinkLineScreen.test.tsx
+++ b/src/web/src/screens/LinkLineScreen.test.tsx
@@ -113,7 +113,7 @@ describe('AC-09 first sign-in asks to link LINE, with explicit consent', () => {
     });
   }
 
-  it('sends a person whose session has ended to sign in', async () => {
+  it('sends a person whose session has ended to sign in, and back here after', async () => {
     serve({
       'GET /api/v1/session': () => json(session()),
       'POST /api/v1/line/link': () => apiError(401, 'no_session'),
@@ -127,7 +127,7 @@ describe('AC-09 first sign-in asks to link LINE, with explicit consent', () => {
     await userEvent.click(await screen.findByLabelText(consent));
     await userEvent.click(screen.getByRole('button', { name: 'เชื่อมต่อ LINE' }));
     await waitFor(() => {
-      expect(location()).toBe('/sign-in');
+      expect(location()).toBe('/sign-in?next=%2Flink-line');
     });
   });
 
```

Modify `src/web/src/screens/HomeScreen.test.tsx`:

```diff
diff --git a/src/web/src/screens/HomeScreen.test.tsx b/src/web/src/screens/HomeScreen.test.tsx
index 55bc742..a47316c 100644
--- a/src/web/src/screens/HomeScreen.test.tsx
+++ b/src/web/src/screens/HomeScreen.test.tsx
@@ -105,6 +105,10 @@ describe('the home screen', () => {
     });
     expect(client.getQueryData(keys.session)).toBeNull();
     expect(client.getQueryData(['shifts'])).toBeUndefined();
-    expect(client.getQueryData(keys.org)).toEqual({ name: 'โรงพยาบาลวัฒนา', slug: 'wattana' });
+    expect(client.getQueryData(keys.org)).toEqual({
+      name: 'โรงพยาบาลวัฒนา',
+      slug: 'wattana',
+      defaultLanguage: 'th',
+    });
   });
 });
```

Create `src/web/src/screens/AdminHomeScreen.test.tsx`:

```tsx
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { setLanguage } from '../i18n';
import { json } from '../test/fetch';
import { renderAt } from '../test/render';
import { serve, session } from '../test/session';
import { AdminHomeScreen } from './AdminHomeScreen';
import { HomeScreen } from './HomeScreen';

const names = ['tree', 'tracks', 'shift_types', 'people', 'roles', 'rules', 'settings'] as const;

function checklist(done: string[]) {
  return {
    steps: names.map((step) =>
      done.includes(step)
        ? { step, done: true, doneAt: '2026-10-08T02:00:00Z' }
        : { step, done: false },
    ),
  };
}

describe('AC-07 setup checklist', () => {
  it('shows every step in order with its completion state', async () => {
    setLanguage('en');
    serve({ 'GET /api/v1/setup': () => json(checklist(['tree'])) });
    renderAt(<AdminHomeScreen />, '/admin');
    const items = await screen.findAllByRole('listitem');
    expect(items.map((li) => within(li).getByRole('link').textContent)).toEqual([
      '1. Unit tree',
      '2. Tracks and ranks',
      '3. Shift types',
      '4. People',
      '5. Roles',
      '6. Rules',
      '7. Settings',
    ]);
    expect(screen.getByRole('link', { name: '1. Unit tree' })).toHaveAttribute(
      'href',
      '/admin/units',
    );
    expect(items[0]).toHaveTextContent('Done');
    expect(items[1]).toHaveTextContent('Not done');
    expect(screen.getByText('1 of 7 steps done')).toBeInTheDocument();
  });

  it('marks a step done and reopens a done one', async () => {
    let state = checklist(['tree']);
    const seen = serve({
      'GET /api/v1/setup': () => json(state),
      'PUT /api/v1/setup/steps/tracks': () => json((state = checklist(['tree', 'tracks']))),
      'PUT /api/v1/setup/steps/tree': () => json((state = checklist(['tracks']))),
    });
    renderAt(<AdminHomeScreen />, '/admin');
    await userEvent.click(
      await screen.findByRole('button', { name: 'ทำเครื่องหมายว่าสายงานและระดับเสร็จแล้ว' }),
    );
    expect(await screen.findByText('เสร็จแล้ว 2 จาก 7 ขั้นตอน')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'เปิดโครงสร้างหน่วยงานอีกครั้ง' }));
    await waitFor(() => {
      expect(screen.getByText('เสร็จแล้ว 1 จาก 7 ขั้นตอน')).toBeInTheDocument();
    });
    expect(seen.filter((r) => r.method === 'PUT')).toEqual([
      { method: 'PUT', path: '/api/v1/setup/steps/tracks', body: { done: true } },
      { method: 'PUT', path: '/api/v1/setup/steps/tree', body: { done: false } },
    ]);
  });

  it('is reached from home by a person who manages the organisation, and only by one', async () => {
    const admin = session({
      grants: [{ unitId: '0b5f7f2b-1e01-4c47-9d1a-6f1c2a526a0e', permissions: ['org.manage'] }],
    });
    serve({ 'GET /api/v1/session': () => json(admin) });
    const { unmount } = renderAt(<HomeScreen />, '/');
    expect(await screen.findByRole('link', { name: 'ตั้งค่าโรงพยาบาล' })).toHaveAttribute(
      'href',
      '/admin',
    );
    unmount();
    serve({ 'GET /api/v1/session': () => json(session()) });
    renderAt(<HomeScreen />, '/');
    expect(await screen.findByRole('heading', { name: 'สวัสดี สมชาย ใจดี' })).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'ตั้งค่าโรงพยาบาล' })).not.toBeInTheDocument();
  });
});
```

Modify `src/web/src/test/session.ts`:

```diff
diff --git a/src/web/src/test/session.ts b/src/web/src/test/session.ts
index a377cc1..9dbe12e 100644
--- a/src/web/src/test/session.ts
+++ b/src/web/src/test/session.ts
@@ -17,7 +17,8 @@ export function session(overrides: Partial<Session> = {}): Session {
 // the given replies.
 export function serve(replies: Record<string, Reply>) {
   return mockFetch({
-    'GET /api/v1/org': () => json({ name: 'โรงพยาบาลวัฒนา', slug: 'wattana' }),
+    'GET /api/v1/org': () =>
+      json({ name: 'โรงพยาบาลวัฒนา', slug: 'wattana', defaultLanguage: 'th' }),
     ...replies,
   });
 }
```

- [ ] **Step 2: Run them and watch them fail**

Run (in `src/web`): `pnpm test`

Expected: FAIL; the new and changed tests fail: `applyDefaultLanguage`, `safeNext` and `AdminHomeScreen` do not exist, and the gate still sends everyone to plain `/sign-in`.

- [ ] **Step 3: Implement**

Modify `src/web/src/i18n/index.ts`:

```diff
diff --git a/src/web/src/i18n/index.ts b/src/web/src/i18n/index.ts
index 3f8c33a..084ec64 100644
--- a/src/web/src/i18n/index.ts
+++ b/src/web/src/i18n/index.ts
@@ -26,8 +26,7 @@ void i18n.use(initReactI18next).init({
 // this browser lets it: LINE's in-app browser and Safari may refuse
 // storage, and the switch must work there all the same.
 export function setLanguage(language: Language): void {
-  void i18n.changeLanguage(language);
-  document.documentElement.lang = language;
+  switchTo(language);
   try {
     localStorage.setItem(storageKey, language);
   } catch {
@@ -35,6 +34,11 @@ export function setLanguage(language: Language): void {
   }
 }
 
+function switchTo(language: Language): void {
+  void i18n.changeLanguage(language);
+  document.documentElement.lang = language;
+}
+
 // storedLanguage is the language kept in this browser, or null if none is
 // or storage is blocked.
 function storedLanguage(): string | null {
@@ -52,4 +56,13 @@ export function applyStoredLanguage(): void {
   }
 }
 
+// applyDefaultLanguage switches to the organisation's default language
+// (AC-08) unless this browser has kept a choice of its own, and keeps
+// nothing, so a later change of the default reaches this browser too.
+export function applyDefaultLanguage(language: Language): void {
+  if (storedLanguage() === null && i18n.language !== language) {
+    switchTo(language);
+  }
+}
+
 export { i18n };
```

Modify `src/web/src/api/queries.ts`:

```diff
diff --git a/src/web/src/api/queries.ts b/src/web/src/api/queries.ts
index 00bbb9d..74cd74e 100644
--- a/src/web/src/api/queries.ts
+++ b/src/web/src/api/queries.ts
@@ -74,12 +74,21 @@ export function useSession() {
 }
 
 // useSessionMutation runs a call that answers the session, and keeps the
-// answer as the session, so the next screen has it at once.
+// answer as the session, so the next screen has it at once. When the answer
+// is another person's, or the cache cannot say whose its data is, it first
+// forgets everything the cache holds but the organisation and the session,
+// so no one sees what was loaded for someone else.
 function useSessionMutation<T>(call: (input: T) => Promise<Session>) {
   const client = useQueryClient();
   return useMutation({
     mutationFn: call,
     onSuccess: (session) => {
+      const before = client.getQueryData<Session | null>(keys.session);
+      if (before?.person.id !== session.person.id) {
+        client.removeQueries({
+          predicate: (q) => q.queryKey[0] !== keys.org[0] && q.queryKey[0] !== keys.session[0],
+        });
+      }
       client.setQueryData(keys.session, session);
     },
   });
```

Create `src/web/src/api/admin.ts`:

```ts
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { api, unwrap } from './client';
import type { components } from './schema';

export type SetupStepName = components['schemas']['SetupStepName'];
export type Setup = components['schemas']['Setup'];

// adminKeys are the query keys of the setup screens' data (Plan 3).
export const adminKeys = {
  setup: ['setup'] as const,
};

// stepPages are the screens of the setup checklist's steps (AC-07).
export const stepPages: Record<SetupStepName, string> = {
  tree: '/admin/units',
  tracks: '/admin/tracks',
  shift_types: '/admin/shift-types',
  people: '/admin/people',
  roles: '/admin/roles',
  rules: '/admin/rules',
  settings: '/admin/settings',
};

// useSetup is the setup checklist (AC-07).
export function useSetup() {
  return useQuery({
    queryKey: adminKeys.setup,
    queryFn: async () => unwrap(await api.GET('/setup')),
  });
}

// useMarkStep marks a step done or reopens it, and keeps the checklist the
// API answers.
export function useMarkStep() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: async ({ step, done }: { step: SetupStepName; done: boolean }) =>
      unwrap(await api.PUT('/setup/steps/{step}', { params: { path: { step } }, body: { done } })),
    onSuccess: (setup) => {
      client.setQueryData(adminKeys.setup, setup);
    },
  });
}
```

Modify `src/web/src/components/Frame.tsx`:

```diff
diff --git a/src/web/src/components/Frame.tsx b/src/web/src/components/Frame.tsx
index b69c4c6..43427b8 100644
--- a/src/web/src/components/Frame.tsx
+++ b/src/web/src/components/Frame.tsx
@@ -1,22 +1,33 @@
 'use client';
 
-import type { ReactNode } from 'react';
+import { usePathname } from 'next/navigation';
+import { useEffect, type ReactNode } from 'react';
 import { useTranslation } from 'react-i18next';
 import { ApiError } from '../api/client';
 import { useOrg } from '../api/queries';
-import { languages, setLanguage } from '../i18n';
+import { applyDefaultLanguage, languages, setLanguage } from '../i18n';
 
 // Frame is every screen's frame: the hospital's name and the language
 // choice above the screen, and a notice when no hospital uses this address
-// or Vein cannot be reached.
-// It fits a 360 px screen (AC-12).
+// or Vein cannot be reached. At an address no hospital uses, the notice is
+// the whole page. The app speaks the hospital's default language until
+// this browser picks one (AC-08).
+// It fits a 360 px screen (AC-12); the setup screens under /admin, with
+// their tables, may use a wider one.
 export function Frame({ children }: { children: ReactNode }) {
   const { t, i18n } = useTranslation();
   const org = useOrg();
+  const wide = usePathname().startsWith('/admin');
   const notFound = org.error instanceof ApiError && org.error.code === 'not_found';
   const notice = org.isError ? (notFound ? 'org.notFound' : 'org.unavailable') : null;
+  const defaultLanguage = org.data?.defaultLanguage;
+  useEffect(() => {
+    if (defaultLanguage) {
+      applyDefaultLanguage(defaultLanguage);
+    }
+  }, [defaultLanguage]);
   return (
-    <div className="mx-auto flex min-h-screen max-w-md flex-col px-4">
+    <div className={`mx-auto flex min-h-screen flex-col px-4 ${wide ? 'max-w-5xl' : 'max-w-md'}`}>
       <header className="flex items-center justify-between gap-2 py-3">
         <span className="truncate font-semibold">{org.data?.name ?? 'Vein'}</span>
         <nav aria-label={t('language.label')} className="flex gap-2 text-sm">
@@ -40,7 +51,7 @@ export function Frame({ children }: { children: ReactNode }) {
           {t(notice)}
         </p>
       )}
-      <main className="flex-1">{children}</main>
+      {!notFound && <main className="flex-1">{children}</main>}
     </div>
   );
 }
```

Modify `src/web/src/components/SessionGate.tsx`:

```diff
diff --git a/src/web/src/components/SessionGate.tsx b/src/web/src/components/SessionGate.tsx
index a5ac056..768fa82 100644
--- a/src/web/src/components/SessionGate.tsx
+++ b/src/web/src/components/SessionGate.tsx
@@ -1,23 +1,29 @@
 'use client';
 
-import { useRouter } from 'next/navigation';
+import { usePathname, useRouter, useSearchParams } from 'next/navigation';
 import { useEffect, type ReactNode } from 'react';
 import { useTranslation } from 'react-i18next';
 import { useSession } from '../api/queries';
 import { ErrorMessage } from './ErrorMessage';
 
 // SessionGate shows children only to a signed-in person who has set a
-// password: anyone else goes to sign in, and a person who signed in with a
-// one-time code goes to set their password first (AC-09). A static export
+// password: anyone else goes to sign in, which brings them back to this
+// page and its query (such as LINE's ?result=) afterwards, and a person who
+// signed in with a one-time code goes to set their password first (AC-09).
+// It reads the query string, so a page under it renders inside a
+// <Suspense> boundary (app/(member)/layout.tsx). A static export
 // has no server to redirect, so the gate does it in the browser; the API,
 // not the gate, decides what anyone may see.
 export function SessionGate({ children }: { children: ReactNode }) {
   const { t } = useTranslation();
   const router = useRouter();
   const session = useSession();
+  const here = usePathname() + queryOf(useSearchParams());
   const to =
     session.data === null
-      ? '/sign-in'
+      ? here === '/'
+        ? '/sign-in'
+        : `/sign-in?next=${encodeURIComponent(here)}`
       : session.data && !session.data.passwordSet
         ? '/set-password'
         : undefined;
@@ -36,3 +42,8 @@ export function SessionGate({ children }: { children: ReactNode }) {
   }
   return children;
 }
+
+function queryOf(params: URLSearchParams): string {
+  const query = params.toString();
+  return query ? `?${query}` : '';
+}
```

Modify `src/web/app/(member)/layout.tsx`:

```diff
diff --git a/src/web/app/(member)/layout.tsx b/src/web/app/(member)/layout.tsx
index 06d32be..f6562b4 100644
--- a/src/web/app/(member)/layout.tsx
+++ b/src/web/app/(member)/layout.tsx
@@ -1,8 +1,14 @@
-import type { ReactNode } from 'react';
+import { Suspense, type ReactNode } from 'react';
 import { SessionGate } from '../../src/components/SessionGate';
 
 // The pages in (member) are for a signed-in person who has set a password;
-// the group adds nothing to their paths.
+// the group adds nothing to their paths. SessionGate reads the query string,
+// which a static export knows only in the browser, so it renders inside a
+// Suspense boundary.
 export default function MemberLayout({ children }: { children: ReactNode }) {
-  return <SessionGate>{children}</SessionGate>;
+  return (
+    <Suspense>
+      <SessionGate>{children}</SessionGate>
+    </Suspense>
+  );
 }
```

Modify `src/web/src/screens/SignInScreen.tsx`:

```diff
diff --git a/src/web/src/screens/SignInScreen.tsx b/src/web/src/screens/SignInScreen.tsx
index db6f1d2..81911d7 100644
--- a/src/web/src/screens/SignInScreen.tsx
+++ b/src/web/src/screens/SignInScreen.tsx
@@ -1,7 +1,7 @@
 'use client';
 
 import Link from 'next/link';
-import { useRouter } from 'next/navigation';
+import { useRouter, useSearchParams } from 'next/navigation';
 import { useId, useRef, useState } from 'react';
 import { useTranslation } from 'react-i18next';
 import { ApiError } from '../api/client';
@@ -10,11 +10,14 @@ import { ErrorMessage } from '../components/ErrorMessage';
 import { Field } from '../components/Field';
 import { useFocusOnError } from '../components/useFocusOnError';
 
-// SignInScreen signs a person in with their staff ID and password. Once
-// signed in the form stays disabled until the next screen opens.
+// SignInScreen signs a person in with their staff ID and password, then
+// opens the page SessionGate sent them from (?next=), or home. Once signed
+// in the form stays disabled until the next screen opens. It reads the
+// query string, so its page wraps it in <Suspense>.
 export function SignInScreen() {
   const { t } = useTranslation();
   const router = useRouter();
+  const next = safeNext(useSearchParams().get('next'));
   const signIn = useSignIn();
   const [staffId, setStaffId] = useState('');
   const [password, setPassword] = useState('');
@@ -37,7 +40,7 @@ export function SignInScreen() {
           { staffId, password },
           {
             onSuccess: (session) => {
-              router.replace(session.passwordSet ? '/' : '/set-password');
+              router.replace(session.passwordSet ? next : '/set-password');
             },
             onError: () => {
               sending.current = false;
@@ -80,3 +83,9 @@ export function SignInScreen() {
     </form>
   );
 }
+
+// safeNext is next if it is a path of this app, else home, so a link that
+// names another site cannot send a person there after signing in.
+export function safeNext(next: string | null): string {
+  return next?.startsWith('/') && !next.startsWith('//') && !next.startsWith('/\\') ? next : '/';
+}
```

Modify `src/web/app/sign-in/page.tsx`:

```diff
diff --git a/src/web/app/sign-in/page.tsx b/src/web/app/sign-in/page.tsx
index b7702c6..723a7c5 100644
--- a/src/web/app/sign-in/page.tsx
+++ b/src/web/app/sign-in/page.tsx
@@ -1,5 +1,12 @@
+import { Suspense } from 'react';
 import { SignInScreen } from '../../src/screens/SignInScreen';
 
+// SignInScreen reads ?next=, which a static export knows only in the
+// browser, so it renders inside a Suspense boundary.
 export default function SignInPage() {
-  return <SignInScreen />;
+  return (
+    <Suspense>
+      <SignInScreen />
+    </Suspense>
+  );
 }
```

Create `src/web/src/components/AdminPage.tsx`:

```tsx
'use client';

import Link from 'next/link';
import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';

// AdminPage is a setup screen: a way back to the checklist, its title and
// its content (AC-07).
export function AdminPage({ title, children }: { title: string; children: ReactNode }) {
  const { t } = useTranslation();
  return (
    <section className="flex flex-col gap-4">
      <Link href="/admin" className="self-start underline">
        {t('admin.back')}
      </Link>
      <h1 className="text-xl font-semibold">{title}</h1>
      {children}
    </section>
  );
}
```

Create `src/web/src/screens/AdminHomeScreen.tsx`:

```tsx
'use client';

import Link from 'next/link';
import { useTranslation } from 'react-i18next';
import { stepPages, useMarkStep, useSetup } from '../api/admin';
import { ErrorMessage } from '../components/ErrorMessage';

// AdminHomeScreen is admin home: the setup checklist, tree → tracks and
// ranks → shift types → people → roles → rules → settings, each with its
// completion state and a link to its screen. The Org Admin marks a step
// done, and can reopen any step (AC-07).
export function AdminHomeScreen() {
  const { t } = useTranslation();
  const setup = useSetup();
  const mark = useMarkStep();
  const steps = setup.data?.steps ?? [];
  const done = steps.filter((s) => s.done).length;
  return (
    <section className="flex flex-col gap-4">
      <h1 className="text-xl font-semibold">{t('admin.title')}</h1>
      {setup.isPending && <p>{t('app.loading')}</p>}
      <ErrorMessage error={setup.error ?? mark.error} />
      {setup.data && <p>{t('admin.progress', { done, total: steps.length })}</p>}
      <ol className="flex flex-col gap-2">
        {steps.map((s, i) => (
          <li
            key={s.step}
            className="flex flex-wrap items-center justify-between gap-2 rounded border border-slate-300 p-3"
          >
            <Link href={stepPages[s.step]} className="font-medium underline">
              {i + 1}. {t(`admin.steps.${s.step}`)}
            </Link>
            <span className="flex items-center gap-2">
              <span className={s.done ? 'text-green-800' : 'text-slate-600'}>
                {t(s.done ? 'admin.done' : 'admin.open')}
              </span>
              <button
                type="button"
                disabled={mark.isPending}
                className="rounded border border-slate-400 px-3 py-1"
                onClick={() => {
                  mark.mutate({ step: s.step, done: !s.done });
                }}
              >
                {t(s.done ? 'admin.reopen' : 'admin.markDone', {
                  step: t(`admin.steps.${s.step}`),
                })}
              </button>
            </span>
          </li>
        ))}
      </ol>
    </section>
  );
}
```

Create `src/web/app/(member)/admin/page.tsx`:

```tsx
import { AdminHomeScreen } from '../../../src/screens/AdminHomeScreen';

export default function AdminHomePage() {
  return <AdminHomeScreen />;
}
```

Modify `src/web/src/screens/HomeScreen.tsx`:

```diff
diff --git a/src/web/src/screens/HomeScreen.tsx b/src/web/src/screens/HomeScreen.tsx
index f02ade4..70d50e3 100644
--- a/src/web/src/screens/HomeScreen.tsx
+++ b/src/web/src/screens/HomeScreen.tsx
@@ -1,11 +1,13 @@
 'use client';
 
+import Link from 'next/link';
 import { useRouter } from 'next/navigation';
 import { useTranslation } from 'react-i18next';
 import { useOrg, useSession, useSignOut } from '../api/queries';
 import { ErrorMessage } from '../components/ErrorMessage';
 
-// HomeScreen welcomes the signed-in person to their hospital. SessionGate
+// HomeScreen welcomes the signed-in person to their hospital, and leads a
+// person who may manage the organisation to its setup (AC-07). SessionGate
 // lets only a person who has set a password reach it. It shows loading only
 // while the hospital is on its way; if the hospital cannot be loaded, Frame
 // says why.
@@ -22,6 +24,11 @@ export function HomeScreen() {
       </h1>
       {org.isPending && <p>{t('app.loading')}</p>}
       {org.data && <p>{t('home.welcome', { org: org.data.name })}</p>}
+      {session.data?.grants.some((g) => g.permissions.includes('org.manage')) && (
+        <Link href="/admin" className="self-start underline">
+          {t('home.admin')}
+        </Link>
+      )}
       <ErrorMessage error={signOut.error} />
       <button
         type="button"
```

Modify `src/web/src/i18n/en.json`:

```diff
diff --git a/src/web/src/i18n/en.json b/src/web/src/i18n/en.json
index 1d803e4..194bfb8 100644
--- a/src/web/src/i18n/en.json
+++ b/src/web/src/i18n/en.json
@@ -1,6 +1,12 @@
 {
-  "app": { "loading": "Loading…" },
-  "language": { "th": "ไทย", "en": "English", "label": "Language" },
+  "app": {
+    "loading": "Loading…"
+  },
+  "language": {
+    "th": "ไทย",
+    "en": "English",
+    "label": "Language"
+  },
   "org": {
     "notFound": "No hospital uses this address. Check the web address.",
     "unavailable": "Vein cannot be reached right now. Please try again."
@@ -8,9 +14,13 @@
   "home": {
     "welcome": "Welcome to {{org}}",
     "hello": "Hello, {{name}}",
-    "signOut": "Sign out"
+    "signOut": "Sign out",
+    "admin": "Set up the hospital"
+  },
+  "notFound": {
+    "title": "Page not found",
+    "home": "Back to the home page"
   },
-  "notFound": { "title": "Page not found", "home": "Back to the home page" },
   "signIn": {
     "title": "Sign in",
     "staffId": "Staff ID",
@@ -74,5 +84,23 @@
     "bad_origin": "This request did not come from the hospital's own address. Reload the page, or open the app from the hospital's own web address.",
     "payload_too_large": "What was sent is too large.",
     "unsupported_media_type": "Vein cannot read what was sent. Reload the page and try again."
+  },
+  "admin": {
+    "title": "Set up your hospital",
+    "back": "Back to the setup checklist",
+    "progress": "{{done}} of {{total}} steps done",
+    "done": "Done",
+    "open": "Not done",
+    "markDone": "Mark {{step}} done",
+    "reopen": "Reopen {{step}}",
+    "steps": {
+      "tree": "Unit tree",
+      "tracks": "Tracks and ranks",
+      "shift_types": "Shift types",
+      "people": "People",
+      "roles": "Roles",
+      "rules": "Rules",
+      "settings": "Settings"
+    }
   }
 }
```

Modify `src/web/src/i18n/th.json`:

```diff
diff --git a/src/web/src/i18n/th.json b/src/web/src/i18n/th.json
index dad807c..672e676 100644
--- a/src/web/src/i18n/th.json
+++ b/src/web/src/i18n/th.json
@@ -1,6 +1,12 @@
 {
-  "app": { "loading": "กำลังโหลด…" },
-  "language": { "th": "ไทย", "en": "English", "label": "ภาษา" },
+  "app": {
+    "loading": "กำลังโหลด…"
+  },
+  "language": {
+    "th": "ไทย",
+    "en": "English",
+    "label": "ภาษา"
+  },
   "org": {
     "notFound": "ไม่พบโรงพยาบาลของที่อยู่นี้ โปรดตรวจสอบที่อยู่เว็บ",
     "unavailable": "ไม่สามารถเชื่อมต่อ Vein ได้ในขณะนี้ โปรดลองใหม่อีกครั้ง"
@@ -8,9 +14,13 @@
   "home": {
     "welcome": "ยินดีต้อนรับสู่ {{org}}",
     "hello": "สวัสดี {{name}}",
-    "signOut": "ออกจากระบบ"
+    "signOut": "ออกจากระบบ",
+    "admin": "ตั้งค่าโรงพยาบาล"
+  },
+  "notFound": {
+    "title": "ไม่พบหน้านี้",
+    "home": "กลับหน้าแรก"
   },
-  "notFound": { "title": "ไม่พบหน้านี้", "home": "กลับหน้าแรก" },
   "signIn": {
     "title": "เข้าสู่ระบบ",
     "staffId": "รหัสพนักงาน",
@@ -74,5 +84,23 @@
     "bad_origin": "คำขอนี้ไม่ได้มาจากที่อยู่ของโรงพยาบาล โปรดโหลดหน้าใหม่ หรือเปิดแอปจากที่อยู่เว็บของโรงพยาบาลเอง",
     "payload_too_large": "ข้อมูลที่ส่งมีขนาดใหญ่เกินไป",
     "unsupported_media_type": "ระบบอ่านข้อมูลที่ส่งมาไม่ได้ โปรดโหลดหน้าใหม่แล้วลองอีกครั้ง"
+  },
+  "admin": {
+    "title": "ตั้งค่าโรงพยาบาล",
+    "back": "กลับไปที่รายการตั้งค่า",
+    "progress": "เสร็จแล้ว {{done}} จาก {{total}} ขั้นตอน",
+    "done": "เสร็จแล้ว",
+    "open": "ยังไม่เสร็จ",
+    "markDone": "ทำเครื่องหมายว่า{{step}}เสร็จแล้ว",
+    "reopen": "เปิด{{step}}อีกครั้ง",
+    "steps": {
+      "tree": "โครงสร้างหน่วยงาน",
+      "tracks": "สายงานและระดับ",
+      "shift_types": "ประเภทเวร",
+      "people": "บุคลากร",
+      "roles": "บทบาท",
+      "rules": "กฎ",
+      "settings": "การตั้งค่า"
+    }
   }
 }
```

- [ ] **Step 4: Run every check**

Run in `src/web`:

```sh
pnpm format:check && pnpm lint && pnpm typecheck && pnpm test && pnpm build && pnpm check:api
```

Expected: every command exits 0; `pnpm build` lists the new `/admin` routes as static.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add src/web/src/i18n/index.test.ts \
  src/web/src/components/Frame.test.tsx \
  src/web/src/components/SessionGate.test.tsx \
  src/web/src/screens/SignInScreen.test.tsx \
  src/web/src/screens/LinkLineScreen.test.tsx \
  src/web/src/screens/HomeScreen.test.tsx \
  src/web/src/screens/AdminHomeScreen.test.tsx \
  src/web/src/test/session.ts \
  src/web/src/i18n/index.ts \
  src/web/src/api/queries.ts \
  src/web/src/api/admin.ts \
  src/web/src/components/Frame.tsx \
  src/web/src/components/SessionGate.tsx \
  'src/web/app/(member)/layout.tsx' \
  src/web/src/screens/SignInScreen.tsx \
  src/web/app/sign-in/page.tsx \
  src/web/src/components/AdminPage.tsx \
  src/web/src/screens/AdminHomeScreen.tsx \
  'src/web/app/(member)/admin/page.tsx' \
  src/web/src/screens/HomeScreen.tsx \
  src/web/src/i18n/en.json \
  src/web/src/i18n/th.json
git commit -m "<ticket> feat(web): admin home with the setup checklist; keep the page through sign-in"
```

---

### Task 10: Edit the tree, tracks and shift types in the browser (AC-01, AC-02, AC-03, AC-04)

The first three steps' screens.

- **Units (`/admin/units`):** the tree indented by depth, boundaries
  marked; add a unit under any unit; edit a unit's name, parent and
  boundary, sending only what changed. The root's boundary box is ticked
  and disabled (AC-02).
- **Tracks (`/admin/tracks`):** each track's ranks from the lowest to the
  highest; a new track takes its ranks one per line.
- **Shift types (`/admin/shift-types`):** the list with hours, marking a type
  that ends the next day; one form adds a type or changes the one picked,
  with the unit optional ("Whole organisation"). Colours are drawn with an
  SVG `fill`, since the CSP refuses inline styles.
- `UnitSelect` is the shared unit picker; `src/test/admin.ts` the shared
  fixtures.

**Files:**
- Create: `src/web/src/components/UnitSelect.tsx`, `src/web/src/screens/UnitsScreen.tsx`, `src/web/src/screens/TracksScreen.tsx`, `src/web/src/screens/ShiftTypesScreen.tsx`, `src/web/app/(member)/admin/units/page.tsx`, `src/web/app/(member)/admin/tracks/page.tsx`, `src/web/app/(member)/admin/shift-types/page.tsx`
- Modify: `src/web/src/api/admin.ts`, `src/web/src/i18n/en.json`, `src/web/src/i18n/th.json`
- Test: `src/web/src/test/admin.ts`, `src/web/src/screens/UnitsScreen.test.tsx`, `src/web/src/screens/TracksScreen.test.tsx`, `src/web/src/screens/ShiftTypesScreen.test.tsx`

- [ ] **Step 1: Write the failing tests**

Create `src/web/src/test/admin.ts`:

```ts
import type { ShiftType, Track, Unit } from '../api/admin';

// A small organisation for the setup screens' tests: the hospital, its
// medicine department and a ward under it, one nursing track and a
// morning shift.
export const root: Unit = {
  id: '00000000-0000-4000-8000-000000000001',
  name: 'Wattana',
  boundary: true,
};
export const medicine: Unit = {
  id: '00000000-0000-4000-8000-000000000002',
  parentId: root.id,
  name: 'Medicine',
  boundary: true,
};
export const ward: Unit = {
  id: '00000000-0000-4000-8000-000000000003',
  parentId: medicine.id,
  name: 'Ward 5',
  boundary: false,
};
export const units = [root, medicine, ward];

export const nursing: Track = {
  id: '00000000-0000-4000-8000-000000000010',
  name: 'Nursing',
  ranks: [
    { id: '00000000-0000-4000-8000-000000000011', name: 'PN', level: 1 },
    { id: '00000000-0000-4000-8000-000000000012', name: 'RN', level: 2 },
  ],
};

export const morning: ShiftType = {
  id: '00000000-0000-4000-8000-000000000020',
  code: 'ช',
  label: 'Morning',
  start: '08:00',
  lengthMinutes: 480,
  colour: '#ffd700',
  trackId: nursing.id,
};
```

Create `src/web/src/screens/UnitsScreen.test.tsx`:

```tsx
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { setLanguage } from '../i18n';
import { apiError, json } from '../test/fetch';
import { medicine, root, units, ward } from '../test/admin';
import { renderAt } from '../test/render';
import { serve } from '../test/session';
import { UnitsScreen } from './UnitsScreen';

describe('AC-01 unit tree', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('shows the tree under the organisation, at any depth', async () => {
    serve({ 'GET /api/v1/units': () => json(units) });
    renderAt(<UnitsScreen />, '/admin/units');
    const items = await screen.findAllByRole('listitem');
    expect(items.map((li) => li.textContent)).toEqual([
      'WattanaTrading boundaryEdit Wattana',
      '— MedicineTrading boundaryEdit Medicine',
      '— — Ward 5Edit Ward 5',
    ]);
  });

  it('adds a unit under the unit picked', async () => {
    const seen = serve({
      'GET /api/v1/units': () => json(units),
      'POST /api/v1/units': () =>
        json(
          {
            id: '00000000-0000-4000-8000-000000000004',
            parentId: medicine.id,
            name: 'ICU',
            boundary: false,
          },
          201,
        ),
    });
    renderAt(<UnitsScreen />, '/admin/units');
    await screen.findByRole('button', { name: 'Edit Ward 5' });
    const form = screen.getByRole('heading', { name: 'Add a unit' }).closest('form');
    if (!form) throw new Error('no add form');
    await userEvent.type(within(form).getByLabelText('Name'), 'ICU');
    await userEvent.selectOptions(within(form).getByLabelText('Under'), medicine.id);
    await userEvent.click(within(form).getByRole('button', { name: 'Add unit' }));
    await waitFor(() => {
      expect(seen).toContainEqual({
        method: 'POST',
        path: '/api/v1/units',
        body: { parentId: medicine.id, name: 'ICU' },
      });
    });
  });

  it('renames and moves a unit, sending only what changed, and says why a move is refused', async () => {
    let reply = () => json({ ...ward, name: 'Ward 5A', parentId: root.id });
    const seen = serve({
      'GET /api/v1/units': () => json(units),
      [`PATCH /api/v1/units/${ward.id}`]: () => reply(),
    });
    renderAt(<UnitsScreen />, '/admin/units');
    await userEvent.click(await screen.findByRole('button', { name: 'Edit Ward 5' }));
    const name = screen.getAllByLabelText('Name')[0];
    if (!name) throw new Error('no name field');
    await userEvent.clear(name);
    await userEvent.type(name, 'Ward 5A');
    await userEvent.selectOptions(screen.getAllByLabelText('Under')[0] ?? name, root.id);
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(seen).toContainEqual({
        method: 'PATCH',
        path: `/api/v1/units/${ward.id}`,
        body: { name: 'Ward 5A', parentId: root.id },
      });
    });
    reply = () => apiError(409, 'move_cycle');
    await userEvent.click(await screen.findByRole('button', { name: 'Edit Ward 5' }));
    await userEvent.selectOptions(screen.getAllByLabelText('Under')[0] ?? name, root.id);
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'A unit cannot move under itself or one of its own units.',
    );
  });
});

describe('AC-02 trading boundary', () => {
  it('marks a unit as a trading boundary; the root always is one', async () => {
    setLanguage('en');
    const seen = serve({
      'GET /api/v1/units': () => json(units),
      [`PATCH /api/v1/units/${ward.id}`]: () => json({ ...ward, boundary: true }),
    });
    renderAt(<UnitsScreen />, '/admin/units');
    await userEvent.click(await screen.findByRole('button', { name: 'Edit Wattana' }));
    expect(screen.getByRole('checkbox', { name: /Trading boundary/ })).toBeChecked();
    expect(screen.getByRole('checkbox', { name: /Trading boundary/ })).toBeDisabled();
    await userEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    await userEvent.click(screen.getByRole('button', { name: 'Edit Ward 5' }));
    await userEvent.click(screen.getByRole('checkbox', { name: /Trading boundary/ }));
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(seen).toContainEqual({
        method: 'PATCH',
        path: `/api/v1/units/${ward.id}`,
        body: { boundary: true },
      });
    });
  });
});
```

Create `src/web/src/screens/TracksScreen.test.tsx`:

```tsx
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { setLanguage } from '../i18n';
import { apiError, json } from '../test/fetch';
import { nursing } from '../test/admin';
import { renderAt } from '../test/render';
import { serve } from '../test/session';
import { TracksScreen } from './TracksScreen';

describe('AC-03 tracks and ranks', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('shows each track with its ranks from the lowest to the highest', async () => {
    serve({ 'GET /api/v1/tracks': () => json([nursing]) });
    renderAt(<TracksScreen />, '/admin/tracks');
    const track = (await screen.findByRole('heading', { name: 'Nursing' })).closest('section');
    if (!track) throw new Error('no track section');
    expect(
      within(track)
        .getAllByRole('listitem')
        .map((li) => li.textContent),
    ).toEqual(['PN', 'RN']);
  });

  it('defines a track with ordered ranks, one per line', async () => {
    const seen = serve({
      'GET /api/v1/tracks': () => json([]),
      'POST /api/v1/tracks': () =>
        json({ ...nursing, id: '00000000-0000-4000-8000-000000000013' }, 201),
    });
    renderAt(<TracksScreen />, '/admin/tracks');
    await userEvent.type(await screen.findByLabelText('Track name'), 'Medicine');
    await userEvent.type(
      screen.getByLabelText('Ranks, one per line, from the lowest to the highest'),
      'Intern{enter}Resident{enter}{enter} Staff {enter}',
    );
    await userEvent.click(screen.getByRole('button', { name: 'Add track' }));
    await waitFor(() => {
      expect(seen).toContainEqual({
        method: 'POST',
        path: '/api/v1/tracks',
        body: { name: 'Medicine', ranks: ['Intern', 'Resident', 'Staff'] },
      });
    });
  });

  it('says why a track is refused', async () => {
    serve({
      'GET /api/v1/tracks': () => json([nursing]),
      'POST /api/v1/tracks': () => apiError(422, 'rank_name_repeated'),
    });
    renderAt(<TracksScreen />, '/admin/tracks');
    await userEvent.type(await screen.findByLabelText('Track name'), 'Pharmacy');
    await userEvent.type(
      screen.getByLabelText('Ranks, one per line, from the lowest to the highest'),
      'P1{enter}P1',
    );
    await userEvent.click(screen.getByRole('button', { name: 'Add track' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Each rank of a track needs its own name.',
    );
  });
});
```

Create `src/web/src/screens/ShiftTypesScreen.test.tsx`:

```tsx
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { setLanguage } from '../i18n';
import { apiError, json } from '../test/fetch';
import { morning, nursing, units, ward } from '../test/admin';
import { renderAt } from '../test/render';
import { serve } from '../test/session';
import { ShiftTypesScreen, crossesMidnight, endOf } from './ShiftTypesScreen';

const night = {
  ...morning,
  id: '00000000-0000-4000-8000-000000000021',
  code: 'ด',
  label: 'Night',
  start: '20:00',
  lengthMinutes: 720,
  unitId: ward.id,
};

function structure(extra: Record<string, () => Response> = {}) {
  return serve({
    'GET /api/v1/shift-types': () => json([morning, night]),
    'GET /api/v1/tracks': () => json([nursing]),
    'GET /api/v1/units': () => json(units),
    ...extra,
  });
}

describe('AC-04 shift types', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('lists each type with its hours, track and unit; a type may cross midnight', async () => {
    structure();
    renderAt(<ShiftTypesScreen />, '/admin/shift-types');
    await screen.findByText('Ward 5', { selector: 'td' });
    const rows = screen.getAllByRole('row');
    expect(rows.slice(1).map((r) => r.textContent)).toEqual([
      'ชMorning08:00–16:00NursingWhole organisationEdit ช',
      'ดNight20:00–08:00 (next day)NursingWard 5Edit ด',
    ]);
    expect(crossesMidnight(night)).toBe(true);
    expect(endOf({ ...night, lengthMinutes: 240 })).toBe('00:00');
    expect(crossesMidnight({ ...night, lengthMinutes: 240 })).toBe(false);
  });

  it('defines a type with code, label, start, length, colour, track and a unit', async () => {
    const seen = structure({ 'POST /api/v1/shift-types': () => json(night, 201) });
    renderAt(<ShiftTypesScreen />, '/admin/shift-types');
    await userEvent.type(await screen.findByLabelText('Code'), 'บ');
    await userEvent.type(screen.getByLabelText('Label'), 'Evening');
    await userEvent.clear(screen.getByLabelText('Start time'));
    await userEvent.type(screen.getByLabelText('Start time'), '16:00');
    await userEvent.clear(screen.getByLabelText('Length in minutes'));
    await userEvent.type(screen.getByLabelText('Length in minutes'), '480');
    await userEvent.selectOptions(screen.getByLabelText('Unit'), ward.id);
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(seen).toContainEqual({
        method: 'POST',
        path: '/api/v1/shift-types',
        body: {
          code: 'บ',
          label: 'Evening',
          start: '16:00',
          lengthMinutes: 480,
          colour: '#3b82f6',
          trackId: nursing.id,
          unitId: ward.id,
        },
      });
    });
  });

  it('changes a type, which may then apply across the organisation', async () => {
    const seen = structure({
      [`PUT /api/v1/shift-types/${night.id}`]: () => apiError(409, 'shift_code_taken'),
    });
    renderAt(<ShiftTypesScreen />, '/admin/shift-types');
    await userEvent.click(await screen.findByRole('button', { name: 'Edit ด' }));
    await userEvent.selectOptions(screen.getByLabelText('Unit'), '');
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'This track already has a shift type with this code here.',
    );
    const put = seen.find((r) => r.method === 'PUT');
    expect(put?.body).toEqual({
      code: 'ด',
      label: 'Night',
      start: '20:00',
      lengthMinutes: 720,
      colour: '#ffd700',
      trackId: nursing.id,
    });
  });
});
```

- [ ] **Step 2: Run them and watch them fail**

Run (in `src/web`): `pnpm test`

Expected: FAIL; the three new test files fail to import their screens.

- [ ] **Step 3: Implement**

Modify `src/web/src/api/admin.ts`:

```diff
diff --git a/src/web/src/api/admin.ts b/src/web/src/api/admin.ts
index f3f2865..ccaff6c 100644
--- a/src/web/src/api/admin.ts
+++ b/src/web/src/api/admin.ts
@@ -1,13 +1,20 @@
-import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
+import { useMutation, useQuery, useQueryClient, type QueryKey } from '@tanstack/react-query';
 import { api, unwrap } from './client';
 import type { components } from './schema';
 
 export type SetupStepName = components['schemas']['SetupStepName'];
 export type Setup = components['schemas']['Setup'];
+export type Unit = components['schemas']['Unit'];
+export type UnitChange = components['schemas']['UnitChange'];
+export type Track = components['schemas']['Track'];
+export type ShiftType = components['schemas']['ShiftType'];
 
 // adminKeys are the query keys of the setup screens' data (Plan 3).
 export const adminKeys = {
   setup: ['setup'] as const,
+  units: ['units'] as const,
+  tracks: ['tracks'] as const,
+  shiftTypes: ['shift-types'] as const,
 };
 
 // stepPages are the screens of the setup checklist's steps (AC-07).
@@ -41,3 +48,78 @@ export function useMarkStep() {
     },
   });
 }
+
+// useChange runs a change and then reloads the data under key, so every
+// screen shows what the API holds.
+function useChange<T, R>(key: QueryKey, call: (input: T) => Promise<R>) {
+  const client = useQueryClient();
+  return useMutation({
+    mutationFn: call,
+    onSuccess: () => client.invalidateQueries({ queryKey: key }),
+  });
+}
+
+// useUnits is the unit tree, depth first from the root (AC-01).
+export function useUnits() {
+  return useQuery({
+    queryKey: adminKeys.units,
+    queryFn: async () => unwrap(await api.GET('/units')),
+  });
+}
+
+export function useAddUnit() {
+  return useChange(adminKeys.units, async (body: { parentId: string; name: string }) =>
+    unwrap(await api.POST('/units', { body })),
+  );
+}
+
+// useChangeUnit renames, moves or marks a unit as a trading boundary
+// (AC-01, AC-02).
+export function useChangeUnit() {
+  return useChange(adminKeys.units, async ({ id, ...body }: UnitChange & { id: string }) =>
+    unwrap(await api.PATCH('/units/{id}', { params: { path: { id } }, body })),
+  );
+}
+
+// useTracks is every track with its ranks in order (AC-03).
+export function useTracks() {
+  return useQuery({
+    queryKey: adminKeys.tracks,
+    queryFn: async () => unwrap(await api.GET('/tracks')),
+  });
+}
+
+export function useAddTrack() {
+  return useChange(adminKeys.tracks, async (body: { name: string; ranks: string[] }) =>
+    unwrap(await api.POST('/tracks', { body })),
+  );
+}
+
+// useShiftTypes is every shift type (AC-04).
+export function useShiftTypes() {
+  return useQuery({
+    queryKey: adminKeys.shiftTypes,
+    queryFn: async () => unwrap(await api.GET('/shift-types')),
+  });
+}
+
+// useSaveShiftType adds a shift type, or changes every field of the one
+// its id names.
+export function useSaveShiftType() {
+  return useChange(adminKeys.shiftTypes, async ({ id, ...body }: ShiftType) =>
+    id
+      ? unwrap(await api.PUT('/shift-types/{id}', { params: { path: { id } }, body }))
+      : unwrap(await api.POST('/shift-types', { body })),
+  );
+}
+
+// withDepth gives each unit of a depth-first list its depth: the root's is
+// 0.
+export function withDepth(units: Unit[]): (Unit & { depth: number })[] {
+  const depth = new Map<string, number>();
+  return units.map((u) => {
+    const d = u.parentId === undefined ? 0 : (depth.get(u.parentId) ?? 0) + 1;
+    depth.set(u.id, d);
+    return { ...u, depth: d };
+  });
+}
```

Create `src/web/src/components/UnitSelect.tsx`:

```tsx
'use client';

import { useId } from 'react';
import { withDepth, type Unit } from '../api/admin';

// UnitSelect picks a unit of the tree, each indented by its depth. With
// none, it offers an empty choice first, labelled none, whose value is ''.
export function UnitSelect(props: {
  label: string;
  units: Unit[];
  value: string;
  onChange: (id: string) => void;
  none?: string;
  exclude?: string;
}) {
  const id = useId();
  return (
    <div className="flex flex-col gap-1">
      <label htmlFor={id} className="font-medium">
        {props.label}
      </label>
      <select
        id={id}
        value={props.value}
        className="rounded border border-slate-400 px-3 py-2"
        onChange={(e) => {
          props.onChange(e.target.value);
        }}
      >
        {props.none !== undefined && <option value="">{props.none}</option>}
        {withDepth(props.units)
          .filter((u) => u.id !== props.exclude)
          .map((u) => (
            <option key={u.id} value={u.id}>
              {'  '.repeat(u.depth) + u.name}
            </option>
          ))}
      </select>
    </div>
  );
}
```

Create `src/web/src/screens/UnitsScreen.tsx`:

```tsx
'use client';

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useAddUnit, useChangeUnit, useUnits, withDepth, type Unit } from '../api/admin';
import { AdminPage } from '../components/AdminPage';
import { ErrorMessage } from '../components/ErrorMessage';
import { Field } from '../components/Field';
import { UnitSelect } from '../components/UnitSelect';

// UnitsScreen edits the unit tree (AC-01): it lists the units under the
// organisation, the root, adds a unit under any unit, and renames, moves or
// marks a unit as a trading boundary (AC-02). The root is always a
// boundary and has no parent.
export function UnitsScreen() {
  const { t } = useTranslation();
  const units = useUnits();
  const [editing, setEditing] = useState<Unit | null>(null);
  const list = units.data ?? [];
  return (
    <AdminPage title={t('units.title')}>
      {units.isPending && <p>{t('app.loading')}</p>}
      <ErrorMessage error={units.error} />
      <ul className="flex flex-col gap-1">
        {withDepth(list).map((u) => (
          <li key={u.id} className="flex items-center justify-between gap-2">
            <span>
              <span aria-hidden="true">{'— '.repeat(u.depth)}</span>
              {u.name}
              {u.boundary && (
                <span className="ml-2 rounded bg-slate-200 px-2 text-sm">
                  {t('units.boundary')}
                </span>
              )}
            </span>
            <button
              type="button"
              className="rounded border border-slate-400 px-3 py-1"
              onClick={() => {
                setEditing(u);
              }}
            >
              {t('units.edit', { name: u.name })}
            </button>
          </li>
        ))}
      </ul>
      {editing && (
        <EditUnit
          key={editing.id}
          unit={editing}
          units={list}
          onDone={() => {
            setEditing(null);
          }}
        />
      )}
      {list.length > 0 && <AddUnit units={list} />}
    </AdminPage>
  );
}

function AddUnit({ units }: { units: Unit[] }) {
  const { t } = useTranslation();
  const add = useAddUnit();
  const [name, setName] = useState('');
  const [parentId, setParentId] = useState(units[0]?.id ?? '');
  return (
    <form
      className="flex flex-col gap-3 rounded border border-slate-300 p-3"
      onSubmit={(e) => {
        e.preventDefault();
        add.mutate(
          { parentId, name },
          {
            onSuccess: () => {
              setName('');
            },
          },
        );
      }}
    >
      <h2 className="font-semibold">{t('units.add')}</h2>
      <Field label={t('units.name')} value={name} onChange={setName} autoComplete="off" />
      <UnitSelect label={t('units.parent')} units={units} value={parentId} onChange={setParentId} />
      <ErrorMessage error={add.error} />
      <button
        type="submit"
        disabled={add.isPending}
        className="self-start rounded bg-slate-800 px-4 py-2 text-white"
      >
        {t('units.addSubmit')}
      </button>
    </form>
  );
}

// EditUnit sends only what changed.
function EditUnit({ unit, units, onDone }: { unit: Unit; units: Unit[]; onDone: () => void }) {
  const { t } = useTranslation();
  const change = useChangeUnit();
  const [name, setName] = useState(unit.name);
  const [parentId, setParentId] = useState(unit.parentId ?? '');
  const [boundary, setBoundary] = useState(unit.boundary);
  const root = unit.parentId === undefined;
  return (
    <form
      className="flex flex-col gap-3 rounded border border-slate-300 p-3"
      onSubmit={(e) => {
        e.preventDefault();
        const changed = {
          ...(name !== unit.name && { name }),
          ...(!root && parentId !== unit.parentId && { parentId }),
          ...(boundary !== unit.boundary && { boundary }),
        };
        if (Object.keys(changed).length === 0) {
          onDone();
          return;
        }
        change.mutate({ id: unit.id, ...changed }, { onSuccess: onDone });
      }}
    >
      <h2 className="font-semibold">{t('units.editTitle', { name: unit.name })}</h2>
      <Field label={t('units.name')} value={name} onChange={setName} autoComplete="off" />
      {!root && (
        <UnitSelect
          label={t('units.parent')}
          units={units}
          value={parentId}
          onChange={setParentId}
          exclude={unit.id}
        />
      )}
      <label className="flex items-center gap-2">
        <input
          type="checkbox"
          checked={boundary || root}
          disabled={root}
          onChange={(e) => {
            setBoundary(e.target.checked);
          }}
        />
        {t('units.isBoundary')}
      </label>
      <ErrorMessage error={change.error} />
      <div className="flex gap-2">
        <button
          type="submit"
          disabled={change.isPending}
          className="rounded bg-slate-800 px-4 py-2 text-white"
        >
          {t('units.save')}
        </button>
        <button
          type="button"
          className="rounded border border-slate-400 px-4 py-2"
          onClick={onDone}
        >
          {t('units.cancel')}
        </button>
      </div>
    </form>
  );
}
```

Create `src/web/src/screens/TracksScreen.tsx`:

```tsx
'use client';

import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useAddTrack, useTracks } from '../api/admin';
import { AdminPage } from '../components/AdminPage';
import { ErrorMessage } from '../components/ErrorMessage';
import { Field } from '../components/Field';

// TracksScreen lists the tracks, each with its ranks from the lowest to the
// highest, and defines a track with ordered ranks, one per line (AC-03).
// Ranks compare only within their track.
export function TracksScreen() {
  const { t } = useTranslation();
  const tracks = useTracks();
  const add = useAddTrack();
  const [name, setName] = useState('');
  const [ranks, setRanks] = useState('');
  const ranksId = useId();
  return (
    <AdminPage title={t('tracks.title')}>
      {tracks.isPending && <p>{t('app.loading')}</p>}
      <ErrorMessage error={tracks.error} />
      {tracks.data?.map((track) => (
        <section key={track.id} className="rounded border border-slate-300 p-3">
          <h2 className="font-semibold">{track.name}</h2>
          <ol className="list-decimal pl-6">
            {track.ranks.map((r) => (
              <li key={r.id}>{r.name}</li>
            ))}
          </ol>
        </section>
      ))}
      <form
        className="flex flex-col gap-3 rounded border border-slate-300 p-3"
        onSubmit={(e) => {
          e.preventDefault();
          const list = ranks
            .split('\n')
            .map((r) => r.trim())
            .filter(Boolean);
          add.mutate(
            { name, ranks: list },
            {
              onSuccess: () => {
                setName('');
                setRanks('');
              },
            },
          );
        }}
      >
        <h2 className="font-semibold">{t('tracks.add')}</h2>
        <Field label={t('tracks.name')} value={name} onChange={setName} autoComplete="off" />
        <label htmlFor={ranksId} className="font-medium">
          {t('tracks.ranks')}
        </label>
        <textarea
          id={ranksId}
          value={ranks}
          rows={5}
          required
          className="rounded border border-slate-400 px-3 py-2"
          onChange={(e) => {
            setRanks(e.target.value);
          }}
        />
        <ErrorMessage error={add.error} />
        <button
          type="submit"
          disabled={add.isPending}
          className="self-start rounded bg-slate-800 px-4 py-2 text-white"
        >
          {t('tracks.addSubmit')}
        </button>
      </form>
    </AdminPage>
  );
}
```

Create `src/web/src/screens/ShiftTypesScreen.tsx`:

```tsx
'use client';

import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useSaveShiftType, useShiftTypes, useTracks, useUnits, type ShiftType } from '../api/admin';
import type { Track, Unit } from '../api/admin';
import { AdminPage } from '../components/AdminPage';
import { ErrorMessage } from '../components/ErrorMessage';
import { Field } from '../components/Field';
import { UnitSelect } from '../components/UnitSelect';

// ShiftTypesScreen lists the shift types and defines or changes one: its
// code, label, start time, length, colour, track and an optional unit
// (AC-04). A type may run past midnight, which the list shows. Colours are
// drawn with SVG, since the page's Content-Security-Policy refuses inline
// styles.
export function ShiftTypesScreen() {
  const { t } = useTranslation();
  const types = useShiftTypes();
  const tracks = useTracks();
  const units = useUnits();
  const [editing, setEditing] = useState<ShiftType | null>(null);
  const trackName = new Map(tracks.data?.map((tr) => [tr.id, tr.name]));
  const unitName = new Map(units.data?.map((u) => [u.id, u.name]));
  return (
    <AdminPage title={t('shiftTypes.title')}>
      {types.isPending && <p>{t('app.loading')}</p>}
      <ErrorMessage error={types.error ?? tracks.error ?? units.error} />
      <table className="w-full text-left">
        <thead>
          <tr>
            <th>{t('shiftTypes.code')}</th>
            <th>{t('shiftTypes.label')}</th>
            <th>{t('shiftTypes.hours')}</th>
            <th>{t('shiftTypes.track')}</th>
            <th>{t('shiftTypes.unit')}</th>
            <th />
          </tr>
        </thead>
        <tbody>
          {types.data?.map((st) => (
            <tr key={st.id}>
              <td>
                <svg width="12" height="12" aria-hidden="true" className="mr-1 inline">
                  <rect width="12" height="12" fill={st.colour} />
                </svg>
                {st.code}
              </td>
              <td>{st.label}</td>
              <td>
                {st.start}–{endOf(st)}
                {crossesMidnight(st) && ` ${t('shiftTypes.nextDay')}`}
              </td>
              <td>{trackName.get(st.trackId)}</td>
              <td>{st.unitId ? unitName.get(st.unitId) : t('shiftTypes.everywhere')}</td>
              <td>
                <button
                  type="button"
                  className="rounded border border-slate-400 px-3 py-1"
                  onClick={() => {
                    setEditing(st);
                  }}
                >
                  {t('shiftTypes.edit', { code: st.code })}
                </button>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      {tracks.data && units.data && (
        <ShiftTypeForm
          key={editing?.id ?? 'new'}
          type={editing}
          tracks={tracks.data}
          units={units.data}
          onDone={() => {
            setEditing(null);
          }}
        />
      )}
    </AdminPage>
  );
}

function minutesOf(clock: string): number {
  const [h = 0, m = 0] = clock.split(':').map(Number);
  return h * 60 + m;
}

// endOf is the local time the shift ends.
export function endOf(st: ShiftType): string {
  const end = (minutesOf(st.start) + st.lengthMinutes) % 1440;
  return `${String(Math.floor(end / 60)).padStart(2, '0')}:${String(end % 60).padStart(2, '0')}`;
}

export function crossesMidnight(st: ShiftType): boolean {
  return minutesOf(st.start) + st.lengthMinutes > 1440;
}

function ShiftTypeForm(props: {
  type: ShiftType | null;
  tracks: Track[];
  units: Unit[];
  onDone: () => void;
}) {
  const { t } = useTranslation();
  const save = useSaveShiftType();
  const [form, setForm] = useState<ShiftType>(
    props.type ?? {
      code: '',
      label: '',
      start: '07:00',
      lengthMinutes: 480,
      colour: '#3b82f6',
      trackId: props.tracks[0]?.id ?? '',
    },
  );
  const ids = { start: useId(), length: useId(), colour: useId(), track: useId() };
  const set = (change: Partial<ShiftType>) => {
    setForm((f) => ({ ...f, ...change }));
  };
  return (
    <form
      className="flex flex-col gap-3 rounded border border-slate-300 p-3"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate(form, { onSuccess: props.onDone });
      }}
    >
      <h2 className="font-semibold">
        {props.type ? t('shiftTypes.editTitle', { code: props.type.code }) : t('shiftTypes.add')}
      </h2>
      <Field
        label={t('shiftTypes.code')}
        value={form.code}
        onChange={(code) => {
          set({ code });
        }}
        autoComplete="off"
      />
      <Field
        label={t('shiftTypes.label')}
        value={form.label}
        onChange={(label) => {
          set({ label });
        }}
        autoComplete="off"
      />
      <label htmlFor={ids.start} className="font-medium">
        {t('shiftTypes.start')}
      </label>
      <input
        id={ids.start}
        type="time"
        required
        value={form.start}
        className="rounded border border-slate-400 px-3 py-2"
        onChange={(e) => {
          set({ start: e.target.value });
        }}
      />
      <label htmlFor={ids.length} className="font-medium">
        {t('shiftTypes.length')}
      </label>
      <input
        id={ids.length}
        type="number"
        min={1}
        max={1440}
        required
        value={Number.isNaN(form.lengthMinutes) ? '' : form.lengthMinutes}
        className="rounded border border-slate-400 px-3 py-2"
        onChange={(e) => {
          set({ lengthMinutes: e.target.valueAsNumber });
        }}
      />
      <label htmlFor={ids.colour} className="font-medium">
        {t('shiftTypes.colour')}
      </label>
      <input
        id={ids.colour}
        type="color"
        value={form.colour}
        className="h-10 w-16"
        onChange={(e) => {
          set({ colour: e.target.value });
        }}
      />
      <label htmlFor={ids.track} className="font-medium">
        {t('shiftTypes.track')}
      </label>
      <select
        id={ids.track}
        value={form.trackId}
        className="rounded border border-slate-400 px-3 py-2"
        onChange={(e) => {
          set({ trackId: e.target.value });
        }}
      >
        {props.tracks.map((tr) => (
          <option key={tr.id} value={tr.id}>
            {tr.name}
          </option>
        ))}
      </select>
      <UnitSelect
        label={t('shiftTypes.unit')}
        units={props.units}
        value={form.unitId ?? ''}
        none={t('shiftTypes.everywhere')}
        onChange={(unitId) => {
          setForm((f) => {
            const next = { ...f };
            delete next.unitId;
            return unitId ? { ...next, unitId } : next;
          });
        }}
      />
      <ErrorMessage error={save.error} />
      <div className="flex gap-2">
        <button
          type="submit"
          disabled={save.isPending}
          className="rounded bg-slate-800 px-4 py-2 text-white"
        >
          {t('shiftTypes.save')}
        </button>
        {props.type && (
          <button
            type="button"
            className="rounded border border-slate-400 px-4 py-2"
            onClick={props.onDone}
          >
            {t('shiftTypes.cancel')}
          </button>
        )}
      </div>
    </form>
  );
}
```

Create `src/web/app/(member)/admin/units/page.tsx`:

```tsx
import { UnitsScreen } from '../../../../src/screens/UnitsScreen';

export default function UnitsPage() {
  return <UnitsScreen />;
}
```

Create `src/web/app/(member)/admin/tracks/page.tsx`:

```tsx
import { TracksScreen } from '../../../../src/screens/TracksScreen';

export default function TracksPage() {
  return <TracksScreen />;
}
```

Create `src/web/app/(member)/admin/shift-types/page.tsx`:

```tsx
import { ShiftTypesScreen } from '../../../../src/screens/ShiftTypesScreen';

export default function ShiftTypesPage() {
  return <ShiftTypesScreen />;
}
```

Modify `src/web/src/i18n/en.json`:

```diff
diff --git a/src/web/src/i18n/en.json b/src/web/src/i18n/en.json
index 194bfb8..78fbf16 100644
--- a/src/web/src/i18n/en.json
+++ b/src/web/src/i18n/en.json
@@ -62,6 +62,62 @@
     "later": "Too many wrong tries. Please try again later.",
     "onDate": "Too many wrong tries. Try again after {{time}} on {{date}}."
   },
+  "admin": {
+    "title": "Set up your hospital",
+    "back": "Back to the setup checklist",
+    "progress": "{{done}} of {{total}} steps done",
+    "done": "Done",
+    "open": "Not done",
+    "markDone": "Mark {{step}} done",
+    "reopen": "Reopen {{step}}",
+    "steps": {
+      "tree": "Unit tree",
+      "tracks": "Tracks and ranks",
+      "shift_types": "Shift types",
+      "people": "People",
+      "roles": "Roles",
+      "rules": "Rules",
+      "settings": "Settings"
+    }
+  },
+  "units": {
+    "title": "Unit tree",
+    "boundary": "Trading boundary",
+    "edit": "Edit {{name}}",
+    "editTitle": "Edit {{name}}",
+    "add": "Add a unit",
+    "addSubmit": "Add unit",
+    "name": "Name",
+    "parent": "Under",
+    "isBoundary": "Trading boundary: staff trade only within it",
+    "save": "Save",
+    "cancel": "Cancel"
+  },
+  "tracks": {
+    "title": "Tracks and ranks",
+    "add": "Add a track",
+    "addSubmit": "Add track",
+    "name": "Track name",
+    "ranks": "Ranks, one per line, from the lowest to the highest"
+  },
+  "shiftTypes": {
+    "title": "Shift types",
+    "code": "Code",
+    "label": "Label",
+    "hours": "Hours",
+    "start": "Start time",
+    "length": "Length in minutes",
+    "colour": "Colour",
+    "track": "Track",
+    "unit": "Unit",
+    "everywhere": "Whole organisation",
+    "nextDay": "(next day)",
+    "edit": "Edit {{code}}",
+    "editTitle": "Edit {{code}}",
+    "add": "Add a shift type",
+    "save": "Save",
+    "cancel": "Cancel"
+  },
   "error": {
     "unknown": "Something went wrong. Please try again.",
     "internal": "Something went wrong. Please try again.",
@@ -83,24 +139,20 @@
     "forbidden": "You are not allowed to do this.",
     "bad_origin": "This request did not come from the hospital's own address. Reload the page, or open the app from the hospital's own web address.",
     "payload_too_large": "What was sent is too large.",
-    "unsupported_media_type": "Vein cannot read what was sent. Reload the page and try again."
-  },
-  "admin": {
-    "title": "Set up your hospital",
-    "back": "Back to the setup checklist",
-    "progress": "{{done}} of {{total}} steps done",
-    "done": "Done",
-    "open": "Not done",
-    "markDone": "Mark {{step}} done",
-    "reopen": "Reopen {{step}}",
-    "steps": {
-      "tree": "Unit tree",
-      "tracks": "Tracks and ranks",
-      "shift_types": "Shift types",
-      "people": "People",
-      "roles": "Roles",
-      "rules": "Rules",
-      "settings": "Settings"
-    }
+    "unsupported_media_type": "Vein cannot read what was sent. Reload the page and try again.",
+    "unit_name_taken": "Another unit under the same parent has this name.",
+    "root_boundary": "The organisation is always a trading boundary.",
+    "move_root": "The organisation cannot be moved.",
+    "move_cycle": "A unit cannot move under itself or one of its own units.",
+    "no_ranks": "A track needs at least one rank.",
+    "track_name_taken": "Another track has this name.",
+    "rank_name_repeated": "Each rank of a track needs its own name.",
+    "shift_code_invalid": "A code is one word of at most {{max}} characters.",
+    "shift_start_invalid": "The start time is not a time of day.",
+    "shift_length_invalid": "A shift lasts 1 to 1440 minutes.",
+    "colour_invalid": "Pick a colour.",
+    "shift_code_taken": "This track already has a shift type with this code here.",
+    "name_required": "Please enter a name.",
+    "name_invalid": "The name has a character that cannot be used."
   }
 }
```

Modify `src/web/src/i18n/th.json`:

```diff
diff --git a/src/web/src/i18n/th.json b/src/web/src/i18n/th.json
index 672e676..dc65bd6 100644
--- a/src/web/src/i18n/th.json
+++ b/src/web/src/i18n/th.json
@@ -62,6 +62,62 @@
     "later": "ลองผิดหลายครั้งเกินไป โปรดลองใหม่ภายหลัง",
     "onDate": "ลองผิดหลายครั้งเกินไป ลองใหม่ได้หลังเวลา {{time}} วันที่ {{date}}"
   },
+  "admin": {
+    "title": "ตั้งค่าโรงพยาบาล",
+    "back": "กลับไปที่รายการตั้งค่า",
+    "progress": "เสร็จแล้ว {{done}} จาก {{total}} ขั้นตอน",
+    "done": "เสร็จแล้ว",
+    "open": "ยังไม่เสร็จ",
+    "markDone": "ทำเครื่องหมายว่า{{step}}เสร็จแล้ว",
+    "reopen": "เปิด{{step}}อีกครั้ง",
+    "steps": {
+      "tree": "โครงสร้างหน่วยงาน",
+      "tracks": "สายงานและระดับ",
+      "shift_types": "ประเภทเวร",
+      "people": "บุคลากร",
+      "roles": "บทบาท",
+      "rules": "กฎ",
+      "settings": "การตั้งค่า"
+    }
+  },
+  "units": {
+    "title": "โครงสร้างหน่วยงาน",
+    "boundary": "ขอบเขตการแลกเวร",
+    "edit": "แก้ไข {{name}}",
+    "editTitle": "แก้ไข {{name}}",
+    "add": "เพิ่มหน่วยงาน",
+    "addSubmit": "เพิ่มหน่วยงาน",
+    "name": "ชื่อ",
+    "parent": "อยู่ภายใต้",
+    "isBoundary": "ขอบเขตการแลกเวร: แลกเวรกันได้เฉพาะภายในหน่วยนี้",
+    "save": "บันทึก",
+    "cancel": "ยกเลิก"
+  },
+  "tracks": {
+    "title": "สายงานและระดับ",
+    "add": "เพิ่มสายงาน",
+    "addSubmit": "เพิ่มสายงาน",
+    "name": "ชื่อสายงาน",
+    "ranks": "ระดับ บรรทัดละหนึ่งระดับ จากต่ำสุดไปสูงสุด"
+  },
+  "shiftTypes": {
+    "title": "ประเภทเวร",
+    "code": "รหัส",
+    "label": "ชื่อเวร",
+    "hours": "เวลา",
+    "start": "เวลาเริ่ม",
+    "length": "ความยาว (นาที)",
+    "colour": "สี",
+    "track": "สายงาน",
+    "unit": "หน่วยงาน",
+    "everywhere": "ทั้งองค์กร",
+    "nextDay": "(วันถัดไป)",
+    "edit": "แก้ไข {{code}}",
+    "editTitle": "แก้ไข {{code}}",
+    "add": "เพิ่มประเภทเวร",
+    "save": "บันทึก",
+    "cancel": "ยกเลิก"
+  },
   "error": {
     "unknown": "เกิดข้อผิดพลาด โปรดลองใหม่อีกครั้ง",
     "internal": "เกิดข้อผิดพลาด โปรดลองใหม่อีกครั้ง",
@@ -83,24 +139,20 @@
     "forbidden": "คุณไม่มีสิทธิ์ทำรายการนี้",
     "bad_origin": "คำขอนี้ไม่ได้มาจากที่อยู่ของโรงพยาบาล โปรดโหลดหน้าใหม่ หรือเปิดแอปจากที่อยู่เว็บของโรงพยาบาลเอง",
     "payload_too_large": "ข้อมูลที่ส่งมีขนาดใหญ่เกินไป",
-    "unsupported_media_type": "ระบบอ่านข้อมูลที่ส่งมาไม่ได้ โปรดโหลดหน้าใหม่แล้วลองอีกครั้ง"
-  },
-  "admin": {
-    "title": "ตั้งค่าโรงพยาบาล",
-    "back": "กลับไปที่รายการตั้งค่า",
-    "progress": "เสร็จแล้ว {{done}} จาก {{total}} ขั้นตอน",
-    "done": "เสร็จแล้ว",
-    "open": "ยังไม่เสร็จ",
-    "markDone": "ทำเครื่องหมายว่า{{step}}เสร็จแล้ว",
-    "reopen": "เปิด{{step}}อีกครั้ง",
-    "steps": {
-      "tree": "โครงสร้างหน่วยงาน",
-      "tracks": "สายงานและระดับ",
-      "shift_types": "ประเภทเวร",
-      "people": "บุคลากร",
-      "roles": "บทบาท",
-      "rules": "กฎ",
-      "settings": "การตั้งค่า"
-    }
+    "unsupported_media_type": "ระบบอ่านข้อมูลที่ส่งมาไม่ได้ โปรดโหลดหน้าใหม่แล้วลองอีกครั้ง",
+    "unit_name_taken": "มีหน่วยงานชื่อนี้อยู่แล้วภายใต้หน่วยเดียวกัน",
+    "root_boundary": "องค์กรเป็นขอบเขตการแลกเวรเสมอ",
+    "move_root": "ย้ายองค์กรไม่ได้",
+    "move_cycle": "ย้ายหน่วยงานไปอยู่ใต้ตัวเองหรือหน่วยย่อยของตัวเองไม่ได้",
+    "no_ranks": "สายงานต้องมีอย่างน้อยหนึ่งระดับ",
+    "track_name_taken": "มีสายงานชื่อนี้อยู่แล้ว",
+    "rank_name_repeated": "แต่ละระดับในสายงานต้องมีชื่อไม่ซ้ำกัน",
+    "shift_code_invalid": "รหัสเวรเป็นคำเดียว ยาวไม่เกิน {{max}} ตัวอักษร",
+    "shift_start_invalid": "เวลาเริ่มไม่ถูกต้อง",
+    "shift_length_invalid": "เวรยาว 1 ถึง 1440 นาที",
+    "colour_invalid": "โปรดเลือกสี",
+    "shift_code_taken": "สายงานนี้มีประเภทเวรรหัสนี้ที่หน่วยนี้อยู่แล้ว",
+    "name_required": "โปรดใส่ชื่อ",
+    "name_invalid": "ชื่อมีอักขระที่ใช้ไม่ได้"
   }
 }
```

- [ ] **Step 4: Run every check**

Run in `src/web`:

```sh
pnpm format:check && pnpm lint && pnpm typecheck && pnpm test && pnpm build && pnpm check:api
```

Expected: every command exits 0; `pnpm build` lists the new `/admin` routes as static.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add src/web/src/test/admin.ts \
  src/web/src/screens/UnitsScreen.test.tsx \
  src/web/src/screens/TracksScreen.test.tsx \
  src/web/src/screens/ShiftTypesScreen.test.tsx \
  src/web/src/api/admin.ts \
  src/web/src/components/UnitSelect.tsx \
  src/web/src/screens/UnitsScreen.tsx \
  src/web/src/screens/TracksScreen.tsx \
  src/web/src/screens/ShiftTypesScreen.tsx \
  'src/web/app/(member)/admin/units/page.tsx' \
  'src/web/app/(member)/admin/tracks/page.tsx' \
  'src/web/app/(member)/admin/shift-types/page.tsx' \
  src/web/src/i18n/en.json \
  src/web/src/i18n/th.json
git commit -m "<ticket> feat(web): edit the unit tree, tracks and shift types"
```

---

### Task 11: Import and manage people in the browser (AC-05)

The people step (`/admin/people`, AC-05).

- **Import:** an `.xlsx` file, sent as base64 (`base64Of`, in chunks, so a
  large file does not overflow the call stack); the result says how many
  were created, changed and unchanged; a refused list shows every problem
  by line and column, and nothing was imported.
- **People:** staff ID, name, track and rank, home unit and status; switch
  a person off or on; per person, add or remove other units and give a
  one-time code, shown once.
- The file input is not `required`: the button stays disabled until a file
  is picked.

**Files:**
- Create: `src/web/src/screens/PeopleScreen.tsx`, `src/web/app/(member)/admin/people/page.tsx`
- Modify: `src/web/src/api/admin.ts`, `src/web/src/i18n/en.json`, `src/web/src/i18n/th.json`
- Test: `src/web/src/screens/PeopleScreen.test.tsx`

- [ ] **Step 1: Write the failing tests**

Create `src/web/src/screens/PeopleScreen.test.tsx`:

```tsx
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { PersonDetail } from '../api/admin';
import { base64Of } from '../api/admin';
import { setLanguage } from '../i18n';
import { medicine, nursing, units, ward } from '../test/admin';
import { apiError, json } from '../test/fetch';
import { renderAt } from '../test/render';
import { serve } from '../test/session';
import { PeopleScreen } from './PeopleScreen';

const somchai: PersonDetail = {
  id: '00000000-0000-4000-8000-000000000030',
  staffId: 'N001',
  name: 'Somchai',
  trackId: nursing.id,
  rankId: nursing.ranks[1]?.id ?? '',
  homeUnitId: ward.id,
  secondaryUnitIds: [medicine.id],
  active: true,
};

function staffed(extra: Record<string, (r: Request) => Response | Promise<Response>> = {}) {
  return serve({
    'GET /api/v1/people': () => json([somchai]),
    'GET /api/v1/tracks': () => json([nursing]),
    'GET /api/v1/units': () => json(units),
    ...extra,
  });
}

// xlsx is a stand-in for an .xlsx file: the API, not the app, reads it.
const xlsx = new File([new Uint8Array([0x50, 0x4b, 0x03, 0x04, 0xff])], 'staff.xlsx');

describe('AC-05 people', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('imports a staff list and says what it did', async () => {
    const seen = staffed({
      'POST /api/v1/people/import': () => json({ created: 12, updated: 3, unchanged: 40 }),
    });
    renderAt(<PeopleScreen />, '/admin/people');
    await userEvent.upload(await screen.findByLabelText('Staff list'), xlsx);
    await userEvent.click(screen.getByRole('button', { name: 'Import' }));
    expect(await screen.findByRole('status')).toHaveTextContent(
      'Imported: 12 new, 3 changed, 40 unchanged.',
    );
    expect(seen).toContainEqual({
      method: 'POST',
      path: '/api/v1/people/import',
      body: { file: 'UEsDBP8=' },
    });
  });

  it('lists every problem of a list it refused', async () => {
    staffed({
      'POST /api/v1/people/import': () =>
        apiError(422, 'import_invalid', {
          count: 2,
          problems: [
            { line: 3, column: 'rank', code: 'rank_unknown' },
            { line: 7, column: 'staffId', code: 'staff_id_repeated' },
          ],
        }),
    });
    renderAt(<PeopleScreen />, '/admin/people');
    await userEvent.upload(await screen.findByLabelText('Staff list'), xlsx);
    await userEvent.click(screen.getByRole('button', { name: 'Import' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'The list has 2 problems, so nothing was imported.',
    );
    expect(screen.getByText('Line 3, rank: no such rank in this track')).toBeInTheDocument();
    expect(
      screen.getByText('Line 7, staff ID: this staff ID is on another line too'),
    ).toBeInTheDocument();
  });

  it('lists people with their rank and home unit, and switches one off', async () => {
    const seen = staffed({
      [`PUT /api/v1/people/${somchai.id}/active`]: () => json({ ...somchai, active: false }),
    });
    renderAt(<PeopleScreen />, '/admin/people');
    const row = (await screen.findByRole('cell', { name: 'N001' })).closest('tr');
    if (!row) throw new Error('no row');
    await waitFor(() => {
      expect(row).toHaveTextContent('N001SomchaiNursing · RNWard 5Active');
    });
    await userEvent.click(within(row).getByRole('button', { name: 'Switch off Somchai' }));
    await waitFor(() => {
      expect(seen).toContainEqual({
        method: 'PUT',
        path: `/api/v1/people/${somchai.id}/active`,
        body: { active: false },
      });
    });
  });

  it('adds and removes secondary units, and gives a one-time code shown once', async () => {
    const seen = staffed({
      [`POST /api/v1/people/${somchai.id}/memberships`]: () => json(somchai),
      [`DELETE /api/v1/people/${somchai.id}/memberships/${medicine.id}`]: () => json(somchai),
      [`POST /api/v1/people/${somchai.id}/invite`]: () =>
        json({ code: 'K7Q2M9', expiresAt: '2026-10-15T02:00:00Z' }, 201),
    });
    renderAt(<PeopleScreen />, '/admin/people');
    await userEvent.click(
      await screen.findByRole('button', { name: 'Units and invite for Somchai' }),
    );
    await userEvent.click(await screen.findByRole('button', { name: 'Remove Medicine' }));
    await userEvent.selectOptions(screen.getByLabelText('Add a unit'), medicine.id);
    await userEvent.click(screen.getByRole('button', { name: 'Add unit' }));
    await userEvent.click(screen.getByRole('button', { name: 'Give a one-time code' }));
    expect(await screen.findByRole('status')).toHaveTextContent('One-time code: K7Q2M9');
    expect(seen.map((r) => `${r.method} ${r.path}`)).toEqual(
      expect.arrayContaining([
        `DELETE /api/v1/people/${somchai.id}/memberships/${medicine.id}`,
        `POST /api/v1/people/${somchai.id}/memberships`,
        `POST /api/v1/people/${somchai.id}/invite`,
      ]),
    );
  });

  it('sends a file as base64, whatever its size', async () => {
    const bytes = new Uint8Array(100_000).map((_, i) => i % 256);
    const expected = Buffer.from(bytes).toString('base64');
    expect(await base64Of(new Blob([bytes]))).toBe(expected);
  });
});
```

- [ ] **Step 2: Run them and watch them fail**

Run (in `src/web`): `pnpm test src/screens/PeopleScreen.test.tsx`

Expected: FAIL; the test fails to import `PeopleScreen` and `base64Of`.

- [ ] **Step 3: Implement**

Modify `src/web/src/api/admin.ts`:

```diff
diff --git a/src/web/src/api/admin.ts b/src/web/src/api/admin.ts
index ccaff6c..16e96ef 100644
--- a/src/web/src/api/admin.ts
+++ b/src/web/src/api/admin.ts
@@ -8,6 +8,8 @@ export type Unit = components['schemas']['Unit'];
 export type UnitChange = components['schemas']['UnitChange'];
 export type Track = components['schemas']['Track'];
 export type ShiftType = components['schemas']['ShiftType'];
+export type PersonDetail = components['schemas']['PersonDetail'];
+export type ImportProblem = components['schemas']['ImportProblem'];
 
 // adminKeys are the query keys of the setup screens' data (Plan 3).
 export const adminKeys = {
@@ -15,6 +17,7 @@ export const adminKeys = {
   units: ['units'] as const,
   tracks: ['tracks'] as const,
   shiftTypes: ['shift-types'] as const,
+  people: ['people'] as const,
 };
 
 // stepPages are the screens of the setup checklist's steps (AC-07).
@@ -123,3 +126,58 @@ export function withDepth(units: Unit[]): (Unit & { depth: number })[] {
     return { ...u, depth: d };
   });
 }
+
+// usePeople is everyone at home where the caller manages people (AC-05).
+export function usePeople() {
+  return useQuery({
+    queryKey: adminKeys.people,
+    queryFn: async () => unwrap(await api.GET('/people')),
+  });
+}
+
+// base64Of is file's bytes in base64, as the import takes them.
+export async function base64Of(file: Blob): Promise<string> {
+  const bytes = new Uint8Array(await file.arrayBuffer());
+  let binary = '';
+  for (let i = 0; i < bytes.length; i += 0x8000) {
+    binary += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
+  }
+  return btoa(binary);
+}
+
+// useImportPeople imports a staff list, an .xlsx file (AC-05).
+export function useImportPeople() {
+  return useChange(adminKeys.people, async (file: Blob) =>
+    unwrap(await api.POST('/people/import', { body: { file: await base64Of(file) } })),
+  );
+}
+
+// useInvite gives a person a new one-time code, shown once.
+export function useInvite() {
+  return useMutation({
+    mutationFn: async (id: string) =>
+      unwrap(await api.POST('/people/{id}/invite', { params: { path: { id } } })),
+  });
+}
+
+export function useSetActive() {
+  return useChange(adminKeys.people, async ({ id, active }: { id: string; active: boolean }) =>
+    unwrap(await api.PUT('/people/{id}/active', { params: { path: { id } }, body: { active } })),
+  );
+}
+
+export function useAddMembership() {
+  return useChange(adminKeys.people, async ({ id, unitId }: { id: string; unitId: string }) =>
+    unwrap(
+      await api.POST('/people/{id}/memberships', { params: { path: { id } }, body: { unitId } }),
+    ),
+  );
+}
+
+export function useRemoveMembership() {
+  return useChange(adminKeys.people, async ({ id, unitId }: { id: string; unitId: string }) =>
+    unwrap(
+      await api.DELETE('/people/{id}/memberships/{unitId}', { params: { path: { id, unitId } } }),
+    ),
+  );
+}
```

Create `src/web/src/screens/PeopleScreen.tsx`:

```tsx
'use client';

import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  useAddMembership,
  useImportPeople,
  useInvite,
  usePeople,
  useRemoveMembership,
  useSetActive,
  useTracks,
  useUnits,
  type ImportProblem,
  type PersonDetail,
  type Unit,
} from '../api/admin';
import { ApiError } from '../api/client';
import { AdminPage } from '../components/AdminPage';
import { ErrorMessage } from '../components/ErrorMessage';
import { UnitSelect } from '../components/UnitSelect';

// PeopleScreen imports a staff list, where each row creates or updates one
// person with exactly one home unit, and manages the people: secondary
// units, a sign-in invite (a one-time code, shown once) and deactivation
// (AC-05). The API lists only the people the caller manages.
export function PeopleScreen() {
  const { t } = useTranslation();
  const people = usePeople();
  const tracks = useTracks();
  const units = useUnits();
  const setActive = useSetActive();
  const [open, setOpen] = useState<string | null>(null);
  const unitName = new Map(units.data?.map((u) => [u.id, u.name]));
  const rankName = new Map(
    tracks.data?.flatMap((tr) => tr.ranks.map((r) => [r.id, `${tr.name} · ${r.name}`])),
  );
  return (
    <AdminPage title={t('people.title')}>
      <ImportForm />
      {people.isPending && <p>{t('app.loading')}</p>}
      <ErrorMessage error={people.error ?? tracks.error ?? units.error ?? setActive.error} />
      <table className="w-full text-left">
        <thead>
          <tr>
            <th>{t('people.staffId')}</th>
            <th>{t('people.name')}</th>
            <th>{t('people.rank')}</th>
            <th>{t('people.home')}</th>
            <th>{t('people.status')}</th>
            <th />
          </tr>
        </thead>
        <tbody>
          {people.data?.map((p) => (
            <tr key={p.id}>
              <td>{p.staffId}</td>
              <td>{p.name}</td>
              <td>{rankName.get(p.rankId)}</td>
              <td>{unitName.get(p.homeUnitId)}</td>
              <td>{t(p.active ? 'people.active' : 'people.inactive')}</td>
              <td className="flex flex-wrap gap-2">
                <button
                  type="button"
                  className="rounded border border-slate-400 px-3 py-1"
                  onClick={() => {
                    setOpen(open === p.id ? null : p.id);
                  }}
                >
                  {t('people.manage', { name: p.name })}
                </button>
                <button
                  type="button"
                  disabled={setActive.isPending}
                  className="rounded border border-slate-400 px-3 py-1"
                  onClick={() => {
                    setActive.mutate({ id: p.id, active: !p.active });
                  }}
                >
                  {t(p.active ? 'people.deactivate' : 'people.reactivate', { name: p.name })}
                </button>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      {people.data?.map(
        (p) => p.id === open && <PersonPanel key={p.id} person={p} units={units.data ?? []} />,
      )}
    </AdminPage>
  );
}

// ImportForm sends an .xlsx staff list. A list with any problem imports
// nothing, and every problem is listed by its line and column.
function ImportForm() {
  const { t } = useTranslation();
  const importPeople = useImportPeople();
  const [file, setFile] = useState<File | null>(null);
  const fileId = useId();
  const error = importPeople.error;
  const problems =
    error instanceof ApiError &&
    error.code === 'import_invalid' &&
    Array.isArray(error.params.problems)
      ? (error.params.problems as ImportProblem[])
      : [];
  return (
    <form
      className="flex flex-col gap-3 rounded border border-slate-300 p-3"
      onSubmit={(e) => {
        e.preventDefault();
        if (file) {
          importPeople.mutate(file);
        }
      }}
    >
      <h2 className="font-semibold">{t('people.import')}</h2>
      <p className="text-sm text-slate-600">{t('people.importHint')}</p>
      <label htmlFor={fileId} className="font-medium">
        {t('people.file')}
      </label>
      <input
        id={fileId}
        type="file"
        accept=".xlsx,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
        onChange={(e) => {
          setFile(e.target.files?.[0] ?? null);
        }}
      />
      <ErrorMessage error={error} />
      {problems.length > 0 && (
        <ul className="list-disc pl-6 text-red-700">
          {problems.map((p) => (
            <li key={`${String(p.line)}-${p.column}`}>
              {t('people.problem', {
                line: p.line,
                column: t(`people.column.${p.column}`),
                text: t(`people.problems.${p.code}`),
              })}
            </li>
          ))}
        </ul>
      )}
      {importPeople.data && (
        <p role="status" className="text-green-800">
          {t('people.imported', importPeople.data)}
        </p>
      )}
      <button
        type="submit"
        disabled={!file || importPeople.isPending}
        className="self-start rounded bg-slate-800 px-4 py-2 text-white disabled:opacity-50"
      >
        {t('people.importSubmit')}
      </button>
    </form>
  );
}

// PersonPanel gives a person secondary units and a sign-in invite.
function PersonPanel({ person, units }: { person: PersonDetail; units: Unit[] }) {
  const { t, i18n } = useTranslation();
  const add = useAddMembership();
  const remove = useRemoveMembership();
  const invite = useInvite();
  const [unitId, setUnitId] = useState('');
  const unitName = new Map(units.map((u) => [u.id, u.name]));
  return (
    <section className="flex flex-col gap-3 rounded border border-slate-300 p-3">
      <h2 className="font-semibold">{person.name}</h2>
      <h3 className="font-medium">{t('people.secondary')}</h3>
      <ul className="flex flex-col gap-1">
        {person.secondaryUnitIds.map((id) => (
          <li key={id} className="flex items-center justify-between gap-2">
            {unitName.get(id)}
            <button
              type="button"
              disabled={remove.isPending}
              className="rounded border border-slate-400 px-3 py-1"
              onClick={() => {
                remove.mutate({ id: person.id, unitId: id });
              }}
            >
              {t('people.removeUnit', { unit: unitName.get(id) })}
            </button>
          </li>
        ))}
      </ul>
      <UnitSelect
        label={t('people.addUnit')}
        units={units}
        value={unitId}
        none={t('people.pickUnit')}
        exclude={person.homeUnitId}
        onChange={setUnitId}
      />
      <button
        type="button"
        disabled={!unitId || add.isPending}
        className="self-start rounded border border-slate-400 px-3 py-1"
        onClick={() => {
          add.mutate({ id: person.id, unitId });
        }}
      >
        {t('people.addUnitSubmit')}
      </button>
      <ErrorMessage error={add.error ?? remove.error ?? invite.error} />
      <button
        type="button"
        disabled={!person.active || invite.isPending}
        className="self-start rounded bg-slate-800 px-4 py-2 text-white"
        onClick={() => {
          invite.mutate(person.id);
        }}
      >
        {t('people.invite')}
      </button>
      {invite.data && (
        <p role="status">
          {t('people.code', {
            code: invite.data.code,
            until: new Date(invite.data.expiresAt).toLocaleString(i18n.language),
          })}
        </p>
      )}
    </section>
  );
}
```

Create `src/web/app/(member)/admin/people/page.tsx`:

```tsx
import { PeopleScreen } from '../../../../src/screens/PeopleScreen';

export default function PeoplePage() {
  return <PeopleScreen />;
}
```

Modify `src/web/src/i18n/en.json`:

```diff
diff --git a/src/web/src/i18n/en.json b/src/web/src/i18n/en.json
index 78fbf16..54a582b 100644
--- a/src/web/src/i18n/en.json
+++ b/src/web/src/i18n/en.json
@@ -118,6 +118,50 @@
     "save": "Save",
     "cancel": "Cancel"
   },
+  "people": {
+    "title": "People",
+    "import": "Import a staff list",
+    "importHint": "An Excel file (.xlsx): a header row, then staff ID, name, track, rank and home unit in columns A to E. Each row creates or updates one person.",
+    "file": "Staff list",
+    "importSubmit": "Import",
+    "imported": "Imported: {{created}} new, {{updated}} changed, {{unchanged}} unchanged.",
+    "problem": "Line {{line}}, {{column}}: {{text}}",
+    "column": {
+      "staffId": "staff ID",
+      "name": "name",
+      "track": "track",
+      "rank": "rank",
+      "homeUnit": "home unit"
+    },
+    "problems": {
+      "staff_id_missing": "no staff ID",
+      "staff_id_invalid": "not a staff ID",
+      "staff_id_repeated": "this staff ID is on another line too",
+      "name_missing": "no name",
+      "name_invalid": "the name has a character that cannot be used",
+      "track_unknown": "no such track",
+      "rank_unknown": "no such rank in this track",
+      "unit_unknown": "no such unit",
+      "unit_ambiguous": "more than one unit has this name; write its path, such as Medicine / Ward 5"
+    },
+    "staffId": "Staff ID",
+    "name": "Name",
+    "rank": "Track and rank",
+    "home": "Home unit",
+    "status": "Status",
+    "active": "Active",
+    "inactive": "Switched off",
+    "manage": "Units and invite for {{name}}",
+    "deactivate": "Switch off {{name}}",
+    "reactivate": "Switch on {{name}}",
+    "secondary": "Other units",
+    "removeUnit": "Remove {{unit}}",
+    "addUnit": "Add a unit",
+    "addUnitSubmit": "Add unit",
+    "invite": "Give a one-time code",
+    "code": "One-time code: {{code}}, valid until {{until}}. It is shown only now.",
+    "pickUnit": "Choose a unit"
+  },
   "error": {
     "unknown": "Something went wrong. Please try again.",
     "internal": "Something went wrong. Please try again.",
@@ -153,6 +197,14 @@
     "colour_invalid": "Pick a colour.",
     "shift_code_taken": "This track already has a shift type with this code here.",
     "name_required": "Please enter a name.",
-    "name_invalid": "The name has a character that cannot be used."
+    "name_invalid": "The name has a character that cannot be used.",
+    "import_invalid": "The list has {{count}} problems, so nothing was imported.",
+    "import_unreadable": "This file cannot be read. Save it as an Excel .xlsx file and try again.",
+    "import_empty": "The list has no people.",
+    "import_too_large": "A list has at most {{max}} people.",
+    "staff_id_taken": "Another person has this staff ID.",
+    "already_member": "The person is already in this unit.",
+    "home_membership": "The home unit cannot be removed; change it with an import.",
+    "last_org_admin": "The last Org Admin cannot be switched off or lose the role."
   }
 }
```

Modify `src/web/src/i18n/th.json`:

```diff
diff --git a/src/web/src/i18n/th.json b/src/web/src/i18n/th.json
index dc65bd6..79f2f4b 100644
--- a/src/web/src/i18n/th.json
+++ b/src/web/src/i18n/th.json
@@ -118,6 +118,50 @@
     "save": "บันทึก",
     "cancel": "ยกเลิก"
   },
+  "people": {
+    "title": "บุคลากร",
+    "import": "นำเข้ารายชื่อบุคลากร",
+    "importHint": "ไฟล์ Excel (.xlsx): แถวหัวตาราง ตามด้วยรหัสพนักงาน ชื่อ สายงาน ระดับ และหน่วยงานหลัก ในคอลัมน์ A ถึง E แต่ละแถวสร้างหรือแก้ไขบุคลากรหนึ่งคน",
+    "file": "รายชื่อบุคลากร",
+    "importSubmit": "นำเข้า",
+    "imported": "นำเข้าแล้ว: ใหม่ {{created}} คน แก้ไข {{updated}} คน ไม่เปลี่ยน {{unchanged}} คน",
+    "problem": "บรรทัด {{line}}, {{column}}: {{text}}",
+    "column": {
+      "staffId": "รหัสพนักงาน",
+      "name": "ชื่อ",
+      "track": "สายงาน",
+      "rank": "ระดับ",
+      "homeUnit": "หน่วยงานหลัก"
+    },
+    "problems": {
+      "staff_id_missing": "ไม่มีรหัสพนักงาน",
+      "staff_id_invalid": "รหัสพนักงานไม่ถูกต้อง",
+      "staff_id_repeated": "รหัสพนักงานนี้อยู่ในบรรทัดอื่นด้วย",
+      "name_missing": "ไม่มีชื่อ",
+      "name_invalid": "ชื่อมีอักขระที่ใช้ไม่ได้",
+      "track_unknown": "ไม่พบสายงานนี้",
+      "rank_unknown": "ไม่พบระดับนี้ในสายงาน",
+      "unit_unknown": "ไม่พบหน่วยงานนี้",
+      "unit_ambiguous": "มีหลายหน่วยงานชื่อนี้ โปรดใส่เส้นทาง เช่น อายุรกรรม / หอผู้ป่วย 5"
+    },
+    "staffId": "รหัสพนักงาน",
+    "name": "ชื่อ",
+    "rank": "สายงานและระดับ",
+    "home": "หน่วยงานหลัก",
+    "status": "สถานะ",
+    "active": "ใช้งาน",
+    "inactive": "ปิดการใช้งาน",
+    "manage": "หน่วยงานและคำเชิญของ {{name}}",
+    "deactivate": "ปิดการใช้งาน {{name}}",
+    "reactivate": "เปิดการใช้งาน {{name}}",
+    "secondary": "หน่วยงานอื่น",
+    "removeUnit": "นำ {{unit}} ออก",
+    "addUnit": "เพิ่มหน่วยงาน",
+    "addUnitSubmit": "เพิ่มหน่วยงาน",
+    "invite": "ออกรหัสครั้งเดียว",
+    "code": "รหัสครั้งเดียว: {{code}} ใช้ได้ถึง {{until}} รหัสนี้แสดงเพียงครั้งนี้เท่านั้น",
+    "pickUnit": "เลือกหน่วยงาน"
+  },
   "error": {
     "unknown": "เกิดข้อผิดพลาด โปรดลองใหม่อีกครั้ง",
     "internal": "เกิดข้อผิดพลาด โปรดลองใหม่อีกครั้ง",
@@ -153,6 +197,14 @@
     "colour_invalid": "โปรดเลือกสี",
     "shift_code_taken": "สายงานนี้มีประเภทเวรรหัสนี้ที่หน่วยนี้อยู่แล้ว",
     "name_required": "โปรดใส่ชื่อ",
-    "name_invalid": "ชื่อมีอักขระที่ใช้ไม่ได้"
+    "name_invalid": "ชื่อมีอักขระที่ใช้ไม่ได้",
+    "import_invalid": "รายชื่อมีปัญหา {{count}} รายการ จึงยังไม่ได้นำเข้า",
+    "import_unreadable": "อ่านไฟล์นี้ไม่ได้ โปรดบันทึกเป็นไฟล์ Excel .xlsx แล้วลองใหม่",
+    "import_empty": "รายชื่อไม่มีบุคลากร",
+    "import_too_large": "รายชื่อหนึ่งไฟล์มีได้ไม่เกิน {{max}} คน",
+    "staff_id_taken": "มีบุคลากรคนอื่นใช้รหัสพนักงานนี้แล้ว",
+    "already_member": "บุคลากรอยู่ในหน่วยงานนี้แล้ว",
+    "home_membership": "นำหน่วยงานหลักออกไม่ได้ โปรดเปลี่ยนด้วยการนำเข้า",
+    "last_org_admin": "ผู้ดูแลองค์กรคนสุดท้ายถูกปิดการใช้งานหรือนำบทบาทออกไม่ได้"
   }
 }
```

- [ ] **Step 4: Run every check**

Run in `src/web`:

```sh
pnpm format:check && pnpm lint && pnpm typecheck && pnpm test && pnpm build && pnpm check:api
```

Expected: every command exits 0; `pnpm build` lists the new `/admin` routes as static.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add src/web/src/screens/PeopleScreen.test.tsx \
  src/web/src/api/admin.ts \
  src/web/src/screens/PeopleScreen.tsx \
  'src/web/app/(member)/admin/people/page.tsx' \
  src/web/src/i18n/en.json \
  src/web/src/i18n/th.json
git commit -m "<ticket> feat(web): import and manage people"
```

---

### Task 12: Assign roles in the browser (AC-06)

The roles step (`/admin/roles`, AC-06).

- **Assignments:** who holds which role at which unit; remove one; give a
  person a built-in or custom role at a unit, which applies to its whole
  subtree, as the form says.
- **Custom roles:** a name and any set of the catalogue's permissions.
- The API refuses what the admin may not grant (403) and the last Org
  Admin's removal (409 `last_org_admin`); the screen shows its reason.

**Files:**
- Create: `src/web/src/screens/RolesScreen.tsx`, `src/web/app/(member)/admin/roles/page.tsx`
- Modify: `src/web/src/api/admin.ts`, `src/web/src/i18n/en.json`, `src/web/src/i18n/th.json`
- Test: `src/web/src/screens/RolesScreen.test.tsx`

- [ ] **Step 1: Write the failing tests**

Create `src/web/src/screens/RolesScreen.test.tsx`:

```tsx
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { setLanguage } from '../i18n';
import { medicine, nursing, units, ward } from '../test/admin';
import { apiError, json } from '../test/fetch';
import { renderAt } from '../test/render';
import { serve } from '../test/session';
import { RolesScreen } from './RolesScreen';

const somchai = {
  id: '00000000-0000-4000-8000-000000000030',
  staffId: 'N001',
  name: 'Somchai',
  trackId: nursing.id,
  rankId: nursing.ranks[0]?.id ?? '',
  homeUnitId: ward.id,
  secondaryUnitIds: [],
  active: true,
};
const editor = '00000000-0000-4000-8000-000000000040';
const roles = [
  { role: { builtin: 'staff' }, permissions: ['roster.view', 'trade.participate'] },
  { role: { builtin: 'approver' }, permissions: ['trade.approve'] },
  { role: { customId: editor }, name: 'Unit editor', permissions: ['org.manage'] },
];
const assignment = {
  id: '00000000-0000-4000-8000-000000000050',
  personId: somchai.id,
  unitId: medicine.id,
  role: { builtin: 'approver' },
  staffId: 'N001',
  personName: 'Somchai',
};

function rolesApi(extra: Record<string, () => Response> = {}) {
  return serve({
    'GET /api/v1/roles': () => json(roles),
    'GET /api/v1/role-assignments': () => json([assignment]),
    'GET /api/v1/units': () => json(units),
    'GET /api/v1/people': () => json([somchai]),
    ...extra,
  });
}

describe('AC-06 roles', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('lists who holds which role at which unit, and removes one', async () => {
    const seen = rolesApi({
      [`DELETE /api/v1/role-assignments/${assignment.id}`]: () =>
        new Response(null, { status: 204 }),
    });
    renderAt(<RolesScreen />, '/admin/roles');
    const row = (await screen.findByRole('cell', { name: 'N001 Somchai' })).closest('tr');
    if (!row) throw new Error('no row');
    await waitFor(() => {
      expect(row).toHaveTextContent('N001 SomchaiApproverMedicine');
    });
    await userEvent.click(
      within(row).getByRole('button', { name: 'Remove Approver from Somchai' }),
    );
    await waitFor(() => {
      expect(seen).toContainEqual({
        method: 'DELETE',
        path: `/api/v1/role-assignments/${assignment.id}`,
        body: undefined,
      });
    });
  });

  it('gives a person a built-in or custom role at a unit and its subtree', async () => {
    const seen = rolesApi({ 'POST /api/v1/role-assignments': () => json({ id: 'x' }, 201) });
    renderAt(<RolesScreen />, '/admin/roles');
    await screen.findByRole('option', { name: 'N001 Somchai' });
    await userEvent.selectOptions(screen.getByLabelText('Person'), somchai.id);
    await userEvent.selectOptions(screen.getByLabelText('Role'), `custom:${editor}`);
    await userEvent.selectOptions(screen.getByLabelText('Unit'), medicine.id);
    expect(
      screen.getByText('The role applies at this unit and every unit under it.'),
    ).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Give role' }));
    await waitFor(() => {
      expect(seen).toContainEqual({
        method: 'POST',
        path: '/api/v1/role-assignments',
        body: { personId: somchai.id, unitId: medicine.id, role: { customId: editor } },
      });
    });
  });

  it('creates a custom role from any set of permissions, and says why one is refused', async () => {
    let reply = () => json({ role: { customId: 'y' }, name: 'Night lead', permissions: [] }, 201);
    const seen = rolesApi({ 'POST /api/v1/roles': () => reply() });
    renderAt(<RolesScreen />, '/admin/roles');
    await userEvent.type(await screen.findByLabelText('Role name'), 'Night lead');
    await userEvent.click(screen.getByRole('checkbox', { name: 'Approve trades' }));
    await userEvent.click(screen.getByRole('checkbox', { name: 'Reassign shifts' }));
    await userEvent.click(screen.getByRole('button', { name: 'Create role' }));
    await waitFor(() => {
      expect(seen).toContainEqual({
        method: 'POST',
        path: '/api/v1/roles',
        body: { name: 'Night lead', permissions: ['trade.approve', 'shift.reassign'] },
      });
    });
    reply = () => apiError(422, 'no_permissions');
    await userEvent.type(screen.getByLabelText('Role name'), 'Empty');
    await userEvent.click(screen.getByRole('button', { name: 'Create role' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('Pick at least one permission.');
  });
});
```

- [ ] **Step 2: Run them and watch them fail**

Run (in `src/web`): `pnpm test src/screens/RolesScreen.test.tsx`

Expected: FAIL; the test fails to import `RolesScreen`.

- [ ] **Step 3: Implement**

Modify `src/web/src/api/admin.ts`:

```diff
diff --git a/src/web/src/api/admin.ts b/src/web/src/api/admin.ts
index 16e96ef..8a23319 100644
--- a/src/web/src/api/admin.ts
+++ b/src/web/src/api/admin.ts
@@ -1,5 +1,5 @@
 import { useMutation, useQuery, useQueryClient, type QueryKey } from '@tanstack/react-query';
-import { api, unwrap } from './client';
+import { api, unwrap, unwrapEmpty } from './client';
 import type { components } from './schema';
 
 export type SetupStepName = components['schemas']['SetupStepName'];
@@ -10,6 +10,9 @@ export type Track = components['schemas']['Track'];
 export type ShiftType = components['schemas']['ShiftType'];
 export type PersonDetail = components['schemas']['PersonDetail'];
 export type ImportProblem = components['schemas']['ImportProblem'];
+export type Role = components['schemas']['Role'];
+export type RoleRef = components['schemas']['RoleRef'];
+export type Permission = components['schemas']['Permission'];
 
 // adminKeys are the query keys of the setup screens' data (Plan 3).
 export const adminKeys = {
@@ -18,6 +21,8 @@ export const adminKeys = {
   tracks: ['tracks'] as const,
   shiftTypes: ['shift-types'] as const,
   people: ['people'] as const,
+  roles: ['roles'] as const,
+  assignments: ['role-assignments'] as const,
 };
 
 // stepPages are the screens of the setup checklist's steps (AC-07).
@@ -181,3 +186,68 @@ export function useRemoveMembership() {
     ),
   );
 }
+
+// permissions is the catalogue a custom role picks from (AC-06), in the
+// order the API lists it.
+export const permissions: Permission[] = [
+  'roster.view',
+  'trade.participate',
+  'trade.approve',
+  'vacancy.post',
+  'shift.reassign',
+  'rule.override',
+  'roster.manage',
+  'audit.view',
+  'org.manage',
+  'people.manage',
+  'roles.manage',
+];
+
+// roleKey names a role in one string, for a <select>: builtin:<name> or
+// custom:<id>; roleOf reads it back.
+export function roleKey(role: RoleRef): string {
+  return role.builtin ? `builtin:${role.builtin}` : `custom:${role.customId ?? ''}`;
+}
+
+export function roleOf(key: string): RoleRef {
+  const [kind = '', value = ''] = key.split(':');
+  return kind === 'builtin'
+    ? { builtin: value as NonNullable<RoleRef['builtin']> }
+    : { customId: value };
+}
+
+// useRoles is the built-in and custom roles.
+export function useRoles() {
+  return useQuery({
+    queryKey: adminKeys.roles,
+    queryFn: async () => unwrap(await api.GET('/roles')),
+  });
+}
+
+export function useAddRole() {
+  return useChange(adminKeys.roles, async (body: { name: string; permissions: Permission[] }) =>
+    unwrap(await api.POST('/roles', { body })),
+  );
+}
+
+// useAssignments is every role assignment the caller manages (AC-06).
+export function useAssignments() {
+  return useQuery({
+    queryKey: adminKeys.assignments,
+    queryFn: async () => unwrap(await api.GET('/role-assignments')),
+  });
+}
+
+export function useAssign() {
+  return useChange(
+    adminKeys.assignments,
+    async (body: { personId: string; unitId: string; role: RoleRef }) =>
+      unwrap(await api.POST('/role-assignments', { body })),
+  );
+}
+
+export function useUnassign() {
+  return useChange(adminKeys.assignments, async (id: string) => {
+    unwrapEmpty(await api.DELETE('/role-assignments/{id}', { params: { path: { id } } }));
+  });
+}
```

Create `src/web/src/screens/RolesScreen.tsx`:

```tsx
'use client';

import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  permissions,
  roleKey,
  roleOf,
  useAddRole,
  useAssign,
  useAssignments,
  usePeople,
  useRoles,
  useUnassign,
  useUnits,
  type Permission,
  type Role,
  type Unit,
} from '../api/admin';
import { AdminPage } from '../components/AdminPage';
import { ErrorMessage } from '../components/ErrorMessage';
import { Field } from '../components/Field';
import { UnitSelect } from '../components/UnitSelect';

// RolesScreen gives people roles at units, where a role's permissions apply
// to the unit and its whole subtree, and creates custom roles from any set
// of permissions (AC-06). The API refuses an assignment or role that would
// give more than the admin holds.
export function RolesScreen() {
  const { t } = useTranslation();
  const roles = useRoles();
  const assignments = useAssignments();
  const units = useUnits();
  const unassign = useUnassign();
  const unitName = new Map(units.data?.map((u) => [u.id, u.name]));
  const roleName = (r: Role['role']) => {
    if (r.builtin) {
      return t(`roles.builtin.${r.builtin}`);
    }
    return roles.data?.find((x) => x.role.customId === r.customId)?.name ?? '';
  };
  return (
    <AdminPage title={t('roles.title')}>
      {assignments.isPending && <p>{t('app.loading')}</p>}
      <ErrorMessage error={assignments.error ?? roles.error ?? units.error ?? unassign.error} />
      <table className="w-full text-left">
        <thead>
          <tr>
            <th>{t('roles.person')}</th>
            <th>{t('roles.role')}</th>
            <th>{t('roles.unit')}</th>
            <th />
          </tr>
        </thead>
        <tbody>
          {assignments.data?.map((a) => (
            <tr key={a.id}>
              <td>
                {a.staffId} {a.personName}
              </td>
              <td>{roleName(a.role)}</td>
              <td>{unitName.get(a.unitId)}</td>
              <td>
                <button
                  type="button"
                  disabled={unassign.isPending}
                  className="rounded border border-slate-400 px-3 py-1"
                  onClick={() => {
                    unassign.mutate(a.id);
                  }}
                >
                  {t('roles.remove', { role: roleName(a.role), name: a.personName })}
                </button>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      {roles.data && units.data && (
        <AssignForm roles={roles.data} roleName={roleName} units={units.data} />
      )}
      <RoleForm />
    </AdminPage>
  );
}

function AssignForm(props: {
  roles: Role[];
  roleName: (r: Role['role']) => string;
  units: Unit[];
}) {
  const { t } = useTranslation();
  const people = usePeople();
  const assign = useAssign();
  const [personId, setPersonId] = useState('');
  const [unitId, setUnitId] = useState(props.units[0]?.id ?? '');
  const [role, setRole] = useState(roleKey({ builtin: 'staff' }));
  const ids = { person: useId(), role: useId() };
  return (
    <form
      className="flex flex-col gap-3 rounded border border-slate-300 p-3"
      onSubmit={(e) => {
        e.preventDefault();
        assign.mutate({ personId, unitId, role: roleOf(role) });
      }}
    >
      <h2 className="font-semibold">{t('roles.assign')}</h2>
      <label htmlFor={ids.person} className="font-medium">
        {t('roles.person')}
      </label>
      <select
        id={ids.person}
        required
        value={personId}
        className="rounded border border-slate-400 px-3 py-2"
        onChange={(e) => {
          setPersonId(e.target.value);
        }}
      >
        <option value="">{t('roles.pickPerson')}</option>
        {people.data?.map((p) => (
          <option key={p.id} value={p.id}>
            {p.staffId} {p.name}
          </option>
        ))}
      </select>
      <label htmlFor={ids.role} className="font-medium">
        {t('roles.role')}
      </label>
      <select
        id={ids.role}
        value={role}
        className="rounded border border-slate-400 px-3 py-2"
        onChange={(e) => {
          setRole(e.target.value);
        }}
      >
        {props.roles.map((r) => (
          <option key={roleKey(r.role)} value={roleKey(r.role)}>
            {props.roleName(r.role)}
          </option>
        ))}
      </select>
      <UnitSelect label={t('roles.unit')} units={props.units} value={unitId} onChange={setUnitId} />
      <p className="text-sm text-slate-600">{t('roles.subtree')}</p>
      <ErrorMessage error={assign.error ?? people.error} />
      <button
        type="submit"
        disabled={assign.isPending}
        className="self-start rounded bg-slate-800 px-4 py-2 text-white"
      >
        {t('roles.assignSubmit')}
      </button>
    </form>
  );
}

function RoleForm() {
  const { t } = useTranslation();
  const add = useAddRole();
  const [name, setName] = useState('');
  const [chosen, setChosen] = useState<Permission[]>([]);
  return (
    <form
      className="flex flex-col gap-3 rounded border border-slate-300 p-3"
      onSubmit={(e) => {
        e.preventDefault();
        add.mutate(
          { name, permissions: chosen },
          {
            onSuccess: () => {
              setName('');
              setChosen([]);
            },
          },
        );
      }}
    >
      <h2 className="font-semibold">{t('roles.custom')}</h2>
      <Field label={t('roles.name')} value={name} onChange={setName} autoComplete="off" />
      <fieldset className="flex flex-col gap-1">
        <legend className="font-medium">{t('roles.permissions')}</legend>
        {permissions.map((p) => (
          <label key={p} className="flex items-center gap-2">
            <input
              type="checkbox"
              checked={chosen.includes(p)}
              onChange={(e) => {
                setChosen((c) => (e.target.checked ? [...c, p] : c.filter((x) => x !== p)));
              }}
            />
            {t(`roles.permission.${p}`)}
          </label>
        ))}
      </fieldset>
      <ErrorMessage error={add.error} />
      <button
        type="submit"
        disabled={add.isPending}
        className="self-start rounded bg-slate-800 px-4 py-2 text-white"
      >
        {t('roles.customSubmit')}
      </button>
    </form>
  );
}
```

Create `src/web/app/(member)/admin/roles/page.tsx`:

```tsx
import { RolesScreen } from '../../../../src/screens/RolesScreen';

export default function RolesPage() {
  return <RolesScreen />;
}
```

Modify `src/web/src/i18n/en.json`:

```diff
diff --git a/src/web/src/i18n/en.json b/src/web/src/i18n/en.json
index 54a582b..7cdcb3c 100644
--- a/src/web/src/i18n/en.json
+++ b/src/web/src/i18n/en.json
@@ -162,6 +162,41 @@
     "code": "One-time code: {{code}}, valid until {{until}}. It is shown only now.",
     "pickUnit": "Choose a unit"
   },
+  "roles": {
+    "title": "Roles",
+    "person": "Person",
+    "role": "Role",
+    "unit": "Unit",
+    "remove": "Remove {{role}} from {{name}}",
+    "assign": "Give a role",
+    "assignSubmit": "Give role",
+    "pickPerson": "Choose a person",
+    "subtree": "The role applies at this unit and every unit under it.",
+    "custom": "Create a custom role",
+    "customSubmit": "Create role",
+    "name": "Role name",
+    "permissions": "Permissions",
+    "builtin": {
+      "staff": "Staff",
+      "approver": "Approver",
+      "rule_override": "Rule Override",
+      "roster_manager": "Roster Manager",
+      "org_admin": "Org Admin"
+    },
+    "permission": {
+      "roster.view": "See the roster",
+      "trade.participate": "Trade shifts",
+      "trade.approve": "Approve trades",
+      "vacancy.post": "Post vacancies",
+      "shift.reassign": "Reassign shifts",
+      "rule.override": "Override rules",
+      "roster.manage": "Manage the roster",
+      "audit.view": "See the audit log",
+      "org.manage": "Manage the organisation",
+      "people.manage": "Manage people",
+      "roles.manage": "Manage roles"
+    }
+  },
   "error": {
     "unknown": "Something went wrong. Please try again.",
     "internal": "Something went wrong. Please try again.",
@@ -205,6 +240,11 @@
     "staff_id_taken": "Another person has this staff ID.",
     "already_member": "The person is already in this unit.",
     "home_membership": "The home unit cannot be removed; change it with an import.",
-    "last_org_admin": "The last Org Admin cannot be switched off or lose the role."
+    "last_org_admin": "The last Org Admin cannot be switched off or lose the role.",
+    "unknown_permission": "One of the permissions is not known.",
+    "no_permissions": "Pick at least one permission.",
+    "unknown_role": "This role does not exist.",
+    "role_name_taken": "Another role has this name.",
+    "already_assigned": "The person already has this role at this unit."
   }
 }
```

Modify `src/web/src/i18n/th.json`:

```diff
diff --git a/src/web/src/i18n/th.json b/src/web/src/i18n/th.json
index 79f2f4b..366840b 100644
--- a/src/web/src/i18n/th.json
+++ b/src/web/src/i18n/th.json
@@ -162,6 +162,41 @@
     "code": "รหัสครั้งเดียว: {{code}} ใช้ได้ถึง {{until}} รหัสนี้แสดงเพียงครั้งนี้เท่านั้น",
     "pickUnit": "เลือกหน่วยงาน"
   },
+  "roles": {
+    "title": "บทบาท",
+    "person": "บุคลากร",
+    "role": "บทบาท",
+    "unit": "หน่วยงาน",
+    "remove": "นำบทบาท {{role}} ออกจาก {{name}}",
+    "assign": "มอบบทบาท",
+    "assignSubmit": "มอบบทบาท",
+    "pickPerson": "เลือกบุคลากร",
+    "subtree": "บทบาทมีผลที่หน่วยงานนี้และทุกหน่วยงานภายใต้",
+    "custom": "สร้างบทบาทเอง",
+    "customSubmit": "สร้างบทบาท",
+    "name": "ชื่อบทบาท",
+    "permissions": "สิทธิ์",
+    "builtin": {
+      "staff": "บุคลากร",
+      "approver": "ผู้อนุมัติ",
+      "rule_override": "ผู้ยกเว้นกฎ",
+      "roster_manager": "ผู้จัดตารางเวร",
+      "org_admin": "ผู้ดูแลองค์กร"
+    },
+    "permission": {
+      "roster.view": "ดูตารางเวร",
+      "trade.participate": "แลกเวร",
+      "trade.approve": "อนุมัติการแลกเวร",
+      "vacancy.post": "ประกาศเวรว่าง",
+      "shift.reassign": "มอบหมายเวรใหม่",
+      "rule.override": "ยกเว้นกฎ",
+      "roster.manage": "จัดการตารางเวร",
+      "audit.view": "ดูบันทึกการใช้งาน",
+      "org.manage": "จัดการองค์กร",
+      "people.manage": "จัดการบุคลากร",
+      "roles.manage": "จัดการบทบาท"
+    }
+  },
   "error": {
     "unknown": "เกิดข้อผิดพลาด โปรดลองใหม่อีกครั้ง",
     "internal": "เกิดข้อผิดพลาด โปรดลองใหม่อีกครั้ง",
@@ -205,6 +240,11 @@
     "staff_id_taken": "มีบุคลากรคนอื่นใช้รหัสพนักงานนี้แล้ว",
     "already_member": "บุคลากรอยู่ในหน่วยงานนี้แล้ว",
     "home_membership": "นำหน่วยงานหลักออกไม่ได้ โปรดเปลี่ยนด้วยการนำเข้า",
-    "last_org_admin": "ผู้ดูแลองค์กรคนสุดท้ายถูกปิดการใช้งานหรือนำบทบาทออกไม่ได้"
+    "last_org_admin": "ผู้ดูแลองค์กรคนสุดท้ายถูกปิดการใช้งานหรือนำบทบาทออกไม่ได้",
+    "unknown_permission": "มีสิทธิ์ที่ไม่รู้จัก",
+    "no_permissions": "โปรดเลือกอย่างน้อยหนึ่งสิทธิ์",
+    "unknown_role": "ไม่พบบทบาทนี้",
+    "role_name_taken": "มีบทบาทชื่อนี้อยู่แล้ว",
+    "already_assigned": "บุคลากรมีบทบาทนี้ที่หน่วยงานนี้อยู่แล้ว"
   }
 }
```

- [ ] **Step 4: Run every check**

Run in `src/web`:

```sh
pnpm format:check && pnpm lint && pnpm typecheck && pnpm test && pnpm build && pnpm check:api
```

Expected: every command exits 0; `pnpm build` lists the new `/admin` routes as static.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add src/web/src/screens/RolesScreen.test.tsx \
  src/web/src/api/admin.ts \
  src/web/src/screens/RolesScreen.tsx \
  'src/web/app/(member)/admin/roles/page.tsx' \
  src/web/src/i18n/en.json \
  src/web/src/i18n/th.json
git commit -m "<ticket> feat(web): assign roles and create custom roles"
```

---

### Task 13: Show the rules and edit settings in the browser (AC-07 in part, AC-08)

The last two steps.

- **Rules (`/admin/rules`):** AC-44's defaults for Nursing and Medicine
  with their severity, read-only, the cutoff read from the settings.
  Editing rules is Plan 7's; the Org Admin checks the step off here.
- **Settings (`/admin/settings`, AC-08):** the trade cutoff in hours and the
  default language; saving reloads the organisation, so the app's
  starting language follows. LINE: connect with the LINE Login channel ID
  and secret and the Messaging API token, after which only the channel ID
  and date show; disconnect.

**Files:**
- Create: `src/web/src/screens/RulesScreen.tsx`, `src/web/src/screens/SettingsScreen.tsx`, `src/web/app/(member)/admin/rules/page.tsx`, `src/web/app/(member)/admin/settings/page.tsx`
- Modify: `src/web/src/api/admin.ts`, `src/web/src/i18n/en.json`, `src/web/src/i18n/th.json`
- Test: `src/web/src/screens/SettingsScreen.test.tsx`

- [ ] **Step 1: Write the failing tests**

Create `src/web/src/screens/SettingsScreen.test.tsx`:

```tsx
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { setLanguage } from '../i18n';
import { apiError, json } from '../test/fetch';
import { renderAt } from '../test/render';
import { serve } from '../test/session';
import { RulesScreen } from './RulesScreen';
import { SettingsScreen } from './SettingsScreen';

const defaults = { tradeCutoffHours: 24, defaultLanguage: 'th', line: { connected: false } };

describe('AC-08 settings', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('sets the trade cutoff, 24 hours by default, and the default language, Thai', async () => {
    const seen = serve({
      'GET /api/v1/settings': () => json(defaults),
      'PUT /api/v1/settings': () =>
        json({ ...defaults, tradeCutoffHours: 12, defaultLanguage: 'en' }),
    });
    renderAt(<SettingsScreen />, '/admin/settings');
    const cutoff = await screen.findByLabelText('Trade cutoff: hours before a shift starts');
    expect(cutoff).toHaveValue(24);
    expect(screen.getByLabelText('Default language')).toHaveValue('th');
    await userEvent.clear(cutoff);
    await userEvent.type(cutoff, '12');
    await userEvent.selectOptions(screen.getByLabelText('Default language'), 'en');
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByRole('status')).toHaveTextContent('Saved.');
    expect(seen).toContainEqual({
      method: 'PUT',
      path: '/api/v1/settings',
      body: { tradeCutoffHours: 12, defaultLanguage: 'en' },
    });
    // The organisation is loaded again, for the language the app starts in.
    expect(seen.filter((r) => r.path === '/api/v1/org').length).toBeGreaterThan(1);
  });

  it('says why a cutoff is refused', async () => {
    serve({
      'GET /api/v1/settings': () => json(defaults),
      'PUT /api/v1/settings': () => apiError(422, 'cutoff_invalid', { max: 720 }),
    });
    renderAt(<SettingsScreen />, '/admin/settings');
    await userEvent.click(await screen.findByRole('button', { name: 'Save' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'The trade cutoff is 1 to 720 hours.',
    );
  });

  it('connects the LINE Official Account, then shows only the channel ID', async () => {
    const connected = {
      ...defaults,
      line: { connected: true, loginChannelId: '1650000000', connectedAt: '2026-10-08T02:00:00Z' },
    };
    let current: object = defaults;
    const seen = serve({
      'GET /api/v1/settings': () => json(current),
      'PUT /api/v1/settings/line': () => json((current = connected)),
      'DELETE /api/v1/settings/line': () => {
        current = defaults;
        return new Response(null, { status: 204 });
      },
    });
    renderAt(<SettingsScreen />, '/admin/settings');
    await userEvent.type(await screen.findByLabelText('LINE Login channel ID'), '1650000000');
    await userEvent.type(
      screen.getByLabelText('LINE Login channel secret'),
      '0123456789abcdef0123456789abcdef',
    );
    await userEvent.type(
      screen.getByLabelText('Messaging API channel access token'),
      'tok.en-123456789012345',
    );
    await userEvent.click(screen.getByRole('button', { name: 'Connect LINE' }));
    expect(await screen.findByText(/Connected: channel 1650000000/)).toBeInTheDocument();
    expect(screen.queryByDisplayValue('0123456789abcdef0123456789abcdef')).not.toBeInTheDocument();
    expect(seen).toContainEqual({
      method: 'PUT',
      path: '/api/v1/settings/line',
      body: {
        loginChannelId: '1650000000',
        loginChannelSecret: '0123456789abcdef0123456789abcdef',
        messagingAccessToken: 'tok.en-123456789012345',
      },
    });
    await userEvent.click(screen.getByRole('button', { name: 'Disconnect LINE' }));
    expect(await screen.findByRole('button', { name: 'Connect LINE' })).toBeInTheDocument();
  });
});

describe('AC-07 the rules step', () => {
  it("shows a new organisation's rules, with the cutoff from the settings", async () => {
    setLanguage('en');
    serve({ 'GET /api/v1/settings': () => json({ ...defaults, tradeCutoffHours: 36 }) });
    renderAt(<RulesScreen />, '/admin/rules');
    const cutoff = (await screen.findByText('Trade cutoff before the shift starts')).closest('tr');
    await waitFor(() => {
      expect(cutoff).toHaveTextContent('36 h36 hBlocks');
    });
    expect(screen.getByText('Minimum rest between shifts').closest('tr')).toHaveTextContent(
      '11 h8 hBlocks',
    );
    expect(screen.getAllByRole('row')).toHaveLength(12);
  });
});
```

- [ ] **Step 2: Run them and watch them fail**

Run (in `src/web`): `pnpm test src/screens/SettingsScreen.test.tsx`

Expected: FAIL; the test fails to import `RulesScreen` and `SettingsScreen`.

- [ ] **Step 3: Implement**

Modify `src/web/src/api/admin.ts`:

```diff
diff --git a/src/web/src/api/admin.ts b/src/web/src/api/admin.ts
index 8a23319..f15e73d 100644
--- a/src/web/src/api/admin.ts
+++ b/src/web/src/api/admin.ts
@@ -1,5 +1,6 @@
 import { useMutation, useQuery, useQueryClient, type QueryKey } from '@tanstack/react-query';
 import { api, unwrap, unwrapEmpty } from './client';
+import { keys } from './queries';
 import type { components } from './schema';
 
 export type SetupStepName = components['schemas']['SetupStepName'];
@@ -13,6 +14,9 @@ export type ImportProblem = components['schemas']['ImportProblem'];
 export type Role = components['schemas']['Role'];
 export type RoleRef = components['schemas']['RoleRef'];
 export type Permission = components['schemas']['Permission'];
+export type Settings = components['schemas']['Settings'];
+export type SettingsChange = components['schemas']['SettingsChange'];
+export type LineConnect = components['schemas']['LineConnect'];
 
 // adminKeys are the query keys of the setup screens' data (Plan 3).
 export const adminKeys = {
@@ -23,6 +27,7 @@ export const adminKeys = {
   people: ['people'] as const,
   roles: ['roles'] as const,
   assignments: ['role-assignments'] as const,
+  settings: ['settings'] as const,
 };
 
 // stepPages are the screens of the setup checklist's steps (AC-07).
@@ -251,3 +256,41 @@ export function useUnassign() {
     unwrapEmpty(await api.DELETE('/role-assignments/{id}', { params: { path: { id } } }));
   });
 }
+
+// useSettings is the organisation's settings (AC-08).
+export function useSettings() {
+  return useQuery({
+    queryKey: adminKeys.settings,
+    queryFn: async () => unwrap(await api.GET('/settings')),
+  });
+}
+
+// useSaveSettings sets the trade cutoff and the default language, and
+// reloads the organisation, which carries the language the app starts in.
+export function useSaveSettings() {
+  const client = useQueryClient();
+  return useMutation({
+    mutationFn: async (body: SettingsChange) => unwrap(await api.PUT('/settings', { body })),
+    onSuccess: async (settings) => {
+      client.setQueryData(adminKeys.settings, settings);
+      await client.invalidateQueries({ queryKey: keys.org });
+    },
+  });
+}
+
+// useConnectLine connects the organisation's LINE Official Account.
+export function useConnectLine() {
+  const client = useQueryClient();
+  return useMutation({
+    mutationFn: async (body: LineConnect) => unwrap(await api.PUT('/settings/line', { body })),
+    onSuccess: (settings) => {
+      client.setQueryData(adminKeys.settings, settings);
+    },
+  });
+}
+
+export function useDisconnectLine() {
+  return useChange(adminKeys.settings, async () => {
+    unwrapEmpty(await api.DELETE('/settings/line'));
+  });
+}
```

Create `src/web/src/screens/RulesScreen.tsx`:

```tsx
'use client';

import Link from 'next/link';
import { useTranslation } from 'react-i18next';
import { useSettings } from '../api/admin';
import { AdminPage } from '../components/AdminPage';
import { ErrorMessage } from '../components/ErrorMessage';

// The rules a new organisation starts with (AC-44): each rule's default for
// Nursing and for Medicine, and its severity. Editing them is Plan 7's
// rule engine; until then the rules step shows them so the Org Admin can
// check them off (AC-07).
type Value =
  | { hours: number }
  | { count: number }
  | { text: 'alwaysOn' | 'on' | 'off' | 'typeQuota' }
  | 'cutoff';

const rules: { rule: string; nursing: Value; medicine: Value; severity: string }[] = [
  {
    rule: 'eligibility',
    nursing: { text: 'alwaysOn' },
    medicine: { text: 'alwaysOn' },
    severity: 'block',
  },
  {
    rule: 'overlap',
    nursing: { text: 'alwaysOn' },
    medicine: { text: 'alwaysOn' },
    severity: 'block',
  },
  { rule: 'cutoff', nursing: 'cutoff', medicine: 'cutoff', severity: 'block' },
  { rule: 'rest', nursing: { hours: 11 }, medicine: { hours: 8 }, severity: 'block' },
  { rule: 'duty', nursing: { hours: 12 }, medicine: { hours: 24 }, severity: 'block' },
  { rule: 'week', nursing: { hours: 60 }, medicine: { hours: 80 }, severity: 'override' },
  { rule: 'days', nursing: { count: 7 }, medicine: { count: 7 }, severity: 'block' },
  {
    rule: 'typeQuota',
    nursing: { text: 'typeQuota' },
    medicine: { text: 'typeQuota' },
    severity: 'override',
  },
  { rule: 'tradeQuota', nursing: { count: 4 }, medicine: { count: 4 }, severity: 'override' },
  { rule: 'reason', nursing: { text: 'off' }, medicine: { text: 'off' }, severity: 'toggle' },
  { rule: 'onTop', nursing: { text: 'on' }, medicine: { text: 'on' }, severity: 'toggle' },
];

export function RulesScreen() {
  const { t } = useTranslation();
  const settings = useSettings();
  const value = (v: Value) => {
    if (v === 'cutoff') {
      return t('rules.value.hours', { hours: settings.data?.tradeCutoffHours ?? 24 });
    }
    if ('hours' in v) {
      return t('rules.value.hours', { hours: v.hours });
    }
    return 'count' in v ? String(v.count) : t(`rules.value.${v.text}`);
  };
  return (
    <AdminPage title={t('rules.title')}>
      <p>{t('rules.intro')}</p>
      <ErrorMessage error={settings.error} />
      <table className="w-full text-left">
        <thead>
          <tr>
            <th>{t('rules.rule')}</th>
            <th>{t('rules.nursing')}</th>
            <th>{t('rules.medicine')}</th>
            <th>{t('rules.severity')}</th>
          </tr>
        </thead>
        <tbody>
          {rules.map((r) => (
            <tr key={r.rule}>
              <td>{t(`rules.name.${r.rule}`)}</td>
              <td>{value(r.nursing)}</td>
              <td>{value(r.medicine)}</td>
              <td>{t(`rules.severities.${r.severity}`)}</td>
            </tr>
          ))}
        </tbody>
      </table>
      <Link href="/admin/settings" className="self-start underline">
        {t('rules.cutoffLink')}
      </Link>
    </AdminPage>
  );
}
```

Create `src/web/src/screens/SettingsScreen.tsx`:

```tsx
'use client';

import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  useConnectLine,
  useDisconnectLine,
  useSaveSettings,
  useSettings,
  type Settings,
} from '../api/admin';
import { AdminPage } from '../components/AdminPage';
import { ErrorMessage } from '../components/ErrorMessage';
import { Field } from '../components/Field';
import { languages, type Language } from '../i18n';

// SettingsScreen sets the trade cutoff in hours (24 by default), connects
// the organisation's LINE Official Account, and sets the default language
// (Thai by default) (AC-08). LINE's secret and token are sent once and
// never shown again.
export function SettingsScreen() {
  const { t } = useTranslation();
  const settings = useSettings();
  return (
    <AdminPage title={t('settings.title')}>
      {settings.isPending && <p>{t('app.loading')}</p>}
      <ErrorMessage error={settings.error} />
      {settings.data && (
        <>
          <GeneralForm settings={settings.data} />
          <LineSection settings={settings.data} />
        </>
      )}
    </AdminPage>
  );
}

function GeneralForm({ settings }: { settings: Settings }) {
  const { t } = useTranslation();
  const save = useSaveSettings();
  const [cutoff, setCutoff] = useState(String(settings.tradeCutoffHours));
  const [language, setLanguage] = useState<Language>(settings.defaultLanguage);
  const ids = { cutoff: useId(), language: useId() };
  return (
    <form
      className="flex flex-col gap-3 rounded border border-slate-300 p-3"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate({ tradeCutoffHours: Number(cutoff), defaultLanguage: language });
      }}
    >
      <label htmlFor={ids.cutoff} className="font-medium">
        {t('settings.cutoff')}
      </label>
      <input
        id={ids.cutoff}
        type="number"
        min={1}
        max={720}
        required
        value={cutoff}
        className="rounded border border-slate-400 px-3 py-2"
        onChange={(e) => {
          setCutoff(e.target.value);
        }}
      />
      <label htmlFor={ids.language} className="font-medium">
        {t('settings.language')}
      </label>
      <select
        id={ids.language}
        value={language}
        className="rounded border border-slate-400 px-3 py-2"
        onChange={(e) => {
          setLanguage(e.target.value === 'en' ? 'en' : 'th');
        }}
      >
        {languages.map((lng) => (
          <option key={lng} value={lng}>
            {t(`language.${lng}`)}
          </option>
        ))}
      </select>
      <ErrorMessage error={save.error} />
      {save.isSuccess && (
        <p role="status" className="text-green-800">
          {t('settings.saved')}
        </p>
      )}
      <button
        type="submit"
        disabled={save.isPending}
        className="self-start rounded bg-slate-800 px-4 py-2 text-white"
      >
        {t('settings.save')}
      </button>
    </form>
  );
}

function LineSection({ settings }: { settings: Settings }) {
  const { t, i18n } = useTranslation();
  const connect = useConnectLine();
  const disconnect = useDisconnectLine();
  const [form, setForm] = useState({
    loginChannelId: '',
    loginChannelSecret: '',
    messagingAccessToken: '',
  });
  const set = (change: Partial<typeof form>) => {
    setForm((f) => ({ ...f, ...change }));
  };
  if (settings.line.connected) {
    return (
      <section className="flex flex-col gap-3 rounded border border-slate-300 p-3">
        <h2 className="font-semibold">{t('settings.line')}</h2>
        <p>
          {t('settings.lineConnected', {
            id: settings.line.loginChannelId,
            at: new Date(settings.line.connectedAt ?? '').toLocaleDateString(i18n.language),
          })}
        </p>
        <ErrorMessage error={disconnect.error} />
        <button
          type="button"
          disabled={disconnect.isPending}
          className="self-start rounded border border-slate-400 px-4 py-2"
          onClick={() => {
            disconnect.mutate();
          }}
        >
          {t('settings.lineDisconnect')}
        </button>
      </section>
    );
  }
  return (
    <form
      className="flex flex-col gap-3 rounded border border-slate-300 p-3"
      onSubmit={(e) => {
        e.preventDefault();
        connect.mutate(form);
      }}
    >
      <h2 className="font-semibold">{t('settings.line')}</h2>
      <p className="text-sm text-slate-600">{t('settings.lineHint')}</p>
      <Field
        label={t('settings.lineChannelId')}
        value={form.loginChannelId}
        onChange={(loginChannelId) => {
          set({ loginChannelId });
        }}
        autoComplete="off"
      />
      <Field
        label={t('settings.lineSecret')}
        type="password"
        value={form.loginChannelSecret}
        onChange={(loginChannelSecret) => {
          set({ loginChannelSecret });
        }}
        autoComplete="off"
      />
      <Field
        label={t('settings.lineToken')}
        type="password"
        value={form.messagingAccessToken}
        onChange={(messagingAccessToken) => {
          set({ messagingAccessToken });
        }}
        autoComplete="off"
      />
      <ErrorMessage error={connect.error} />
      <button
        type="submit"
        disabled={connect.isPending}
        className="self-start rounded bg-green-700 px-4 py-2 text-white"
      >
        {t('settings.lineConnect')}
      </button>
    </form>
  );
}
```

Create `src/web/app/(member)/admin/rules/page.tsx`:

```tsx
import { RulesScreen } from '../../../../src/screens/RulesScreen';

export default function RulesPage() {
  return <RulesScreen />;
}
```

Create `src/web/app/(member)/admin/settings/page.tsx`:

```tsx
import { SettingsScreen } from '../../../../src/screens/SettingsScreen';

export default function SettingsPage() {
  return <SettingsScreen />;
}
```

Modify `src/web/src/i18n/en.json`:

```diff
diff --git a/src/web/src/i18n/en.json b/src/web/src/i18n/en.json
index 7cdcb3c..f6ac37d 100644
--- a/src/web/src/i18n/en.json
+++ b/src/web/src/i18n/en.json
@@ -197,6 +197,55 @@
       "roles.manage": "Manage roles"
     }
   },
+  "rules": {
+    "title": "Rules",
+    "intro": "A new organisation starts with these rules. Changing them comes in a later release; the trade cutoff is set in Settings.",
+    "rule": "Rule",
+    "nursing": "Nursing",
+    "medicine": "Medicine",
+    "severity": "When broken",
+    "cutoffLink": "Set the trade cutoff in Settings",
+    "name": {
+      "eligibility": "Eligibility",
+      "overlap": "No overlapping shifts",
+      "cutoff": "Trade cutoff before the shift starts",
+      "rest": "Minimum rest between shifts",
+      "duty": "Maximum continuous duty",
+      "week": "Maximum hours in any 7 days",
+      "days": "Maximum consecutive working days",
+      "typeQuota": "Monthly quota per shift type",
+      "tradeQuota": "Monthly trade quota",
+      "reason": "Reason required on release",
+      "onTop": "On-top field visible"
+    },
+    "value": {
+      "hours": "{{hours}} h",
+      "alwaysOn": "Always on",
+      "on": "On",
+      "off": "Off",
+      "typeQuota": "ชบ at most 2"
+    },
+    "severities": {
+      "block": "Blocks",
+      "override": "Needs an override",
+      "toggle": "On or off"
+    }
+  },
+  "settings": {
+    "title": "Settings",
+    "cutoff": "Trade cutoff: hours before a shift starts",
+    "language": "Default language",
+    "save": "Save",
+    "saved": "Saved.",
+    "line": "LINE Official Account",
+    "lineHint": "From the LINE Developers console: the LINE Login channel's ID and secret, and the Messaging API channel's access token. They are not shown again.",
+    "lineChannelId": "LINE Login channel ID",
+    "lineSecret": "LINE Login channel secret",
+    "lineToken": "Messaging API channel access token",
+    "lineConnect": "Connect LINE",
+    "lineConnected": "Connected: channel {{id}}, since {{at}}.",
+    "lineDisconnect": "Disconnect LINE"
+  },
   "error": {
     "unknown": "Something went wrong. Please try again.",
     "internal": "Something went wrong. Please try again.",
@@ -245,6 +294,9 @@
     "no_permissions": "Pick at least one permission.",
     "unknown_role": "This role does not exist.",
     "role_name_taken": "Another role has this name.",
-    "already_assigned": "The person already has this role at this unit."
+    "already_assigned": "The person already has this role at this unit.",
+    "cutoff_invalid": "The trade cutoff is 1 to {{max}} hours.",
+    "language_invalid": "Pick Thai or English.",
+    "line_channel_invalid": "Check the channel ID (digits), the secret (32 characters) and the access token, as LINE shows them."
   }
 }
```

Modify `src/web/src/i18n/th.json`:

```diff
diff --git a/src/web/src/i18n/th.json b/src/web/src/i18n/th.json
index 366840b..10b22ec 100644
--- a/src/web/src/i18n/th.json
+++ b/src/web/src/i18n/th.json
@@ -197,6 +197,55 @@
       "roles.manage": "จัดการบทบาท"
     }
   },
+  "rules": {
+    "title": "กฎ",
+    "intro": "องค์กรใหม่เริ่มต้นด้วยกฎเหล่านี้ การแก้ไขกฎจะมาในรุ่นถัดไป ส่วนเวลาปิดการแลกเวรตั้งได้ที่การตั้งค่า",
+    "rule": "กฎ",
+    "nursing": "พยาบาล",
+    "medicine": "แพทย์",
+    "severity": "เมื่อผิดกฎ",
+    "cutoffLink": "ตั้งเวลาปิดการแลกเวรที่การตั้งค่า",
+    "name": {
+      "eligibility": "สิทธิ์ในการรับเวร",
+      "overlap": "ห้ามเวรซ้อนกัน",
+      "cutoff": "ปิดการแลกเวรก่อนเริ่มเวร",
+      "rest": "เวลาพักขั้นต่ำระหว่างเวร",
+      "duty": "ทำงานต่อเนื่องได้ไม่เกิน",
+      "week": "ชั่วโมงสูงสุดใน 7 วันใดๆ",
+      "days": "ทำงานติดต่อกันได้ไม่เกิน (วัน)",
+      "typeQuota": "โควตาต่อเดือนตามประเภทเวร",
+      "tradeQuota": "โควตาการแลกเวรต่อเดือน",
+      "reason": "ต้องระบุเหตุผลเมื่อปล่อยเวร",
+      "onTop": "แสดงช่องเวรเสริม"
+    },
+    "value": {
+      "hours": "{{hours}} ชม.",
+      "alwaysOn": "เปิดเสมอ",
+      "on": "เปิด",
+      "off": "ปิด",
+      "typeQuota": "ชบ ไม่เกิน 2"
+    },
+    "severities": {
+      "block": "ห้าม",
+      "override": "ต้องได้รับการยกเว้น",
+      "toggle": "เปิดหรือปิด"
+    }
+  },
+  "settings": {
+    "title": "การตั้งค่า",
+    "cutoff": "ปิดการแลกเวร: กี่ชั่วโมงก่อนเริ่มเวร",
+    "language": "ภาษาเริ่มต้น",
+    "save": "บันทึก",
+    "saved": "บันทึกแล้ว",
+    "line": "LINE Official Account",
+    "lineHint": "จาก LINE Developers console: รหัสและ secret ของช่อง LINE Login และ access token ของช่อง Messaging API ข้อมูลเหล่านี้จะไม่แสดงอีก",
+    "lineChannelId": "รหัสช่อง LINE Login",
+    "lineSecret": "Secret ของช่อง LINE Login",
+    "lineToken": "Access token ของช่อง Messaging API",
+    "lineConnect": "เชื่อมต่อ LINE",
+    "lineConnected": "เชื่อมต่อแล้ว: ช่อง {{id}} ตั้งแต่ {{at}}",
+    "lineDisconnect": "ยกเลิกการเชื่อมต่อ LINE"
+  },
   "error": {
     "unknown": "เกิดข้อผิดพลาด โปรดลองใหม่อีกครั้ง",
     "internal": "เกิดข้อผิดพลาด โปรดลองใหม่อีกครั้ง",
@@ -245,6 +294,9 @@
     "no_permissions": "โปรดเลือกอย่างน้อยหนึ่งสิทธิ์",
     "unknown_role": "ไม่พบบทบาทนี้",
     "role_name_taken": "มีบทบาทชื่อนี้อยู่แล้ว",
-    "already_assigned": "บุคลากรมีบทบาทนี้ที่หน่วยงานนี้อยู่แล้ว"
+    "already_assigned": "บุคลากรมีบทบาทนี้ที่หน่วยงานนี้อยู่แล้ว",
+    "cutoff_invalid": "เวลาปิดการแลกเวรต้องอยู่ระหว่าง 1 ถึง {{max}} ชั่วโมง",
+    "language_invalid": "โปรดเลือกภาษาไทยหรืออังกฤษ",
+    "line_channel_invalid": "โปรดตรวจสอบรหัสช่อง (ตัวเลข) secret (32 ตัวอักษร) และ access token ตามที่ LINE แสดง"
   }
 }
```

- [ ] **Step 4: Run every check**

Run in `src/web`:

```sh
pnpm format:check && pnpm lint && pnpm typecheck && pnpm test && pnpm build && pnpm check:api
```

Expected: every command exits 0; `pnpm build` lists the new `/admin` routes as static.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add src/web/src/screens/SettingsScreen.test.tsx \
  src/web/src/api/admin.ts \
  src/web/src/screens/RulesScreen.tsx \
  src/web/src/screens/SettingsScreen.tsx \
  'src/web/app/(member)/admin/rules/page.tsx' \
  'src/web/app/(member)/admin/settings/page.tsx' \
  src/web/src/i18n/en.json \
  src/web/src/i18n/th.json
git commit -m "<ticket> feat(web): the rules step and the settings screen"
```

---

### Task 14: Prove the setup journey end to end (AC-07; AC-01 to AC-08 end to end)

The roadmap's end state, through the real `vein-api` server and
database: the Org Admin `create-org` invited signs in (with their staff ID
in lower case) and completes the checklist, including an Excel import, then
reopens a step. Vitest proves the screens that send each call; this test
proves the calls work together. The READMEs say where setup starts.

**Files:**
- Modify: `src/server/README.md`, `src/web/README.md`
- Test: `src/server/cmd/vein-api/setup_journey_test.go`

- [ ] **Step 1: Write the journey test**

It drives behaviour Tasks 1–13 built, so it passes as soon as it compiles; a failure here is a fault in those tasks, fixed in this ticket.

Create `src/server/cmd/vein-api/setup_journey_test.go`:

```go
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// decodeAs decodes raw into a T, failing the test if it cannot.
func decodeAs[T any](t *testing.T, raw []byte) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	return v
}

// xlsxOf is an .xlsx staff list: a header row, then rows.
func xlsxOf(t *testing.T, rows ...[]any) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	all := append([][]any{{"Staff ID", "Name", "Track", "Rank", "Home unit"}}, rows...)
	for i, r := range all {
		if err := f.SetSheetRow("Sheet1", fmt.Sprintf("A%d", i+1), &r); err != nil {
			t.Fatal(err)
		}
	}
	var b bytes.Buffer
	if err := f.Write(&b); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

type setupState struct {
	Steps []struct {
		Step string `json:"step"`
		Done bool   `json:"done"`
	} `json:"steps"`
}

func (s setupState) done() map[string]bool {
	m := map[string]bool{}
	for _, st := range s.Steps {
		m[st.Step] = st.Done
	}
	return m
}

// AC-01 to AC-08, end to end: the Org Admin vein-api create-org invited
// signs in at the organisation's subdomain and works through the setup
// checklist, through the real vein-api server and database: the unit tree
// with a trading boundary, a track with ranks, a shift type, a staff list
// imported from Excel, a role, the rules and the settings, marking each step
// done; then reopens one. Vitest checks the screens that send these calls.
func TestAC07AnOrgAdminCompletesTheSetupChecklist(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	slug := "set-" + randomHexString(t, 5)
	var out bytes.Buffer
	env := map[string]string{
		"VEIN_DATABASE_URL": pool.Config().ConnString(),
		"VEIN_BASE_DOMAIN":  "vein.example",
		"VEIN_ADDR":         "127.0.0.1:0",
	}
	if err := createOrg(ctx, []string{"-name", "Setup Hospital", "-slug", slug, "-admin-staff-id", "A0001", "-admin-name", "Somchai"},
		envOf(env), &out, time.Now()); err != nil {
		t.Fatalf("create-org: %v", err)
	}
	m := regexp.MustCompile(`One-time code: ([0-9A-Z]{5}-[0-9A-Z]{5})`).FindStringSubmatch(out.String())
	if m == nil {
		t.Fatalf("create-org printed %q, want a one-time code", out.String())
	}
	addr, _, _ := startServe(t, envOf(env))
	b := &browser{t: t, addr: addr, host: slug + ".vein.example", client: &http.Client{Timeout: waitLimit, Transport: &http.Transport{}}}
	t.Cleanup(b.client.CloseIdleConnections)
	b.expect(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": "a0001", "code": m[1]}, http.StatusOK)
	b.expect(http.MethodPut, "/api/v1/session/password", map[string]string{"password": "correct horse 1"}, http.StatusOK)
	mark := func(step string) {
		t.Helper()
		_, raw := b.expect(http.MethodPut, "/api/v1/setup/steps/"+step, map[string]bool{"done": true}, http.StatusOK)
		if !decodeAs[setupState](t, raw).done()[step] {
			t.Fatalf("after marking %s: %s", step, raw)
		}
	}

	t.Run("AC-07/a new organisation's checklist has every step open, in order", func(t *testing.T) {
		_, raw := b.expect(http.MethodGet, "/api/v1/setup", nil, http.StatusOK)
		s := decodeAs[setupState](t, raw)
		var order []string
		for _, st := range s.Steps {
			order = append(order, st.Step)
			if st.Done {
				t.Errorf("step %s is done in a new organisation", st.Step)
			}
		}
		if fmt.Sprint(order) != "[tree tracks shift_types people roles rules settings]" {
			t.Errorf("steps = %v", order)
		}
	})

	type unit struct {
		ID       string `json:"id"`
		ParentID string `json:"parentId"`
		Name     string `json:"name"`
		Boundary bool   `json:"boundary"`
	}
	var medicine unit
	t.Run("AC-01/AC-02/the tree: units at any depth, one a trading boundary", func(t *testing.T) {
		_, raw := b.expect(http.MethodGet, "/api/v1/units", nil, http.StatusOK)
		root := decodeAs[[]unit](t, raw)[0]
		_, raw = b.expect(http.MethodPost, "/api/v1/units", map[string]string{"parentId": root.ID, "name": "Medicine"}, http.StatusCreated)
		medicine = decodeAs[unit](t, raw)
		b.expect(http.MethodPost, "/api/v1/units", map[string]string{"parentId": medicine.ID, "name": "Ward 5"}, http.StatusCreated)
		_, raw = b.expect(http.MethodPatch, "/api/v1/units/"+medicine.ID, map[string]bool{"boundary": true}, http.StatusOK)
		if !decodeAs[unit](t, raw).Boundary {
			t.Errorf("Medicine = %s, want a boundary", raw)
		}
		mark("tree")
	})

	var trackID string
	t.Run("AC-03/tracks and ranks", func(t *testing.T) {
		_, raw := b.expect(http.MethodPost, "/api/v1/tracks", map[string]any{"name": "Nursing", "ranks": []string{"PN", "RN"}}, http.StatusCreated)
		trackID = decodeAs[struct {
			ID string `json:"id"`
		}](t, raw).ID
		mark("tracks")
	})

	t.Run("AC-04/shift types", func(t *testing.T) {
		b.expect(http.MethodPost, "/api/v1/shift-types", map[string]any{"code": "ด", "label": "Night", "start": "20:00",
			"lengthMinutes": 720, "colour": "#1e3a8a", "trackId": trackID}, http.StatusCreated)
		mark("shift_types")
	})

	var nurseID string
	t.Run("AC-05/people, imported from an Excel staff list", func(t *testing.T) {
		file := xlsxOf(t, []any{"N001", "Malee", "Nursing", "RN", "Medicine / Ward 5"}, []any{"N002", "Suda", "Nursing", "PN", "Medicine"})
		_, raw := b.expect(http.MethodPost, "/api/v1/people/import", map[string][]byte{"file": file}, http.StatusOK)
		if r := decodeAs[map[string]int](t, raw); r["created"] != 2 || r["updated"] != 0 {
			t.Errorf("import = %s, want two people created", raw)
		}
		// The same list again, its staff IDs in another case, changes no one.
		file = xlsxOf(t, []any{"n001", "Malee", "Nursing", "RN", "Medicine / Ward 5"}, []any{"n002", "Suda", "Nursing", "PN", "Medicine"})
		_, raw = b.expect(http.MethodPost, "/api/v1/people/import", map[string][]byte{"file": file}, http.StatusOK)
		if r := decodeAs[map[string]int](t, raw); r["created"] != 0 || r["unchanged"] != 2 {
			t.Errorf("second import = %s, want both unchanged", raw)
		}
		_, raw = b.expect(http.MethodGet, "/api/v1/people", nil, http.StatusOK)
		for _, p := range decodeAs[[]struct {
			ID      string `json:"id"`
			StaffID string `json:"staffId"`
		}](t, raw) {
			if p.StaffID == "N001" {
				nurseID = p.ID
			}
		}
		if nurseID == "" {
			t.Fatalf("people = %s, want N001", raw)
		}
		b.expect(http.MethodPost, "/api/v1/people/"+nurseID+"/invite", nil, http.StatusCreated)
		mark("people")
	})

	t.Run("AC-06/roles", func(t *testing.T) {
		b.expect(http.MethodPost, "/api/v1/role-assignments", map[string]any{"personId": nurseID, "unitId": medicine.ID,
			"role": map[string]string{"builtin": "approver"}}, http.StatusCreated)
		mark("roles")
		mark("rules")
	})

	t.Run("AC-08/settings: the trade cutoff, LINE and the default language", func(t *testing.T) {
		b.expect(http.MethodPut, "/api/v1/settings", map[string]any{"tradeCutoffHours": 12, "defaultLanguage": "en"}, http.StatusOK)
		b.expect(http.MethodPut, "/api/v1/settings/line", map[string]string{"loginChannelId": "1650000000",
			"loginChannelSecret": "0123456789abcdef0123456789abcdef", "messagingAccessToken": "journey-token-0123456789"}, http.StatusOK)
		mark("settings")
		_, raw := b.expect(http.MethodGet, "/api/v1/org", nil, http.StatusOK)
		if decodeAs[map[string]string](t, raw)["defaultLanguage"] != "en" {
			t.Errorf("org = %s, want the default language en", raw)
		}
	})

	t.Run("AC-07/every step is done, and any can be reopened", func(t *testing.T) {
		_, raw := b.expect(http.MethodGet, "/api/v1/setup", nil, http.StatusOK)
		for step, done := range decodeAs[setupState](t, raw).done() {
			if !done {
				t.Errorf("step %s is open after the walkthrough", step)
			}
		}
		_, raw = b.expect(http.MethodPut, "/api/v1/setup/steps/tree", map[string]bool{"done": false}, http.StatusOK)
		if decodeAs[setupState](t, raw).done()["tree"] {
			t.Errorf("tree after reopening: %s", raw)
		}
	})
}
```

- [ ] **Step 2: Update the READMEs**

Modify `src/server/README.md`:

```diff
diff --git a/src/server/README.md b/src/server/README.md
index 44e6e81..b7b9c5d 100644
--- a/src/server/README.md
+++ b/src/server/README.md
@@ -88,7 +88,7 @@ and refuses to start on a bad one:
 | `VEIN_BASE_DOMAIN` | `localhost` | The domain each organisation is a subdomain of, such as `vein.example`: a bare domain, with no port, scheme or path. Off `localhost`, the session cookie is `Secure`, so serve over HTTPS. |
 | `VEIN_WEB_DIR` | unset: no app | The app's static export, `../web/out` after `pnpm build` in `src/web`, read once when the server starts, so restart the server after a new build. Every path that `/api` and `GET /healthz` do not take is the app's: the page `<path>.html` or `<path>/index.html`, else the file the path names, else `404.html` with status 404. A path with a segment starting with `.`, other than `.well-known`, is always the 404 page. Each page is sent under a Content-Security-Policy that allows its own inline scripts by their hashes and nothing else inline. |
 | `VEIN_WEB_DEV_URL` | unset | Development only: the address of `pnpm dev` (`next dev`) on this machine, `localhost`, `127.0.0.1` or `[::1]`, such as `http://127.0.0.1:3000`. The server passes the app's paths to it with the host unchanged. Not with `VEIN_WEB_DIR`, and only with the base domain `localhost`. While it is set, `VEIN_ADDR` defaults to `127.0.0.1:8080` and must be a loopback address, since the dev server runs whatever code it is sent. |
-| `VEIN_LINE_CHANNEL_ID`, `VEIN_LINE_CHANNEL_SECRET` | unset: LINE linking answers 503 `line_unavailable` | The LINE Login channel people link LINE through. Set both or neither; register `https://<slug>.<base domain>/api/v1/line/callback` as its callback URL. |
+| `VEIN_LINE_CHANNEL_ID`, `VEIN_LINE_CHANNEL_SECRET` | unset: LINE linking answers 503 `line_unavailable` | The LINE Login channel people link LINE through at an organisation that has not connected its own LINE Official Account in Settings (`PUT /api/v1/settings/line`); once it has, linking uses the organisation's channel. Set both or neither; register `https://<slug>.<base domain>/api/v1/line/callback` as each channel's callback URL. |
 
 Create an organisation with its first Org Admin, who gets a one-time code
 to sign in with (valid 72 hours). Like serving, `create-org` connects as
@@ -111,6 +111,12 @@ echo '127.0.0.1 wattana.localhost' | sudo tee -a /etc/hosts
 
 For `curl`, name the host: `curl -H 'Host: wattana.localhost:8080' 127.0.0.1:8080/api/v1/org`.
 
+The Org Admin then sets the organisation up from admin home, `/admin`: the
+setup checklist (AC-07) leads through the unit tree, tracks and ranks,
+shift types, people (an `.xlsx` staff list, `POST /api/v1/people/import`),
+roles, the rules and the settings. Staff IDs match ignoring the case of A
+to Z, at sign-in and in an import (migration 0011).
+
 ### Without Docker
 
 Any PostgreSQL 16 or newer works if it has what `compose.yaml` and
@@ -219,13 +225,15 @@ With Docker, `docker compose down -v` resets everything.
 | `internal/db` | Connections (`Open`, and `OpenApp` and `OpenAppConfig`, which return the checked `AppPool`), `Migrate`, tenant scoping (`InOrg`), and the store helpers `CheckID`, `InSavepoint`, `ConstraintViolated` and `ErrNotFound` |
 | `internal/db/migrations` | Forward-only SQL migrations, applied in name order |
 | `internal/names` | Cleaning and checking the names every store takes |
-| `internal/org` | Organisations, the unit tree, trading boundaries |
+| `internal/org` | Organisations, the unit tree, trading boundaries, settings and the setup checklist |
 | `internal/track` | Profession tracks and rank ladders |
-| `internal/people` | Staff and unit memberships |
+| `internal/people` | Staff and unit memberships, and applying an import |
+| `internal/staffimport` | Reading an `.xlsx` staff list and matching its tracks, ranks and units |
+| `internal/shifttype` | Shift types and which one a roster code means at a unit |
 | `internal/auth` | Password and code hashing, credentials, sessions |
 | `internal/rbac` | The permission catalogue, built-in and custom roles, assignments |
 | `internal/audit` | The append-only audit log's writer |
-| `internal/line` | LINE Login and the people's LINE links |
+| `internal/line` | LINE Login, the people's LINE links and the organisation's LINE channels |
 | `internal/eligibility` | Who may book a shift (structural checks) |
 | `internal/testdb` | Test helpers: pools on the migrated test database, and error assertions |
 | `compose.yaml`, `dev/initdb` | Local PostgreSQL: the Docker service and the role script |
```

Modify `src/web/README.md`:

```diff
diff --git a/src/web/README.md b/src/web/README.md
index f6de4c2..44a52c5 100644
--- a/src/web/README.md
+++ b/src/web/README.md
@@ -45,15 +45,15 @@ A test that proves an acceptance criterion names it in its `describe` or `it` ti
 
 ## Layout
 
-| Path             | Holds                                                                                                                                                                                                       |
-| ---------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
-| `app`            | The routes: one `page.tsx` per path, which only renders a screen; the root layout; the 404 page. Pages in `(member)` need a signed-in person with a password. No dynamic segments: a static export has none |
-| `src/screens`    | One Client Component per screen, with its tests                                                                                                                                                             |
-| `src/components` | The providers, the frame, the session gate and shared pieces                                                                                                                                                |
-| `src/api`        | The typed client (`client.ts`), its generated types (`schema.ts`), and the TanStack Query hooks (`queries.ts`)                                                                                              |
-| `src/i18n`       | i18next setup and the texts, `th.json` (default) and `en.json`                                                                                                                                              |
-| `src/browser.ts` | What the app asks of the browser itself, such as leaving for LINE's consent screen, behind one object tests can watch                                                                                       |
-| `src/test`       | Test setup, the `fetch` mock, the stand-in for `next/navigation`, session fixtures, and the render helper                                                                                                   |
-| `scripts`        | `api-types.mjs`, which `gen:api` and `check:api` run; `check-export.mjs`, which `build` runs                                                                                                                |
+| Path             | Holds                                                                                                                                                                                                                                                     |
+| ---------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
+| `app`            | The routes: one `page.tsx` per path, which only renders a screen; the root layout; the 404 page. Pages in `(member)` need a signed-in person with a password; the setup screens are under `(member)/admin`. No dynamic segments: a static export has none |
+| `src/screens`    | One Client Component per screen, with its tests                                                                                                                                                                                                           |
+| `src/components` | The providers, the frame, the session gate and shared pieces                                                                                                                                                                                              |
+| `src/api`        | The typed client (`client.ts`), its generated types (`schema.ts`), and the TanStack Query hooks (`queries.ts`; the setup screens' in `admin.ts`)                                                                                                          |
+| `src/i18n`       | i18next setup and the texts, `th.json` (default) and `en.json`                                                                                                                                                                                            |
+| `src/browser.ts` | What the app asks of the browser itself, such as leaving for LINE's consent screen, behind one object tests can watch                                                                                                                                     |
+| `src/test`       | Test setup, the `fetch` mock, the stand-in for `next/navigation`, session fixtures, and the render helper                                                                                                                                                 |
+| `scripts`        | `api-types.mjs`, which `gen:api` and `check:api` run; `check-export.mjs`, which `build` runs                                                                                                                                                              |
 
 Never add a `src/pages` folder: beside `app`, Next reads it as the Pages Router and `next build` fails.
```

- [ ] **Step 3: Run every check**

Run in `src/server`:

```sh
gofmt -l . && go vet ./...
go test -count=1 -run TestAC07AnOrgAdminCompletesTheSetupChecklist -v ./cmd/vein-api/
go test -race -count=1 ./...
```

Expected: `gofmt` prints nothing and every command exits 0.

- [ ] **Step 4: Commit**

From the repository root:

```sh
git add src/server/cmd/vein-api/setup_journey_test.go \
  src/server/README.md \
  src/web/README.md
git commit -m "<ticket> test: an Org Admin completes the setup checklist end to end; docs"
```

---

## Spec coverage

Tests named with each AC id are what `.claude/scripts/ac_coverage.py`
counts: the Go tests through `--run`, the Vitest tests through
`--results src/web/test-results/vitest.json`.

| AC | Covered here | Tests named with it | Remaining |
|---|---|---|---|
| AC-01 Unit tree | Add, rename and move units at any depth under the root, over the API and in the browser (Tasks 2, 10) | `TestAC01*`, Vitest `AC-01 unit tree`, journey `AC-01/AC-02/…` | None |
| AC-02 Trading boundary | Mark and unmark boundaries; the root always one (Tasks 2, 10). Eligibility's use of the nearest boundary is Plan 1's (`TestAC22*`) | `TestAC02*`, Vitest `AC-02 trading boundary` | None |
| AC-03 Tracks and ranks | Tracks with ordered ranks (Tasks 2, 10); one track and rank per person is Plan 1's schema, and the import checks a rank is the track's (Task 4) | `TestAC03*`, Vitest `AC-03 …` | Renaming tracks and ranks (not in M1's ACs) |
| AC-04 Shift types | Code, label, start, length, colour, track, optional unit; crossing midnight; `Match` for the roster import (Tasks 3, 10) | `TestAC04*`, Vitest `AC-04 shift types` | The roster import that calls `Match` (Plan 4) |
| AC-05 People | Import with create or update and one home membership; secondary units; invites; deactivation (Tasks 1, 4, 5, 6, 11) | `TestAC05*`, Vitest `AC-05 people`, journey `AC-05/…` | None |
| AC-06 Roles | Assign built-in and custom roles at a unit and its subtree, create custom roles, in the browser; every new route checked at its scope (Tasks 2, 3, 5, 6, 12) | `TestAC06*`, Vitest `AC-06 roles` | None |
| AC-07 Setup checklist | Admin home lists the seven steps in order with their state; each can be marked and reopened; the rules step shows AC-44's defaults (Tasks 8, 9, 13, 14) | `TestAC07*`, Vitest `AC-07 …`, `TestAC07AnOrgAdminCompletesTheSetupChecklist` | Editing rules (Plan 7) |
| AC-08 Settings | Trade cutoff (24 h by default), the LINE Official Account, default language (Thai) that the app starts in (Tasks 7, 9, 13) | `TestAC08*`, Vitest `AC-08 …` | Using the cutoff (Plans 7–8) and the Messaging token (Plan 9) |

Also proved along the way, owned by other plans: AC-09 sign-in ignoring
the case of the staff ID (Task 1), AC-50 events for every setup change
(Tasks 2–8; the viewer is Plan 9's), AC-58 for every new table and route
(Tasks 2–8).

## Not in this plan

- **Plan 4:** the roster import that maps codes to shift types.
- **Plan 6:** encrypting the LINE secret and token at rest, with the
  hosting's key management, if Open question 2 asks for it.
- **Plan 7:** editing rules; the rules step stays read-only until then.
- **Plan 9:** pushing with the Messaging token; the audit viewer.
- **Left out, not needed by an AC:** bulk printable invites (one code per
  person, shown once); deleting shift types, units or tracks; renaming
  tracks and ranks; an import preview; shadcn/ui and nuqs.
