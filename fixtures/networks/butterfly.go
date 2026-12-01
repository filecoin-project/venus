package networks

import (
	"github.com/filecoin-project/go-address"
	"github.com/filecoin-project/go-state-types/abi"
	"github.com/filecoin-project/go-state-types/network"
	builtin2 "github.com/filecoin-project/specs-actors/v2/actors/builtin"
	"github.com/filecoin-project/venus/pkg/config"
	"github.com/filecoin-project/venus/pkg/constants"
	"github.com/filecoin-project/venus/venus-shared/actors/builtin"
	"github.com/filecoin-project/venus/venus-shared/types"
)

func ButterflySnapNet() *NetworkConf {
	nc := &NetworkConf{
		Bootstrap: config.BootstrapConfig{
			Addresses: []string{
				"/dns4/bootstrap-0.butterfly.fildev.network/tcp/1347/p2p/12D3KooWPhvJbMgjBH7Zzph2GjLYETkKmHkE78kafaFcq6e26M2q",
				"/dns4/bootstrap-1.butterfly.fildev.network/tcp/1347/p2p/12D3KooWH2MfV7XPbVjpW93Y7nqfPmLpgHegJ5rXN9vq6PXmHvWw",
			},
			Period: "30s",
		},
		Network: config.NetworkParamsConfig{
			DevNet:                true,
			NetworkType:           types.NetworkButterfly,
			GenesisNetworkVersion: network.Version29,
			ReplaceProofTypes: []abi.RegisteredSealProof{
				abi.RegisteredSealProof_StackedDrg512MiBV1,
				abi.RegisteredSealProof_StackedDrg32GiBV1,
				abi.RegisteredSealProof_StackedDrg64GiBV1,
			},
			BlockDelay:              30,
			ConsensusMinerMinPower:  2 << 30,
			MinVerifiedDealSize:     1 << 20,
			PreCommitChallengeDelay: abi.ChainEpoch(150),
			ForkUpgradeParam: &config.ForkUpgradeConfig{
				BreezeGasTampingDuration:             120,
				UpgradeBreezeHeight:                  -1,
				UpgradeSmokeHeight:                   -2,
				UpgradeIgnitionHeight:                -3,
				UpgradeRefuelHeight:                  -4,
				UpgradeAssemblyHeight:                -5,
				UpgradeTapeHeight:                    -6,
				UpgradeLiftoffHeight:                 -7,
				UpgradeKumquatHeight:                 -8,
				UpgradeCalicoHeight:                  -9,
				UpgradePersianHeight:                 -10,
				UpgradeOrangeHeight:                  -11,
				UpgradeClausHeight:                   -12,
				UpgradeTrustHeight:                   -13,
				UpgradeNorwegianHeight:               -14,
				UpgradeTurboHeight:                   -15,
				UpgradeHyperdriveHeight:              -16,
				UpgradeChocolateHeight:               -17,
				UpgradeOhSnapHeight:                  -18,
				UpgradeSkyrHeight:                    -19,
				UpgradeSharkHeight:                   -20,
				UpgradeHyggeHeight:                   -21,
				UpgradeLightningHeight:               -22,
				UpgradeThunderHeight:                 -23,
				UpgradeWatermelonHeight:              -24,
				UpgradeWatermelonFixHeight:           -100, // This fix upgrade only ran on calibrationnet
				UpgradeWatermelonFix2Height:          -101, // This fix upgrade only ran on calibrationnet
				UpgradeDragonHeight:                  -25,
				UpgradeCalibrationDragonFixHeight:    -102, // This fix upgrade only ran on calibrationnet
				UpgradePhoenixHeight:                 -26,
				UpgradeWaffleHeight:                  -27,
				UpgradeTuktukHeight:                  -28,
				UpgradeTuktukPowerRampDurationEpochs: builtin.EpochsInYear,
				UpgradeTeepHeight:                    -29,  // Changed to positive for NV27 Butterfly to avoid VestingFunds issue
				UpgradeTockFixHeight:                 -103, // This fix upgrade only ran on calibrationnet
				UpgradeTockHeight:                    -30,  // Changed to positive for NV27 Butterfly to avoid VestingFunds issue
				UpgradeGoldenWeekHeight:              -31,
				UpgradeFireHorseHeight:               -32,
				UpgradeSolsticeHeight:                -33,                             // nv29 comes from the genesis version here, so no upgrade is scheduled for it
				UpgradeXxHeight:                      config.UpgradeHeightUnscheduled, // Placeholder height for nv30, to be updated once the upgrade is named and scheduled
			},
			SolsticeRewardBootstrapParams: config.SolsticeRewardBootstrapParams{
				SWATimelockEpochs:                 40,
				ConsensusWeightRampDurationEpochs: builtin2.EpochsInHour * 2 * 9, // nine quarters of two hours
				ConsensusWeight: config.SolsticeRewardWeightParams{
					VStart: 95 * config.SolsticeRewardWeightPercent,
					Floor:  50 * config.SolsticeRewardWeightPercent,
					Cap:    95 * config.SolsticeRewardWeightPercent,
				},
				ServiceWeight: config.SolsticeRewardWeightParams{
					VStart: 5 * config.SolsticeRewardWeightPercent,
					Floor:  5 * config.SolsticeRewardWeightPercent,
					Cap:    10 * config.SolsticeRewardWeightPercent,
				},
				SWAActor:            mustParseFilOrEthAddress("0x17c43bC9d8E8600ebE7599C18f2dA2D5CED68D95"),
				SRAActor:            mustParseFilOrEthAddress("0xea340224F4df7D01d2657964215E37452165b0A1"),
				InitialOrchestrator: mustParseFilOrEthAddress("0x48C7DC38e74C9fA9eA6484Ad6Ad0520349dC9B40"),
			},
			DrandSchedule:           map[abi.ChainEpoch]config.DrandEnum{0: config.DrandQuicknet},
			AddressNetwork:          address.Testnet,
			PropagationDelaySecs:    6,
			AllowableClockDriftSecs: 1,
			Eip155ChainID:           3141592,
			ActorDebugging:          false,
			F3Enabled:               true,

			UpgradeTeepInitialFilReserved: constants.WholeFIL(1_600_000_000), // FIP-0100: 300M -> 1.6B FIL
		},
	}

	return nc
}
