package exchange

import (
	"testing"

	"github.com/stretchr/testify/require"

	tf "github.com/filecoin-project/venus/pkg/testhelpers/testflags"
	"github.com/filecoin-project/venus/venus-shared/libp2p/exchange"
	"github.com/filecoin-project/venus/venus-shared/types"
)

// The syncer persists every compacted message, including entries that no block references, so
// a nil entry must be rejected here even when no block includes it.
func TestProcessResponseRejectsNilMessages(t *testing.T) {
	tf.UnitTest(t)

	// Messages are requested without headers, so the caller supplies the tipsets; an empty
	// one is enough because the response references no message.
	tipsets := []*types.TipSet{{}}
	req := &exchange.Request{Length: 1, Options: exchange.Messages}
	c := &client{}
	process := func(chain []*exchange.BSTipSet) error {
		_, err := c.processResponse(req, &exchange.Response{Status: exchange.Ok, Chain: chain}, tipsets)
		return err
	}
	withMessages := func(bls []*types.Message, secpk []*types.SignedMessage) []*exchange.BSTipSet {
		return []*exchange.BSTipSet{{Messages: &exchange.CompactedMessages{Bls: bls, Secpk: secpk}}}
	}

	require.NoError(t, process(withMessages(nil, nil)))
	require.NoError(t, process(withMessages([]*types.Message{{}}, []*types.SignedMessage{{}})))

	t.Run("signed message", func(t *testing.T) {
		require.ErrorContains(t, process(withMessages(nil, []*types.SignedMessage{{}, nil})), "nil signed message at index 1")
	})
	t.Run("BLS message", func(t *testing.T) {
		require.ErrorContains(t, process(withMessages([]*types.Message{nil}, nil)), "nil BLS message at index 0")
	})
	t.Run("tipset", func(t *testing.T) {
		require.ErrorContains(t, process([]*exchange.BSTipSet{nil}), "nil tipset")
	})
}
