# Info on how to use this docker image can be found in DOCKER_README.md
ARG IMG_TAG=latest

# Compile the kiichaind binary
FROM golang:1.25-alpine AS kiichaind-builder
WORKDIR /src/app/
ENV PACKAGES="curl make git libc-dev bash file gcc linux-headers eudev-dev"
RUN apk add --no-cache $PACKAGES

# See https://github.com/CosmWasm/wasmvm/releases
ARG WASMVM_VERSION=v3.0.10
ADD https://github.com/CosmWasm/wasmvm/releases/download/${WASMVM_VERSION}/libwasmvm_muslc.aarch64.a /lib/libwasmvm_muslc.aarch64.a
ADD https://github.com/CosmWasm/wasmvm/releases/download/${WASMVM_VERSION}/libwasmvm_muslc.x86_64.a /lib/libwasmvm_muslc.x86_64.a
RUN sha256sum /lib/libwasmvm_muslc.aarch64.a | grep c580240c4c81862687bd3e28722d046511d74c3c73544d1df2886f6b13e89690
RUN sha256sum /lib/libwasmvm_muslc.x86_64.a | grep 6b61a55dc23ce9d045faf0e1e36c3b8d78c45e957be9c6be94eb51c9f18a4406
RUN cp "/lib/libwasmvm_muslc.$(uname -m).a" /lib/libwasmvm_muslc.a

COPY . .

# The make docker targets put the needed modules in .modproxy
RUN if [ -d .modproxy ]; then \
      export GOPROXY="file:///src/app/.modproxy,$(go env GOPROXY)" GONOPROXY=none; \
    fi \
    && go mod download \
    && LEDGER_ENABLED=false LINK_STATICALLY=true BUILD_TAGS=muslc make build
RUN echo "Ensuring binary is statically linked ..."  \
    && file /src/app/build/kiichaind | grep -E "statically linked|static-pie linked"

FROM alpine:$IMG_TAG
RUN apk add --no-cache build-base jq
RUN addgroup -g 1025 nonroot
RUN adduser -D nonroot -u 1025 -G nonroot
ARG IMG_TAG
COPY --from=kiichaind-builder  /src/app/build/kiichaind /usr/local/bin/
EXPOSE 26656 26657 1317 9090 8545
USER nonroot

ENTRYPOINT ["kiichaind", "start"]
