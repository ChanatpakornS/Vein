package testdb_test

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// helperEnv makes the test binary, run again by the test below, call
// testdb.New and fail, instead of running the test as usual.
const helperEnv = "VEIN_TESTDB_NEW_HELPER"

// Tests of tenant isolation would prove nothing on a pool that row-level
// security does not restrict, so New must refuse one.
func TestNewRefusesAnAppURLThatBypassesRowLevelSecurity(t *testing.T) {
	if os.Getenv(helperEnv) == "1" {
		testdb.New(t) // fails this run of the test
		return
	}
	ownerURL := testdb.Admin(t).Config().ConnString()

	cmd := exec.Command(os.Args[0], "-test.run=^TestNewRefusesAnAppURLThatBypassesRowLevelSecurity$", "-test.count=1")
	cmd.Env = append(os.Environ(), helperEnv+"=1", "VEIN_TEST_APP_URL="+ownerURL)
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("testdb.New accepted the schema owner as the app role:\n%s", out)
	}
	if !strings.Contains(string(out), db.ErrRoleBypassesRLS.Error()) {
		t.Errorf("testdb.New failed for another reason, want %q:\n%s", db.ErrRoleBypassesRLS, out)
	}
}
