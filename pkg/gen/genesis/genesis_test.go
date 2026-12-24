package genesis_test

import (
	"context"
	"testing"

	"github.com/filecoin-project/go-address"
	"github.com/filecoin-project/go-state-types/abi"
	"github.com/filecoin-project/go-state-types/big"
	"github.com/filecoin-project/go-state-types/network"
	"github.com/stretchr/testify/require"

	"github.com/filecoin-project/venus/pkg/constants"
	"github.com/filecoin-project/venus/pkg/gen/genesis"
	bstore "github.com/filecoin-project/venus/venus-shared/blockstore"
	"github.com/filecoin-project/venus/venus-shared/types"
)

// Actors v20 no longer carries the verified registry, the DataCap actor, the verifreg
// root key or the first verifier, so a genesis built at network version 30 must omit
// them while an earlier network version keeps creating them.
func TestInitialStateTreeFilplusActors(t *testing.T) {
	rootOwner, err := address.NewSecp256k1Address([]byte("filplus root"))
	require.NoError(t, err)
	accountOwner, err := address.NewSecp256k1Address([]byte("genesis account"))
	require.NoError(t, err)
	remainderOwner, err := address.NewSecp256k1Address([]byte("genesis remainder"))
	require.NoError(t, err)

	account := func(owner address.Address, balance int64) genesis.Actor {
		meta := genesis.AccountMeta{Owner: owner}
		return genesis.Actor{Type: genesis.TAccount, Balance: abi.NewTokenAmount(balance), Meta: meta.ActorMeta()}
	}
	rootSigners := genesis.MultisigMeta{Signers: []address.Address{rootOwner, accountOwner}, Threshold: 1}

	for _, tc := range []struct {
		name string
		nv   network.Version
		root genesis.Actor
	}{
		{name: "nv30 omitted", nv: network.Version30},
		{name: "nv30 account", nv: network.Version30, root: account(rootOwner, 10)},
		{name: "nv30 multisig", nv: network.Version30, root: genesis.Actor{
			Type: genesis.TMultisig, Balance: abi.NewTokenAmount(10), Meta: rootSigners.ActorMeta(),
		}},
		{name: "nv29 account", nv: network.Version29, root: account(rootOwner, 10)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			bs := bstore.NewTemporary()

			st, _, err := genesis.MakeInitialStateTree(ctx, bs, genesis.Template{
				NetworkVersion:   tc.nv,
				NetworkName:      "filplus-root-test",
				Accounts:         []genesis.Actor{account(accountOwner, 5)},
				VerifregRootKey:  tc.root,
				RemainderAccount: account(remainderOwner, 0),
			})
			require.NoError(t, err)

			for _, id := range []uint64{6, 7, 80, 81} {
				addr, err := address.NewIDAddress(id)
				require.NoError(t, err)
				_, found, err := st.GetActor(ctx, addr)
				require.NoError(t, err)
				if tc.nv >= network.Version30 {
					require.False(t, found, "actor %s", addr)
				} else {
					require.True(t, found, "actor %s", addr)
				}
			}

			rootID, err := st.LookupID(rootOwner)
			if tc.nv >= network.Version30 {
				require.ErrorIs(t, err, types.ErrActorNotFound)
			} else {
				require.NoError(t, err)
				id, err := address.IDFromAddress(rootID)
				require.NoError(t, err)
				require.EqualValues(t, 80, id)
			}

			act, found, err := st.GetActor(ctx, accountOwner)
			require.NoError(t, err)
			require.True(t, found)
			require.Equal(t, "5", act.Balance.String())

			total := big.Zero()
			require.NoError(t, st.ForEach(func(_ address.Address, act *types.Actor) error {
				total = big.Add(total, act.Balance)
				return nil
			}))
			expected := big.Mul(big.NewInt(int64(constants.FilBase)), big.NewInt(int64(constants.FilecoinPrecision)))
			require.Equal(t, expected.String(), total.String())
		})
	}
}
