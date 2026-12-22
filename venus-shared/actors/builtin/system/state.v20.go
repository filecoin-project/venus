// FETCHED FROM LOTUS: builtin/system/state.go.template

package system

import (
	"fmt"

	actorstypes "github.com/filecoin-project/go-state-types/actors"
	"github.com/filecoin-project/go-state-types/manifest"
	"golang.org/x/xerrors"

	"github.com/ipfs/go-cid"

	"github.com/filecoin-project/venus/venus-shared/actors"
	"github.com/filecoin-project/venus/venus-shared/actors/adt"

	system20 "github.com/filecoin-project/go-state-types/builtin/v20/system"
)

var _ State = (*state20)(nil)

func load20(store adt.Store, root cid.Cid) (State, error) {
	out := state20{store: store}
	err := store.Get(store.Context(), root, &out)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func make20(store adt.Store) (State, error) {
	out := state20{store: store}
	out.State = system20.State{}
	return &out, nil
}

type state20 struct {
	system20.State
	store adt.Store
}

func (s *state20) GetState() interface{} {
	return &s.State
}

func (s *state20) GetBuiltinActors() cid.Cid {

	return cid.Undef

}

func (s *state20) SetBuiltinActors(c cid.Cid) error {

	return xerrors.New("system actor state has no manifest cid from v20")

}

func (s *state20) ActorKey() string {
	return manifest.SystemKey
}

func (s *state20) ActorVersion() actorstypes.Version {
	return actorstypes.Version20
}

func (s *state20) Code() cid.Cid {
	code, ok := actors.GetActorCodeID(s.ActorVersion(), s.ActorKey())
	if !ok {
		panic(fmt.Errorf("didn't find actor %v code id for actor version %d", s.ActorKey(), s.ActorVersion()))
	}

	return code
}
