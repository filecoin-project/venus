package genesis

import (
	"context"
	"fmt"

	actorstypes "github.com/filecoin-project/go-state-types/actors"
	"github.com/filecoin-project/go-state-types/big"

	"github.com/filecoin-project/go-state-types/manifest"

	"github.com/filecoin-project/venus/venus-shared/actors"
	"github.com/filecoin-project/venus/venus-shared/actors/adt"
	"github.com/filecoin-project/venus/venus-shared/actors/builtin/system"

	"github.com/ipfs/go-cid"
	cbor "github.com/ipfs/go-ipld-cbor"

	bstore "github.com/filecoin-project/venus/venus-shared/blockstore"
	"github.com/filecoin-project/venus/venus-shared/types"
)

func SetupSystemActor(ctx context.Context, bs bstore.Blockstore, av actorstypes.Version) (*types.Actor, error) {
	cst := cbor.NewCborStore(bs)
	// The system actor's state carries the manifest data only until actors v19; from
	// v20 the manifest lives in the state tree root instead.
	var manifestData cid.Cid
	if av >= actorstypes.Version8 && av < actorstypes.Version20 {
		mfCid, ok := actors.GetManifest(av)
		if !ok {
			return nil, fmt.Errorf("missing manifest for actors version %d", av)
		}

		mf := manifest.Manifest{}
		if err := cst.Get(ctx, mfCid, &mf); err != nil {
			return nil, fmt.Errorf("loading manifest for actors version %d: %w", av, err)
		}

		manifestData = mf.Data
	}

	st, err := system.MakeState(adt.WrapStore(ctx, cst), av, manifestData)
	if err != nil {
		return nil, err
	}

	statecid, err := cst.Put(ctx, st.GetState())
	if err != nil {
		return nil, err
	}

	actcid, found := actors.GetActorCodeID(av, manifest.SystemKey)
	if !found {
		return nil, fmt.Errorf("failed to get system actor code ID for actors version %d", av)
	}

	act := &types.Actor{
		Code:    actcid,
		Head:    statecid,
		Balance: big.Zero(),
	}

	return act, nil
}
