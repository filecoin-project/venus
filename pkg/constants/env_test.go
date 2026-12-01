package constants

import (
	"testing"

	"github.com/stretchr/testify/require"

	tf "github.com/filecoin-project/venus/pkg/testhelpers/testflags"
)

func TestInsecureEnvOverrides(t *testing.T) {
	tf.UnitTest(t)

	t.Run("none reported when no override is set", func(t *testing.T) {
		t.Setenv(insecurePostValidationEnv, "")
		t.Setenv(ignoreDrandEnv, "")
		t.Setenv(noSlashFilterEnv, "")

		require.Empty(t, insecureEnvOverrides())
	})

	t.Run("each enabled override is reported", func(t *testing.T) {
		t.Setenv(insecurePostValidationEnv, "1")
		t.Setenv(ignoreDrandEnv, "_yes_")
		t.Setenv(noSlashFilterEnv, "_yes_i_know_and_i_accept_that_may_loss_my_fil")

		overrides := insecureEnvOverrides()
		require.Len(t, overrides, 3)
		require.Contains(t, overrides[0], "INSECURE_POST_VALIDATION")
		require.Contains(t, overrides[1], "VENUS_IGNORE_DRAND")
		require.Contains(t, overrides[2], "VENUS_NO_SLASHFILTER")
	})

	t.Run("unexpected sentinel values are ignored", func(t *testing.T) {
		t.Setenv(insecurePostValidationEnv, "true")
		t.Setenv(ignoreDrandEnv, "yes")
		t.Setenv(noSlashFilterEnv, "yes")

		require.Empty(t, insecureEnvOverrides())
	})
}
