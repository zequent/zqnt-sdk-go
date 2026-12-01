# zqnt-sdk-go

The Go Edge SDK (adapters that connect devices to the platform) and Client SDK (applications that
use the platform), one module `github.com/zequent/zqnt-sdk-go/v3`, released together. Built on the
public `github.com/zequent/zqnt-api/go/v3`; customers build against it, so exported API is a contract.
Cross-repo rules (branches, PR titles, releases, the order of contract changes): the platform tree's `CLAUDE.md`.

## Map

- `edge/` package `edgesdk`: client, config, options
  - `adapter/` the adapter base (`adapter.Base`: register commands with id, JSON schemas, handler)
    and its gRPC servers (`adapter/grpc/server.go` v2 wire, `server_v3.go` v3)
  - `discovery/`, `connector/`, `livedata/`, `missionautonomy/`, `gateway/`, `auth/`, `conformance/`
  - `runtime/` the edge node: `node/`, `session/`, `store/` (durable outbox), `link/` (ipsession,
    rns, simmesh), `identity/` (key stores; `tpmsim/` is a separate cgo module), `local/`, `command/`
  - `internal/` retry, proto helpers, `v3compat`
- `client/` `control/` (capabilities, commands, manual control), `telemetry/`, `stream/`, `connector/`,
  `missionautonomy/`, `simulation/`, `auth/`, `config/`; `client/MIGRATION.md` 2.x to 3.0
- `cmd/zqnt-edge-node/` the edge node binary; `packaging/` install script and systemd unit
- `test/edgelink/` end-to-end outage test (build tag `integration`)

## Commands

```bash
make build && make vet
go test ./client/control -run TestListCapabilitiesReturnsTheAssetsCommands   # one test
go test ./...                     # fast, ~10 s
make test                         # what CI runs: go test -race -count=1 ./..., ~1 min
make check                        # build + vet + test
make lint                         # golangci-lint v2.14.0 (the CI version) via go run, ~35 s
gofmt -w <file>                   # format; `golangci-lint run --fix` for the autofixable rest
make tidy                         # go mod tidy; CI fails when go.mod/go.sum are not tidy
make licences                     # dependency licence gate (needs go-licenses)
make test-tpm                     # TPM key store against the TPM simulator (cgo, libcrypto)
go test -tags integration -count=1 -timeout 15m ./test/edgelink/   # needs Docker + ghcr.io images
go test -tags interop ./edge/runtime/link/rns/                     # needs uv (Python Reticulum)
```

## Traps

- A local golangci-lint v1 refuses the v2 config: use `make lint`, not a bare `golangci-lint`.
- Proto stubs come from `zqnt-api/go/v3`; a contract change lands there first, then the pin here
  (skill `zqnt-proto-change`). Don't add a dependency on the private zqnt-contracts module.
- `adapter.Base` is the 3.0 way; the typed `EdgeAdapter` methods stay only for the v2 wire and are
  deprecated (the lint config allows exactly that use).
- Omitted coordinates arrive as NaN, not 0; `go_to` altitude is relative to the takeoff point.
- A command that never reports completion, a completion without `occurred_at`, or a custom command
  without a `result` leaves the platform's skill node RUNNING; `edge/conformance` exercises this.
- New dependencies must pass the licence gate (`THIRD_PARTY.md`, `licences/`).

## CI

- `ci.yml` on PRs into `main` and sprint branches: lint, build + vet + race tests + tidy check,
  licence gate, gitleaks; when all pass it pushes the preview tag `pr-<n>-<sha>` that consumers pin.
- `edge-link-outage-test.yml` nightly on `main` (and on demand); `release.yml` on a `vX.Y.Z` tag.
- `pr-title.yml` enforces the changelog prefix.
