FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
ARG TARGETOS TARGETARCH VERSION=dev
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w -X main.version=$VERSION" -o /gimme-that-iso ./cmd/gimme-that-iso

# Contains CA certificates and runs as user 65532.
FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=builder /gimme-that-iso /usr/local/bin/gimme-that-iso
# The configuration is read from /app/isos.json unless --config is given.
WORKDIR /app
ENTRYPOINT ["/usr/local/bin/gimme-that-iso"]
CMD ["--download-dir=/downloads"]
