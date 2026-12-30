package register

import (
	"bytes"
	"testing"

	"github.com/filecoin-project/go-address"
	actorstypes "github.com/filecoin-project/go-state-types/actors"
	account20 "github.com/filecoin-project/go-state-types/builtin/v20/account"
	"github.com/filecoin-project/go-state-types/manifest"
	"github.com/stretchr/testify/require"

	tf "github.com/filecoin-project/venus/pkg/testhelpers/testflags"
	"github.com/filecoin-project/venus/venus-shared/actors"
	"github.com/filecoin-project/venus/venus-shared/types"
)

// The registry keeps one state value per actor type, so decoding into it would make every
// result for that type alias the same memory: a later read would overwrite an earlier one.
func TestDumpActorStateReturnsIndependentValues(t *testing.T) {
	tf.UnitTest(t)

	code, ok := actors.GetActorCodeID(actorstypes.Version20, manifest.AccountKey)
	require.True(t, ok)
	act := &types.Actor{Code: code}

	dump := func(id uint64) *account20.State {
		addr, err := address.NewIDAddress(id)
		require.NoError(t, err)
		var buf bytes.Buffer
		require.NoError(t, (&account20.State{Address: addr}).MarshalCBOR(&buf))

		out, err := DumpActorState(GetDefaultActros(), act, buf.Bytes())
		require.NoError(t, err)
		st, ok := out.(*account20.State)
		require.True(t, ok, "got %T", out)
		require.Equal(t, addr, st.Address)
		return st
	}

	first := dump(1000)
	second := dump(1001)
	require.NotSame(t, first, second)

	want, err := address.NewIDAddress(1000)
	require.NoError(t, err)
	require.Equal(t, want, first.Address, "a later read overwrote an earlier result")
}
