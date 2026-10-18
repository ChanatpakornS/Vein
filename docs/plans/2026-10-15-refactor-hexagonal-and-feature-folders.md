# Vein Refactor — Hexagonal Backend and Feature-Folder Frontend Plan

> **For agentic workers:** implement this plan through the delivery workflow in `.claude/skills/implement/SKILL.md` (the `implement` skill in Claude Code). Each task below becomes one `VEIN-NNN` ticket in `docs/ticket/`, in order, after VEIN-113; the orchestrator assigns the ids. Steps use checkbox (`- [ ]`) syntax for tracking.

**Scope:** a structure refactor of `src/server` and `src/web` with no change
in behaviour. It sits **outside the M1 story's ACs**: no AC changes status,
and the M1 story review in
[`docs/stories/2026-10-03-vein-m1-design-review.md`](../stories/2026-10-03-vein-m1-design-review.md)
stays valid.

**Goal:** the same Vein, laid out so that a change to one business rule
or one screen touches one place. After this plan:
- every Go business package is split into a **core** package (models,
  validation, rules, one use-case service, and the port interfaces it
  needs, with no pgx, net/http or excelize) and the **adapters** that
  implement or drive it: `adapter/postgres/<context>` (all SQL),
  `adapter/httpapi` (the JSON API), `adapter/line` and `adapter/excel`;
- database plumbing (`db`, `testdb`) sits in `platform`, and
  `cmd/vein-api` wires adapters into services by constructor injection;
- a Go architecture test fails on any import that breaks those layers;
- the web app is laid out in feature folders under `src/web/src/features`,
  with shared building blocks in `src/components/ui` and shared plumbing in
  `src/lib`; an ESLint rule fails on a feature importing another feature;
- every test keeps its name, so `ac_coverage.py` counts the same tests
  for every AC, and every check stays green after every ticket.

**Architecture (summary; Part A and Part B give the detail):**
- **One transaction per request stays, owned by the driving adapter.**
  `core/tenant` defines `Tx` (an opaque handle on one organisation's
  transaction) and `UnitOfWork` (opens one). `adapter/postgres`
  implements `UnitOfWork` over `db.InOrg` and is the only code that can
  turn a `tenant.Tx` back into a `pgx.Tx`. The HTTP adapter and the
  `create-org` command open one unit of work and pass its `Tx` to every
  service they call; services never open one themselves, except the few
  that own their transactions today (`org.Create`, the sweep, the
  notifier, the anonymiser).
- **Savepoints, constraint mapping and `CheckID` stay where the SQL is:**
  in the postgres repositories. Core sees only sentinel errors.
- **Cross-context calls go through narrow ports the calling context
  defines**, satisfied structurally by the other context's service. Core
  packages may import other core packages for their value types only
  where the current import graph already does, so the graph stays acyclic.
- **The web app** keeps its routes, texts and behaviour; files move, the
  API modules are split by declaration so that each feature owns its
  hooks, and what several features read moves to `src/lib/api`.

**Tech stack:** as Plan 9: Go 1.25, pgx v5, PostgreSQL 16 or newer;
Next.js 16 static export, React 19, TanStack Query, react-i18next, Vitest,
Playwright. No package is added or removed.

**Read first:**
- The product owner's request for this refactor (the two decisions:
  strict ports and adapters in their simpler form, and feature folders).
- `src/server/README.md`: tenancy rules 1–11 (rule 10 on refusals and
  savepoints) and API rules 1–7, which this plan keeps word for word.
- `src/web/README.md` and the four skills `AGENTS.md` maps (`go-standards`,
  `sql-standards`, `typescript-standards`, `frontend-design`).
- The roadmap, [`2026-10-03-vein-m1-roadmap.md`](2026-10-03-vein-m1-roadmap.md):
  its nine plans are done; this plan is not one of them.

**Conventions:**
- Run Go commands in `src/server` and web commands in `src/web`. Database
  tests need PostgreSQL on `127.0.0.1:55432`, as `src/server/README.md` says.
- A file moves with `git mv`, so history follows it. A moved test keeps its
  name; no test is renamed, merged, split or deleted. A new test carries no
  AC id.
- Code that moves keeps its doc comments, error texts and statement order.
- Each task is one ticket and ends in one commit, and every check passes
  after it (Part C).

**Branch:** the branch the session assigns. Never commit to `main`.

**Verification:** Parts A and B and Tasks 1 to 5 were run in a throwaway
clone of `d286317` with PostgreSQL 16 on `127.0.0.1:55432`, Go 1.25.14 and
Node 22.22.0; "Proof of no change" lists what passed. Tasks 6 to 18 follow
Task 5's verified recipe and are marked unverified.

## Status

On 2026-10-18 the [slim refactor story](../stories/2026-10-18-slim-refactor.md)
kept part of this plan and dropped the rest; its
[plan](2026-10-18-improvements-plan-5-slim-refactor.md) carries the kept
tickets on. The layout as it stands is the one `src/server/README.md`'s
Layout table gives, which `internal/architecture` holds to the code (AC-83).
The sections below are the design approved on 2026-10-15; only the parts
the table keeps were built, in the form Plan 5 gives.

| Ticket | Title | Status | Reason |
|---|---|---|---|
| VEIN-114 | Move the web app into feature folders | done | — |
| VEIN-115 | Enforce the feature boundaries | kept | finished under this plan |
| VEIN-116 | Add the platform layer, the unit of work and the architecture test | kept | Plan 5, Task 1 |
| VEIN-117 | Move names and datefmt to core | dropped | small, pure and stable; core imports them where they are |
| VEIN-118 | Split org and move eligibility to core | dropped | org rarely changes and trading reaches it through ports; eligibility is already pure |
| VEIN-119 | Split track and shift types | dropped | small and stable; trading reaches them through ports |
| VEIN-120 | Split people | dropped | stable; trading reaches it through a port |
| VEIN-121 | Split RBAC | dropped | stable; trading reaches it through a port |
| VEIN-122 | Split audit and notices | dropped | stable; trading reaches them through ports |
| VEIN-123 | Split rosters | dropped | stable since M1; trading reaches it through a port |
| VEIN-124 | Split the rule engine | dropped | trading uses its checker through a port; its rules already live in one place |
| VEIN-125 | Split sign-in and LINE | dropped | stable; the one piece the HTTP adapter needs, `line.ReadChannel`, lands in Plan 5, Task 3 |
| VEIN-126 | Split trading | kept | Plan 5, Tasks 2 and 4 |
| VEIN-127 | Split the notifier and PDPA | dropped | stable; the notifier reaches trading through two entry points of its adapter |
| VEIN-128 | Split the spreadsheets into core and adapter/excel | dropped | stable; the HTTP adapter imports them where they are |
| VEIN-129 | Move the HTTP adapter onto the services | kept | Plan 5, Task 3 |
| VEIN-130 | Make cmd/vein-api the composition root and close the legacy list | dropped | what the kept parts need of it lands in Plan 5, Tasks 3 and 4; no list is left to close |
| VEIN-131 | Update the docs | kept | Plan 5, Task 5 |

## Decisions

The recommended answers to the open questions, which the design assumes; the design gate confirms or changes them.

| # | Question | Decision | Why |
|---|---|---|---|
| D1 | Who opens the transaction? | **The driving adapter** (`adapter/httpapi`, the `create-org` command), through `tenant.UnitOfWork`, once per request, passing the `tenant.Tx` to every service it calls. A service method that takes a `tenant.Tx` never opens a unit of work; the architecture test checks it. | One transaction per request, as today; the handler still decides access mid-request (`authorize`) and keeps a refusal's writes (`keepOnError`). |
| D2 | Where do savepoints, `CheckID` and constraint mapping live? | **In the postgres repositories**, unchanged. `CheckID` and `ErrNotFound` move to `core/tenant`, and `db` keeps them as aliases, so `errors.Is` matches either. | Rules 8 to 10 are about SQL; core sees only sentinels. |
| D3 | How does a context call another? | **Through narrow ports it defines itself**, satisfied by the other context's service in `internal/wiring`. A core package imports another core package only for its value types, along today's import graph. | Accept interfaces, define them at the consumer; the graph stays the acyclic one it is. |
| D4 | One service per context? | **Yes: `<context>.Service`, built by `NewService(Deps)`**, whose methods keep the old functions' names and parameters, with `tenant.Tx` for `pgx.Tx`. Pure functions stay free functions. | Least churn at call sites; error texts and wrapping stay where they are. |
| D5 | Where is the object graph built? | **`internal/wiring.New(pool)`**, returning `*app.Services` (`core/app`, a plain struct of the services). `cmd/vein-api` calls it once and injects the result; tests call it too. Only `cmd/vein-api`, tests and test-support packages may import `wiring`. | Tests run the same graph as production, without a container. |
| D6 | How do tickets stay green while half the packages are moved? | **`db.InOrg` hands its callback a `*db.Tx`**, which is both a `pgx.Tx` and a `tenant.Tx`, so a transaction from old code can be passed to a new service. **Each moved context gets `adapter/postgres/<ctx>/<ctx>test`**, which keeps the old free functions (same names, `pgx.Tx`) over the wired service: tests keep using them for good, and packages not yet moved use them until their own ticket. | No ticket rewrites code it does not move; the compiler finds every call to change. |
| D7 | Are the spreadsheet packages inbound adapters or parts of a use case? | **Both halves exist, and they are split:** reading and writing `.xlsx` is a driven adapter (`adapter/excel`) behind core ports; matching staff IDs, codes, tracks and units is core (`core/staffimport`, `core/rosterimport`, `core/rosterexport`, `core/spreadsheet`). | The HTTP adapter may not import the excel adapter; the matching is what AC-05 and AC-13 test. |
| D8 | What is the HTTP adapter's directory? | **`adapter/httpapi`, package `httpapi`** (open question 1). | Package `http` would shadow `net/http` in every file; `go-standards` wants the package name to match its directory. |
| D9 | Frontend path alias? | **`@/` for `src/web/src/`**, used for every import that leaves its own folder. | Lets the boundary rule match strings, with no new package. |


## Part A — Backend design

### A1. Transaction and tenancy: the unit of work

Today a request runs in `db.InOrg`, which sets `app.org_id` for one
transaction and hands every store function its `pgx.Tx`; row-level security
does the rest. The design keeps that one transaction and moves only who may
see its type.

**`core/tenant`** (new, pure; verified):

```go
// Package tenant is what core code knows of tenancy (AC-58): an
// organisation's transaction, the unit of work that opens one, and the error
// for a row that is missing or another organisation's. Row-level security,
// savepoints and SQL errors stay in the PostgreSQL adapter.
package tenant

// ErrNotFound reports a row that does not exist or belongs to another
// organisation: the two read exactly alike (rule 9).
var ErrNotFound = errors.New("not found")

// Tx is one organisation's open transaction, as a UnitOfWork opened it. Core
// code passes it to the ports it calls and never looks inside it; only the
// adapter that opened it can use it. It must not be kept once the function
// it was given to returns.
type Tx interface {
	// OrgID is the organisation the transaction is scoped to, or "" for a
	// transaction no organisation scopes.
	OrgID() string
}

// UnitOfWork opens transactions scoped to one organisation.
type UnitOfWork interface {
	// InOrg runs fn in one new transaction scoped to orgID. If fn returns an
	// error, the transaction is rolled back and that error is returned
	// unchanged; otherwise it is committed. A refusal the database makes only
	// at commit, such as a deferred constraint trigger's, is returned wrapped:
	// it is no package's error, so a caller logs it and never shows it.
	InOrg(ctx context.Context, orgID string, fn func(tx Tx) error) error
}

// CheckID and ValidID move here from db/ids.go unchanged (ids.go).
```

**`platform/db`** keeps `InOrg`, `AppPool`, `InSavepoint`, `ConstraintViolated`
and the release check unchanged, and gains `tx.go` (verified):

```go
// Tx is a transaction InOrg opened: its pgx.Tx, with the organisation it is
// scoped to. It is a pgx.Tx for the stores and a tenant.Tx for the core
// services, so one request's transaction reaches both. A savepoint begun on
// it is a *Tx of the same organisation.
type Tx struct {
	pgx.Tx
	orgID string
}

func (t *Tx) OrgID() string { return t.orgID }

// Begin starts a savepoint of t and returns it as a *Tx of the same
// organisation.
func (t *Tx) Begin(ctx context.Context) (pgx.Tx, error) {
	sp, err := t.Tx.Begin(ctx)
	if err != nil {
		return nil, err
	}
	return &Tx{Tx: sp, orgID: t.orgID}, nil
}

// Scope returns tx as a *Tx: tx itself when InOrg opened it, or one of its
// savepoints; otherwise tx with no organisation.
func Scope(tx pgx.Tx) *Tx
```

`InOrg`'s signature does not change: it passes `&Tx{Tx: tx, orgID: orgID}`
to `fn` as its `pgx.Tx`, so the 606 existing callers and 872 callback
literals compile as they are. `db.ErrNotFound` becomes
`var ErrNotFound = tenant.ErrNotFound` and `db.CheckID` calls
`tenant.CheckID`, so `errors.Is` matches either name.

**`adapter/postgres`** (the shared root of the PostgreSQL adapter; verified):

```go
// UnitOfWork opens organisation transactions on the application role's pool
// with db.InOrg. Its zero value has no pool and must not be used.
type UnitOfWork struct {
	Pool *db.AppPool
}

// InOrg runs fn in one transaction db.InOrg scopes to orgID, and returns what
// db.InOrg returns: fn's error unchanged, or a failure to begin, scope or
// commit wrapped, a deferred trigger's refusal at commit among them, which
// db.ConstraintViolated still matches.
func (u UnitOfWork) InOrg(ctx context.Context, orgID string, fn func(tenant.Tx) error) error {
	return db.InOrg(ctx, u.Pool, orgID, func(tx pgx.Tx) error { return fn(db.Scope(tx)) })
}

// PGX returns the pgx.Tx behind tx, which a UnitOfWork, db.InOrg or db.Scope
// gave. Any other tenant.Tx, such as a core test's fake reaching a real
// store, is a wiring bug, and PGX panics.
func PGX(tx tenant.Tx) pgx.Tx
```

**Constructors.** Each context has one service and plain interfaces next to
it (D4):

```go
// core/org/service.go
type Store interface { /* one method per SQL step, see A2 */ }
type Directory interface {
	NewID(ctx context.Context) (string, error)
	IDBySlug(ctx context.Context, slug string) (string, error)
}
type Deps struct {
	Store     Store
	Directory Directory
	UoW       tenant.UnitOfWork // for Create and CreateOrg, which own their transaction
}
func NewService(d Deps) *Service // panics on a missing dependency: a wiring bug

// internal/wiring/wiring.go
func New(pool *db.AppPool) *app.Services {
	uow := postgres.UnitOfWork{Pool: pool}
	return &app.Services{
		UoW: uow,
		Org: org.NewService(org.Deps{Store: orgpg.Store{}, Directory: orgpg.Directory{Pool: pool}, UoW: uow}),
		// one line per context, in ticket order
	}
}
```

**How a handler calls a service** (end state, Task 16):

```go
// adapter/httpapi/api.go, serve: one transaction per request, as today
err = s.App.UoW.InOrg(ctx, orgID, func(tx tenant.Tx) error {
	c.tx = tx
	st, b, err := c.run()
	if err != nil && !c.keepOnError {
		return err // rolled back; s.fail maps or logs it after
	}
	status, body, refusal = st, b, err // a refusal whose writes are kept
	return nil
})
// … cookies, then the response, only after the commit, as today

// adapter/httpapi/structure.go, createUnit
if err := c.lockTree(); err != nil {   // c.srv.App.Org.LockOrg(c.ctx, c.tx)
	return 0, nil, err
}
if err := c.authorize(in.ParentID); err != nil {
	return 0, nil, err
}
u, err := c.srv.App.Org.AddUnit(c.ctx, c.tx, in.ParentID, in.Name)
if err != nil {
	return 0, nil, err
}
if err := c.record(audit.Event{Action: "unit.created", …}); err != nil { // App.Audit.Record(c.ctx, c.tx, …)
	return 0, nil, err
}
```

**The guarantees, one by one:**

| Guarantee | How it is kept | Proof |
|---|---|---|
| One transaction per request | The HTTP adapter opens the unit of work once in `serve` and passes its `tenant.Tx` to every service; a core function given a `tenant.Tx` never calls `InOrg` (architecture test, A5). | `TestTheLayersHold`; every `httpapi` test that counts statements or transactions passes unchanged. |
| Refused writes inside savepoints | `db.InSavepoint` stays inside the repository methods, around the same statements; `LockOrg` still writes outside one. | The savepoint tests (`TestRefusalsLeaveTheTransactionUsable`, …) pass unchanged. |
| `ErrNotFound` for another organisation's rows | Row-level security still decides; repositories return `tenant.ErrNotFound`, which is `db.ErrNotFound`; `tenant.CheckID` refuses malformed IDs before any query. | The `TestAC58…` tests, whose count per AC is unchanged. |
| Errors mapped to package sentinels; unmapped ones logged, never shown | The mappers (`unitWriteError`, …) move to the adapter whole and return core's sentinels; `httpapi`'s `errors.go` and `fail` are unchanged. | `TestWriteErrorMapsConstraintsToTheirErrors` and its kin move with the mappers. |
| Deferred-trigger refusals at commit | `postgres.UnitOfWork.InOrg` returns `db.InOrg`'s commit error as it is; `db.ConstraintViolated` still matches it; no service sees it. | `TestAC05TheHomeCheckRunsAtCommitOrWhenConstraintsAreSetImmediate` and kin. |
| `CreateOrg`'s own transaction | `org.Service.Create`/`CreateOrg` take no `tenant.Tx`: they get an ID from `Directory.NewID` and open their own unit of work. | `TestAC58…` creation tests and `create-org`'s tests. |
| The cross-organisation `org_by_slug` read | `org.Directory.IDBySlug`, on the pool, outside any transaction; core checks the slug's form first. | `TestAC58TheHostNamesTheOrganisation` and the slug tests. |
| `audit.Record` in the same transaction | Services and handlers pass the same `tenant.Tx` to `audit.Service.Record`. | `TestAC50EventCommitsAndRollsBackWithItsChange`. |

**The sweep, the notifier and the anonymiser** keep their shape: each
service takes a `Directory`-like port for its reviewed definer
(`orgs_with_due_listings`, `orgs_with_notice_work`, `orgs_with_lapsed_people`),
read on the pool, and a `tenant.UnitOfWork` for each organisation's
transaction. The notifier's push still claims in one short transaction,
pushes through the `line.Messenger` port outside any, and records each
result in its own.

### A2. Worked examples

Both examples were run in the throwaway clone. The `org` one is the real
Task 5 code (verified: the whole Go suite passes with `org` split, with the
same tests and per-AC counts as the baseline). The `trade` one was compiled
and its fake-based tests run in a scratch package, with today's `roster`,
`shifttype`, `track` and `audit` packages standing in for their core
successors; in Task 13 only those import paths differ.

#### Small context: `org.MoveUnit`, end to end

**Before** (`internal/org/units.go`, one function, lock, tree check and SQL):

```go
func MoveUnit(ctx context.Context, tx pgx.Tx, id, newParentID string) error {
	if err := db.CheckID(id); err != nil {
		return fmt.Errorf("move unit: %w", err)
	}
	if err := db.CheckID(newParentID); err != nil {
		return fmt.Errorf("move unit: new parent: %w", err)
	}
	// The tree holds IDs as PostgreSQL writes them, in lower case.
	id, newParentID = strings.ToLower(id), strings.ToLower(newParentID)

	// Two moves each checked against a tree without the other could together
	// form a cycle, so the check needs the lock.
	if err := LockOrg(ctx, tx); errors.Is(err, db.ErrNotFound) {
		return fmt.Errorf("move unit %q: %w", id, err)
	} else if err != nil {
		return fmt.Errorf("move unit: %w", err)
	}
	tree, err := LoadTree(ctx, tx)
	if err != nil {
		return fmt.Errorf("move unit: %w", err)
	}
	// The tree holds only this organisation's units, so another
	// organisation's unit is unknown to it, as is one that exists nowhere.
	if err := tree.CheckMove(id, newParentID); errors.Is(err, ErrUnknownUnit) {
		return fmt.Errorf("move unit: %w: %w", db.ErrNotFound, err)
	} else if err != nil {
		return fmt.Errorf("move unit: %w", err)
	}
	if err := execUnitWrite(ctx, tx, "UPDATE units SET parent_id = $2 WHERE id = $1", id, newParentID); err != nil {
		return fmt.Errorf("move unit %q: %w", id, err)
	}
	return nil
}

// execUnitWrite runs one statement that writes units in a savepoint of tx (see
// db.InSavepoint). It returns db.ErrNotFound itself if the statement wrote no
// row, as when the unit it names is not one of the organisation's, and the
// error unitWriteError makes of a failure.
func execUnitWrite(ctx context.Context, tx pgx.Tx, sql string, args ...any) error {
	return db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		tag, err := sp.Exec(ctx, sql, args...)
		if err != nil {
			return unitWriteError(err)
		}
		if tag.RowsAffected() == 0 {
			return db.ErrNotFound
		}
		return nil
	})
}
```

**After, core** (`core/org/units.go`): the same checks, in the same order,
with the same error texts; each SQL step is a `Store` call.

```go
func (s *Service) MoveUnit(ctx context.Context, tx tenant.Tx, id, newParentID string) error {
	if err := tenant.CheckID(id); err != nil {
		return fmt.Errorf("move unit: %w", err)
	}
	if err := tenant.CheckID(newParentID); err != nil {
		return fmt.Errorf("move unit: new parent: %w", err)
	}
	// The tree holds IDs as PostgreSQL writes them, in lower case.
	id, newParentID = strings.ToLower(id), strings.ToLower(newParentID)

	// Two moves each checked against a tree without the other could together
	// form a cycle, so the check needs the lock.
	if err := s.LockOrg(ctx, tx); errors.Is(err, tenant.ErrNotFound) {
		return fmt.Errorf("move unit %q: %w", id, err)
	} else if err != nil {
		return fmt.Errorf("move unit: %w", err)
	}
	tree, err := s.LoadTree(ctx, tx)
	if err != nil {
		return fmt.Errorf("move unit: %w", err)
	}
	// The tree holds only this organisation's units, so another
	// organisation's unit is unknown to it, as is one that exists nowhere.
	if err := tree.CheckMove(id, newParentID); errors.Is(err, ErrUnknownUnit) {
		return fmt.Errorf("move unit: %w: %w", tenant.ErrNotFound, err)
	} else if err != nil {
		return fmt.Errorf("move unit: %w", err)
	}
	if err := s.store.MoveUnit(ctx, tx, id, newParentID); err != nil {
		return fmt.Errorf("move unit %q: %w", id, err)
	}
	return nil
}

func (s *Service) LockOrg(ctx context.Context, tx tenant.Tx) error {
	return s.store.LockOrg(ctx, tx)
}

func (s *Service) LoadTree(ctx context.Context, tx tenant.Tx) (*Tree, error) {
	units, err := s.store.Units(ctx, tx)
	if err != nil {
		return nil, fmt.Errorf("load tree: %w", err)
	}
	if len(units) == 0 {
		return nil, fmt.Errorf("load tree: no units: %w", tenant.ErrNotFound)
	}
	tree, err := NewTree(units)
	if err != nil {
		return nil, fmt.Errorf("load tree: %w", err)
	}
	return tree, nil
}
```

**After, adapter** (`adapter/postgres/org/store.go`): today's SQL,
savepoints and constraint mapping, unchanged but for `postgres.PGX(tx)`.
A repository method returns what the old SQL block produced, with the
context only it knows (such as `parent unit %q:`); the service adds the use
case's prefix (`move unit %q:`), so every error text is today's.

```go
// LockOrg writes the row of the organisation tx is scoped to, unchanged, so
// that the row stays locked until tx ends. A write, not SELECT ... FOR
// UPDATE: under repeatable read and serializable, a row lock lets through a
// transaction whose snapshot predates an edit committed since, while writing
// a row that another transaction wrote since the snapshot fails with a
// serialization error. It writes outside any savepoint, so that a refused
// write, which rolls back only its savepoint, does not release the lock
// (rule 10's one exception).
func (Store) LockOrg(ctx context.Context, tx tenant.Tx) error {
	tag, err := postgres.PGX(tx).Exec(ctx, "UPDATE orgs SET id = id WHERE id = current_org_id()")
	if err != nil {
		return fmt.Errorf("lock organisation: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return tenant.ErrNotFound
	}
	return nil
}

// Units reads every unit tx sees.
func (Store) Units(ctx context.Context, tx tenant.Tx) ([]org.Unit, error) {
	rows, err := postgres.PGX(tx).Query(ctx, "SELECT "+unitColumns+" FROM units ORDER BY id")
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (org.Unit, error) { return scanUnit(row) })
}

// MoveUnit writes unit id's parent.
func (Store) MoveUnit(ctx context.Context, tx tenant.Tx, id, parentID string) error {
	return execUnitWrite(ctx, tx, "UPDATE units SET parent_id = $2 WHERE id = $1", id, parentID)
}
```

**Caller, HTTP** (`internal/httpapi/structure.go`): from Task 5 to Task 15
the HTTP adapter is still in `legacy` and calls the facade, like any
package not yet moved: `orgtest.MoveUnit(c.ctx, c.tx, id, parent)`, with
the `pgx.Tx` its `db.InOrg` gave. Task 16 moves it and makes the call
`c.srv.App.Org.MoveUnit(c.ctx, c.tx, id, parent)`, `c.tx` being the unit of
work's `tenant.Tx` (A1).

**Caller, a package not yet moved, and every test**
(`adapter/postgres/org/orgtest`):

```go
// MoveUnit is org.Service.MoveUnit in tx.
func MoveUnit(ctx context.Context, tx pgx.Tx, id, newParentID string) error {
	return svc.MoveUnit(ctx, db.Scope(tx), id, newParentID)
}
```

`trade` calls `orgtest.LockOrg(ctx, tx)` until Task 13, and the moved
`org` tests call `orgtest.MoveUnit(ctx, tx, …)` for good, with their
`pgx.Tx` and their names unchanged.

#### Large context: `trade.PostVacancy`, end to end

**Before** (`internal/trade/vacancy.go`): a free function taking `pgx.Tx`
that calls nine functions of five other packages and one of its own:

| Today | After |
|---|---|
| `db.CheckID(posterID)` | `tenant.CheckID(posterID)` |
| `org.LockOrg`, `org.LoadTree`, `org.Get` | `s.orgs.LockOrg`, `s.orgs.LoadTree`, `s.orgs.Get` (port `Orgs`) |
| `shifttype.Get` | `s.shiftTypes.Get` (port `ShiftTypes`) |
| `track.List` (in `lowestRank`) | `s.tracks.List` (port `Tracks`) |
| `roster.Find`, `roster.AddVacancy`, `roster.Touch` | `s.rosters.…` (port `Rosters`) |
| `org.GetSettings` (in `beforeCutoff`) | `s.orgs.GetSettings` |
| `insertListing` (own SQL) | `s.store.InsertListing` (port `Store`, in `adapter/postgres/trade`) |
| `audit.Record` (in `record`) | `s.audit.Record` (port `Auditor`) |
| `roster.Location`, `roster.Times`, `tree.Unit`, `tree.Contains` | unchanged: pure core functions |

**After, ports** (`core/trade/ports.go`; each is satisfied structurally by
the other context's service in `internal/wiring`, which trade never names):

```go
// Store is trade's own data: listings, requests and their views
// (adapter/postgres/trade). PostVacancy needs one method of it.
type Store interface {
	// InsertListing writes an open listing of shift shiftID in a savepoint;
	// a second active listing of the shift is ErrAlreadyListed.
	InsertListing(ctx context.Context, tx tenant.Tx, shiftID string, kind Kind, by string, onTop int, reason string) (Listing, error)
}

// Orgs is what trade needs of the organisation: core/org's Service has it.
type Orgs interface {
	LockOrg(ctx context.Context, tx tenant.Tx) error
	LoadTree(ctx context.Context, tx tenant.Tx) (*org.Tree, error)
	Get(ctx context.Context, tx tenant.Tx) (org.Org, error)
	GetSettings(ctx context.Context, tx tenant.Tx) (org.Settings, error)
}

// Rosters is what trade needs of rosters and shifts: core/roster's Service
// has it.
type Rosters interface {
	Find(ctx context.Context, tx tenant.Tx, unitID string, m roster.Month) (roster.Roster, error)
	AddVacancy(ctx context.Context, tx tenant.Tx, r roster.Roster, s roster.NewShift) (roster.Shift, error)
	Touch(ctx context.Context, tx tenant.Tx, id string, revision int) (roster.Roster, error)
}

// ShiftTypes reads shift types: core/shifttype's Service.
type ShiftTypes interface {
	Get(ctx context.Context, tx tenant.Tx, id string) (shifttype.Type, error)
}

// Tracks reads tracks and ranks: core/track's Service.
type Tracks interface {
	List(ctx context.Context, tx tenant.Tx) ([]track.Track, error)
}

// Auditor records an event in the caller's transaction: core/audit's
// Service.
type Auditor interface {
	Record(ctx context.Context, tx tenant.Tx, actor audit.Actor, ev audit.Event) error
}
```

**After, core** (`core/trade/vacancy.go`):

```go
// PostVacancy adds vacancy v to its unit's published roster for poster
// posterID at now and lists it (AC-32). Its checks, their order and its
// errors are today's; each store call of today's code is a port call.
func (s *Service) PostVacancy(ctx context.Context, tx tenant.Tx, posterID string, v Vacancy, now time.Time) (Listing, roster.Shift, error) {
	if err := tenant.CheckID(posterID); err != nil {
		return Listing{}, roster.Shift{}, fmt.Errorf("poster: %w", err)
	}
	d, err := time.Parse(time.DateOnly, v.Date)
	if err != nil {
		return Listing{}, roster.Shift{}, roster.ErrInvalidDate
	}
	if err := s.orgs.LockOrg(ctx, tx); err != nil {
		return Listing{}, roster.Shift{}, err
	}
	tree, err := s.orgs.LoadTree(ctx, tx)
	if err != nil {
		return Listing{}, roster.Shift{}, err
	}
	if _, ok := tree.Unit(strings.ToLower(v.UnitID)); !ok {
		return Listing{}, roster.Shift{}, fmt.Errorf("unit %q: %w", v.UnitID, tenant.ErrNotFound)
	}
	st, err := s.shiftTypes.Get(ctx, tx, v.TypeID)
	if err != nil {
		return Listing{}, roster.Shift{}, err
	}
	if st.UnitID != "" {
		inside, err := tree.Contains(st.UnitID, strings.ToLower(v.UnitID))
		if err != nil {
			return Listing{}, roster.Shift{}, err
		}
		if !inside {
			return Listing{}, roster.Shift{}, ErrTypeElsewhere
		}
	}
	rank := v.MinRankID
	if rank == "" {
		if rank, err = s.lowestRank(ctx, tx, st.TrackID); err != nil {
			return Listing{}, roster.Shift{}, err
		}
	}
	r, err := s.rosters.Find(ctx, tx, v.UnitID, roster.Month{Year: d.Year(), Month: d.Month()})
	if errors.Is(err, roster.ErrNoRoster) {
		return Listing{}, roster.Shift{}, ErrNotPublished
	} else if err != nil {
		return Listing{}, roster.Shift{}, err
	}
	if r.Status != roster.StatusPublished {
		return Listing{}, roster.Shift{}, ErrNotPublished
	}
	o, err := s.orgs.Get(ctx, tx)
	if err != nil {
		return Listing{}, roster.Shift{}, err
	}
	loc, err := roster.Location(o.TimeZone)
	if err != nil {
		return Listing{}, roster.Shift{}, err
	}
	start, end, err := roster.Times(loc, v.Date, st)
	if err != nil {
		return Listing{}, roster.Shift{}, err
	}
	if err := s.beforeCutoff(ctx, tx, roster.Shift{StartsAt: start}, now); err != nil {
		return Listing{}, roster.Shift{}, err
	}
	sh, err := s.rosters.AddVacancy(ctx, tx, r, roster.NewShift{Date: v.Date, TypeID: st.ID, TrackID: st.TrackID, MinRankID: rank,
		StartsAt: start, EndsAt: end})
	if err != nil {
		return Listing{}, roster.Shift{}, err
	}
	// A vacancy changes the roster, so a Roster Manager saving the roster
	// as read before is told it is stale (ErrStaleRoster), as after every
	// roster write.
	if _, err := s.rosters.Touch(ctx, tx, r.ID, r.Revision); err != nil {
		return Listing{}, roster.Shift{}, err
	}
	l, err := s.store.InsertListing(ctx, tx, sh.ID, KindVacancy, posterID, 0, "")
	if err != nil {
		return Listing{}, roster.Shift{}, err
	}
	err = s.record(ctx, tx, audit.Person(posterID), "vacancy.posted", sh, nil,
		map[string]string{"listingId": l.ID, "typeId": st.ID, "minRankId": rank, "state": string(Open)})
	if err != nil {
		return Listing{}, roster.Shift{}, err
	}
	return l, sh, nil
}

// lowestRank returns the lowest rank of track trackID (AC-32), or an error
// wrapping tenant.ErrNotFound for a track with none.
func (s *Service) lowestRank(ctx context.Context, tx tenant.Tx, trackID string) (string, error) {
	tracks, err := s.tracks.List(ctx, tx)
	if err != nil {
		return "", err
	}
	for _, t := range tracks {
		if strings.EqualFold(t.ID, trackID) && len(t.Ranks) > 0 {
			return t.Ranks[0].ID, nil
		}
	}
	return "", fmt.Errorf("track %q: %w", trackID, tenant.ErrNotFound)
}

// beforeCutoff returns ErrCutoffPassed unless more than the organisation's
// cutoff is left at now before shift sh starts (Plan 7, D6).
func (s *Service) beforeCutoff(ctx context.Context, tx tenant.Tx, sh roster.Shift, now time.Time) error {
	settings, err := s.orgs.GetSettings(ctx, tx)
	if err != nil {
		return err
	}
	if cutoffPassed(sh, settings.TradeCutoffHours, now) {
		return ErrCutoffPassed
	}
	return nil
}

// record records action on shift sh, under its unit, as actor did it: a
// shift's history shows every trade event (AC-21, AC-50).
func (s *Service) record(ctx context.Context, tx tenant.Tx, actor audit.Actor, action string, sh roster.Shift, before, after map[string]string) error {
	return s.audit.Record(ctx, tx, actor, audit.Event{Action: action, TargetType: "shift", TargetID: sh.ID,
		TargetLabel: sh.Date, ScopeUnitID: sh.UnitID, Before: before, After: after})
}
```

**After, adapter** (`adapter/postgres/trade/store.go`): today's
`insertListing`, as a method, with `postgres.PGX(tx)` for `tx`; its
`listings_one_active` mapping to `ErrAlreadyListed` and its `list shift:`
wrapping stay.

**A pure core test with in-memory fakes** (`core/trade`, verified in the
scratch package): one `world` value plays every port.

```go
// world is one organisation in memory: each fake answers from it and writes
// to it, as the PostgreSQL stores answer from and write to the database.
type world struct {
	status   roster.Status
	shifts   []roster.NewShift
	touched  int
	listings []trade.Listing
	events   []audit.Event
}

func (w *world) LockOrg(context.Context, tenant.Tx) error { return nil }
func (w *world) LoadTree(context.Context, tenant.Tx) (*org.Tree, error) {
	return org.NewTree([]org.Unit{{ID: rootID, Name: "Hospital", Boundary: true}, {ID: wardID, ParentID: rootID, Name: "Ward 5A"}})
}
func (w *world) Get(context.Context, tenant.Tx) (org.Org, error) {
	return org.Org{ID: "org", TimeZone: "Asia/Bangkok", RootUnitID: rootID}, nil
}
func (w *world) GetSettings(context.Context, tenant.Tx) (org.Settings, error) {
	return org.Settings{TradeCutoffHours: 24, DefaultLanguage: "th"}, nil
}
func (w *world) Find(_ context.Context, _ tenant.Tx, unitID string, m roster.Month) (roster.Roster, error) {
	return roster.Roster{ID: "roster", UnitID: unitID, Month: m, Status: w.status, Revision: 3}, nil
}
func (w *world) AddVacancy(_ context.Context, _ tenant.Tx, r roster.Roster, s roster.NewShift) (roster.Shift, error) {
	w.shifts = append(w.shifts, s)
	return roster.Shift{ID: "shift", RosterID: r.ID, UnitID: r.UnitID, Date: s.Date, StartsAt: s.StartsAt}, nil
}
func (w *world) Touch(_ context.Context, _ tenant.Tx, id string, revision int) (roster.Roster, error) {
	w.touched++
	return roster.Roster{ID: id, Revision: revision + 1}, nil
}

type types struct{}

func (types) Get(context.Context, tenant.Tx, string) (shifttype.Type, error) {
	return shifttype.Type{ID: "type", Code: "ช", TrackID: "nursing", Start: 8 * 60, Length: 8 * 60}, nil
}

type tracks struct{}

func (tracks) List(context.Context, tenant.Tx) ([]track.Track, error) {
	return []track.Track{{ID: "nursing", Name: "Nursing", Ranks: []track.Rank{{ID: "rn", Name: "RN", Level: 1}}}}, nil
}

func (w *world) InsertListing(_ context.Context, _ tenant.Tx, shiftID string, kind trade.Kind, by string, _ int, _ string) (trade.Listing, error) {
	l := trade.Listing{ID: "listing", ShiftID: shiftID, Kind: kind, ListedBy: by, State: trade.Open}
	w.listings = append(w.listings, l)
	return l, nil
}

func (w *world) Record(_ context.Context, _ tenant.Tx, _ audit.Actor, ev audit.Event) error {
	w.events = append(w.events, ev)
	return nil
}

func service(w *world) *trade.Service {
	return trade.NewService(trade.Deps{Store: w, Orgs: w, Rosters: w, ShiftTypes: types{}, Tracks: tracks{}, Audit: w})
}

func TestPostVacancyListsTheShiftAndRecordsIt(t *testing.T) {
	w := &world{status: roster.StatusPublished}
	now := time.Date(2026, 11, 1, 8, 0, 0, 0, time.UTC)
	l, s, err := service(w).PostVacancy(context.Background(), tenanttest.Tx{Org: "org"}, poster,
		trade.Vacancy{UnitID: wardID, Date: "2026-11-10", TypeID: "type"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(w.shifts) != 1 || w.shifts[0].MinRankID != "rn" || w.touched != 1 {
		t.Errorf("shifts %+v, touched %d; want one at the lowest rank, the roster touched once", w.shifts, w.touched)
	}
	if l.Kind != trade.KindVacancy || l.ShiftID != s.ID || len(w.events) != 1 || w.events[0].Action != "vacancy.posted" {
		t.Errorf("listing %+v, events %+v", l, w.events)
	}
}
func TestPostVacancyRefusesADraftBeforeWriting(t *testing.T) {
	w := &world{status: roster.StatusDraft}
	_, _, err := service(w).PostVacancy(context.Background(), tenanttest.Tx{Org: "org"}, poster,
		trade.Vacancy{UnitID: wardID, Date: "2026-11-10", TypeID: "type"}, time.Now())
	if !errors.Is(err, trade.ErrNotPublished) {
		t.Fatalf("err = %v, want ErrNotPublished", err)
	}
	if len(w.shifts)+w.touched+len(w.listings)+len(w.events) != 0 {
		t.Errorf("a refused vacancy wrote: %+v", w)
	}
}
```

`core/tenant/tenanttest` (new in Task 3) gives such tests a `Tx` and an
in-memory `UnitOfWork`. A fake-based test carries no AC id: the AC's proof
stays the PostgreSQL test it always was, so no AC's count moves.

### A3. Per-context mapping

**Rules that hold for every context** (the per-context table below only
names what differs):

- **Files.** A file with no SQL moves to the core package whole (`git mv`).
  A file that mixes logic and SQL is split: its types, errors, checks,
  branching and the use case's error prefix stay in core as `Service`
  methods with the old name and parameters; each SQL block becomes a
  method of the context's `Store` in `adapter/postgres/<ctx>`, which
  returns what that block returned, inner context included (A2). Error
  mappers (`writeError`, `unitWriteError`, …), `scan…` helpers, column lists
  and `db.InSavepoint` calls go to the adapter whole.
- **Ports.** Each context's core defines `Store` (its own SQL), a
  `Directory` where it reads across organisations, and one small interface
  per other context it calls, listing only the methods it calls (A2's
  `trade.Orgs` has four). `internal/wiring` passes the other context's
  service, which satisfies the interface structurally.
- **Facade.** `adapter/postgres/<ctx>/<ctx>test` keeps every old exported
  function that took a `pgx.Tx` or a pool, same name and signature, over the
  wired service (A2's `orgtest`). `$TOOLS/go-reroute.py` (Task 3) rewrites the
  callers: the import of `internal/<ctx>` becomes `core/<ctx>`, and every
  `<ctx>.F(` of the listed functions becomes `<ctx>test.F(`.
- **Seams.** A package variable a test replaces becomes a field of the
  service's `Deps`, and the test builds the service with its fake; an
  unexported function an `export_test.go` exports to a test that now lives
  in another directory becomes an exported `Service` method.
- **No cycle.** The core packages import each other exactly as the
  `internal` packages do today (a DAG: names, datefmt → org → eligibility →
  track, people, shifttype, rbac → roster → rules → trade → notify; audit,
  notice, line and auth beside them), only for value types and pure
  functions. Behaviour crosses contexts only through ports the caller
  defines, so no new import edge appears; the architecture test refuses a
  moved package that imports an unmoved one, which keeps the order.

| Today | Core | Adapters and facade | Ports it defines (besides `Store`) | Calls to other contexts become | Task |
|---|---|---|---|---|---|
| `internal/db`, `internal/testdb` | — | `platform/db` (all files, `migrations/`, `testdata/`, the tenant guard), `platform/testdb`; `adapter/postgres` (unit of work) | — | — | 3 |
| `internal/names`, `internal/datefmt` | `core/shared/names`, `core/shared/datefmt` | — (`visible_sweep_test.go` → `platform/db`, package `db_test`) | — | — | 4 |
| `internal/org` | `core/org`: `tree.go` whole; `org.go`, `slug.go`, `units.go`, `settings.go`, `setup.go` (logic), `service.go` | `adapter/postgres/org`: `store.go`, `directory.go`, `errors.go`; `orgtest` (18 functions) | `Directory` (`NewID`, `IDBySlug`), `UoW` | — (a leaf) | 5 |
| `internal/eligibility` | `core/eligibility`: `eligibility.go` and its pure tests, whole | `adapter/postgres/eligibility`: its two PostgreSQL tests, a test-only package, with a copy of the AC-24 scenarios (open question 11) | — | — | 5 |
| `internal/track` | `core/track` (`Create`'s cleaning and rank checks, `List`) | `adapter/postgres/track` (`Insert` in a savepoint, `List`, `writeError`); `tracktest` | — | `eligibility.LowestRankLevel` (pure) | 6 |
| `internal/shifttype` | `core/shifttype` (`Type`, `Fields`, `ParseClock`, `Clock`, `CleanCode`, `Match`, the field checks) | `adapter/postgres/shifttype`; `shifttypetest` | — | `org.Tree` (type) | 6 |
| `internal/people` | `core/people` (`Person`, `NewPerson`, `CleanStaffID`, `StaffIDKey`, `Import`, the field and import checks) | `adapter/postgres/people`; `peopletest` | — | — | 7 |
| `internal/rbac` | `core/rbac`: `rbac.go` whole (catalogue, `Grants`), the store's checks | `adapter/postgres/rbac`; `rbactest` | — | `org.Tree` (type) | 8 |
| `internal/audit` | `core/audit` (`Actor`, `Event`, `Entry`, `Query`, `Recorded`, the event checks) | `adapter/postgres/audit`; `audittest` | — | — | 9 |
| `internal/notice` | `core/notice` (`Kind`, `ByLINE`, push states, `Subscription`, `DueDigest`, `CheckDigestTime`) | `adapter/postgres/notice`; `noticetest` | — | — | 9 |
| `internal/roster` | `core/roster`: `roster.go`, `check.go`, `import.go` whole; types of `store.go`, `schedule.go`; `ParseDate`, `CheckRange` | `adapter/postgres/roster`; `rostertest` | `Orgs` (`LockOrg`) | `org.LockOrg` → `Orgs` port | 10 |
| `internal/rules` | `core/rules`: `rules.go`, `evaluate.go`, `measure.go`, `resolve.go`, `validate.go`, `doc.go` whole; `check.go`'s `Checker`, whose reads go through ports | `adapter/postgres/rules`; `rulestest` | `Orgs` (`LoadTree`, `Get`, `GetSettings`, `LockOrg`), `People` (`Get`), `Schedules` (`ScheduleOf`, `GetScheduled`) | org, people, roster calls → those ports | 11 |
| `internal/auth`, `internal/line` | `core/auth`: `hash.go`, `secrets.go` whole, the sign-in, code and session rules; `core/line`: `Channel`, `Request`, the link rules, the `Provider` and `Messenger` interfaces | `adapter/postgres/auth`, `adapter/postgres/line` (`channel.go`, `store.go`'s SQL); `adapter/line` (`login.go`, `messaging.go`, `http.go`); `authtest`; `adapter/line/linetest` keeps its fake `Messenger` and gains the line store's old functions | — | `people.CleanStaffID`, `StaffIDKey` (pure) | 12 |
| `internal/trade` | `core/trade`: `state.go`, `route.go` whole; every use case of the other 15 files as `Service` methods; `export_test.go`'s helpers become `CheckFor`, `NewCheckerFor`, `CloseListing`, `CloseRequest`, `PickRequest` methods | `adapter/postgres/trade` (listings, requests, views, queue, reminders' and digests' reads, `insertListing`, `DueOrgs`); `tradetest` (35 + 5 functions) | `Orgs`, `Rosters`, `Rules`, `Approvers` (rbac's `HoldersOf`, `GrantsOf`, `CheckNotLastOrgAdmin`), `People`, `Notices`, `Auditor`, `ShiftTypes`, `Tracks`, `Directory` (`DueOrgs`), `UoW` (the sweep) | every call into those nine contexts → its port; `eligibility` and `roster`'s pure functions stay calls | 13 |
| `internal/notify`, `internal/pdpa` | `core/notify`: `text.go` whole, the round, the push's claim–push–record order; `core/pdpa`: `Data`, the export, erasure and anonymising order, `anonymiser.go`'s loop | `adapter/postgres/notify`, `adapter/postgres/pdpa`; `notifytest`, `pdpatest` | notify: `Directory`, `Trade` (`RemindDue`, `DigestDue`: was the `remindDue`, `digestDue` seams), `Orgs`, `Channels`, `line.Messenger`, `UoW`; pdpa: `Directory` (`LapsedOrgs`), `Orgs`, `Auditor`, `UoW`, `AnonymiseLapsed` and `FinishFor` in `Deps` (were seams) | trade, org, line, audit calls → those ports | 14 |
| `internal/sheet`, `staffimport`, `rosterimport`, `rosterexport` | `core/spreadsheet` (`ErrUnreadable`, `ErrNoRows`, `ErrTooManyRows`: one value each, as today); `core/staffimport` (`Row`, `Problem`, `Resolve`, the `Reader` port); `core/rosterimport` (`Row`, `Wanted`, `Problem`, `Resolve`, `ResolveWithHolds`, `HeaderError`, `TemplateRow`, `Code`, the `Reader`, `Sheet` and `TemplateWriter` ports, and a pure column-name function for the one `excelize.ColumnNumberToName` call in `ResolveWithHolds`); `core/rosterexport` (`Row`, `ErrNotPublished`, the `Writer` port) | `adapter/excel/sheet` (`sheet.go` whole); `adapter/excel` (`Spreadsheets`: `ReadStaffList`, `ReadRoster`, `Template`, `Workbook`, with today's column layouts and the export's words) | the readers and writers above | `httpapi` calls the ports, injected by `cmd/vein-api`, never `adapter/excel` | 15 |
| `internal/httpapi` | — | `adapter/httpapi` (every file, `openapi.json`, `web.go`); `Deps.App *app.Services`, `Deps.Sheets` (the excel ports); the request's transaction from `App.UoW`; `healthz` from an `app.Services.Health` port | — | every facade call → `c.srv.App.<Ctx>.F(c.ctx, c.tx, …)` | 16 |
| `cmd/vein-api` | — | composition root: `wiring.New(pool)`, `httpapi.NewServer`, the three loops from the services; `create-org` opens `App.UoW` | — | — | 17 |

**Tests by context** (each moves whole, name unchanged; "pure" means no
database):

| Context | To core (pure) | To the adapter (PostgreSQL) | Internal tests |
|---|---|---|---|
| org | `tree_test`, `tree_acceptance_test`, `tree_units_test` | the other 18 | `units_internal_test` → adapter; its sentinels become `org.Err…` |
| eligibility | `eligibility_test`, `eligibility_acceptance_test`, `scenarios_test` | `acceptance_test`, `memberships_postgres_acceptance_test` → `adapter/postgres/eligibility` (Task 5), with `helpers_test.go`: the scenarios and the two helpers they borrow, copied | — |
| track | — | all 4 | `track_internal_test` → adapter |
| shifttype | — | `shifttype_test` | `writeerror_internal_test` → adapter |
| people | — | all 10 (`staffid_test.go` reads migration 0011 at `../../../platform/db/migrations/`) | `people_internal_test` → adapter; `import_internal_test` → core |
| rbac | `rbac_test`, `rbac_qa_acceptance_test` | `store_test`, `store_qa_acceptance_test` | — |
| audit, notice | — | all | — |
| roster | `import_test`, `roster_test` | the other 6 | — |
| rules | `evaluate_test`, `measure_test`, `resolve_test`, `vein073`–`vein075_qa_acceptance_test` | `check_test`, `checker_test`, `store_test`, `vein076`, `vein077` | `resolve_internal_test` → core |
| auth | `ac09_test`, `hash_test`, `secrets_test` | the other 6 | `hash_internal_test`, `export_test` → core; `store_internal_test` by what it reaches |
| line | — | `channel_test`, `store_test` → `adapter/postgres/line`; `login_test`, `messaging_test`, `messaging_ac47_qa_test` → `adapter/line` | `channel_internal_test` → `adapter/postgres/line` |
| trade | `state_test`, `open_qa_acceptance_test` | the other 33 | `route_internal_test`, `remind_internal_test` → core; `export_test` → gone (its helpers are methods) |
| notify, pdpa | — | all | `text_internal_test` → core; `export_test`s → the `Deps` seams above |
| excel | — | every test → `adapter/excel` or `adapter/excel/sheet` (they build workbooks) | — |
| httpapi | — | all 66 move with it | the 51 internal ones stay internal |

### A4. Tests

`ac_coverage.py` keys a Go result by package and test name and counts an
AC by name only, so a test may change package as long as its name, and the
number of tests of that name, do not change. Every task proves that with
`$TOOLS/gocmp.py` (Task 3), which compares two `go test -json` runs by name
and result, with random slugs in subtest names folded, and by per-AC
counts.

- **Database tests** go to `adapter/postgres/<ctx>` as the external package
  `<ctx>_test`, with their names and bodies unchanged but for qualifiers:
  `org.AddUnit(ctx, tx, …)` becomes `orgtest.AddUnit(ctx, tx, …)`; types and
  sentinels stay `org.…`, now from `core/org`. Their `pgx.Tx` from
  `testdb.InOrg` stays a `pgx.Tx`; the facade calls `db.Scope(tx)`. A test
  that counts statements by wrapping the `pgx.Tx`
  (`trade/check_reset_test.go`) keeps working: `db.Scope` wraps its
  wrapper, and every call reaches it.
- **Pure core tests** move to the core package whole (A3 lists them). A new
  test of a service's orchestration uses hand-written fakes of its ports and
  `core/tenant/tenanttest` (A2), and carries no AC id, so no AC's count
  moves; each context task adds at least one, beside the service it tests.
- **`testdb`** moves to `platform/testdb` with its API unchanged: `New`,
  `Admin`, `Scratch`, `InOrg`, `InOrgRolledBack`, `BeginInOrg`, the wait and
  assertion helpers.
- **QA's `*_acceptance_test.go` and `*_qa_*_test.go`** are tests like any
  other: each moves with its context, to core if it is pure and to the
  adapter if it touches PostgreSQL, under its own name. None is merged,
  split or renamed. `httpapi`'s and `cmd/vein-api`'s stay with them.
- **The tenant guard** (`db_test.go`, `tenant_guard_test.go`) and the
  migration tests move with `platform/db`; their lists (`reviewedDefiners`,
  `reviewedKeys`, `nonTenantTables`, `appendOnlyTables`) do not change.
- **Migrations and their pins.** `migrations/` moves with `platform/db`
  (`git mv`): every file keeps its name and bytes (verified with
  `sha256sum` before and after), `//go:embed migrations/*.sql` is relative
  to the package and does not change, and `migrationPins` is keyed by file
  name, so no pin changes; only the comment naming the `shasum` path does.
  `schema_migrations` records versions by name, so no database sees a new
  migration.
- **Tests that read files by path** change only the path:
  `people/staffid_test.go` reads migration 0011 (Tasks 3 and 7);
  `httpapi/texts_test.go` and `cmd/vein-api/vein112_qa_acceptance_test.go`
  read the web texts (Task 1); `texts_test.go` globs the roster import's
  error codes (Task 15); `vein112_qa_acceptance_test.go` reads
  `notify.go`, `pdpa.go` and `httpapi/pdpa.go` for log keys and audit
  actions, which must stay in those files (Tasks 14 and 16).
- **New tests, none with an AC id:** the architecture test (Task 3, 2 tests
  and 14 subtests), `db.Tx` and `postgres.UnitOfWork` (Task 3), one or more
  fake-based service tests per context, and the web boundary test (Task 2,
  14 tests).

### A5. Enforcement: the architecture test

`internal/architecture/architecture_test.go` (Task 3), a Go test that lists
the module with `go list -e -json ./...`, so it needs no new module, and
parses core's production files with `go/parser` for the one rule imports
cannot show. It fails when:
- a core package, or its tests, imports pgx, excelize, `net/http`,
  `database/sql`, any module outside the standard library and
  `golang.org/x/crypto` (argon2, today's `auth.Hasher`), or any package
  outside `core/`;
- an adapter's production code imports another adapter (`adapter/httpapi`
  → `adapter/postgres/…`), or a `adapter/postgres/<ctx>` package imports
  another context's (`trade` → `roster`): they meet only through core ports;
- platform imports an adapter, or core other than `core/tenant`;
- production code imports a test-support package (`…test`, `testdb`), or
  any code but `cmd/vein-api`, tests and test-support imports
  `internal/wiring`;
- a moved package imports one still listed in `legacy` (so the tasks keep
  their order), or a package under `internal/` is neither `wiring`,
  `architecture` nor listed in `legacy` (so the list is exact; Task 17
  empties it);
- a core function with a `tenant.Tx` parameter calls a method named
  `InOrg` (one transaction per request).

Test files of adapters, platform and `cmd` may import anything: they wire
real pieces together. `TestTheLayerRulesRefuse` feeds each rule a breaking
input, so a rule that stopped matching fails there. Verified: in the clone
after Task 5 it passes in 0.2 s, and fails on a planted `pgx` and
`net/http` import in `core/org` and on a planted service method that opens
a unit of work inside a transaction. As Task 3 adds it, with every package
not yet moved in `legacy`:

```go
// Package architecture_test holds the layers of src/server to the plan of
// 2026-10-15 (docs/plans/2026-10-15-refactor-hexagonal-and-feature-folders.md,
// A5): core imports no pgx, net/http, excelize, adapter or platform; an
// adapter imports no other adapter; only cmd/vein-api, tests and test-support
// packages import internal/wiring; and a core function given a tenant.Tx
// never opens a unit of work.
package architecture_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// module is src/server's module path.
const module = "github.com/ChanatpakornS/Vein/src/server"

// legacy are the packages not yet split into core and adapters. They import
// as they did; each ticket that moves one removes it here, and the last
// empties the list.
var legacy = []string{
	"internal/audit", "internal/auth", "internal/datefmt", "internal/eligibility",
	"internal/httpapi", "internal/line", "internal/line/linetest", "internal/names",
	"internal/notice", "internal/notify", "internal/org", "internal/pdpa",
	"internal/people", "internal/rbac", "internal/roster", "internal/rosterexport",
	"internal/rosterimport", "internal/rules", "internal/sheet", "internal/shifttype",
	"internal/staffimport", "internal/track", "internal/trade",
}

// goFile is what the rules look at: a package's production files, or its
// test files, with the package's directory relative to the module, a name
// for messages, and what those files import. syntax holds core's
// production files, parsed whole for the InOrg rule.
type goFile struct {
	pkg, path string
	test      bool
	imports   []string
	syntax    *ast.File
}

func TestTheLayersHold(t *testing.T) {
	files, dirs := listModule(t, filepath.Join("..", ".."))
	for _, v := range violations(files, dirs, legacy) {
		t.Error(v)
	}
}

// TestTheLayerRulesRefuse feeds the rules files that break them, so a rule
// that stopped finding anything fails here rather than passing everywhere.
func TestTheLayerRulesRefuse(t *testing.T) {
	src := func(body string) *ast.File {
		f, err := parser.ParseFile(token.NewFileSet(), "x.go", "package x\n"+body, 0)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	opens := src(`import "context"
type tenantTx interface{ OrgID() string }
func (s *S) Do(ctx context.Context, tx tenant.Tx) error { return s.uow.InOrg(ctx, "o", nil) }`)
	cases := []struct {
		name string
		f    goFile
		want string
	}{
		{"core imports pgx", goFile{pkg: "core/org", imports: []string{"github.com/jackc/pgx/v5"}}, "pgx"},
		{"core imports net/http", goFile{pkg: "core/org", imports: []string{"net/http"}}, "net/http"},
		{"core imports excelize", goFile{pkg: "core/rosterexport", imports: []string{"github.com/xuri/excelize/v2"}}, "excelize"},
		{"core imports an adapter", goFile{pkg: "core/org", imports: []string{module + "/adapter/postgres"}}, "adapter/postgres"},
		{"core imports platform", goFile{pkg: "core/org", imports: []string{module + "/platform/db"}}, "platform/db"},
		{"a core test imports platform", goFile{pkg: "core/org", test: true, imports: []string{module + "/platform/testdb"}}, "platform/testdb"},
		{"an adapter imports another", goFile{pkg: "adapter/httpapi", imports: []string{module + "/adapter/postgres/org"}}, "another adapter"},
		{"a postgres context imports another", goFile{pkg: "adapter/postgres/trade", imports: []string{module + "/adapter/postgres/roster"}}, "another context"},
		{"an adapter imports wiring", goFile{pkg: "adapter/httpapi", imports: []string{module + "/internal/wiring"}}, "internal/wiring"},
		{"production imports a test helper", goFile{pkg: "adapter/httpapi", imports: []string{module + "/adapter/postgres/org/orgtest"}}, "test-support"},
		{"platform imports core", goFile{pkg: "platform/db", imports: []string{module + "/core/org"}}, "core/org"},
		{"a moved package imports a legacy one", goFile{pkg: "core/org", imports: []string{module + "/internal/names"}}, "internal/names"},
		{"a core function given a tenant.Tx opens a unit of work", goFile{pkg: "core/org", path: "core/org/x.go", syntax: opens}, "InOrg"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.f.path == "" {
				c.f.path = c.f.pkg + "/x.go"
			}
			got := violations([]goFile{c.f}, nil, []string{"internal/names"})
			if len(got) != 1 || !strings.Contains(got[0], c.want) {
				t.Errorf("violations = %q, want one naming %q", got, c.want)
			}
		})
	}
	t.Run("a package outside the layers", func(t *testing.T) {
		got := violations(nil, []string{"internal/stray"}, nil)
		if len(got) != 1 || !strings.Contains(got[0], "internal/stray") {
			t.Errorf("violations = %q", got)
		}
	})
}

// listPackage is the part of `go list -json` the rules read.
type listPackage struct {
	ImportPath, Dir                    string
	GoFiles                            []string
	Imports, TestImports, XTestImports []string
}

// listModule lists every package of the module with `go list -e -json`,
// giving one goFile for each package's production files and one for its
// test files, and every package directory under internal/. Core's
// production files are parsed whole for the InOrg rule.
func listModule(t *testing.T, root string) (files []goFile, internalDirs []string) {
	t.Helper()
	cmd := exec.Command("go", "list", "-e", "-json", "./...")
	cmd.Dir = root
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, stderr.String())
	}
	dec := json.NewDecoder(bytes.NewReader(out))
	fset := token.NewFileSet()
	for {
		var p listPackage
		if err := dec.Decode(&p); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		pkg, ok := strings.CutPrefix(p.ImportPath, module+"/")
		if !ok {
			continue
		}
		prod := goFile{pkg: pkg, path: pkg, imports: p.Imports}
		if layer(pkg) == "core" {
			for _, name := range p.GoFiles {
				f, err := parser.ParseFile(fset, filepath.Join(p.Dir, name), nil, 0)
				if err != nil {
					t.Fatal(err)
				}
				files = append(files, goFile{pkg: pkg, path: pkg + "/" + name, syntax: f})
			}
		}
		test := goFile{pkg: pkg, path: pkg + " (tests)", test: true, imports: append(p.TestImports, p.XTestImports...)}
		files = append(files, prod, test)
		if strings.HasPrefix(pkg, "internal/") {
			internalDirs = append(internalDirs, pkg)
		}
	}
	if len(files) == 0 {
		t.Fatal("go list found no package under " + root)
	}
	return files, internalDirs
}

// layer names the layer of a package directory relative to the module.
func layer(pkg string) string {
	switch first, _, _ := strings.Cut(pkg, "/"); first {
	case "core", "adapter", "platform", "cmd":
		return first
	}
	switch pkg {
	case "internal/wiring", "internal/architecture":
		return pkg
	}
	return "legacy"
}

// testSupport reports a package that exists for tests, such as
// adapter/line/linetest or platform/testdb.
func testSupport(pkg string) bool {
	base := path.Base(pkg)
	return strings.HasSuffix(base, "test") || base == "testdb"
}

func violations(files []goFile, internalDirs, legacy []string) []string {
	var out []string
	bad := func(f goFile, format string, args ...any) {
		out = append(out, f.path+": "+fmt.Sprintf(format, args...))
	}
	for _, f := range files {
		l := layer(f.pkg)
		if l == "legacy" {
			continue
		}
		for _, im := range f.imports {
			rel, inModule := strings.CutPrefix(im, module+"/")
			std := !inModule && !strings.Contains(strings.SplitN(im, "/", 2)[0], ".")
			switch {
			case l == "core" && std:
				if im == "net/http" || strings.HasPrefix(im, "net/http/") || im == "database/sql" {
					bad(f, "core imports %s; only adapters speak HTTP or SQL", im)
				}
			case l == "core" && !inModule:
				if !strings.HasPrefix(im, "golang.org/x/crypto/") {
					bad(f, "core imports %s; core imports only the standard library, golang.org/x/crypto and core (no pgx, no excelize)", im)
				}
			case l == "core" && layer(rel) != "core":
				bad(f, "core imports %s; core imports only core", rel)
			case !inModule:
				// Adapters, platform and cmd may use any outside package.
			case slices.Contains(legacy, rel) && !f.test && l != "cmd":
				// cmd/vein-api, the composition root, moves last.
				bad(f, "imports %s, which is not moved yet: move it first", rel)
			case f.test || testSupport(f.pkg):
				// Tests and their helpers wire real pieces together.
			case testSupport(rel):
				bad(f, "imports the test-support package %s outside a test", rel)
			case rel == "internal/wiring" && l != "cmd":
				bad(f, "imports internal/wiring, which only cmd/vein-api and tests build on")
			case l == "adapter" && layer(rel) == "adapter":
				if a, b := strings.Split(f.pkg, "/")[1], strings.Split(rel, "/")[1]; a != b {
					bad(f, "imports %s, another adapter: reach it through a core port", rel)
				} else if a == "postgres" && strings.Count(f.pkg, "/") > 1 && strings.Count(rel, "/") > 1 && strings.Split(f.pkg, "/")[2] != strings.Split(rel, "/")[2] {
					bad(f, "imports %s, another context's store: reach it through a core port", rel)
				}
			case l == "platform" && (layer(rel) == "adapter" || layer(rel) == "core" && rel != "core/tenant"):
				bad(f, "platform imports %s; platform imports only platform and core/tenant", rel)
			}
		}
		if l == "core" && f.syntax != nil {
			for _, v := range opensInsideTx(f.syntax) {
				bad(f, "%s takes a tenant.Tx and calls InOrg: a service given a transaction runs in it", v)
			}
		}
	}
	for _, d := range internalDirs {
		if layer(d) == "legacy" && !slices.Contains(legacy, d) {
			out = append(out, d+": a package outside core, adapter and platform, and not in legacy")
		}
	}
	return out
}

// opensInsideTx names the functions of f that take a tenant.Tx and call a
// method named InOrg, which opens a second transaction beside the caller's.
func opensInsideTx(f *ast.File) []string {
	var names []string
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Body == nil || !takesTx(fn.Type.Params) {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "InOrg" {
					names = append(names, fn.Name.Name)
					return false
				}
			}
			return true
		})
	}
	return names
}

func takesTx(params *ast.FieldList) bool {
	for _, p := range params.List {
		if sel, ok := p.Type.(*ast.SelectorExpr); ok && sel.Sel.Name == "Tx" {
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == "tenant" {
				return true
			}
		}
	}
	return false
}
```

### A6. Docs to update

| Doc | What changes | Task |
|---|---|---|
| `src/server/README.md` | **Layout** table: the new tree (`core/…`, `adapter/…`, `platform/…`, `internal/wiring`, `internal/architecture`). **Tenancy rules 1–11 and API rules 1–7**: paths and names only (`internal/db` → `platform/db`, `db.InOrg` and `pgx.Tx` in rule 7 → the unit of work and `tenant.Tx` in core with `pgx.Tx` in the stores, `org.lockOrg` → `adapter/postgres/org`'s `LockOrg`, `org.IDBySlug` → `org.Directory`, `internal/httpapi/openapi.json` → `adapter/httpapi/openapi.json`); no rule changes | 18 |
| `.claude/skills/sql-standards/SKILL.md` | migrations directory, `migration_pins_test.go` path, `go test ./platform/db/` | 18 |
| `.claude/skills/go-standards/SKILL.md` | a "Layers" section: core, adapters, platform and their import rules, ports at the consumer, constructor injection, `<ctx>test` facades, and that `internal/architecture` enforces them; no path today | 18 |
| `.claude/skills/typescript-standards/SKILL.md` | `src/screens/`, `src/api/queries.ts`, `src/api/client.ts`, `src/api/schema.ts`, `src/i18n/*.json` → their `src/lib` and `src/features` paths; the `@/` alias; a "Feature folders" paragraph with the boundary rule; the contract's path after Task 16 | 18 |
| `.claude/skills/frontend-design/SKILL.md` | `src/i18n/format.ts` → `src/lib/i18n/format.ts`; shared components still in `src/components/ui` | 18 |
| `AGENTS.md` | no path cites code today; add one line under "Directory contract" pointing at the two READMEs for the server's layers and the web app's feature folders, and at the two tests that enforce them | 18 |
| `docs/wiki/architecture.md` | "Shape (A0)": packages by domain → contexts in core and adapters, the unit of work, feature folders; a new log entry in `docs/wiki/log.md` | 18 |
| `src/web/README.md` | the Layout table and `pnpm gen:api`'s target | 1, 18 |
| `src/deploy/README.md` | line 180: the Go test reads `src/web/src/lib/i18n` | 1 |

Historical tickets, plans, raw notes and the M1 story and its review stay
as they are.

## Part B — Frontend design

### B1. Features

Thirteen features, from the real imports (B2 lists every file):

| Feature | Screens | Route files |
|---|---|---|
| `auth` | Sign in, first sign-in, set password | `/sign-in`, `/first-sign-in`, `/set-password` |
| `home` | The dashboard and its widgets: my week, my trades, open soon, notices, the LINE banner, the account and approvals links | `/` |
| `account` | My account (digest, my data), link LINE | `/account`, `/link-line` |
| `shifts` | Vein list, calendar, vein detail with its trade panel | `/shifts`, `/calendar`, `/shifts/detail` |
| `approvals` | Approvals queue, decision, emergency reassignment, post a vacancy | `/approvals`, `/approvals/decide`, `/shifts/reassign`, `/vacancies/new` |
| `roster` | Roster: month view, import, shift editor, export | `/roster` |
| `audit` | Audit viewer | `/audit` |
| `setup` | Admin home, the setup checklist | `/admin` |
| `structure` | Units, tracks and ranks, shift types | `/admin/units`, `/admin/tracks`, `/admin/shift-types` |
| `people` | People, a person's data | `/admin/people` |
| `roles` | Roles and assignments | `/admin/roles` |
| `rules` | Rule settings | `/admin/rules` |
| `settings` | Organisation settings, LINE channel | `/admin/settings` |

Ten test files render screens of two features (journeys such as AC-09's
first sign-in, or a screen reached from the dashboard). They move whole,
with their names, to `src/journeys/`, which only tests use and which may
import any feature (open question 8).


### B2. File-by-file mapping

Every file of `src/web/src` outside `components/ui` and `test` moves; the
tables are generated from the codemod's map (Task 1), which refuses to run
if any file is left without a place. Each file keeps its name; a module
that several features use is split by its top-level declarations. Paths
are from `src/web/src/`.

| Target folder | Moved whole: current path → target file |
|---|---|
| `src/lib/` | `api/client.ts` → `api/client.ts`; `api/client.test.ts` → `api/client.test.ts`; `api/schema.ts` → `api/schema.ts`; `api/queries.ts` → `api/queries.ts`; `api/trades.test.ts` → `api/trades.test.ts`; `browser.ts` → `browser.ts`; `browser.test.ts` → `browser.test.ts`; `i18n/index.ts` → `i18n/index.ts`; `i18n/index.test.ts` → `i18n/index.test.ts`; `i18n/format.ts` → `i18n/format.ts`; `i18n/format.test.ts` → `i18n/format.test.ts`; `i18n/en.json` → `i18n/en.json`; `i18n/th.json` → `i18n/th.json`; `components/Providers.tsx` → `Providers.tsx`; `components/useFocusOnError.ts` → `useFocusOnError.ts`; `components/useFocusOnOpen.ts` → `useFocusOnOpen.ts`; `screens/useQueryParams.ts` → `useQueryParams.ts` |
| `src/components/ui/` | `components/AdminPage.tsx` → `AdminPage.tsx`; `components/ErrorMessage.tsx` → `ErrorMessage.tsx`; `components/ErrorMessage.test.tsx` → `ErrorMessage.test.tsx`; `components/Field.tsx` → `Field.tsx`; `components/Frame.tsx` → `Frame.tsx`; `components/Loading.tsx` → `Loading.tsx`; `components/NextDay.tsx` → `NextDay.tsx`; `components/RuleReport.tsx` → `RuleReport.tsx`; `components/SessionGate.tsx` → `SessionGate.tsx`; `components/SessionGate.test.tsx` → `SessionGate.test.tsx`; `components/ShiftBadge.tsx` → `ShiftBadge.tsx`; `components/ShiftTimes.tsx` → `ShiftTimes.tsx`; `components/UnitSelect.tsx` → `UnitSelect.tsx`; `components/UnitSelect.test.tsx` → `UnitSelect.test.tsx`; `components/VeinRow.tsx` → `VeinRow.tsx`; `screens/NotFoundScreen.tsx` → `NotFoundScreen.tsx` |
| `src/features/account/` | `screens/AccountScreen.tsx` → `AccountScreen.tsx`; `screens/LinkLineScreen.tsx` → `LinkLineScreen.tsx`; `screens/LinkLineScreen.test.tsx` → `LinkLineScreen.test.tsx` |
| `src/features/approvals/` | `screens/ApprovalsScreen.tsx` → `ApprovalsScreen.tsx`; `screens/Approvals.test.tsx` → `Approvals.test.tsx`; `screens/DecisionScreen.tsx` → `DecisionScreen.tsx`; `screens/ReassignScreen.tsx` → `ReassignScreen.tsx`; `screens/VacancyScreen.tsx` → `VacancyScreen.tsx` |
| `src/features/audit/` | `screens/AuditScreen.tsx` → `AuditScreen.tsx`; `screens/AuditScreen.acceptance.test.tsx` → `AuditScreen.acceptance.test.tsx` |
| `src/features/auth/` | `screens/SignInScreen.tsx` → `SignInScreen.tsx`; `screens/SignInScreen.test.tsx` → `SignInScreen.test.tsx`; `screens/FirstSignInScreen.tsx` → `FirstSignInScreen.tsx`; `screens/FirstSignInScreen.test.tsx` → `FirstSignInScreen.test.tsx`; `screens/SetPasswordScreen.tsx` → `SetPasswordScreen.tsx`; `screens/SetPasswordScreen.test.tsx` → `SetPasswordScreen.test.tsx` |
| `src/features/home/` | `screens/HomeScreen.tsx` → `HomeScreen.tsx`; `screens/HomeScreen.test.tsx` → `HomeScreen.test.tsx`; `screens/Dashboard.test.tsx` → `Dashboard.test.tsx`; `screens/Dashboard.qa.test.tsx` → `Dashboard.qa.test.tsx`; `components/AccountLinks.tsx` → `AccountLinks.tsx`; `components/ApprovalsLink.tsx` → `ApprovalsLink.tsx`; `components/MyTrades.tsx` → `MyTrades.tsx`; `components/NextWeek.tsx` → `NextWeek.tsx`; `components/OpenSoon.tsx` → `OpenSoon.tsx`; `components/Notices.tsx` → `Notices.tsx`; `components/Notices.test.tsx` → `Notices.test.tsx`; `components/Notices.qa.test.tsx` → `Notices.qa.test.tsx`; `components/NoticeDelivery.test.tsx` → `NoticeDelivery.test.tsx`; `components/LineBanner.tsx` → `LineBanner.tsx`; `components/LineBanner.test.tsx` → `LineBanner.test.tsx`; `components/LineBanner.qa.test.tsx` → `LineBanner.qa.test.tsx` |
| `src/features/people/` | `screens/PeopleScreen.tsx` → `PeopleScreen.tsx`; `screens/PeopleScreen.test.tsx` → `PeopleScreen.test.tsx`; `screens/People.qa.test.tsx` → `People.qa.test.tsx`; `screens/PersonData.test.tsx` → `PersonData.test.tsx`; `screens/PersonData.acceptance.test.tsx` → `PersonData.acceptance.test.tsx`; `components/PersonData.tsx` → `PersonData.tsx` |
| `src/features/roles/` | `screens/RolesScreen.tsx` → `RolesScreen.tsx`; `screens/RolesScreen.test.tsx` → `RolesScreen.test.tsx`; `screens/Roles.qa.test.tsx` → `Roles.qa.test.tsx` |
| `src/features/roster/` | `screens/RosterScreen.tsx` → `RosterScreen.tsx`; `screens/RosterScreen.test.tsx` → `RosterScreen.test.tsx`; `screens/Roster.qa.test.tsx` → `Roster.qa.test.tsx`; `screens/RosterImport.tsx` → `RosterImport.tsx`; `screens/RosterImport.test.tsx` → `RosterImport.test.tsx`; `screens/RosterImportAC.test.tsx` → `RosterImportAC.test.tsx`; `screens/RosterManage.test.tsx` → `RosterManage.test.tsx`; `screens/RosterManage.qa.test.tsx` → `RosterManage.qa.test.tsx`; `screens/ShiftEditor.tsx` → `ShiftEditor.tsx`; `screens/useRosterParams.ts` → `useRosterParams.ts`; `components/RosterExport.tsx` → `RosterExport.tsx`; `components/RosterExport.test.tsx` → `RosterExport.test.tsx`; `components/RosterExport.acceptance.test.tsx` → `RosterExport.acceptance.test.tsx` |
| `src/features/rules/` | `screens/RulesScreen.tsx` → `RulesScreen.tsx`; `screens/RulesScreen.test.tsx` → `RulesScreen.test.tsx`; `screens/Rules.qa.test.tsx` → `Rules.qa.test.tsx`; `screens/RuleForm.tsx` → `RuleForm.tsx`; `screens/RuleForm.test.tsx` → `RuleForm.test.tsx`; `screens/RuleForm.acceptance.test.tsx` → `RuleForm.acceptance.test.tsx` |
| `src/features/settings/` | `screens/SettingsScreen.tsx` → `SettingsScreen.tsx`; `screens/SettingsScreen.test.tsx` → `SettingsScreen.test.tsx`; `screens/Settings.qa.test.tsx` → `Settings.qa.test.tsx` |
| `src/features/setup/` | `screens/AdminHomeScreen.tsx` → `AdminHomeScreen.tsx` |
| `src/features/shifts/` | `screens/VeinListScreen.tsx` → `VeinListScreen.tsx`; `screens/VeinListScreen.test.tsx` → `VeinListScreen.test.tsx`; `screens/VeinList.qa.test.tsx` → `VeinList.qa.test.tsx`; `screens/CalendarScreen.tsx` → `CalendarScreen.tsx`; `screens/CalendarScreen.test.tsx` → `CalendarScreen.test.tsx`; `screens/Calendar.qa.test.tsx` → `Calendar.qa.test.tsx`; `screens/VeinDetailScreen.tsx` → `VeinDetailScreen.tsx`; `screens/VeinDetailScreen.test.tsx` → `VeinDetailScreen.test.tsx`; `screens/VeinDetail.qa.test.tsx` → `VeinDetail.qa.test.tsx`; `components/TradePanel.tsx` → `TradePanel.tsx`; `components/TradePanel.test.tsx` → `TradePanel.test.tsx`; `components/TradePanel.qa.test.tsx` → `TradePanel.qa.test.tsx` |
| `src/features/structure/` | `screens/UnitsScreen.tsx` → `UnitsScreen.tsx`; `screens/UnitsScreen.test.tsx` → `UnitsScreen.test.tsx`; `screens/TracksScreen.tsx` → `TracksScreen.tsx`; `screens/TracksScreen.test.tsx` → `TracksScreen.test.tsx`; `screens/ShiftTypesScreen.tsx` → `ShiftTypesScreen.tsx`; `screens/ShiftTypesScreen.test.tsx` → `ShiftTypesScreen.test.tsx`; `screens/AdminStructure.qa.test.tsx` → `AdminStructure.qa.test.tsx` |
| `src/journeys/` | `components/Frame.test.tsx` → `Frame.test.tsx`; `screens/AC09Journey.qa.test.tsx` → `AC09Journey.qa.test.tsx`; `screens/AccountScreen.test.tsx` → `AccountScreen.test.tsx`; `screens/AccountScreen.qa.test.tsx` → `AccountScreen.qa.test.tsx`; `screens/AdminHomeScreen.test.tsx` → `AdminHomeScreen.test.tsx`; `screens/AdminHome.qa.test.tsx` → `AdminHome.qa.test.tsx`; `screens/Approvals.qa.test.tsx` → `Approvals.qa.test.tsx`; `screens/AuditScreen.test.tsx` → `AuditScreen.test.tsx`; `screens/OpenForMe.test.tsx` → `OpenForMe.test.tsx`; `screens/OpenForMe.qa.test.tsx` → `OpenForMe.qa.test.tsx` |

| Module split | Declaration → target file |
|---|---|
| `api/admin.ts` | `lib/api/types.ts`: SetupStepName, Setup, Unit, UnitChange, Track, ShiftType, PersonDetail, ImportProblem, Role, RoleRef, Permission, Settings, SettingsChange, LineConnect; `lib/api/keys.ts`: adminKeys; `features/setup/api.ts`: stepPages, useSetup, useMarkStep; `lib/api/mutations.ts`: useChange; `lib/api/reference.ts`: useUnits, useTracks, useShiftTypes, withDepth, usePeople, useSettings; `features/structure/api.ts`: useAddUnit, useChangeUnit, useAddTrack, useSaveShiftType; `features/people/api.ts`: maxImportFileBytes, useImportPeople, useInvite, useSetActive, useErasePerson, useAddMembership, useRemoveMembership; `lib/api/files.ts`: base64Of; `features/roles/api.ts`: permissions, roleKey, roleOf, useRoles, useAddRole, useAssignments, useAssign, useUnassign; `features/settings/api.ts`: useSaveSettings, useConnectLine, useDisconnectLine |
| `api/account.ts` | `lib/api/types.ts`: Digest, PersonalData, SetDigest; `features/people/api.ts`: fetchPersonData; `lib/api/files.ts`: exportZone, dataFileName; everything else → `features/account/api.ts` |
| `api/audit.ts` | `lib/api/types.ts`: AuditEvents, AuditEvent; everything else → `features/audit/api.ts` |
| `api/notices.ts` | `lib/api/types.ts`: Notice; `lib/api/keys.ts`: noticeKeys; everything else → `features/home/api.ts` |
| `api/roster.ts` | `lib/api/types.ts`: Roster, RosterPerson, Shift, ShiftChange, ImportedShift, RosterImportResult, RosterProblem; everything else → `features/roster/api.ts` |
| `api/rules.ts` | `lib/api/types.ts`: RuleSettings, Rule, RuleName, RuleSeverity, RuleProfile, RuleChange; everything else → `features/rules/api.ts` |
| `api/veins.ts` | `lib/api/types.ts`: Vein, Veins, VeinDetail, VeinEvent, VeinChange; `lib/api/keys.ts`: veinKeys; `lib/api/veins.ts`: isID, useVein, veinLink, useMyShifts, dayLink, VeinTab; `lib/api/reference.ts`: unitPath; `features/shifts/api.ts`: useUnitShifts |
| `api/trades.ts` | `lib/api/types.ts`: Report, RuleResult, Listing, TradeRequest, Trade, Approval, Decision, Candidate, OpenShift, MyTrades; `lib/api/keys.ts`: tradeKeys; `features/shifts/api.ts`: useTrade, useRelease, useCancelListing, useRequestListing, useWithdrawRequest, usePick; `lib/api/trades.ts`: useApprovals, useOpenShifts, requestable, reportOf, reassignLink; `features/home/api.ts`: useMyTrades; `features/approvals/api.ts`: useDecision, Approve, useApprove, Reject, useReject, NewVacancy, usePostVacancy, useCandidates, Reassign, useReassign, decisionLink; `lib/api/permissions.ts`: holds, holdsAt |

Private helpers of the split modules go with the one declaration that uses
them, except `listed` and `changed` of `api/trades.ts`, which both the
shifts and approvals hooks use: they become exports of
`lib/api/keys.ts` (the codemod adds `export`). `api/trades.ts`'s private
`type Permission` is dropped for the one `lib/api/types.ts` exports.

Files that do not move: `src/components/ui/*` (eight files), `src/test/*`
(eleven helpers; their imports become `@/lib/…` and `@/components/ui/…`),
every `app/` route file (its import becomes `@/features/<f>/<Screen>` or
`@/components/ui/…`; `app/layout.tsx` imports `@/components/ui/Frame` and
`@/lib/Providers`), `e2e/*` and `shots/*` (`shots/fixture.ts` still imports
`../src/test/rules`).

The result, by folder (source files, then tests):

| Folder | Source | Tests |
|---|---|---|
| `features/auth` | `SignInScreen`, `FirstSignInScreen`, `SetPasswordScreen` | 3 |
| `features/home` | `HomeScreen`, `AccountLinks`, `ApprovalsLink`, `MyTrades`, `NextWeek`, `OpenSoon`, `Notices`, `LineBanner`, `api` | 8 |
| `features/account` | `AccountScreen`, `LinkLineScreen`, `api` | 1 |
| `features/shifts` | `VeinListScreen`, `CalendarScreen`, `VeinDetailScreen`, `TradePanel`, `api` | 8 |
| `features/approvals` | `ApprovalsScreen`, `DecisionScreen`, `ReassignScreen`, `VacancyScreen`, `api` | 1 |
| `features/roster` | `RosterScreen`, `RosterImport`, `ShiftEditor`, `RosterExport`, `useRosterParams`, `api` | 7 |
| `features/audit` | `AuditScreen`, `api` | 1 |
| `features/setup` | `AdminHomeScreen`, `api` | 0 (both its tests are journeys) |
| `features/structure` | `UnitsScreen`, `TracksScreen`, `ShiftTypesScreen`, `api` | 4 |
| `features/people` | `PeopleScreen`, `PersonData`, `api` | 4 |
| `features/roles` | `RolesScreen`, `api` | 2 |
| `features/rules` | `RulesScreen`, `RuleForm`, `api` | 4 |
| `features/settings` | `SettingsScreen`, `api` | 2 |
| `journeys` | — | 10 |
| `components/ui` | the eight current files, `AdminPage`, `ErrorMessage`, `Field`, `Frame`, `Loading`, `NextDay`, `NotFoundScreen`, `RuleReport`, `SessionGate`, `ShiftBadge`, `ShiftTimes`, `UnitSelect`, `VeinRow` | 3 |
| `lib` | `api/{client,schema,queries,types,keys,mutations,reference,veins,trades,permissions,files}`, `i18n/{index,format,th.json,en.json}`, `browser`, `Providers`, `useFocusOnError`, `useFocusOnOpen`, `useQueryParams` | 6 (+ `test/boundaries.test.ts`, Task 2) |

Checked against the real imports: the codemod resolves every relative
import of every `.ts` and `.tsx` file in `src`, `app`, `e2e` and `shots`
(static, dynamic and `vi.mock`), routes each named import of a split
module to its new file, and writes `@/…` for any file under `src` outside
the importer's folder. On the result, the boundary rule of B5 passes, and
it caught the one wrong placement of the first draft (`VeinTab`, which
`lib/api/veins.ts`'s `dayLink` needs).

### B3. Shared pieces

| Piece | Used by | Goes to | Why |
|---|---|---|---|
| API client, `ApiError`, `unwrap` (`client.ts`), `schema.ts` | every feature | `lib/api/` | plumbing (product owner) |
| Schema type aliases (`Unit`, `Vein`, `Report`, `Roster`, … 48 of them) | features, `ui`, test helpers | `lib/api/types.ts` | one rule: every `components['schemas'][…]` alias lives there, so `ui` and `src/test` never import a feature for a type. `Org` and `Session` stay in `client.ts`, which declares them |
| Session and organisation queries, sign-in and sign-out (`queries.ts`) | auth, home, account, shifts, roster, audit, roles, `ui` | `lib/api/queries.ts`, whole | they read and change the one session cache every feature reads; splitting sign-in out would gain nothing |
| `useChange` | every feature's mutations | `lib/api/mutations.ts` | a query helper |
| `adminKeys`, `veinKeys`, `tradeKeys`, `noticeKeys`, `listed`, `changed` | several features reload each other's data | `lib/api/keys.ts` | a trade's change reloads the listing views and notices; keys shared, hooks not |
| `useUnits`, `useTracks`, `useShiftTypes`, `usePeople`, `useSettings`, `withDepth`, `unitPath` | 2 to 16 features each | `lib/api/reference.ts` | the organisation's reference data: read everywhere, changed by one feature each (structure, people, settings) |
| `isID`, `useVein`, `useMyShifts`, `veinLink`, `dayLink`, `VeinTab` | home, shifts, approvals, `ui/VeinRow` | `lib/api/veins.ts` | the shared reads and links of a shift |
| `useOpenShifts`, `requestable`, `useApprovals`, `reportOf`, `reassignLink` | home, shifts, approvals | `lib/api/trades.ts` | the dashboard, the listing views and the approvals queue read the same trade data |
| `holds`, `holdsAt` | home, shifts, approvals, audit | `lib/api/permissions.ts` | permission checks on the session |
| `base64Of`, `dataFileName`, `exportZone` | people and roster uploads; account and people downloads | `lib/api/files.ts` | file plumbing |
| `browser.ts`, `i18n/`, `useFocusOnError`, `useFocusOnOpen`, `useQueryParams`, `Providers` | many | `lib/` | plumbing (product owner names i18n and the focus hooks) |
| `ErrorMessage`, `Field`, `Loading`, `Frame`, `SessionGate`, `NotFoundScreen`, `AdminPage` | many | `components/ui/` | no feature knowledge: `Frame` and `SessionGate` read the session through `lib`, `AdminPage` is the setup screens' frame |
| `UnitSelect`, `ShiftBadge`, `ShiftTimes`, `NextDay`, `VeinRow`, `RuleReport` | 2 to 8 features each | `components/ui/` | presentational: props in, markup out, typed by `lib/api/types.ts`; they fetch nothing |

Nothing stays inside one feature behind a public surface: no feature
imports another, not even through an `index.ts` (open question 9).

### B4. Config and script edits

| File | Edit | Task |
|---|---|---|
| `tsconfig.json` | `"paths": { "@/*": ["./src/*"] }`. Next.js reads it; no `baseUrl` | 1 |
| `vitest.config.mts` | `resolve.alias`: `'@'` → `./src` | 1 |
| `eslint.config.mjs` | ignore `src/lib/api/schema.ts` instead of `src/api/schema.ts` (Task 1); the boundary rule (Task 2) | 1, 2 |
| `scripts/api-types.mjs` | writes and checks `src/lib/api/schema.ts`; its messages say so (Task 1). Its input becomes `../../server/adapter/httpapi/openapi.json` when Task 16 moves the contract, and `pnpm gen:api` then rewrites only the generated header line | 1, 16 |
| `scripts/check-theme.mjs` | none: it reads every `.ts`/`.tsx` under `app` and `src` | — |
| `scripts/check-export.mjs`, `next.config.ts`, `playwright*.config.ts`, `.prettierignore` | none (verified: Playwright lists 46 e2e and 44 shots tests, and runs the 46) | — |
| `src/server/internal/httpapi/texts_test.go`, `src/server/cmd/vein-api/vein112_qa_acceptance_test.go` | read `web/src/lib/i18n/<lang>.json` | 1 |
| `src/web/README.md`, `src/deploy/README.md` (line 180) | paths | 1 |
| `.claude/skills/typescript-standards/SKILL.md`, `.claude/skills/frontend-design/SKILL.md` | paths | 18 |

**Path alias:** yes, `@/` for `src/`. Every import that leaves its own
folder is written `@/…`, and only same-folder imports are relative; that is
what lets the boundary rule match strings instead of resolving paths, with
no new package.

### B5. Enforcement: the boundary rule

ESLint's built-in `no-restricted-imports`, one block per folder kind, built
from the feature folders that exist, so a new feature is covered without an
edit (Task 2 gives the code):
- in `src/features/<f>/`: no `../*` (leave the folder only as `@/…`), and
  no `@/features/<g>` for any other feature `<g>`;
- in `src/components/ui/` and `src/test/`: no `../*`, no `@/features/*`;
- in `src/lib/`: no `../*`, no `@/features/*`, no `@/components/*`.
`src/journeys/` and `app/` may import any feature.

**Its test,** `src/test/boundaries.test.ts`, lints one import at a time
through ESLint's Node API with the real config, as if an existing file
held it, and counts `no-restricted-imports` messages: seven imports that
must be refused (feature to feature with and without a subpath, by `../`,
`ui` and `lib` and a test helper to a feature, `lib` to a component) and
seven that must pass. 14 tests, no AC id. Verified: they pass in 7.5 s
alone and in the full suite with a warm-up in `beforeAll`; a cross-feature
import put into `HomeScreen.tsx` fails `pnpm lint`.

### B6. AC-named test titles

857 of the 898 Vitest titles (full names: `describe` and `it`) carry an AC
id, in 64 files, and the 46 Playwright titles in `e2e/` all do. The move
changes no title: test files move whole and only their import lines change.
Verified on the replay: the multiset of `(full name, status)` after Task 1
equals the baseline's, so every AC's count is the same; Task 2 adds the
14 `folder boundaries …` titles, which name no AC.

Where they are, by file after the move (from the `d286317` run; a title
counts once however many ids it names):

| Test file (after Task 1) | AC-named / all | ACs named |
|---|---|---|
| `components/ui/ErrorMessage.test.tsx` | 0 / 8 | — |
| `components/ui/SessionGate.test.tsx` | 6 / 6 | AC-09 |
| `components/ui/UnitSelect.test.tsx` | 2 / 2 | AC-01 |
| `features/account/LinkLineScreen.test.tsx` | 12 / 12 | AC-09 |
| `features/approvals/Approvals.test.tsx` | 41 / 41 | AC-32, AC-33, AC-36, AC-37, AC-38, AC-39, AC-40, AC-52, AC-55 |
| `features/audit/AuditScreen.acceptance.test.tsx` | 7 / 7 | AC-50 |
| `features/auth/FirstSignInScreen.test.tsx` | 5 / 5 | AC-09 |
| `features/auth/SetPasswordScreen.test.tsx` | 11 / 11 | AC-09 |
| `features/auth/SignInScreen.test.tsx` | 0 / 9 | — |
| `features/home/Dashboard.qa.test.tsx` | 9 / 9 | AC-11, AC-18 |
| `features/home/Dashboard.test.tsx` | 5 / 5 | AC-11, AC-18 |
| `features/home/HomeScreen.test.tsx` | 1 / 8 | AC-14 |
| `features/home/LineBanner.qa.test.tsx` | 5 / 5 | AC-10 |
| `features/home/LineBanner.test.tsx` | 4 / 4 | AC-10 |
| `features/home/NoticeDelivery.test.tsx` | 4 / 4 | AC-47, AC-49 |
| `features/home/Notices.qa.test.tsx` | 5 / 5 | AC-14 |
| `features/home/Notices.test.tsx` | 7 / 7 | AC-14 |
| `features/people/People.qa.test.tsx` | 29 / 29 | AC-05 |
| `features/people/PeopleScreen.test.tsx` | 27 / 27 | AC-05 |
| `features/people/PersonData.acceptance.test.tsx` | 2 / 2 | AC-61 |
| `features/people/PersonData.test.tsx` | 12 / 12 | AC-61 |
| `features/roles/Roles.qa.test.tsx` | 22 / 22 | AC-06 |
| `features/roles/RolesScreen.test.tsx` | 17 / 19 | AC-06 |
| `features/roster/Roster.qa.test.tsx` | 9 / 9 | AC-14, AC-57 |
| `features/roster/RosterExport.acceptance.test.tsx` | 1 / 1 | AC-51 |
| `features/roster/RosterExport.test.tsx` | 6 / 6 | AC-51 |
| `features/roster/RosterImport.test.tsx` | 48 / 48 | AC-13, AC-16 |
| `features/roster/RosterImportAC.test.tsx` | 8 / 8 | AC-13, AC-16 |
| `features/roster/RosterManage.qa.test.tsx` | 70 / 70 | AC-14, AC-15 |
| `features/roster/RosterManage.test.tsx` | 17 / 17 | AC-14, AC-15, AC-57 |
| `features/roster/RosterScreen.test.tsx` | 19 / 19 | AC-14, AC-57 |
| `features/rules/RuleForm.acceptance.test.tsx` | 15 / 15 | AC-43 |
| `features/rules/RuleForm.test.tsx` | 28 / 28 | AC-43 |
| `features/rules/Rules.qa.test.tsx` | 7 / 7 | AC-07, AC-43, AC-44 |
| `features/rules/RulesScreen.test.tsx` | 11 / 11 | AC-07, AC-43, AC-44 |
| `features/settings/Settings.qa.test.tsx` | 23 / 23 | AC-08 |
| `features/settings/SettingsScreen.test.tsx` | 13 / 13 | AC-08 |
| `features/shifts/Calendar.qa.test.tsx` | 32 / 32 | AC-11, AC-19, AC-57 |
| `features/shifts/CalendarScreen.test.tsx` | 7 / 7 | AC-11, AC-19, AC-57 |
| `features/shifts/TradePanel.qa.test.tsx` | 20 / 20 | AC-21, AC-25, AC-26, AC-27, AC-28, AC-29, AC-30, AC-41, AC-52 |
| `features/shifts/TradePanel.test.tsx` | 37 / 37 | AC-21, AC-25, AC-26, AC-27, AC-28, AC-29, AC-30, AC-40, AC-41, AC-52 |
| `features/shifts/VeinDetail.qa.test.tsx` | 18 / 18 | AC-11, AC-21, AC-57 |
| `features/shifts/VeinDetailScreen.test.tsx` | 8 / 8 | AC-11, AC-21, AC-57 |
| `features/shifts/VeinList.qa.test.tsx` | 13 / 13 | AC-11, AC-20, AC-57 |
| `features/shifts/VeinListScreen.test.tsx` | 7 / 7 | AC-11, AC-20, AC-57 |
| `features/structure/AdminStructure.qa.test.tsx` | 26 / 26 | AC-01, AC-02, AC-03, AC-04 |
| `features/structure/ShiftTypesScreen.test.tsx` | 6 / 6 | AC-04 |
| `features/structure/TracksScreen.test.tsx` | 4 / 4 | AC-03 |
| `features/structure/UnitsScreen.test.tsx` | 5 / 5 | AC-01, AC-02 |
| `journeys/AC09Journey.qa.test.tsx` | 11 / 11 | AC-09 |
| `journeys/AccountScreen.qa.test.tsx` | 8 / 8 | AC-47, AC-49, AC-61 |
| `journeys/AccountScreen.test.tsx` | 14 / 14 | AC-49, AC-61 |
| `journeys/AdminHome.qa.test.tsx` | 21 / 21 | AC-07, AC-08 |
| `journeys/AdminHomeScreen.test.tsx` | 4 / 4 | AC-07 |
| `journeys/Approvals.qa.test.tsx` | 20 / 20 | AC-32, AC-33, AC-36, AC-37, AC-38, AC-39, AC-40, AC-55 |
| `journeys/AuditScreen.test.tsx` | 17 / 17 | AC-50 |
| `journeys/Frame.test.tsx` | 1 / 6 | AC-08 |
| `journeys/OpenForMe.qa.test.tsx` | 15 / 17 | AC-18, AC-19, AC-20, AC-25 |
| `journeys/OpenForMe.test.tsx` | 35 / 35 | AC-11, AC-18, AC-19, AC-20, AC-25, AC-27, AC-28, AC-33, AC-40 |
| `lib/api/client.test.ts` | 0 / 5 | — |
| `lib/api/trades.test.ts` | 2 / 2 | AC-38 |
| `lib/browser.test.ts` | 3 / 3 | AC-13, AC-61 |
| `lib/i18n/format.test.ts` | 13 / 13 | AC-11, AC-57 |
| `lib/i18n/index.test.ts` | 2 / 5 | AC-08 |

## Part C — Tasks and tickets

Every task is an **enabler**: it delivers no AC and defers none, so no AC
changes status and the M1 story review stays valid. Each leaves every check
green: `gofmt -l .` empty, `go vet ./...`, `go test -race -count=1 ./...`;
`pnpm format:check`, `typecheck`, `lint`, `check:api`, `test`, `build`, and
`test:e2e` for the web tasks; and `ac_coverage.py` over the whole story with
the same per-AC counts (see "Proof of no change").

| Task | Title | Goal | Depends on | Size |
|---|---|---|---|---|
| 1 | Move the web app into feature folders | Every web file in its feature, `components/ui` or `lib`, by the verified codemod, with the `@/` alias | — | M (189 files, 132 renames, mechanical) |
| 2 | Enforce the feature boundaries | ESLint refuses a feature importing another; its test | 1 | S |
| 3 | Add the platform layer, the unit of work and the architecture test | `platform/db`, `platform/testdb`, `core/tenant`, `adapter/postgres`, `core/app`, `internal/wiring`, the architecture test; old code untouched but for import paths | — | M (mechanical paths) |
| 4 | Move names and datefmt to core | `core/shared/names`, `core/shared/datefmt` | 3 | S |
| 5 | Split org and move eligibility to core | The pattern of A2 on its first context, end to end | 4 | L |
| 6 | Split track and shift types | `core/track`, `core/shifttype` and their stores | 5 | M |
| 7 | Split people | `core/people` and its store; eligibility's PostgreSQL tests' home | 6 | M |
| 8 | Split RBAC | `core/rbac` and its store | 7 | M |
| 9 | Split audit and notices | `core/audit`, `core/notice` and their stores | 8 | M |
| 10 | Split rosters | `core/roster` and its store | 9 | L |
| 11 | Split the rule engine | `core/rules`, its `Checker` over ports, and its store | 10 | M |
| 12 | Split sign-in and LINE | `core/auth`, `core/line`, their stores, and `adapter/line` | 11 | M |
| 13 | Split trading | `core/trade` over ten ports, and its store | 12 | XL (open question 4) |
| 14 | Split the notifier and PDPA | `core/notify`, `core/pdpa`, their loops over the unit of work, their stores | 13 | M |
| 15 | Split the spreadsheets into core and adapter/excel | The matching in core, `.xlsx` in `adapter/excel` behind ports | 14 | M |
| 16 | Move the HTTP adapter onto the services | `adapter/httpapi`, the request's transaction from the unit of work, every handler on `App` | 15 | L |
| 17 | Make cmd/vein-api the composition root and close the legacy list | `create-org` and the loops on the services; nothing left in `legacy` | 16 | S |
| 18 | Update the docs | READMEs, skills, AGENTS.md, the wiki | 2, 17 | S |

**Order.** Tasks 1–2 (web) and 3–17 (server) are independent; run them in
the table's order, one at a time. Within the server, the order is the
product owner's, leaves upward, with two adjustments the import graph
forces: `eligibility` moves with `org` (Task 5), because `track` imports it
and a moved package may not import an unmoved one; and `line`, which the
order did not place, moves with `auth` (Task 12), before `notify`, which
needs its `Messenger` port. For size, `track`/`shifttype`, `people`, `rbac`
and `audit`/`notice` are four tickets rather than two.

**Ticket front matter** (open question 2): `story:` the M1 story, `plan:`
this file and the task, `acs: []`, `deferred: []`, `depends_on:` as above.
CI's coverage step passes every done ticket with `--ticket`, which the
script resolves among the M1 story's tickets only, so a ticket naming no
story or another would fail CI once done; an enabler of the M1 story
changes no AC's status.

## File structure

**`src/server` after Task 17** (each `<ctx>` is one of `org`, `track`,
`shifttype`, `people`, `rbac`, `audit`, `notice`, `roster`, `rules`, `auth`,
`line`, `trade`, `notify`, `pdpa`):

```
cmd/vein-api/                 composition root: config, wiring.New, adapters, loops
core/
  tenant/                     Tx, UnitOfWork, ErrNotFound, CheckID; tenanttest/ (fakes)
  app/                        Services: the use cases the driving adapters call
  shared/names/, shared/datefmt/
  eligibility/                pure
  <ctx>/                      models, rules, Service, Store and the ports it calls
  spreadsheet/, staffimport/, rosterimport/, rosterexport/   matching and ports
adapter/
  postgres/                   UnitOfWork, PGX
  postgres/<ctx>/             Store (and Directory) over SQL; <ctx>test/ facade
  postgres/eligibility/       eligibility's PostgreSQL tests (no production code)
  httpapi/                    the JSON API, openapi.json, the app's files
  line/                       LINE Login and Messaging clients; linetest/
  excel/, excel/sheet/        .xlsx reading and writing
platform/
  db/                         pools, InOrg, Tx, InSavepoint, migrations/, the tenant guard
  testdb/
internal/
  wiring/                     New(pool) *app.Services
  architecture/               the architecture test
```

**`src/web` after Task 2:**

```
app/                          route files only: each renders one feature screen
src/
  features/<feature>/         screens, components, api.ts, tests (B1, B2)
  components/ui/              shared presentational pieces and the frame
  lib/                        api/ (client, schema, types, keys, queries, …), i18n/, browser, hooks
  journeys/                   tests across features
  test/                       test helpers; boundaries.test.ts
```

| New or changed file | Responsibility | Task |
|---|---|---|
| `src/web/tsconfig.json`, `vitest.config.mts` | the `@/` alias | 1 |
| `src/web/eslint.config.mjs`, `src/web/src/test/boundaries.test.ts` | the boundary rule and its test | 1, 2 |
| `src/web/scripts/api-types.mjs` | writes `src/lib/api/schema.ts`; reads `adapter/httpapi/openapi.json` | 1, 16 |
| `src/server/core/tenant/{tenant,ids}.go`, `tenanttest/tenanttest.go` | the transaction and unit-of-work ports, ID checks, fakes | 3 |
| `src/server/platform/db/{tx,ids,db}.go` | `db.Tx`; `CheckID` and `ErrNotFound` from `core/tenant`; `InOrg` passes a `*Tx` | 3 |
| `src/server/adapter/postgres/postgres.go` | `UnitOfWork`, `PGX` | 3 |
| `src/server/core/app/app.go`, `internal/wiring/wiring.go` | the services and their wiring, one line per context per task | 3–15 |
| `src/server/internal/architecture/architecture_test.go` | the layers; `legacy` shrinks each task | 3–17 |
| `src/server/core/<ctx>/*.go`, `adapter/postgres/<ctx>/*.go`, `…/<ctx>test/<ctx>test.go` | one context each | 5–15 |
| `src/server/adapter/httpapi/*` | the HTTP adapter on `App` | 16 |
| `src/server/cmd/vein-api/{main,createorg}.go` | wiring, the unit of work, the loops | 5, 14, 17 |
| `src/server/README.md`, `src/web/README.md`, `.claude/skills/*`, `AGENTS.md`, `docs/wiki/architecture.md`, `docs/wiki/log.md` | docs | 18 |

## Tasks

Commands run in `src/server` or `src/web` as each step says. Save the tools
this plan gives (`web-map.mjs`, `web-move.mjs`, `go-reroute.py`,
`gocmp.py`) in a directory outside the repository, here `$TOOLS`; they are
not committed. Each commit subject starts with the task's ticket id.

### Task 1: Move the web app into feature folders

**Goal:** every file of `src/web/src` sits in its feature, in
`components/ui` or in `lib` (B1–B3), imports leaving a folder are `@/…`, and
every check and test title is as before.

**Risk:** a large mechanical diff (189 files: 132 renames, 15 new split
modules); a symbol routed to the wrong module. Both are caught by
`typecheck`, and the boundary rule (Task 2) catches a misplaced shared
piece, as it caught `VeinTab`. Behaviour: none changes; the build, the
e2e suite and every Vitest title prove it.

- [ ] **Step 1: Record the baseline**, in `src/web`:

```sh
pnpm test:json && cp test-results/vitest.json /tmp/vitest-before.json
pnpm build && pnpm test:e2e && cp test-results/playwright.json /tmp/playwright-before.json
```

- [ ] **Step 2: Save the map and the codemod** in `$TOOLS`.

`$TOOLS/web-map.mjs` (B2's tables are generated from it):

```js
// The file-by-file mapping of the feature-folder move (plan 2026-10-15,
// Part B). MOVES moves a whole file; SPLITS sends each top-level declaration
// of a module to the file named for it (default: the module's `*` entry);
// SHARED names private helpers that several parts use and that are imported
// from one place instead of copied.
const f = (feature, file) => `src/features/${feature}/${file}`;
const ui = (file) => `src/components/ui/${file}`;
const lib = (file) => `src/lib/${file}`;
const journey = (file) => `src/journeys/${file}`;

export const MOVES = {
  // lib: the API client, the generated types, session queries, i18n, browser, hooks
  'src/api/client.ts': lib('api/client.ts'),
  'src/api/client.test.ts': lib('api/client.test.ts'),
  'src/api/schema.ts': lib('api/schema.ts'),
  'src/api/queries.ts': lib('api/queries.ts'),
  'src/api/trades.test.ts': lib('api/trades.test.ts'),
  'src/browser.ts': lib('browser.ts'),
  'src/browser.test.ts': lib('browser.test.ts'),
  'src/i18n/index.ts': lib('i18n/index.ts'),
  'src/i18n/index.test.ts': lib('i18n/index.test.ts'),
  'src/i18n/format.ts': lib('i18n/format.ts'),
  'src/i18n/format.test.ts': lib('i18n/format.test.ts'),
  'src/i18n/en.json': lib('i18n/en.json'),
  'src/i18n/th.json': lib('i18n/th.json'),
  'src/components/Providers.tsx': lib('Providers.tsx'),
  'src/components/useFocusOnError.ts': lib('useFocusOnError.ts'),
  'src/components/useFocusOnOpen.ts': lib('useFocusOnOpen.ts'),
  'src/screens/useQueryParams.ts': lib('useQueryParams.ts'),
  // components/ui: shared presentational pieces and the app's frame
  'src/components/AdminPage.tsx': ui('AdminPage.tsx'),
  'src/components/ErrorMessage.tsx': ui('ErrorMessage.tsx'),
  'src/components/ErrorMessage.test.tsx': ui('ErrorMessage.test.tsx'),
  'src/components/Field.tsx': ui('Field.tsx'),
  'src/components/Frame.tsx': ui('Frame.tsx'),
  'src/components/Loading.tsx': ui('Loading.tsx'),
  'src/components/NextDay.tsx': ui('NextDay.tsx'),
  'src/components/RuleReport.tsx': ui('RuleReport.tsx'),
  'src/components/SessionGate.tsx': ui('SessionGate.tsx'),
  'src/components/SessionGate.test.tsx': ui('SessionGate.test.tsx'),
  'src/components/ShiftBadge.tsx': ui('ShiftBadge.tsx'),
  'src/components/ShiftTimes.tsx': ui('ShiftTimes.tsx'),
  'src/components/UnitSelect.tsx': ui('UnitSelect.tsx'),
  'src/components/UnitSelect.test.tsx': ui('UnitSelect.test.tsx'),
  'src/components/VeinRow.tsx': ui('VeinRow.tsx'),
  'src/screens/NotFoundScreen.tsx': ui('NotFoundScreen.tsx'),
  // auth
  'src/screens/SignInScreen.tsx': f('auth', 'SignInScreen.tsx'),
  'src/screens/SignInScreen.test.tsx': f('auth', 'SignInScreen.test.tsx'),
  'src/screens/FirstSignInScreen.tsx': f('auth', 'FirstSignInScreen.tsx'),
  'src/screens/FirstSignInScreen.test.tsx': f('auth', 'FirstSignInScreen.test.tsx'),
  'src/screens/SetPasswordScreen.tsx': f('auth', 'SetPasswordScreen.tsx'),
  'src/screens/SetPasswordScreen.test.tsx': f('auth', 'SetPasswordScreen.test.tsx'),
  // home
  'src/screens/HomeScreen.tsx': f('home', 'HomeScreen.tsx'),
  'src/screens/HomeScreen.test.tsx': f('home', 'HomeScreen.test.tsx'),
  'src/screens/Dashboard.test.tsx': f('home', 'Dashboard.test.tsx'),
  'src/screens/Dashboard.qa.test.tsx': f('home', 'Dashboard.qa.test.tsx'),
  'src/components/AccountLinks.tsx': f('home', 'AccountLinks.tsx'),
  'src/components/ApprovalsLink.tsx': f('home', 'ApprovalsLink.tsx'),
  'src/components/MyTrades.tsx': f('home', 'MyTrades.tsx'),
  'src/components/NextWeek.tsx': f('home', 'NextWeek.tsx'),
  'src/components/OpenSoon.tsx': f('home', 'OpenSoon.tsx'),
  'src/components/Notices.tsx': f('home', 'Notices.tsx'),
  'src/components/Notices.test.tsx': f('home', 'Notices.test.tsx'),
  'src/components/Notices.qa.test.tsx': f('home', 'Notices.qa.test.tsx'),
  'src/components/NoticeDelivery.test.tsx': f('home', 'NoticeDelivery.test.tsx'),
  'src/components/LineBanner.tsx': f('home', 'LineBanner.tsx'),
  'src/components/LineBanner.test.tsx': f('home', 'LineBanner.test.tsx'),
  'src/components/LineBanner.qa.test.tsx': f('home', 'LineBanner.qa.test.tsx'),
  // account
  'src/screens/AccountScreen.tsx': f('account', 'AccountScreen.tsx'),
  'src/screens/LinkLineScreen.tsx': f('account', 'LinkLineScreen.tsx'),
  'src/screens/LinkLineScreen.test.tsx': f('account', 'LinkLineScreen.test.tsx'),
  // shifts
  'src/screens/VeinListScreen.tsx': f('shifts', 'VeinListScreen.tsx'),
  'src/screens/VeinListScreen.test.tsx': f('shifts', 'VeinListScreen.test.tsx'),
  'src/screens/VeinList.qa.test.tsx': f('shifts', 'VeinList.qa.test.tsx'),
  'src/screens/CalendarScreen.tsx': f('shifts', 'CalendarScreen.tsx'),
  'src/screens/CalendarScreen.test.tsx': f('shifts', 'CalendarScreen.test.tsx'),
  'src/screens/Calendar.qa.test.tsx': f('shifts', 'Calendar.qa.test.tsx'),
  'src/screens/VeinDetailScreen.tsx': f('shifts', 'VeinDetailScreen.tsx'),
  'src/screens/VeinDetailScreen.test.tsx': f('shifts', 'VeinDetailScreen.test.tsx'),
  'src/screens/VeinDetail.qa.test.tsx': f('shifts', 'VeinDetail.qa.test.tsx'),
  'src/components/TradePanel.tsx': f('shifts', 'TradePanel.tsx'),
  'src/components/TradePanel.test.tsx': f('shifts', 'TradePanel.test.tsx'),
  'src/components/TradePanel.qa.test.tsx': f('shifts', 'TradePanel.qa.test.tsx'),
  // approvals
  'src/screens/ApprovalsScreen.tsx': f('approvals', 'ApprovalsScreen.tsx'),
  'src/screens/Approvals.test.tsx': f('approvals', 'Approvals.test.tsx'),
  'src/screens/DecisionScreen.tsx': f('approvals', 'DecisionScreen.tsx'),
  'src/screens/ReassignScreen.tsx': f('approvals', 'ReassignScreen.tsx'),
  'src/screens/VacancyScreen.tsx': f('approvals', 'VacancyScreen.tsx'),
  // roster
  'src/screens/RosterScreen.tsx': f('roster', 'RosterScreen.tsx'),
  'src/screens/RosterScreen.test.tsx': f('roster', 'RosterScreen.test.tsx'),
  'src/screens/Roster.qa.test.tsx': f('roster', 'Roster.qa.test.tsx'),
  'src/screens/RosterImport.tsx': f('roster', 'RosterImport.tsx'),
  'src/screens/RosterImport.test.tsx': f('roster', 'RosterImport.test.tsx'),
  'src/screens/RosterImportAC.test.tsx': f('roster', 'RosterImportAC.test.tsx'),
  'src/screens/RosterManage.test.tsx': f('roster', 'RosterManage.test.tsx'),
  'src/screens/RosterManage.qa.test.tsx': f('roster', 'RosterManage.qa.test.tsx'),
  'src/screens/ShiftEditor.tsx': f('roster', 'ShiftEditor.tsx'),
  'src/screens/useRosterParams.ts': f('roster', 'useRosterParams.ts'),
  'src/components/RosterExport.tsx': f('roster', 'RosterExport.tsx'),
  'src/components/RosterExport.test.tsx': f('roster', 'RosterExport.test.tsx'),
  'src/components/RosterExport.acceptance.test.tsx': f('roster', 'RosterExport.acceptance.test.tsx'),
  // audit
  'src/screens/AuditScreen.tsx': f('audit', 'AuditScreen.tsx'),
  'src/screens/AuditScreen.acceptance.test.tsx': f('audit', 'AuditScreen.acceptance.test.tsx'),
  // setup
  'src/screens/AdminHomeScreen.tsx': f('setup', 'AdminHomeScreen.tsx'),
  // structure
  'src/screens/UnitsScreen.tsx': f('structure', 'UnitsScreen.tsx'),
  'src/screens/UnitsScreen.test.tsx': f('structure', 'UnitsScreen.test.tsx'),
  'src/screens/TracksScreen.tsx': f('structure', 'TracksScreen.tsx'),
  'src/screens/TracksScreen.test.tsx': f('structure', 'TracksScreen.test.tsx'),
  'src/screens/ShiftTypesScreen.tsx': f('structure', 'ShiftTypesScreen.tsx'),
  'src/screens/ShiftTypesScreen.test.tsx': f('structure', 'ShiftTypesScreen.test.tsx'),
  'src/screens/AdminStructure.qa.test.tsx': f('structure', 'AdminStructure.qa.test.tsx'),
  // people
  'src/screens/PeopleScreen.tsx': f('people', 'PeopleScreen.tsx'),
  'src/screens/PeopleScreen.test.tsx': f('people', 'PeopleScreen.test.tsx'),
  'src/screens/People.qa.test.tsx': f('people', 'People.qa.test.tsx'),
  'src/screens/PersonData.test.tsx': f('people', 'PersonData.test.tsx'),
  'src/screens/PersonData.acceptance.test.tsx': f('people', 'PersonData.acceptance.test.tsx'),
  'src/components/PersonData.tsx': f('people', 'PersonData.tsx'),
  // roles
  'src/screens/RolesScreen.tsx': f('roles', 'RolesScreen.tsx'),
  'src/screens/RolesScreen.test.tsx': f('roles', 'RolesScreen.test.tsx'),
  'src/screens/Roles.qa.test.tsx': f('roles', 'Roles.qa.test.tsx'),
  // rules
  'src/screens/RulesScreen.tsx': f('rules', 'RulesScreen.tsx'),
  'src/screens/RulesScreen.test.tsx': f('rules', 'RulesScreen.test.tsx'),
  'src/screens/Rules.qa.test.tsx': f('rules', 'Rules.qa.test.tsx'),
  'src/screens/RuleForm.tsx': f('rules', 'RuleForm.tsx'),
  'src/screens/RuleForm.test.tsx': f('rules', 'RuleForm.test.tsx'),
  'src/screens/RuleForm.acceptance.test.tsx': f('rules', 'RuleForm.acceptance.test.tsx'),
  // settings
  'src/screens/SettingsScreen.tsx': f('settings', 'SettingsScreen.tsx'),
  'src/screens/SettingsScreen.test.tsx': f('settings', 'SettingsScreen.test.tsx'),
  'src/screens/Settings.qa.test.tsx': f('settings', 'Settings.qa.test.tsx'),
  // journeys: tests that render screens of two features
  'src/components/Frame.test.tsx': journey('Frame.test.tsx'),
  'src/screens/AC09Journey.qa.test.tsx': journey('AC09Journey.qa.test.tsx'),
  'src/screens/AccountScreen.test.tsx': journey('AccountScreen.test.tsx'),
  'src/screens/AccountScreen.qa.test.tsx': journey('AccountScreen.qa.test.tsx'),
  'src/screens/AdminHomeScreen.test.tsx': journey('AdminHomeScreen.test.tsx'),
  'src/screens/AdminHome.qa.test.tsx': journey('AdminHome.qa.test.tsx'),
  'src/screens/Approvals.qa.test.tsx': journey('Approvals.qa.test.tsx'),
  'src/screens/AuditScreen.test.tsx': journey('AuditScreen.test.tsx'),
  'src/screens/OpenForMe.test.tsx': journey('OpenForMe.test.tsx'),
  'src/screens/OpenForMe.qa.test.tsx': journey('OpenForMe.qa.test.tsx'),
};

const types = lib('api/types.ts');
const keys = lib('api/keys.ts');
const reference = lib('api/reference.ts');
const veins = lib('api/veins.ts');
const trades = lib('api/trades.ts');
const permissions = lib('api/permissions.ts');
const files = lib('api/files.ts');
const mutations = lib('api/mutations.ts');

export const SPLITS = {
  'src/api/admin.ts': {
    '*': null,
    SetupStepName: types, Setup: types, Unit: types, UnitChange: types, Track: types,
    ShiftType: types, PersonDetail: types, ImportProblem: types, Role: types, RoleRef: types,
    Permission: types, Settings: types, SettingsChange: types, LineConnect: types,
    adminKeys: keys,
    stepPages: f('setup', 'api.ts'), useSetup: f('setup', 'api.ts'), useMarkStep: f('setup', 'api.ts'),
    useChange: mutations,
    useUnits: reference, useTracks: reference, useShiftTypes: reference, withDepth: reference,
    usePeople: reference, useSettings: reference,
    useAddUnit: f('structure', 'api.ts'), useChangeUnit: f('structure', 'api.ts'),
    useAddTrack: f('structure', 'api.ts'), useSaveShiftType: f('structure', 'api.ts'),
    maxImportFileBytes: f('people', 'api.ts'), useImportPeople: f('people', 'api.ts'),
    useInvite: f('people', 'api.ts'), useSetActive: f('people', 'api.ts'),
    useErasePerson: f('people', 'api.ts'), useAddMembership: f('people', 'api.ts'),
    useRemoveMembership: f('people', 'api.ts'),
    base64Of: files,
    permissions: f('roles', 'api.ts'), roleKey: f('roles', 'api.ts'), roleOf: f('roles', 'api.ts'),
    useRoles: f('roles', 'api.ts'), useAddRole: f('roles', 'api.ts'),
    useAssignments: f('roles', 'api.ts'), useAssign: f('roles', 'api.ts'), useUnassign: f('roles', 'api.ts'),
    useSaveSettings: f('settings', 'api.ts'), useConnectLine: f('settings', 'api.ts'),
    useDisconnectLine: f('settings', 'api.ts'),
  },
  'src/api/account.ts': {
    '*': f('account', 'api.ts'),
    Digest: types, PersonalData: types, SetDigest: types,
    fetchPersonData: f('people', 'api.ts'),
    exportZone: files, dataFileName: files,
  },
  'src/api/audit.ts': { '*': f('audit', 'api.ts'), AuditEvents: types, AuditEvent: types },
  'src/api/notices.ts': { '*': f('home', 'api.ts'), Notice: types, noticeKeys: keys },
  'src/api/roster.ts': {
    '*': f('roster', 'api.ts'),
    Roster: types, RosterPerson: types, Shift: types, ShiftChange: types, ImportedShift: types,
    RosterImportResult: types, RosterProblem: types,
  },
  'src/api/rules.ts': {
    '*': f('rules', 'api.ts'),
    RuleSettings: types, Rule: types, RuleName: types, RuleSeverity: types, RuleProfile: types,
    RuleChange: types,
  },
  'src/api/veins.ts': {
    '*': null,
    Vein: types, Veins: types, VeinDetail: types, VeinEvent: types, VeinChange: types,
    veinKeys: keys,
    isID: veins, useVein: veins, veinLink: veins, useMyShifts: veins, dayLink: veins,
    unitPath: reference,
    useUnitShifts: f('shifts', 'api.ts'), VeinTab: veins,
  },
  'src/api/trades.ts': {
    '*': null,
    Report: types, RuleResult: types, Listing: types, TradeRequest: types, Trade: types,
    Approval: types, Decision: types, Candidate: types, OpenShift: types, MyTrades: types,
    tradeKeys: keys,
    useTrade: f('shifts', 'api.ts'), useRelease: f('shifts', 'api.ts'),
    useCancelListing: f('shifts', 'api.ts'), useRequestListing: f('shifts', 'api.ts'),
    useWithdrawRequest: f('shifts', 'api.ts'), usePick: f('shifts', 'api.ts'),
    useApprovals: trades, useOpenShifts: trades, requestable: trades, reportOf: trades,
    reassignLink: trades,
    useMyTrades: f('home', 'api.ts'),
    useDecision: f('approvals', 'api.ts'), Approve: f('approvals', 'api.ts'),
    useApprove: f('approvals', 'api.ts'), Reject: f('approvals', 'api.ts'),
    useReject: f('approvals', 'api.ts'), NewVacancy: f('approvals', 'api.ts'),
    usePostVacancy: f('approvals', 'api.ts'), useCandidates: f('approvals', 'api.ts'),
    Reassign: f('approvals', 'api.ts'), useReassign: f('approvals', 'api.ts'),
    decisionLink: f('approvals', 'api.ts'),
    holds: permissions, holdsAt: permissions,
  },
};

// Private declarations that duplicate an exported one elsewhere: the part
// imports the named export instead of keeping a copy.
export const ALIASES = {
  'src/api/trades.ts': { Permission: types },
};

// Private helpers several parts need: exported from one file, imported by the others.
export const SHARED = {
  'src/api/trades.ts': { listed: keys, changed: keys },
};
```

`$TOOLS/web-move.mjs`:

```js
// Moves src/web into feature folders (plan 2026-10-15, Part B):
//   node web-move.mjs <src/web> <web-map.mjs>
// Moves each file MOVES names, splits each module SPLITS names by its
// top-level declarations, and rewrites every import in src, app, e2e and
// shots: '@/…' for a file under src outside the importer's folder, './…'
// within it. Prints what it did; exits 1 on anything it cannot place.
import fs from 'node:fs';
import path from 'node:path';
import { createRequire } from 'node:module';
import { pathToFileURL } from 'node:url';

const root = path.resolve(process.argv[2]);
const { MOVES, SPLITS, ALIASES, SHARED } = await import(pathToFileURL(path.resolve(process.argv[3])).href);
const ts = createRequire(path.join(root, 'package.json'))('typescript');
const posix = (p) => p.split(path.sep).join('/');
const fail = (msg) => { console.error('web-move: ' + msg); process.exitCode = 1; };

// Every source file the move reads, by its path from root.
const all = [];
for (const dir of ['src', 'app', 'e2e', 'shots']) {
  for (const entry of fs.readdirSync(path.join(root, dir), { recursive: true })) {
    const rel = posix(path.join(dir, entry));
    if (/\.(ts|tsx|mts|json|css)$/.test(rel) && fs.statSync(path.join(root, rel)).isFile()) all.push(rel);
  }
}
const code = all.filter((p) => /\.(ts|tsx|mts)$/.test(p));
const text = Object.fromEntries(code.map((p) => [p, fs.readFileSync(path.join(root, p), 'utf8')]));

// Every file outside src/components/ui and src/test must be placed.
for (const p of all) {
  const placed = MOVES[p] || SPLITS[p];
  const stays = p.startsWith('src/components/ui/') || p.startsWith('src/test/') || !p.startsWith('src/');
  if (!placed && !stays) fail(`no place for ${p}`);
}

const newPathOf = (p) => MOVES[p] ?? p;
const parse = (p, t) => ts.createSourceFile(p, t, ts.ScriptTarget.Latest, true, p.endsWith('x') ? ts.ScriptKind.TSX : ts.ScriptKind.TS);

function resolveSpec(from, spec) {
  if (!spec.startsWith('.')) return null;
  const base = posix(path.normalize(path.join(path.dirname(from), spec)));
  for (const ext of ['', '.ts', '.tsx', '/index.ts', '/index.tsx']) {
    if (all.includes(base + ext)) return base + ext;
  }
  fail(`${from}: cannot resolve ${spec}`);
  return null;
}

function specFor(fromNew, toNew) {
  const keepExt = /\.(json|css)$/.test(toNew);
  let target = keepExt ? toNew : toNew.replace(/\.(ts|tsx|mts)$/, '');
  if (target.endsWith('/index')) target = target.slice(0, -'/index'.length);
  if (toNew.startsWith('src/') && fromNew.startsWith('src/') && path.dirname(fromNew) !== path.dirname(toNew)) {
    return '@/' + target.slice('src/'.length);
  }
  if (toNew.startsWith('src/') && !fromNew.startsWith('src/') && (fromNew.startsWith('app/'))) {
    return '@/' + target.slice('src/'.length);
  }
  let rel = posix(path.relative(path.dirname(fromNew), target));
  if (!rel.startsWith('.')) rel = './' + rel;
  if (target.endsWith('/index') === false && rel.endsWith('/index')) rel = rel.slice(0, -6);
  return rel;
}

// Names each top-level statement declares.
function declared(stmt) {
  if (ts.isFunctionDeclaration(stmt) || ts.isClassDeclaration(stmt) || ts.isTypeAliasDeclaration(stmt) ||
      ts.isInterfaceDeclaration(stmt) || ts.isEnumDeclaration(stmt)) return stmt.name ? [stmt.name.text] : [];
  if (ts.isVariableStatement(stmt)) return stmt.declarationList.declarations.flatMap((d) => ts.isIdentifier(d.name) ? [d.name.text] : []);
  return [];
}
const exported = (stmt) => (ts.getCombinedModifierFlags?.(stmt) ?? 0) & ts.ModifierFlags.Export || stmt.modifiers?.some((m) => m.kind === ts.SyntaxKind.ExportKeyword);
function identifiers(node, out = new Set()) {
  if (ts.isIdentifier(node)) out.add(node.text);
  ts.forEachChild(node, (c) => {
    identifiers(c, out);
  });
  return out;
}

// --- Split the modules: symbol -> new file, and the parts' contents.
const symbolHome = {}; // `${module}#${name}` -> new file
const parts = {}; // new file -> { stmts: [{text, module, uses}], imports: Map }
for (const [mod, table] of Object.entries(SPLITS)) {
  const sf = parse(mod, text[mod]);
  const stmts = sf.statements.filter((s) => !ts.isImportDeclaration(s));
  const names = new Map(); // name -> stmt
  for (const s of stmts) for (const n of declared(s)) names.set(n, s);
  const homeOf = new Map(); // stmt -> [files]
  for (const s of stmts) {
    const ns = declared(s);
    if (ns.length !== 1) { fail(`${mod}: a statement declares ${ns.length} names`); continue; }
    const n = ns[0];
    if (exported(s)) {
      const to = table[n] ?? table['*'];
      if (!to) { fail(`${mod}: no place for export ${n}`); continue; }
      homeOf.set(s, [to]);
      symbolHome[`${mod}#${n}`] = to;
    }
  }
  // Private helpers go where their users go; shared ones to SHARED's file.
  let changed = true;
  while (changed) {
    changed = false;
    for (const s of stmts) {
      if (homeOf.has(s)) continue;
      const n = declared(s)[0];
      if (ALIASES[mod]?.[n]) { homeOf.set(s, []); continue; }
      if (SHARED[mod]?.[n]) { homeOf.set(s, [SHARED[mod][n]]); symbolHome[`${mod}#${n}`] = SHARED[mod][n]; continue; }
      const users = new Set();
      for (const [u, files] of homeOf) if (u !== s && identifiers(u).has(n)) files.forEach((x) => users.add(x));
      if (users.size === 0) continue;
      if (users.size > 1) { fail(`${mod}: private ${n} is used by ${[...users].join(', ')}; list it in SHARED`); homeOf.set(s, [...users].slice(0, 1)); continue; }
      homeOf.set(s, [...users]);
      symbolHome[`${mod}#${n}`] = [...users][0];
      changed = true;
    }
  }
  for (const s of stmts) {
    if (!homeOf.has(s)) { fail(`${mod}: ${declared(s)[0]} is used by nothing`); continue; }
    for (const to of homeOf.get(s)) {
      parts[to] ??= { stmts: [], from: new Set() };
      let t = text[mod].slice(s.getFullStart(), s.getEnd()).replace(/^\s*\n/, '');
      const n = declared(s)[0];
      if (SHARED[mod]?.[n] && !exported(s)) t = t.replace(/^((?:\s*\/\/[^\n]*\n)*\s*)(const|function|type|let)\b/, '$1export $2');
      parts[to].stmts.push({ text: t, module: mod, node: s, uses: identifiers(s) });
      parts[to].from.add(mod);
    }
  }
  for (const [n, to] of Object.entries(ALIASES[mod] ?? {})) symbolHome[`${mod}#${n}`] = to;
}

// Where a module's named import now lives.
function homeOfSymbol(oldModule, name) {
  if (SPLITS[oldModule]) {
    const h = symbolHome[`${oldModule}#${name}`];
    if (!h) fail(`${oldModule} has no export ${name}`);
    return h;
  }
  return newPathOf(oldModule);
}

// Renders import declarations for one file: groups -> text.
function renderImports(fromNew, groups) {
  const out = [];
  for (const [target, g] of groups) {
    const spec = target.startsWith('pkg:') ? target.slice(4) : specFor(fromNew, target);
    const vals = [...g.values].sort((a, b) => a.localeCompare(b));
    const typs = [...g.types].filter((t) => !g.values.has(t)).sort((a, b) => a.localeCompare(b));
    if (g.default) out.push(`import ${g.default} from '${spec}';`);
    if (vals.length === 0 && typs.length) out.push(`import type { ${typs.join(', ')} } from '${spec}';`);
    else if (vals.length || typs.length) out.push(`import { ${[...vals, ...typs.map((t) => 'type ' + t)].sort((a, b) => a.replace('type ', '').localeCompare(b.replace('type ', ''))).join(', ')} } from '${spec}';`);
  }
  return out.join('\n');
}

// Reads one import declaration into groups keyed by the imported file's new path.
function addImport(groups, fromOld, decl, keep) {
  const spec = decl.moduleSpecifier.text;
  const target = resolveSpec(fromOld, spec);
  const clause = decl.importClause;
  const typeOnly = clause?.isTypeOnly;
  const put = (key, name, isType) => {
    if (keep && !keep(name)) return;
    const g = groups.get(key) ?? { values: new Set(), types: new Set(), default: null };
    groups.set(key, g);
    (isType ? g.types : g.values).add(name);
  };
  if (!target) {
    const key = 'pkg:' + spec;
    if (clause?.name) { const g = groups.get(key) ?? { values: new Set(), types: new Set(), default: null }; g.default = clause.name.text; groups.set(key, g); }
    for (const el of clause?.namedBindings?.elements ?? []) put(key, el.getText().replace(/^type\s+/, ''), typeOnly || el.isTypeOnly);
    return;
  }
  if (clause?.name) {
    const key = newPathOf(target);
    const g = groups.get(key) ?? { values: new Set(), types: new Set(), default: null };
    g.default = clause.name.text; groups.set(key, g);
  }
  for (const el of clause?.namedBindings?.elements ?? []) {
    const name = (el.propertyName ?? el.name).text;
    put(homeOfSymbol(target, name), el.getText().replace(/^type\s+/, ''), typeOnly || el.isTypeOnly);
  }
}

// --- Write the parts.
const written = {};
for (const [to, part] of Object.entries(parts)) {
  const used = new Set();
  part.stmts.forEach((s) => s.uses.forEach((u) => used.add(u)));
  const groups = new Map();
  for (const mod of part.from) {
    const sf = parse(mod, text[mod]);
    for (const d of sf.statements.filter(ts.isImportDeclaration)) {
      addImport(groups, mod, d, (name) => used.has(name.split(' as ').pop().trim()));
    }
    // The module's own declarations that went to other parts.
    for (const s of sf.statements) {
      for (const n of declared(s)) {
        const home = symbolHome[`${mod}#${n}`];
        if (home && home !== to && used.has(n) && !part.stmts.some((p) => declared(p.node).includes(n))) {
          const isType = ts.isTypeAliasDeclaration(s) || ts.isInterfaceDeclaration(s);
          const g = groups.get(home) ?? { values: new Set(), types: new Set(), default: null };
          groups.set(home, g);
          (isType ? g.types : g.values).add(n);
        }
      }
    }
  }
  groups.delete(to);
  written[to] = renderImports(to, groups) + '\n\n' + part.stmts.map((s) => s.text.trim()).join('\n\n') + '\n';
}

// --- Rewrite the imports of every other file.
for (const p of code) {
  if (SPLITS[p]) continue;
  const to = newPathOf(p);
  const sf = parse(p, text[p]);
  const edits = [];
  const visit = (node) => {
    visitOne(node);
    ts.forEachChild(node, (c) => {
      visit(c);
    });
  };
  const visitOne = (node) => {
    if ((ts.isImportDeclaration(node) || ts.isExportDeclaration(node)) && node.moduleSpecifier && ts.isStringLiteral(node.moduleSpecifier)) {
      const target = resolveSpec(p, node.moduleSpecifier.text);
      if (target) {
        if (SPLITS[target] && ts.isImportDeclaration(node)) {
          const groups = new Map();
          addImport(groups, p, node);
          edits.push([node.getStart(), node.getEnd(), renderImports(to, groups)]);
        } else if (SPLITS[target]) {
          fail(`${p}: re-export from split module ${target}`);
        } else {
          const s = node.moduleSpecifier;
          edits.push([s.getStart() + 1, s.getEnd() - 1, specFor(to, newPathOf(target))]);
        }
      }
    } else if (ts.isCallExpression(node) && node.arguments.length && ts.isStringLiteral(node.arguments[0]) &&
      (node.expression.kind === ts.SyntaxKind.ImportKeyword || node.expression.getText() === 'vi.mock')) {
      const target = resolveSpec(p, node.arguments[0].text);
      if (target) edits.push([node.arguments[0].getStart() + 1, node.arguments[0].getEnd() - 1, specFor(to, newPathOf(target))]);
    }
  };
  visit(sf);
  let out = text[p];
  for (const [a, b, r] of edits.sort((x, y) => y[0] - x[0])) out = out.slice(0, a) + r + out.slice(b);
  written[to] = out;
}

// --- Apply: remove moved and split files, write the rest.
if (process.exitCode) process.exit(1);
for (const p of [...Object.keys(MOVES), ...Object.keys(SPLITS)]) {
  if (/\.json$/.test(p)) continue;
  fs.rmSync(path.join(root, p));
}
for (const [from, to] of Object.entries(MOVES)) {
  if (!/\.json$/.test(from)) continue;
  fs.mkdirSync(path.dirname(path.join(root, to)), { recursive: true });
  fs.renameSync(path.join(root, from), path.join(root, to));
}
for (const [p, t] of Object.entries(written)) {
  fs.mkdirSync(path.dirname(path.join(root, p)), { recursive: true });
  fs.writeFileSync(path.join(root, p), t);
}
for (const dir of ['src/api', 'src/screens', 'src/i18n']) {
  const d = path.join(root, dir);
  if (fs.existsSync(d) && fs.readdirSync(d).length === 0) fs.rmdirSync(d);
}
const remaining = fs.readdirSync(path.join(root, 'src/components')).filter((e) => e !== 'ui');
if (remaining.length) fail('src/components still holds ' + remaining.join(', '));
console.log(`web-move: wrote ${Object.keys(written).length} files; ${Object.keys(parts).length} from splits:`);
for (const [to, part] of Object.entries(parts)) console.log(`  ${to} <- ${[...part.from].join(', ')} (${part.stmts.length} declarations)`);
```

- [ ] **Step 3: Move**, in `src/web`:

```sh
node $TOOLS/web-move.mjs . $TOOLS/web-map.mjs
```

Expected: `web-move: wrote 194 files; 20 from splits:` and the list of
split targets; it exits 1, writing nothing, if any file has no place or an
import cannot be routed.

- [ ] **Step 4: Point the configs at the new paths.**

`tsconfig.json`, after `"incremental": true,`:

```json
    "paths": { "@/*": ["./src/*"] },
```

`vitest.config.mts`:

```diff
+import { fileURLToPath } from 'node:url';
 import react from '@vitejs/plugin-react';
@@
   plugins: [react()],
+  // tsconfig.json's paths: '@/…' is src/….
+  resolve: { alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) } },
```

`eslint.config.mjs`: `'src/api/schema.ts'` → `'src/lib/api/schema.ts'` in
`ignores`. `scripts/api-types.mjs`: `src/api/schema.ts` →
`src/lib/api/schema.ts` in its comment, its `target` and its message (four
places).

The two Go tests that read the texts, in `src/server`:

```sh
sed -i 's|"web", "src", "i18n"|"web", "src", "lib", "i18n"|' internal/httpapi/texts_test.go cmd/vein-api/vein112_qa_acceptance_test.go
sed -i 's|(src/web/src/i18n)|(src/web/src/lib/i18n)|' internal/httpapi/texts_test.go
```

`src/web/README.md`: the Layout table's rows for `src/screens`,
`src/components`, `src/api`, `src/i18n`, `src/browser.ts` and `src/test`
become rows for `src/features`, `src/components/ui`, `src/lib`,
`src/journeys` and `src/test`, and `pnpm gen:api` writes
`src/lib/api/schema.ts`. `src/deploy/README.md` line 180:
`src/web/src/i18n` → `src/web/src/lib/i18n`.

- [ ] **Step 5: Format and check**, in `src/web`:

```sh
pnpm exec prettier --write .
pnpm format:check && pnpm lint && pnpm typecheck && pnpm check:api && pnpm test:json && pnpm build && pnpm test:e2e
```

Expected: every command passes; Vitest runs 64 files and 898 tests;
Playwright 46. Then the titles, as multisets of full name and status:

```sh
python3 - <<'PY'
import json, collections
def titles(p):
    d = json.load(open(p))
    return collections.Counter((a['fullName'], a['status']) for f in d['testResults'] for a in f['assertionResults'])
before, after = titles('/tmp/vitest-before.json'), titles('test-results/vitest.json')
print('same titles:', before == after)
PY
```

Expected: `same titles: True`. In `src/server`:
`go test -count=1 -run 'TextInBothLanguages|TestAC49QA112TheStage2LabelsAreTheApps' ./internal/httpapi/ ./cmd/vein-api/`
passes.

- [ ] **Step 6: Commit.**

```sh
git add -A src/web src/server/internal/httpapi/texts_test.go src/server/cmd/vein-api/vein112_qa_acceptance_test.go src/deploy/README.md
git commit -m "<ticket> refactor(web): move the app into feature folders"
```

### Task 2: Enforce the feature boundaries

**Goal:** `pnpm lint` fails on a feature importing another feature, on
`components/ui`, `lib` or a test helper importing a feature, on `lib`
importing a component, and on a relative import leaving its folder (B5).

**Risk:** the rule's patterns match nothing (the test proves they match),
or the first type-aware lint in the test is slow (it warms up in
`beforeAll`).

- [ ] **Step 1: Write the failing test**, `src/web/src/test/boundaries.test.ts`:

```ts
import { ESLint } from 'eslint';

// The folder boundaries of eslint.config.mjs: each case lints one import as
// if an existing file held it, and counts the boundary rule's refusals.
// Vitest runs from src/web, as every pnpm script does.
const eslint = new ESLint({ cwd: process.cwd() });

async function refusals(file: string, from: string): Promise<number> {
  const [result] = await eslint.lintText(`import * as m from '${from}';\nexport { m };\n`, {
    filePath: file,
  });
  return result?.messages.filter((m) => m.ruleId === 'no-restricted-imports').length ?? -1;
}

describe('folder boundaries', () => {
  // The first lint builds the type-aware program, which takes seconds.
  beforeAll(async () => {
    await refusals('src/features/home/HomeScreen.tsx', './api');
  }, 120_000);

  it.each([
    ['src/features/home/HomeScreen.tsx', '@/features/shifts/api'],
    ['src/features/home/HomeScreen.tsx', '@/features/shifts'],
    ['src/features/approvals/DecisionScreen.tsx', '../shifts/TradePanel'],
    ['src/components/ui/VeinRow.tsx', '@/features/shifts/api'],
    ['src/lib/api/trades.ts', '@/features/approvals/api'],
    ['src/lib/api/trades.ts', '@/components/ui/RuleReport'],
    ['src/test/trades.ts', '@/features/shifts/api'],
  ])(
    '%s may not import %s',
    async (file, from) => {
      expect(await refusals(file, from)).toBe(1);
    },
    30_000,
  );

  it.each([
    ['src/features/home/HomeScreen.tsx', './api'],
    ['src/features/home/HomeScreen.tsx', '@/features/home/api'],
    ['src/features/home/HomeScreen.tsx', '@/lib/api/trades'],
    ['src/features/home/HomeScreen.tsx', '@/components/ui/VeinRow'],
    ['src/features/home/Notices.test.tsx', '@/test/fetch'],
    ['src/components/ui/VeinRow.tsx', '@/lib/api/veins'],
    ['src/journeys/OpenForMe.test.tsx', '@/features/shifts/VeinListScreen'],
  ])(
    '%s may import %s',
    async (file, from) => {
      expect(await refusals(file, from)).toBe(0);
    },
    30_000,
  );
});
```

Run `pnpm exec vitest run src/test/boundaries.test.ts`. Expected: the seven
`may not import` cases fail (0 refusals, want 1); the seven `may import`
cases pass. (Reasoned, not replayed: before Step 2 no
`no-restricted-imports` rule is configured, so ESLint reports none.)

- [ ] **Step 2: Add the rule** to `eslint.config.mjs`: import
`readdirSync` from `node:fs` at the top, put this block before the
`defineConfig` call, and spread `...boundaries` as its last argument:

```js
// The folders' boundaries (docs/plans/2026-10-15-refactor-hexagonal-and-feature-folders.md,
// B5). A feature imports src/components/ui, src/lib and the test helpers,
// never another feature; ui and the test helpers import no feature; lib
// imports neither a feature nor a component. Every import that leaves its
// own folder is written '@/…', so these patterns see every one of them.
const features = readdirSync(new URL('src/features', import.meta.url), { withFileTypes: true })
  .filter((entry) => entry.isDirectory())
  .map((entry) => entry.name);
const viaAlias = {
  group: ['../*'],
  message: "Import from another folder as '@/…', so the folder boundaries can be checked.",
};
const noFeature = (except) => ({
  group: features.filter((name) => name !== except).map((name) => `@/features/${name}`),
  message:
    'A feature never imports another feature: move what they share to src/lib or src/components/ui.',
});
const boundaries = [
  ...features.map((name) => ({
    files: [`src/features/${name}/**/*.{ts,tsx}`],
    rules: { 'no-restricted-imports': ['error', { patterns: [viaAlias, noFeature(name)] }] },
  })),
  {
    files: ['src/components/ui/**/*.{ts,tsx}', 'src/test/**/*.{ts,tsx}'],
    rules: { 'no-restricted-imports': ['error', { patterns: [viaAlias, noFeature()] }] },
  },
  {
    files: ['src/lib/**/*.{ts,tsx}'],
    rules: {
      'no-restricted-imports': [
        'error',
        {
          patterns: [
            viaAlias,
            noFeature(),
            {
              group: ['@/components/*'],
              message: 'src/lib holds plumbing and imports no component.',
            },
          ],
        },
      ],
    },
  },
];
```

- [ ] **Step 3: Run it.** `pnpm exec vitest run src/test/boundaries.test.ts`
passes (14 tests, about 8 s); `pnpm lint` passes on the whole app; a
cross-feature import put into `src/features/home/HomeScreen.tsx` fails
`pnpm lint` with `A feature never imports another feature`. Then
`pnpm format:check && pnpm typecheck && pnpm test` (65 files, 912 tests).

- [ ] **Step 4: Commit.**

```sh
git add src/web/eslint.config.mjs src/web/src/test/boundaries.test.ts
git commit -m "<ticket> refactor(web): enforce the feature boundaries"
```

### Task 3: Add the platform layer, the unit of work and the architecture test

**Goal:** `internal/db` and `internal/testdb` are `platform/db` and
`platform/testdb`; `core/tenant`, `adapter/postgres`, `core/app` and
`internal/wiring` exist; `db.InOrg` hands its callback a `*db.Tx`; the
architecture test holds the layers, with every other package in `legacy`.
No business code moves.

**Risk:** `InOrg` now passes a wrapper: a test that looked at the
transaction's concrete type would break (none does; the whole suite passes),
and `db.Tx.Begin` must keep savepoints scoped (tested). The migrations move
directory: their names and bytes must not change (checked by hash).

**Verified:** replayed alone on a clean clone (`task3-replay`), then the
whole suite: 9,096 → 9,116 tests, no failure, the same per-AC counts; the 20
new tests are the architecture test's (2 and 14 subtests), `db.Tx`'s and
the unit of work's.

- [ ] **Step 1: Record the baseline**, in `src/server`:

```sh
go test -race -count=1 -json ./... -skip '^TestAC60InstallSh' > /tmp/go-before.json
sha256sum internal/db/migrations/*.sql | sed 's#internal/db/#platform/db/#' > /tmp/migrations.sha256
```

Save `$TOOLS/gocmp.py`, which every later task runs:

```python
# Compares two `go test -json` runs by test name (package ignored): the
# multiset of (name, final action), and the per-AC counts ac_coverage.py makes.
import json, re, sys, collections
AC = re.compile(r'AC-?(\d{2})(?!\d)')
def load(p):
    final = {}
    broken = set()
    for line in open(p):
        line = line.strip()
        if not line.startswith('{'): continue
        e = json.loads(line)
        t, a = e.get('Test'), e.get('Action')
        if t and a in ('pass', 'fail', 'skip'):
            if t.startswith('TestAC60InstallSh'):
                continue  # CI runs these as root in a step of their own
            # subtests named after a random slug or ID: compare them by shape
            t = re.sub(r'[0-9a-fA-F]{8,}', '<hex>', t)
            final[(e['Package'], t)] = a
        elif not t and a == 'fail':
            broken.add(e['Package'])
    by_name = collections.Counter((t, a) for (pk, t), a in final.items())
    final = {k: v for k, v in final.items()}
    return final, by_name, broken
bf, bn, bb = load(sys.argv[1]); af, an, ab = load(sys.argv[2])
print('tests', len(bf), '->', len(af), '| same (name, result) multiset:', bn == an)
fails = sorted(k for k, a in af.items() if a == 'fail')
print('failing now:', fails[:20])
print('only before:', sorted((bn - an).elements())[:15])
print('only after:', sorted((an - bn).elements())[:15])
def per_ac(n):
    c = collections.Counter()
    for (t, a), k in n.items():
        for ac in set(AC.findall(t)): c[(ac, a)] += k
    return c
print('per-AC counts equal:', per_ac(bn) == per_ac(an))
```

- [ ] **Step 2: Write the failing tests.** `internal/architecture/architecture_test.go`
is A5's file, with `legacy` listing every package but the two that move
here:

```go
var legacy = []string{
	"internal/audit", "internal/auth", "internal/datefmt", "internal/eligibility",
	"internal/httpapi", "internal/line", "internal/line/linetest", "internal/names",
	"internal/notice", "internal/notify", "internal/org", "internal/pdpa",
	"internal/people", "internal/rbac", "internal/roster", "internal/rosterexport",
	"internal/rosterimport", "internal/rules", "internal/sheet", "internal/shifttype",
	"internal/staffimport", "internal/track", "internal/trade",
}
```

`platform/db/tx_test.go` (written against the paths Step 3 creates):

```go
package db_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/platform/db"
	"github.com/ChanatpakornS/Vein/src/server/platform/testdb"
)

// InOrg hands fn a *db.Tx of its organisation, which a core service takes as
// a tenant.Tx; a savepoint of it is one too, and Scope gives a transaction
// begun outside InOrg no organisation.
func TestInOrgGivesATxOfItsOrganisation(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	orgID := testdb.NewID(t, pool)
	testdb.InOrg(t, pool, orgID, func(tx pgx.Tx) error {
		scoped, ok := tx.(*db.Tx)
		if !ok {
			t.Fatalf("InOrg's tx = %T, want a *db.Tx", tx)
		}
		if scoped.OrgID() != orgID {
			t.Errorf("OrgID() = %q, want %s", scoped.OrgID(), orgID)
		}
		if db.Scope(tx) != scoped {
			t.Error("Scope of InOrg's tx is not that tx")
		}
		return db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
			if s, ok := sp.(*db.Tx); !ok || s.OrgID() != orgID {
				t.Errorf("savepoint = %T; want a *db.Tx of %s", sp, orgID)
			}
			var org string
			if err := sp.QueryRow(ctx, "SELECT current_setting('app.org_id')").Scan(&org); err != nil || org != orgID {
				t.Errorf("app.org_id in the savepoint = %q, %v", org, err)
			}
			return nil
		})
	})
	raw, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = raw.Rollback(ctx) }()
	if got := db.Scope(raw).OrgID(); got != "" {
		t.Errorf("Scope(outside InOrg).OrgID() = %q, want none", got)
	}
}
```

`adapter/postgres/postgres_test.go`:

```go
package postgres_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/adapter/postgres"
	"github.com/ChanatpakornS/Vein/src/server/core/tenant"
	"github.com/ChanatpakornS/Vein/src/server/core/tenant/tenanttest"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/platform/db"
	"github.com/ChanatpakornS/Vein/src/server/platform/testdb"
)

func TestUnitOfWorkCommitsOrRollsBackWhatFnDid(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o, err := org.CreateOrg(ctx, pool, "Hospital")
	if err != nil {
		t.Fatal(err)
	}
	uow := postgres.UnitOfWork{Pool: pool}
	rename := func(name string, fail error) error {
		return uow.InOrg(ctx, o.ID, func(tx tenant.Tx) error {
			if tx.OrgID() != o.ID {
				t.Errorf("tx.OrgID() = %q, want %s", tx.OrgID(), o.ID)
			}
			if _, err := postgres.PGX(tx).Exec(ctx, "UPDATE orgs SET name = $1 WHERE id = current_org_id()", name); err != nil {
				return err
			}
			return fail
		})
	}
	refused := errors.New("refused")
	if err := rename("Kept", nil); err != nil {
		t.Fatal(err)
	}
	if err := rename("Dropped", refused); err != refused {
		t.Errorf("InOrg = %v, want fn's error itself", err)
	}
	var name string
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT name FROM orgs").Scan(&name)
	})
	if name != "Kept" {
		t.Errorf("name = %q, want the committed one", name)
	}
}

// A deferred constraint trigger refuses at COMMIT, outside every savepoint:
// the unit of work returns the refusal wrapped, and ConstraintViolated still
// names it (tenancy rule 10).
func TestUnitOfWorkReturnsARefusalAtCommitWrapped(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o, err := org.CreateOrg(ctx, pool, "Hospital")
	if err != nil {
		t.Fatal(err)
	}
	err = postgres.UnitOfWork{Pool: pool}.InOrg(ctx, o.ID, func(tx tenant.Tx) error {
		pg := postgres.PGX(tx)
		var track, rank string
		if err := pg.QueryRow(ctx, "INSERT INTO tracks (name) VALUES ('Nursing') RETURNING id::text").Scan(&track); err != nil {
			return err
		}
		if err := pg.QueryRow(ctx, "INSERT INTO ranks (track_id, name, level) VALUES ($1, 'RN', 1) RETURNING id::text", track).Scan(&rank); err != nil {
			return err
		}
		// A person with no home unit passes their statement and fails at COMMIT.
		_, err := pg.Exec(ctx, "INSERT INTO persons (staff_id, name, track_id, rank_id) VALUES ('D001', 'Nurse', $1, $2)", track, rank)
		return err
	})
	if !db.ConstraintViolated(err, "persons_home_required") || !strings.HasPrefix(err.Error(), "organisation transaction: commit: ") {
		t.Errorf("InOrg = %v, want the commit's persons_home_required refusal, wrapped", err)
	}
}

func TestPGXRefusesATransactionItDidNotOpen(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("PGX of a fake transaction did not panic")
		}
	}()
	postgres.PGX(tenanttest.Tx{Org: "x"})
}
```

Expected before Step 3: none of them compiles (`platform/db`,
`adapter/postgres` and `core/tenant` do not exist), and
`TestTheLayersHold` fails on `internal/db` and `internal/testdb`, packages
outside the layers that `legacy` does not list.

- [ ] **Step 3: Move the platform**, in `src/server`:

```sh
M=github.com/ChanatpakornS/Vein/src/server
mkdir -p platform && git mv internal/db platform/db && git mv internal/testdb platform/testdb
grep -rl --include=*.go "$M/internal/db\"\|$M/internal/testdb\"" . \
  | xargs sed -i "s#$M/internal/db\"#$M/platform/db\"#; s#$M/internal/testdb\"#$M/platform/testdb\"#"
sed -i 's#"\.\./db/migrations/0011_staff_id_case.sql"#"../../platform/db/migrations/0011_staff_id_case.sql"#' internal/people/staffid_test.go
sed -i 's#`shasum -a 256 internal/db/migrations/<file>`#`shasum -a 256 platform/db/migrations/<file>`#' platform/db/migration_pins_test.go
sha256sum -c /tmp/migrations.sha256   # every migration OK: same names, same bytes
```

- [ ] **Step 4: Add the core and adapter pieces.** `core/tenant/tenant.go`:

```go
// Package tenant is what core code knows of tenancy (AC-58): an
// organisation's transaction, the unit of work that opens one, and the error
// for a row that is missing or another organisation's. Row-level security,
// savepoints and SQL errors stay in the PostgreSQL adapter.
package tenant

import (
	"context"
	"errors"
)

// ErrNotFound reports a row that does not exist or belongs to another
// organisation: the two read exactly alike (rule 9).
var ErrNotFound = errors.New("not found")

// Tx is one organisation's open transaction, as a UnitOfWork opened it. Core
// code passes it to the ports it calls and never looks inside it; only the
// adapter that opened it can use it. It must not be kept once the function
// it was given to returns.
type Tx interface {
	// OrgID is the organisation the transaction is scoped to, or "" for a
	// transaction no organisation scopes.
	OrgID() string
}

// UnitOfWork opens transactions scoped to one organisation.
type UnitOfWork interface {
	// InOrg runs fn in one new transaction scoped to orgID. If fn returns an
	// error, the transaction is rolled back and that error is returned
	// unchanged; otherwise it is committed. A refusal the database makes only
	// at commit, such as a deferred constraint trigger's, is returned wrapped:
	// it is no package's error, so a caller logs it and never shows it.
	InOrg(ctx context.Context, orgID string, fn func(tx Tx) error) error
}
```

`core/tenant/ids.go` (`CheckID`, `ValidID`, `isUUID` and `nilUUID`, moved
from `platform/db/ids.go`):

```go
package tenant

import "fmt"

// nilUUID is the zero value of a UUID. It marks an ID that was never set, so
// it names no row and no organisation.
const nilUUID = "00000000-0000-0000-0000-000000000000"

// CheckID returns nil if id can name a row: a UUID in canonical text form,
// 8-4-4-4-12 hex digits in either case, other than the nil UUID. Otherwise it
// returns an error wrapping ErrNotFound, because such an ID names no row.
// Stores check every ID they are given this way before they send it to
// PostgreSQL, whose failure to cast it would abort the caller's transaction,
// and before they take a lock or run a query for an ID that can name nothing.
// The error does not quote the ID, which may be any caller's text, of any
// length.
//
// CheckID makes the check ValidID makes.
func CheckID(id string) error {
	if !ValidID(id) {
		return fmt.Errorf("malformed or nil ID: %w", ErrNotFound)
	}
	return nil
}

// ValidID reports whether id is a UUID in canonical text form, in either
// case, other than the nil UUID.
func ValidID(id string) bool {
	return isUUID(id) && id != nilUUID
}

// isUUID reports whether s is a UUID in canonical text form: 8-4-4-4-12 hex
// digits in either case.
func isUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case i == 8 || i == 13 || i == 18 || i == 23:
			if c != '-' {
				return false
			}
		case '0' <= c && c <= '9', 'a' <= c && c <= 'f', 'A' <= c && c <= 'F':
		default:
			return false
		}
	}
	return true
}
```

`platform/db/ids.go` becomes:

```go
package db

import "github.com/ChanatpakornS/Vein/src/server/core/tenant"

// CheckID returns nil if id can name a row, and otherwise an error wrapping
// ErrNotFound; it is tenant.CheckID, which core code calls.
func CheckID(id string) error { return tenant.CheckID(id) }

// ValidOrgID reports whether id can name the organisation InOrg scopes a
// transaction to: a UUID in canonical text form, in either case, other than
// the nil UUID. It is the check CheckID makes.
func ValidOrgID(id string) bool { return tenant.ValidID(id) }
```

`platform/db/tx.go`:

```go
package db

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// Tx is a transaction InOrg opened: its pgx.Tx, with the organisation it is
// scoped to. It is a pgx.Tx for the stores and a tenant.Tx for the core
// services, so one request's transaction reaches both. A savepoint begun on
// it is a *Tx of the same organisation.
type Tx struct {
	pgx.Tx
	orgID string
}

// OrgID is the organisation the transaction is scoped to, or "" for one
// InOrg did not open (see Scope).
func (t *Tx) OrgID() string { return t.orgID }

// Begin starts a savepoint of t, as pgx.Tx's Begin does, and returns it as a
// *Tx of the same organisation.
func (t *Tx) Begin(ctx context.Context) (pgx.Tx, error) {
	sp, err := t.Tx.Begin(ctx)
	if err != nil {
		return nil, err
	}
	return &Tx{Tx: sp, orgID: t.orgID}, nil
}

// Scope returns tx as a *Tx: tx itself when InOrg opened it, or one of its
// savepoints; otherwise tx with no organisation, as a transaction begun
// outside InOrg is, whose statements see no tenant row.
func Scope(tx pgx.Tx) *Tx {
	if t, ok := tx.(*Tx); ok {
		return t
	}
	return &Tx{Tx: tx}
}
```

`platform/db/db.go`:

```diff
@@ imports
 	"github.com/jackc/pgx/v5/pgxpool"
+
+	"github.com/ChanatpakornS/Vein/src/server/core/tenant"
 )
 
-// ErrNotFound reports a row that does not exist or belongs to another organisation.
-var ErrNotFound = errors.New("not found")
+// ErrNotFound reports a row that does not exist or belongs to another
+// organisation. It is tenant.ErrNotFound, so errors.Is matches either.
+var ErrNotFound = tenant.ErrNotFound
@@ func InOrg
 // before fn runs. If fn returns an error, the transaction is rolled back and
-// that error is returned unchanged; otherwise it is committed.
+// that error is returned unchanged; otherwise it is committed. fn's tx is a
+// *Tx, which a core service takes as a tenant.Tx.
@@
-	if err := fn(tx); err != nil {
+	if err := fn(&Tx{Tx: tx, orgID: orgID}); err != nil {
```

`core/tenant/tenanttest/tenanttest.go`:

```go
// Package tenanttest gives core tests a tenant.Tx and a tenant.UnitOfWork
// that need no database, for services whose ports are in-memory fakes.
package tenanttest

import (
	"context"

	"github.com/ChanatpakornS/Vein/src/server/core/tenant"
)

// Tx is a transaction of organisation Org, as a fake store receives it.
type Tx struct{ Org string }

// OrgID returns t.Org.
func (t Tx) OrgID() string { return t.Org }

// UnitOfWork runs fn in a Tx of the organisation asked for and records each
// organisation it opened a transaction for. It has nothing to commit, so a
// fake store that must undo a refused write does so itself.
type UnitOfWork struct {
	Opened []string
}

// InOrg runs fn with Tx{Org: orgID} and returns fn's error unchanged.
func (u *UnitOfWork) InOrg(_ context.Context, orgID string, fn func(tenant.Tx) error) error {
	u.Opened = append(u.Opened, orgID)
	return fn(Tx{Org: orgID})
}
```

`adapter/postgres/postgres.go`:

```go
// Package postgres is what the PostgreSQL adapter's context packages share:
// the unit of work over db.InOrg, and the way from a tenant.Tx back to the
// pgx.Tx the stores query (tenancy rules 7 to 10, src/server/README.md).
package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/core/tenant"
	"github.com/ChanatpakornS/Vein/src/server/platform/db"
)

// UnitOfWork opens organisation transactions on the application role's pool
// with db.InOrg. Its zero value has no pool and must not be used.
type UnitOfWork struct {
	Pool *db.AppPool
}

// InOrg runs fn in one transaction db.InOrg scopes to orgID, and returns what
// db.InOrg returns: fn's error unchanged, or a failure to begin, scope or
// commit wrapped, a deferred trigger's refusal at commit among them, which
// db.ConstraintViolated still matches.
func (u UnitOfWork) InOrg(ctx context.Context, orgID string, fn func(tenant.Tx) error) error {
	return db.InOrg(ctx, u.Pool, orgID, func(tx pgx.Tx) error { return fn(db.Scope(tx)) })
}

// PGX returns the pgx.Tx behind tx, which a UnitOfWork, db.InOrg or db.Scope
// gave. Any other tenant.Tx, such as a core test's fake reaching a real
// store, is a wiring bug, and PGX panics.
func PGX(tx tenant.Tx) pgx.Tx {
	t, ok := tx.(pgx.Tx)
	if !ok {
		panic(fmt.Sprintf("postgres: %T is no transaction db.InOrg opened", tx))
	}
	return t
}
```

`core/app/app.go`:

```go
// Package app names Vein's use cases: one service per business context, and
// the unit of work that scopes a request to one organisation. internal/wiring
// builds it, cmd/vein-api injects it into the driving adapters, and they call
// it. It is a plain struct, not a container.
package app

import "github.com/ChanatpakornS/Vein/src/server/core/tenant"

// Services are the use cases the driving adapters call.
type Services struct {
	// UoW opens one organisation's transaction, which every service method
	// that takes a tenant.Tx then runs in.
	UoW tenant.UnitOfWork
}
```

`internal/wiring/wiring.go`:

```go
// Package wiring builds Vein's services over PostgreSQL by constructor
// injection: the graph cmd/vein-api injects into its adapters, and the one
// tests run. Only cmd/vein-api, tests and test-support packages import it.
package wiring

import (
	"github.com/ChanatpakornS/Vein/src/server/adapter/postgres"
	"github.com/ChanatpakornS/Vein/src/server/core/app"
	"github.com/ChanatpakornS/Vein/src/server/platform/db"
)

// New returns the services over pool, the application role's. A service
// method that takes a tenant.Tx never touches the pool, so a test that only
// calls those may pass nil.
func New(pool *db.AppPool) *app.Services {
	return &app.Services{
		UoW: postgres.UnitOfWork{Pool: pool},
	}
}
```

- [ ] **Step 5: Check**, in `src/server`:

```sh
gofmt -w . && test -z "$(gofmt -l .)" && go vet ./...
go test -race -count=1 -json ./... -skip '^TestAC60InstallSh' > /tmp/go-after.json
python3 $TOOLS/gocmp.py /tmp/go-before.json /tmp/go-after.json
```

`gofmt -w` is needed: rewriting an import path reorders the block. Expected:
`failing now: []`, `per-AC counts equal: True`, and `only after` holding
only the 20 new tests. Then the AC check of "Proof of no change".

Save `$TOOLS/go-reroute.py` for Tasks 4 to 16:

```python
#!/usr/bin/env python3
"""Reroutes callers of a context that moved to core (plan 2026-10-15, A3).

  go-reroute.py <src/server> <context> <core path> <facade path> <F1,F2,...> [--skip DIR ...]

In every .go file: the import of internal/<context> becomes <core path>;
calls <context>.F( for each listed function F become <facade>.F(, with the
facade's import added. Files under the --skip directories (the context's own
new packages) are left alone. Run gofmt -w afterwards.
"""
import os, re, sys

MOD = 'github.com/ChanatpakornS/Vein/src/server'
root, ctx, core, facade, fns = sys.argv[1:6]
skip = []
if '--skip' in sys.argv:
    skip = [os.path.normpath(os.path.join(root, d)) for d in sys.argv[sys.argv.index('--skip') + 1:]]
fns = [f for f in fns.split(',') if f] or ['_none_']
fac_name = facade.rsplit('/', 1)[1]
call = re.compile(r'\b%s\.(%s)\(' % (re.escape(ctx), '|'.join(map(re.escape, fns))))
changed = 0
for dirpath, dirs, files in os.walk(root):
    dirs[:] = [d for d in dirs if not d.startswith('.') and d != 'testdata']
    if any(os.path.normpath(dirpath) == s or os.path.normpath(dirpath).startswith(s + os.sep) for s in skip):
        continue
    for f in files:
        if not f.endswith('.go'):
            continue
        p = os.path.join(dirpath, f)
        s = open(p).read()
        t = s.replace('"%s/internal/%s"' % (MOD, ctx), '"%s/%s"' % (MOD, core))
        t, n = call.subn(lambda m: '%s.%s(' % (fac_name, m.group(1)), t)
        if n and ('"%s/%s"' % (MOD, facade)) not in t:
            # add the facade beside the module's other imports
            m = re.search(r'^import \((.*?)^\)', t, re.S | re.M)
            if not m:
                sys.exit('%s: no import block' % p)
            block = m.group(1)
            line = '\t"%s/%s"\n' % (MOD, facade)
            locals_ = [l for l in block.splitlines(True) if MOD in l]
            if locals_:
                last = locals_[-1]
                block = block.replace(last, last + line, 1)
            else:
                block = block + '\n' + line
            t = t[:m.start(1)] + block + t[m.end(1):]
        core_line = '\t"%s/%s"\n' % (MOD, core)
        code = re.sub(r'"(?:[^"\\\n]|\\.)*"|`[^`]*`', '""', t.replace(core_line, ''))
        code = re.sub(r'//[^\n]*', '', code)
        if core_line in t and not re.search(r'(?<![.\w])%s\.' % re.escape(ctx), code):
            t = t.replace(core_line, '', 1)  # only the facade is used now
        if t != s:
            open(p, 'w').write(t)
            changed += 1
print('go-reroute: %s: %d files changed' % (ctx, changed))
```

- [ ] **Step 6: Commit.**

```sh
git add -A src/server
git commit -m "<ticket> refactor(server): add the platform layer, the unit of work and the architecture test"
```

### Task 4: Move names and datefmt to core

**Goal:** `core/shared/names` and `core/shared/datefmt`, both pure, every
caller on the new paths. **Risk:** low; `visible_sweep_test.go` (a
PostgreSQL test of `names.Visible` against migration 0005's function) moves
to `platform/db` and changes its package clause. **Verified** in the clone.

- [ ] **Step 1:** record `/tmp/go-before.json` (Task 3, Step 5's run).
- [ ] **Step 2: Move**, in `src/server`:

```sh
M=github.com/ChanatpakornS/Vein/src/server
mkdir -p core/shared && git mv internal/names core/shared/names && git mv internal/datefmt core/shared/datefmt
git mv core/shared/names/visible_sweep_test.go platform/db/visible_sweep_test.go
sed -i '1s/^package names_test$/package db_test/' platform/db/visible_sweep_test.go
grep -rl --include=*.go "$M/internal/names\"\|$M/internal/datefmt\"" . \
  | xargs sed -i "s#$M/internal/names\"#$M/core/shared/names\"#; s#$M/internal/datefmt\"#$M/core/shared/datefmt\"#"
gofmt -w .
```

Remove `"internal/datefmt"` and `"internal/names"` from `legacy`.

- [ ] **Step 3: Check** as Task 3, Step 5: `failing now: []`, the same
per-AC counts, nothing new. **Commit** `refactor(server): move names and datefmt to core`.

### Task 5: Split org and move eligibility to core

**Goal:** A2's pattern on its first context. `core/org` holds the
organisation's types, checks and use cases as `Service` methods, over
`Store` and `Directory`; `adapter/postgres/org` holds its SQL;
`adapter/postgres/org/orgtest` keeps the 18 old functions; every caller is
rerouted. `core/eligibility` holds `eligibility.go` and its pure tests.

**Risk:** an error text that changes when a SQL block moves (A2's rule
keeps them; the 279 `org` tests and the AC-58 tests compare them); a caller
the reroute misses (the compiler names it); the HTTP adapter, still in
`legacy`, now calls `orgtest`, which the architecture test allows only
until Task 16. **Verified** in the clone: the whole suite after Tasks 3–5
passes, with the same per-AC counts.

- [ ] **Step 1: Write the core package.** `core/org/tree.go` is
`git mv internal/org/tree.go core/org/tree.go`, unchanged.
`core/org/service.go`:

```go
package org

import (
	"context"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/core/tenant"
)

// Store is an organisation's own data, read and written in the caller's
// transaction: adapter/postgres/org. Each method runs one step of a use case
// and returns that step's errors with their own context; the Service adds
// the use case's.
type Store interface {
	// InsertOrg writes the organisation tx is scoped to, named name with
	// address slug (none if empty), and its root unit, in one savepoint.
	InsertOrg(ctx context.Context, tx tenant.Tx, name, slug string) (Org, error)
	// Get returns the organisation tx is scoped to.
	Get(ctx context.Context, tx tenant.Tx) (Org, error)
	// LockOrg takes the organisation's lock until tx ends; it returns
	// tenant.ErrNotFound itself if no organisation scopes tx.
	LockOrg(ctx context.Context, tx tenant.Tx) error
	// Units returns every unit of the organisation.
	Units(ctx context.Context, tx tenant.Tx) ([]Unit, error)
	// GetUnit returns unit id, a checked ID.
	GetUnit(ctx context.Context, tx tenant.Tx, id string) (Unit, error)
	// AddUnit inserts a unit named name under parentID in a savepoint.
	AddUnit(ctx context.Context, tx tenant.Tx, parentID, name string) (Unit, error)
	// RenameUnit, MoveUnit and SetBoundary each write one field of unit id
	// in a savepoint; tenant.ErrNotFound itself means no such unit.
	RenameUnit(ctx context.Context, tx tenant.Tx, id, name string) error
	MoveUnit(ctx context.Context, tx tenant.Tx, id, parentID string) error
	SetBoundary(ctx context.Context, tx tenant.Tx, id string, boundary bool) error
	// UpdateUnit writes the fields of unit id that are not nil, in one
	// statement in a savepoint, and returns the unit.
	UpdateUnit(ctx context.Context, tx tenant.Tx, id string, name, parentID *string, boundary *bool) (Unit, error)
	// GetSettings, LockSettings and UpdateSettings read, lock and write the
	// organisation's settings.
	GetSettings(ctx context.Context, tx tenant.Tx) (Settings, error)
	LockSettings(ctx context.Context, tx tenant.Tx) error
	UpdateSettings(ctx context.Context, tx tenant.Tx, s Settings) error
	// DoneSteps returns when each finished setup step was finished.
	DoneSteps(ctx context.Context, tx tenant.Tx) (map[string]time.Time, error)
	// MarkStep marks step finished at at, or not, and reports whether that
	// changed anything.
	MarkStep(ctx context.Context, tx tenant.Tx, step string, done bool, at time.Time) (bool, error)
}

// Directory reads across organisations, outside any one's transaction.
type Directory interface {
	// NewID returns a new organisation ID.
	NewID(ctx context.Context) (string, error)
	// IDBySlug returns the ID of the organisation whose address is slug, a
	// well-formed one, or an error wrapping tenant.ErrNotFound.
	IDBySlug(ctx context.Context, slug string) (string, error)
}

// Deps are what a Service needs.
type Deps struct {
	Store     Store
	Directory Directory
	// UoW opens the transaction Create and CreateOrg run in.
	UoW tenant.UnitOfWork
}

// Service is the organisation's use cases: the organisation itself, its unit
// tree and trading boundaries, its settings and its setup checklist (AC-01,
// AC-02, AC-07, AC-08).
type Service struct {
	store Store
	dir   Directory
	uow   tenant.UnitOfWork
}

// NewService returns the Service over d. It panics if d lacks a dependency,
// a wiring bug that must surface when the server starts.
func NewService(d Deps) *Service {
	if d.Store == nil || d.Directory == nil || d.UoW == nil {
		panic("org.NewService: Store, Directory and UoW are required")
	}
	return &Service{store: d.Store, dir: d.Directory, uow: d.UoW}
}
```

`core/org/org.go`:

```go
package org

import (
	"context"
	"fmt"

	"github.com/ChanatpakornS/Vein/src/server/core/shared/names"
	"github.com/ChanatpakornS/Vein/src/server/core/tenant"
)

// Org is a tenant: one hospital, or a group of hospitals.
type Org struct {
	ID   string
	Name string
	// Slug is the organisation's subdomain, such as wattana in
	// wattana.vein.example, or empty for an organisation without an address.
	Slug       string
	TimeZone   string
	RootUnitID string
}

// ErrEmptyName reports a name with no visible character. It is
// names.ErrEmpty, which every store returns for such a name.
var ErrEmptyName = names.ErrEmpty

// ErrInvalidName reports a name that cannot be stored: one with a NUL byte,
// one that is not valid UTF-8, or one longer than MaxNameLength characters.
// It is names.ErrInvalid, which every store returns for such a name.
var ErrInvalidName = names.ErrInvalid

// MaxNameLength is the most characters (Unicode code points) an organisation
// or unit name may have once trimmed. Migration 0002 caps orgs.name and
// units.name at the same number, in orgs_name_length and units_name_length.
const MaxNameLength = names.MaxLength

// NewOrg is the input to Create and Insert.
type NewOrg struct {
	Name string
	// Slug is the organisation's subdomain (see ValidSlug); Create requires
	// one, and Insert stores none if it is empty.
	Slug string
}

// CreateOrg creates an organisation and its root unit in one transaction. The
// root takes the organisation's name and is a trading boundary. The name is
// trimmed of whitespace and invisible spaces at both ends; if no visible
// character is left (see names.Visible), CreateOrg returns an error wrapping
// ErrEmptyName. A name with a NUL byte, one that is not valid UTF-8, or one
// longer than MaxNameLength once trimmed returns an error wrapping
// ErrInvalidName.
func (s *Service) CreateOrg(ctx context.Context, name string) (Org, error) {
	return s.create(ctx, NewOrg{Name: name}, false)
}

// Create creates an organisation with its address and its root unit, as
// CreateOrg does, in one transaction of its own. A slug ValidSlug refuses
// returns an error wrapping ErrInvalidSlug, and one another organisation has,
// one wrapping ErrSlugTaken.
func (s *Service) Create(ctx context.Context, in NewOrg) (Org, error) {
	return s.create(ctx, in, true)
}

// create is Create, which needs a slug, and CreateOrg, which takes none.
func (s *Service) create(ctx context.Context, in NewOrg, needSlug bool) (Org, error) {
	// Every refusal that needs no database comes before the database is
	// reached.
	if _, err := names.Clean(in.Name); err != nil {
		return Org{}, fmt.Errorf("create organisation: %w", err)
	}
	if needSlug && !ValidSlug(in.Slug) {
		return Org{}, fmt.Errorf("create organisation: %w", ErrInvalidSlug)
	}
	// The ID comes first: the unit of work scopes the transaction to it, and
	// the orgs policy accepts only the row whose ID is the transaction's
	// organisation.
	id, err := s.dir.NewID(ctx)
	if err != nil {
		return Org{}, fmt.Errorf("create organisation: generate ID: %w", err)
	}
	var o Org
	err = s.uow.InOrg(ctx, id, func(tx tenant.Tx) error {
		var err error
		o, err = s.Insert(ctx, tx, in)
		return err
	})
	if err != nil {
		return Org{}, fmt.Errorf("create organisation: %w", err)
	}
	return o, nil
}

// Insert creates the organisation tx is scoped to, with its root unit, and
// returns it. Its ID is the one the unit of work scoped tx to. The name is
// cleaned as CreateOrg cleans it. An empty slug stores none; any other is
// checked as Create checks it. A refusal returns the package's error, never
// the database's: ErrEmptyName, ErrInvalidName, ErrInvalidSlug, ErrSlugTaken,
// or one wrapping tenant.ErrNotFound when no organisation scopes tx. Insert
// writes in a savepoint, so a refusal leaves tx usable.
func (s *Service) Insert(ctx context.Context, tx tenant.Tx, in NewOrg) (Org, error) {
	name, err := names.Clean(in.Name)
	if err != nil {
		return Org{}, fmt.Errorf("insert organisation: %w", err)
	}
	if in.Slug != "" && !ValidSlug(in.Slug) {
		return Org{}, fmt.Errorf("insert organisation: %w", ErrInvalidSlug)
	}
	o, err := s.store.InsertOrg(ctx, tx, name, in.Slug)
	if err != nil {
		return Org{}, fmt.Errorf("insert organisation: %w", err)
	}
	return o, nil
}

// Get returns the organisation tx is scoped to, with its root unit. Without
// one, it returns an error wrapping tenant.ErrNotFound.
func (s *Service) Get(ctx context.Context, tx tenant.Tx) (Org, error) {
	return s.store.Get(ctx, tx)
}

// GetUnit returns a unit of the organisation tx is scoped to. A unit of
// another organisation, an unknown ID and an ID that is not a UUID all return
// an error wrapping tenant.ErrNotFound.
func (s *Service) GetUnit(ctx context.Context, tx tenant.Tx, id string) (Unit, error) {
	if err := tenant.CheckID(id); err != nil {
		return Unit{}, fmt.Errorf("unit: %w", err)
	}
	return s.store.GetUnit(ctx, tx, id)
}

// LoadTree returns the whole unit tree of the organisation tx is scoped to.
// If tx sees no unit, as when no organisation scopes it, LoadTree returns an
// error wrapping tenant.ErrNotFound.
func (s *Service) LoadTree(ctx context.Context, tx tenant.Tx) (*Tree, error) {
	units, err := s.store.Units(ctx, tx)
	if err != nil {
		return nil, fmt.Errorf("load tree: %w", err)
	}
	if len(units) == 0 {
		return nil, fmt.Errorf("load tree: no units: %w", tenant.ErrNotFound)
	}
	tree, err := NewTree(units)
	if err != nil {
		return nil, fmt.Errorf("load tree: %w", err)
	}
	return tree, nil
}
```

`core/org/slug.go`:

```go
package org

import (
	"context"
	"errors"
	"fmt"

	"github.com/ChanatpakornS/Vein/src/server/core/tenant"
)

// Errors about an organisation's address.
var (
	// ErrInvalidSlug reports a slug ValidSlug refuses.
	ErrInvalidSlug = errors.New("invalid organisation address")
	// ErrSlugTaken reports a slug another organisation has.
	ErrSlugTaken = errors.New("another organisation has this address")
)

// reservedSlugs are subdomains Vein may need for itself.
var reservedSlugs = map[string]bool{
	"admin": true, "api": true, "app": true, "assets": true, "auth": true, "docs": true,
	"help": true, "line": true, "mail": true, "static": true, "status": true, "support": true, "www": true,
}

// ValidSlug reports whether s can be a new organisation's subdomain: it is
// well formed (see wellFormedSlug) and not reserved. Migration 0006 checks
// the same, apart from the reserved slugs.
func ValidSlug(s string) bool {
	return wellFormedSlug(s) && !reservedSlugs[s]
}

// wellFormedSlug reports whether s has a subdomain's form: 3 to 40 lower-case
// ASCII letters, digits and hyphens, starting with a letter and ending with a
// letter or digit, with no "--". It does not consult the reserved slugs, so
// an organisation that holds a slug reserved after it took it stays found.
func wellFormedSlug(s string) bool {
	if len(s) < 3 || len(s) > 40 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case 'a' <= c && c <= 'z':
		case '0' <= c && c <= '9', c == '-':
			if i == 0 {
				return false
			}
			if c == '-' && (i == len(s)-1 || s[i+1] == '-') {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// IDBySlug returns the ID of the organisation whose slug is slug. It is the
// one read that crosses organisations, through the reviewed SECURITY DEFINER
// function org_by_slug, and it learns nothing else about the organisation:
// read the rest in a transaction scoped to the ID. A slug no organisation
// has, and a malformed one, return an error wrapping tenant.ErrNotFound; a
// malformed slug never reaches the database. Only the slug's form is
// checked, not the reserved slugs: they bind new addresses (Create, Insert),
// so reserving a name later does not hide an organisation that holds it.
// The match is exact, so the caller lowercases the host's first label before
// calling, since DNS names are case-insensitive.
func (s *Service) IDBySlug(ctx context.Context, slug string) (string, error) {
	if !wellFormedSlug(slug) {
		return "", fmt.Errorf("organisation address: %w", tenant.ErrNotFound)
	}
	return s.dir.IDBySlug(ctx, slug)
}
```

`core/org/units.go`:

```go
package org

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/ChanatpakornS/Vein/src/server/core/shared/names"
	"github.com/ChanatpakornS/Vein/src/server/core/tenant"
)

// Errors returned by the unit edits, besides tenant.ErrNotFound, the name errors
// (ErrEmptyName, ErrInvalidName) and the move errors (ErrMoveRoot, ErrCycle).
var (
	// ErrDuplicateName reports a name that another unit under the same parent
	// already has.
	ErrDuplicateName = errors.New("another unit under the same parent has this name")
	// ErrRootBoundary reports an attempt to unmark the root as a trading
	// boundary.
	ErrRootBoundary = errors.New("the root unit is always a trading boundary")
)

// AddUnit creates a unit under parentID in the organisation tx is scoped to,
// and returns it (AC-01). The new unit is not a trading boundary. The name is
// cleaned as CreateOrg cleans an organisation's name, and an error wraps
// ErrEmptyName or ErrInvalidName if it cannot be used. A parent that is not a
// unit of this organisation, whether another organisation's, one that exists
// nowhere or an ID that is not a UUID, returns an error wrapping
// tenant.ErrNotFound, as does a transaction that no organisation scopes. A name
// that a sibling already has returns an error wrapping ErrDuplicateName.
// Every refusal leaves tx usable: nothing is added, and what tx did before
// is kept. Like every unit edit, AddUnit first takes the organisation's lock;
// see MoveUnit for what that means for concurrent edits.
func (s *Service) AddUnit(ctx context.Context, tx tenant.Tx, parentID, name string) (Unit, error) {
	name, err := names.Clean(name)
	if err != nil {
		return Unit{}, fmt.Errorf("add unit: %w", err)
	}
	if err := tenant.CheckID(parentID); err != nil {
		return Unit{}, fmt.Errorf("add unit: parent unit: %w", err)
	}
	if err := s.LockOrg(ctx, tx); errors.Is(err, tenant.ErrNotFound) {
		return Unit{}, fmt.Errorf("add unit: parent unit %q: %w", parentID, err)
	} else if err != nil {
		return Unit{}, fmt.Errorf("add unit: %w", err)
	}
	u, err := s.store.AddUnit(ctx, tx, parentID, name)
	if err != nil {
		return Unit{}, fmt.Errorf("add unit: %w", err)
	}
	return u, nil
}

// RenameUnit changes the name of unit id in the organisation tx is scoped to
// (AC-01). The name is cleaned and checked as AddUnit does. A unit that is not
// this organisation's returns an error wrapping tenant.ErrNotFound, and a name
// that a sibling already has, one wrapping ErrDuplicateName. Every refusal
// leaves tx usable: the unit keeps its name, and what tx did before is kept.
// Like every unit edit, RenameUnit first takes the organisation's lock; see
// MoveUnit for what that means for concurrent edits.
func (s *Service) RenameUnit(ctx context.Context, tx tenant.Tx, id, name string) error {
	name, err := names.Clean(name)
	if err != nil {
		return fmt.Errorf("rename unit: %w", err)
	}
	if err := tenant.CheckID(id); err != nil {
		return fmt.Errorf("rename unit: %w", err)
	}
	if err := s.LockOrg(ctx, tx); errors.Is(err, tenant.ErrNotFound) {
		return fmt.Errorf("rename unit %q: %w", id, err)
	} else if err != nil {
		return fmt.Errorf("rename unit: %w", err)
	}
	if err := s.store.RenameUnit(ctx, tx, id, name); err != nil {
		return fmt.Errorf("rename unit %q: %w", id, err)
	}
	return nil
}

// MoveUnit puts unit id, with its subtree, under newParentID in the
// organisation tx is scoped to (AC-01). If either unit is not this
// organisation's, MoveUnit returns an error wrapping tenant.ErrNotFound; for the
// root, one wrapping ErrMoveRoot; for a move under the unit itself or one of
// its descendants, one wrapping ErrCycle; and if a child of the new parent has
// the unit's name, one wrapping ErrDuplicateName. A move under the unit's
// current parent changes nothing. Every refusal leaves tx usable: the unit
// stays where it was, and what tx did before is kept.
//
// The database refuses to move the root, but not a cycle below it, so
// MoveUnit is what keeps the tree whole: it checks the move against the tree
// as it stands once it holds the organisation's lock.
//
// Every unit edit (AddUnit, RenameUnit, MoveUnit, SetBoundary) takes that
// lock before it reads or writes a unit, and holds it until tx ends. The
// edits of one organisation thus take turns, each taking the lock first, so
// two transactions that each stay in one organisation, as every transaction
// db.InOrg runs does, and edit units only through them never deadlock
// (SQLSTATE 40P01). A transaction re-scoped to another organisation part-way
// may: it holds the first organisation's lock while it waits for the
// second's. Edits in different organisations do not wait for each other. At
// read committed, an edit waits for a concurrent transaction that has edited
// the same organisation to end, then goes ahead against the tree as that
// transaction left it, and never fails with a serialization error. At
// repeatable read or serializable, an edit in a transaction whose snapshot
// predates an edit committed since in the same organisation fails with a
// serialization error (SQLSTATE 40001) instead of working on a stale tree;
// retry the transaction.
func (s *Service) MoveUnit(ctx context.Context, tx tenant.Tx, id, newParentID string) error {
	if err := tenant.CheckID(id); err != nil {
		return fmt.Errorf("move unit: %w", err)
	}
	if err := tenant.CheckID(newParentID); err != nil {
		return fmt.Errorf("move unit: new parent: %w", err)
	}
	// The tree holds IDs as PostgreSQL writes them, in lower case.
	id, newParentID = strings.ToLower(id), strings.ToLower(newParentID)

	// Two moves each checked against a tree without the other could together
	// form a cycle, so the check needs the lock.
	if err := s.LockOrg(ctx, tx); errors.Is(err, tenant.ErrNotFound) {
		return fmt.Errorf("move unit %q: %w", id, err)
	} else if err != nil {
		return fmt.Errorf("move unit: %w", err)
	}
	tree, err := s.LoadTree(ctx, tx)
	if err != nil {
		return fmt.Errorf("move unit: %w", err)
	}
	// The tree holds only this organisation's units, so another
	// organisation's unit is unknown to it, as is one that exists nowhere.
	if err := tree.CheckMove(id, newParentID); errors.Is(err, ErrUnknownUnit) {
		return fmt.Errorf("move unit: %w: %w", tenant.ErrNotFound, err)
	} else if err != nil {
		return fmt.Errorf("move unit: %w", err)
	}
	if err := s.store.MoveUnit(ctx, tx, id, newParentID); err != nil {
		return fmt.Errorf("move unit %q: %w", id, err)
	}
	return nil
}

// UnitChange is a change to a unit: each field that is not nil is changed.
type UnitChange struct {
	Name     *string
	ParentID *string // the new parent, for a move with the unit's subtree
	Boundary *bool
}

// UpdateUnit applies ch to unit id in the organisation tx is scoped to, in one
// statement, and returns the unit as it then is (AC-01, AC-02). The name is
// cleaned and checked as AddUnit does, and a move checked as MoveUnit does,
// against the tree as it stands once UpdateUnit holds the organisation's
// lock. Because the fields change together, a name need only be free under
// the parent the unit ends up under. A change with no field set changes
// nothing and returns the unit. The errors are those of RenameUnit, MoveUnit
// and SetBoundary; every refusal leaves tx usable, with the unit unchanged
// and what tx did before kept.
func (s *Service) UpdateUnit(ctx context.Context, tx tenant.Tx, id string, ch UnitChange) (Unit, error) {
	if err := tenant.CheckID(id); err != nil {
		return Unit{}, fmt.Errorf("update unit: %w", err)
	}
	id = strings.ToLower(id)
	var name, parentID *string
	if ch.Name != nil {
		n, err := names.Clean(*ch.Name)
		if err != nil {
			return Unit{}, fmt.Errorf("update unit: %w", err)
		}
		name = &n
	}
	if ch.ParentID != nil {
		if err := tenant.CheckID(*ch.ParentID); err != nil {
			return Unit{}, fmt.Errorf("update unit: new parent: %w", err)
		}
		p := strings.ToLower(*ch.ParentID)
		parentID = &p
	}
	if err := s.LockOrg(ctx, tx); errors.Is(err, tenant.ErrNotFound) {
		return Unit{}, fmt.Errorf("update unit %q: %w", id, err)
	} else if err != nil {
		return Unit{}, fmt.Errorf("update unit: %w", err)
	}
	if parentID != nil {
		tree, err := s.LoadTree(ctx, tx)
		if err != nil {
			return Unit{}, fmt.Errorf("update unit: %w", err)
		}
		if err := tree.CheckMove(id, *parentID); errors.Is(err, ErrUnknownUnit) {
			return Unit{}, fmt.Errorf("update unit: %w: %w", tenant.ErrNotFound, err)
		} else if err != nil {
			return Unit{}, fmt.Errorf("update unit: %w", err)
		}
	}
	u, err := s.store.UpdateUnit(ctx, tx, id, name, parentID, ch.Boundary)
	if err != nil {
		return Unit{}, fmt.Errorf("update unit %q: %w", id, err)
	}
	return u, nil
}

// SetBoundary marks unit id as a trading boundary, or unmarks it, in the
// organisation tx is scoped to (AC-02). Unmarking the root returns an error
// wrapping ErrRootBoundary, because the root is always a boundary. A unit that
// is not this organisation's returns an error wrapping tenant.ErrNotFound. Every
// refusal leaves tx usable: the unit keeps its mark, and what tx did before is
// kept. Like every unit edit, SetBoundary first takes the organisation's lock;
// see MoveUnit for what that means for concurrent edits.
func (s *Service) SetBoundary(ctx context.Context, tx tenant.Tx, id string, boundary bool) error {
	if err := tenant.CheckID(id); err != nil {
		return fmt.Errorf("set boundary: %w", err)
	}
	if err := s.LockOrg(ctx, tx); errors.Is(err, tenant.ErrNotFound) {
		return fmt.Errorf("set boundary on unit %q: %w", id, err)
	} else if err != nil {
		return fmt.Errorf("set boundary: %w", err)
	}
	if err := s.store.SetBoundary(ctx, tx, id, boundary); err != nil {
		return fmt.Errorf("set boundary on unit %q: %w", id, err)
	}
	return nil
}

// LockOrg takes the organisation's lock for tx, until tx ends, so that the
// edits of one organisation take turns (see MoveUnit). It returns
// tenant.ErrNotFound itself if no organisation scopes tx, or tx names one
// that does not exist: tx then sees no unit, so the unit an edit names is not
// found. Any other error says the lock failed.
//
// Every unit edit takes the lock itself. A caller takes it first when it
// reads the tree to decide whether to edit, as an authorisation check does,
// so that it decides on the tree the edit will change; taking it again in
// the same transaction is harmless.
func (s *Service) LockOrg(ctx context.Context, tx tenant.Tx) error {
	return s.store.LockOrg(ctx, tx)
}
```

`core/org/settings.go`:

```go
package org

import (
	"context"
	"errors"
	"slices"

	"github.com/ChanatpakornS/Vein/src/server/core/tenant"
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
// an error wrapping tenant.ErrNotFound without one.
func (s *Service) GetSettings(ctx context.Context, tx tenant.Tx) (Settings, error) {
	return s.store.GetSettings(ctx, tx)
}

// LockSettings locks the row of the organisation tx is scoped to until tx
// ends, so that a change to its settings or LINE channel reads the values
// it replaces with no other change in between. An organisation that does
// not exist returns an error wrapping tenant.ErrNotFound.
func (s *Service) LockSettings(ctx context.Context, tx tenant.Tx) error {
	return s.store.LockSettings(ctx, tx)
}

// UpdateSettings sets the settings of the organisation tx is scoped to. A
// cutoff outside 1 to MaxTradeCutoffHours returns ErrInvalidCutoff, and a
// language not in Languages ErrInvalidLanguage, before the database is
// reached. It writes in a savepoint, so a refusal leaves tx usable.
func (s *Service) UpdateSettings(ctx context.Context, tx tenant.Tx, in Settings) error {
	if in.TradeCutoffHours < 1 || in.TradeCutoffHours > MaxTradeCutoffHours {
		return ErrInvalidCutoff
	}
	if !slices.Contains(Languages, in.DefaultLanguage) {
		return ErrInvalidLanguage
	}
	return s.store.UpdateSettings(ctx, tx, in)
}
```

`core/org/setup.go`:

```go
package org

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/core/tenant"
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
func (s *Service) Checklist(ctx context.Context, tx tenant.Tx) ([]SetupStep, error) {
	done, err := s.store.DoneSteps(ctx, tx)
	if err != nil {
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
// tenant.ErrNotFound before the database is reached.
func (s *Service) MarkStep(ctx context.Context, tx tenant.Tx, step string, done bool, at time.Time) (bool, error) {
	if !slices.Contains(SetupSteps, step) {
		return false, fmt.Errorf("setup step %q: %w", step, tenant.ErrNotFound)
	}
	return s.store.MarkStep(ctx, tx, step, done, at)
}
```

- [ ] **Step 2: Write the adapter.** `adapter/postgres/org/store.go`:

```go
// Package org is the organisation's PostgreSQL store: the SQL of core/org's
// Store and Directory, with the savepoints, ID checks and constraint mapping
// of the tenancy rules (src/server/README.md, rules 7 to 10).
package org

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/adapter/postgres"
	"github.com/ChanatpakornS/Vein/src/server/core/org"
	"github.com/ChanatpakornS/Vein/src/server/core/tenant"
	"github.com/ChanatpakornS/Vein/src/server/platform/db"
)

// Store is core/org's Store over the transaction a postgres.UnitOfWork
// opened. It holds nothing; its zero value is ready.
type Store struct{}

// unitColumns are the columns scanUnit reads, in its order.
const unitColumns = "id::text, COALESCE(parent_id::text, ''), name, is_trading_boundary"

func scanUnit(row pgx.Row) (org.Unit, error) {
	var u org.Unit
	err := row.Scan(&u.ID, &u.ParentID, &u.Name, &u.Boundary)
	return u, err
}

// InsertOrg writes the organisation and its root unit in one savepoint. The
// organisation's ID is the transaction's own, current_org_id(); without one
// nothing is inserted and an error wraps tenant.ErrNotFound.
func (Store) InsertOrg(ctx context.Context, tx tenant.Tx, name, slug string) (org.Org, error) {
	o := org.Org{Name: name, Slug: slug}
	err := db.InSavepoint(ctx, postgres.PGX(tx), func(sp pgx.Tx) error {
		err := sp.QueryRow(ctx,
			"INSERT INTO orgs (id, name, slug) SELECT current_org_id(), $1, NULLIF($2, '') WHERE current_org_id() IS NOT NULL RETURNING id::text, time_zone",
			name, slug,
		).Scan(&o.ID, &o.TimeZone)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("organisation: %w", tenant.ErrNotFound)
		}
		if err != nil {
			return orgWriteError(err)
		}
		if err := sp.QueryRow(ctx,
			"INSERT INTO units (name, is_trading_boundary) VALUES ($1, true) RETURNING id::text", name,
		).Scan(&o.RootUnitID); err != nil {
			return orgWriteError(err)
		}
		return nil
	})
	if err != nil {
		return org.Org{}, err
	}
	return o, nil
}

// Get reads the organisation tx is scoped to, with its root unit.
func (Store) Get(ctx context.Context, tx tenant.Tx) (org.Org, error) {
	var o org.Org
	err := postgres.PGX(tx).QueryRow(ctx, `
		SELECT o.id::text, o.name, coalesce(o.slug, ''), o.time_zone, u.id::text
		FROM orgs o JOIN units u ON u.org_id = o.id AND u.parent_id IS NULL
		WHERE o.id = current_org_id()`,
	).Scan(&o.ID, &o.Name, &o.Slug, &o.TimeZone, &o.RootUnitID)
	if errors.Is(err, pgx.ErrNoRows) {
		return org.Org{}, fmt.Errorf("organisation: %w", tenant.ErrNotFound)
	}
	if err != nil {
		return org.Org{}, fmt.Errorf("get organisation: %w", err)
	}
	return o, nil
}

// LockOrg writes the row of the organisation tx is scoped to, unchanged, so
// that the row stays locked until tx ends. A write, not SELECT ... FOR
// UPDATE: under repeatable read and serializable, a row lock lets through a
// transaction whose snapshot predates an edit committed since, while writing
// a row that another transaction wrote since the snapshot fails with a
// serialization error. It writes outside any savepoint, so that a refused
// write, which rolls back only its savepoint, does not release the lock
// (rule 10's one exception).
func (Store) LockOrg(ctx context.Context, tx tenant.Tx) error {
	tag, err := postgres.PGX(tx).Exec(ctx, "UPDATE orgs SET id = id WHERE id = current_org_id()")
	if err != nil {
		return fmt.Errorf("lock organisation: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return tenant.ErrNotFound
	}
	return nil
}

// Units reads every unit tx sees.
func (Store) Units(ctx context.Context, tx tenant.Tx) ([]org.Unit, error) {
	rows, err := postgres.PGX(tx).Query(ctx, "SELECT "+unitColumns+" FROM units ORDER BY id")
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (org.Unit, error) { return scanUnit(row) })
}

// GetUnit reads unit id, a checked ID.
func (Store) GetUnit(ctx context.Context, tx tenant.Tx, id string) (org.Unit, error) {
	u, err := scanUnit(postgres.PGX(tx).QueryRow(ctx, "SELECT "+unitColumns+" FROM units WHERE id = $1", id))
	if errors.Is(err, pgx.ErrNoRows) {
		return org.Unit{}, fmt.Errorf("unit %q: %w", id, tenant.ErrNotFound)
	}
	if err != nil {
		return org.Unit{}, fmt.Errorf("get unit %q: %w", id, err)
	}
	return u, nil
}

// AddUnit inserts the unit in a savepoint. The parent is selected, so
// row-level security decides whether it exists: another organisation's unit
// selects no row, nothing is inserted, and the error wraps
// tenant.ErrNotFound.
func (Store) AddUnit(ctx context.Context, tx tenant.Tx, parentID, name string) (org.Unit, error) {
	var u org.Unit
	err := db.InSavepoint(ctx, postgres.PGX(tx), func(sp pgx.Tx) error {
		var err error
		u, err = scanUnit(sp.QueryRow(ctx,
			"INSERT INTO units (parent_id, name) SELECT id, $2 FROM units WHERE id = $1 RETURNING "+unitColumns,
			parentID, name))
		if err != nil {
			return unitWriteError(err)
		}
		return nil
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return org.Unit{}, fmt.Errorf("parent unit %q: %w", parentID, tenant.ErrNotFound)
	}
	if err != nil {
		return org.Unit{}, err
	}
	return u, nil
}

// RenameUnit writes unit id's name.
func (Store) RenameUnit(ctx context.Context, tx tenant.Tx, id, name string) error {
	return execUnitWrite(ctx, tx, "UPDATE units SET name = $2 WHERE id = $1", id, name)
}

// MoveUnit writes unit id's parent.
func (Store) MoveUnit(ctx context.Context, tx tenant.Tx, id, parentID string) error {
	return execUnitWrite(ctx, tx, "UPDATE units SET parent_id = $2 WHERE id = $1", id, parentID)
}

// SetBoundary writes whether unit id is a trading boundary.
func (Store) SetBoundary(ctx context.Context, tx tenant.Tx, id string, boundary bool) error {
	return execUnitWrite(ctx, tx, "UPDATE units SET is_trading_boundary = $2 WHERE id = $1", id, boundary)
}

// UpdateUnit writes the fields that are not nil in one statement, in a
// savepoint, and returns the unit as it then is.
func (Store) UpdateUnit(ctx context.Context, tx tenant.Tx, id string, name, parentID *string, boundary *bool) (org.Unit, error) {
	var u org.Unit
	err := db.InSavepoint(ctx, postgres.PGX(tx), func(sp pgx.Tx) error {
		var err error
		u, err = scanUnit(sp.QueryRow(ctx, `
			UPDATE units SET name = coalesce($2, name), parent_id = coalesce($3::uuid, parent_id),
			                 is_trading_boundary = coalesce($4, is_trading_boundary)
			WHERE id = $1 RETURNING `+unitColumns,
			id, name, parentID, boundary))
		if errors.Is(err, pgx.ErrNoRows) {
			return tenant.ErrNotFound
		}
		if err != nil {
			return unitWriteError(err)
		}
		return nil
	})
	if err != nil {
		return org.Unit{}, err
	}
	return u, nil
}

// execUnitWrite runs one statement that writes units in a savepoint of tx (see
// db.InSavepoint). It returns tenant.ErrNotFound itself if the statement wrote
// no row, as when the unit it names is not one of the organisation's, and the
// error unitWriteError makes of a failure.
func execUnitWrite(ctx context.Context, tx tenant.Tx, sql string, args ...any) error {
	return db.InSavepoint(ctx, postgres.PGX(tx), func(sp pgx.Tx) error {
		tag, err := sp.Exec(ctx, sql, args...)
		if err != nil {
			return unitWriteError(err)
		}
		if tag.RowsAffected() == 0 {
			return tenant.ErrNotFound
		}
		return nil
	})
}

// GetSettings reads the organisation's settings.
func (Store) GetSettings(ctx context.Context, tx tenant.Tx) (org.Settings, error) {
	var s org.Settings
	err := postgres.PGX(tx).QueryRow(ctx, "SELECT trade_cutoff_hours, default_language FROM orgs WHERE id = current_org_id()").
		Scan(&s.TradeCutoffHours, &s.DefaultLanguage)
	if errors.Is(err, pgx.ErrNoRows) {
		return org.Settings{}, fmt.Errorf("settings: %w", tenant.ErrNotFound)
	}
	if err != nil {
		return org.Settings{}, fmt.Errorf("get settings: %w", err)
	}
	return s, nil
}

// LockSettings locks the organisation's row for update until tx ends.
func (Store) LockSettings(ctx context.Context, tx tenant.Tx) error {
	var one int
	err := postgres.PGX(tx).QueryRow(ctx, "SELECT 1 FROM orgs WHERE id = current_org_id() FOR UPDATE").Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("settings: %w", tenant.ErrNotFound)
	}
	if err != nil {
		return fmt.Errorf("lock settings: %w", err)
	}
	return nil
}

// UpdateSettings writes the settings, checked, in a savepoint.
func (Store) UpdateSettings(ctx context.Context, tx tenant.Tx, s org.Settings) error {
	return db.InSavepoint(ctx, postgres.PGX(tx), func(sp pgx.Tx) error {
		tag, err := sp.Exec(ctx, "UPDATE orgs SET trade_cutoff_hours = $1, default_language = $2 WHERE id = current_org_id()",
			s.TradeCutoffHours, s.DefaultLanguage)
		if err != nil {
			return fmt.Errorf("update settings: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return fmt.Errorf("settings: %w", tenant.ErrNotFound)
		}
		return nil
	})
}

// DoneSteps reads when each finished setup step was finished.
func (Store) DoneSteps(ctx context.Context, tx tenant.Tx) (map[string]time.Time, error) {
	rows, err := postgres.PGX(tx).Query(ctx, "SELECT step, done_at FROM setup_steps")
	if err != nil {
		return nil, err
	}
	done := map[string]time.Time{}
	var step string
	var at time.Time
	if _, err := pgx.ForEachRow(rows, []any{&step, &at}, func() error {
		done[step] = at
		return nil
	}); err != nil {
		return nil, err
	}
	return done, nil
}

// MarkStep inserts or deletes step's row.
func (Store) MarkStep(ctx context.Context, tx tenant.Tx, step string, done bool, at time.Time) (bool, error) {
	q := "DELETE FROM setup_steps WHERE step = $1"
	args := []any{step}
	if done {
		q = "INSERT INTO setup_steps (step, done_at) VALUES ($1, $2) ON CONFLICT (org_id, step) DO NOTHING"
		args = append(args, at)
	}
	tag, err := postgres.PGX(tx).Exec(ctx, q, args...)
	if err != nil {
		return false, fmt.Errorf("mark setup step %q: %w", step, err)
	}
	return tag.RowsAffected() == 1, nil
}
```

`adapter/postgres/org/directory.go`:

```go
package org

import (
	"context"
	"fmt"

	"github.com/ChanatpakornS/Vein/src/server/core/tenant"
	"github.com/ChanatpakornS/Vein/src/server/platform/db"
)

// Directory is core/org's Directory on the application role's pool: the
// reads that no organisation's transaction scopes.
type Directory struct {
	Pool *db.AppPool
}

// NewID returns a new organisation ID from PostgreSQL.
func (d Directory) NewID(ctx context.Context) (string, error) {
	var id string
	if err := d.Pool.QueryRow(ctx, "SELECT gen_random_uuid()::text").Scan(&id); err != nil {
		return "", err
	}
	return id, nil
}

// IDBySlug reads the ID through the reviewed SECURITY DEFINER function
// org_by_slug, the one read that crosses organisations (rule 6), outside any
// organisation's transaction (rule 7).
func (d Directory) IDBySlug(ctx context.Context, slug string) (string, error) {
	var id *string
	if err := d.Pool.QueryRow(ctx, "SELECT public.org_by_slug($1)::text", slug).Scan(&id); err != nil {
		return "", fmt.Errorf("find organisation by address: %w", err)
	}
	if id == nil {
		return "", fmt.Errorf("organisation address: %w", tenant.ErrNotFound)
	}
	return *id, nil
}
```

`adapter/postgres/org/errors.go` (today's two mappers, returning core's
sentinels):

```go
package org

import (
	"github.com/ChanatpakornS/Vein/src/server/core/org"
	"github.com/ChanatpakornS/Vein/src/server/core/tenant"
	"github.com/ChanatpakornS/Vein/src/server/platform/db"
)

// orgWriteError returns the package's error for a write to orgs or units that
// one of their constraints refused, and err itself for any other failure,
// which callers log and never show. It does not pass the database's error on,
// because its detail repeats the row's values.
func orgWriteError(err error) error {
	switch {
	case db.ConstraintViolated(err, "orgs_slug_unique"):
		return org.ErrSlugTaken
	case db.ConstraintViolated(err, "orgs_slug_format"):
		return org.ErrInvalidSlug
	case db.ConstraintViolated(err, "orgs_name_check"), db.ConstraintViolated(err, "units_name_check"):
		return org.ErrEmptyName
	case db.ConstraintViolated(err, "orgs_name_length"), db.ConstraintViolated(err, "units_name_length"):
		return org.ErrInvalidName
	}
	return err
}

// unitWriteError returns the package's error for a write to units that one of
// its constraints refused, and err itself for any other failure. It does not
// pass the database's error on, because its detail repeats the row's values,
// such as the name. Several of these constraints back a check the edits make
// first, in Go; they refuse a write only if a concurrent statement got in
// between, or if the check and the schema came to disagree.
func unitWriteError(err error) error {
	switch {
	case db.ConstraintViolated(err, "units_sibling_name_unique"):
		return org.ErrDuplicateName
	case db.ConstraintViolated(err, "units_root_is_boundary"):
		return org.ErrRootBoundary
	case db.ConstraintViolated(err, "units_keep_root"):
		return org.ErrMoveRoot
	case db.ConstraintViolated(err, "units_not_own_parent"):
		return org.ErrCycle
	case db.ConstraintViolated(err, "units_parent_fk"):
		return tenant.ErrNotFound
	case db.ConstraintViolated(err, "units_name_check"):
		return org.ErrEmptyName
	case db.ConstraintViolated(err, "units_name_length"):
		return org.ErrInvalidName
	}
	return err
}
```

`adapter/postgres/org/orgtest/orgtest.go`:

```go
// Package orgtest runs the org service, wired over PostgreSQL as vein-api
// wires it, on a pgx transaction, under the names and signatures package org
// had before the plan of 2026-10-15 split it into core/org and
// adapter/postgres/org. Tests call it. Until their own ticket, the packages
// not yet split call it too; the architecture test keeps every moved
// package's production code off it.
package orgtest

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/core/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/wiring"
	"github.com/ChanatpakornS/Vein/src/server/platform/db"
)

// svc is the org service; its transaction-scoped methods use no pool.
var svc = wiring.New(nil).Org

// CreateOrg is org.Service.CreateOrg on pool.
func CreateOrg(ctx context.Context, pool *db.AppPool, name string) (org.Org, error) {
	return wiring.New(pool).Org.CreateOrg(ctx, name)
}

// Create is org.Service.Create on pool.
func Create(ctx context.Context, pool *db.AppPool, in org.NewOrg) (org.Org, error) {
	return wiring.New(pool).Org.Create(ctx, in)
}

// IDBySlug is org.Service.IDBySlug on pool.
func IDBySlug(ctx context.Context, pool *db.AppPool, slug string) (string, error) {
	return wiring.New(pool).Org.IDBySlug(ctx, slug)
}

// Insert is org.Service.Insert in tx.
func Insert(ctx context.Context, tx pgx.Tx, in org.NewOrg) (org.Org, error) {
	return svc.Insert(ctx, db.Scope(tx), in)
}

// Get is org.Service.Get in tx.
func Get(ctx context.Context, tx pgx.Tx) (org.Org, error) { return svc.Get(ctx, db.Scope(tx)) }

// GetUnit is org.Service.GetUnit in tx.
func GetUnit(ctx context.Context, tx pgx.Tx, id string) (org.Unit, error) {
	return svc.GetUnit(ctx, db.Scope(tx), id)
}

// LoadTree is org.Service.LoadTree in tx.
func LoadTree(ctx context.Context, tx pgx.Tx) (*org.Tree, error) {
	return svc.LoadTree(ctx, db.Scope(tx))
}

// LockOrg is org.Service.LockOrg in tx.
func LockOrg(ctx context.Context, tx pgx.Tx) error { return svc.LockOrg(ctx, db.Scope(tx)) }

// AddUnit is org.Service.AddUnit in tx.
func AddUnit(ctx context.Context, tx pgx.Tx, parentID, name string) (org.Unit, error) {
	return svc.AddUnit(ctx, db.Scope(tx), parentID, name)
}

// RenameUnit is org.Service.RenameUnit in tx.
func RenameUnit(ctx context.Context, tx pgx.Tx, id, name string) error {
	return svc.RenameUnit(ctx, db.Scope(tx), id, name)
}

// MoveUnit is org.Service.MoveUnit in tx.
func MoveUnit(ctx context.Context, tx pgx.Tx, id, newParentID string) error {
	return svc.MoveUnit(ctx, db.Scope(tx), id, newParentID)
}

// UpdateUnit is org.Service.UpdateUnit in tx.
func UpdateUnit(ctx context.Context, tx pgx.Tx, id string, ch org.UnitChange) (org.Unit, error) {
	return svc.UpdateUnit(ctx, db.Scope(tx), id, ch)
}

// SetBoundary is org.Service.SetBoundary in tx.
func SetBoundary(ctx context.Context, tx pgx.Tx, id string, boundary bool) error {
	return svc.SetBoundary(ctx, db.Scope(tx), id, boundary)
}

// GetSettings is org.Service.GetSettings in tx.
func GetSettings(ctx context.Context, tx pgx.Tx) (org.Settings, error) {
	return svc.GetSettings(ctx, db.Scope(tx))
}

// LockSettings is org.Service.LockSettings in tx.
func LockSettings(ctx context.Context, tx pgx.Tx) error { return svc.LockSettings(ctx, db.Scope(tx)) }

// UpdateSettings is org.Service.UpdateSettings in tx.
func UpdateSettings(ctx context.Context, tx pgx.Tx, s org.Settings) error {
	return svc.UpdateSettings(ctx, db.Scope(tx), s)
}

// Checklist is org.Service.Checklist in tx.
func Checklist(ctx context.Context, tx pgx.Tx) ([]org.SetupStep, error) {
	return svc.Checklist(ctx, db.Scope(tx))
}

// MarkStep is org.Service.MarkStep in tx.
func MarkStep(ctx context.Context, tx pgx.Tx, step string, done bool, at time.Time) (bool, error) {
	return svc.MarkStep(ctx, db.Scope(tx), step, done, at)
}
```

`core/app/app.go` gains `Org *org.Service`; `internal/wiring/wiring.go`:

```go
	uow := postgres.UnitOfWork{Pool: pool}
	return &app.Services{
		UoW: uow,
		Org: org.NewService(org.Deps{Store: orgpg.Store{}, Directory: orgpg.Directory{Pool: pool}, UoW: uow}),
	}
```

with `orgpg "…/adapter/postgres/org"` and `"…/core/org"` imported.

- [ ] **Step 3: Remove the old files and reroute the callers**, in `src/server`:

```sh
git rm -q internal/org/store.go internal/org/slug.go internal/org/units.go internal/org/settings.go internal/org/setup.go
python3 $TOOLS/go-reroute.py . org core/org adapter/postgres/org/orgtest CreateOrg,Create,Insert,GetUnit,LoadTree,IDBySlug,Get,AddUnit,RenameUnit,MoveUnit,UpdateUnit,SetBoundary,LockOrg,GetSettings,LockSettings,UpdateSettings,Checklist,MarkStep --skip core/org adapter/postgres/org
mkdir -p core/eligibility && git mv internal/eligibility/eligibility.go core/eligibility/
python3 $TOOLS/go-reroute.py . eligibility core/eligibility core/eligibility '' --skip core/eligibility
gofmt -w . && go build ./...
```

`go build ./...` passes; after Step 4, `go vet ./...` and the architecture
test name what is left by hand (verified list):
- `internal/httpapi/rosters_test.go` imports `core/org` but its `org` is a
  local variable: delete the import;
- `cmd/vein-api` may not use a test facade (the architecture test says so):
  in `createorg.go`, `services := wiring.New(pool)` before the
  transaction and `services.Org.Insert(ctx, db.Scope(tx), org.NewOrg{…})`;
  in `main.go`, `wiring.New(deps.Pool).Org.IDBySlug(ctx, slug)`.

- [ ] **Step 4: Move the tests.**

```sh
for f in tree_test.go tree_acceptance_test.go tree_units_test.go; do git mv internal/org/$f core/org/; done
for f in internal/org/*_test.go; do git mv $f adapter/postgres/org/; done
mkdir -p adapter/postgres/eligibility
git mv internal/eligibility/acceptance_test.go internal/eligibility/memberships_postgres_acceptance_test.go adapter/postgres/eligibility/
cp internal/eligibility/scenarios_test.go adapter/postgres/eligibility/helpers_test.go
git mv internal/eligibility/*_test.go core/eligibility/
```

In `adapter/postgres/org/units_internal_test.go`, qualify the sentinels
(`ErrDuplicateName` → `org.ErrDuplicateName`, and `ErrRootBoundary`,
`ErrMoveRoot`, `ErrCycle`, `ErrEmptyName`, `ErrInvalidName` alike) and
import `core/org`. `adapter/postgres/eligibility/helpers_test.go` is the
copy of the AC-24 scenarios the two PostgreSQL tests use, with a note that
`core/eligibility/scenarios_test.go` holds the same table, plus the two
helpers they borrowed from the pure tests: `const rnLevel = 2` and
`wantResult` (copied from `eligibility_acceptance_test.go`, with `reflect`
and `testing` imported). The story fixes the eight scenarios, so the copies
cannot drift without a story change.

Remove `"internal/org"` and `"internal/eligibility"` from `legacy`.

- [ ] **Step 5: Add a fake-based test** of one `org.Service` use case with
an in-memory `Store` and `tenanttest.UnitOfWork` (for example, that
`Create` refuses a reserved slug before asking the `Directory` for an ID),
named without an AC id. (Not written in the verification run.)

- [ ] **Step 6: Check** as Task 3, Step 5: `failing now: []`, the same
per-AC counts; `only after` lists only Step 5's test.
**Commit** `refactor(server): split org into core and its PostgreSQL store`.

### The context recipe (Tasks 6 to 15)

Tasks 6 to 15 repeat Task 5's steps on their contexts; only the lists
differ. **Unverified:** they were not replayed in the clone; Task 5 proves
the recipe, and A3 gives each context's files, ports and tests. Each task:

1. **Record** `/tmp/go-before.json` (the previous task's run).
2. **Write the core package**: `git mv` the files with no SQL; for each
   mixed file, keep the types, errors, checks and use-case flow as
   `Service` methods (same names and parameters, `tenant.Tx` for `pgx.Tx`,
   `tenant.CheckID` and `tenant.ErrNotFound` for `db.`'s), each SQL block
   replaced by a `Store` method or a port call (A2). Write `service.go`
   with `Store`, any `Directory`, the ports of A3's table, `Deps` and
   `NewService`.
3. **Write the adapter**: `adapter/postgres/<ctx>/store.go` with the SQL
   blocks as `Store` methods, `postgres.PGX(tx)` for `tx`, the mappers and
   scanners whole; `<ctx>test/<ctx>test.go` with every function of the
   list below, as `orgtest`'s. Add the service to `core/app` and
   `internal/wiring`, passing the services it calls as its ports.
4. **Reroute**: `git rm` the old files, then
   `python3 $TOOLS/go-reroute.py . <ctx> core/<ctx> adapter/postgres/<ctx>/<ctx>test <list> --skip core/<ctx> adapter/postgres/<ctx>`;
   `gofmt -w .`; `go build ./...`. A function used as a value, not called
   (`channelOf: line.GetChannel`, `var remindDue = trade.RemindDue`), is
   not rerouted: the compiler names it; point it at the facade or, in a
   moved package, at the port. `cmd/vein-api` calls the wired service, not
   the facade.
5. **Move the tests** per A3's table; qualify the sentinels in moved
   internal tests; fix the paths a test reads.
6. **Add one fake-based test** of the service, without an AC id.
7. **Check** as Task 3, Step 5, and remove the context from `legacy`.
   **Commit** `refactor(server): split <ctx> into core and its PostgreSQL store`.

### Task 6: Split track and shift types

**Goal:** `core/track` and `core/shifttype`, each with its `Service`, `Store` and facade (`tracktest`, `shifttypetest`). The recipe above, steps 1 to 7. **Unverified.**

| Context | Facade functions (`go-reroute.py`'s list) | Particular steps and risks |
|---|---|---|
| `track` | `Create,List` | `Create`'s savepoint writes the track and its ranks together: both statements stay in one `Store.Insert`. `cmd/vein-api/createorg.go` uses `services.Track.Create` |
| `shifttype` | `Create,Update,Get,List` | `ParseClock`, `Clock`, `CleanCode` and `Match` are pure and stay plain calls (rules, roster and rosterimport use them) |

**Commit** `refactor(server): split track and shift types`.

### Task 7: Split people

**Goal:** `core/people` with its `Service` and `Store`, and `peopletest`. The recipe above, steps 1 to 7. **Unverified.**

| Context | Facade functions (`go-reroute.py`'s list) | Particular steps and risks |
|---|---|---|
| `people` | `PlanImport,ApplyImport,List,Members,ByIDs,RemoveSecondary,SetActive,Create,AddSecondary,Get` | `Create` writes a person and their home membership in one statement, which the deferred `persons_home_required` checks at commit: keep it one statement. `PlanImport` locks the people it reads before planning (`TestAC05PlanImportLocksThePeopleItReads`): the lock stays the store's first statement. `staffid_test.go` reads `../../../platform/db/migrations/0011_staff_id_case.sql` |

**Commit** `refactor(server): split people`.

### Task 8: Split RBAC

**Goal:** `core/rbac` with its `Service` and `Store`, and `rbactest`. The recipe above, steps 1 to 7. **Unverified.**

| Context | Facade functions (`go-reroute.py`'s list) | Particular steps and risks |
|---|---|---|
| `rbac` | `CreateRole,ListRoles,RolePermissions,Assign,GetAssignment,Unassign,CheckNotLastOrgAdmin,GrantsOf,AssignedGrantsOf,ListAssignments,HoldersOf` | `rbac.go` (catalogue, `Grants`) is pure and moves whole with its two tests. `CheckNotLastOrgAdmin` reads and decides: the count is the store's, the refusal core's |

**Commit** `refactor(server): split RBAC`.

### Task 9: Split audit and notices

**Goal:** `core/audit` and `core/notice`, with `audittest` and `noticetest`. The recipe above, steps 1 to 7. **Unverified.**

| Context | Facade functions (`go-reroute.py`'s list) | Particular steps and risks |
|---|---|---|
| `audit` | `Record,RecordAll,List,About` | `Record` must stay in the caller's transaction: it takes the caller's `tenant.Tx` and opens none (`TestAC50EventCommitsAndRollsBackWithItsChange`). `audit_events` is append-only: the store only inserts and reads |
| `notice` | `RosterPublished,About,Digest,DigestShifts,List,MarkRead,GetSubscription,Subscribe,Unsubscribe,LockDueDigests,DigestSent` | `CheckDigestTime`, `Kind.ByLINE` and the push states are pure |

**Commit** `refactor(server): split audit and notices`.

### Task 10: Split rosters

**Goal:** `core/roster` over its `Store` and the `Orgs` port, and `rostertest`. The recipe above, steps 1 to 7. **Unverified.**

| Context | Facade functions (`go-reroute.py`'s list) | Particular steps and risks |
|---|---|---|
| `roster` | `GetScheduled,ScheduleOf,Find,Get,Ensure,Touch,Publish,Shifts,GetShift,LockShift,HeldBetween,Add,Change,Hand,AddVacancy,Remove,HeldBy,OnDay,ListedIn` | Port `Orgs` (`LockOrg`), wired to `App.Org`. The lock order, organisation then shift (`trade/state.go`'s comment), is the port calls' order: keep it. `roster.go`, `check.go`, `import.go` move whole |

**Commit** `refactor(server): split rosters`.

### Task 11: Split the rule engine

**Goal:** `core/rules`, whose `Checker` reads through ports, and `rulestest`. The recipe above, steps 1 to 7. **Unverified.**

| Context | Facade functions (`go-reroute.py`'s list) | Particular steps and risks |
|---|---|---|
| `rules` | `NewChecker,Check,TrackProfile,SetTrackProfile,Rows,Set,Clear` | `Checker` keeps its `tenant.Tx` and caches; its reads become the ports `Orgs`, `People`, `Schedules` and its `Store`. `trade` calls `rulestest.NewChecker` until Task 13. A test that counts the checker's reads by wrapping the `pgx.Tx` keeps working through `db.Scope` |

**Commit** `refactor(server): split the rule engine`.

### Task 12: Split sign-in and LINE

**Goal:** `core/auth`, `core/line`, their stores, `adapter/line`, `authtest`, and the line store's functions in `linetest`. The recipe above, steps 1 to 7. **Unverified.**

| Context | Facade functions (`go-reroute.py`'s list) | Particular steps and risks |
|---|---|---|
| `auth` | `Invite,SignInWithCode,SignIn,SetPassword,Lookup,SignOut,EndSessions` | `hash.go` and `secrets.go` (argon2 from `golang.org/x/crypto`) are core; `auth.Hasher` stays a parameter, as today. Code expiry, lockout and the waste-a-hash timing defence are core; the store only reads and writes |
| `line` | `SaveChannel,GetChannel,RemoveChannel,Begin,Claim,Link,Unlink,ClearLinks,Linked` | Facade in the existing `adapter/line/linetest` (no second package of that name), beside the fake `Messenger`. `login.go`, `messaging.go`, `http.go` → `adapter/line`, implementing `core/line`'s `Provider` and `Messenger`; `cmd/vein-api` imports it as `lineclient` beside `core/line` |

**Commit** `refactor(server): split sign-in and LINE`.

### Task 13: Split trading

**Goal:** `core/trade` over its `Store` and ten ports, and `tradetest`. The recipe above, steps 1 to 7. **Unverified.**

| Context | Facade functions (`go-reroute.py`'s list) | Particular steps and risks |
|---|---|---|
| `trade` | `ShiftsChanged,BackToDraft,Deactivated,Trades,PendingTakes,Approve,Reject,DigestDue,OpenFor,OpenUnchecked,Preview,Queue,Candidates,Reassign,TogglesFor,Release,Cancel,RemindDue,MakeRequest,Withdraw,Review,Pick,Approvers,Get,ActiveFor,Requests,GetRequest,ExpireDue,DueOrgs,Sweep,SweepOrgs,StartSweeper,PostVacancy,ActiveForShifts,MineOf`, and `CheckFor,NewCheckerFor,CloseListing,CloseRequest,PickRequest` (today `export_test.go`'s, now `Service` methods) | The largest: 4,050 lines and 9,199 of tests. Ports per A2 and A3. Keep the lock order `state.go` documents (the organisation, then the shift, then the listing; D20 of Plan 8) as the order of the port calls, and every `KeepsWrites` refusal, on which the handler commits. The AC-52 concurrency tests prove the order. `StartSweeper`'s `due` parameter stays for its tests. `trade/fixture_test.go` and `notify`'s tests call the facade. One commit; open question 4 offers a split |

**Commit** `refactor(server): split trading`.

### Task 14: Split the notifier and PDPA

**Goal:** `core/notify` and `core/pdpa`, their loops over the unit of work and their seams as `Deps`, with `notifytest` and `pdpatest`. The recipe above, steps 1 to 7. **Unverified.**

| Context | Facade functions (`go-reroute.py`'s list) | Particular steps and risks |
|---|---|---|
| `notify` | `DueOrgs,Round,Start,PushOrg` | The `remindDue` and `digestDue` seams become `Deps.Trade`; `export_test.go`'s `RecordEach`, `Claim`, `Batch` and `FailReminders` go to `notifytest`, building the service with a failing `Trade`. The claim, the push outside any transaction and the per-result record stay three units of work. `core/notify/notify.go` keeps the `"notify: round"` log line and its `"sent", d.`… keys, which `vein112_qa_acceptance_test.go` reads at `../../core/notify/notify.go` |
| `pdpa` | `AnonymiseOrgs,StartAnonymiser,Export,Erase,AnonymiseLapsed,LapsedOrgs` | `anonymiseLapsed` and `finishFor` become `Deps` fields. `core/pdpa/pdpa.go` keeps the `person.erased` and `person.data_exported` actions, which `vein112_qa_acceptance_test.go` reads at `../../core/pdpa/pdpa.go`. `cmd/vein-api/main.go` starts the two loops from `services.Notify` and `services.PDPA` |

**Commit** `refactor(server): split the notifier and PDPA`.

### Task 15: Split the spreadsheets into core and adapter/excel

**Goal:** The matching in `core/staffimport`, `core/rosterimport`, `core/rosterexport` and `core/spreadsheet`; `.xlsx` in `adapter/excel`. The recipe above, steps 1 to 7. **Unverified.**

| Context | Facade functions (`go-reroute.py`'s list) | Particular steps and risks |
|---|---|---|
| `sheet`, `staffimport`, `rosterimport`, `rosterexport` | none: no function takes a transaction | D7 and A3. `git mv internal/sheet adapter/excel/sheet`; its three sentinels move to `core/spreadsheet` and `sheet` keeps aliases. The `.xlsx` code becomes `adapter/excel` (`ReadStaffList`, `ReadRoster`, `Template`, `Workbook`, and `Spreadsheets`, whose methods are those). The one `excelize.ColumnNumberToName` call in `ResolveWithHolds` becomes a pure `columnName`, with a new adapter test comparing it to excelize's for columns 1 to 16,384. The excel tests move to `adapter/excel`, calling `excel.ReadStaffList` for `staffimport.Read` and alike. `texts_test.go` collects the roster problem codes from `../../core/rosterimport/*.go` and `../../adapter/excel/*.go`. `httpapi`, still in `legacy`, calls `adapter/excel` directly until Task 16 |

**Commit** `refactor(server): split the spreadsheets into core and adapter/excel`.

### Task 16: Move the HTTP adapter onto the services

**Goal:** `adapter/httpapi`, whose every handler calls `c.srv.App.<Ctx>`
in the request's one unit of work, and which imports no other adapter.

**Risk:** the largest diff after trade (6,782 lines, 66 test files), all
mechanical; `serve`'s transaction and response order must not move (A1).
**Unverified** beyond A1's shape.

- [ ] **Step 1:** `git mv internal/httpapi adapter/httpapi`; rewrite its
import path everywhere; `openapi.json` moves with it.
- [ ] **Step 2:** `Deps` loses `Pool` and gains `App *app.Services` and
`Sheets` (an interface embedding `staffimport.Reader`,
`rosterimport.Reader`, `rosterimport.TemplateWriter` and
`rosterexport.Writer`). `core/app.Services` gains
`Health interface{ Ping(context.Context) error }`, which wiring sets to the
pool. `serve` runs `s.App.UoW.InOrg` (A1's code); `call.tx` is a
`tenant.Tx`; `orgOf` calls `s.App.Org.IDBySlug`; `healthz` calls
`s.App.Health.Ping`; the body preparers take the `Sheets`.
- [ ] **Step 3:** every facade call becomes the service's:

```sh
sed -i -E 's/\b(org|track|shifttype|people|rbac|audit|notice|roster|rules|auth|line|trade|notify|pdpa)test\.([A-Z][A-Za-z]*)\(c\.ctx, c\.tx/c.srv.App.\u\1.\2(c.ctx, c.tx/g' adapter/httpapi/*.go
```

then fix the field names the sed cannot guess (`App.Shifttype` →
`App.ShiftType`, `App.Pdpa` → `App.PDPA`, `App.Rbac` → `App.RBAC`) and the
calls not of that shape, which `go build` lists. In the tests,
`Deps{Pool: pool, …}` becomes `Deps{App: wiring.New(pool), Sheets: excel.Spreadsheets{}, …}`
(37 constructions in 16 files); fixtures keep the facades.
- [ ] **Step 4:** `scripts/api-types.mjs` reads
`../../server/adapter/httpapi/openapi.json`; `pnpm gen:api` rewrites only
`schema.ts`'s header line, and `pnpm check:api` passes.
`vein112_qa_acceptance_test.go` reads `../../adapter/httpapi/pdpa.go`.
Remove `"internal/httpapi"` from `legacy`.
- [ ] **Step 5: Check** (Go and web) and **commit**
`refactor(server): move the HTTP adapter onto the services`.

### Task 17: Make cmd/vein-api the composition root and close the legacy list

**Goal:** `cmd/vein-api` builds `services := wiring.New(pool)` once and
injects it: `httpapi.NewServer(httpapi.Deps{App: services, Sheets:
excel.Spreadsheets{}, LINE: …})`; the sweep, notifier and anonymiser start
from `services.Trade`, `services.Notify` and `services.PDPA`; `create-org`
opens `services.UoW.InOrg` and calls the services in it, with the ID it
reads today. `legacy` is empty, so a package under `internal/` other than
`wiring` and `architecture` fails the architecture test. **Risk:** low; the
`cmd/vein-api` journeys run the whole server. **Unverified.**
**Commit** `refactor(server): make cmd/vein-api the composition root`.

### Task 18: Update the docs

**Goal:** A6's table, every row. **Risk:** none to behaviour; the
`vein069`/`vein072`/`vein112` tests read some of these files, so run
`go test ./cmd/vein-api/` after editing. **Commit**
`docs: the server's layers and the web app's feature folders`.

## Proof of no change

Every task proves three things before it is done.

1. **The Go tests are the same tests with the same results.**
   `python3 $TOOLS/gocmp.py /tmp/go-before.json /tmp/go-after.json` on two
   `go test -race -count=1 -json ./... -skip '^TestAC60InstallSh'` runs
   prints `failing now: []`, `per-AC counts equal: True`, `only before: []`,
   and in `only after` exactly the task's new tests (none carries an AC
   id). It compares by test name, not package, as `ac_coverage.py` counts;
   it folds random slugs in subtest names; it leaves out the `install.sh`
   tests, which CI runs as root in a step of their own and which no task
   touches.
2. **The web tests are the same titles with the same results** (Task 1,
   Step 5's snippet), and Playwright's 46 pass.
3. **The story's AC table is unchanged.** Before Task 1 and after each task:

```sh
cd src/web && pnpm test:json && pnpm build && pnpm test:e2e && cd ../..
python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --run \
  --results src/web/test-results/vitest.json --results src/web/test-results/playwright.json --check > /tmp/ac-after.md
diff <(grep '^| AC-' /tmp/ac-before.md) <(grep '^| AC-' /tmp/ac-after.md)
```

   Expected: exit 0, every AC `pass`, no row different: each AC keeps its
   tickets, its count of passing tests and its status. Record
   `/tmp/ac-before.md` with this same command before Task 1; `Tests read`
   may only grow. At `d286317` the table reads 62 ACs, all `pass` (AC-01
   790 pass … AC-58 2,676 … AC-62 72). The refactor's tickets name no AC,
   so no row's Tickets column changes.

**What the verification run showed** (throwaway clone of `d286317`, PostgreSQL 16):
- After Tasks 1 and 2, the command above exits 0 with all 62 ACs `pass`
  and every row identical to the table recorded at `d286317`.
- Tasks 1 and 2, replayed from a clean tree by their scripts:
  `format:check`, `lint`, `typecheck`, `check:api`, Vitest (65 files, 912
  tests: the 898 titles of the baseline, unchanged, plus the 14 boundary
  tests), `build`, Playwright (46, unchanged), and the two Go tests that
  read the texts all pass; git sees 132 of the moves as renames.
- Task 3, replayed alone: the whole Go suite passes; 9,096 → 9,116 tests,
  per-AC counts equal, the 20 new tests as listed.
- Tasks 3 to 5 together: the whole Go suite passes; per-AC counts equal;
  the architecture test passes, and fails on a planted `pgx` import, a
  planted `net/http` import and a planted service that opens a unit of work
  inside a transaction.
- A2's `trade` example and its two fake-based tests compile and pass in a
  scratch package.
- **Unverified:** Tasks 6 to 18 (the recipe is Task 5's, which ran); every
  `Store`, port and facade list of A3 beyond `org` was read from the code,
  not compiled.

## Not in this plan

- **Any change of behaviour:** no route, status, error code, text,
  migration, schema, setting or log line changes. `go.mod`, `go.sum`,
  `package.json` and `pnpm-lock.yaml` do not change: no package is added
  (the architecture test uses `go list`, not `golang.org/x/tools`; the
  boundary rule is ESLint's own).
- **Retiring the `<ctx>test` facades** in favour of tests that call
  `wiring.New(pool)` directly: a later cleanup, if wanted.
- **Splitting the ten journey test files** so each feature keeps its own
  screens' tests: a later ticket (open question 8).
- **Moving the web app's i18n texts per feature:** they stay one file per
  language in `src/lib/i18n`, which the Go tests read.
- **Generated mocks:** fakes stay hand-written, a few lines each.
- **`AGENTS.md`'s "What this repository is"**, which still calls `src/`
  empty: a documentation fix outside this refactor (open question 12).

## Open questions

The product owner answers these at the design gate; each has a recommended
answer, which the decisions above already assume.

1. **The HTTP adapter's directory.** The decision asked for `adapter/http`.
   A package `http` there would shadow `net/http` in every one of its files,
   and `go-standards` wants a package named as its directory. Recommended:
   `adapter/httpapi`, package `httpapi`, as today. Alternative:
   `adapter/http` with package `http` and `nethttp "net/http"` in 30 files.
2. **The tickets' story field.** CI checks every done ticket with
   `ac_coverage.py --ticket`, which knows only the M1 story's tickets; a
   ticket naming no story would fail CI once done. Recommended:
   `story:` the M1 story, `acs: []` (enablers), `plan:` this file, so no AC
   changes status and the story review stays valid. Alternative: change CI
   to pass only the M1 story's done tickets, and give these tickets
   `story: none`.
3. **The `<ctx>test` facades.** Recommended: one package per context that
   keeps the old functions over the wired service, for tests for good and
   for the packages not yet moved until their task; the architecture test
   refuses them in moved production code, so nothing lingers. Alternative:
   a temporary `legacy.go` in each adapter for the unmoved packages and a
   final task rewriting about 1,600 test calls to `wiring.New(pool).<Ctx>`.
4. **Trading in one ticket.** Task 13 moves 4,050 lines with 9,199 lines of
   tests: one large, mechanical commit. Recommended: one ticket, reviewed
   by the core package first and the adapter second. Alternative: two
   tickets (types, pure files and reads; then writes), with a transitional
   `internal/trade` calling the half already moved.
5. **Where the object graph is built.** Recommended: `internal/wiring`,
   called by `cmd/vein-api` and by tests, so both run one graph; only they
   may import it. Alternative: build it in `cmd/vein-api` alone and give
   each test package its own wiring, which can drift from production.
6. **The spreadsheets (D7).** Recommended: matching in core
   (`core/staffimport`, `core/rosterimport`, `core/rosterexport`), `.xlsx`
   in `adapter/excel` behind core ports, since the HTTP adapter may not
   import another adapter. Alternative: treat them as part of the HTTP
   adapter (`adapter/httpapi/excel`), which keeps today's files whole but
   puts AC-05's and AC-13's matching rules in an adapter.
7. **Fake-based tests.** Recommended: each context task adds at least one
   test of its service's orchestration with in-memory fakes, named without
   an AC id, so core is shown testable without PostgreSQL and no AC's count
   moves. Alternative: add none now.
8. **Tests that render two features.** Recommended: the ten such files
   move whole to `src/journeys/`, which only tests use and which may import
   any feature. Alternative: split each so its single-feature tests stay
   beside the feature (titles unchanged), in a later ticket.
9. **Shared pieces behind a feature's public surface.** Recommended: none;
   a feature imports no other feature, not even through an `index.ts`;
   what two features share is in `lib` or `components/ui` (B3).
   Alternative: let features export a small `index.ts` and allow imports
   of it, which the rule can permit per feature.
10. **Feature granularity.** Recommended: thirteen features, with the admin
    screens as six (`setup`, `structure`, `people`, `roles`, `rules`,
    `settings`), whose shared reads are `lib/api/reference.ts`.
    Alternative: one `admin` feature, which needs less in `lib`.
11. **AC-24's scenario table in two places.** The PostgreSQL tests of
    eligibility (adapter) and its pure tests (core) both use it.
    Recommended: copy the 39-line table and two helpers, since the story
    fixes the eight scenarios. Alternative: a `core/eligibility/eligibilitytest`
    package, renaming the table's fields to export them (about 30 edits).
12. **`AGENTS.md` still describes the repository as an empty template.**
    Recommended: correct it in its own small ticket, outside this refactor;
    Task 18 adds only the pointer of A6.
