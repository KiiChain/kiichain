package kiichain_test

import (
	"os"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/cosmos/cosmos-sdk/baseapp"
	simtestutil "github.com/cosmos/cosmos-sdk/testutil/sims"
	sdk "github.com/cosmos/cosmos-sdk/types"
	simulation2 "github.com/cosmos/cosmos-sdk/types/simulation"
	"github.com/cosmos/cosmos-sdk/x/simulation"
	simcli "github.com/cosmos/cosmos-sdk/x/simulation/client/cli"
	upgradetypes "github.com/cosmos/cosmos-sdk/x/upgrade/types"

	kiichain "github.com/kiichain/kiichain/v7/app"
	kiihelpers "github.com/kiichain/kiichain/v7/app/helpers"
	"github.com/kiichain/kiichain/v7/app/sim"
	v740 "github.com/kiichain/kiichain/v7/app/upgrades/v7_4"
	v804 "github.com/kiichain/kiichain/v7/app/upgrades/v8_0_4"
)

func BenchmarkFullAppSimulation(b *testing.B) {
	b.ReportAllocs()

	config := simcli.NewConfigFromFlags()
	config.ChainID = AppChainID

	db, dir, logger, skip, err := simtestutil.SetupSimulation(config, "goleveldb-app-sim", "Simulation", simcli.FlagVerboseValue, simcli.FlagEnabledValue) //nolint:staticcheck
	if err != nil {
		b.Fatalf("simulation setup failed: %s", err.Error())
	}

	if skip {
		b.Skip("skipping benchmark application simulation")
	}

	defer func() {
		require.NoError(b, db.Close())
		require.NoError(b, os.RemoveAll(dir))
	}()

	appOptions := make(simtestutil.AppOptionsMap, 0)

	app := kiichain.NewKiichainApp(
		logger,
		db,
		true,
		map[int64]bool{},
		kiichain.DefaultNodeHome,
		appOptions,
		emptyWasmOption,
		interBlockCacheOpt(),
		baseapp.SetChainID(AppChainID),
	)

	defaultGenesisState := app.ModuleBasics.DefaultGenesis(app.AppCodec())

	// Run randomized simulation:w
	_, simParams, simErr := simulation.SimulateFromSeed(
		b,
		os.Stdout,
		app.BaseApp,
		sim.AppStateFn(app.AppCodec(), app.SimulationManager(), defaultGenesisState),
		simulation2.RandomAccounts, // Replace with own random account function if using keys other than secp256k1
		sim.SimulationOperations(app, app.AppCodec(), config),
		app.ModuleAccountAddrs(),
		config,
		app.AppCodec(),
	)

	// export state and simParams before the simulation error is checked
	if err = sim.CheckExportSimulation(app, config, simParams); err != nil {
		b.Fatal(err)
	}

	if simErr != nil {
		b.Fatal(simErr)
	}

	if config.Commit {
		sim.PrintStats(db)
	}
}

// expectedV804Plan mirrors what app.PreBlocker schedules at v804.UpgradeHeight.
func expectedV804Plan() upgradetypes.Plan {
	return upgradetypes.Plan{
		Name:   v804.UpgradeName,
		Height: v804.UpgradeHeight,
		Info:   "disable ICS20 precompile",
	}
}

// requireV804Height skips height-gated tests until UpgradeHeight is set.
func requireV804Height(t *testing.T) {
	t.Helper()
	if v804.UpgradeHeight == 0 {
		t.Skip("v804.UpgradeHeight is not set yet")
	}
}

// ics20Active reports whether the ICS20 precompile is active.
func ics20Active(app *kiichain.KiichainApp, ctx sdk.Context) bool {
	return slices.Contains(app.EVMKeeper.GetParams(ctx).ActiveStaticPrecompiles, v804.ICS20PrecompileAddress)
}

// enableICS20 makes sure the ICS20 precompile is active, as on mainnet.
func enableICS20(t *testing.T, app *kiichain.KiichainApp, ctx sdk.Context) {
	t.Helper()
	params := app.EVMKeeper.GetParams(ctx)
	if !slices.Contains(params.ActiveStaticPrecompiles, v804.ICS20PrecompileAddress) {
		params.ActiveStaticPrecompiles = append(params.ActiveStaticPrecompiles, v804.ICS20PrecompileAddress)
	}
	require.NoError(t, app.EVMKeeper.SetParams(ctx, params))
	require.True(t, ics20Active(app, ctx))
}

// setupMainnetAt returns a mainnet app that already applied the v7.4.0
// emergency recovery (PreBlocker refuses to run past that height without it),
// positioned at the given height with the ICS20 precompile active.
func setupMainnetAt(t *testing.T, height int64) (*kiichain.KiichainApp, sdk.Context) {
	t.Helper()
	app, ctx := kiihelpers.SetupWithContext(t)
	ctx = withHeight(ctx.WithChainID(v740.MainnetChainID), v740.UpgradeHeight)
	fundAnAttacker(t, app, ctx)
	_, err := app.PreBlocker(ctx, nil)
	require.NoError(t, err)

	ctx = withHeight(ctx, height)
	enableICS20(t, app, ctx)
	return app, ctx
}

// TestPreBlockerV804_ZeroHeightNeverSchedules verifies that while
// UpgradeHeight is unset (0) the binary never schedules the upgrade on mainnet.
func TestPreBlockerV804_ZeroHeightNeverSchedules(t *testing.T) {
	if v804.UpgradeHeight != 0 {
		t.Skip("v804.UpgradeHeight is set")
	}
	for _, height := range []int64{0, 1, v740.UpgradeHeight - 1} {
		app, ctx := kiihelpers.SetupWithContext(t)
		ctx = withHeight(ctx.WithChainID(v804.MainnetChainID), height)
		enableICS20(t, app, ctx)

		_, err := app.PreBlocker(ctx, nil)
		require.NoError(t, err)

		_, err = app.UpgradeKeeper.GetUpgradePlan(ctx)
		require.ErrorIs(t, err, upgradetypes.ErrNoUpgradePlanFound, "height %d", height)
		require.True(t, ics20Active(app, ctx), "height %d", height)
	}
}

// TestPreBlockerV804_GovernancePlanApplies covers other networks (testnet,
// plata): a regular plan named v8.0.4 applies the same handler.
func TestPreBlockerV804_GovernancePlanApplies(t *testing.T) {
	app, ctx := kiihelpers.SetupWithContext(t) // default test chain-id, not mainnet
	enableICS20(t, app, ctx)

	height := ctx.BlockHeight() + 1
	require.NoError(t, app.UpgradeKeeper.ScheduleUpgrade(ctx, upgradetypes.Plan{Name: v804.UpgradeName, Height: height}))

	ctx = withHeight(ctx, height)
	_, err := app.PreBlocker(ctx, nil)
	require.NoError(t, err)

	doneHeight, err := app.UpgradeKeeper.GetDoneHeight(ctx, v804.UpgradeName)
	require.NoError(t, err)
	require.Equal(t, height, doneHeight)
	require.False(t, ics20Active(app, ctx))
}

// TestPreBlockerV804_DisablesICS20AtHeight verifies the happy path: at the
// upgrade height on mainnet the Plan is scheduled and applied in the same
// block, and the ICS20 precompile is removed.
func TestPreBlockerV804_DisablesICS20AtHeight(t *testing.T) {
	requireV804Height(t)
	app, ctx := setupMainnetAt(t, v804.UpgradeHeight)
	before := app.EVMKeeper.GetParams(ctx).ActiveStaticPrecompiles

	_, err := app.PreBlocker(ctx, nil)
	require.NoError(t, err)

	_, err = app.UpgradeKeeper.GetUpgradePlan(ctx)
	require.ErrorIs(t, err, upgradetypes.ErrNoUpgradePlanFound, "plan should be cleared once applied")

	doneHeight, err := app.UpgradeKeeper.GetDoneHeight(ctx, v804.UpgradeName)
	require.NoError(t, err)
	require.Equal(t, v804.UpgradeHeight, doneHeight)

	require.False(t, ics20Active(app, ctx))
	require.Len(t, app.EVMKeeper.GetParams(ctx).ActiveStaticPrecompiles, len(before)-1)
}

// TestPreBlockerV804_StaysDisabledAfterHeight verifies later blocks neither
// reschedule the upgrade nor re-enable the precompile.
func TestPreBlockerV804_StaysDisabledAfterHeight(t *testing.T) {
	requireV804Height(t)
	app, ctx := setupMainnetAt(t, v804.UpgradeHeight)
	_, err := app.PreBlocker(ctx, nil)
	require.NoError(t, err)

	for _, offset := range []int64{1, farFutureOffset} {
		ctx = withHeight(ctx, v804.UpgradeHeight+offset)
		_, err := app.PreBlocker(ctx, nil)
		require.NoError(t, err)

		_, err = app.UpgradeKeeper.GetUpgradePlan(ctx)
		require.ErrorIs(t, err, upgradetypes.ErrNoUpgradePlanFound)
		require.False(t, ics20Active(app, ctx))
	}
}

// TestPreBlockerV804_NoOpBeforeHeight verifies nothing happens one block early.
func TestPreBlockerV804_NoOpBeforeHeight(t *testing.T) {
	requireV804Height(t)
	app, ctx := setupMainnetAt(t, v804.UpgradeHeight-1)

	_, err := app.PreBlocker(ctx, nil)
	require.NoError(t, err)

	_, err = app.UpgradeKeeper.GetUpgradePlan(ctx)
	require.ErrorIs(t, err, upgradetypes.ErrNoUpgradePlanFound)
	require.True(t, ics20Active(app, ctx))
}

// TestPreBlockerV804_NoOpWhenChainIDDoesNotMatch verifies the mainnet-only gate.
func TestPreBlockerV804_NoOpWhenChainIDDoesNotMatch(t *testing.T) {
	requireV804Height(t)
	app, ctx := kiihelpers.SetupWithContext(t) // default test chain-id, not mainnet
	ctx = withHeight(ctx, v804.UpgradeHeight)
	enableICS20(t, app, ctx)

	_, err := app.PreBlocker(ctx, nil)
	require.NoError(t, err)

	_, err = app.UpgradeKeeper.GetUpgradePlan(ctx)
	require.ErrorIs(t, err, upgradetypes.ErrNoUpgradePlanFound)
	require.True(t, ics20Active(app, ctx))
}

// TestPreBlockerV804_NoPanicWhenExistingPlanMatchesExactly verifies an already
// scheduled identical plan is applied without rescheduling.
func TestPreBlockerV804_NoPanicWhenExistingPlanMatchesExactly(t *testing.T) {
	requireV804Height(t)
	app, ctx := setupMainnetAt(t, v804.UpgradeHeight)
	require.NoError(t, app.UpgradeKeeper.ScheduleUpgrade(ctx, expectedV804Plan()))

	require.NotPanics(t, func() {
		_, err := app.PreBlocker(ctx, nil)
		require.NoError(t, err)
	})
	require.False(t, ics20Active(app, ctx))
}

// TestPreBlockerV804_PanicsWhenExistingPlanDoesNotMatch verifies a different
// active plan at the upgrade height is not silently replaced.
func TestPreBlockerV804_PanicsWhenExistingPlanDoesNotMatch(t *testing.T) {
	requireV804Height(t)
	app, ctx := setupMainnetAt(t, v804.UpgradeHeight-10)
	require.NoError(t, app.UpgradeKeeper.ScheduleUpgrade(ctx, upgradetypes.Plan{Name: "other", Height: v804.UpgradeHeight + 100}))

	ctx = withHeight(ctx, v804.UpgradeHeight)
	require.Panics(t, func() { _, _ = app.PreBlocker(ctx, nil) })
}
