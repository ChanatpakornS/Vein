package main

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-66: create-org refuses a -time-zone that names a file in a zoneinfo
// directory rather than an IANA zone. 'localtime' is whatever zone the host
// it is read on is set to, so the database's and the API's can differ, as
// Go's "Local" (which create-org refuses) does; 'posixrules' is zic's
// default-rules file. Neither is in Go's embedded tz database, so a server
// without /usr/share/zoneinfo cannot load either.
func TestAC66CreateOrgRefusesAZoneinfoFileThatIsNotAZone(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	env := envOf(map[string]string{"VEIN_DATABASE_URL": pool.Config().ConnString()})
	for _, zone := range []string{"localtime", "posixrules"} {
		t.Run("AC-66/create-org refuses -time-zone "+zone, func(t *testing.T) {
			slug := "co-" + randomHexString(t, 5)
			var out bytes.Buffer
			err := createOrg(ctx, []string{"-name", "Zoneinfo Hospital", "-slug", slug, "-admin-staff-id", "A1",
				"-admin-name", "Ann", "-time-zone", zone}, env, &out, createdAt)
			if err == nil || !strings.HasPrefix(err.Error(), "create-org: -time-zone must be an IANA time zone") {
				t.Errorf("create-org -time-zone %s = %v, want the -time-zone refusal", zone, err)
			}
			if _, err := org.IDBySlug(ctx, pool, slug); !errors.Is(err, db.ErrNotFound) {
				t.Errorf("an organisation in %s exists at %s (%v)", zone, slug, err)
			}
		})
	}
}
