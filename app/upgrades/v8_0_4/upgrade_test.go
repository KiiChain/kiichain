package v804_test

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	sdk "github.com/cosmos/cosmos-sdk/types"
	upgradetypes "github.com/cosmos/cosmos-sdk/x/upgrade/types"

	kiichain "github.com/kiichain/kiichain/v7/app"
	kiihelpers "github.com/kiichain/kiichain/v7/app/helpers"
	v804 "github.com/kiichain/kiichain/v7/app/upgrades/v8_0_4"
)

// mainnetPrecompiles mirrors the x/vm active_static_precompiles on mainnet
// (kiichain_1783-1) before the upgrade.
var mainnetPrecompiles = []string{
	"0x0000000000000000000000000000000000000100",
	"0x0000000000000000000000000000000000000400",
	"0x0000000000000000000000000000000000000800",
	"0x0000000000000000000000000000000000000801",
	"0x0000000000000000000000000000000000000802",
	"0x0000000000000000000000000000000000000803",
	"0x0000000000000000000000000000000000000804",
	"0x0000000000000000000000000000000000000805",
	"0x0000000000000000000000000000000000000806",
	"0x0000000000000000000000000000000000001003",
}

// withoutICS20 returns the mainnet precompiles minus the ICS20 one, in order.
func withoutICS20() []string {
	return slices.DeleteFunc(slices.Clone(mainnetPrecompiles), func(addr string) bool {
		return addr == v804.ICS20PrecompileAddress
	})
}

// setActivePrecompiles overwrites the x/vm active static precompiles.
func setActivePrecompiles(t *testing.T, app *kiichain.KiichainApp, ctx sdk.Context, precompiles []string) {
	t.Helper()
	params := app.EVMKeeper.GetParams(ctx)
	params.ActiveStaticPrecompiles = slices.Clone(precompiles)
	require.NoError(t, app.EVMKeeper.SetParams(ctx, params))
}

// runHandler runs the v8.0.4 upgrade handler directly.
func runHandler(t *testing.T, app *kiichain.KiichainApp, ctx sdk.Context) {
	t.Helper()
	mm := app.GetModuleManager()
	handler := v804.CreateUpgradeHandler(mm, app.GetConfigurator(), &app.AppKeepers)
	vm, err := handler(ctx, upgradetypes.Plan{Name: v804.UpgradeName}, mm.GetVersionMap())
	require.NoError(t, err)
	require.NotNil(t, vm)
}

// TestCreateUpgradeHandler_DisablesOnlyICS20 verifies the handler removes the
// ICS20 precompile and keeps every other active precompile, in order.
func TestCreateUpgradeHandler_DisablesOnlyICS20(t *testing.T) {
	app, ctx := kiihelpers.SetupWithContext(t)
	setActivePrecompiles(t, app, ctx, mainnetPrecompiles)

	runHandler(t, app, ctx)

	require.Equal(t, withoutICS20(), app.EVMKeeper.GetParams(ctx).ActiveStaticPrecompiles)
}

// TestCreateUpgradeHandler_KeepsOtherEVMParams verifies that only the active
// static precompiles change.
func TestCreateUpgradeHandler_KeepsOtherEVMParams(t *testing.T) {
	app, ctx := kiihelpers.SetupWithContext(t)
	setActivePrecompiles(t, app, ctx, mainnetPrecompiles)
	before := app.EVMKeeper.GetParams(ctx)

	runHandler(t, app, ctx)

	after := app.EVMKeeper.GetParams(ctx)
	after.ActiveStaticPrecompiles = before.ActiveStaticPrecompiles
	require.Equal(t, before, after)
}

// TestCreateUpgradeHandler_NoOpWhenAlreadyInactive verifies the handler
// succeeds and changes nothing when the ICS20 precompile is already disabled.
func TestCreateUpgradeHandler_NoOpWhenAlreadyInactive(t *testing.T) {
	app, ctx := kiihelpers.SetupWithContext(t)
	setActivePrecompiles(t, app, ctx, withoutICS20())

	runHandler(t, app, ctx)

	require.Equal(t, withoutICS20(), app.EVMKeeper.GetParams(ctx).ActiveStaticPrecompiles)
}

// TestDisableICS20Precompile_Idempotent verifies a second call is a no-op.
func TestDisableICS20Precompile_Idempotent(t *testing.T) {
	app, ctx := kiihelpers.SetupWithContext(t)
	setActivePrecompiles(t, app, ctx, mainnetPrecompiles)

	require.NoError(t, v804.DisableICS20Precompile(ctx, &app.AppKeepers))
	require.NoError(t, v804.DisableICS20Precompile(ctx, &app.AppKeepers))

	require.Equal(t, withoutICS20(), app.EVMKeeper.GetParams(ctx).ActiveStaticPrecompiles)
}

// TestDisableICS20Precompile_EmptyList verifies an empty precompile list is
// left empty without error.
func TestDisableICS20Precompile_EmptyList(t *testing.T) {
	app, ctx := kiihelpers.SetupWithContext(t)
	setActivePrecompiles(t, app, ctx, []string{})

	require.NoError(t, v804.DisableICS20Precompile(ctx, &app.AppKeepers))

	require.Empty(t, app.EVMKeeper.GetParams(ctx).ActiveStaticPrecompiles)
}
