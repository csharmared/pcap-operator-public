# Build operator binary (GOTOOLCHAIN=auto picks a toolchain matching go.mod)
FROM docker.io/library/golang:1.23 AS builder
WORKDIR /workspace
ENV GOTOOLCHAIN=auto
COPY go.mod go.sum ./
RUN go mod download
COPY api/ api/
COPY internal/ internal/
COPY cmd/ cmd/
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o manager ./cmd

# Runtime image with UI assets
FROM registry.access.redhat.com/ubi9/ubi-minimal:latest
WORKDIR /
COPY --from=builder /workspace/manager /manager
COPY ui/standalone/dist /ui
USER 65532:65532
EXPOSE 8443 8080 8081
ENTRYPOINT ["/manager"]
