package kiichain_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"cosmossdk.io/math"

	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	vestingtypes "github.com/cosmos/cosmos-sdk/x/auth/vesting/types"
	"github.com/cosmos/cosmos-sdk/x/authz"
	govtypes "github.com/cosmos/cosmos-sdk/x/gov/types"

	kiihelpers "github.com/kiichain/kiichain/v7/app/helpers"
)

// TestVestingCreationDisabledInMsgRouter checks that the vesting create
// messages fail in the Msg router itself, which gov proposals, ICA host txs,
// wasm contracts and authz.MsgExec dispatch through after the ante handler.
func TestVestingCreationDisabledInMsgRouter(t *testing.T) {
	app, ctx := kiihelpers.SetupWithContext(t)

	// The gov module account, as the sender of a passed proposal would be
	from := authtypes.NewModuleAddress(govtypes.ModuleName)
	to := sdk.AccAddress("vesting_recipient___")
	coins := sdk.NewCoins(sdk.NewCoin("akii", math.NewInt(1000)))
	period := vestingtypes.Period{Length: 100, Amount: coins}

	msgs := []sdk.Msg{
		vestingtypes.NewMsgCreateVestingAccount(from, to, coins, ctx.BlockTime().Unix()+3600, false),
		vestingtypes.NewMsgCreateVestingAccount(from, to, coins, ctx.BlockTime().Unix()+3600, true),
		vestingtypes.NewMsgCreatePermanentLockedAccount(from, to, coins),
		vestingtypes.NewMsgCreatePeriodicVestingAccount(from, to, ctx.BlockTime().Unix(), []vestingtypes.Period{period}),
	}

	for _, msg := range msgs {
		t.Run(sdk.MsgTypeURL(msg), func(t *testing.T) {
			handler := app.MsgServiceRouter().Handler(msg)
			require.NotNil(t, handler)

			_, err := handler(ctx, msg)
			require.ErrorContains(t, err, "vesting account creation is disabled")
			require.Nil(t, app.AccountKeeper.GetAccount(ctx, to))
		})
	}

	t.Run("nested in authz.MsgExec", func(t *testing.T) {
		// Granter and grantee are the same account, so authz dispatches the
		// inner message without a grant, as it would for a gov proposal or a
		// contract that sends MsgExec
		exec := authz.NewMsgExec(from, []sdk.Msg{msgs[0]})
		handler := app.MsgServiceRouter().Handler(&exec)
		require.NotNil(t, handler)

		_, err := handler(ctx, &exec)
		require.ErrorContains(t, err, "vesting account creation is disabled")
		require.Nil(t, app.AccountKeeper.GetAccount(ctx, to))
	})
}
