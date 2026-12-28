// This file is based on the Cosmos EVM package
// The original implementation can be found at: `https://github.com/cosmos/evm/blob/v0.7.5/ante/evm/mono_decorator.go`
// These are the main changes to the original implementation:
// - VerifyIfAccountExists has been moved up, this ensures that the account is created before the transaction is processed
// - After gas consumption, the fees are converted using the fee abstraction module
// - ConsumeFeesAndEmitEvent will now use the fee calculated by the fee abstraction module
// - VerifyAccountBalance will check if the user has enough balance to pay for the transaction value (before was fee + value)
// - The key ContextPaidFeesKey is defined on the context to store the paid fees, this is used to refund the gas under the evm module
//   - EVM module counterpart is defined under `x/vm/keeper/gas.go`
package evm

import (
	"fmt"
	"math"
	"math/big"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/txpool"
	ethtypes "github.com/ethereum/go-ethereum/core/types"

	errorsmod "cosmossdk.io/errors"
	sdkmath "cosmossdk.io/math"

	sdk "github.com/cosmos/cosmos-sdk/types"
	errortypes "github.com/cosmos/cosmos-sdk/types/errors"
	txtypes "github.com/cosmos/cosmos-sdk/types/tx"

	evmante "github.com/cosmos/evm/ante/evm"
	anteinterfaces "github.com/cosmos/evm/ante/interfaces"
	feemarkettypes "github.com/cosmos/evm/x/feemarket/types"
	evmkeeper "github.com/cosmos/evm/x/vm/keeper"
	evmtypes "github.com/cosmos/evm/x/vm/types"

	antetypes "github.com/kiichain/kiichain/v7/ante/types"
)

const AcceptedTxType = 0 |
	1<<ethtypes.LegacyTxType |
	1<<ethtypes.AccessListTxType |
	1<<ethtypes.DynamicFeeTxType |
	1<<ethtypes.SetCodeTxType

// MonoDecorator is a single decorator that handles all the prechecks for
// ethereum transactions.
type MonoDecorator struct {
	accountKeeper        anteinterfaces.AccountKeeper
	feeMarketKeeper      anteinterfaces.FeeMarketKeeper
	evmKeeper            anteinterfaces.EVMKeeper
	feeAbstractionKeeper antetypes.FeeAbstractionKeeper
	maxGasWanted         uint64
	evmParams            *evmtypes.Params
	feemarketParams      *feemarkettypes.Params
}

// NewEVMMonoDecorator creates the 'mono' decorator, that is used to run the ante handle logic
// for EVM transactions on the chain.
//
// This runs all the default checks for EVM transactions enable through Cosmos EVM.
// Any partner chains can use this in their ante handler logic and build additional EVM
// decorators using the returned DecoratorUtils
func NewEVMMonoDecorator(
	accountKeeper anteinterfaces.AccountKeeper,
	feeMarketKeeper anteinterfaces.FeeMarketKeeper,
	evmKeeper anteinterfaces.EVMKeeper,
	feeAbstractionKeeper antetypes.FeeAbstractionKeeper,
	maxGasWanted uint64,
	evmParams *evmtypes.Params,
	feemarketParams *feemarkettypes.Params,
) MonoDecorator {
	return MonoDecorator{
		accountKeeper:        accountKeeper,
		feeMarketKeeper:      feeMarketKeeper,
		evmKeeper:            evmKeeper,
		feeAbstractionKeeper: feeAbstractionKeeper,
		maxGasWanted:         maxGasWanted,
		evmParams:            evmParams,
		feemarketParams:      feemarketParams,
	}
}

// AnteHandle handles the entire decorator chain using a mono decorator.
func (md MonoDecorator) AnteHandle(ctx sdk.Context, tx sdk.Tx, simulate bool, next sdk.AnteHandler) (newCtx sdk.Context, err error) {
	// 0. Basic validation of the transaction
	var txFeeInfo *txtypes.Fee
	if !ctx.IsReCheckTx() {
		// NOTE: txFeeInfo is associated with the Cosmos stack, not the EVM. For
		// this reason, the fee is represented in the original decimals and
		// should be converted later when used.
		txFeeInfo, err = evmante.ValidateTx(tx)
		if err != nil {
			return ctx, err
		}
	}

	evmDenom := evmtypes.GetEVMCoinDenom()

	// 1. setup ctx
	ctx, err = evmante.SetupContextAndResetTransientGas(ctx, tx)
	if err != nil {
		return ctx, err
	}

	// 2. get utils
	decUtils, err := evmante.NewMonoDecoratorUtils(ctx, md.evmKeeper, md.evmParams, md.feemarketParams)
	if err != nil {
		return ctx, err
	}

	// NOTE: the protocol does not support multiple EVM messages currently,
	// so the tx must carry exactly one MsgEthereumTx.
	msgs := tx.GetMsgs()
	if len(msgs) != 1 {
		return ctx, errorsmod.Wrapf(errortypes.ErrInvalidRequest, "expected 1 message, got %d", len(msgs))
	}

	ethMsg, ethTx, err := evmtypes.UnpackEthMsg(msgs[0])
	if err != nil {
		return ctx, err
	}

	// The tx bytes must be exactly the envelope the signed message determines, so
	// no unsigned envelope data can take up block space (GHSA-vpqf-rvwx-h9gr).
	if err := evmante.ValidateTxEncoding(ethMsg, ctx.TxBytes()); err != nil {
		return ctx, err
	}

	// call go-ethereum transaction validation
	header := ethtypes.Header{
		GasLimit:   ethTx.Gas(),
		BaseFee:    decUtils.BaseFee,
		Number:     big.NewInt(ctx.BlockHeight()),
		Time:       uint64(ctx.BlockTime().Unix()),
		Difficulty: big.NewInt(0),
	}

	chainConfig := evmtypes.GetEthChainConfig()
	if err := txpool.ValidateTransaction(ethTx, &header, decUtils.Signer, &txpool.ValidationOptions{
		Config:  chainConfig,
		Accept:  AcceptedTxType,
		MaxSize: math.MaxUint64, // tx size is checked in cometbft
		MinTip:  new(big.Int),
	}); err != nil {
		return ctx, err
	}

	feeAmt := ethMsg.GetFee()
	gas := ethTx.Gas()
	fee := sdkmath.LegacyNewDecFromBigInt(feeAmt)
	gasLimit := sdkmath.LegacyNewDecFromBigInt(new(big.Int).SetUint64(gas))

	// TODO: computation for mempool and global fee can be made using only
	// the price instead of the fee. This would save some computation.
	//
	// 2. mempool inclusion fee
	if ctx.IsCheckTx() && !simulate {
		// FIX: Mempool dec should be converted
		if err := evmante.CheckMempoolFee(fee, decUtils.MempoolMinGasPrice, gasLimit, decUtils.Rules.IsLondon); err != nil {
			return ctx, err
		}
	}

	if ethTx.Type() >= ethtypes.DynamicFeeTxType && decUtils.BaseFee != nil {
		// If the base fee is not empty, we compute the effective gas price
		// according to current base fee price. The gas limit is specified
		// by the user, while the price is given by the minimum between the
		// max price paid for the entire tx, and the sum between the price
		// for the tip and the base fee. Applies to every type from
		// DynamicFeeTxType up (dynamic fee, blob and set-code txs).
		feeAmt = ethMsg.GetEffectiveFee(decUtils.BaseFee)
		fee = sdkmath.LegacyNewDecFromBigInt(feeAmt)
	}

	// 3. min gas price (global min fee)
	if err := evmante.CheckGlobalFee(fee, decUtils.GlobalMinGasPrice, gasLimit); err != nil {
		return ctx, err
	}

	// 4. validate msg contents
	if err := evmante.ValidateMsg(decUtils.EvmParams, ethTx); err != nil {
		return ctx, err
	}

	// 5. signature verification, memoized in the incarnation cache like the
	// upstream decorator so a re-executed tx does not redo the ecrecover
	if err := verifyEthSigCached(ctx, func() error {
		return evmante.SignatureVerification(ethMsg, ethTx, decUtils.Signer)
	}); err != nil {
		return ctx, err
	}

	from := ethMsg.GetFrom()
	fromAddr := common.BytesToAddress(from)

	// 6. account verification
	// Get the user account, this is used on the account verification process
	account := md.evmKeeper.GetAccount(ctx, fromAddr)
	if err := VerifyIfAccountExists(ctx, md.accountKeeper, md.evmKeeper, account, fromAddr); err != nil {
		return ctx, err
	}

	// 7. can transfer
	coreMsg := ethMsg.AsMessage(decUtils.BaseFee)
	if err := evmante.CanTransfer(
		ctx,
		md.evmKeeper,
		*coreMsg,
		decUtils.BaseFee,
		decUtils.EvmParams,
		decUtils.Rules.IsLondon,
	); err != nil {
		return ctx, err
	}

	// 8. gas consumption
	msgFees, err := evmkeeper.VerifyFee(
		ethTx,
		evmDenom,
		decUtils.BaseFee,
		decUtils.Rules.IsHomestead,
		decUtils.Rules.IsIstanbul,
		decUtils.Rules.IsShanghai,
		ctx.IsCheckTx(),
	)
	if err != nil {
		return ctx, err
	}

	// Here the fee abstraction module does it work
	// We check if the user has enough balance to pay for the fees using the
	// native token (evmDenom), if not we iterate the fee abstraction module tokens
	convertedMsgFees, err := md.feeAbstractionKeeper.ConvertNativeFee(ctx, from, msgFees)
	if err != nil {
		return ctx, err
	}

	// Here the gas is deducted from the user
	if err := evmante.ConsumeFeesAndEmitEvent(ctx, md.evmKeeper, convertedMsgFees, from); err != nil {
		return ctx, err
	}

	// This checks if the user has enough balance
	// The main change here in comparison to the original implementation is that
	// we only check if the user has enough balance to pay for the transaction value
	// fees are ignored at this point and considered paid (possibly in a non-native denom)
	account = md.evmKeeper.GetAccount(ctx, fromAddr)
	if err := VerifyAccountBalance(ctx, md.accountKeeper, account, ethTx); err != nil {
		return ctx, err
	}

	decUtils.GasWanted = evmante.UpdateCumulativeGasWanted(ctx, gas, md.maxGasWanted, decUtils.GasWanted)
	decUtils.MinPriority = evmante.GetMsgPriority(ethTx, decUtils.MinPriority, decUtils.BaseFee)
	// Update the fee to be paid for the tx adding the fee specified for the
	// current message.
	decUtils.TxFee.Add(decUtils.TxFee, ethMsg.GetFee())
	// Update the transaction gas limit adding the gas specified in the
	// current message.
	decUtils.TxGasLimit += gas

	// 9. increment sequence
	acc := md.accountKeeper.GetAccount(ctx, from)
	if acc == nil {
		// safety check: shouldn't happen
		return ctx, errorsmod.Wrapf(errortypes.ErrUnknownAddress, "account %s does not exist", from)
	}
	if err := evmante.IncrementNonce(ctx, md.accountKeeper, acc, ethTx.Nonce()); err != nil {
		return ctx, err
	}

	// 10. emit events
	evmante.EmitTxHashEvent(ctx, ethMsg, uint64(ctx.TxIndex()))

	// 11. tx fee and block gas limit checks
	if err := evmante.CheckTxFee(txFeeInfo, decUtils.TxFee, decUtils.TxGasLimit); err != nil {
		return ctx, err
	}

	ctx, err = evmante.CheckBlockGasLimit(ctx, decUtils.GasWanted, decUtils.MinPriority)
	if err != nil {
		return ctx, err
	}

	// Define the fee on the context for gas refunding, in the denom that was paid
	ctx = ctx.WithValue(evmkeeper.ContextPaidFeesKey{}, convertedMsgFees)

	// The MsgEthereumTx handler only executes a tx recorded here, which is how
	// it rejects messages that another message dispatched around this handler
	// (GHSA-rr88-2jvc-fqwm).
	md.evmKeeper.SetAnteVerifiedSender(ctx, ethTx.Hash(), fromAddr)

	return next(ctx, tx, simulate)
}

// verifyEthSigCached mirrors the unexported cosmos/evm v0.8 helper of the same
// name. It skips verify when ctx.IsSigverifyTx() is false (the app signalled
// that these tx bytes were already verified, as x/auth does), and otherwise
// memoizes the result in the incarnation cache.
func verifyEthSigCached(ctx sdk.Context, verify func() error) error {
	if !ctx.IsSigverifyTx() {
		return nil
	}
	if v, ok := ctx.GetIncarnationCache(evmante.EthSigVerificationResultCacheKey); ok {
		if v == nil {
			return nil
		}
		cachedErr, ok := v.(error)
		if !ok {
			return fmt.Errorf("unexpected type %T cached under %s, want error", v, evmante.EthSigVerificationResultCacheKey)
		}
		return cachedErr
	}
	err := verify()
	ctx.SetIncarnationCache(evmante.EthSigVerificationResultCacheKey, err)
	return err
}
