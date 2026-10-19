package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

var createdAt = time.Date(2026, 10, 4, 9, 0, 0, 0, time.UTC)

// codeLine matches the line create-org prints the one-time code on.
var codeLine = regexp.MustCompile(`(?m)^One-time code: ([0-9A-Z]{5}-[0-9A-Z]{5}) \(valid until 2026-10-07T09:00:00Z\)$`)

func TestAC09CreateOrgInvitesItsFirstOrgAdmin(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	slug := "co-" + randomHexString(t, 5)
	var out bytes.Buffer
	env := envOf(map[string]string{"VEIN_DATABASE_URL": pool.Config().ConnString(), "VEIN_BASE_DOMAIN": "vein.example"})
	err := createOrg(ctx, []string{
		"-name", "Wattana Hospital", "-slug", slug, "-admin-staff-id", "A0001", "-admin-name", "Somchai Jaidee",
	}, env, &out, createdAt)
	if err != nil {
		t.Fatalf("create-org: %v", err)
	}
	if !strings.Contains(out.String(), "Created Wattana Hospital at "+slug+".vein.example.") {
		t.Errorf("output = %q, want the sign-in address", out.String())
	}
	m := codeLine.FindStringSubmatch(out.String())
	if m == nil {
		t.Fatalf("output = %q, want a one-time code valid for 72 hours", out.String())
	}
	orgID, err := org.IDBySlug(ctx, pool, slug)
	if err != nil {
		t.Fatalf("IDBySlug(%q): %v", slug, err)
	}

	t.Run("AC-09/the output never holds the database password or URL", func(t *testing.T) {
		password := pool.Config().ConnConfig.Password
		if password == "" {
			t.Fatal("the test database URL has no password to look for")
		}
		if strings.Contains(out.String(), password) || strings.Contains(out.String(), pool.Config().ConnString()) {
			t.Errorf("output = %q holds the database password or URL", out.String())
		}
	})

	t.Run("AC-09/the printed code signs the first person in", func(t *testing.T) {
		err := testdb.InOrgRolledBack(t, pool, orgID, func(tx pgx.Tx) error {
			s, err := auth.SignInWithCode(ctx, tx, auth.DefaultHasher, "A0001", m[1], createdAt.Add(time.Hour))
			if err != nil {
				return err
			}
			p, err := auth.Lookup(ctx, tx, s.Token, createdAt.Add(time.Hour))
			if err != nil {
				return err
			}
			if p.Name != "Somchai Jaidee" || p.PasswordSet {
				t.Errorf("principal = %+v, want Somchai Jaidee with no password yet", p)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})

	t.Run("AC-06/the first person holds Org Admin at the root", func(t *testing.T) {
		testdb.InOrg(t, pool, orgID, func(tx pgx.Tx) error {
			o, err := org.Get(ctx, tx)
			if err != nil {
				return err
			}
			var personID string
			if err := tx.QueryRow(ctx, "SELECT id::text FROM persons WHERE staff_id = 'A0001'").Scan(&personID); err != nil {
				return err
			}
			grants, err := rbac.GrantsOf(ctx, tx, personID)
			if err != nil {
				return err
			}
			want := rbac.Grants{{UnitID: o.RootUnitID, Permissions: rbac.OrgAdmin.Permissions()}}
			if len(grants) != 1 || grants[0].UnitID != want[0].UnitID || !slices.Equal(grants[0].Permissions, want[0].Permissions) {
				t.Errorf("grants = %+v, want %+v", grants, want)
			}
			return nil
		})
	})

	t.Run("AC-50/each change is recorded with the operator as actor", func(t *testing.T) {
		testdb.InOrg(t, pool, orgID, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, "SELECT actor_kind || ':' || action FROM audit_events ORDER BY occurred_at")
			if err != nil {
				return err
			}
			got, err := pgx.CollectRows(rows, pgx.RowTo[string])
			if err != nil {
				return err
			}
			want := []string{"operator:org.created", "operator:track.created", "operator:person.created",
				"operator:role.assigned", "operator:person.invited"}
			if !slices.Equal(got, want) {
				t.Errorf("audit events = %q, want %q", got, want)
			}
			var leaks int
			if err := tx.QueryRow(ctx, "SELECT count(*) FROM audit_events WHERE after::text LIKE '%' || $1 || '%'", m[1]).Scan(&leaks); err != nil {
				return err
			}
			if leaks != 0 {
				t.Error("an audit event holds the one-time code")
			}
			return nil
		})
	})

	t.Run("AC-50/track.created records its rank names in one flat field", func(t *testing.T) {
		testdb.InOrg(t, pool, orgID, func(tx pgx.Tx) error {
			var after map[string]string
			if err := tx.QueryRow(ctx, "SELECT after FROM audit_events WHERE action = 'track.created'").Scan(&after); err != nil {
				return err
			}
			want := map[string]string{"name": "Administration", "ranks": `["Administrator"]`}
			if len(after) != len(want) || after["name"] != want["name"] || after["ranks"] != want["ranks"] {
				t.Errorf("track.created after = %q, want %q", after, want)
			}
			return nil
		})
	})

	t.Run("AC-50/the first person's events name their fields in camelCase, as the API does", func(t *testing.T) {
		testdb.InOrg(t, pool, orgID, func(tx pgx.Tx) error {
			o, err := org.Get(ctx, tx)
			if err != nil {
				return err
			}
			var personID, assignmentID string
			if err := tx.QueryRow(ctx, "SELECT person_id::text, id::text FROM role_assignments").Scan(&personID, &assignmentID); err != nil {
				return err
			}
			want := map[string]map[string]string{
				"person.created": {"staffId": "A0001", "name": "Somchai Jaidee", "homeUnitId": o.RootUnitID},
				"role.assigned":  {"id": assignmentID, "personId": personID, "unitId": o.RootUnitID, "role": "org_admin"},
				"person.invited": {"codeExpiresAt": "2026-10-07T09:00:00Z"},
			}
			for action, w := range want {
				var after map[string]string
				if err := tx.QueryRow(ctx, "SELECT after FROM audit_events WHERE action = $1", action).Scan(&after); err != nil {
					return err
				}
				if !maps.Equal(after, w) {
					t.Errorf("%s after = %q, want %q", action, after, w)
				}
			}
			return nil
		})
	})
}

func TestCreateOrgRefusesBeforeItCreatesAnything(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	taken := "co-" + randomHexString(t, 5)
	env := envOf(map[string]string{"VEIN_DATABASE_URL": pool.Config().ConnString()})
	if err := createOrg(ctx, []string{"-name", "First", "-slug", taken, "-admin-staff-id", "A1", "-admin-name", "Ann"},
		env, new(bytes.Buffer), createdAt); err != nil {
		t.Fatal(err)
	}
	fresh := "co-" + randomHexString(t, 5)
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"an unknown flag, not echoed", []string{"-name", "X", "-postgres://vein:secret@host", "-slug", fresh},
			"create-org: argument 4 is not one of its flags"},
		{"a flag without its value", []string{"-name"}, "create-org: argument 2 is a flag with no value after it"},
		{"an extra argument", []string{"-name", "X", "-slug", fresh, "-admin-staff-id", "A1", "-admin-name", "Ann", "now"},
			"create-org: argument 10 is unexpected; create-org takes flags only"},
		{"no slug", []string{"-name", "X", "-admin-staff-id", "A1", "-admin-name", "Ann"}, "create-org: -slug is required"},
		{"no admin", []string{"-name", "X", "-slug", fresh}, "create-org: -admin-staff-id is required"},
		{"a slug that is not a DNS label", []string{"-name", "X", "-slug", "Not_A_Label", "-admin-staff-id", "A1", "-admin-name", "Ann"}, "create-org: -slug must be"},
		{"a reserved slug", []string{"-name", "X", "-slug", "www", "-admin-staff-id", "A1", "-admin-name", "Ann"}, "create-org: -slug must be"},
		{"a taken slug", []string{"-name", "X", "-slug", taken, "-admin-staff-id", "A1", "-admin-name", "Ann"}, "create-org: -slug is already used by another organisation"},
		{"a blank name", []string{"-name", "​", "-slug", fresh, "-admin-staff-id", "A1", "-admin-name", "Ann"}, "create-org: -name, -admin-name"},
		{"a staff ID of two words", []string{"-name", "X", "-slug", fresh, "-admin-staff-id", "A 1", "-admin-name", "Ann"}, "create-org: -admin-staff-id must be"},
		{"AC-66/a time zone that is not an IANA zone", []string{"-name", "X", "-slug", fresh, "-admin-staff-id", "A1", "-admin-name", "Ann",
			"-time-zone", "Mars/Olympus_Mons"}, "create-org: -time-zone must be an IANA time zone"},
		{"AC-66/a POSIX rule rather than a zone", []string{"-name", "X", "-slug", fresh, "-admin-staff-id", "A1", "-admin-name", "Ann",
			"-time-zone", "UTC+7"}, "create-org: -time-zone must be an IANA time zone"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			err := createOrg(ctx, tc.args, env, &out, createdAt)
			if err == nil || !strings.HasPrefix(err.Error(), tc.want) {
				t.Fatalf("create-org = %v, want an error starting %q", err, tc.want)
			}
			if strings.Contains(err.Error(), "secret") || out.Len() != 0 {
				t.Errorf("error %q, output %q: want no echo of the arguments and no output", err, out.String())
			}
			if _, err := org.IDBySlug(ctx, pool, fresh); !errors.Is(err, db.ErrNotFound) {
				t.Errorf("an organisation at %s exists after the refusal (%v)", fresh, err)
			}
		})
	}
}

// AC-66: create-org creates the organisation in the IANA zone it is given,
// and in Asia/Bangkok without one.
func TestAC66CreateOrgTakesAnIANATimeZone(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	env := envOf(map[string]string{"VEIN_DATABASE_URL": pool.Config().ConnString()})
	for _, c := range []struct {
		name string
		args []string
		want string
	}{
		{"AC-66/the zone given", []string{"-time-zone", "Asia/Tokyo"}, "Asia/Tokyo"},
		{"AC-66/Asia/Bangkok without one", nil, "Asia/Bangkok"},
	} {
		t.Run(c.name, func(t *testing.T) {
			slug := "co-" + randomHexString(t, 5)
			args := append([]string{"-name", "Zoned Hospital", "-slug", slug, "-admin-staff-id", "A1", "-admin-name", "Ann"}, c.args...)
			if err := createOrg(ctx, args, env, new(bytes.Buffer), createdAt); err != nil {
				t.Fatalf("create-org: %v", err)
			}
			orgID, err := org.IDBySlug(ctx, pool, slug)
			if err != nil {
				t.Fatal(err)
			}
			testdb.InOrg(t, pool, orgID, func(tx pgx.Tx) error {
				o, err := org.Get(ctx, tx)
				if err == nil && o.TimeZone != c.want {
					t.Errorf("time zone = %q, want %q", o.TimeZone, c.want)
				}
				return err
			})
		})
	}
}

func TestAC09CreateOrgPrintsTheFirstOrgAdminAsStored(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	slug := "co-" + randomHexString(t, 5)
	var out bytes.Buffer
	env := envOf(map[string]string{"VEIN_DATABASE_URL": pool.Config().ConnString()})
	err := createOrg(ctx, []string{
		"-name", "Padded Hospital", "-slug", slug, "-admin-staff-id", " A0001\t", "-admin-name", "  Somchai Jaidee ",
	}, env, &out, createdAt)
	if err != nil {
		t.Fatalf("create-org: %v", err)
	}
	if want := "\nFirst Org Admin: Somchai Jaidee (staff ID A0001)\n"; !strings.Contains(out.String(), want) {
		t.Errorf("output = %q, want the stored name and staff ID in %q", out.String(), want)
	}
	m := codeLine.FindStringSubmatch(out.String())
	if m == nil {
		t.Fatalf("output = %q, want a one-time code", out.String())
	}
	orgID, err := org.IDBySlug(ctx, pool, slug)
	if err != nil {
		t.Fatal(err)
	}
	err = testdb.InOrgRolledBack(t, pool, orgID, func(tx pgx.Tx) error {
		_, err := auth.SignInWithCode(ctx, tx, auth.DefaultHasher, "A0001", m[1], createdAt.Add(time.Hour))
		return err
	})
	if err != nil {
		t.Errorf("sign in with the printed staff ID and code: %v", err)
	}
}

// failingWriter fails every write, as a closed terminal does.
type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("broken pipe") }

func TestAC09CreateOrgSaysTheCodeIsLostWhenItCannotPrintIt(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	slug := "co-" + randomHexString(t, 5)
	env := envOf(map[string]string{"VEIN_DATABASE_URL": pool.Config().ConnString(), "VEIN_BASE_DOMAIN": "vein.example"})
	err := createOrg(ctx, []string{"-name", "X", "-slug", slug, "-admin-staff-id", "A1", "-admin-name", "Ann"},
		env, failingWriter{}, createdAt)
	want := "create-org: created " + slug + ".vein.example, but could not print the one-time code, which is now lost: broken pipe"
	if err == nil || err.Error() != want {
		t.Errorf("create-org = %v, want %q", err, want)
	}
	if _, err := org.IDBySlug(ctx, pool, slug); err != nil {
		t.Errorf("the organisation was not kept after the print failed: %v", err)
	}
}

func TestCreateOrgAnswersHelpWithItsUsage(t *testing.T) {
	want := "create-org: usage: vein-api create-org -name N -slug S -admin-staff-id ID -admin-name A [-track T] [-rank R] [-time-zone Z]"
	for _, arg := range []string{"-h", "-help", "--help"} {
		t.Run(arg, func(t *testing.T) {
			var out bytes.Buffer
			err := createOrg(context.Background(), []string{"-name", "X", arg}, noEnv(t), &out, createdAt)
			if err == nil || err.Error() != want {
				t.Errorf("create-org %s = %v, want %q", arg, err, want)
			}
			if out.Len() != 0 {
				t.Errorf("output = %q, want none", out.String())
			}
		})
	}
}

func TestRunDispatchesCreateOrg(t *testing.T) {
	err := runBounded(t, []string{"create-org"}, noEnv(t))
	if err == nil || err.Error() != "create-org: -name is required" {
		t.Errorf("run(create-org) = %v, want the missing -name refused before any setting is read", err)
	}
}

// randomHexString returns n random bytes in hex.
func randomHexString(t *testing.T, n int) string {
	t.Helper()
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(b)
}
