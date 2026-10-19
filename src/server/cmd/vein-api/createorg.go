package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/names"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// createOrgFlags are the settings of create-org.
type createOrgFlags struct {
	name, slug, adminStaffID, adminName, track, rank, timeZone string
}

// errCreateOrgUsage is create-org's error for flags it cannot read. It names
// the flags, never what was typed, which may be a pasted secret.
var errCreateOrgUsage = errors.New("create-org: unknown flag, a flag without its value, or an extra argument; " +
	"the flags are -name, -slug, -admin-staff-id, -admin-name, -track, -rank and -time-zone")

// errCreateOrgHelp is create-org's answer to -h or -help: its usage line.
// It is an error, as every answer but a created organisation is, so it goes
// to stderr with exit status 1 and stdout carries only a one-time code.
var errCreateOrgHelp = errors.New("create-org: usage: vein-api create-org " +
	"-name N -slug S -admin-staff-id ID -admin-name A [-track T] [-rank R] [-time-zone Z]")

// errCreateOrgTimeZone is create-org's refusal of a -time-zone that is not
// an IANA zone, from the server or the database (AC-66).
var errCreateOrgTimeZone = errors.New("create-org: -time-zone must be an IANA time zone, such as Asia/Bangkok")

// parseCreateOrg reads create-org's flags. Every flag but -track, -rank
// and -time-zone is required. It returns errCreateOrgHelp for -h or -help.
func parseCreateOrg(args []string) (createOrgFlags, error) {
	var f createOrgFlags
	fs := flag.NewFlagSet("create-org", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&f.name, "name", "", "the organisation's name")
	fs.StringVar(&f.slug, "slug", "", "its subdomain")
	fs.StringVar(&f.adminStaffID, "admin-staff-id", "", "the first Org Admin's staff ID")
	fs.StringVar(&f.adminName, "admin-name", "", "the first Org Admin's name")
	fs.StringVar(&f.track, "track", "Administration", "the first Org Admin's track")
	fs.StringVar(&f.rank, "rank", "Administrator", "the first Org Admin's rank in that track")
	fs.StringVar(&f.timeZone, "time-zone", org.DefaultTimeZone, "the organisation's IANA time zone")
	err := fs.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		return createOrgFlags{}, errCreateOrgHelp
	}
	if err != nil || fs.NArg() > 0 {
		return createOrgFlags{}, errCreateOrgUsage
	}
	for _, req := range []struct{ flag, value string }{
		{"-name", f.name}, {"-slug", f.slug}, {"-admin-staff-id", f.adminStaffID}, {"-admin-name", f.adminName},
	} {
		if req.value == "" {
			return createOrgFlags{}, fmt.Errorf("create-org: %s is required", req.flag)
		}
	}
	return f, nil
}

// createOrg creates an organisation with its address and root unit, one
// track with one rank, and its first person, who holds Org Admin at the root
// and gets a one-time code, all in one transaction, and records each change
// in the audit log with the operator as actor. It connects as the
// application role from VEIN_DATABASE_URL, so row-level security applies as
// it does to the server. It writes the sign-in address, the first Org Admin's
// name and staff ID as stored, and the code to out, which is the operator's
// terminal and nowhere else.
func createOrg(ctx context.Context, args []string, getenv func(string) string, out io.Writer, now time.Time) error {
	f, err := parseCreateOrg(args)
	if err != nil {
		return err
	}
	if !org.ValidSlug(f.slug) {
		return errors.New("create-org: -slug must be 3 to 40 lower-case letters, digits and hyphens, " +
			"start with a letter, end with a letter or digit, have no \"--\", and not be reserved")
	}
	// The server must load the zone too; the database refuses one it does
	// not know (migration 0026).
	if _, err := roster.Location(f.timeZone); err != nil {
		return errCreateOrgTimeZone
	}
	domain, err := baseDomain(getenv)
	if err != nil {
		return fmt.Errorf("create-org: %w", err)
	}
	url, err := requireEnv(getenv, "VEIN_DATABASE_URL")
	if err != nil {
		return err
	}
	pool, err := db.OpenApp(ctx, url)
	if err != nil {
		return err
	}
	defer pool.Close()

	var id string
	if err := pool.QueryRow(ctx, "SELECT gen_random_uuid()::text").Scan(&id); err != nil {
		return fmt.Errorf("create-org: %w", err)
	}
	var o org.Org
	var admin people.Person
	var code string
	var expires time.Time
	err = db.InOrg(ctx, pool, id, func(tx pgx.Tx) error {
		var err error
		if o, err = org.Insert(ctx, tx, org.NewOrg{Name: f.name, Slug: f.slug, TimeZone: f.timeZone}); err != nil {
			return err
		}
		tr, err := track.Create(ctx, tx, f.track, []string{f.rank})
		if err != nil {
			return err
		}
		admin, err = people.Create(ctx, tx, people.NewPerson{
			StaffID: f.adminStaffID, Name: f.adminName, TrackID: tr.ID, RankID: tr.Ranks[0].ID, HomeUnitID: o.RootUnitID,
		})
		if err != nil {
			return err
		}
		assignment, err := rbac.Assign(ctx, tx, admin.ID, o.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin})
		if err != nil {
			return err
		}
		if code, expires, err = auth.Invite(ctx, tx, auth.DefaultHasher, admin.ID, now); err != nil {
			return err
		}
		for _, ev := range []audit.Event{
			{Action: "org.created", TargetType: "org", TargetID: o.ID, TargetLabel: o.Name, ScopeUnitID: o.RootUnitID,
				After: map[string]string{"name": o.Name, "slug": o.Slug, "timeZone": o.TimeZone}},
			{Action: "track.created", TargetType: "track", TargetID: tr.ID, TargetLabel: tr.Name, ScopeUnitID: o.RootUnitID,
				After: map[string]string{"name": tr.Name, "ranks": rankNames(tr)}},
			{Action: "person.created", TargetType: "person", TargetID: admin.ID, TargetLabel: admin.Name, ScopeUnitID: o.RootUnitID,
				After: map[string]string{"staffId": admin.StaffID, "name": admin.Name, "homeUnitId": o.RootUnitID}},
			{Action: "role.assigned", TargetType: "role_assignment", TargetID: assignment.ID, TargetLabel: admin.Name, ScopeUnitID: o.RootUnitID,
				After: map[string]string{"id": assignment.ID, "personId": admin.ID, "unitId": o.RootUnitID, "role": string(rbac.OrgAdmin)}},
			{Action: "person.invited", TargetType: "person", TargetID: admin.ID, TargetLabel: admin.Name, ScopeUnitID: o.RootUnitID,
				After: map[string]string{"codeExpiresAt": expires.UTC().Format(time.RFC3339)}},
		} {
			if err := audit.Record(ctx, tx, audit.Operator, ev); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return createOrgError(err)
	}
	host := o.Slug + "." + domain
	_, err = fmt.Fprintf(out, "Created %s at %s.\nFirst Org Admin: %s (staff ID %s)\nOne-time code: %s (valid until %s)\n",
		o.Name, host, admin.Name, admin.StaffID, code, expires.UTC().Format(time.RFC3339))
	if err != nil {
		return fmt.Errorf("create-org: created %s, but could not print the one-time code, which is now lost: %w", host, err)
	}
	return nil
}

// rankNames returns the names of tr's ranks, lowest first, as one audit
// value: a JSON array in a string, since audit values are flat and a rank
// name may hold any separator.
func rankNames(tr track.Track) string {
	ranks := make([]string, len(tr.Ranks))
	for i, r := range tr.Ranks {
		ranks[i] = r.Name
	}
	// The error is ignored because a []string always marshals.
	b, _ := json.Marshal(ranks)
	return string(b)
}

// createOrgError turns a refusal into a message for the operator. Any other
// error is wrapped as it is: the operator's terminal is not a client, and
// its values are the operator's own input.
func createOrgError(err error) error {
	switch {
	case errors.Is(err, org.ErrSlugTaken):
		return errors.New("create-org: -slug is already used by another organisation")
	case errors.Is(err, org.ErrInvalidTimeZone):
		return errCreateOrgTimeZone
	case errors.Is(err, names.ErrEmpty), errors.Is(err, names.ErrInvalid):
		return errors.New("create-org: -name, -admin-name, -track and -rank need a visible character and at most 200 characters")
	case errors.Is(err, people.ErrMissingField), errors.Is(err, people.ErrInvalidStaffID):
		return errors.New("create-org: -admin-staff-id must be one word of at most 64 visible characters")
	}
	return fmt.Errorf("create-org: %w", err)
}

// defaultBaseDomain is the base domain when VEIN_BASE_DOMAIN is unset: each
// organisation is then served at <slug>.localhost, for development.
const defaultBaseDomain = "localhost"

// maxDomainLength is the longest domain name DNS carries, in characters.
const maxDomainLength = 253

// baseDomain returns VEIN_BASE_DOMAIN, or defaultBaseDomain if it is unset,
// as DNS reads it: without surrounding spaces, in lower case, and without
// the one trailing dot that names the root. It returns an error if the value
// is not then a bare domain, such as one with a port, a scheme, a path, a
// user or an empty label: every request would answer 404. The error does
// not quote the value.
func baseDomain(getenv func(string) string) (string, error) {
	v := getenv("VEIN_BASE_DOMAIN")
	if v == "" {
		return defaultBaseDomain, nil
	}
	d := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(v)), ".")
	if !validDomain(d) {
		return "", errors.New("VEIN_BASE_DOMAIN must be a bare domain such as vein.example: " +
			"labels of letters, digits and inner hyphens, with no port, scheme, path or spaces")
	}
	return d, nil
}

// validDomain reports whether d, in lower case, is a domain name: dot-separated
// labels of 1 to 63 letters, digits and hyphens, none starting or ending
// with a hyphen, and at most maxDomainLength characters in all.
func validDomain(d string) bool {
	if d == "" || len(d) > maxDomainLength {
		return false
	}
	for label := range strings.SplitSeq(d, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, r := range label {
			if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
				return false
			}
		}
	}
	return true
}
