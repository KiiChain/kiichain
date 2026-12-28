package kiichain

import (
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"

	geth "github.com/ethereum/go-ethereum/common"
	"github.com/gorilla/mux"
	"github.com/spf13/cast"

	// Force-load the tracer engines so debug_traceTransaction can resolve
	// callTracer and the other named tracers. Go-ethereum registers them in
	// init(), and that only runs when this binary imports the packages.
	_ "github.com/ethereum/go-ethereum/eth/tracers/js"
	_ "github.com/ethereum/go-ethereum/eth/tracers/native"

	abci "github.com/cometbft/cometbft/abci/types"
	tmjson "github.com/cometbft/cometbft/libs/json"
	tmos "github.com/cometbft/cometbft/libs/os"
	tmproto "github.com/cometbft/cometbft/proto/tendermint/types"

	dbm "github.com/cosmos/cosmos-db"
	"github.com/cosmos/gogoproto/proto"
	ibctm "github.com/cosmos/ibc-go/v11/modules/light-clients/07-tendermint"

	autocliv1 "cosmossdk.io/api/cosmos/autocli/v1"
	reflectionv1 "cosmossdk.io/api/cosmos/reflection/v1"
	"cosmossdk.io/client/v2/autocli"
	"cosmossdk.io/core/appmodule"
	"cosmossdk.io/log/v2"

	"github.com/cosmos/cosmos-sdk/baseapp"
	"github.com/cosmos/cosmos-sdk/baseapp/txnrunner"
	"github.com/cosmos/cosmos-sdk/client"
	"github.com/cosmos/cosmos-sdk/client/grpc/cmtservice"
	nodeservice "github.com/cosmos/cosmos-sdk/client/grpc/node"
	"github.com/cosmos/cosmos-sdk/codec"
	"github.com/cosmos/cosmos-sdk/codec/types"
	"github.com/cosmos/cosmos-sdk/runtime"
	runtimeservices "github.com/cosmos/cosmos-sdk/runtime/services"
	"github.com/cosmos/cosmos-sdk/server/api"
	"github.com/cosmos/cosmos-sdk/server/config"
	servertypes "github.com/cosmos/cosmos-sdk/server/types"
	"github.com/cosmos/cosmos-sdk/testutil/testdata"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/mempool"
	"github.com/cosmos/cosmos-sdk/types/module"
	"github.com/cosmos/cosmos-sdk/types/msgservice"
	sigtypes "github.com/cosmos/cosmos-sdk/types/tx/signing"
	"github.com/cosmos/cosmos-sdk/version"
	authante "github.com/cosmos/cosmos-sdk/x/auth/ante"
	authcodec "github.com/cosmos/cosmos-sdk/x/auth/codec"
	authtx "github.com/cosmos/cosmos-sdk/x/auth/tx"
	txmodule "github.com/cosmos/cosmos-sdk/x/auth/tx/config"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	govkeeper "github.com/cosmos/cosmos-sdk/x/gov/keeper"
	upgradetypes "github.com/cosmos/cosmos-sdk/x/upgrade/types"

	wasm "github.com/CosmWasm/wasmd/x/wasm"
	wasmkeeper "github.com/CosmWasm/wasmd/x/wasm/keeper"
	wasmtypes "github.com/CosmWasm/wasmd/x/wasm/types"

	// EVM
	txlistener "github.com/cosmos/evm/ante"
	cosmosevmantetypes "github.com/cosmos/evm/ante/types"
	evmencoding "github.com/cosmos/evm/encoding"
	evmmempool "github.com/cosmos/evm/mempool"
	srvflags "github.com/cosmos/evm/server/flags"
	"github.com/cosmos/evm/x/vm"
	vmrunner "github.com/cosmos/evm/x/vm/runner"
	evmtypes "github.com/cosmos/evm/x/vm/types"

	kiiante "github.com/kiichain/kiichain/v7/ante"
	"github.com/kiichain/kiichain/v7/app/blockedaddrs"
	"github.com/kiichain/kiichain/v7/app/keepers"
	"github.com/kiichain/kiichain/v7/app/upgrades"
	v7_3_1 "github.com/kiichain/kiichain/v7/app/upgrades/v7_3_1"
	v7_4_0 "github.com/kiichain/kiichain/v7/app/upgrades/v7_4"
	v7_4_2 "github.com/kiichain/kiichain/v7/app/upgrades/v7_4_2"
	v8_0 "github.com/kiichain/kiichain/v7/app/upgrades/v8_0"
	v8_0_1 "github.com/kiichain/kiichain/v7/app/upgrades/v8_0_1"
	v8_0_2 "github.com/kiichain/kiichain/v7/app/upgrades/v8_0_2"
	v8_0_3 "github.com/kiichain/kiichain/v7/app/upgrades/v8_0_3"
	v8_0_4 "github.com/kiichain/kiichain/v7/app/upgrades/v8_0_4"
	v8_0_5 "github.com/kiichain/kiichain/v7/app/upgrades/v8_0_5"
	v8_0_6 "github.com/kiichain/kiichain/v7/app/upgrades/v8_0_6"
	v9_0 "github.com/kiichain/kiichain/v7/app/upgrades/v9_0"
	"github.com/kiichain/kiichain/v7/client/docs"
	rewardstypes "github.com/kiichain/kiichain/v7/x/rewards/types"
)

var (
	// DefaultNodeHome default home directories for the application daemon
	DefaultNodeHome string

	// Upgrades is a list of all the upgrades that are available for the application.
	Upgrades = []upgrades.Upgrade{
		v7_3_1.Upgrade,
		v7_4_0.Upgrade,
		v7_4_2.Upgrade,
		v8_0.Upgrade,
		v8_0_1.Upgrade,
		v8_0_2.Upgrade,
		v8_0_3.Upgrade,
		v8_0_4.Upgrade,
		v8_0_5.Upgrade,
		v8_0_6.Upgrade,
		v9_0.Upgrade,
	}
)

var (
	_ runtime.AppI            = (*KiichainApp)(nil)
	_ servertypes.Application = (*KiichainApp)(nil)
)

// KiichainApp extends an ABCI application, but with most of its parameters exported.
// They are exported for convenience in creating helper functions, as object
// capabilities aren't needed for testing.
type KiichainApp struct { //nolint: revive
	*baseapp.BaseApp
	keepers.AppKeepers

	legacyAmino       *codec.LegacyAmino
	appCodec          codec.Codec
	txConfig          client.TxConfig
	interfaceRegistry types.InterfaceRegistry
	// EVM v0.4.1
	clientCtx          client.Context
	pendingTxListeners []txlistener.PendingTxListener // from "github.com/cosmos/evm/ante"
	EVMMempool         mempool.ExtMempool

	// vmModule is the x/vm module registered in the module manager. Startup
	// hydration must use this same value so it shares the module's sync.Once
	// with PreBlock; a second instance would configure the EVM globals twice.
	vmModule vm.AppModule

	// the module manager
	mm           *module.Manager
	ModuleBasics module.BasicManager

	// simulation manager
	sm           *module.SimulationManager
	configurator module.Configurator
}

func init() {
	userHomeDir, err := os.UserHomeDir()
	if err != nil {
		panic(err)
	}

	DefaultNodeHome = filepath.Join(userHomeDir, ".kiichain")
}

// NewKiichainApp returns a reference to an initialized Kiichain.
func NewKiichainApp(
	logger log.Logger,
	db dbm.DB,
	loadLatest bool,
	skipUpgradeHeights map[int64]bool,
	homePath string,
	appOpts servertypes.AppOptions,
	wasmOpts []wasmkeeper.Option,
	baseAppOptions ...func(*baseapp.BaseApp),
) *KiichainApp {
	// Use the EVM encoding config
	evmChainID := cast.ToUint64(appOpts.Get(srvflags.EVMChainID))
	encodingConfig := evmencoding.MakeConfig(evmChainID)
	appCodec := encodingConfig.Codec
	legacyAmino := encodingConfig.Amino
	interfaceRegistry := encodingConfig.InterfaceRegistry
	txConfig := encodingConfig.TxConfig

	bApp := baseapp.NewBaseApp(
		appName,
		logger,
		db,
		txConfig.TxDecoder(),
		baseAppOptions...)

	bApp.SetVersion(version.Version)
	bApp.SetInterfaceRegistry(interfaceRegistry)
	bApp.SetTxEncoder(txConfig.TxEncoder())

	app := &KiichainApp{
		BaseApp:           bApp,
		legacyAmino:       legacyAmino,
		txConfig:          txConfig,
		appCodec:          appCodec,
		interfaceRegistry: interfaceRegistry,
	}

	moduleAccountAddresses := app.ModuleAccountAddrs()

	// Setup keepers
	app.AppKeepers = keepers.NewAppKeeper(
		appCodec,
		bApp,
		legacyAmino,
		maccPerms,
		moduleAccountAddresses,
		app.BlockedAccountAddrs(moduleAccountAddresses),
		skipUpgradeHeights,
		homePath,
		logger,
		appOpts,
		wasmOpts,
		evmChainID,
	)

	// Create IBC Tendermint Light Client Stack
	clientKeeper := app.IBCKeeper.ClientKeeper
	tmLightClientModule := ibctm.NewLightClientModule(appCodec, clientKeeper.GetStoreProvider())
	clientKeeper.AddRoute(ibctm.ModuleName, &tmLightClientModule)

	// NOTE: Any module instantiated in the module manager that is later modified
	// must be passed by reference here.
	app.mm = module.NewManager(appModules(app, appCodec, txConfig, tmLightClientModule)...)
	app.ModuleBasics = newBasicManagerFromManager(app)

	enabledSignModes := append([]sigtypes.SignMode(nil), authtx.DefaultSignModes...)
	enabledSignModes = append(enabledSignModes, sigtypes.SignMode_SIGN_MODE_TEXTUAL)

	txConfigOpts := authtx.ConfigOptions{
		EnabledSignModes:           enabledSignModes,
		TextualCoinMetadataQueryFn: txmodule.NewBankKeeperCoinMetadataQueryFn(app.BankKeeper),
	}
	txConfig, err := authtx.NewTxConfigWithOptions(
		appCodec,
		txConfigOpts,
	)
	if err != nil {
		panic(err)
	}
	app.txConfig = txConfig

	// NOTE: upgrade module is required to be prioritized
	app.mm.SetOrderPreBlockers(
		upgradetypes.ModuleName,
		authtypes.ModuleName,
		evmtypes.ModuleName,
	)
	// During begin block slashing happens after distr.BeginBlocker so that
	// there is nothing left over in the validator fee pool, so as to keep the
	// CanWithdrawInvariant invariant.
	// NOTE: staking module is required if HistoricalEntries param > 0
	// NOTE: capability module's beginblocker must come before any modules using capabilities (e.g. IBC)
	// Tell the app's module manager how to set the order of BeginBlockers, which are run at the beginning of every block.
	app.mm.SetOrderBeginBlockers(orderBeginBlockers()...)

	app.mm.SetOrderEndBlockers(orderEndBlockers()...)

	// NOTE: The genutils module must occur after staking so that pools are
	// properly initialized with tokens from genesis accounts.
	// NOTE: The genutils module must also occur after auth so that it can access the params from auth.
	// NOTE: Capability module must occur first so that it can initialize any capabilities
	// so that other modules that want to create or claim capabilities afterwards in InitChain
	// can do so safely.
	app.mm.SetOrderInitGenesis(orderInitBlockers()...)

	// Uncomment if you want to set a custom migration order here.
	// app.mm.SetOrderMigrations(custom order)

	app.configurator = module.NewConfigurator(app.appCodec, app.MsgServiceRouter(), app.GRPCQueryRouter())
	err = app.mm.RegisterServices(app.configurator)
	if err != nil {
		panic(err)
	}

	autocliv1.RegisterQueryServer(app.GRPCQueryRouter(), runtimeservices.NewAutoCLIQueryService(app.mm.Modules))

	reflectionSvc, err := runtimeservices.NewReflectionService()
	if err != nil {
		panic(err)
	}
	reflectionv1.RegisterReflectionServiceServer(app.GRPCQueryRouter(), reflectionSvc)

	// add test gRPC service for testing gRPC queries in isolation
	testdata.RegisterQueryServer(app.GRPCQueryRouter(), testdata.QueryImpl{})

	// create the simulation manager and define the order of the modules for deterministic simulations
	//
	// NOTE: this is not required apps that don't use the simulator for fuzz testing
	// transactions
	app.sm = module.NewSimulationManager(simulationModules(app, appCodec)...)

	app.sm.RegisterStoreDecoders()

	// initialize stores
	app.MountKVStores(app.GetKVStoreKey())
	app.MountObjectStores(app.GetObjectStoreKey())
	app.MountTransientStores(app.GetTransientStoreKey())
	app.MountMemoryStores(app.GetMemoryStoreKey())

	// Set the block initers
	app.SetInitChainer(app.InitChainer)
	app.SetPreBlocker(app.PreBlocker)
	app.SetBeginBlocker(app.BeginBlocker)
	app.SetEndBlocker(app.EndBlocker)

	// Set the ante handler
	maxGasWanted := cast.ToUint64(appOpts.Get(srvflags.EVMMaxTxGasWanted))
	app.setAnteHandler(app.txConfig, maxGasWanted, appOpts)

	if err := app.configureEVMMempool(appOpts, logger); err != nil {
		panic(err)
	}

	if manager := app.SnapshotManager(); manager != nil {
		err = manager.RegisterExtensions(wasmkeeper.NewWasmSnapshotter(app.CommitMultiStore(), &app.WasmKeeper))
		if err != nil {
			panic("failed to register snapshot extension: " + err.Error())
		}
	}

	app.setupUpgradeHandlers()
	app.setupUpgradeStoreLoaders()

	// At startup, after all modules have been registered, check that all prot
	// annotations are correct.
	protoFiles, err := proto.MergedRegistry()
	if err != nil {
		panic(err)
	}
	err = msgservice.ValidateProtoAnnotations(protoFiles)
	if err != nil {
		// Once we switch to using protoreflect-based antehandlers, we might
		// want to panic here instead of logging a warning.
		fmt.Fprintln(os.Stderr, err.Error())
	}

	if loadLatest {
		if err := app.LoadLatestVersion(); err != nil {
			tmos.Exit(fmt.Sprintf("failed to load latest version: %s", err))
		}

		ctx := app.NewContextLegacy(true, tmproto.Header{
			Height:  app.LastBlockHeight(),
			ChainID: app.ChainID(),
		})

		if err := app.WasmKeeper.InitializePinnedCodes(ctx); err != nil {
			tmos.Exit(fmt.Sprintf("WasmKeeper failed initialize pinned codes %s", err))
		}

		app.hydrateEVMGlobals(ctx)
	}

	vmrunner.SetRunner(bApp, txnrunner.NewDefaultRunner(txConfig.TxDecoder()))

	return app
}

// setAnteHandler sets the antehandler on the app
func (app *KiichainApp) setAnteHandler(txConfig client.TxConfig, maxGasWanted uint64, appOpts servertypes.AppOptions) {
	wasmConfig, err := wasm.ReadNodeConfig(appOpts)
	if err != nil {
		panic("error while reading wasm config: " + err.Error())
	}

	options := kiiante.HandlerOptions{
		Cdc:                    app.appCodec,
		AccountKeeper:          &app.AccountKeeper,
		BankKeeper:             app.BankKeeper,
		ExtensionOptionChecker: cosmosevmantetypes.HasDynamicFeeExtensionOption,
		EvmKeeper:              app.EVMKeeper,
		FeeAbstractionKeeper:   app.FeeAbstractionKeeper,
		FeegrantKeeper:         app.FeeGrantKeeper,
		CircuitKeeper:          &app.CircuitKeeper,
		IBCKeeper:              app.IBCKeeper,
		FeeMarketKeeper:        app.FeeMarketKeeper,
		SignModeHandler:        txConfig.SignModeHandler(),
		SigGasConsumer:         kiiante.SigVerificationGasConsumer,
		MaxTxGasWanted:         maxGasWanted,
		DynamicFeeChecker:      true,
		StakingKeeper:          app.StakingKeeper,
		TXCounterStoreService:  runtime.NewKVStoreService(app.GetKey(wasmtypes.StoreKey)),
		WasmConfig:             &wasmConfig,
		OracleKeeper:           &app.OracleKeeper,
		PendingTxListener:      app.onPendingTx,
	}
	if err := options.Validate(); err != nil {
		panic(err)
	}

	// The EVM keeper deducts fees through authante.DeductFees, which sends to
	// this package-level module name. Set it before any tx reaches the ante chain.
	authante.FeeRecipientModule = authtypes.FeeCollectorName

	app.SetAnteHandler(kiiante.NewAnteHandler(options))
}

// Appends hash to tx listener
func (app *KiichainApp) onPendingTx(hash geth.Hash) {
	for _, listener := range app.pendingTxListeners {
		listener(hash)
	}
}

// Name returns the name of the App
func (app *KiichainApp) Name() string { return app.BaseApp.Name() }

// Close stops the EVM mempool goroutines before closing the BaseApp stores.
func (app *KiichainApp) Close() error {
	var err error
	if m, ok := app.EVMMempool.(*evmmempool.Mempool); ok && m != nil {
		app.Logger().Info("Shutting down mempool")
		err = m.Close()
	}

	msg := "Application gracefully shutdown"
	err = errors.Join(err, app.BaseApp.Close())
	if err == nil {
		app.Logger().Info(msg)
	} else {
		app.Logger().Error(msg, "error", err)
	}

	return err
}

// PreBlocker application updates every pre block
func (app *KiichainApp) PreBlocker(ctx sdk.Context, _ *abci.RequestFinalizeBlock) (*sdk.ResponsePreBlock, error) {
	if ctx.ChainID() == v7_4_0.MainnetChainID {
		if ctx.BlockHeight() == v7_4_0.UpgradeHeight {
			expected := upgradetypes.Plan{
				Name:   v7_4_0.UpgradeName,
				Height: ctx.BlockHeight(),
				Info:   "emergency fund recovery post-exploit",
			}

			current, err := app.UpgradeKeeper.GetUpgradePlan(ctx)
			switch {
			case errors.Is(err, upgradetypes.ErrNoUpgradePlanFound):
				if err := app.UpgradeKeeper.ScheduleUpgrade(ctx, expected); err != nil {
					panic(fmt.Errorf("failed to schedule emergency upgrade: %w", err))
				}
			case err != nil:
				panic(fmt.Errorf("cannot read active upgrade plan: %w", err))
			case current != expected:
				panic(fmt.Errorf("unexpected active upgrade plan: %+v", current))
			}
		} else if ctx.BlockHeight() > v7_4_0.UpgradeHeight {
			app.assertEmergencyRecoveryApplied(ctx)
		}
	}
	if ctx.ChainID() == v8_0_4.MainnetChainID && v8_0_4.UpgradeHeight > 0 && ctx.BlockHeight() == v8_0_4.UpgradeHeight {
		app.scheduleEmergencyUpgrade(ctx, upgradetypes.Plan{
			Name:   v8_0_4.UpgradeName,
			Height: ctx.BlockHeight(),
			Info:   "disable ICS20 precompile",
		})
	}
	return app.mm.PreBlock(ctx)
}

// scheduleEmergencyUpgrade schedules a Plan for the current height so x/upgrade's
// own PreBlocker applies it in this same block, without a governance vote.
func (app *KiichainApp) scheduleEmergencyUpgrade(ctx sdk.Context, expected upgradetypes.Plan) {
	current, err := app.UpgradeKeeper.GetUpgradePlan(ctx)
	switch {
	case errors.Is(err, upgradetypes.ErrNoUpgradePlanFound):
		if err := app.UpgradeKeeper.ScheduleUpgrade(ctx, expected); err != nil {
			panic(fmt.Errorf("failed to schedule emergency upgrade %s: %w", expected.Name, err))
		}
	case err != nil:
		panic(fmt.Errorf("cannot read active upgrade plan: %w", err))
	case current != expected:
		panic(fmt.Errorf("unexpected active upgrade plan: %+v", current))
	}
}

// assertEmergencyRecoveryApplied refuses to let this node keep processing
// mainnet blocks past UpgradeHeight unless the v7.4.0 recovery genuinely ran
// at that exact height and the incident address restriction is active.
func (app *KiichainApp) assertEmergencyRecoveryApplied(ctx sdk.Context) {
	doneHeight, err := app.UpgradeKeeper.GetDoneHeight(ctx, v7_4_0.UpgradeName)
	if err != nil {
		panic(fmt.Errorf("cannot verify emergency recovery: %w", err))
	}
	if doneHeight != v7_4_0.UpgradeHeight {
		panic(fmt.Errorf("emergency recovery missing: expected done at height %d, got %d", v7_4_0.UpgradeHeight, doneHeight))
	}

	if !blockedaddrs.IsEnabled(ctx, app.GetKey(banktypes.StoreKey)) {
		panic(errors.New("emergency recovery incomplete: incident address restriction is not enabled"))
	}
}

// BeginBlocker application updates every begin block
func (app *KiichainApp) BeginBlocker(ctx sdk.Context) (sdk.BeginBlock, error) {
	return app.mm.BeginBlock(ctx)
}

// EndBlocker application updates every end block
func (app *KiichainApp) EndBlocker(ctx sdk.Context) (sdk.EndBlock, error) {
	return app.mm.EndBlock(ctx)
}

// InitChainer application update at chain initialization
func (app *KiichainApp) InitChainer(ctx sdk.Context, req *abci.RequestInitChain) (*abci.ResponseInitChain, error) {
	var genesisState GenesisState
	if err := tmjson.Unmarshal(req.AppStateBytes, &genesisState); err != nil {
		panic(err)
	}

	if err := app.UpgradeKeeper.SetModuleVersionMap(ctx, app.mm.GetVersionMap()); err != nil {
		panic(err)
	}

	response, err := app.mm.InitGenesis(ctx, app.appCodec, genesisState)
	if err != nil {
		panic(err)
	}

	return response, nil
}

// LoadHeight loads a particular height
func (app *KiichainApp) LoadHeight(height int64) error {
	return app.LoadVersion(height)
}

// ModuleAccountAddrs returns all the app's module account addresses.
func (app *KiichainApp) ModuleAccountAddrs() map[string]bool {
	modAccAddrs := make(map[string]bool)
	for acc := range maccPerms {
		modAccAddrs[authtypes.NewModuleAddress(acc).String()] = true
	}

	return modAccAddrs
}

// BlockedAccountAddrs returns all the app's blocked module account
// addresses plus the incident addresses, so they are rejected anywhere the
// bank BlockedAddr set is checked (e.g. as a distribution withdraw address).
// The rewards module account is not blocked: it is funded by a bank send.
func (app *KiichainApp) BlockedAccountAddrs(modAccAddrs map[string]bool) map[string]bool {
	blockedAddrs := make(map[string]bool, len(modAccAddrs)+len(blockedaddrs.AttackerAddrs))
	for addr, blocked := range modAccAddrs {
		blockedAddrs[addr] = blocked
	}
	delete(blockedAddrs, authtypes.NewModuleAddress(rewardstypes.ModuleName).String())
	for addr := range blockedaddrs.AttackerAddrs {
		blockedAddrs[addr] = true
	}
	return blockedAddrs
}

// LegacyAmino returns KiichainApp's amino codec.
//
// NOTE: This is solely to be used for testing purposes as it may be desirable
// for modules to register their own custom testing types.
func (app *KiichainApp) LegacyAmino() *codec.LegacyAmino {
	return app.legacyAmino
}

// AppCodec returns KiichainApp's app codec.
//
// NOTE: This is solely to be used for testing purposes as it may be desirable
// for modules to register their own custom testing types.
func (app *KiichainApp) AppCodec() codec.Codec {
	return app.appCodec
}

// InterfaceRegistry returns KiichainApp's InterfaceRegistry
func (app *KiichainApp) InterfaceRegistry() types.InterfaceRegistry {
	return app.interfaceRegistry
}

// SimulationManager implements the SimulationApp interface
func (app *KiichainApp) SimulationManager() *module.SimulationManager {
	return app.sm
}

// RegisterAPIRoutes registers all application module routes with the provided
// API server.
func (app *KiichainApp) RegisterAPIRoutes(apiSvr *api.Server, apiConfig config.APIConfig) {
	clientCtx := apiSvr.ClientCtx
	// Register new tx routes from grpc-gateway.
	authtx.RegisterGRPCGatewayRoutes(clientCtx, apiSvr.GRPCGatewayRouter)
	// Register new tendermint queries routes from grpc-gateway.
	cmtservice.RegisterGRPCGatewayRoutes(clientCtx, apiSvr.GRPCGatewayRouter)

	// Register legacy and grpc-gateway routes for all modules.
	app.ModuleBasics.RegisterGRPCGatewayRoutes(clientCtx, apiSvr.GRPCGatewayRouter)

	// Register nodeservice grpc-gateway routes.
	nodeservice.RegisterGRPCGatewayRoutes(clientCtx, apiSvr.GRPCGatewayRouter)

	// register swagger API from root so that other applications can override easily
	if err := registerSwaggerAPI(apiSvr.ClientCtx, apiSvr.Router, apiConfig.Swagger); err != nil {
		panic(err)
	}
}

// RegisterNodeService allows query minimum-gas-prices in app.toml
func (app *KiichainApp) RegisterNodeService(clientCtx client.Context, cfg config.Config) {
	nodeservice.RegisterNodeService(clientCtx, app.GRPCQueryRouter(), cfg, func() int64 {
		return app.CommitMultiStore().EarliestVersion()
	})
}

// RegisterTxService implements the Application.RegisterTxService method.
func (app *KiichainApp) RegisterTxService(clientCtx client.Context) {
	authtx.RegisterTxService(app.GRPCQueryRouter(), clientCtx, app.Simulate, app.interfaceRegistry)
}

// RegisterTendermintService implements the Application.RegisterTendermintService method.
func (app *KiichainApp) RegisterTendermintService(clientCtx client.Context) {
	cmtservice.RegisterTendermintService(
		clientCtx,
		app.GRPCQueryRouter(),
		app.interfaceRegistry,
		app.Query,
	)
}

// configure store loader that checks if version == upgradeHeight and applies store upgrades
func (app *KiichainApp) setupUpgradeStoreLoaders() {
	upgradeInfo, err := app.UpgradeKeeper.ReadUpgradeInfoFromDisk()
	if err != nil {
		panic(fmt.Sprintf("failed to read upgrade info from disk %s", err))
	}

	if app.UpgradeKeeper.IsSkipHeight(upgradeInfo.Height) {
		return
	}

	for _, upgrade := range Upgrades {
		upgrade := upgrade
		if upgradeInfo.Name == upgrade.UpgradeName {
			storeUpgrades := upgrade.StoreUpgrades
			app.SetStoreLoader(upgradetypes.UpgradeStoreLoader(upgradeInfo.Height, &storeUpgrades))
		}
	}
}

func (app *KiichainApp) setupUpgradeHandlers() {
	for _, upgrade := range Upgrades {
		app.UpgradeKeeper.SetUpgradeHandler(
			upgrade.UpgradeName,
			upgrade.CreateUpgradeHandler(
				app.mm,
				app.configurator,
				&app.AppKeepers,
			),
		)
	}
}

// registerSwaggerAPI provides a common function which registers swagger route with API Server
func registerSwaggerAPI(_ client.Context, rtr *mux.Router, swaggerEnabled bool) error {
	if !swaggerEnabled {
		return nil
	}

	root, err := fs.Sub(docs.SwaggerUI, "swagger-ui")
	if err != nil {
		return err
	}

	staticServer := http.FileServer(http.FS(root))
	rtr.PathPrefix("/swagger/").Handler(http.StripPrefix("/swagger/", staticServer))

	return nil
}

func (app *KiichainApp) OnTxSucceeded(_ sdk.Context, _, _ string, _ []byte, _ []byte) {
}

func (app *KiichainApp) OnTxFailed(_ sdk.Context, _, _ string, _ []byte, _ []byte) {
}

// AutoCliOpts returns the autocli options for the app.
func (app *KiichainApp) AutoCliOpts() autocli.AppOptions {
	modules := make(map[string]appmodule.AppModule, 0)
	for _, m := range app.mm.Modules {
		if moduleWithName, ok := m.(module.HasName); ok {
			moduleName := moduleWithName.Name()
			if appModule, ok := moduleWithName.(appmodule.AppModule); ok {
				modules[moduleName] = appModule
			}
		}
	}

	return autocli.AppOptions{
		Modules:               modules,
		AddressCodec:          authcodec.NewBech32Codec(sdk.GetConfig().GetBech32AccountAddrPrefix()),
		ValidatorAddressCodec: authcodec.NewBech32Codec(sdk.GetConfig().GetBech32ValidatorAddrPrefix()),
		ConsensusAddressCodec: authcodec.NewBech32Codec(sdk.GetConfig().GetBech32ConsensusAddrPrefix()),
	}
}

// TestingApp functions

// GetBaseApp implements the TestingApp interface.
func (app *KiichainApp) GetBaseApp() *baseapp.BaseApp {
	return app.BaseApp
}

// GetTxConfig implements the TestingApp interface.
func (app *KiichainApp) GetTxConfig() client.TxConfig {
	return app.txConfig
}

// GetTestGovKeeper implements the TestingApp interface.
func (app *KiichainApp) GetTestGovKeeper() *govkeeper.Keeper {
	return app.GovKeeper
}

// EmptyAppOptions is a stub implementing AppOptions
type EmptyAppOptions struct{}

// EmptyWasmOptions is a stub implementing Wasmkeeper Option
var EmptyWasmOptions []wasmkeeper.Option

// Get implements AppOptions
func (ao EmptyAppOptions) Get(_ string) interface{} {
	return nil
}

// SetClientCtx sets the client ctx
func (app *KiichainApp) SetClientCtx(clientCtx client.Context) {
	app.clientCtx = clientCtx
}

// RegisterPendingTxListener is used by json-rpc server to listen to pending transactions callback.
func (app *KiichainApp) RegisterPendingTxListener(listener func(geth.Hash)) {
	app.pendingTxListeners = append(app.pendingTxListeners, listener)
}
