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

// vestingModule is the x/auth/vesting module with vesting account creation
// disabled at the Msg service. The Cosmos ante handler already rejects the
// create messages in txs and inside authz.MsgExec, but messages dispatched
// through the Msg router after the ante handler (gov proposals, ICA host txs,
// wasm contract messages, and authz.MsgExec sent by any of those) never reach
// it. Every one of those paths ends in this service, so rejecting here covers
// them all, including dispatchers added later.
type vestingModule struct {
	vesting.AppModule
}

// newVestingModule returns the vesting module with its Msg service disabled.
func newVestingModule(module vesting.AppModule) vestingModule {
	return vestingModule{AppModule: module}
}

// RegisterServices registers a Msg service that rejects every vesting account
// creation message, in place of the vesting module's own Msg server.
func (vestingModule) RegisterServices(registrar grpc.ServiceRegistrar) error {
	vestingtypes.RegisterMsgServer(registrar, disabledVestingMsgServer{})
	return nil
}

// disabledVestingMsgServer implements the vesting Msg service, whose methods
// all create a vesting or permanently locked account, by rejecting each call.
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

// errVestingCreationDisabled matches the error of the ante decorator that
// rejects the same messages in txs.
func errVestingCreationDisabled(msg sdk.Msg) error {
	return errorsmod.Wrapf(xerrors.ErrUnauthorized, "vesting account creation is disabled: %s", sdk.MsgTypeURL(msg))
}
