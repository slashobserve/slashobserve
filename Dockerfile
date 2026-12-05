FROM --platform=$BUILDPLATFORM oven/bun:1.4.2-slim@sha256:cb3bbbb08e13a4a2ff400f24c7a2a1d5efa83f6ef8544d52d95a519631e2fc61 AS web
WORKDIR /src/web
COPY web/package.json web/bun.lock web/bunfig.toml ./
RUN bun install --frozen-lockfile
COPY web/ ./
COPY spec/route/ /src/spec/route/
RUN bun run build

FROM --platform=$BUILDPLATFORM oven/bun:1.4.2-slim@sha256:cb3bbbb08e13a4a2ff400f24c7a2a1d5efa83f6ef8544d52d95a519631e2fc61 AS harness
ARG TARGETARCH
ARG VERSION=dev
WORKDIR /src/harness
COPY harness/package.json harness/bun.lock harness/bunfig.toml ./
RUN bun install --frozen-lockfile
COPY harness/ ./
COPY internal/agent/prompts/*.md /src/internal/agent/prompts/
COPY internal/agent/prompts/playbook/ /src/internal/agent/prompts/playbook/
COPY spec/examples/checkout-service-health.json /src/spec/examples/
COPY spec/route/ /src/spec/route/
RUN case "$TARGETARCH" in amd64) bun_arch=x64 ;; arm64) bun_arch=arm64 ;; *) echo "unsupported TARGETARCH: $TARGETARCH" >&2; exit 1 ;; esac && \
    bun build --compile --minify --target="bun-linux-${bun_arch}" --define "HARNESS_VERSION=\"${VERSION}\"" src/main.ts --outfile /out/slashobserve-harness

FROM --platform=$BUILDPLATFORM golang:1.27.4-alpine3.23@sha256:146e3b9c7c1e2ec3d3f5348c8a686151a75e1976e50efac9fc022ebe446a9a82 AS server
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
ARG COMMIT=unknown
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
COPY --from=web /src/web/dist ./internal/server/webdist
COPY --from=web /src/web/dist-panel/panel.html ./internal/server/mcp/panelapp/panel.html
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags "-s -w -X main.version=${VERSION} -X main.commit=${COMMIT}" \
    -o /out/slashobserve-server ./cmd/slashobserve-server

FROM gcr.io/distroless/base-nossl-debian13:nonroot@sha256:4006ac92504be607b70de01d1f64f38288c69fcd8faa820f6d3aed266ea32ac5
COPY --from=server /out/slashobserve-server /usr/local/bin/slashobserve-server
COPY --from=harness /out/slashobserve-harness /usr/local/bin/slashobserve-harness
ENV SLASHOBSERVE_HTTP_ADDR=:8080
EXPOSE 8080
USER nonroot:nonroot
HEALTHCHECK --interval=5s --timeout=3s --start-period=10s --retries=12 \
    CMD ["/usr/local/bin/slashobserve-server", "healthcheck"]
ENTRYPOINT ["/usr/local/bin/slashobserve-server"]
