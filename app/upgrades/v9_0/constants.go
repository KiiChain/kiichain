package v90

import (
	store "github.com/cosmos/cosmos-sdk/store/v2/types"

	"github.com/kiichain/kiichain/v7/app/upgrades"
)

const (
	// UpgradeName is the name of the upgrade
	UpgradeName = "v9.0.0"
)

// ParamsStoreKey is the store key of the removed x/params module.
const ParamsStoreKey = "params"

// Upgrade defines the coordinated upgrade that moves the chain onto
// cosmos/evm v0.8.1, cosmos-sdk v0.55, CometBFT v0.40, ibc-go v11.3, and wasmd v0.80.
// Cosmos SDK v0.55 removes x/params, so its store is deleted. Every module had
// already moved its params into its own store, and the only remaining subspace
// user (rate-limiting) has an empty Params, so no data is lost.
var Upgrade = upgrades.Upgrade{
	UpgradeName:          UpgradeName,
	CreateUpgradeHandler: CreateUpgradeHandler,
	StoreUpgrades: store.StoreUpgrades{
		Deleted: []string{ParamsStoreKey},
	},
}
