package policy

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/filecoin-project/go-state-types/abi"
	"github.com/filecoin-project/go-state-types/builtin"
	"github.com/filecoin-project/go-state-types/network"
)

func TestGetSectorMaxLifetime(t *testing.T) {
	proof := abi.RegisteredSealProof_StackedDrg32GiBV1_1

	tenYears := builtin.SealProofPoliciesV30[proof].SectorMaxLifetime
	fiveYears := builtin.SealProofPoliciesV11[proof].SectorMaxLifetime
	require.Greater(t, tenYears, fiveYears)

	require.Equal(t, fiveYears, GetSectorMaxLifetime(proof, network.Version10))
	require.Equal(t, fiveYears, GetSectorMaxLifetime(proof, network.Version11))
	require.Equal(t, fiveYears, GetSectorMaxLifetime(proof, network.Version29))
	require.Equal(t, tenYears, GetSectorMaxLifetime(proof, network.Version30))
}
