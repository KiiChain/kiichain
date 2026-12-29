# Upgrade to v9.0.0

Operator instructions for the `v9.0.0` software upgrade. This release moves Kiichain onto cosmos/evm v0.8.1, cosmos-sdk v0.55, CometBFT v0.40, ibc-go v11.3, and wasmd v0.80.

This is a governance upgrade. The chain halts at the height in the `MsgSoftwareUpgrade` plan named `v9.0.0`, and every node switches to the `v9.0.0` binary at that height.

| Item | Value |
| --- | --- |
| Upgrade name | `v9.0.0` |
| Upgrade height | _from the governance proposal_ |
| Go version (source builds) | 1.26.12 or newer |
| Required `config.toml` change | None at the halt. `v9.0.0` uses `[mempool] type = "app"` on its own; set it in `config.toml` after the upgrade |

## 1. Install the binary

```bash
export DAEMON_NAME=kiichaind
export DAEMON_HOME="$HOME/.kiichain"   # change if your home is different

mkdir -p "$DAEMON_HOME/cosmovisor/upgrades/v9.0.0/bin"
cp kiichaind-v9.0.0-linux-amd64 "$DAEMON_HOME/cosmovisor/upgrades/v9.0.0/bin/kiichaind"
chmod 755 "$DAEMON_HOME/cosmovisor/upgrades/v9.0.0/bin/kiichaind"
"$DAEMON_HOME/cosmovisor/upgrades/v9.0.0/bin/kiichaind" version
```

## 2. CometBFT mempool type

`v9.0.0` uses the Krakatoa EVM mempool, which needs the CometBFT application-side mempool (`[mempool] type = "app"`). The pre-upgrade binary (CometBFT v0.38) does not accept `"app"`, so `config.toml` still has `type = "flood"` at the halt.

**No action is needed at the upgrade height.** When the EVM mempool is enabled (the default), `v9.0.0` switches to `"app"` in memory at startup and leaves `config.toml` as it is. Cosmovisor can switch the binary and restart the node with `DAEMON_RESTART_AFTER_UPGRADE=true` as usual. Each start logs this warning until the file is updated:

```text
config.toml mempool.type is not "app", which the EVM mempool requires; using "app". Set mempool.type = "app" in config.toml to silence this warning
```

Because the file is not changed, the `v8.0.x` binary can still start from it if the network has to fall back to `v8.0.x` at the halt (for example with `--unsafe-skip-upgrades`). Once the node is running `v9.0.0`, update the file to silence the warning:

```bash
sed -i 's/^type = "flood"/type = "app"/' "$DAEMON_HOME/config/config.toml"
grep -A2 '^\[mempool\]' "$DAEMON_HOME/config/config.toml"
# [mempool]
# ...
# type = "app"
```

The change takes effect at the next restart; there is no need to restart only for it. A node that disables the EVM mempool with `--mempool.max-txs=-1` keeps its configured type.

`app.toml` needs no edits. Missing `[evm.mempool]` keys fall back to the defaults.

New nodes created with `kiichaind init` from `v9.0.0` already have `type = "app"`.

No other `config.toml` change is needed for CometBFT v0.40. Its new defaults, such as the larger `max_tx_bytes`, apply only to newly generated configs.

## 3. Verify

```bash
readlink -f "$DAEMON_HOME/cosmovisor/current"
# .../cosmovisor/upgrades/v9.0.0

curl -s http://localhost:26657/status | jq '.result.sync_info | {latest_block_height, catching_up}'
```

The node should log `Upgrade v9.0.0 complete` at the upgrade height and keep producing blocks.

## 4. Changes visible to clients and validators

- `x/params` is removed and its store is deleted. Legacy `ParameterChangeProposal` proposals and the `kiichaind tx gov submit-legacy-proposal param-change` command no longer exist; change module params with a governance proposal carrying the module's `MsgUpdateParams`.
- Gov v1beta1 queries are no longer served: gRPC `cosmos.gov.v1beta1.Query` fails and REST `/cosmos/gov/v1beta1/*` returns 501. Explorers, wallets and scripts must read proposals, votes, deposits, tallies and params from `/cosmos/gov/v1/*` (or `kiichaind query gov`, which already uses v1). v1beta1 gov transactions (`MsgSubmitProposal`, `MsgVote`, `MsgDeposit`) are still accepted.
- `SIGN_MODE_TEXTUAL` is no longer accepted. Wallets and scripts that sign with it must use `SIGN_MODE_DIRECT` or `SIGN_MODE_LEGACY_AMINO_JSON`.
- Validators can rotate their consensus key without unbonding with `MsgRotateConsPubKey` (`kiichaind tx staking rotate-cons-pub-key`). Each rotation burns the staking `key_rotation_fee`, set to 1 KII by this upgrade, and a validator can rotate once per unbonding period. Indexers that key validators by consensus address should expect it to change.
- A staking `MsgUpdateParams` proposal submitted before the upgrade carries params without `key_rotation_fee`, so if it executes after the upgrade it fails with `invalid denom`. Do not leave a staking params proposal in voting across the upgrade height; resubmit it afterwards with `key_rotation_fee` set in the bond denom (`akii`).
