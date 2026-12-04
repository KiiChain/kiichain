package v804

import (
	"github.com/kiichain/kiichain/v7/app/upgrades"
)

const (
	// UpgradeName is the on-chain identifier for this emergency upgrade Plan.
	UpgradeName = "v8.0.4"

	// UpgradeHeight is the mainnet height at which the Plan is scheduled and applied
	// within the same PreBlocker pass (see app.PreBlocker). Every validator must be
	// running this binary before this height; the binary behaves exactly like v8.0.3
	// below it.
	//
	// TODO(release): set to the agreed height X before tagging. Zero disables the
	// mainnet schedule, so an unset value never triggers the upgrade.
	UpgradeHeight = int64(0)

	// MainnetChainID is the only chain-id this emergency upgrade is scheduled on.
	MainnetChainID = "kiichain_1783-1"

	// ICS20PrecompileAddress is the static ICS20 (IBC transfer) precompile being disabled.
	ICS20PrecompileAddress = "0x0000000000000000000000000000000000000802"
)

// Upgrade registers the handler that removes the ICS20 precompile from the active
// static precompiles. On mainnet the Plan is scheduled programmatically from
// app.PreBlocker at UpgradeHeight instead of via governance. Other networks can
// apply it with a regular software-upgrade proposal named UpgradeName.
var Upgrade = upgrades.Upgrade{
	UpgradeName:          UpgradeName,
	CreateUpgradeHandler: CreateUpgradeHandler,
}
