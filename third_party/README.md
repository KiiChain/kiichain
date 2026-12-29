# third_party

Vendored copies of IBC middleware that have no upstream release for Cosmos SDK v0.55 and ibc-go v11. `go.mod` replaces the upstream module paths with these directories:

```go
github.com/cosmos/ibc-apps/middleware/packet-forward-middleware/v10 => ./third_party/packet-forward-middleware
github.com/cosmos/ibc-apps/modules/rate-limiting/v10 => ./third_party/rate-limiting
```

The module paths stay on `/v10` so the Go import paths, store keys (`packetfowardmiddleware`, `ratelimit`), and proto type URLs (`/packetforward.v1.*`, `/ratelimit.v1.*`) match the modules already running on chain.

## Sources

| Directory | Upstream module | Tag | Commit |
| --- | --- | --- | --- |
| `packet-forward-middleware` | `github.com/cosmos/ibc-apps/middleware/packet-forward-middleware/v10` | [`middleware/packet-forward-middleware/v10.6.0`](https://github.com/cosmos/ibc-apps/tree/middleware/packet-forward-middleware/v10.6.0/middleware/packet-forward-middleware) | `ea0c803824041e4a4d55730a48a1f49be2686bbe` |
| `rate-limiting` | `github.com/cosmos/ibc-apps/modules/rate-limiting/v10` | [`modules/rate-limiting/v10.7.0`](https://github.com/cosmos/ibc-apps/tree/modules/rate-limiting/v10.7.0/modules/rate-limiting) | `b524d3eee2990fde1a28e807628d6414c3f7e547` |

## Local patches

Both modules:

- `github.com/cosmos/ibc-go/v10` imports moved to `github.com/cosmos/ibc-go/v11`.
- `cosmossdk.io/log` moved to `cosmossdk.io/log/v2`, and `cosmossdk.io/store/prefix` moved to `github.com/cosmos/cosmos-sdk/store/v2/prefix`.
- `go.mod` / `go.sum` bumped to cosmos-sdk v0.55.2 and ibc-go v11.3.0.
- The legacy `x/params` subspace is removed, because Cosmos SDK v0.55 deletes `x/params`: `packetforward.NewAppModule` and the rate-limiting `NewKeeper` and depinject inputs no longer take a subspace, and the `exported` package of packet-forward-middleware is deleted.
- `IBCMiddleware` gains `SetICS4Wrapper` and `SetUnderlyingApplication`, and `NewIBCMiddleware` returns `*IBCMiddleware`, so the middleware fits the ibc-go v11 stack builder.
- `Keeper` gains `SetICS4Wrapper`.
- Upstream `_test.go` files and the `test/` and `testing/` directories are removed. They depend on the ibc-go v10 testing package.

rate-limiting only:

- `Params` has no fields, so `ParamKeyTable` and `ParamSetPairs` are removed and `SetParams` is a no-op.
- `AddRateLimit` and `UpdateRateLimit` end with `ResetRateLimit`, which also clears the pending send and receive packet markers. `RemoveRateLimit` keeps those markers, so without this a late timeout or error acknowledgement of a packet counted in an earlier quota would change the flow of the new quota.

Generated `*.pb.go` files and `proto/` are unchanged from the tags above.

## Removing this directory

ibc-go v11 ships both middlewares as `github.com/cosmos/ibc-go/v11/modules/apps/packet-forward-middleware` and `.../rate-limiting`. They keep the same store keys and register their protos under `ibc.applications.packet_forward_middleware.v1` and `ibc.applications.rate_limiting.v1`. Moving to them changes the message type URLs, so it needs its own upgrade that accounts for stored governance proposals, authz grants, and circuit breaker entries that reference `/ratelimit.v1.*`.
