package genesis_test

import (
	"bytes"
	"context"
	"testing"

	"github.com/filecoin-project/go-address"
	commcid "github.com/filecoin-project/go-fil-commcid"
	"github.com/filecoin-project/go-state-types/abi"
	"github.com/filecoin-project/go-state-types/big"
	"github.com/filecoin-project/go-state-types/network"
	"github.com/ipfs/go-cid"
	cbor "github.com/ipfs/go-ipld-cbor"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/stretchr/testify/require"

	"github.com/filecoin-project/venus/pkg/config"
	"github.com/filecoin-project/venus/pkg/gen"
	"github.com/filecoin-project/venus/pkg/gen/genesis"
	"github.com/filecoin-project/venus/pkg/repo"
	"github.com/filecoin-project/venus/pkg/state/tree"
	"github.com/filecoin-project/venus/pkg/wallet/key"
	"github.com/filecoin-project/venus/venus-shared/actors/adt"
	"github.com/filecoin-project/venus/venus-shared/actors/builtin/miner"
	"github.com/filecoin-project/venus/venus-shared/actors/builtin/power"
	bstore "github.com/filecoin-project/venus/venus-shared/blockstore"
	"github.com/filecoin-project/venus/venus-shared/types"
)

func TestMakeGenesisBlockWithPresealedSectorAtVersion30(t *testing.T) {
	ctx := context.Background()
	bs := bstore.NewTemporary()
	rep := repo.NewInMemoryRepo()

	owner, err := address.NewSecp256k1Address([]byte("nv30 genesis owner"))
	require.NoError(t, err)
	worker, err := address.NewBLSAddress(bytes.Repeat([]byte{0x01}, address.BlsPublicKeyBytes))
	require.NoError(t, err)
	peerID, err := peer.Decode("12D3KooWD3eckifWpRn9wQpMG9R9hX3sD158z7EqHWmweQAJU5SA")
	require.NoError(t, err)

	sectorSize := abi.SectorSize(32 << 30)
	spt, err := miner.SealProofTypeFromSectorSize(sectorSize, network.Version30, miner.SealProofVariant_Standard)
	require.NoError(t, err)

	// The miner actor validates commitment CID prefixes: CommR must be v1/FilCommitmentSealed/poseidon,
	// CommD must be v1/FilCommitmentUnsealed/sha2-256-trunc254-padded.
	commRCid, err := commcid.ReplicaCommitmentV1ToCID(bytes.Repeat([]byte{0x01}, 32))
	require.NoError(t, err)
	commDCid, err := commcid.DataCommitmentV1ToCID(bytes.Repeat([]byte{0x02}, 32))
	require.NoError(t, err)

	balance := abi.TokenAmount(types.MustParseFIL("100000 FIL"))

	dealClientKey, err := key.NewSecpKeyFromSeed(bytes.NewReader([]byte("nv30 genesis deal client")))
	require.NoError(t, err)
	dealClient, err := dealClientKey.Address()
	require.NoError(t, err)
	label, err := types.NewLabelFromString("preseal")
	require.NoError(t, err)

	template := genesis.Template{
		NetworkVersion: network.Version30,
		NetworkName:    "nv30-miner-probe",
		Accounts: []genesis.Actor{
			{Type: genesis.TAccount, Balance: balance, Meta: (&genesis.AccountMeta{Owner: owner}).ActorMeta()},
			{Type: genesis.TAccount, Balance: balance, Meta: (&genesis.AccountMeta{Owner: worker}).ActorMeta()},
			{Type: genesis.TAccount, Balance: balance, Meta: (&genesis.AccountMeta{Owner: dealClient}).ActorMeta()},
		},
		VerifregRootKey:  gen.DefaultVerifregRootkeyActor,
		RemainderAccount: gen.DefaultRemainderAccountActor,
		Miners: []genesis.Miner{{
			Owner:      owner,
			Worker:     worker,
			PeerID:     peerID,
			SectorSize: sectorSize,
			Sectors: []*genesis.PreSeal{{
				CommR:     commRCid,
				CommD:     commDCid,
				SectorID:  1,
				ProofType: spt,
				Deal: types.DealProposal{
					PieceCID:             commDCid,
					PieceSize:            abi.PaddedPieceSize(sectorSize),
					Client:               dealClient,
					Provider:             genesis.MinerAddress(0),
					Label:                label,
					StoragePricePerEpoch: big.Zero(),
					ProviderCollateral:   big.Zero(),
					ClientCollateral:     big.Zero(),
				},
				DealClientKey: &dealClientKey,
			}},
		}},
	}

	boot, err := genesis.MakeGenesisBlock(ctx, rep, bs, template, config.DefaultForkUpgradeParam)
	require.NoError(t, err)
	require.NotNil(t, boot.Genesis)
	require.NotEqual(t, cid.Undef, boot.Genesis.ParentStateRoot)

	cst := cbor.NewCborStore(bs)
	st, err := tree.LoadState(ctx, cst, boot.Genesis.ParentStateRoot)
	require.NoError(t, err)

	minerAddr := genesis.MinerAddress(0)
	_, found, err := st.GetActor(ctx, minerAddr)
	require.NoError(t, err)
	require.True(t, found, "genesis miner actor should exist")

	pact, found, err := st.GetActor(ctx, power.Address)
	require.NoError(t, err)
	require.True(t, found, "power actor should exist")

	pst, err := power.Load(adt.WrapStore(ctx, cst), pact)
	require.NoError(t, err)

	claim, ok, err := pst.MinerPower(minerAddr)
	require.NoError(t, err)
	require.True(t, ok, "genesis miner should have a power claim")
	require.Equal(t, big.NewInt(int64(sectorSize)), claim.RawBytePower)
	// The miner actor activates preseal sectors with FULL_QA_POWER, so QA power is the sector maximum.
	require.Equal(t, miner.QAPowerMax(sectorSize), claim.QualityAdjPower)

	committed, err := pst.TotalCommitted()
	require.NoError(t, err)
	require.Equal(t, big.NewInt(int64(sectorSize)), committed.RawBytePower)
	require.Equal(t, miner.QAPowerMax(sectorSize), committed.QualityAdjPower)

	// A lone genesis miner has fewer than CONSENSUS_MINER_MIN_MINERS peers, so any non-zero
	// miner reports as meeting the consensus minimum despite holding a single 32 GiB sector.
	meetsMinimum, err := pst.MinerNominalPowerMeetsConsensusMinimum(minerAddr)
	require.NoError(t, err)
	require.True(t, meetsMinimum)

	tp, err := pst.TotalPower()
	require.NoError(t, err)
	require.True(t, tp.RawBytePower.IsZero())
	require.True(t, tp.QualityAdjPower.IsZero())
}
