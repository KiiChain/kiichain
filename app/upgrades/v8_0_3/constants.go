package v803

import (
	"github.com/kiichain/kiichain/v7/app/upgrades"
)

const (
	// UpgradeName is the name of the upgrade
	UpgradeName = "v8.0.3"
)

// Upgrade defines the coordinated upgrade that ships the v8.0.3 binary, which brings the
// Cosmos EVM December security fixes (KiiChain EVM v0.6.6-fork.1). No store upgrades are
// needed: the fixes only add a prefix to the existing x/vm transient store, which is not persisted.
var Upgrade = upgrades.Upgrade{
	UpgradeName:          UpgradeName,
	CreateUpgradeHandler: CreateUpgradeHandler,
}
