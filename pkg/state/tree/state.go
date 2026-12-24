package tree

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/filecoin-project/go-address"
	"github.com/filecoin-project/go-state-types/abi"
	"github.com/filecoin-project/go-state-types/network"

	"github.com/ipfs/go-cid"
	cbor "github.com/ipfs/go-ipld-cbor"
	logging "github.com/ipfs/go-log/v2"
	cbg "github.com/whyrusleeping/cbor-gen"
	"go.opencensus.io/trace"

	actorstypes "github.com/filecoin-project/go-state-types/actors"
	builtintypes "github.com/filecoin-project/go-state-types/builtin"
	"github.com/filecoin-project/go-state-types/manifest"
	states0 "github.com/filecoin-project/specs-actors/actors/states"
	states2 "github.com/filecoin-project/specs-actors/v2/actors/states"
	states3 "github.com/filecoin-project/specs-actors/v3/actors/states"
	states4 "github.com/filecoin-project/specs-actors/v4/actors/states"
	states5 "github.com/filecoin-project/specs-actors/v5/actors/states"
	"github.com/filecoin-project/venus/venus-shared/actors"
	"github.com/filecoin-project/venus/venus-shared/actors/adt"
	"github.com/filecoin-project/venus/venus-shared/actors/builtin"
	init_ "github.com/filecoin-project/venus/venus-shared/actors/builtin/init"
	"github.com/filecoin-project/venus/venus-shared/types"
)

type StateTreeVersion = types.StateTreeVersion

type ActorKey = address.Address

type Root = cid.Cid

// Review: can we get rid of this?
type Tree interface {
	GetActor(ctx context.Context, addr ActorKey) (*types.Actor, bool, error)
	SetActor(ctx context.Context, addr ActorKey, act *types.Actor) error
	DeleteActor(ctx context.Context, addr ActorKey) error
	LookupID(addr ActorKey) (address.Address, error)
	Version() StateTreeVersion

	Flush(ctx context.Context) (cid.Cid, error)
	Snapshot(ctx context.Context) error
	ClearSnapshot()
	Revert() error
	At(Root) error
	RegisterNewAddress(addr ActorKey) (address.Address, error)

	MutateActor(addr ActorKey, f func(*types.Actor) error) error
	ForEach(f func(ActorKey, *types.Actor) error) error
	GetStore() cbor.IpldStore
}

var stateLog = logging.Logger("vm.statetree")

const (
	// StateTreeVersion0 corresponds to actors < v2.
	StateTreeVersion0 StateTreeVersion = iota
	// StateTreeVersion1 corresponds to actors v2
	StateTreeVersion1
	// StateTreeVersion2 corresponds to actors v3.
	StateTreeVersion2
	// StateTreeVersion3 corresponds to actors v4.
	StateTreeVersion3
	// StateTreeVersion4 corresponds to actors v5 and above.
	StateTreeVersion4
	// StateTreeVersion5 corresponds to actors v10 through v19.
	StateTreeVersion5
	// StateTreeVersion6 stores actor type names and links ActorTypes from Info.
	StateTreeVersion6
)

type StateRoot struct { //nolint
	// State tree version.
	Version StateTreeVersion
	// Actors tree. The structure depends on the state root version.
	Actors cid.Cid
	// Info. The structure depends on the state root version.
	Info cid.Cid
}

// TODO: version this.
type StateInfo0 struct{} //nolint

var lengthBufStateInfo0 = []byte{128}

func (t *StateInfo0) MarshalCBOR(w io.Writer) error {
	if t == nil {
		_, err := w.Write(cbg.CborNull)
		return err
	}
	if _, err := w.Write(lengthBufStateInfo0); err != nil {
		return err
	}

	return nil
}

func (t *StateInfo0) UnmarshalCBOR(r io.Reader) error {
	*t = StateInfo0{}

	br := cbg.GetPeeker(r)
	scratch := make([]byte, 8)

	maj, extra, err := cbg.CborReadHeaderBuf(br, scratch)
	if err != nil {
		return err
	}
	if maj != cbg.MajArray {
		return fmt.Errorf("cbor input should be of type array")
	}

	if extra != 0 {
		return fmt.Errorf("cbor input had wrong number of fields")
	}

	return nil
}

// state stores actors state by their ID.
type State struct {
	root        adt.Map
	actorsRoot  cid.Cid // CID of root when loaded or flushed.
	version     StateTreeVersion
	info        cid.Cid
	actorTypes  builtintypes.ActorTypes
	actorCodes  *manifest.Index
	Store       cbor.IpldStore
	lookupIDFun func(address.Address) (address.Address, error)

	snaps *stateSnaps
}

// VersionForNetwork returns the state tree version for the given network
// version.
func VersionForNetwork(ver network.Version) (StateTreeVersion, error) {
	switch ver {
	case network.Version0, network.Version1, network.Version2, network.Version3:
		return StateTreeVersion0, nil
	case network.Version4, network.Version5, network.Version6, network.Version7, network.Version8, network.Version9:
		return StateTreeVersion1, nil
	case network.Version10, network.Version11:
		return StateTreeVersion2, nil
	case network.Version12:
		return StateTreeVersion3, nil
	case network.Version13, network.Version14, network.Version15, network.Version16, network.Version17:
		return StateTreeVersion4, nil
	case network.Version18, network.Version19, network.Version20, network.Version21,
		network.Version22, network.Version23, network.Version24, network.Version25,
		network.Version26, network.Version27, network.Version28, network.Version29:
		return StateTreeVersion5, nil
	case network.Version30:
		return StateTreeVersion6, nil
	default:
		panic(fmt.Sprintf("unsupported network version %d", ver))
	}
}

func NewState(cst cbor.IpldStore, ver StateTreeVersion) (*State, error) {
	var info cid.Cid
	switch ver {
	case StateTreeVersion0:
		// info is undefined
	case StateTreeVersion1, StateTreeVersion2, StateTreeVersion3, StateTreeVersion4, StateTreeVersion5:
		var err error
		info, err = cst.Put(context.TODO(), new(StateInfo0))
		if err != nil {
			return nil, err
		}
	case StateTreeVersion6:
		return nil, fmt.Errorf("creating a V6 state tree requires a bundle: use NewStateTreeV6")
	default:
		return nil, fmt.Errorf("unsupported state tree version: %d", ver)
	}

	store := adt.WrapStore(context.TODO(), cst)
	var hamt adt.Map
	switch ver {
	case StateTreeVersion0:
		tree, err := states0.NewTree(store)
		if err != nil {
			return nil, fmt.Errorf("failed to create state tree: %v", err)
		}
		hamt = tree.Map
	case StateTreeVersion1:
		tree, err := states2.NewTree(store)
		if err != nil {
			return nil, fmt.Errorf("failed to create state tree: %v", err)
		}
		hamt = tree.Map
	case StateTreeVersion2:
		tree, err := states3.NewTree(store)
		if err != nil {
			return nil, fmt.Errorf("failed to create state tree: %v", err)
		}
		hamt = tree.Map
	case StateTreeVersion3:
		tree, err := states4.NewTree(store)
		if err != nil {
			return nil, fmt.Errorf("failed to create state tree: %w", err)
		}
		hamt = tree.Map
	case StateTreeVersion4:
		tree, err := states5.NewTree(store)
		if err != nil {
			return nil, fmt.Errorf("failed to create state tree: %w", err)
		}
		hamt = tree.Map
	case StateTreeVersion5:
		tree, err := builtintypes.NewTree(store)
		if err != nil {
			return nil, fmt.Errorf("failed to create state tree: %w", err)
		}
		hamt = tree.Map
	default:
		return nil, fmt.Errorf("unsupported state tree version: %d", ver)
	}

	s := &State{
		root:    hamt,
		info:    info,
		version: ver,
		Store:   cst,
		snaps:   newStateSnaps(),
	}
	s.lookupIDFun = s.lookupIDinternal
	return s, nil
}

// NewStateTreeV6 creates an empty actors tree bound to the supplied bundle.
func NewStateTreeV6(ctx context.Context, cst cbor.IpldStore, actorTypes builtintypes.ActorTypes) (*State, error) {
	codes, err := manifest.LoadForStateTreeV6(ctx, cst, actorTypes.Manifest)
	if err != nil {
		return nil, err
	}
	tree, err := builtintypes.NewTree(adt.WrapStore(ctx, cst))
	if err != nil {
		return nil, err
	}
	info, err := cst.Put(ctx, &actorTypes)
	if err != nil {
		return nil, err
	}
	s := &State{
		root:       tree.Map,
		info:       info,
		version:    StateTreeVersion6,
		actorTypes: actorTypes,
		actorCodes: codes,
		Store:      cst,
		snaps:      newStateSnaps(),
	}
	s.lookupIDFun = s.lookupIDinternal
	return s, nil
}

func LoadState(ctx context.Context, cst cbor.IpldStore, c cid.Cid) (*State, error) {
	var root StateRoot
	// Try loading as a new-style state-tree (version/actors tuple).
	if err := cst.Get(context.TODO(), c, &root); err != nil {
		// We failed to decode as the new version, must be an old version.
		root.Actors = c
		root.Version = StateTreeVersion0
	}

	store := adt.WrapStore(context.TODO(), cst)

	var (
		hamt adt.Map
		err  error
	)
	switch root.Version {
	case StateTreeVersion0:
		var tree *states0.Tree
		tree, err = states0.LoadTree(store, root.Actors)
		if tree != nil {
			hamt = tree.Map
		}
	case StateTreeVersion1:
		var tree *states2.Tree
		tree, err = states2.LoadTree(store, root.Actors)
		if tree != nil {
			hamt = tree.Map
		}
	case StateTreeVersion2:
		var tree *states3.Tree
		tree, err = states3.LoadTree(store, root.Actors)
		if tree != nil {
			hamt = tree.Map
		}
	case StateTreeVersion3:
		var tree *states4.Tree
		tree, err = states4.LoadTree(store, root.Actors)
		if tree != nil {
			hamt = tree.Map
		}
	case StateTreeVersion4:
		var tree *states5.Tree
		tree, err = states5.LoadTree(store, root.Actors)
		if tree != nil {
			hamt = tree.Map
		}
	case StateTreeVersion5, StateTreeVersion6:
		var tree *builtintypes.ActorTree
		tree, err = builtintypes.LoadTree(store, root.Actors)
		if tree != nil {
			hamt = tree.Map
		}
	default:
		return nil, fmt.Errorf("unsupported state tree version: %d", root.Version)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to load state tree: %v %v", c, err)
	}

	s := &State{
		root:       hamt,
		actorsRoot: root.Actors,
		info:       root.Info,
		version:    root.Version,
		Store:      cst,
		snaps:      newStateSnaps(),
	}
	s.lookupIDFun = s.lookupIDinternal

	if root.Version == StateTreeVersion6 {
		if err := store.Get(store.Context(), root.Info, &s.actorTypes); err != nil {
			return nil, fmt.Errorf("loading ActorTypes %s: %v", root.Info, err)
		}
		s.actorCodes, err = manifest.LoadForStateTreeV6(store.Context(), cst, s.actorTypes.Manifest)
		if err != nil {
			return nil, err
		}
	}

	return s, nil
}

// ActorTypes returns the bundle recorded in a V6 state root. Older roots have no such block.
func (st *State) ActorTypes() (builtintypes.ActorTypes, bool) {
	return st.actorTypes, st.version == StateTreeVersion6
}

// ActorCodeIndex returns this V6 tree's immutable bundle index, or nil for older trees.
func (st *State) ActorCodeIndex() *manifest.Index {
	return st.actorCodes
}

func (st *State) SetActor(ctx context.Context, addr ActorKey, act *types.Actor) error {
	stateLog.Debugf("set actor addr:", addr.String(), " Balance:", act.Balance.String(), " Head:", act.Head, " Nonce:", act.Nonce)
	iaddr, err := st.LookupID(addr)
	if err != nil {
		return fmt.Errorf("ID lookup failed: %v", err)
	}
	addr = iaddr

	if st.version == StateTreeVersion6 {
		name, ok := st.actorCodes.ByCode[act.Code]
		if !ok {
			return fmt.Errorf("actor code %s absent from manifest %s", act.Code, st.actorTypes.Manifest)
		}
		act.Type = name
	}
	st.snaps.setActor(addr, act)
	return nil
}

func (st *State) lookupIDinternal(addr address.Address) (address.Address, error) {
	act, found, err := st.GetActor(context.Background(), init_.Address)
	if !found || err != nil {
		return address.Undef, fmt.Errorf("getting init actor: %v", err)
	}

	ias, err := st.loadInitState(act)
	if err != nil {
		return address.Undef, fmt.Errorf("loading init actor state: %v", err)
	}

	a, found, err := ias.ResolveAddress(addr)
	if err == nil && !found {
		err = types.ErrActorNotFound
	}
	if err != nil {
		return address.Undef, fmt.Errorf("resolve address %s: %w", addr, err) // ends with %w implements an Unwrap method
	}
	return a, err
}

func (st *State) loadInitState(act *types.Actor) (init_.State, error) {
	store := &AdtStore{st.Store}
	if st.version < StateTreeVersion6 {
		return init_.Load(store, act)
	}
	if act.Code != st.actorCodes.ByName[manifest.InitKey] {
		return nil, fmt.Errorf("actor at %s does not have type %q in manifest %s", init_.Address, manifest.InitKey, st.actorTypes.Manifest)
	}
	return init_.LoadByVersion(store, actorstypes.Version(st.actorTypes.ActorsVersion), act.Head)
}

// LookupID gets the ID address of this actor's `addr` stored in the `InitActor`.
func (st *State) LookupID(addr ActorKey) (address.Address, error) {
	if addr.Protocol() == address.ID {
		return addr, nil
	}
	resa, ok := st.snaps.resolveAddress(addr)
	if ok {
		return resa, nil
	}
	a, err := st.lookupIDFun(addr)
	if err != nil {
		return a, err
	}
	st.snaps.cacheResolveAddress(addr, a)

	return a, nil
}

// ToDo Return nil if it is actor not found[ErrActorNotFound],Because the basis for judgment is: err != nil ==> panic ???
// GetActor returns the actor from any type of `addr` provided.
func (st *State) GetActor(ctx context.Context, addr ActorKey) (*types.Actor, bool, error) {
	var err error
	if addr.Protocol() != address.ID {
		if addr, err = st.LookupID(addr); err != nil {
			if errors.Is(err, types.ErrActorNotFound) {
				return nil, false, nil
			}
			return nil, false, fmt.Errorf("address resolution: %v", err)
		}
	}

	snapAct, err := st.snaps.getActor(addr)
	if err != nil {
		if errors.Is(err, types.ErrActorNotFound) {
			return nil, false, nil
		}
		return nil, false, err
	}

	if snapAct != nil {
		return snapAct, true, nil
	}

	reader := actorReader{tree: st}
	found, err := st.root.Get(abi.AddrKey(addr), &reader)
	if err != nil {
		return nil, false, fmt.Errorf("hamt find failed: %v", err)
	}
	if !found {
		return nil, false, nil
	}

	act := reader.actor
	st.snaps.setActor(addr, &act)

	return &act, true, nil
}

// actorReader decodes each HAMT value using the version and manifest of its own tree.
type actorReader struct {
	tree  *State
	actor types.Actor
}

func (r *actorReader) UnmarshalCBOR(in io.Reader) error {
	switch {
	case r.tree.version <= StateTreeVersion4:
		var act types.ActorV4
		if err := act.UnmarshalCBOR(in); err != nil {
			return err
		}
		v5 := types.AsActorV5(&act)
		r.actor = *types.AsActorFromV5(v5, "")
	case r.tree.version == StateTreeVersion5:
		var act types.ActorV5
		if err := act.UnmarshalCBOR(in); err != nil {
			return err
		}
		r.actor = *types.AsActorFromV5(&act, "")
	case r.tree.version == StateTreeVersion6:
		var act types.ActorV6
		if err := act.UnmarshalCBOR(in); err != nil {
			return err
		}
		code, ok := r.tree.actorCodes.ByName[act.Type]
		if !ok {
			return fmt.Errorf("actor type %q absent from manifest %s", act.Type, r.tree.actorTypes.Manifest)
		}
		r.actor = *types.AsActorFromV6(&act, code)
	default:
		return fmt.Errorf("unsupported state tree version: %d", r.tree.version)
	}
	if r.tree.version <= StateTreeVersion5 {
		if name, _, ok := actors.GetActorMetaByCode(r.actor.Code); ok {
			r.actor.Type = name
		} else if name := builtin.ActorNameByCode(r.actor.Code); name != "<unknown>" {
			r.actor.Type = actors.CanonicalName(name)
		}
	}
	return nil
}

func (st *State) DeleteActor(ctx context.Context, addr ActorKey) error {
	stateLog.Debugf("Delete Actor ", addr)
	if addr == address.Undef {
		return fmt.Errorf("DeleteActor called on undefined address")
	}

	iaddr, err := st.LookupID(addr)
	if err != nil {
		if errors.Is(err, types.ErrActorNotFound) {
			return fmt.Errorf("resolution lookup failed (%s): %v", addr, err)
		}
		return fmt.Errorf("address resolution: %v", err)
	}

	addr = iaddr

	_, found, err := st.GetActor(ctx, addr)
	if err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("resolution lookup failed (%s): %v", addr, err)
	}

	st.snaps.deleteActor(addr)

	return nil
}

func (st *State) Flush(ctx context.Context) (cid.Cid, error) {
	ctx, span := trace.StartSpan(ctx, "stateTree.Flush") //nolint:staticcheck
	defer span.End()
	if len(st.snaps.layers) != 1 {
		return cid.Undef, fmt.Errorf("tried to flush state tree with snapshots on the stack")
	}

	// A failed flush can leave the in-memory HAMT partially updated.
	st.actorsRoot = cid.Undef
	for addr, sto := range st.snaps.layers[0].actors {
		if sto.Delete {
			if err := st.root.Delete(abi.AddrKey(addr)); err != nil {
				return cid.Undef, err
			}
			continue
		}
		key := abi.AddrKey(addr)
		var err error
		switch {
		case st.version <= StateTreeVersion4:
			err = st.root.Put(key, sto.Act.Tov4())
		case st.version == StateTreeVersion5:
			err = st.root.Put(key, sto.Act.Tov5())
		case st.version == StateTreeVersion6:
			name, ok := st.actorCodes.ByCode[sto.Act.Code]
			if !ok {
				return cid.Undef, fmt.Errorf("actor code %s absent from manifest %s", sto.Act.Code, st.actorTypes.Manifest)
			}
			err = st.root.Put(key, sto.Act.Tov6(name))
		}
		if err != nil {
			return cid.Undef, err
		}
	}

	root, err := st.root.Root()
	if err != nil {
		return cid.Undef, fmt.Errorf("failed to flush state-tree hamt: %v", err)
	}
	st.actorsRoot = root
	// If we're version 0, return a raw tree.
	if st.version == StateTreeVersion0 {
		return root, nil
	}
	// Otherwise, return a versioned tree.
	return st.Store.Put(ctx, &StateRoot{Version: st.version, Actors: root, Info: st.info})
}

func (st *State) Snapshot(ctx context.Context) error {
	ctx, span := trace.StartSpan(ctx, "stateTree.SnapShot") //nolint:staticcheck
	defer span.End()

	st.snaps.addLayer()

	return nil
}

func (st *State) ClearSnapshot() {
	st.snaps.mergeLastLayer()
}

func (st *State) RegisterNewAddress(addr ActorKey) (address.Address, error) {
	var out address.Address
	err := st.MutateActor(init_.Address, func(initact *types.Actor) error {
		ias, err := st.loadInitState(initact)
		if err != nil {
			return err
		}

		oaddr, err := ias.MapAddressToNewID(addr)
		if err != nil {
			return err
		}
		out = oaddr

		ncid, err := st.Store.Put(context.TODO(), ias)
		if err != nil {
			return err
		}

		initact.Head = ncid
		return nil
	})
	if err != nil {
		return address.Undef, err
	}

	return out, nil
}

type AdtStore struct{ cbor.IpldStore }

func (a *AdtStore) Context() context.Context {
	return context.TODO()
}

var _ adt.Store = (*AdtStore)(nil)

func (st *State) Revert() error {
	st.snaps.dropLayer()
	st.snaps.addLayer()

	return nil
}

func (st *State) MutateActor(addr ActorKey, f func(*types.Actor) error) error {
	act, found, err := st.GetActor(context.Background(), addr)
	if !found || err != nil {
		return err
	}

	if err := f(act); err != nil {
		return err
	}

	return st.SetActor(context.Background(), addr, act)
}

func (st *State) ForEach(f func(ActorKey, *types.Actor) error) error {
	// Walk through layers, if any.
	seen := make(map[address.Address]struct{})
	for i := len(st.snaps.layers) - 1; i >= 0; i-- {
		for addr, op := range st.snaps.layers[i].actors {
			if _, ok := seen[addr]; ok {
				continue
			}
			seen[addr] = struct{}{}
			if op.Delete {
				continue
			}
			act := op.Act // copy
			if err := f(addr, &act); err != nil {
				return err
			}
		}
	}

	// Now walk through the saved actors.
	reader := actorReader{tree: st}
	return st.root.ForEach(&reader, func(k string) error {
		addr, err := address.NewFromBytes([]byte(k))
		if err != nil {
			return fmt.Errorf("invalid address (%x) found in state tree key: %w", []byte(k), err)
		}

		// no need to record anything here, there are no duplicates in the actors HAMT
		// itself.
		if _, ok := seen[addr]; ok {
			return nil
		}

		act := reader.actor
		return f(addr, &act)
	})
}

// Version returns the version of the StateTree data structure in use.
func (st *State) Version() StateTreeVersion {
	return st.version
}

func (st *State) GetStore() cbor.IpldStore {
	return st.Store
}

func (st *State) At(root Root) error {
	newState, err := LoadState(context.Background(), st.Store, root)
	if err != nil {
		return err
	}

	*st = *newState
	return nil
}

func Diff(oldTree, newTree *State) (map[string]types.Actor, error) {
	out := map[string]types.Actor{}
	if oldTree.version == StateTreeVersion6 && newTree.version == StateTreeVersion6 &&
		oldTree.actorsRoot.Defined() && oldTree.actorsRoot == newTree.actorsRoot {
		return out, nil
	}

	var (
		ncval, ocval cbg.Deferred
		buf          = bytes.NewReader(nil)
		reader       = actorReader{tree: newTree}
	)
	if err := newTree.root.ForEach(&ncval, func(k string) error {
		addr, err := address.NewFromBytes([]byte(k))
		if err != nil {
			return fmt.Errorf("address in state tree was not valid: %v", err)
		}

		found, err := oldTree.root.Get(abi.AddrKey(addr), &ocval)
		if err != nil {
			return err
		}

		if found && bytes.Equal(ocval.Raw, ncval.Raw) {
			return nil // not changed
		}

		buf.Reset(ncval.Raw)
		if err := reader.UnmarshalCBOR(buf); err != nil {
			return err
		}
		out[addr.String()] = reader.actor
		return nil
	}); err != nil {
		return nil, err
	}
	return out, nil
}
