package v90

import (
	"context"

	sdkmath "cosmossdk.io/math"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/module"
	upgradetypes "github.com/cosmos/cosmos-sdk/x/upgrade/types"

	"github.com/kiichain/kiichain/v7/app/keepers"
)

// KeyRotationFeeAmount is the fee, in the bond denom, charged to rotate a
// validator consensus key (x/staking, Cosmos SDK v0.55). The staking v6
// migration sets 1,000,000 of the bond denom, which is 1e-12 KII with 18
// decimals; this scales the SDK's 6-decimal default to 1 KII.
var KeyRotationFeeAmount = sdkmath.NewIntWithDecimal(1, 18)

// CreateUpgradeHandler creates the upgrade handler for the v9.0.0 upgrade.
// This upgrade runs the module migrations shipped with the cosmos/evm v0.8.1,
// cosmos-sdk v0.55, CometBFT v0.40, ibc-go v11.3, and wasmd v0.80 dependency
// bumps (from cosmos-sdk v0.53: auth 5 to 7, staking 5 to 6, feegrant 2 to 3),
// plus the KiiChain rewards 1 to 2 and rate-limiting 1 to 2 migrations.
func CreateUpgradeHandler(
	mm *module.Manager,
	configurator module.Configurator,
	keepers *keepers.AppKeepers,
) upgradetypes.UpgradeHandler {
	return func(c context.Context, _ upgradetypes.Plan, vm module.VersionMap) (module.VersionMap, error) {
		ctx := sdk.UnwrapSDKContext(c)

		ctx.Logger().Info("Starting module migrations for v9.0.0...")

		vm, err := mm.RunMigrations(ctx, configurator, vm)
		if err != nil {
			return vm, err
		}

		// Replace the key rotation fee added by the staking v6 migration
		stakingParams, err := keepers.StakingKeeper.GetParams(ctx)
		if err != nil {
			return vm, err
		}
		stakingParams.KeyRotationFee = sdk.NewCoin(stakingParams.BondDenom, KeyRotationFeeAmount)
		if err := keepers.StakingKeeper.SetParams(ctx, stakingParams); err != nil {
			return vm, err
		}

		ctx.Logger().Info("Upgrade v9.0.0 complete")
		return vm, nil
	}
}
