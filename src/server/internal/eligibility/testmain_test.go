package eligibility_test

import (
	"os"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// The tests run in a database of their own, which testdb drops when they end.
func TestMain(m *testing.M) { os.Exit(testdb.Run(m)) }
