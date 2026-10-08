// Package audit writes the append-only audit log (AC-50): who changed what,
// from which values to which, and when. The log is never changed or deleted;
// the database refuses both (migration 0008).
package audit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// ActorKind says what kind of actor made a change.
type ActorKind string

// The kinds of actor.
const (
	// ActorPerson is a signed-in person of the organisation.
	ActorPerson ActorKind = "person"
	// ActorOperator is someone running vein-api on the server, such as
	// vein-api create-org.
	ActorOperator ActorKind = "operator"
	// ActorSystem is Vein itself, such as a job that expires listings.
	ActorSystem ActorKind = "system"
)

// Actor is who made a change.
type Actor struct {
	Kind ActorKind
	// PersonID is the person, for ActorPerson. Record copies their name in.
	PersonID string
	// Name is the name to record for ActorOperator and ActorSystem; empty
	// for ActorPerson.
	Name string
}

// Person returns the actor for person personID.
func Person(personID string) Actor { return Actor{Kind: ActorPerson, PersonID: personID} }

// Operator is the actor for a command run on the server.
var Operator = Actor{Kind: ActorOperator, Name: "operator"}

// Event is one change.
type Event struct {
	// Action names the change as <thing>.<what happened>, such as
	// role.assigned.
	Action string
	// TargetType names the kind of thing changed, such as role_assignment.
	TargetType string
	// TargetID is the thing's ID, or empty.
	TargetID string
	// TargetLabel names the thing for people, as it was.
	TargetLabel string
	// ScopeUnitID is the unit whose subtree the change concerns, or empty
	// for the whole organisation.
	ScopeUnitID string
	// Before and After are the changed values, field by field, stored as a
	// flat JSON object; nil or empty stores none (SQL NULL). Each field is
	// chosen by hand and holds an ID, a display name or a plain value only,
	// never contact details, secrets, codes or hashes, because the log is
	// kept for the life of the contract and never scrubbed (decision A5).
	Before map[string]string
	After  map[string]string
}

// ErrInvalidEvent reports an event Record cannot store: a malformed action,
// target type or ID, or an actor of an unknown kind, a person actor with a
// name of its own, or another actor without one.
var ErrInvalidEvent = errors.New("invalid audit event")

var (
	actionFormat     = regexp.MustCompile(`^[a-z][a-z_]*(\.[a-z][a-z_]*)+$`)
	targetTypeFormat = regexp.MustCompile(`^[a-z][a-z_]*$`)
)

// Record appends ev, made by actor, to the audit log of the organisation tx
// is scoped to. Record it in the transaction that makes the change, so the
// change and its event commit or roll back together. A person actor, or a
// scope unit, that is not the organisation's returns an error wrapping
// db.ErrNotFound, as does a transaction no organisation scopes. Record
// writes in a savepoint, so a refusal leaves tx usable.
func Record(ctx context.Context, tx pgx.Tx, actor Actor, ev Event) error {
	return RecordAll(ctx, tx, actor, []Event{ev})
}

// RecordAll appends evs, all made by actor, in their order, as Record
// appends one, in one statement: an import's thousands of events cost one
// round trip. It records all of them or, refused, none; an empty evs
// records nothing.
func RecordAll(ctx context.Context, tx pgx.Tx, actor Actor, evs []Event) error {
	n := len(evs)
	actions, types, targets, labels, scopes := make([]string, n), make([]string, n), make([]string, n), make([]string, n), make([]string, n)
	befores, afters := make([][]byte, n), make([][]byte, n)
	for i, ev := range evs {
		if !actionFormat.MatchString(ev.Action) || !targetTypeFormat.MatchString(ev.TargetType) {
			return fmt.Errorf("record audit event: action or target type: %w", ErrInvalidEvent)
		}
		for _, id := range []string{ev.TargetID, ev.ScopeUnitID} {
			if id != "" && db.CheckID(id) != nil {
				return fmt.Errorf("record audit event: ID: %w", ErrInvalidEvent)
			}
		}
		actions[i], types[i], targets[i], labels[i], scopes[i] = ev.Action, ev.TargetType, ev.TargetID, ev.TargetLabel, ev.ScopeUnitID
		befores[i], afters[i] = marshal(ev.Before), marshal(ev.After)
	}
	switch actor.Kind {
	case ActorPerson:
		if err := db.CheckID(actor.PersonID); err != nil {
			return fmt.Errorf("record audit event: actor: %w", err)
		}
		// The name is copied from the person's row, never supplied.
		if actor.Name != "" {
			return fmt.Errorf("record audit event: actor: %w", ErrInvalidEvent)
		}
	case ActorOperator, ActorSystem:
		if actor.Name == "" || actor.PersonID != "" {
			return fmt.Errorf("record audit event: actor: %w", ErrInvalidEvent)
		}
	default:
		return fmt.Errorf("record audit event: actor kind: %w", ErrInvalidEvent)
	}
	if n == 0 {
		return nil
	}
	err := db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		// For a person, the name is copied from their row, which row-level
		// security shows only if they are the organisation's. The events go
		// in in their order, so their clock_timestamp() times keep it.
		tag, err := sp.Exec(ctx, `
			INSERT INTO audit_events (actor_kind, actor_person_id, actor_name, action, target_type,
			                          target_id, target_label, scope_unit_id, before, after)
			SELECT $1, p.id, coalesce(p.name, $3), e.action, e.target_type, NULLIF(e.target_id, '')::uuid, e.label,
			       NULLIF(e.scope, '')::uuid, e.before, e.after
			FROM unnest($4::text[], $5::text[], $6::text[], $7::text[], $8::text[], $9::jsonb[], $10::jsonb[])
			     WITH ORDINALITY AS e(action, target_type, target_id, label, scope, before, after, n)
			LEFT JOIN persons p ON p.id = NULLIF($2, '')::uuid
			WHERE current_org_id() IS NOT NULL AND ($1 = 'person') = (p.id IS NOT NULL)
			ORDER BY e.n`,
			string(actor.Kind), actor.PersonID, actor.Name, actions, types, targets, labels, scopes, befores, afters)
		if err != nil {
			return writeError(err)
		}
		// Fewer rows: the person is not the organisation's, or no
		// organisation scopes tx.
		if tag.RowsAffected() != int64(n) {
			return fmt.Errorf("actor or organisation: %w", db.ErrNotFound)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("record audit event: %w", err)
	}
	return nil
}

// marshal returns m as a JSON object, or nil, which stores SQL NULL, for a
// nil or empty m.
func marshal(m map[string]string) []byte {
	if len(m) == 0 {
		return nil
	}
	// The error is ignored because a map[string]string always marshals.
	b, _ := json.Marshal(m)
	return b
}

// writeError returns the package's error for an insert one of the table's
// constraints refused, and err itself for any other failure, which callers
// log and never show.
func writeError(err error) error {
	switch {
	case db.ConstraintViolated(err, "audit_events_actor_fk"):
		return fmt.Errorf("actor: %w", db.ErrNotFound)
	case db.ConstraintViolated(err, "audit_events_scope_unit_fk"):
		return fmt.Errorf("scope unit: %w", db.ErrNotFound)
	case db.ConstraintViolated(err, "audit_events_org_id_fkey"):
		return fmt.Errorf("organisation: %w", db.ErrNotFound)
	}
	return err
}
