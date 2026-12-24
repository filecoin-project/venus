package genesis

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"

	"github.com/filecoin-project/go-address"
	actorstypes "github.com/filecoin-project/go-state-types/actors"
	"github.com/filecoin-project/go-state-types/big"
	"github.com/filecoin-project/go-state-types/exitcode"
	"github.com/filecoin-project/go-state-types/network"
	"github.com/ipfs/go-cid"
	"github.com/stretchr/testify/require"

	power0 "github.com/filecoin-project/specs-actors/actors/builtin/power"
	reward0 "github.com/filecoin-project/specs-actors/actors/builtin/reward"
	smoothing0 "github.com/filecoin-project/specs-actors/actors/util/smoothing"
	reward2 "github.com/filecoin-project/specs-actors/v2/actors/builtin/reward"
	smoothing2 "github.com/filecoin-project/specs-actors/v2/actors/util/smoothing"
	reward4 "github.com/filecoin-project/specs-actors/v4/actors/builtin/reward"
	smoothing4 "github.com/filecoin-project/specs-actors/v4/actors/util/smoothing"

	power15 "github.com/filecoin-project/go-state-types/builtin/v15/power"
	smoothing15 "github.com/filecoin-project/go-state-types/builtin/v15/util/smoothing"
	power20 "github.com/filecoin-project/go-state-types/builtin/v20/power"
	reward20 "github.com/filecoin-project/go-state-types/builtin/v20/reward"
	smoothing20 "github.com/filecoin-project/go-state-types/builtin/v20/util/smoothing"

	builtin0 "github.com/filecoin-project/specs-actors/actors/builtin"

	"github.com/filecoin-project/venus/pkg/vm"
	"github.com/filecoin-project/venus/venus-shared/actors/builtin/power"
	"github.com/filecoin-project/venus/venus-shared/actors/builtin/reward"
	"github.com/filecoin-project/venus/venus-shared/types"
)

type stubExecVM struct {
	reply    []byte
	exitCode exitcode.ExitCode
	applyErr error

	calls   int
	lastMsg *types.Message
}

var _ vm.Interface = (*stubExecVM)(nil)

func (s *stubExecVM) ApplyMessage(context.Context, types.ChainMsg) (*vm.Ret, error) {
	return nil, errors.New("ApplyMessage is not expected")
}

func (s *stubExecVM) ApplyImplicitMessage(_ context.Context, msg types.ChainMsg) (*vm.Ret, error) {
	m, ok := msg.(*types.Message)
	if !ok {
		return nil, errors.New("expected *types.Message")
	}
	s.calls++
	s.lastMsg = m
	if s.applyErr != nil {
		return nil, s.applyErr
	}
	return &vm.Ret{Receipt: types.MessageReceipt{ExitCode: s.exitCode, Return: s.reply}}, nil
}

func (s *stubExecVM) Flush(context.Context) (cid.Cid, error) {
	return cid.Undef, errors.New("Flush is not expected")
}

type cborMarshaler interface {
	MarshalCBOR(w io.Writer) error
}

func marshalReturn(t *testing.T, v cborMarshaler) []byte {
	t.Helper()
	var buf bytes.Buffer
	require.NoError(t, v.MarshalCBOR(&buf))
	return buf.Bytes()
}

func TestCurrentTotalPowerVersionBranches(t *testing.T) {
	maddr, err := address.NewIDAddress(1000)
	require.NoError(t, err)

	est0 := smoothing0.FilterEstimate{
		PositionEstimate: big.NewInt(1101),
		VelocityEstimate: big.NewInt(1102),
	}
	est15 := smoothing15.FilterEstimate{
		PositionEstimate: big.NewInt(1201),
		VelocityEstimate: big.NewInt(1202),
	}
	est20 := smoothing20.FilterEstimate{
		PositionEstimate: big.NewInt(1301),
		VelocityEstimate: big.NewInt(1302),
	}

	v0Payload := marshalReturn(t, &power0.CurrentTotalPowerReturn{
		RawBytePower:            big.NewInt(1),
		QualityAdjPower:         big.NewInt(2),
		PledgeCollateral:        big.NewInt(3),
		QualityAdjPowerSmoothed: &est0,
	})
	v15Payload := marshalReturn(t, &power15.CurrentTotalPowerReturn{
		RawBytePower:            big.NewInt(1),
		QualityAdjPower:         big.NewInt(2),
		PledgeCollateral:        big.NewInt(3),
		QualityAdjPowerSmoothed: est15,
		RampStartEpoch:          10,
		RampDurationEpochs:      20,
	})
	v20Payload := marshalReturn(t, &power20.CurrentTotalPowerReturn{
		RawBytePower:            big.NewInt(1),
		QualityAdjPower:         big.NewInt(2),
		PledgeCollateral:        big.NewInt(3),
		QualityAdjPowerSmoothed: est20,
	})

	tests := []struct {
		name    string
		nv      network.Version
		payload []byte
		want    smoothing15.FilterEstimate
		wantErr bool
	}{
		{
			name:    "nv30 decodes v20 layout",
			nv:      network.Version30,
			payload: v20Payload,
			want:    smoothing15.FilterEstimate(est20),
		},
		{
			name:    "nv30 rejects v15 layout",
			nv:      network.Version30,
			payload: v15Payload,
			wantErr: true,
		},
		{
			name:    "nv29 decodes v15 layout",
			nv:      network.Version29,
			payload: v15Payload,
			want:    est15,
		},
		{
			name:    "nv24 decodes v15 layout",
			nv:      network.Version24,
			payload: v15Payload,
			want:    est15,
		},
		{
			name:    "nv24 rejects v20 layout",
			nv:      network.Version24,
			payload: v20Payload,
			wantErr: true,
		},
		{
			name:    "nv23 decodes v0 layout",
			nv:      network.Version23,
			payload: v0Payload,
			want:    smoothing15.FilterEstimate(est0),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stub := &stubExecVM{reply: tc.payload}
			got, err := currentTotalPower(context.Background(), tc.nv, stub, maddr)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.want.PositionEstimate.String(), got.PositionEstimate.String())
			require.Equal(t, tc.want.VelocityEstimate.String(), got.VelocityEstimate.String())
			require.Equal(t, 1, stub.calls)
			require.Equal(t, power.Address, stub.lastMsg.To)
			require.Equal(t, maddr, stub.lastMsg.From)
			require.Equal(t, builtin0.MethodsPower.CurrentTotalPower, stub.lastMsg.Method)
		})
	}
}

func TestCurrentEpochBlockRewardVersionBranches(t *testing.T) {
	maddr, err := address.NewIDAddress(1000)
	require.NoError(t, err)

	est0 := smoothing0.FilterEstimate{
		PositionEstimate: big.NewInt(2101),
		VelocityEstimate: big.NewInt(2102),
	}
	est2 := smoothing2.FilterEstimate{
		PositionEstimate: big.NewInt(2201),
		VelocityEstimate: big.NewInt(2202),
	}
	est4 := smoothing4.FilterEstimate{
		PositionEstimate: big.NewInt(2301),
		VelocityEstimate: big.NewInt(2302),
	}
	est20 := smoothing20.FilterEstimate{
		PositionEstimate: big.NewInt(2401),
		VelocityEstimate: big.NewInt(2402),
	}

	payload0 := marshalReturn(t, &reward0.ThisEpochRewardReturn{
		ThisEpochReward:         big.NewInt(9),
		ThisEpochRewardSmoothed: &est0,
		ThisEpochBaselinePower:  big.NewInt(8888),
	})
	payload2 := marshalReturn(t, &reward2.ThisEpochRewardReturn{
		ThisEpochRewardSmoothed: est2,
		ThisEpochBaselinePower:  big.NewInt(7777),
	})
	payload4 := marshalReturn(t, &reward4.ThisEpochRewardReturn{
		ThisEpochRewardSmoothed: est4,
		ThisEpochBaselinePower:  big.NewInt(6666),
	})
	payload20 := marshalReturn(t, &reward20.ThisEpochRewardReturn{
		ThisEpochRewardSmoothed:       est20,
		ThisEpochBaselinePower:        big.NewInt(5555),
		ThisEpochImplicitStreamWeight: 77,
	})

	tests := []struct {
		name         string
		av           actorstypes.Version
		payload      []byte
		wantBaseline string
		wantPosition string
		wantVelocity string
		wantErr      bool
	}{
		{
			name:         "av20 decodes v20 layout",
			av:           actorstypes.Version20,
			payload:      payload20,
			wantBaseline: "5555",
			wantPosition: "2401",
			wantVelocity: "2402",
		},
		{
			name:    "av20 rejects v4 layout",
			av:      actorstypes.Version20,
			payload: payload4,
			wantErr: true,
		},
		{
			name:         "av19 decodes v4 layout",
			av:           actorstypes.Version19,
			payload:      payload4,
			wantBaseline: "6666",
			wantPosition: "2301",
			wantVelocity: "2302",
		},
		{
			name:         "av2 decodes v2 layout",
			av:           actorstypes.Version2,
			payload:      payload2,
			wantBaseline: "7777",
			wantPosition: "2201",
			wantVelocity: "2202",
		},
		{
			name:         "av0 decodes v0 layout",
			av:           actorstypes.Version0,
			payload:      payload0,
			wantBaseline: "8888",
			wantPosition: "2101",
			wantVelocity: "2102",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stub := &stubExecVM{reply: tc.payload}
			baseline, smoothed, err := currentEpochBlockReward(context.Background(), stub, maddr, tc.av)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.wantBaseline, baseline.String())
			require.Equal(t, tc.wantPosition, smoothed.PositionEstimate.String())
			require.Equal(t, tc.wantVelocity, smoothed.VelocityEstimate.String())
			require.Equal(t, 1, stub.calls)
			require.Equal(t, reward.Address, stub.lastMsg.To)
			require.Equal(t, maddr, stub.lastMsg.From)
			require.Equal(t, reward.Methods.ThisEpochReward, stub.lastMsg.Method)
		})
	}
}
