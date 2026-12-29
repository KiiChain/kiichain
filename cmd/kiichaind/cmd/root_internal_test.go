package cmd

import (
	"testing"

	"github.com/stretchr/testify/require"

	cmtcfg "github.com/cometbft/cometbft/config"

	evmserverconfig "github.com/cosmos/evm/server/config"
)

func TestOverrideMempoolType(t *testing.T) {
	testCases := []struct {
		name        string
		cometType   string
		evmMaxTxs   int
		wantType    string
		wantChanged bool
	}{
		{
			name:        "flood from a v8 config.toml is switched to app",
			cometType:   cmtcfg.MempoolTypeFlood,
			evmMaxTxs:   0, // the cosmos/evm start command forces --mempool.max-txs=0
			wantType:    cmtcfg.MempoolTypeApp,
			wantChanged: true,
		},
		{
			name:        "nop is switched to app while the EVM mempool is enabled",
			cometType:   cmtcfg.MempoolTypeNop,
			evmMaxTxs:   5000,
			wantType:    cmtcfg.MempoolTypeApp,
			wantChanged: true,
		},
		{
			name:        "app is left as it is",
			cometType:   cmtcfg.MempoolTypeApp,
			evmMaxTxs:   0,
			wantType:    cmtcfg.MempoolTypeApp,
			wantChanged: false,
		},
		{
			name:        "flood is kept when the EVM mempool is disabled",
			cometType:   cmtcfg.MempoolTypeFlood,
			evmMaxTxs:   evmMempoolMaxTxsDisabled,
			wantType:    cmtcfg.MempoolTypeFlood,
			wantChanged: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			cometConfig := cmtcfg.DefaultConfig()
			cometConfig.Mempool.Type = tc.cometType
			appConfig := *evmserverconfig.DefaultConfig()
			appConfig.Mempool.MaxTxs = tc.evmMaxTxs

			changed := overrideMempoolType(cometConfig, appConfig)

			require.Equal(t, tc.wantChanged, changed)
			require.Equal(t, tc.wantType, cometConfig.Mempool.Type)
			// The result must pass the check cosmos/evm runs at start
			require.NoError(t, evmserverconfig.ValidateCrossConfig(cometConfig, &appConfig))
		})
	}
}
