package cmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/spf13/cast"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	tmcfg "github.com/cometbft/cometbft/config"
	tmcli "github.com/cometbft/cometbft/libs/cli"

	dbm "github.com/cosmos/cosmos-db"

	autocliv1 "cosmossdk.io/api/cosmos/autocli/v1"
	"cosmossdk.io/client/v2/autocli"
	"cosmossdk.io/log/v2"
	confixcmd "cosmossdk.io/tools/confix/cmd"

	"github.com/cosmos/cosmos-sdk/baseapp"
	"github.com/cosmos/cosmos-sdk/client"
	"github.com/cosmos/cosmos-sdk/client/config"
	"github.com/cosmos/cosmos-sdk/client/debug"
	"github.com/cosmos/cosmos-sdk/client/flags"
	"github.com/cosmos/cosmos-sdk/client/keys"
	"github.com/cosmos/cosmos-sdk/client/pruning"
	"github.com/cosmos/cosmos-sdk/client/rpc"
	"github.com/cosmos/cosmos-sdk/client/snapshot"
	addresscodec "github.com/cosmos/cosmos-sdk/codec/address"
	circuitv1 "github.com/cosmos/cosmos-sdk/contrib/api/cosmos/circuit/v1"
	circuittypes "github.com/cosmos/cosmos-sdk/contrib/x/circuit/types"
	"github.com/cosmos/cosmos-sdk/server"
	serverconfig "github.com/cosmos/cosmos-sdk/server/config"
	servertypes "github.com/cosmos/cosmos-sdk/server/types"
	"github.com/cosmos/cosmos-sdk/store/v2"
	"github.com/cosmos/cosmos-sdk/store/v2/snapshots"
	snapshottypes "github.com/cosmos/cosmos-sdk/store/v2/snapshots/types"
	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/module"
	"github.com/cosmos/cosmos-sdk/version"
	authcmd "github.com/cosmos/cosmos-sdk/x/auth/client/cli"
	"github.com/cosmos/cosmos-sdk/x/auth/types"
	genutilcli "github.com/cosmos/cosmos-sdk/x/genutil/client/cli"
	genutiltypes "github.com/cosmos/cosmos-sdk/x/genutil/types"

	"github.com/CosmWasm/wasmd/x/wasm"
	wasmkeeper "github.com/CosmWasm/wasmd/x/wasm/keeper"
	wasmtypes "github.com/CosmWasm/wasmd/x/wasm/types"

	cosmosevmcmd "github.com/cosmos/evm/client"
	evmkeyring "github.com/cosmos/evm/crypto/keyring"
	evmserver "github.com/cosmos/evm/server"
	evmserverconfig "github.com/cosmos/evm/server/config"
	srvflags "github.com/cosmos/evm/server/flags"

	kiichain "github.com/kiichain/kiichain/v7/app"
)

// CustomAppConfig generates a new custom config
type CustomAppConfig struct {
	serverconfig.Config

	// EVM config
	EVM     evmserverconfig.EVMConfig
	JSONRPC evmserverconfig.JSONRPCConfig
	TLS     evmserverconfig.TLSConfig

	// wasm config
	Wasm wasmtypes.NodeConfig `mapstructure:"wasm"`
}

// NewRootCmd creates a new root command for simd. It is called once in the
// main function.
func NewRootCmd() *cobra.Command {
	// we "pre"-instantiate the application for getting the injected/configured encoding configuration
	initAppOptions := viper.New()
	tempDir := tempDir()
	initAppOptions.Set(flags.FlagHome, tempDir)
	tempApplication := kiichain.NewKiichainApp(
		log.NewNopLogger(),
		dbm.NewMemDB(),
		true,
		map[int64]bool{},
		tempDir,
		initAppOptions,
		kiichain.EmptyWasmOptions,
	)
	defer func() {
		if err := tempApplication.Close(); err != nil {
			panic(err)
		}
		if tempDir != kiichain.DefaultNodeHome {
			os.RemoveAll(tempDir)
		}
	}()

	initClientCtx := client.Context{}.
		WithCodec(tempApplication.AppCodec()).
		WithInterfaceRegistry(tempApplication.InterfaceRegistry()).
		// The tx config used to be set only in the removed SIGN_MODE_TEXTUAL block;
		// the gRPC server and tx commands need it on the base client context.
		WithTxConfig(tempApplication.GetTxConfig()).
		WithLegacyAmino(tempApplication.LegacyAmino()).
		WithInput(os.Stdin).
		WithAccountRetriever(types.AccountRetriever{}).
		WithHomeDir(kiichain.DefaultNodeHome).
		WithViper("").
		// EVM config
		WithBroadcastMode(flags.FlagBroadcastMode).
		WithKeyringOptions(evmkeyring.Option()).
		WithLedgerHasProtobuf(true)

	rootCmd := &cobra.Command{
		Use:   "kiichaind",
		Short: "Kiichain App",
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			cmd.SetOut(cmd.OutOrStdout())
			cmd.SetErr(cmd.ErrOrStderr())

			// Set the client context on the command
			initClientCtx = initClientCtx.WithCmdContext(cmd.Context())
			initClientCtx, err := client.ReadPersistentCommandFlags(initClientCtx, cmd.Flags())
			if err != nil {
				return err
			}

			initClientCtx, err = config.ReadFromClientConfig(initClientCtx)
			if err != nil {
				return err
			}

			if err = client.SetCmdClientContextHandler(initClientCtx, cmd); err != nil {
				return err
			}

			customAppTemplate, customAppConfig := initAppConfig(kiichain.KiichainID)
			customCometConfig := initCometConfig()

			// Run the server intercept configs
			if err := server.InterceptConfigsPreRunHandler(cmd, customAppTemplate, customAppConfig, customCometConfig); err != nil {
				return err
			}

			// v9 needs the CometBFT app mempool; switch to it without making
			// operators edit config.toml at the upgrade halt
			forceAppMempool(cmd)

			return nil
		},
	}

	initRootCmd(rootCmd, tempApplication.ModuleBasics, tempApplication.GetTxConfig())

	autoCliOpts := enrichAutoCliOpts(tempApplication.AutoCliOpts(), initClientCtx)
	if err := autoCliOpts.EnhanceRootCommand(rootCmd); err != nil {
		panic(err)
	}

	return rootCmd
}

func enrichAutoCliOpts(autoCliOpts autocli.AppOptions, clientCtx client.Context) autocli.AppOptions {
	autoCliOpts.AddressCodec = addresscodec.NewBech32Codec(sdk.GetConfig().GetBech32AccountAddrPrefix())
	autoCliOpts.ValidatorAddressCodec = addresscodec.NewBech32Codec(sdk.GetConfig().GetBech32ValidatorAddrPrefix())
	autoCliOpts.ConsensusAddressCodec = addresscodec.NewBech32Codec(sdk.GetConfig().GetBech32ConsensusAddrPrefix())

	autoCliOpts.ClientCtx = clientCtx

	// cosmossdk.io/client/v2@v2.0.0-beta.7 cannot resolve nested ProtoField paths
	// like "permissions.level" that x/circuit@v0.2.0's AutoCLIOptions uses.
	// Override with a flat "permissions" JSON arg (same approach as circuit v0.1.1).
	autoCliOpts.ModuleOptions = map[string]*autocliv1.ModuleOptions{
		circuittypes.ModuleName: circuitAutoCLIOptions(),
	}

	return autoCliOpts
}

// circuitAutoCLIOptions returns AutoCLI options for x/circuit that work with
// cosmossdk.io/client/v2@v2.0.0-beta.7 (no nested positional ProtoField paths).
func circuitAutoCLIOptions() *autocliv1.ModuleOptions {
	return &autocliv1.ModuleOptions{
		Query: &autocliv1.ServiceCommandDescriptor{
			Service: circuitv1.Query_ServiceDesc.ServiceName,
			RpcCommandOptions: []*autocliv1.RpcCommandOptions{
				{
					RpcMethod:      "Account",
					Use:            "account [address]",
					Short:          "Query a specific account's permissions",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{{ProtoField: "address"}},
				},
				{
					RpcMethod: "Accounts",
					Use:       "accounts",
					Short:     "Query all account permissions",
				},
				{
					RpcMethod: "DisabledList",
					Use:       "disabled-list",
					Short:     "Query a list of all disabled message types",
				},
			},
		},
		Tx: &autocliv1.ServiceCommandDescriptor{
			Service: circuitv1.Msg_ServiceDesc.ServiceName,
			RpcCommandOptions: []*autocliv1.RpcCommandOptions{
				{
					RpcMethod: "AuthorizeCircuitBreaker",
					Use:       "authorize [grantee] [permissions_json] --from [granter]",
					Short:     "Authorize an account to trip the circuit breaker.",
					Long: `Authorize an account to trip the circuit breaker.
permissions_json is a JSON object, e.g. '{"level":"LEVEL_SUPER_ADMIN"}' or
'{"level":"LEVEL_SOME_MSGS","limit_type_urls":["/cosmos.bank.v1beta1.MsgSend"]}'.`,
					Example: fmt.Sprintf(`%s tx circuit authorize [address] '{"level":"LEVEL_SUPER_ADMIN"}'`, version.AppName),
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{
						{ProtoField: "grantee"},
						{ProtoField: "permissions"},
					},
				},
				{
					RpcMethod: "TripCircuitBreaker",
					Use:       "disable [msg_type_urls]",
					Short:     "Disable a message from being executed",
					Example:   fmt.Sprintf(`%s tx circuit disable "/cosmos.bank.v1beta1.MsgSend"`, version.AppName),
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{
						{ProtoField: "msg_type_urls", Varargs: true},
					},
				},
				{
					RpcMethod: "ResetCircuitBreaker",
					Use:       "reset [msg_type_urls]",
					Short:     "Enable a message to be executed",
					Example:   fmt.Sprintf(`%s tx circuit reset "/cosmos.bank.v1beta1.MsgSend"`, version.AppName),
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{
						{ProtoField: "msg_type_urls", Varargs: true},
					},
				},
			},
		},
	}
}

// initCometConfig helps to override default CometBFT Config values.
// return tmcfg.DefaultConfig if no custom configuration is required for the application.
func initCometConfig() *tmcfg.Config {
	cfg := tmcfg.DefaultConfig()

	// these values put a higher strain on node memory
	// cfg.P2P.MaxNumInboundPeers = 100
	// cfg.P2P.MaxNumOutboundPeers = 40

	return cfg
}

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
func overrideMempoolType(cometConfig *tmcfg.Config, appConfig evmserverconfig.Config) bool {
	if appConfig.Mempool.MaxTxs <= evmMempoolMaxTxsDisabled {
		return false
	}
	if cometConfig.Mempool.Type == tmcfg.MempoolTypeApp {
		return false
	}

	cometConfig.Mempool.Type = tmcfg.MempoolTypeApp
	return true
}

func initAppConfig(evmChainID uint64) (string, interface{}) {
	// Can optionally overwrite the SDK's default server config.
	srvCfg := serverconfig.DefaultConfig()
	srvCfg.StateSync.SnapshotInterval = 1000
	srvCfg.StateSync.SnapshotKeepRecent = 10

	// Setup evm chain ID
	evmCfg := evmserverconfig.DefaultEVMConfig()
	evmCfg.EVMChainID = evmChainID

	customAppConfig := CustomAppConfig{
		Config:  *srvCfg,
		EVM:     *evmCfg,
		JSONRPC: *evmserverconfig.DefaultJSONRPCConfig(),
		TLS:     *evmserverconfig.DefaultTLSConfig(),
		Wasm:    wasmtypes.DefaultNodeConfig(),
	}

	// Default template
	defaultAppTemplate := serverconfig.DefaultConfigTemplate + wasmtypes.DefaultConfigTemplate()

	// EVM template
	defaultAppTemplate += evmserverconfig.DefaultEVMConfigTemplate

	return defaultAppTemplate, customAppConfig
}

func initRootCmd(rootCmd *cobra.Command,
	basicManager module.BasicManager,
	txConfig client.TxConfig,
) {
	cfg := sdk.GetConfig()
	cfg.Seal()

	ac := appCreator{}

	sdkAppCreatorWrapper := func(l log.Logger, d dbm.DB, ao servertypes.AppOptions) servertypes.Application {
		return ac.newApp(l, d, ao)
	}
	rootCmd.AddCommand(
		initCmd(basicManager, kiichain.DefaultNodeHome),
		tmcli.NewCompletionCmd(rootCmd, true),
		debug.Cmd(),
		confixcmd.ConfigCommand(),
		pruning.Cmd(sdkAppCreatorWrapper, kiichain.DefaultNodeHome),
		snapshot.Cmd(sdkAppCreatorWrapper),
	)

	// EVM add commands
	evmserver.AddCommands(
		rootCmd,
		evmserver.NewDefaultStartOptions(ac.newApp, kiichain.DefaultNodeHome),
		ac.appExport,
		addModuleInitFlags,
	)

	// add Cosmos EVM key commands
	rootCmd.AddCommand(
		cosmosevmcmd.KeyCommands(kiichain.DefaultNodeHome, true),
	)

	// add keybase, auxiliary RPC, query, and tx child commands
	rootCmd.AddCommand(
		server.StatusCommand(),
		genesisCommand(txConfig, basicManager),
		queryCommand(),
		txCommand(basicManager),
		keys.Commands(),
	)

	// Add tx flags
	var err error
	_, err = srvflags.AddTxFlags(rootCmd)
	if err != nil {
		panic(err)
	}
}

func addModuleInitFlags(startCmd *cobra.Command) {
	wasm.AddModuleInitFlags(startCmd)
}

// genesisCommand builds genesis-related `simd genesis` command. Users may provide application specific commands as a parameter
func genesisCommand(txConfig client.TxConfig, basicManager module.BasicManager, cmds ...*cobra.Command) *cobra.Command {
	cmd := genutilcli.Commands(txConfig, basicManager, kiichain.DefaultNodeHome)

	for _, subCmd := range cmds {
		cmd.AddCommand(subCmd)
	}
	return cmd
}

func queryCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:                        "query",
		Aliases:                    []string{"q"},
		Short:                      "Querying subcommands",
		DisableFlagParsing:         true,
		SuggestionsMinimumDistance: 2,
		RunE:                       client.ValidateCmd,
	}

	cmd.AddCommand(
		rpc.ValidatorCommand(),
		server.QueryBlocksCmd(),
		server.QueryBlockCmd(),
		server.QueryBlockResultsCmd(),
		authcmd.QueryTxsByEventsCmd(),
		authcmd.QueryTxCmd(),
	)

	cmd.PersistentFlags().String(flags.FlagChainID, "", "The network chain ID")

	return cmd
}

func txCommand(basicManager module.BasicManager) *cobra.Command {
	cmd := &cobra.Command{
		Use:                        "tx",
		Short:                      "Transactions subcommands",
		DisableFlagParsing:         true,
		SuggestionsMinimumDistance: 2,
		RunE:                       client.ValidateCmd,
	}

	cmd.AddCommand(
		authcmd.GetSignCommand(),
		authcmd.GetSignBatchCommand(),
		authcmd.GetMultiSignCommand(),
		authcmd.GetMultiSignBatchCmd(),
		authcmd.GetValidateSignaturesCommand(),
		flags.LineBreak,
		authcmd.GetBroadcastCommand(),
		authcmd.GetEncodeCommand(),
		authcmd.GetDecodeCommand(),
	)

	// NOTE: this must be registered for now so that submit-legacy-proposal
	// message (e.g. consumer-addition proposal) can be routed to the its handler and processed correctly.
	basicManager.AddTxCommands(cmd)

	cmd.PersistentFlags().String(flags.FlagChainID, "", "The network chain ID")

	return cmd
}

type appCreator struct{}

func (a appCreator) newApp(
	logger log.Logger,
	db dbm.DB,
	appOpts servertypes.AppOptions,
) evmserver.Application {
	var cache storetypes.MultiStorePersistentCache

	if cast.ToBool(appOpts.Get(server.FlagInterBlockCache)) {
		cache = store.NewCommitKVStoreCacheManager()
	}

	var wasmOpts []wasmkeeper.Option
	if cast.ToBool(appOpts.Get("telemetry.enabled")) {
		wasmOpts = append(wasmOpts, wasmkeeper.WithVMCacheMetrics(prometheus.DefaultRegisterer))
	}

	pruningOpts, err := server.GetPruningOptionsFromFlags(appOpts)
	if err != nil {
		panic(err)
	}

	skipUpgradeHeights := make(map[int64]bool)
	for _, h := range cast.ToIntSlice(appOpts.Get(server.FlagUnsafeSkipUpgrades)) {
		skipUpgradeHeights[int64(h)] = true
	}

	// Get the chain id
	homeDir := cast.ToString(appOpts.Get(flags.FlagHome))
	chainID, err := getChainIDFromOpts(appOpts)
	if err != nil {
		panic(err)
	}

	// Validate chain ID has evm counterpart
	_, err = kiichain.ParseChainID(chainID)
	if err != nil {
		panic(err)
	}

	snapshotDir := filepath.Join(homeDir, "data", "snapshots")
	snapshotDB, err := dbm.NewDB("metadata", server.GetAppDBBackend(appOpts), snapshotDir)
	if err != nil {
		panic(err)
	}
	snapshotStore, err := snapshots.NewStore(snapshotDB, snapshotDir)
	if err != nil {
		panic(err)
	}

	// BaseApp Opts
	snapshotOptions := snapshottypes.NewSnapshotOptions(
		cast.ToUint64(appOpts.Get(server.FlagStateSyncSnapshotInterval)),
		cast.ToUint32(appOpts.Get(server.FlagStateSyncSnapshotKeepRecent)),
	)
	baseappOptions := []func(*baseapp.BaseApp){
		baseapp.SetChainID(chainID),
		baseapp.SetPruning(pruningOpts),
		baseapp.SetMinGasPrices(cast.ToString(appOpts.Get(server.FlagMinGasPrices))),
		baseapp.SetHaltHeight(cast.ToUint64(appOpts.Get(server.FlagHaltHeight))),
		baseapp.SetHaltTime(cast.ToUint64(appOpts.Get(server.FlagHaltTime))),
		baseapp.SetMinRetainBlocks(cast.ToUint64(appOpts.Get(server.FlagMinRetainBlocks))),
		baseapp.SetInterBlockCache(cache),
		baseapp.SetTrace(cast.ToBool(appOpts.Get(server.FlagTrace))),
		baseapp.SetIndexEvents(cast.ToStringSlice(appOpts.Get(server.FlagIndexEvents))),
		baseapp.SetSnapshot(snapshotStore, snapshotOptions),
		baseapp.SetIAVLCacheSize(cast.ToInt(appOpts.Get(server.FlagIAVLCacheSize))),
	}

	viperAppOpts, ok := appOpts.(*viper.Viper)
	if !ok {
		panic("appOpts is not viper.Viper")
	}

	evmChainIdFlag := cast.ToUint64(viperAppOpts.Get(srvflags.EVMChainID))
	// Warn if flag is not default
	if evmChainIdFlag != evmserverconfig.DefaultEVMChainID {
		logger.Warn(fmt.Sprintf("WARNING: The --%s flag is deprecated. The evm chain ID is being overridden to %d. Remove it from the start command and from '.kiichaind/config/app.toml' to remove the warning.",
			srvflags.EVMChainID, kiichain.KiichainID))
	}

	viperAppOpts.Set(srvflags.EVMChainID, kiichain.KiichainID)

	return kiichain.NewKiichainApp(
		logger,
		db,
		true,
		skipUpgradeHeights,
		cast.ToString(appOpts.Get(flags.FlagHome)),
		appOpts,
		wasmOpts,
		baseappOptions...,
	)
}

func (a appCreator) appExport(
	logger log.Logger,
	db dbm.DB,
	height int64,
	forZeroHeight bool,
	jailAllowedAddrs []string,
	appOpts servertypes.AppOptions,
	modulesToExport []string,
) (servertypes.ExportedApp, error) {
	var kiichainApp *kiichain.KiichainApp

	homePath, ok := appOpts.Get(flags.FlagHome).(string)
	if !ok || homePath == "" {
		return servertypes.ExportedApp{}, errors.New("application home is not set")
	}

	// InvCheckPeriod
	viperAppOpts, ok := appOpts.(*viper.Viper)
	if !ok {
		return servertypes.ExportedApp{}, errors.New("appOpts is not viper.Viper")
	}
	// overwrite the FlagInvCheckPeriod
	viperAppOpts.Set(server.FlagInvCheckPeriod, 1)
	appOpts = viperAppOpts

	var loadLatest bool
	if height == -1 {
		loadLatest = true
	}

	// get the chain id
	chainID, err := getChainIDFromOpts(appOpts)
	if err != nil {
		return servertypes.ExportedApp{}, err
	}

	var emptyWasmOpts []wasmkeeper.Option
	kiichainApp = kiichain.NewKiichainApp(
		logger,
		db,
		loadLatest,
		map[int64]bool{},
		homePath,
		appOpts,
		emptyWasmOpts,
		baseapp.SetChainID(chainID),
	)

	if height != -1 {
		if err := kiichainApp.LoadHeight(height); err != nil {
			return servertypes.ExportedApp{}, err
		}
	}

	return kiichainApp.ExportAppStateAndValidators(forZeroHeight, jailAllowedAddrs, modulesToExport)
}

var tempDir = func() string {
	dir, err := os.MkdirTemp("", ".kiichain")
	if err != nil {
		panic(fmt.Sprintf("failed creating temp directory: %s", err.Error()))
	}
	defer os.RemoveAll(dir)

	return dir
}

// getChainIDFromOpts returns the chain Id from app Opts
// It first tries to get from the chainId flag, if not available
// it will load from home
func getChainIDFromOpts(appOpts servertypes.AppOptions) (chainID string, err error) {
	chainID = cast.ToString(appOpts.Get(flags.FlagChainID))
	if chainID == "" {
		// fallback to genesis chain-id
		homeDir := cast.ToString(appOpts.Get(flags.FlagHome))
		genDocFile := filepath.Join(homeDir, cast.ToString(appOpts.Get("genesis_file")))
		appGenesis, err := genutiltypes.AppGenesisFromFile(genDocFile)
		if err != nil {
			return "", err
		}

		chainID = appGenesis.ChainID
	}

	return
}
