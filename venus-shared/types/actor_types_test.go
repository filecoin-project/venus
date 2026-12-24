// stm: #unit
package types

import (
	"testing"

	"github.com/ipfs/go-cid"
	"github.com/stretchr/testify/require"

	tf "github.com/filecoin-project/venus/pkg/testhelpers/testflags"
)

func TestStateActorTypesOptionsValidate(t *testing.T) {
	tf.UnitTest(t)

	root, err := cid.Parse("bafkqaaa")
	require.NoError(t, err)

	// A tipset selection is always acceptable when no explicit root is given.
	require.NoError(t, StateActorTypesOptions{}.Validate(false))
	require.NoError(t, StateActorTypesOptions{}.Validate(true))

	// An explicit root is acceptable when no tipset is given.
	require.NoError(t, StateActorTypesOptions{StateRoot: &root}.Validate(false))

	// An explicit root and a tipset are mutually exclusive.
	err = StateActorTypesOptions{StateRoot: &root}.Validate(true)
	require.EqualError(t, err, "provide either a state root or a tipset, not both")

	// An explicit but undefined root is rejected.
	undef := cid.Undef
	err = StateActorTypesOptions{StateRoot: &undef}.Validate(false)
	require.EqualError(t, err, "state root must be defined")
}
