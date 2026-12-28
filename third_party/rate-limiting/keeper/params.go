package keeper

import (
	"github.com/cosmos/ibc-apps/modules/rate-limiting/v10/types"

	sdk "github.com/cosmos/cosmos-sdk/types"
)

// GetParams get all parameters as types.Params
func (k Keeper) GetParams(ctx sdk.Context) types.Params {
	return types.NewParams()
}

// SetParams is a no-op: Params has no fields, and the x/params subspace that
// stored it was removed in Cosmos SDK v0.55.
func (k Keeper) SetParams(_ sdk.Context, _ types.Params) {}
