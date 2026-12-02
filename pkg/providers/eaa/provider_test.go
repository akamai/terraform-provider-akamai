package eaa

import (
	"testing"

	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/testutils"
)

// readPhases is how often a data source is read within a single successful test step.
// Steps that expect an error fail on the first read and mock the call `Once` instead.
const readPhases = 3

func TestMain(m *testing.M) {
	testutils.TestRunner(m)
}
