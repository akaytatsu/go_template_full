# syntax=docker/dockerfile:1

# ============================================================================
# STAGE 1: Builder
# ============================================================================
FROM golang:1.27.4-trixie AS builder

# Metadados exibidos no rodapé da área logada (ver AGENTS.md). O SteerAI CD,
# quando existir, deve sobrescrever estes build args.
ARG BUILD_VERSION=""
ARG BUILD_TIME=""

# CGO_ENABLED=0: o binário é estático puro, o que permite a imagem final
# distroless/static (sem shell e sem bibliotecas do sistema).
ENV CGO_ENABLED=0 \
    GOOS=linux \
    GO111MODULE=on \
    GOWORK=off \
    GOPROXY=https://proxy.golang.org,direct

WORKDIR /build

# Copy dependency files first for better layer caching
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download && go mod verify

# Copy source code
COPY . .

# Build estático. `netgo,osusergo` evitam dependência de libc para DNS e
# usuários; `-trimpath` remove caminhos do host do binário.
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath -tags netgo,osusergo \
    -ldflags="-s -w -X app/pkg/buildinfo.Version=${BUILD_VERSION} -X app/pkg/buildinfo.BuildTime=${BUILD_TIME}" \
    -o /build/app_bin .

# Create tmp directory in builder stage (will be copied to final stage)
RUN mkdir -p /tmp && chmod 1777 /tmp

# ============================================================================
# STAGE 2: Final Runtime Image (Distroless static)
# ============================================================================
FROM gcr.io/distroless/static-debian13:nonroot

# Security: Run as non-root user (distroless nonroot = UID 65532)
USER nonroot:nonroot

WORKDIR /app

# Copy only necessary files from builder
COPY --from=builder --chown=nonroot:nonroot /build/app_bin /app/app_bin

# Copy CA certificates for HTTPS connections
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/

# Copy tmp directory from builder (distroless images have no shell/commands)
COPY --from=builder --chown=nonroot:nonroot /tmp /tmp

EXPOSE 8080

# Health check
# Forma exec obrigatória: a imagem distroless não tem shell, então `|| exit 1`
# não seria interpretado. O próprio binário faz o probe via flag -healthcheck.
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD ["/app/app_bin", "-healthcheck"]

ENTRYPOINT ["/app/app_bin"]
