package types

import (
	"errors"

	"github.com/ipfs/go-cid"
)

// StateActorTypesOptions selects an explicit state root instead of a tipset's parent state.
type StateActorTypesOptions struct {
	StateRoot *cid.Cid `json:",omitempty"`
}

// Validate checks that an explicit root and tipset selection are mutually exclusive.
func (o StateActorTypesOptions) Validate(hasTipSet bool) error {
	if o.StateRoot == nil {
		return nil
	}
	if !o.StateRoot.Defined() {
		return errors.New("state root must be defined")
	}
	if hasTipSet {
		return errors.New("provide either a state root or a tipset, not both")
	}
	return nil
}

// ActorTypes describes the builtin actor bundle used by one state tree.
type ActorTypes struct {
	// StateVersion is the format version of the selected state tree.
	StateVersion StateTreeVersion
	// ActorsVersion is the major version of the builtin actors bundle.
	ActorsVersion uint64
	// ManifestData is the CID of the block listing actor names and code CIDs. It is undefined before actors v8.
	ManifestData cid.Cid
	// Manifest is the CID of the bundle manifest root. It is omitted when the root is unknown for a historical state.
	Manifest *cid.Cid `json:",omitempty"`
	// Codes maps each builtin actor type name to its code CID in this state.
	Codes map[string]cid.Cid
}
