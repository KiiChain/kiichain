package v804

import (
	"context"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/module"
	upgradetypes "github.com/cosmos/cosmos-sdk/x/upgrade/types"

	"github.com/kiichain/kiichain/v7/app/keepers"
)

// CreateUpgradeHandler creates the handler for the v8.0.4 upgrade, which disables
// the ICS20 precompile and then runs the module migrations.
func CreateUpgradeHandler(
	mm *module.Manager,
	configurator module.Configurator,
	keepers *keepers.AppKeepers,
) upgradetypes.UpgradeHandler {
	return func(c context.Context, _ upgradetypes.Plan, vm module.VersionMap) (module.VersionMap, error) {
		ctx := sdk.UnwrapSDKContext(c)

		ctx.Logger().Info("Starting v8.0.4 upgrade: disabling ICS20 precompile...")

		if err := DisableICS20Precompile(ctx, keepers); err != nil {
			return vm, err
		}

		vm, err := mm.RunMigrations(ctx, configurator, vm)
		if err != nil {
			return vm, err
		}

		ctx.Logger().Info("Upgrade v8.0.4 complete")
		return vm, nil
	}
}

// DisableICS20Precompile removes the ICS20 precompile from the x/vm active static
// precompiles. It does nothing if the precompile is already inactive.
func DisableICS20Precompile(ctx sdk.Context, keepers *keepers.AppKeepers) error {
	evmParams := keepers.EVMKeeper.GetParams(ctx)

	active := make([]string, 0, len(evmParams.ActiveStaticPrecompiles))
	for _, precompile := range evmParams.ActiveStaticPrecompiles {
		if precompile != ICS20PrecompileAddress {
			active = append(active, precompile)
		}
	}

	if len(active) == len(evmParams.ActiveStaticPrecompiles) {
		ctx.Logger().Info("ICS20 precompile already inactive", "address", ICS20PrecompileAddress)
		return nil
	}

	evmParams.ActiveStaticPrecompiles = active
	if err := keepers.EVMKeeper.SetParams(ctx, evmParams); err != nil {
		return err
	}

	ctx.Logger().Info("ICS20 precompile disabled", "address", ICS20PrecompileAddress)
	return nil
}
