package kiichain

import (
	"context"

	"google.golang.org/grpc"

	errorsmod "cosmossdk.io/errors"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/x/auth/vesting"
	vestingtypes "github.com/cosmos/cosmos-sdk/x/auth/vesting/types"

	xerrors "github.com/kiichain/kiichain/v7/x/types/errors"
)

// vestingModule is x/auth/vesting with account creation disabled, since
// vesting accounts are disabled on KiiChain.
type vestingModule struct {
	vesting.AppModule
}

// newVestingModule returns the vesting module with its Msg service disabled.
func newVestingModule(module vesting.AppModule) vestingModule {
	return vestingModule{AppModule: module}
}

// RegisterServices replaces the vesting Msg server with one that rejects all
// messages.
func (vestingModule) RegisterServices(registrar grpc.ServiceRegistrar) error {
	vestingtypes.RegisterMsgServer(registrar, disabledVestingMsgServer{})
	return nil
}

// disabledVestingMsgServer rejects every vesting Msg, all of which create accounts.
type disabledVestingMsgServer struct{}

var _ vestingtypes.MsgServer = disabledVestingMsgServer{}

func (disabledVestingMsgServer) CreateVestingAccount(
	_ context.Context, msg *vestingtypes.MsgCreateVestingAccount,
) (*vestingtypes.MsgCreateVestingAccountResponse, error) {
	return nil, errVestingCreationDisabled(msg)
}

func (disabledVestingMsgServer) CreatePermanentLockedAccount(
	_ context.Context, msg *vestingtypes.MsgCreatePermanentLockedAccount,
) (*vestingtypes.MsgCreatePermanentLockedAccountResponse, error) {
	return nil, errVestingCreationDisabled(msg)
}

func (disabledVestingMsgServer) CreatePeriodicVestingAccount(
	_ context.Context, msg *vestingtypes.MsgCreatePeriodicVestingAccount,
) (*vestingtypes.MsgCreatePeriodicVestingAccountResponse, error) {
	return nil, errVestingCreationDisabled(msg)
}

// errVestingCreationDisabled is the same error as the vesting ante decorator.
func errVestingCreationDisabled(msg sdk.Msg) error {
	return errorsmod.Wrapf(xerrors.ErrUnauthorized, "vesting account creation is disabled: %s", sdk.MsgTypeURL(msg))
}
