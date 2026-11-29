FROM golang:1.27.3@sha256:e519d3b0a5b285e5aa53ab9eef02bc6bbb9cb04608389b743a136a9ce75f0d1e AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

# CI passes the release (1.2.3) or main-<sha>, empty when no tag applies; the
# binaries log it at start and web answers it on /healthz.
ARG VERSION

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath \
    -ldflags="-s -w -X github.com/wimwenigerkind/odoopack-registry/internal/buildinfo.Version=${VERSION:-dev}" \
    -o /out/bin/ ./cmd/...

# The image has no shell to create it, so the storage directory is made here.
RUN mkdir -p /out/storage

# Only the binaries, CA certificates and tzdata: no shell and no package
# manager for anything to use. One image for all three binaries; the chart
# picks one with its command.
FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5

COPY --from=build /out/bin/ /usr/local/bin/

# The binaries run as an unprivileged user on a read-only root filesystem.
# Only two paths are written: os.TempDir() (/tmp) for clones and zips, and
# storage.local.root (./data/storage, so /data/data/storage) for the local
# storage driver. Both need a writable volume; the storage directory is
# owned by the runtime user so a fresh named volume inherits that.
COPY --from=build --chown=65532:65532 /out/storage /data/data/storage

WORKDIR /data

USER nonroot:nonroot

CMD ["web"]
