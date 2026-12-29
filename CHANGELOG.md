# CHANGELOG

## Unreleased

### Added

- Replace timed linear `ReleaseSchedule` emissions in `x/rewards` with continuous inflation-based utility rewards driven by bonded ratio: `inflation = clamp((1 - bonded/goal) × rate_change × bonded, min, max)`, amount = `inflation × supply_base / blocks_per_year`, capped at the rewards module account bank balance (a short balance pays only what is there; an empty balance skips the block). Adds staking `BondedRatio` dependency and gov params `goal_bonded`, `inflation_min`, `inflation_max`, `inflation_rate_change` (default `0.13`), `blocks_per_year` (default `15778800` for 2s blocks), and `supply_base` (default `0` disables emissions; notional emission scale, not chain total supply). Fund the module with a bank send to its account, then enable via gov `MsgUpdateParams`. Proto package is `kiichain.rewards.v1`; mainnet `v1beta1` types stay registered. Bumps the x/rewards consensus version from 1 to 2 with a store migration that drops the `ReleaseSchedule` state and backfills the inflation params
- Emit `update_params` and `reward_distributed` events from x/rewards (`reward_distributed` includes `inflation_rate` and `bonded_ratio`)
- Add x/rewards v2 E2E coverage: default params keep emissions off, a funded pool does not emit while `supply_base` is `0`, each emitting block's `reward_distributed` event matches the curve for the live params and bonded ratio and the pool/`total_released` change by exactly that amount, setting `supply_base` back to `0` stops emissions with funds kept in the pool, and the legacy `v1beta1` reward-pool query reports the module balance. The REST regression test now covers the `v1` rewards endpoints alongside the legacy `v1beta1` ones
- Add E2E coverage for the rate-limiting pending-packet fix: a packet sent before `MsgUpdateRateLimit`, or before `MsgRemoveRateLimit` and a new `MsgAddRateLimit`, times out after the change and must leave the new quota's outflow unchanged. The E2E workflow now runs the IBC tests (Hermes, packet-forward-middleware, rate-limiting) on pull requests, and its job timeout goes from 30 to 45 minutes
- Add a `v9.0.0` upgrade that runs the module migrations for the cosmos/evm v0.8.1, cosmos-sdk v0.55, CometBFT v0.40, ibc-go v11.3, and wasmd v0.80 bumps (auth 5 → 7, staking 5 → 6, feegrant 2 → 3), including the x/rewards v1 → v2 and rate-limiting v1 → v2 migrations. Its store upgrade deletes the `params` store. It sets the new staking `key_rotation_fee` to 1 KII (`1000000000000000000akii`) instead of the migration default of `1000000akii`

### Changed

- `kiichaind` switches the loaded CometBFT config to `mempool.type = "app"` at startup when the EVM mempool is enabled and `config.toml` has another type, and logs a warning. Nodes upgrading from v8 (whose `config.toml` must keep `"flood"`, as v8 rejects `"app"`) no longer need a `config.toml` edit at the `v9.0.0` halt; the file is left unchanged
- Disable vesting account creation at the `x/auth/vesting` Msg service, which now rejects `MsgCreateVestingAccount`, `MsgCreatePeriodicVestingAccount`, and `MsgCreatePermanentLockedAccount`. The ante handler only rejects them in txs and inside `authz.MsgExec`, so messages dispatched after it (gov proposals, ICA host txs, wasm contract messages, and `authz.MsgExec` sent by any of those) could still create them
- Skip the Ethereum signature check in the fee-abstraction EVM `MonoDecorator` when `ctx.IsSigverifyTx()` is false, and memoize it in the incarnation cache otherwise, matching `verifyEthSigCached` in the cosmos/evm v0.8 decorator
- Add the `key_rotation_fee_pool` module account (burner), which the cosmos-sdk v0.55 `x/staking` keeper requires for consensus key rotation fees
- Send tokens slashed from validators, unbonding delegations, and redelegations to the community pool instead of burning them, so slashing no longer reduces total supply. Each redirected slash emits a `slash_to_community_pool` event (`pool`, `amount`) in place of the bank `burn` event

### Removed

- Remove `x/params`, which cosmos-sdk v0.55 deletes: the `ParamsKeeper`, the `params` store, the legacy v1beta1 `ParameterChangeProposal` gov route and its CLI, and the subspace arguments of the module constructors (including the vendored packet-forward-middleware and rate-limiting). No mainnet proposal uses `ParameterChangeProposal`
- Remove `SIGN_MODE_TEXTUAL` from the app and CLI tx configs, which cosmos-sdk v0.55 deletes
- The gov v1beta1 queries (gRPC `cosmos.gov.v1beta1.Query` and REST `/cosmos/gov/v1beta1/*`) are no longer served, because cosmos-sdk v0.55 stops registering their query server; REST returns 501. Use `/cosmos/gov/v1/*`. v1beta1 gov transactions still work
- Remove `ReleaseSchedule`, `MsgChangeSchedule`, and the release-schedule query/CLI from `x/rewards`; emissions are continuous while `supply_base > 0` and the pool has funds (`total_released` lives on `RewardPool`)

### Docs

- Rewrite the `x/rewards` README for inflation-based emissions: emission formula and curve shape, params and validation, begin-block steps, module account address, funding in `token_denom`, enable/disable governance proposals, queries, events, the legacy `v1beta1` API, and the v1 → v2 migration
- Add operator instructions for the `v9.0.0` upgrade, including the automatic `mempool.type = "app"` switch and the `config.toml` follow-up
- Document the vendored `third_party` IBC middleware sources and local patches

### Fixed

- Set `compat_mode = '0.37'` in the E2E Hermes config: Hermes 1.10 rejects the version CometBFT 0.39+ reports, so the relayer container exited during bootstrap and the E2E suite failed whenever the IBC tests ran. The suite now fails with the relayer's output if its container stops during setup
- Clear the pending send and receive packet markers in rate-limiting `AddRateLimit` and `UpdateRateLimit` by ending both with `ResetRateLimit`, so a late timeout or error acknowledgement of a packet counted under an earlier quota no longer changes the flow of the new one
- Run the ante handlers in PrepareProposal (drop `NoCheckProposalTxVerifier`) so expired timeout txs are dropped from proposals (GHSA-w34r-rx2v-f69q)
- Hydrate the EVM globals at startup through the `x/vm` module registered in the module manager, so it shares the module's `sync.Once` with `PreBlock`. A second module instance configured the EVM twice and panicked (`duplicate activation`) on every restart above height 1

### Dependencies

- Migrate onto cosmos/evm v0.8.1 following the [v0.6.x to v0.7.0](https://github.com/cosmos/evm/blob/v0.7.3/docs/migrations/v0.6.x_to_v0.7.0.md) and v0.7.x to v0.8.0 migration guides: Go 1.26.12, cosmos-sdk v0.55.2, cometbft v0.40.1, ibc-go v11.3.0, wasmd v0.80.0 (wasmvm stays at v3.0.10; the Docker builder and `goreleaser-cross` images move to Go 1.26, and the release targets download the go.mod toolchain and switch to it once in the release image with a writable module cache, so the read-only release container finds it ready, because `goreleaser-cross` stops at 1.26.10), go-ethereum `v1.17.2-cosmos-0`, Krakatoa mempool, sequential execution (BlockSTM left off), precisebank removed, fee-abstraction refunds kept. `kiichaind init` sets `mempool.type = "app"` because Krakatoa rejects the CometBFT `"flood"` default
- [EVM](https://github.com/KiiChain/evm) fork bump from `v0.6.7-fork.1` to `v0.8.1-fork.1` (from the private `KiiChain/evm-private`): cosmos/evm `v0.8.0` with the Kii fee-refund and non-base account patches.

## v8.0.6

- Register the `v8.0.6` upgrade handler, which runs pending module migrations

## v8.0.5

- Bump Cosmos SDK to `v0.53.9`, CometBFT to `v0.38.27`, wasmd to `v0.61.17` and wasmvm to `v3.0.10`

## v8.0.4

- Add the `v8.0.4` emergency upgrade, which removes the ICS20 precompile (`0x0000000000000000000000000000000000000802`) from the `x/vm` active static precompiles.

## v8.0.3

### Added

- Register the `v8.0.3` upgrade handler, which runs pending module migrations. It needs no store upgrades: the EVM fixes only add a prefix to the existing `x/vm` transient store

### Fixed

- Record the verified sender with `SetAnteVerifiedSender` in the fee-abstraction EVM `MonoDecorator`, as required by the Cosmos EVM v0.6.6 migration: the `MsgEthereumTx` handler now only executes a tx the EVM ante handler verified (GHSA-rr88-2jvc-fqwm)
- Reject Ethereum txs whose Cosmos envelope is not the canonical encoding of the signed `MsgEthereumTx` in the fee-abstraction EVM `MonoDecorator`, matching the upstream decorator (GHSA-vpqf-rvwx-h9gr)

### Dependencies

- Point the `github.com/cosmos/evm` replace at the public [KiiChain/evm](https://github.com/KiiChain/evm) `v0.6.6-fork.1` instead of the private `KiiChain/evm-private` mirror
- [EVM](https://github.com/KiiChain/evm) fork bump from `v0.6.4-fork.1` to `v0.6.6-fork.1`, applied via the coordinated `v8.0.3` upgrade: the December 2026 Cosmos EVM security fixes (cosmos/evm v0.6.5 and v0.6.6). State-breaking: it activates the Osaka EVM rules (EIP-7825 caps an EVM tx gas limit at 16,777,216, MODEXP follows EIP-7823/EIP-7883), replaces the RIP-7212 `p256` precompile with go-ethereum's native `P256VERIFY` at the same `0x100` address, caps the logs an EVM message can retain, and disables caller-supplied JavaScript tracers in trace queries unless `json-rpc.enable-custom-js-tracers` is set

## v8.0.2 - 2026-10-28

### Added

- Register the `v8.0.2` upgrade handler, which runs pending module migrations

### Dependencies

- [EVM](https://github.com/KiiChain/evm) fork bump from `v0.6.2-fork.2` to `v0.6.4-fork.1`, applied via the coordinated `v8.0.2` upgrade

### CI

- Skip darwin targets by default in the Makefile and GoReleaser builds so release builds are reproducible

## v8.0.1 - 2026-10-21

### Added

- Register the `v8.0.1` upgrade handler, which runs pending module migrations

### Fixed

- Add the incident addresses to the bank `BlockedAddr` set so they cannot be used as distribution withdraw addresses. A reward payout to an incident address inside a block hook (e.g. a slash unbonding a redelegation) failed `BeginBlocker` and halted the chain
- Charge the SDK gas meter for the EVM execution performed by the CosmWasm `eth_call` query (`HandleEthCall`), including calls that revert or run out of gas, so contracts can no longer trigger unmetered EVM work

### Dependencies

- Bump `github.com/cosmos/cosmos-sdk` from `v0.53.6` to `v0.53.8` (and CometBFT from `v0.38.21` to `v0.38.23`): distribution rewards withdrawn inside block hooks now fall back to the delegator or the community pool when the withdraw address is blocked, instead of failing the block

### Docs

- Update `SECURITY.md` ([#390](https://github.com/KiiChain/kiichain/pull/390))

### CI

- Free unused preinstalled toolchains on the E2E runner before the Docker builds so the job does not run out of disk
- Raise the `make lint` golangci-lint timeout from 10m to 30m so it completes on smaller CI runners

## v8.0.0 - 2026-10-07

### Added

- Wire the Cosmos SDK `x/circuit` module (store, keeper, ante decorator, BaseApp circuit breaker) and add a `v8.0.0` upgrade that introduces the circuit store
- Enforce tripped circuit message type URLs on EVM precompile calls (staking, distribution, gov, slashing, and ICS20 `MsgTransfer`) so those paths cannot bypass ante/BaseApp checks

### Fixed

- Register the go-ethereum native and js tracers in `kiichaind` so `debug_traceTransaction` can resolve `callTracer` and the other named tracers

### Dependencies

- [EVM](https://github.com/KiiChain/evm) fork bump from `v0.6.1-fork.1` to [v0.6.2-fork.2](https://github.com/KiiChain/evm/releases/tag/v0.6.2-fork.2): August 2026 security backports (StateDB overflow/underflow guards, commit atomicity, `IsBaseAccountOrEmpty`, ERC20/IBC ack alignment)

### Docs

- Add validator instructions for the v7.4.0 off-chain mainnet upgrade ([#382](https://github.com/KiiChain/kiichain/pull/382))

## v7.4.2

### Dependencies

- Bump CosmWasm to public [wasmd v0.61.15](https://github.com/CosmWasm/wasmd/releases/tag/v0.61.15) and [wasmvm v3.0.8](https://github.com/CosmWasm/wasmvm/releases/tag/v3.0.8)

### Added

- Register the `v7.4.2` upgrade handler, which runs pending module migrations

## v7.4.1

### Fixed

- Build static binaries as PIE (`-buildmode=pie` and `-static-pie`)

## v7.4.0

### Fixed

- Reject `MsgCreateVestingAccount`, `MsgCreatePeriodicVestingAccount`, and `MsgCreatePermanentLockedAccount` in the Cosmos ante (top-level and nested in `authz.MsgExec`) so new vesting / locked accounts cannot be opened after the v7.4.0 upgrade
- Enable a bank `SendRestriction` for the 22 Aug 2026 incident addresses in the `v7.4.0` upgrade (after fund recovery) so Cosmos, precompile, and EVM native transfers cannot send from or to them after the upgrade height

## v7.3.1 - 2026-08-06

### Fixed

- Keep the gov module account on the bank blocked list so EVM BalanceHandler does not mirror gov deposits into StateDB (fixes Safe → gov precompile `deposit` failing on commit with `unauthorized`) ([#368](https://github.com/KiiChain/kiichain/pull/368))

## v7.3.0 - 2026-07-28

### Dependencies

- [EVM](https://github.com/KiiChain/evm) fork from v0.6.0-fork.1 to [v0.6.0-fork.2](https://github.com/KiiChain/evm/releases/tag/v0.6.0-fork.2): bounded internal EVM call gas limit, EVM fee refunds, distribution precompile 32-byte withdraw fix, and CosmWasm EVM query undercharge fix
- [EVM](https://github.com/KiiChain/evm) fork bump from `v0.6.0-fork.2` to [v0.6.1-fork.1](https://github.com/KiiChain/evm/releases/tag/v0.6.1-fork.1), applied via the coordinated `v7.3.0` upgrade: the July 2026 Cosmos EVM hotfix (precompile gas accounting alignment and StateDB locked-balance snapshotting), published upstream as [cosmos/evm v0.6.1](https://github.com/cosmos/evm/releases/tag/v0.6.1)

### Fixed

- Close an expedited-governance whitelist bypass in `GovExpeditedProposalsDecorator` where the check only inspected top-level messages: a non-whitelisted `MsgSubmitProposal` wrapped in `authz.MsgExec` could enter the expedited voting path. The decorator now recurses into `authz.MsgExec` (including nested execs) and applies the expedited whitelist validation to wrapped proposals ([#353](https://github.com/KiiChain/kiichain/pull/353))
- Compute the oracle ballot `StandardDeviation` as a stake-weighted variance (weight each squared deviation by the vote's power and divide by total voting power) instead of an unweighted average divided by the vote count, aligning the reward-band width with the stake-weighted median and preventing a group of low-stake validators from inflating the deviation to widen the accepted vote window ([#354](https://github.com/KiiChain/kiichain/pull/354))
- Close an oracle slashing bypass in the `EndBlocker` where validators were scored against the post-filtered `voteTargets` map: a denom that received votes but was pushed below the vote threshold (e.g. by a coordinated group abstaining) was dropped from the scoring denominator, letting the abstainers avoid miss penalties. Participation is now scored against the configured targets that received votes (passing targets plus below-threshold targets), crediting validators that voted on a below-threshold target while counting abstention on it as a miss; targets that received no votes at all are still excluded so a legitimately unpriceable denom cannot mass-slash the validator set ([#352](https://github.com/KiiChain/kiichain/pull/352))
- Allow EIP-7702 delegated EOAs to send direct EVM transactions by exempting delegation-designator code from the externally-owned-account-only check in `VerifyIfAccountExists`, so accounts that delegate via `SetCodeTx` can still manage (and revoke) their own delegation without a sponsored transaction ([#350](https://github.com/KiiChain/kiichain/pull/350))
- Remove the forced minimum 1-unit-per-block reward release in `CalculateReward` and skip (instead of deactivating) sub-unit blocks in the rewards `BeginBlocker`, so the proportional share accumulates and the pool follows the configured schedule independent of block time ([#347](https://github.com/KiiChain/kiichain/pull/347))
- Reject `MsgEthereumTx` from being dispatched through the authz keeper (including when nested inside `authz.MsgExec`), closing an EVM ante bypass on message-router execution paths that skip the ante handler ([#342](https://github.com/KiiChain/kiichain/pull/342))
- Fix feegrant denomination bypass in the cosmos fee ante handler by converting the fee before consuming the grant, so `UseGrantedFees` is checked against the same coins later deducted ([#343](https://github.com/KiiChain/kiichain/pull/343))
- Bound tokenfactory denom metadata size (`MaxDenomMetadataSize`) in `MsgSetDenomMetadata.ValidateBasic` and `msgServer.SetDenomMetadata` to prevent oversized metadata rewrites from forcing unbounded native store writes ([#341](https://github.com/KiiChain/kiichain/pull/341))
- Fix native token supply inflation from the stateful precompiles by wrapping the account address codec (`evmAddressCodec`) to reject non-20-byte accounts at decode time ([#340](https://github.com/KiiChain/kiichain/pull/340))
- Close governance vote minimum-stake bypass in `GovVoteDecorator` by enforcing the stake check on `MsgVoteWeighted` and recursing into nested `authz.MsgExec` messages ([#344](https://github.com/KiiChain/kiichain/pull/344))
- Prevent a chain halt in the rewards `BeginBlocker` by routing `SendCoinsFromModuleToModule` failures through `haltSchedule` instead of returning a fatal error ([#346](https://github.com/KiiChain/kiichain/pull/346))
- Add a `ValidateModuleAccounting` check (rewards module bank balance must cover the `CommunityPool`) and run it at genesis
- Fix CosmWasm EVM query path repeatable undercharged EVM execution ([#345](https://github.com/KiiChain/kiichain/pull/345))

## v7.2.0 - 2026-04-16

### Added

- Emit `update_params`, `fund_pool`, `change_schedule`, and `reward_distributed` events from x/rewards
- Emit `update_params` and `set_denom_metadata` events from tokenfactory
- Emit `update_params`, `update_fee_tokens`, `module_disabled` and `token_disabled` events on fee abstraction
- Emit `update_params` event on oracle module

### Fixed

- Refactor `PerformSetMetadata` in wasmbinding to delegate to `msgServer.SetDenomMetadata`, ensuring the `EnableSetMetadata` capability check is enforced ([#329](https://github.com/KiiChain/kiichain/pull/329))
- Ensure that `UpdateTokenMetadata.Decimals` matches the ERC20 or bank records ([#325](https://github.com/KiiChain/kiichain/pull/325))
- Fixed odd validation on tokenfactory change admin that blocked removing admin from the token ([#324](https://github.com/KiiChain/kiichain/pull/324))
- Fix division-by-zero chain halt in `CalculateReward` caused by sub-second schedule durations; replace `Seconds()` truncation with `Nanoseconds()` precision and release full remaining reward when `EndTime <= LastReleaseTime` ([#267](https://github.com/KiiChain/kiichain/issues/267))
- Add denom string length validation (max 128 bytes) to oracle precompile and query server to prevent memory exhaustion via oversized inputs
- Add result limits to oracle list queries (ExchangeRates, Actives, VoteTargets capped at 1000; PriceSnapshotHistory capped at 500) to prevent unbounded iteration
- Fix NewClaim constructor assigning power to Weight field instead of the weight parameter (x/oracle/types/ballot.go)
- Enforce community pool has sufficient balance before distributing rewards, returning an error instead of panicking on accounting divergence
- Apply whitelist bank denoms on oracle genesis so validators can submit votes from block 0
- Disable fee abstraction when base token price is 0 to prevent incorrect fee conversions
- Ensure native oracle denoms are always on whitelist and registered as vote targets when updating fee abstraction params
- Validate rewards baseDenom using sdk.ValidateDenom to enforce proper denom format (min 3 chars, valid characters, no leading digits)
- Ensure feeTokens is not nil at genesis
- Ensure feeTokenMetadata initial prices after updateFeeTokenMetadata is picked up from oracle
- Use `DecCoins.Validate()` on `RewardPool.ValidateGenesis` to catch malformed denom formats, duplicate denoms, bad ordering ([#323](https://github.com/KiiChain/kiichain/pull/323))
- Enforce denom consistency in `GenesisState.Validate` with `Params.TokenDenom`
- Limited tokenfactory queries, removing denial of service possibility ([#328](https://github.com/KiiChain/kiichain/pull/328))
- Indexed admins to reduce query space on tokenfactory denom queries ([#328](https://github.com/KiiChain/kiichain/pull/328))

### Removed

- Removed price field input in updateTokenMetadata request

## v7.1.0-mainnet - 2026-03-13

### Fixed

- Merged v7.0.0 and v7.1.0 in one upgrade for mainnet

## v7.1.0 - 2026-03-10

### Dependencies

- [EVM](https://github.com/cosmos/evm) from v0.5.1 to [v0.6.0](https://github.com/cosmos/evm/releases/tag/v0.6.0)

### Added

- Re enabled jailing on oracle module
- Re enabled ICS precompile

### Fixed

- Fixed misbehaviors on oracle module slashing

## v7.0.1 - 2026-02-11

### Fixed

- Pick evm-chain-id from genesis instead of config / flag

## v7.0.0 - 2026-02-03

## Removed

- Stripped out wasmd precompile

## v7.0.0 - 2026-02-03

## Dependencies

- Bump Go version from 1.23 to 1.24
- Bump [EVM](https://github.com/cosmos/evm) from v0.4.2 to [v0.5.1](https://github.com/cosmos/evm/releases/tag/v0.5.1)
- Bump [cosmos go-ethereum](github.com/cosmos/go-ethereum) to [v1.16.2](https://github.com/cosmos/go-ethereum/releases/tag/v1.16.2-cosmos-1)
- Bump golang crypto from 0.41.0 to 0.45.0
- Bump ulikunitz/xz from 0.5.11 to 0.5.14
- Bump opencontainers/runc from 1.1.14 to 1.2.8
- Bump Hashicorp/go-better to from v1.7.8 to v1.7.9
- Bump docker from 27.1.1 to 28.0.0
- Bump tendermint from v0.38.19 to v0.38.21

## Added

- Added telemetry for reward distribution

## Removed

- Removed dead code related to no gas consumption
- Removed ICS precompile

## Fixed

- Fix tokenfactory mintTo to check blocked address before minting ([#258](https://github.com/KiiChain/kiichain/issues/258))
- Return error instead of nil in RemoveExcessFeeds to properly propagate storage errors
- Fixed oracle module ConsensusVersion constant not being used ([#256](https://github.com/KiiChain/kiichain/issues/256))
- Fix oracle weighted median threshold to require >50% instead of >=50% for majority
- Make ERC20 fee conversion rounding explicit by always rounding up to avoid underpayment
- Handle ValAddressFromBech32 error in oracle EndBlocker [#234](https://github.com/KiiChain/kiichain/issues/234)
- Fix wrong nil check in ValidateFeeder function ([#250](https://github.com/KiiChain/kiichain/issues/250))
- Handle ignored error from TotalBondedTokens in pickReferenceDenom [#230](https://github.com/KiiChain/kiichain/issues/230)
- Handle error in pickReferenceDenom instead of panic to prevent consensus failure [#203](https://github.com/KiiChain/kiichain/issues/203)

- Fixed EVM mempool public nodes broadcast bug
- Fixed Ledger failure on linux nano
- Fixed ledger usage of default chain ID
- Remove references to time.Now() on release schedule validation
- Fix Oracle precompile ParseGetTwapsArgs missing validation for lookbackPeriod [#204](https://github.com/KiiChain/kiichain/issues/204)
- Remove unsafe math.Sqrt usage in oracle ballot standard deviation calculation
- Remove panic on oracle slash logic when validator is not found
- Updated swagger files to match current project

## v6.0.0 - 2025-11-25

## Added

- Cosmos EVM integrations tests added to the repo
- Added logs and telemetry for reentrance detection in wasmd precompile
- Add further validations to Wasm Oracle query bindings
- Moves Wasmd reentrance lock to the core of the wasmd contract to avoid reentrance attacks on queries and instantiations
- Added EVM mempool

## Removed

- Removed IBC precompile since ICS20 precompile also handles IBC transfers.
- Removed fallback native price param on the fee abstraction module. Instead of using hardcoded price, the module disables itself when price is lacking.
- Removed previous upgrades from main branch.

## DEPENDENCIES

- Bump [EVM](github.com/cosmos/evm) to [v0.4.2](https://github.com/cosmos/evm/releases/tag/v0.4.2)

## Fixed

- Fix IBC unsafe log as reported on issue [#143](https://github.com/KiiChain/kiichain/issues/143)
- Fix wasmd precompile bad input handling for coins [#147](https://github.com/KiiChain/kiichain/issues/147)
- Fix Oracle module ante decorator to allow first vote and install oracle ante handlers
- Fix IBC validation of negative numbers happens a bit early [#144](https://github.com/KiiChain/kiichain/issues/144)
- Fix incorrect error passing on tokenfactory wasmbinding
- Fix blocked address checked after minting in wasmbinding tokenfactory
- Fix account balance information being stale on fee abstraction's cosmos' ante

### Documentation

- Add further docs related to the reentrance key creation

## v5.1.0 — 2025-10-15

### Fixes

- Fix wasmd precompile against reentrance attacks

## v5.0.0 — 2025-09-26

- Swapped default micro oracle coins to their normal denom
- Correct some doc strings mentioning mint module

## DEPENDENCIES

- Bump [cosmos-sdk](https://github.com/cosmos/cosmos-sdk) to [v0.53.4](https://github.com/cosmos/cosmos-sdk/releases/tag/v0.53.4)
- Bump [Wasmd](https://github.com/CosmWasm/wasmd) to [v0.61.2](https://github.com/CosmWasm/wasmd/releases/tag/v0.61.2)
- Bump [EVM](github.com/cosmos/evm) to [v0.4.1](https://github.com/cosmos/evm/releases/tag/v0.4.1)
- Bump [IBC-go](https://github.com/cosmos/ibc-go/) to [v10.3.0](https://github.com/cosmos/ibc-go/releases/tag/v10.3.0)
- Removed crisis module

### Fixes

- Add missing address validation in `GetTokenfactoryDenomsByCreator` query to prevent potential crashes with malformed addresses
- Override EVM chain ID if default
- Change evm chain coin info mapping to always default

## v4.0.0 — 2025-08-06

### Added

- Add the fee abstraction module to the chain

## v3.0.0 — 2025-07-01

No changes were made since the release candidate.

## v3.0.0-rc1 -- 2025-06-25

### Added

- Add the oracle module to the chain
- Add the oracle wasmbinding
- Add the oracle EMV precompile
- Add E2E tests to IBC precompile
- Add E2E tests to wasmd precompile

## v2.0.0 -- 2025-06-18

### Added

- Initial chain creation
- Add EVM wasmbinding queries
- Add bech32 wasmbinding queries
- Add IBC precompile to transfer via EVM
- Add correct ibc keepers to ibc precompiles
- Add Rewards module

### Changed

- Update pipelines by adding codeql, codecov and changelog diff checker
- Refactor the tokenfactory wasmbinding into its own path
- Refactor the wasmbinding implementation to allow multiple msg and query types
