package cmd

import (
	"github.com/spf13/cobra"

	cmtcfg "github.com/cometbft/cometbft/config"

	"github.com/cosmos/cosmos-sdk/server"

	evmserverconfig "github.com/cosmos/evm/server/config"
)

// evmMempoolMaxTxsDisabled is the app.toml mempool.max-txs value that turns
// the EVM mempool off, as in cosmos/evm's ValidateCrossConfig
const evmMempoolMaxTxsDisabled = -1

// forceAppMempool switches the loaded CometBFT config to the application-side
// mempool when the EVM mempool is enabled. The Krakatoa EVM mempool requires
// it, and cosmos/evm refuses to start with any other config.toml
// mempool.type. Nodes upgrading from v8 still have the "flood" default, which
// v8 requires, so v9 makes the switch in memory instead of making operators
// edit config.toml at the upgrade halt. The file is left as it is, so the v8
// binary can still start from it.
func forceAppMempool(cmd *cobra.Command) {
	serverCtx := server.GetServerContextFromCmd(cmd)

	appConfig, err := evmserverconfig.GetConfig(serverCtx.Viper)
	if err != nil {
		// start reports the app.toml error itself
		return
	}

	previous := serverCtx.Config.Mempool.Type
	if !overrideMempoolType(serverCtx.Config, appConfig) {
		return
	}

	if cmd.Name() == "start" {
		serverCtx.Logger.Warn(
			"config.toml mempool.type is not \"app\", which the EVM mempool requires; using \"app\". Set mempool.type = \"app\" in config.toml to silence this warning",
			"configured", previous,
		)
	}
}

// overrideMempoolType sets the CometBFT mempool type to "app" when the EVM
// mempool is enabled and another type is configured. It reports whether it
// changed the config. A node that disables the EVM mempool keeps its type.
func overrideMempoolType(cometConfig *cmtcfg.Config, appConfig evmserverconfig.Config) bool {
	if appConfig.Mempool.MaxTxs <= evmMempoolMaxTxsDisabled {
		return false
	}
	if cometConfig.Mempool.Type == cmtcfg.MempoolTypeApp {
		return false
	}

	cometConfig.Mempool.Type = cmtcfg.MempoolTypeApp
	return true
}
