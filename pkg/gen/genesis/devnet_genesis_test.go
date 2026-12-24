package genesis_test

import (
	"context"
	"testing"

	"github.com/filecoin-project/go-address"
	"github.com/filecoin-project/go-state-types/abi"
	actorstypes "github.com/filecoin-project/go-state-types/actors"
	"github.com/filecoin-project/go-state-types/network"
	"github.com/ipfs/go-cid"
	"github.com/stretchr/testify/require"

	"github.com/filecoin-project/venus/fixtures/networks"
	"github.com/filecoin-project/venus/pkg/gen"
	"github.com/filecoin-project/venus/pkg/gen/genesis"
	"github.com/filecoin-project/venus/pkg/state/tree"
	bstore "github.com/filecoin-project/venus/venus-shared/blockstore"
)

// Genesis creation must work at the network's own genesis version (devnet genesis is
// Version28 since nv29), which needs both a state tree version and an actors version
// resolvable for that network version.
func TestMakeInitialStateTreeAtDevnetGenesisVersion(t *testing.T) {
	signer, err := address.NewFromString("t1ceb34gnsc6qk5dt6n7xg6ycwzasjhbxm3iylkiy")
	require.NoError(t, err)

	for _, c := range []struct {
		name string
		nc   *networks.NetworkConf
	}{
		{"2k", networks.Net2k()},
		{"butterfly", networks.ButterflySnapNet()},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx := context.Background()
			bs := bstore.NewTemporary()

			template := genesis.Template{
				NetworkVersion:   c.nc.Network.GenesisNetworkVersion,
				NetworkName:      "probe",
				Accounts:         []genesis.Actor{{Type: genesis.TAccount, Balance: abi.NewTokenAmount(0), Meta: (&genesis.AccountMeta{Owner: signer}).ActorMeta()}},
				VerifregRootKey:  gen.DefaultVerifregRootkeyActor,
				RemainderAccount: gen.DefaultRemainderAccountActor,
			}

			st, keyIDs, err := genesis.MakeInitialStateTree(ctx, bs, template)
			require.NoErrorf(t, err, "network=%s genesisNetworkVersion=%d", c.name, template.NetworkVersion)

			root, err := st.Flush(ctx)
			require.NoError(t, err)

			av, err := actorstypes.VersionForNetwork(template.NetworkVersion)
			require.NoError(t, err)

			t.Logf("network=%s genesisNetworkVersion=%d actorsVersion=%d accounts=%d stateRoot=%s",
				c.name, template.NetworkVersion, int(av), len(keyIDs), root)
		})
	}
}

// A genesis at a version whose state tree is V6 must build its tree from the actors
// bundle manifest, since V6 roots carry actor types rather than a manifest data blob.
func TestMakeInitialStateTreeAtStateTreeV6(t *testing.T) {
	signer, err := address.NewFromString("t1ceb34gnsc6qk5dt6n7xg6ycwzasjhbxm3iylkiy")
	require.NoError(t, err)

	ctx := context.Background()
	bs := bstore.NewTemporary()

	template := genesis.Template{
		NetworkVersion:   network.Version30,
		NetworkName:      "probe",
		Accounts:         []genesis.Actor{{Type: genesis.TAccount, Balance: abi.NewTokenAmount(0), Meta: (&genesis.AccountMeta{Owner: signer}).ActorMeta()}},
		VerifregRootKey:  gen.DefaultVerifregRootkeyActor,
		RemainderAccount: gen.DefaultRemainderAccountActor,
	}

	st, keyIDs, err := genesis.MakeInitialStateTree(ctx, bs, template)
	require.NoError(t, err)
	require.Equal(t, tree.StateTreeVersion6, st.Version())
	require.Len(t, keyIDs, 1)

	// Actors v20 drops the verifreg root key and the first verifier actors.
	for _, id := range []uint64{80, 81} {
		addr, err := address.NewIDAddress(id)
		require.NoError(t, err)
		_, found, err := st.GetActor(ctx, addr)
		require.NoError(t, err)
		require.False(t, found, "actor %s", addr)
	}

	root, err := st.Flush(ctx)
	require.NoError(t, err)

	sv, err := tree.VersionForNetwork(template.NetworkVersion)
	require.NoError(t, err)
	require.Equal(t, tree.StateTreeVersion6, sv)
	require.NotEqual(t, cid.Undef, root)
}
