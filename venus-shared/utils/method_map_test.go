package utils

import (
	"fmt"
	"slices"
	"testing"

	actortypes "github.com/filecoin-project/go-state-types/actors"
	"github.com/filecoin-project/go-state-types/manifest"
	tf "github.com/filecoin-project/venus/pkg/testhelpers/testflags"
	"github.com/filecoin-project/venus/venus-shared/actors"
	"github.com/filecoin-project/venus/venus-shared/types"
	"github.com/ipfs/go-cid"
	"github.com/stretchr/testify/assert"
)

func TestMethodMap(t *testing.T) {
	tf.UnitTest(t)

	t.Run("Default to load mainnet actors", func(t *testing.T) {
		for _, actorsMetadata := range actors.EmbeddedBuiltinActorsMetadata {
			if actorsMetadata.Network == string(types.NetworkNameMain) {
				for name, actor := range actorsMetadata.Actors {
					checkActorCode(t, actorsMetadata.Version, actor, name, actorsMetadata.Network)
				}
			}
		}
	})

	t.Run("ReLoad butterflynet actors", func(t *testing.T) {
		assert.Nil(t, actors.SetNetworkBundle(int(types.NetworkCalibnet)))
		ReloadMethodsMap()
		for _, actorsMetadata := range actors.EmbeddedBuiltinActorsMetadata {
			if actorsMetadata.Network == string(types.NetworkNameCalibration) {
				for name, actor := range actorsMetadata.Actors {
					checkActorCode(t, actorsMetadata.Version, actor, name, actorsMetadata.Network)
				}
			}
		}
	})
}

func checkActorCode(t *testing.T, actorVersion actortypes.Version, actorCode cid.Cid, actorName, networkName string) {
	// Versions that do not ship an actor source have no method definitions for its code CID;
	// FIP-0121 removes datacap and verifiedregistry from the v20 actor sources this way.
	if !slices.Contains(manifest.GetBuiltinActorsKeys(actorVersion), actorName) {
		return
	}

	_, ok := MethodsMap[actorCode]
	comment := fmt.Sprintf("actor %s not found: %s %d %s", actorCode, networkName, actorVersion, actorName)
	assert.Truef(t, ok, comment)

	res, ok := actors.GetActorCodeID(actorVersion, actorName)
	assert.Truef(t, ok, comment)
	assert.Equalf(t, actorCode, res, "actor not found: name %s expect %s, actual %s", actorName, actorCode, res)
}
