package genesis

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math/rand"

	cborutil "github.com/filecoin-project/go-cbor-util"

	reward2 "github.com/filecoin-project/specs-actors/v2/actors/builtin/reward"

	power4 "github.com/filecoin-project/specs-actors/v4/actors/builtin/power"
	builtin6 "github.com/filecoin-project/specs-actors/v6/actors/builtin"

	reward4 "github.com/filecoin-project/specs-actors/v4/actors/builtin/reward"

	smoothing9 "github.com/filecoin-project/go-state-types/builtin/v9/util/smoothing"

	power15 "github.com/filecoin-project/go-state-types/builtin/v15/power"
	smoothing15 "github.com/filecoin-project/go-state-types/builtin/v15/util/smoothing"
	power20 "github.com/filecoin-project/go-state-types/builtin/v20/power"
	reward20 "github.com/filecoin-project/go-state-types/builtin/v20/reward"

	"github.com/filecoin-project/venus/venus-shared/actors/builtin"

	"github.com/filecoin-project/venus/venus-shared/actors/policy"

	"github.com/filecoin-project/venus/venus-shared/actors/adt"

	actorstypes "github.com/filecoin-project/go-state-types/actors"
	"github.com/filecoin-project/go-state-types/network"

	builtintypes "github.com/filecoin-project/go-state-types/builtin"
	miner14 "github.com/filecoin-project/go-state-types/builtin/v14/miner"
	minertypes "github.com/filecoin-project/go-state-types/builtin/v8/miner"
	miner9 "github.com/filecoin-project/go-state-types/builtin/v9/miner"

	"github.com/filecoin-project/venus/venus-shared/actors/builtin/power"
	"github.com/filecoin-project/venus/venus-shared/actors/builtin/reward"
	"github.com/filecoin-project/venus/venus-shared/actors/builtin/system"

	"github.com/filecoin-project/venus/venus-shared/actors/builtin/market"
	"github.com/filecoin-project/venus/venus-shared/actors/builtin/miner"

	"github.com/ipfs/go-cid"
	cbor "github.com/ipfs/go-ipld-cbor"
	cbg "github.com/whyrusleeping/cbor-gen"

	"github.com/filecoin-project/go-address"
	"github.com/filecoin-project/go-state-types/abi"
	"github.com/filecoin-project/go-state-types/big"
	"github.com/filecoin-project/go-state-types/crypto"
	builtin0 "github.com/filecoin-project/specs-actors/actors/builtin"
	miner0 "github.com/filecoin-project/specs-actors/actors/builtin/miner"
	power0 "github.com/filecoin-project/specs-actors/actors/builtin/power"
	reward0 "github.com/filecoin-project/specs-actors/actors/builtin/reward"

	"github.com/filecoin-project/venus/pkg/chain"
	"github.com/filecoin-project/venus/pkg/config"
	"github.com/filecoin-project/venus/pkg/consensusfault"
	crypto2 "github.com/filecoin-project/venus/pkg/crypto"
	"github.com/filecoin-project/venus/pkg/fork"
	"github.com/filecoin-project/venus/pkg/fvm"
	"github.com/filecoin-project/venus/pkg/state/tree"
	"github.com/filecoin-project/venus/pkg/util/ffiwrapper/impl"
	"github.com/filecoin-project/venus/pkg/vm"
	"github.com/filecoin-project/venus/pkg/vm/gas"
	"github.com/filecoin-project/venus/pkg/vm/vmcontext"
	"github.com/filecoin-project/venus/pkg/vmsupport"
	"github.com/filecoin-project/venus/venus-shared/types"

	power11 "github.com/filecoin-project/go-state-types/builtin/v11/power"
	power2 "github.com/filecoin-project/specs-actors/v2/actors/builtin/power"
)

func MinerAddress(genesisIndex uint64) address.Address {
	maddr, err := address.NewIDAddress(MinerStart + genesisIndex)
	if err != nil {
		panic(err)
	}

	return maddr
}

type fakedSigSyscalls struct {
	vmcontext.SyscallsImpl
}

func (fss *fakedSigSyscalls) VerifySignature(ctx context.Context, view vmcontext.SyscallsStateView, signature crypto.Signature, signer address.Address, plaintext []byte) error {
	return nil
}

func mkFakedSigSyscalls(sys vmcontext.SyscallsImpl) vmcontext.SyscallsImpl {
	return &fakedSigSyscalls{
		sys,
	}
}

// Note: Much of this is brittle, if the methodNum / param / return changes, it will break things
func SetupStorageMiners(ctx context.Context,
	cs *chain.Store,
	sroot cid.Cid,
	miners []Miner,
	nv network.Version,
	para *config.ForkUpgradeConfig,
	synthetic bool,
) (cid.Cid, error) {
	cst := cbor.NewCborStore(cs.Blockstore())
	av, err := actorstypes.VersionForNetwork(nv)
	if err != nil {
		return cid.Undef, fmt.Errorf("get actor version: %w", err)
	}

	csc := func(context.Context, abi.ChainEpoch, tree.Tree) (abi.TokenAmount, error) {
		return big.Zero(), nil
	}

	faultChecker := consensusfault.NewFaultChecker(cs, fork.NewMockFork())
	syscalls := vmsupport.NewSyscalls(faultChecker, impl.ProofVerifier)
	gasPirceSchedule := gas.NewPricesSchedule(para)

	newVM := func(base cid.Cid) (vm.Interface, error) {
		vmopt := vm.VmOption{
			CircSupplyCalculator: csc,
			Rnd:                  &fakeRand{},
			BaseFee:              big.NewInt(0),
			Epoch:                0,
			PRoot:                base,
			NetworkVersion:       nv,
			Bsstore:              cs.Blockstore(),
			SysCallsImpl:         mkFakedSigSyscalls(syscalls),
			GasPriceSchedule:     gasPirceSchedule,
			Fork:                 fork.NewMockFork(),
		}

		return fvm.NewVM(ctx, vmopt)
	}

	genesisVM, err := newVM(sroot)
	if err != nil {
		return cid.Undef, fmt.Errorf("failed to create vm: %w", err)
	}

	if len(miners) == 0 {
		return cid.Undef, errors.New("no genesis miners")
	}

	minerInfos := make([]struct {
		maddr address.Address

		presealExp abi.ChainEpoch

		dealIDs      []abi.DealID
		sectorWeight []abi.StoragePower
	}, len(miners))

	maxLifetime, err := policy.GetMaxSectorExpirationExtension(nv)
	if err != nil {
		return cid.Undef, fmt.Errorf("failed to get max extension: %w", err)
	}

	// FIP-0118 removed deals: from nv29 the miner actor rejects deal-bearing pre-commits and
	// InternalSectorSetupForPreseal activates preseal sectors with maximum QA power instead of
	// deriving it from deal weight.
	presealDeals := nv < network.Version29

	maxPeriods := maxLifetime / minertypes.WPoStProvingPeriod
	rawPow, qaPow := big.NewInt(0), big.NewInt(0)
	for i, m := range miners {
		// Create miner through power actor
		i := i
		m := m

		variant := miner.SealProofVariant_Standard
		if synthetic {
			variant = miner.SealProofVariant_Synthetic
		}
		spt, err := miner.SealProofTypeFromSectorSize(m.SectorSize, nv, variant)
		if err != nil {
			return cid.Undef, err
		}

		ppt, err := spt.RegisteredWindowPoStProofByNetworkVersion(nv)
		if err != nil {
			return cid.Undef, fmt.Errorf("failed to convert spt to wpt: %w", err)
		}

		{
			var params []byte
			if nv <= network.Version10 {
				constructorParams := &power2.CreateMinerParams{
					Owner:         m.Worker,
					Worker:        m.Worker,
					Peer:          []byte(m.PeerID),
					SealProofType: spt,
				}

				params = mustEnc(constructorParams)
			} else {
				constructorParams := &power11.CreateMinerParams{
					Owner:               m.Worker,
					Worker:              m.Worker,
					Peer:                []byte(m.PeerID),
					WindowPoStProofType: ppt,
				}

				params = mustEnc(constructorParams)
			}

			deposit, err := CalculateMinerCreationDepositForGenesis(ctx, genesisVM, adt.WrapStore(ctx, cst), ppt)
			if err != nil {
				return cid.Undef, fmt.Errorf("calculating miner creation deposit: %w", err)
			}

			rval, err := doExecValue(ctx, genesisVM, power.Address, m.Owner, deposit, power.Methods.CreateMiner, params)
			if err != nil {
				return cid.Undef, fmt.Errorf("failed to create genesis miner: %w", err)
			}

			var ma power0.CreateMinerReturn
			if err := ma.UnmarshalCBOR(bytes.NewReader(rval)); err != nil {
				return cid.Undef, fmt.Errorf("unmarshaling CreateMinerReturn: %w", err)
			}

			expma := MinerAddress(uint64(i))
			if ma.IDAddress != expma {
				return cid.Undef, fmt.Errorf("miner assigned wrong address: %s != %s", ma.IDAddress, expma)
			}
			minerInfos[i].maddr = ma.IDAddress

			nh, err := genesisVM.Flush(ctx)
			if err != nil {
				return cid.Undef, fmt.Errorf("flushing vm: %w", err)
			}

			nst, err := tree.LoadState(ctx, cst, nh)
			if err != nil {
				return cid.Undef, fmt.Errorf("loading new state tree: %w", err)
			}

			mact, find, err := nst.GetActor(ctx, minerInfos[i].maddr)
			if err != nil {
				return cid.Undef, fmt.Errorf("getting newly created miner actor: %w", err)
			}

			if !find {
				return cid.Undef, errors.New("actor not found")
			}

			mst, err := miner.Load(adt.WrapStore(ctx, cst), mact)
			if err != nil {
				return cid.Undef, fmt.Errorf("getting newly created miner state: %w", err)
			}

			pps, err := mst.GetProvingPeriodStart()
			if err != nil {
				return cid.Undef, fmt.Errorf("getting newly created miner proving period start: %w", err)
			}

			minerInfos[i].presealExp = (maxPeriods-1)*miner0.WPoStProvingPeriod + pps - 1
		}

		// Add market funds

		if m.MarketBalance.GreaterThan(big.Zero()) {
			params := mustEnc(&minerInfos[i].maddr)
			_, err := doExecValue(ctx, genesisVM, market.Address, m.Worker, m.MarketBalance, market.Methods.AddBalance, params)
			if err != nil {
				return cid.Undef, fmt.Errorf("failed to create genesis miner (add balance): %w", err)
			}
		}

		// Publish preseal deals, and calculate the QAPower

		{
			publish := func(params *types.PublishStorageDealsParams) error {
				fmt.Printf("publishing %d storage deals on miner %s with worker %s\n", len(params.Deals), params.Deals[0].Proposal.Provider, m.Worker)

				ret, err := doExecValue(ctx, genesisVM, market.Address, m.Worker, big.Zero(), builtin0.MethodsMarket.PublishStorageDeals, mustEnc(params))
				if err != nil {
					return fmt.Errorf("failed to create genesis miner (publish deals): %w", err)
				}
				retval, err := market.DecodePublishStorageDealsReturn(ret, nv)
				if err != nil {
					return fmt.Errorf("failed to create genesis miner (decoding published deals): %w", err)
				}
				ids, err := retval.DealIDs()
				if err != nil {
					return fmt.Errorf("failed to create genesis miner (getting published dealIDs): %w", err)
				}

				if len(ids) != len(params.Deals) {
					return fmt.Errorf("failed to create genesis miner (at least one deal was invalid on publication")
				}

				minerInfos[i].dealIDs = append(minerInfos[i].dealIDs, ids...)
				return nil
			}

			params := &types.PublishStorageDealsParams{}
			for _, preseal := range m.Sectors {
				// The miner actor activates preseal sectors with FULL_QA_POWER, so it assigns them
				// maximum quality-adjusted power regardless of deal weight.
				sectorWeight := miner.QAPowerMax(m.SectorSize)

				if presealDeals {
					preseal.Deal.VerifiedDeal = true
					preseal.Deal.EndEpoch = minerInfos[i].presealExp
					sectorWeight = builtin.QAPowerForWeight(m.SectorSize, minerInfos[i].presealExp, types.DealWeight(&preseal.Deal))
					p := types.ClientDealProposal{
						Proposal:        preseal.Deal,
						ClientSignature: crypto.Signature{Type: crypto.SigTypeBLS},
					}

					if av >= actorstypes.Version8 {
						buf, err := cborutil.Dump(&preseal.Deal)
						if err != nil {
							return cid.Undef, fmt.Errorf("failed to marshal proposal: %w", err)
						}
						var sig *crypto.Signature
						err = preseal.DealClientKey.UsePrivateKey(func(privateKey []byte) error {
							var err error
							sig, err = crypto2.Sign(buf, privateKey, preseal.DealClientKey.SigType)
							return err
						})
						if err != nil {
							return cid.Undef, fmt.Errorf("failed to sign proposal: %w", err)
						}

						p.ClientSignature = *sig
					}

					params.Deals = append(params.Deals, p)

					if len(params.Deals) == cbg.MaxLength {
						if err := publish(params); err != nil {
							return cid.Undef, err
						}

						params = &types.PublishStorageDealsParams{}
					}
				}

				rawPow = big.Add(rawPow, big.NewInt(int64(m.SectorSize)))
				minerInfos[i].sectorWeight = append(minerInfos[i].sectorWeight, sectorWeight)
				qaPow = big.Add(qaPow, sectorWeight)
			}

			if len(params.Deals) > 0 {
				if err := publish(params); err != nil {
					return cid.Undef, err
				}
			}
		}
	}

	{
		nh, err := genesisVM.Flush(ctx)
		if err != nil {
			return cid.Undef, fmt.Errorf("flushing vm: %w", err)
		}

		nst, err := tree.LoadState(ctx, cst, nh)
		if err != nil {
			return cid.Undef, fmt.Errorf("loading new state tree: %w", err)
		}

		pact, find, err := nst.GetActor(ctx, power.Address)
		if err != nil {
			return cid.Undef, fmt.Errorf("getting power actor: %w", err)
		}

		if !find {
			return cid.Undef, errors.New("power actor not exist")
		}

		pst, err := power.Load(adt.WrapStore(ctx, cst), pact)
		if err != nil {
			return cid.Undef, fmt.Errorf("getting power state: %w", err)
		}

		if err = pst.SetTotalQualityAdjPower(qaPow); err != nil {
			return cid.Undef, fmt.Errorf("setting TotalQualityAdjPower in power state: %w", err)
		}

		if err = pst.SetTotalRawBytePower(rawPow); err != nil {
			return cid.Undef, fmt.Errorf("setting TotalRawBytePower in power state: %w", err)
		}

		if err = pst.SetThisEpochQualityAdjPower(qaPow); err != nil {
			return cid.Undef, fmt.Errorf("setting ThisEpochQualityAdjPower in power state: %w", err)
		}

		if err = pst.SetThisEpochRawBytePower(rawPow); err != nil {
			return cid.Undef, fmt.Errorf("setting ThisEpochRawBytePower in power state: %w", err)
		}

		pcid, err := cst.Put(ctx, pst.GetState())
		if err != nil {
			return cid.Undef, fmt.Errorf("putting power state: %w", err)
		}

		pact.Head = pcid

		if err = nst.SetActor(ctx, power.Address, pact); err != nil {
			return cid.Undef, fmt.Errorf("setting power state: %w", err)
		}

		ver, err := actorstypes.VersionForNetwork(nv)
		if err != nil {
			return cid.Undef, fmt.Errorf("get actor version: %w", err)
		}

		rewact, err := SetupRewardActor(ctx, cs.Blockstore(), big.Zero(), ver)
		if err != nil {
			return cid.Undef, fmt.Errorf("setup reward actor: %w", err)
		}

		if err = nst.SetActor(ctx, reward.Address, rewact); err != nil {
			return cid.Undef, fmt.Errorf("set reward actor: %w", err)
		}

		nh, err = nst.Flush(ctx)
		if err != nil {
			return cid.Undef, fmt.Errorf("flushing state tree: %w", err)
		}

		genesisVM, err = newVM(nh)
		if err != nil {
			return cid.Undef, fmt.Errorf("creating new vm: %w", err)
		}
	}

	for i, m := range miners {
		// Commit sectors
		{
			for pi, preseal := range m.Sectors {
				var dealIDs []abi.DealID
				if presealDeals {
					dealIDs = []abi.DealID{minerInfos[i].dealIDs[pi]}
				}

				var paramEnc []byte
				var preCommitMethodNum abi.MethodNum
				if nv >= network.Version22 {
					paramEnc = mustEnc(&miner.PreCommitSectorBatchParams2{
						Sectors: []miner.SectorPreCommitInfo{
							{
								SealProof:     preseal.ProofType,
								SectorNumber:  preseal.SectorID,
								SealedCID:     preseal.CommR,
								SealRandEpoch: -1,
								DealIDs:       dealIDs,
								Expiration:    minerInfos[i].presealExp, // TODO: Allow setting externally!
								UnsealedCid:   &preseal.CommD,
							},
						},
					})
					preCommitMethodNum = builtintypes.MethodsMiner.PreCommitSectorBatch2
				} else {
					paramEnc = mustEnc(&minertypes.SectorPreCommitInfo{
						SealProof:     preseal.ProofType,
						SectorNumber:  preseal.SectorID,
						SealedCID:     preseal.CommR,
						SealRandEpoch: -1,
						DealIDs:       dealIDs,
						Expiration:    minerInfos[i].presealExp, // TODO: Allow setting externally!
					})
					preCommitMethodNum = builtintypes.MethodsMiner.PreCommitSector
				}

				sectorWeight := minerInfos[i].sectorWeight[pi]

				// we've added fake power for this sector above, remove it now

				nh, err := genesisVM.Flush(ctx)
				if err != nil {
					return cid.Undef, fmt.Errorf("flushing vm: %w", err)
				}

				nst, err := tree.LoadState(ctx, cst, nh)
				if err != nil {
					return cid.Undef, fmt.Errorf("loading new state tree: %w", err)
				}

				pact, find, err := nst.GetActor(ctx, power.Address)
				if err != nil {
					return cid.Undef, fmt.Errorf("getting power actor: %w", err)
				}

				if !find {
					return cid.Undef, errors.New("power actor not exist")
				}

				pst, err := power.Load(adt.WrapStore(ctx, cst), pact)
				if err != nil {
					return cid.Undef, fmt.Errorf("getting power state: %w", err)
				}

				pc, err := pst.TotalPower()
				if err != nil {
					return cid.Undef, fmt.Errorf("getting total power: %w", err)
				}

				if err = pst.SetTotalRawBytePower(types.BigSub(pc.RawBytePower, types.NewInt(uint64(m.SectorSize)))); err != nil {
					return cid.Undef, fmt.Errorf("setting TotalRawBytePower in power state: %w", err)
				}

				if err = pst.SetTotalQualityAdjPower(types.BigSub(pc.QualityAdjPower, sectorWeight)); err != nil {
					return cid.Undef, fmt.Errorf("setting TotalQualityAdjPower in power state: %w", err)
				}

				pcid, err := cst.Put(ctx, pst.GetState())
				if err != nil {
					return cid.Undef, fmt.Errorf("putting power state: %w", err)
				}

				pact.Head = pcid

				if err = nst.SetActor(ctx, power.Address, pact); err != nil {
					return cid.Undef, fmt.Errorf("setting power state: %w", err)
				}

				nh, err = nst.Flush(ctx)
				if err != nil {
					return cid.Undef, fmt.Errorf("flushing state tree: %w", err)
				}

				genesisVM, err = newVM(nh)
				if err != nil {
					return cid.Undef, fmt.Errorf("creating new vm: %w", err)
				}
				baselinePower, rewardSmoothed, err := currentEpochBlockReward(ctx, genesisVM, minerInfos[i].maddr, av)
				if err != nil {
					return cid.Undef, fmt.Errorf("getting current epoch reward: %w", err)
				}

				tpow, err := currentTotalPower(ctx, nv, genesisVM, minerInfos[i].maddr)
				if err != nil {
					return cid.Undef, fmt.Errorf("getting current total power: %w", err)
				}

				pcd := miner9.PreCommitDepositForPower(smoothing9.FilterEstimate(rewardSmoothed),
					smoothing9.FilterEstimate(tpow), types.QAPowerMax(m.SectorSize))

				pledge := miner9.InitialPledgeForPower(
					sectorWeight,
					baselinePower,
					smoothing9.FilterEstimate(rewardSmoothed),
					smoothing9.FilterEstimate(tpow),
					big.Zero(),
				)

				pledge = big.Add(pcd, pledge)

				fmt.Println(types.FIL(pledge))
				_, err = doExecValue(ctx, genesisVM, minerInfos[i].maddr, m.Worker, pledge, preCommitMethodNum, paramEnc)
				if err != nil {
					return cid.Undef, fmt.Errorf("failed to confirm presealed sectors: %w", err)
				}

				// Commit one-by-one, otherwise pledge math tends to explode
				var paramBytes []byte
				if av >= actorstypes.Version14 {
					confirmParams := &miner14.InternalSectorSetupForPresealParams{
						Sectors: []abi.SectorNumber{preseal.SectorID},
					}
					paramBytes = mustEnc(confirmParams)
				} else if av >= actorstypes.Version6 {
					// TODO: fixup
					confirmParams := &builtin6.ConfirmSectorProofsParams{
						Sectors: []abi.SectorNumber{preseal.SectorID},
					}

					paramBytes = mustEnc(confirmParams)
				} else {
					confirmParams := &builtin0.ConfirmSectorProofsParams{
						Sectors: []abi.SectorNumber{preseal.SectorID},
					}

					paramBytes = mustEnc(confirmParams)
				}

				var csErr error
				if nv >= network.Version23 {
					_, csErr = doExecValue(ctx, genesisVM, minerInfos[i].maddr, system.Address, big.Zero(), builtintypes.MethodsMiner.InternalSectorSetupForPreseal,
						paramBytes)
				} else {
					_, csErr = doExecValue(ctx, genesisVM, minerInfos[i].maddr, power.Address, big.Zero(), builtintypes.MethodsMiner.InternalSectorSetupForPreseal,
						paramBytes)
				}

				if csErr != nil {
					return cid.Undef, fmt.Errorf("failed to confirm presealed sectors: %w", csErr)
				}

				if av > actorstypes.Version2 {
					// post v2, we need to explicitly Claim this power since ConfirmSectorProofsValid doesn't do it anymore
					claimParams := &power4.UpdateClaimedPowerParams{
						RawByteDelta:         types.NewInt(uint64(m.SectorSize)),
						QualityAdjustedDelta: sectorWeight,
					}

					_, err = doExecValue(ctx, genesisVM, power.Address, minerInfos[i].maddr, big.Zero(), power.Methods.UpdateClaimedPower, mustEnc(claimParams))
					if err != nil {
						return cid.Undef, fmt.Errorf("failed to confirm presealed sectors: %w", err)
					}

					nh, err := genesisVM.Flush(ctx)
					if err != nil {
						return cid.Undef, fmt.Errorf("flushing vm: %w", err)
					}

					nst, err := tree.LoadState(ctx, cst, nh)
					if err != nil {
						return cid.Undef, fmt.Errorf("loading new state tree: %w", err)
					}
					mact, find, err := nst.GetActor(ctx, minerInfos[i].maddr)
					if err != nil {
						return cid.Undef, fmt.Errorf("getting miner actor: %w", err)
					}

					if !find {
						return cid.Undef, errors.New("actor not found")
					}

					mst, err := miner.Load(adt.WrapStore(ctx, cst), mact)
					if err != nil {
						return cid.Undef, fmt.Errorf("getting miner state: %w", err)
					}

					if err = mst.EraseAllUnproven(); err != nil {
						return cid.Undef, fmt.Errorf("failed to erase unproven sectors: %w", err)
					}

					mcid, err := cst.Put(ctx, mst.GetState())
					if err != nil {
						return cid.Undef, fmt.Errorf("putting miner state: %w", err)
					}

					mact.Head = mcid

					if err = nst.SetActor(ctx, minerInfos[i].maddr, mact); err != nil {
						return cid.Undef, fmt.Errorf("setting miner state: %w", err)
					}

					nh, err = nst.Flush(ctx)
					if err != nil {
						return cid.Undef, fmt.Errorf("flushing state tree: %w", err)
					}

					genesisVM, err = newVM(nh)
					if err != nil {
						return cid.Undef, fmt.Errorf("creating new vm: %w", err)
					}
				}
			}
		}
	}

	// Sanity-check total network power
	nh, err := genesisVM.Flush(ctx)
	if err != nil {
		return cid.Undef, fmt.Errorf("flushing vm: %w", err)
	}

	nst, err := tree.LoadState(ctx, cst, nh)
	if err != nil {
		return cid.Undef, fmt.Errorf("loading new state tree: %w", err)
	}

	pact, find, err := nst.GetActor(ctx, power.Address)
	if err != nil {
		return cid.Undef, fmt.Errorf("getting power actor: %w", err)
	}
	if !find {
		return cid.Undef, errors.New("actor not found")
	}

	pst, err := power.Load(adt.WrapStore(ctx, cst), pact)
	if err != nil {
		return cid.Undef, fmt.Errorf("getting power state: %w", err)
	}

	// Compare against committed power: total power only counts claims at or above the consensus minimum
	// miner power, which a genesis miner holding a few presealed sectors is below.
	pc, err := pst.TotalCommitted()
	if err != nil {
		return cid.Undef, fmt.Errorf("getting total committed power: %w", err)
	}

	if !pc.RawBytePower.Equals(rawPow) {
		return cid.Undef, fmt.Errorf("TotalBytesCommitted (%s) doesn't match previously calculated rawPow (%s)", pc.RawBytePower, rawPow)
	}

	if !pc.QualityAdjPower.Equals(qaPow) {
		return cid.Undef, fmt.Errorf("TotalQABytesCommitted (%s) doesn't match previously calculated qaPow (%s)", pc.QualityAdjPower, qaPow)
	}

	// TODO: Should we re-ConstructState for the reward actor using rawPow as currRealizedPower here?

	c, err := genesisVM.Flush(ctx)
	if err != nil {
		return cid.Undef, fmt.Errorf("flushing vm: %w", err)
	}
	return c, nil
}

// TODO: copied from actors test harness, deduplicate or remove from here
type fakeRand struct{}

func (fr *fakeRand) GetBeaconEntry(ctx context.Context, randEpoch abi.ChainEpoch) (*types.BeaconEntry, error) {
	r, _ := fr.GetChainRandomness(ctx, randEpoch)
	return &types.BeaconEntry{Round: 10, Data: r[:]}, nil
}

func (fr *fakeRand) GetBeaconRandomness(ctx context.Context, randEpoch abi.ChainEpoch) ([32]byte, error) {
	out := make([]byte, 32)
	_, _ = rand.New(rand.NewSource(int64(randEpoch * 1000))).Read(out) //nolint
	return *(*[32]byte)(out), nil
}

func (fr *fakeRand) GetChainRandomness(ctx context.Context, randEpoch abi.ChainEpoch) ([32]byte, error) {
	out := make([]byte, 32)
	_, _ = rand.New(rand.NewSource(int64(randEpoch * 1000))).Read(out) //nolint
	return *(*[32]byte)(out), nil
}

func currentTotalPower(ctx context.Context, nv network.Version, vmi vm.Interface, maddr address.Address) (smoothing15.FilterEstimate, error) {
	pwret, err := doExecValue(ctx, vmi, power.Address, maddr, big.Zero(), builtin0.MethodsPower.CurrentTotalPower, nil)
	if err != nil {
		return smoothing15.FilterEstimate{}, err
	}
	if nv >= network.Version30 {
		var pwr power20.CurrentTotalPowerReturn
		if err := pwr.UnmarshalCBOR(bytes.NewReader(pwret)); err != nil {
			return smoothing15.FilterEstimate{}, err
		}
		return smoothing15.FilterEstimate(pwr.QualityAdjPowerSmoothed), nil
	}
	if nv >= network.Version24 {
		var pwr power15.CurrentTotalPowerReturn
		if err := pwr.UnmarshalCBOR(bytes.NewReader(pwret)); err != nil {
			return smoothing15.FilterEstimate{}, err
		}
		return pwr.QualityAdjPowerSmoothed, nil
	}
	var pwr power0.CurrentTotalPowerReturn
	if err := pwr.UnmarshalCBOR(bytes.NewReader(pwret)); err != nil {
		return smoothing15.FilterEstimate{}, err
	}
	return smoothing15.FilterEstimate(*pwr.QualityAdjPowerSmoothed), nil
}

func currentEpochBlockReward(ctx context.Context, vm vm.Interface, maddr address.Address, av actorstypes.Version) (abi.StoragePower, builtin.FilterEstimate, error) {
	rwret, err := doExecValue(ctx, vm, reward.Address, maddr, big.Zero(), reward.Methods.ThisEpochReward, nil)
	if err != nil {
		return big.Zero(), builtin.FilterEstimate{}, err
	}

	// TODO: This hack should move to reward actor wrapper
	switch av {
	case actorstypes.Version0:
		var epochReward reward0.ThisEpochRewardReturn

		if err := epochReward.UnmarshalCBOR(bytes.NewReader(rwret)); err != nil {
			return big.Zero(), builtin.FilterEstimate{}, err
		}

		return epochReward.ThisEpochBaselinePower, builtin.FilterEstimate(*epochReward.ThisEpochRewardSmoothed), nil
	case actorstypes.Version2:
		var epochReward reward2.ThisEpochRewardReturn

		if err := epochReward.UnmarshalCBOR(bytes.NewReader(rwret)); err != nil {
			return big.Zero(), builtin.FilterEstimate{}, err
		}

		return epochReward.ThisEpochBaselinePower, builtin.FilterEstimate(epochReward.ThisEpochRewardSmoothed), nil
	}

	if av >= actorstypes.Version20 {
		var epochReward reward20.ThisEpochRewardReturn
		if err := epochReward.UnmarshalCBOR(bytes.NewReader(rwret)); err != nil {
			return big.Zero(), builtin.FilterEstimate{}, err
		}
		return epochReward.ThisEpochBaselinePower, builtin.FilterEstimate(epochReward.ThisEpochRewardSmoothed), nil
	}

	var epochReward reward4.ThisEpochRewardReturn

	if err := epochReward.UnmarshalCBOR(bytes.NewReader(rwret)); err != nil {
		return big.Zero(), builtin.FilterEstimate{}, err
	}

	return epochReward.ThisEpochBaselinePower, builtin.FilterEstimate(epochReward.ThisEpochRewardSmoothed), nil
}
