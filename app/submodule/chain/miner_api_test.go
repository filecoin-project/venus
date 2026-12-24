// stm: #unit
package chain

import (
	"fmt"
	"maps"
	"testing"

	"github.com/filecoin-project/go-state-types/abi"
	actorstypes "github.com/filecoin-project/go-state-types/actors"
	"github.com/filecoin-project/go-state-types/big"
	builtintypes "github.com/filecoin-project/go-state-types/builtin"
	"github.com/filecoin-project/go-state-types/manifest"
	"github.com/ipfs/go-cid"
	cbor "github.com/ipfs/go-ipld-cbor"
	"github.com/stretchr/testify/require"

	"github.com/filecoin-project/venus/pkg/state/tree"
	tf "github.com/filecoin-project/venus/pkg/testhelpers/testflags"
	"github.com/filecoin-project/venus/venus-shared/actors"
	"github.com/filecoin-project/venus/venus-shared/actors/adt"
	"github.com/filecoin-project/venus/venus-shared/actors/builtin/system"
	"github.com/filecoin-project/venus/venus-shared/blockstore"
	"github.com/filecoin-project/venus/venus-shared/types"
)

// v6TestBundle writes a synthetic manifest for the given actors version and returns
// the bundle, its data block and its entries.
func v6TestBundle(t *testing.T, store cbor.IpldStore, version uint64) (builtintypes.ActorTypes, cid.Cid, map[string]cid.Cid) {
	t.Helper()

	var data manifest.ManifestData
	entries := make(map[string]cid.Cid)
	for _, name := range manifest.GetBuiltinActorsKeys(20) {
		code, err := abi.CidBuilder.WithCodec(cid.Raw).Sum([]byte(fmt.Sprintf("%s/%d", name, version)))
		require.NoError(t, err)
		data.Entries = append(data.Entries, manifest.ManifestEntry{Name: name, Code: code})
		entries[name] = code
	}
	dataCID, err := store.Put(t.Context(), &data)
	require.NoError(t, err)
	root, err := store.Put(t.Context(), &manifest.Manifest{Version: 1, Data: dataCID})
	require.NoError(t, err)

	return builtintypes.ActorTypes{ActorsVersion: version, Manifest: root}, dataCID, entries
}

// setSystemActor installs a system actor carrying the given builtin actors CID in a legacy state tree.
func setSystemActor(t *testing.T, store cbor.IpldStore, st *tree.State, av actorstypes.Version, dataCID cid.Cid) {
	t.Helper()
	ctx := t.Context()

	code, ok := actors.GetActorCodeID(av, manifest.SystemKey)
	require.True(t, ok)

	state, err := system.MakeState(adt.WrapStore(ctx, store), av, dataCID)
	require.NoError(t, err)
	head, err := store.Put(ctx, state.GetState())
	require.NoError(t, err)

	require.NoError(t, st.SetActor(ctx, system.Address, &types.Actor{
		Code:    code,
		Head:    head,
		Balance: big.Zero(),
	}))
}

func TestGetActorTypesV6(t *testing.T) {
	tf.UnitTest(t)
	ctx := t.Context()

	store := cbor.NewMemCborStore()
	bundle, dataCID, entries := v6TestBundle(t, store, 20)

	st, err := tree.NewStateTreeV6(ctx, store, bundle)
	require.NoError(t, err)

	out, err := getActorTypes(ctx, st)
	require.NoError(t, err)

	require.Equal(t, tree.StateTreeVersion6, out.StateVersion)
	require.EqualValues(t, 20, out.ActorsVersion)
	require.Equal(t, dataCID, out.ManifestData)
	require.NotNil(t, out.Manifest)
	require.Equal(t, bundle.Manifest, *out.Manifest)
	require.Equal(t, entries, out.Codes)
}

func TestGetActorTypesLegacyRegisteredManifest(t *testing.T) {
	tf.UnitTest(t)
	ctx := t.Context()

	bs := blockstore.NewMemory()
	require.NoError(t, actors.LoadBundles(ctx, bs, actorstypes.Version19))
	store := cbor.NewCborStore(bs)

	root, ok := actors.GetManifest(actorstypes.Version19)
	require.True(t, ok)
	var bundle manifest.Manifest
	require.NoError(t, store.Get(ctx, root, &bundle))
	var data manifest.ManifestData
	require.NoError(t, store.Get(ctx, bundle.Data, &data))
	index, err := data.Index()
	require.NoError(t, err)

	st, err := tree.NewState(store, tree.StateTreeVersion5)
	require.NoError(t, err)
	setSystemActor(t, store, st, actorstypes.Version19, bundle.Data)

	out, err := getActorTypes(ctx, st)
	require.NoError(t, err)

	require.Equal(t, tree.StateTreeVersion5, out.StateVersion)
	require.EqualValues(t, 19, out.ActorsVersion)
	require.Equal(t, bundle.Data, out.ManifestData)
	require.NotNil(t, out.Manifest)
	require.Equal(t, root, *out.Manifest)
	require.Equal(t, index.ByName, out.Codes)
}

// A manifest that does not match the registered bundle root is reported by its data block only.
func TestGetActorTypesLegacyUnregisteredManifest(t *testing.T) {
	tf.UnitTest(t)
	ctx := t.Context()

	store := cbor.NewMemCborStore()
	_, dataCID, entries := v6TestBundle(t, store, 19)

	st, err := tree.NewState(store, tree.StateTreeVersion5)
	require.NoError(t, err)
	setSystemActor(t, store, st, actorstypes.Version19, dataCID)

	out, err := getActorTypes(ctx, st)
	require.NoError(t, err)

	require.Equal(t, tree.StateTreeVersion5, out.StateVersion)
	require.EqualValues(t, 19, out.ActorsVersion)
	require.Equal(t, dataCID, out.ManifestData)
	require.Nil(t, out.Manifest)
	require.Equal(t, entries, out.Codes)
}

// State trees before actors v8 carry no manifest block, so the codes come from the static table.
func TestGetActorTypesLegacyNoManifest(t *testing.T) {
	tf.UnitTest(t)
	ctx := t.Context()

	store := cbor.NewMemCborStore()
	expected, err := actors.GetActorCodeIDs(actorstypes.Version7)
	require.NoError(t, err)

	st, err := tree.NewState(store, tree.StateTreeVersion4)
	require.NoError(t, err)
	setSystemActor(t, store, st, actorstypes.Version7, cid.Undef)

	out, err := getActorTypes(ctx, st)
	require.NoError(t, err)

	require.Equal(t, tree.StateTreeVersion4, out.StateVersion)
	require.EqualValues(t, 7, out.ActorsVersion)
	require.False(t, out.ManifestData.Defined())
	require.Nil(t, out.Manifest)
	require.Equal(t, expected, out.Codes)
}

// Mutating the returned codes must not alter the state tree's own index.
func TestGetActorTypesV6CodesAreCopied(t *testing.T) {
	tf.UnitTest(t)
	ctx := t.Context()

	store := cbor.NewMemCborStore()
	bundle, _, entries := v6TestBundle(t, store, 20)

	st, err := tree.NewStateTreeV6(ctx, store, bundle)
	require.NoError(t, err)

	out, err := getActorTypes(ctx, st)
	require.NoError(t, err)

	delete(out.Codes, manifest.AccountKey)
	require.Len(t, out.Codes, len(entries)-1)
	require.True(t, maps.Equal(entries, st.ActorCodeIndex().ByName))
}
