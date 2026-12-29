package evm

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	sdk "github.com/cosmos/cosmos-sdk/types"

	evmante "github.com/cosmos/evm/ante/evm"
)

func TestVerifyEthSigCached(t *testing.T) {
	errInvalidSig := errors.New("invalid signature")

	// verifier returns a verify func that counts its calls and returns err
	verifier := func(err error) (func() error, *int) {
		calls := 0
		return func() error {
			calls++
			return err
		}, &calls
	}

	t.Run("skips verification when the tx is not marked for sigverify", func(t *testing.T) {
		cache := map[string]any{}
		ctx := sdk.Context{}.WithIsSigverifyTx(false).WithIncarnationCache(cache)
		verify, calls := verifier(errInvalidSig)

		require.NoError(t, verifyEthSigCached(ctx, verify))
		require.Zero(t, *calls)
		require.Empty(t, cache, "a skipped check must not be cached")
	})

	t.Run("verifies every time without an incarnation cache", func(t *testing.T) {
		ctx := sdk.Context{}.WithIsSigverifyTx(true)
		verify, calls := verifier(errInvalidSig)

		require.ErrorIs(t, verifyEthSigCached(ctx, verify), errInvalidSig)
		require.ErrorIs(t, verifyEthSigCached(ctx, verify), errInvalidSig)
		require.Equal(t, 2, *calls)
	})

	t.Run("caches a successful verification", func(t *testing.T) {
		cache := map[string]any{}
		ctx := sdk.Context{}.WithIsSigverifyTx(true).WithIncarnationCache(cache)
		verify, calls := verifier(nil)

		require.NoError(t, verifyEthSigCached(ctx, verify))
		require.NoError(t, verifyEthSigCached(ctx, verify))
		require.Equal(t, 1, *calls)

		cached, ok := cache[evmante.EthSigVerificationResultCacheKey]
		require.True(t, ok)
		require.Nil(t, cached)
	})

	t.Run("caches a failed verification", func(t *testing.T) {
		cache := map[string]any{}
		ctx := sdk.Context{}.WithIsSigverifyTx(true).WithIncarnationCache(cache)
		verify, calls := verifier(errInvalidSig)

		require.ErrorIs(t, verifyEthSigCached(ctx, verify), errInvalidSig)
		require.ErrorIs(t, verifyEthSigCached(ctx, verify), errInvalidSig)
		require.Equal(t, 1, *calls)
	})

	t.Run("returns a result cached by another incarnation without verifying", func(t *testing.T) {
		cache := map[string]any{evmante.EthSigVerificationResultCacheKey: errInvalidSig}
		ctx := sdk.Context{}.WithIsSigverifyTx(true).WithIncarnationCache(cache)
		verify, calls := verifier(nil)

		require.ErrorIs(t, verifyEthSigCached(ctx, verify), errInvalidSig)
		require.Zero(t, *calls)
	})

	t.Run("rejects a cached value that is not an error", func(t *testing.T) {
		cache := map[string]any{evmante.EthSigVerificationResultCacheKey: "not an error"}
		ctx := sdk.Context{}.WithIsSigverifyTx(true).WithIncarnationCache(cache)
		verify, calls := verifier(nil)

		err := verifyEthSigCached(ctx, verify)
		require.ErrorContains(t, err, "unexpected type string")
		require.Zero(t, *calls)
	})
}
