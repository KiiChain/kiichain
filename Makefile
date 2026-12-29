#!/usr/bin/make -f

BRANCH := $(shell git rev-parse --abbrev-ref HEAD)
COMMIT := $(shell git log -1 --format='%H')

# Setup for private repositories if necessary
GOPRIVATE := $(shell v="$$(go env GOPRIVATE)"; echo "$${v:+$$v,}github.com/KiiChain/*")
export GOPRIVATE

# don't override user values
ifeq (,$(VERSION))
  VERSION := $(shell git describe --tags 2>/dev/null)
  # if VERSION is empty, then populate it with branch's name and raw commit hash
  ifeq (,$(VERSION))
    VERSION := $(BRANCH)-$(COMMIT)
  endif
endif

PACKAGES_SIMTEST=$(shell go list ./... | grep '/simulation')
LEDGER_ENABLED ?= true
SDK_PACK := $(shell go list -m github.com/cosmos/cosmos-sdk | sed  's/ /\@/g')
TM_VERSION := $(shell go list -m github.com/cometbft/cometbft | sed 's:.* ::') # grab everything after the space in "github.com/cometbft/cometbft v0.34.7"
DOCKER := $(shell which docker)
BUILDDIR ?= $(CURDIR)/build
TEST_DOCKER_REPO=cosmos/contrib-kiitest

GO_SYSTEM_VERSION = $(shell go version | cut -c 14- | cut -d' ' -f1 | cut -d'.' -f1-2)
REQUIRE_GO_VERSION = 1.26

export GO111MODULE = on

# process build tags

build_tags = netgo
ifeq ($(LEDGER_ENABLED),true)
  ifeq ($(OS),Windows_NT)
    GCCEXE = $(shell where gcc.exe 2> NUL)
    ifeq ($(GCCEXE),)
      $(error gcc.exe not installed for ledger support, please install or set LEDGER_ENABLED=false)
    else
      build_tags += ledger
    endif
  else
    UNAME_S = $(shell uname -s)
    ifeq ($(UNAME_S),OpenBSD)
      $(warning OpenBSD detected, disabling ledger support (https://github.com/cosmos/cosmos-sdk/issues/1988))
    else
      GCC = $(shell command -v gcc 2> /dev/null)
      ifeq ($(GCC),)
        $(error gcc not installed for ledger support, please install or set LEDGER_ENABLED=false)
      else
        build_tags += ledger
      endif
    endif
  endif
endif

ifeq (cleveldb,$(findstring cleveldb,$(KIICHAIN_BUILD_OPTIONS)))
  build_tags += gcc cleveldb
endif
build_tags += $(BUILD_TAGS)
build_tags := $(strip $(build_tags))

whitespace :=
whitespace := $(whitespace) $(whitespace)
comma := ,
build_tags_comma_sep := $(subst $(whitespace),$(comma),$(build_tags))

# process linker flags

ldflags = -X github.com/cosmos/cosmos-sdk/version.Name=kiichain \
		  -X github.com/cosmos/cosmos-sdk/version.AppName=kiichaind \
		  -X github.com/cosmos/cosmos-sdk/version.Version=$(VERSION) \
		  -X github.com/cosmos/cosmos-sdk/version.Commit=$(COMMIT) \
		  -X "github.com/cosmos/cosmos-sdk/version.BuildTags=$(build_tags_comma_sep)" \
			-X github.com/cometbft/cometbft/version.TMCoreSemVer=$(TM_VERSION)

ifeq (cleveldb,$(findstring cleveldb,$(KIICHAIN_BUILD_OPTIONS)))
  ldflags += -X github.com/cosmos/cosmos-sdk/types.DBBackend=cleveldb
endif
ifeq ($(LINK_STATICALLY),true)
  ldflags += -linkmode=external -extldflags "-Wl,-z,muldefs -static-pie"
endif
ifeq (,$(findstring nostrip,$(KIICHAIN_BUILD_OPTIONS)))
  ldflags += -w -s
endif
ldflags += $(LDFLAGS)
ldflags := $(strip $(ldflags))

BUILD_FLAGS := -tags "$(build_tags)" -ldflags '$(ldflags)'
# check for nostrip option
ifeq (,$(findstring nostrip,$(KIICHAIN_BUILD_OPTIONS)))
  BUILD_FLAGS += -trimpath
endif
ifeq ($(LINK_STATICALLY),true)
  BUILD_FLAGS += -buildmode=pie
endif

#$(info $$BUILD_FLAGS is [$(BUILD_FLAGS)])

# The below include contains the tools target.
include contrib/devtools/Makefile

###############################################################################
###                              Build                                      ###
###############################################################################

check_version:
ifneq ($(shell [ "$(GO_SYSTEM_VERSION)" \< "$(REQUIRE_GO_VERSION)" ] && echo true),)
	@echo "ERROR: Minimum Go version $(REQUIRE_GO_VERSION) is required for $(VERSION) of Kiichain."
	exit 1
endif

all: install lint run-tests test-e2e vulncheck

BUILD_TARGETS := build install

build: BUILD_ARGS=-o $(BUILDDIR)/

$(BUILD_TARGETS): check_version go.sum $(BUILDDIR)/
	go $@ -mod=readonly $(BUILD_FLAGS) $(BUILD_ARGS) ./...

$(BUILDDIR)/:
	mkdir -p $(BUILDDIR)/

vulncheck: $(BUILDDIR)/
	GOBIN=$(BUILDDIR) go install golang.org/x/vuln/cmd/govulncheck@latest
	$(BUILDDIR)/govulncheck ./...

go.sum: go.mod
	@echo "--> Ensure dependencies have not been modified"
	@echo "--> Ensure dependencies have not been modified unless suppressed by SKIP_MOD_VERIFY"
ifndef SKIP_MOD_VERIFY
	go mod verify
endif
	go mod tidy
	@echo "--> Download go modules to local cache"
	go mod download

draw-deps:
	@# requires brew install graphviz or apt-get install graphviz
	go install github.com/RobotsAndPencils/goviz
	@goviz -i ./cmd/kiichaind -d 2 | dot -Tpng -o dependency-graph.png

clean:
	rm -rf $(BUILDDIR)/ artifacts/

distclean: clean
	rm -rf vendor/

###############################################################################
###                                Release                                  ###
###############################################################################

GO_VERSION := $(shell cat go.mod | grep -E 'go [0-9].[0-9]+' | cut -d ' ' -f 2)
GORELEASER_IMAGE := ghcr.io/goreleaser/goreleaser-cross:v$(REQUIRE_GO_VERSION)
GORELEASER_CROSS_VERSION ?= v1.26.10
# Toolchain the release images switch to: go.mod's toolchain line, else its go
# line. goreleaser-cross has no image for every Go patch release (go.mod needs
# 1.26.12, the newest image is 1.26.10), so the container's Go (GOTOOLCHAIN=auto)
# switches to this toolchain, which must already be in the read-only mod cache.
GO_TOOLCHAIN := $(or $(shell sed -n 's/^toolchain //p' go.mod),go$(GO_VERSION))
COSMWASM_VERSION := $(shell go list -m github.com/CosmWasm/wasmvm/v3 | sed 's/.* //')
GOMODCACHE := $(shell go env GOMODCACHE)

# prepare-release-toolchain puts $(GO_TOOLCHAIN) in the mod cache ready for the
# read-only release container. The first switch to a downloaded toolchain writes
# to the cache (it sets the exec bits and creates the go.mod files), and a host
# `GOTOOLCHAIN=$(GO_TOOLCHAIN) go version` never switches when the host already
# runs $(GO_TOOLCHAIN). So download it, then switch once in the release image
# ($(1)), whose older Go always switches, with the cache writable and as the
# calling user so no root-owned files land in the host cache.
define prepare-release-toolchain
	go mod download golang.org/toolchain@v0.0.1-$(GO_TOOLCHAIN).linux-amd64
	docker run --rm --platform linux/amd64 --user "$$(id -u):$$(id -g)" \
		-e HOME=/tmp -e GOPATH=/tmp/gopath -e GOCACHE=/tmp/gocache \
		-e GOMODCACHE=/go/pkg/mod -e GOTOOLCHAIN=$(GO_TOOLCHAIN) \
		-v "$(GOMODCACHE)":/go/pkg/mod -w /tmp \
		--entrypoint go $(1) version
endef

# create tag and run goreleaser without publishing
# errors are possible while running goreleaser - the process can run for >30 min
# if the build is failing due to timeouts use goreleaser-build-local instead
create-release-dry-run:
ifneq ($(strip $(TAG)),)
	@echo "--> Dry running release for tag: $(TAG)"
	@echo "--> Create tag: $(TAG) dry run"
	git tag -s $(TAG) -m $(TAG)
	git push origin $(TAG) --dry-run
	@echo "--> Delete local tag: $(TAG)"
	@git tag -d $(TAG)
	@echo "--> Running goreleaser"
	@go install github.com/goreleaser/goreleaser@latest
	@go mod download
	$(call prepare-release-toolchain,$(GORELEASER_IMAGE))
	@docker run \
		--rm \
		-e CGO_ENABLED=1 \
		-e GOMODCACHE=/go/pkg/mod \
		-e TM_VERSION=$(TM_VERSION) \
		-e COSMWASM_VERSION=$(COSMWASM_VERSION) \
		-v `pwd`:/go/src/kiichaind \
		-v $(GOMODCACHE):/go/pkg/mod:ro \
		-w /go/src/kiichaind \
		$(GORELEASER_IMAGE) \
		release \
		--snapshot \
		--skip=publish \
		--verbose \
		--clean
	@rm -rf dist/
	@echo "--> Done create-release-dry-run for tag: $(TAG)"
else
	@echo "--> No tag specified, skipping tag release"
endif

# Build static binaries for linux/amd64 using docker buildx
# Pulled from neutron-org/neutron: https://github.com/neutron-org/neutron/blob/v4.2.2/Makefile#L107
build-static-linux-amd64: go.sum $(BUILDDIR)/
	$(DOCKER) buildx create --name kiibuilder || true
	$(DOCKER) buildx use kiibuilder
	./contrib/scripts/go_modproxy.sh .modproxy
	$(DOCKER) buildx build \
		--build-arg GO_VERSION=$(GO_VERSION) \
		--build-arg GIT_VERSION=$(VERSION) \
		--build-arg GIT_COMMIT=$(COMMIT) \
		--build-arg BUILD_TAGS=$(build_tags_comma_sep),muslc \
		--platform linux/amd64 \
		-t kiichaind-static-amd64 \
		-f Dockerfile . \
		--load; \
	status=$$?; rm -rf .modproxy; exit $$status
	$(DOCKER) rm -f kiibinary || true
	$(DOCKER) create -ti --name kiibinary kiichaind-static-amd64
	$(DOCKER) cp kiibinary:/usr/local/bin/ $(BUILDDIR)/kiichaind-linux-amd64
	$(DOCKER) rm -f kiibinary


# uses goreleaser to create static binaries for darwin on local machine
goreleaser-build-local:
	go mod download
	$(call prepare-release-toolchain,$(GORELEASER_IMAGE))
	docker run \
		--rm \
		-e CGO_ENABLED=1 \
		-e GOMODCACHE=/go/pkg/mod \
		-e TM_VERSION=$(TM_VERSION) \
		-e COSMWASM_VERSION=$(COSMWASM_VERSION) \
		-v `pwd`:/go/src/kiichaind \
		-v $(GOMODCACHE):/go/pkg/mod:ro \
		-w /go/src/kiichaind \
		$(GORELEASER_IMAGE) \
		release \
		--snapshot \
		--skip=publish \
		--timeout 90m \
		--verbose \
		--clean


# Builds the release binaries without publishing
# By default skip building for Darwin
SKIP_DARWIN ?= 1
goreleaser-build-reproducible:
	go mod download
	$(call prepare-release-toolchain,ghcr.io/goreleaser/goreleaser-cross:$(GORELEASER_CROSS_VERSION))
	docker run \
		--rm \
		--platform linux/amd64 \
		-e CGO_ENABLED=1 \
		-e GOPRIVATE="$(GOPRIVATE)" \
		-e GOMODCACHE=/go/pkg/mod \
		-e TM_VERSION=$(TM_VERSION) \
		-e COSMWASM_VERSION=$(COSMWASM_VERSION) \
		-e SKIP_DARWIN=$(SKIP_DARWIN) \
		-v "$(CURDIR)":/go/src/kiichaind \
		-v "$(GOMODCACHE)":/go/pkg/mod:ro \
		-w /go/src/kiichaind \
		ghcr.io/goreleaser/goreleaser-cross:$(GORELEASER_CROSS_VERSION) \
		release \
		--skip=publish \
		--timeout 90m \
		--clean \
		$(GORELEASER_ARGS)
	@cat dist/SHA256SUMS-*.txt

# uses goreleaser to create static binaries for linux an darwin
# requires access to GITHUB_TOKEN which has to be available in the CI environment
ifdef GITHUB_TOKEN
ci-release:
	go mod download
	$(call prepare-release-toolchain,$(GORELEASER_IMAGE))
	docker run \
		--rm \
		-e CGO_ENABLED=1 \
		-e GITHUB_TOKEN=$(GITHUB_TOKEN) \
		-e GOMODCACHE=/go/pkg/mod \
		-e TM_VERSION=$(TM_VERSION) \
		-e COSMWASM_VERSION=$(COSMWASM_VERSION) \
		-v `pwd`:/go/src/kiichaind \
		-v $(GOMODCACHE):/go/pkg/mod:ro \
		-w /go/src/kiichaind \
		$(GORELEASER_IMAGE) \
		release \
		--timeout=90m \
		--clean
else
ci-release:
	@echo "Error: GITHUB_TOKEN is not defined. Please define it before running 'make release'."
endif

# create tag and publish it
create-release:
ifneq ($(strip $(TAG)),)
	@echo "--> Running release for tag: $(TAG)"
	@echo "--> Create release tag: $(TAG)"
	git tag -s $(TAG) -m $(TAG)
	git push origin $(TAG)
	@echo "--> Done creating release tag: $(TAG)"
else
	@echo "--> No tag specified, skipping create-release"
endif

###############################################################################
###                              Documentation                              ###
###############################################################################

build-docs:
	@cd docs && ./build.sh

.PHONY: build-docs


###############################################################################
###                           Tests & Simulation                            ###
###############################################################################

include sims.mk

PACKAGES_UNIT=$(shell go list ./... | grep -v -e '/tests/e2e')
PACKAGES_E2E=$(shell cd tests/e2e && go list ./... | grep '/e2e')
TEST_PACKAGES=./...
TEST_TARGETS := test-unit test-unit-cover test-race test-e2e

test-unit: ARGS=-timeout=5m -tags='norace'
test-unit: TEST_PACKAGES=$(PACKAGES_UNIT)
test-unit-cover: ARGS=-timeout=5m -tags='norace' -coverprofile=coverage.txt -covermode=atomic
test-unit-cover: TEST_PACKAGES=$(PACKAGES_UNIT)
test-race: ARGS=-timeout=5m -race
test-race: TEST_PACKAGES=$(PACKAGES_UNIT)
test-e2e: ARGS=-timeout=35m -v
test-e2e: TEST_PACKAGES=$(PACKAGES_E2E)
$(TEST_TARGETS): run-tests

run-tests:
ifneq (,$(shell which tparse 2>/dev/null))
	@echo "--> Running tests"
	@go test -mod=readonly -json $(ARGS) $(TEST_PACKAGES) -tags=test | tparse
else
	@echo "--> Running tests"
	@go test -mod=readonly $(ARGS) $(TEST_PACKAGES) -tags=test
endif

.PHONY: run-tests $(TEST_TARGETS)

test-unit-cover-html: test-unit-cover
	@echo "--> Generating HTML coverage report"
	@go tool cover -html=coverage.txt -o coverage.html

# The image build reads modules from a proxy built from the host module cache, so it
# needs no access to private KiiChain repos
docker-build-debug:
	@./contrib/scripts/go_modproxy.sh .modproxy
	@docker build -t kiichain/kiichaind-e2e -f Dockerfile .; \
	status=$$?; rm -rf .modproxy; exit $$status

docker-build-hermes:
	@cd tests/e2e/docker; docker build -t kiichain/hermes-e2e:1.0.0 -f hermes.Dockerfile .

docker-build-all: docker-build-debug docker-build-hermes

###############################################################################
###                                Linting                                  ###
###############################################################################
golangci_lint_cmd=golangci-lint
golangci_version=v2.7.2

lint:
	@echo "--> Running linter"
	@go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(golangci_version)
	@$(golangci_lint_cmd) run --timeout=30m

lint-fix:
	@echo "--> Running linter"
	@go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(golangci_version)
	@$(golangci_lint_cmd) run --fix --issues-exit-code=0 --timeout=10m

format:
	@go install mvdan.cc/gofumpt@latest
	@go @go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(golangci_version)
	find . -name '*.go' -type f -not -path "./vendor*" -not -path "*.git*" -not -path "./client/docs/statik/statik.go" -not -path "./tests/mocks/*" -not -name "*.pb.go" -not -name "*.pb.gw.go" -not -name "*.pulsar.go" -not -path "./crypto/keys/secp256k1/*" | xargs gofumpt -w -l
	$(golangci_lint_cmd) run --fix
.PHONY: format

###############################################################################
###                                Localnet                                 ###
###############################################################################

start-localnet-ci: build
	rm -rf ~/.kiichaind-liveness
	./build/kiichaind init liveness --chain-id localchain_1010-1 --home ~/.kiichaind-liveness
	./build/kiichaind config set client chain-id localchain_1010-1 --home ~/.kiichaind-liveness
	./build/kiichaind config set client keyring-backend test --home ~/.kiichaind-liveness
	./build/kiichaind keys add val --home ~/.kiichaind-liveness --keyring-backend test
	./build/kiichaind genesis add-genesis-account val 10000000000000000000000000000000000000akii --home ~/.kiichaind-liveness --keyring-backend test
	./build/kiichaind genesis gentx val 1000000000000000000000akii --home ~/.kiichaind-liveness --chain-id localchain_1010-1 --keyring-backend test
	./build/kiichaind genesis collect-gentxs --home ~/.kiichaind-liveness
	sed -i.bak'' 's/minimum-gas-prices = ""/minimum-gas-prices = "0akii"/' ~/.kiichaind-liveness/config/app.toml
	sed -i 's/"evm_denom": "[^"]*"/"evm_denom": "akii"/' ~/.kiichaind-liveness/config/genesis.json
	sed -i 's/"denom_metadata": \[[^]]*\],/"denom_metadata": [{"description":"The native staking token of the kiichain network","denomUnits":[{"denom":"akii","exponent":"0"},{"denom":"kii","exponent":"18"}],"base":"akii","display":"kii","name":"kii","symbol":"KII"}],/' ~/.kiichaind-liveness/config/genesis.json
	./build/kiichaind start --home ~/.kiichaind-liveness

.PHONY: start-localnet-ci

###############################################################################
###                                Docker                                   ###
###############################################################################

test-docker:
	@docker build -f contrib/Dockerfile.test -t ${TEST_DOCKER_REPO}:$(shell git rev-parse --short HEAD) .
	@docker tag ${TEST_DOCKER_REPO}:$(shell git rev-parse --short HEAD) ${TEST_DOCKER_REPO}:$(shell git rev-parse --abbrev-ref HEAD | sed 's#/#_#g')
	@docker tag ${TEST_DOCKER_REPO}:$(shell git rev-parse --short HEAD) ${TEST_DOCKER_REPO}:latest

test-docker-push: test-docker
	@docker push ${TEST_DOCKER_REPO}:$(shell git rev-parse --short HEAD)
	@docker push ${TEST_DOCKER_REPO}:$(shell git rev-parse --abbrev-ref HEAD | sed 's#/#_#g')
	@docker push ${TEST_DOCKER_REPO}:latest

.PHONY: all build-linux install format lint draw-deps clean build \
	docker-build-debug docker-build-hermes docker-build-all \
	goreleaser-build-reproducible


###############################################################################
###                                Protobuf                                 ###
###############################################################################
protoVer=0.13.0
protoImageName=ghcr.io/cosmos/proto-builder:$(protoVer)
protoImage=$(DOCKER) run --rm -v $(CURDIR):/workspace --workdir /workspace $(protoImageName)

proto-all: proto-format proto-lint proto-gen

proto-gen:
	@echo "Generating Protobuf files"
	@$(protoImage) sh ./proto/scripts/protocgen.sh

proto-swagger-gen:
	@echo "Preparing the protofiles"
	@./proto/scripts/swagger-gen.sh

	@echo "Generating the swagger files"
	@$(protoImage) sh ./proto/scripts/swagger-protoc.sh

	@echo "Fixing definition conflicts"
	@./proto/scripts/rename-conflicting-defs.sh

	@echo "Fixing Id conflicts"
	@./proto/scripts/fix-conflicting-ids.sh

	@$(protoImage) sh ./proto/scripts/swagger-combine.sh

proto-format:
	@$(protoImage) find ./ -name "*.proto" -exec clang-format -i {} \;

proto-lint:
	@$(protoImage) buf lint --error-format=json

proto-check-breaking:
	@$(protoImage) buf breaking --against $(HTTPS_GIT)#branch=main

proto-update-deps:
	@echo "Updating Protobuf dependencies"
	$(DOCKER) run --rm -v $(CURDIR)/proto:/workspace --workdir /workspace $(protoImageName) buf mod update

.PHONY: proto-all proto-gen proto-swagger-gen proto-format proto-lint proto-check-breaking proto-update-deps

###############################################################################
###                                  EVM                                    ###
###############################################################################

PRECOMPILES_SRC = ./precompiles

# Compile precompile artifacts
compile-evm-precompiles:
	@./precompiles/scripts/solc_to_hardhat.py $(PRECOMPILES_SRC)
