package fvm

import (
	"bytes"
	"testing"

	"github.com/filecoin-project/go-address"
	"github.com/filecoin-project/go-state-types/big"
	tf "github.com/filecoin-project/venus/pkg/testhelpers/testflags"
	"github.com/filecoin-project/venus/venus-shared/types"
	"github.com/ipfs/go-cid"
	"github.com/stretchr/testify/require"
)

func TestDecodeExecutionTrace(t *testing.T) {
	tf.UnitTest(t)

	t.Run("decodes a valid trace", func(t *testing.T) {
		from, err := address.NewIDAddress(1000)
		require.NoError(t, err)
		to, err := address.NewIDAddress(1001)
		require.NoError(t, err)

		want := types.ExecutionTrace{
			Msg: types.MessageTrace{
				From:     from,
				To:       to,
				Value:    big.Zero(),
				Method:   3,
				GasLimit: 10,
			},
			Logs: []string{"hello"},
		}
		var buf bytes.Buffer
		require.NoError(t, want.MarshalCBOR(&buf))

		require.Equal(t, want, decodeExecutionTrace(cid.Undef, buf.Bytes()))
	})

	t.Run("drops a trace with the wrong field count", func(t *testing.T) {
		// A CBOR array of three elements: well-formed CBOR, but the field count does not match
		// what the decoder expects. This is the shape of the mismatch that broke traces.
		raw := []byte{0x83, 0x01, 0x02, 0x03}
		require.Equal(t, types.ExecutionTrace{}, decodeExecutionTrace(cid.Undef, raw))
	})

	t.Run("no trace bytes", func(t *testing.T) {
		require.Equal(t, types.ExecutionTrace{}, decodeExecutionTrace(cid.Undef, nil))
	})
}
