package testdb_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// DescribeError masks only the ID it is given. The AC-58 tests compare the
// errors for another organisation's row and a missing one by their
// descriptions, so a version that masked every UUID would hide a leaked
// organisation ID. Here the PostgreSQL error's detail names two different
// organisations; masking one must leave the other in the description.
func TestDescribeErrorLeavesASecondIDUnmasked(t *testing.T) {
	const asked = "6f1c2a52-6a0e-4c47-9d1a-0b5f7f2b1e01"
	const leaked = "0c9a3d1e-2b44-4e7a-8f3c-5d6e7f8a9b10"
	err := fmt.Errorf("unit %s: %w", asked, &pgconn.PgError{
		Code:   "23503",
		Detail: fmt.Sprintf("Key (org_id, id)=(%s, %s) is not present.", leaked, asked),
	})
	got := testdb.DescribeError(err, asked)
	if strings.Contains(got, asked) {
		t.Errorf("DescribeError = %q, still names the ID it was given", got)
	}
	if !strings.Contains(got, leaked) {
		t.Errorf("DescribeError = %q, masked the other organisation's ID %s too", got, leaked)
	}
}
