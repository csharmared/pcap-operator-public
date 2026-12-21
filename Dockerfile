# Stage 1: dashboard UI
FROM registry.access.redhat.com/ubi9/nodejs-20:latest AS ui
USER 0
WORKDIR /opt/app-root/src
COPY ui/standalone/package.json ui/standalone/package-lock.json* ./
RUN npm ci || npm install
COPY ui/standalone/ ./
RUN npm run build

# Stage 2: operator binary
FROM docker.io/library/golang:1.23 AS builder
WORKDIR /workspace
ENV GOTOOLCHAIN=auto
COPY go.mod go.sum ./
RUN go mod download
COPY api/ api/
COPY internal/ internal/
COPY cmd/ cmd/
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o manager ./cmd

# Stage 3: runtime
FROM registry.access.redhat.com/ubi9/ubi-minimal:latest
WORKDIR /
COPY --from=builder /workspace/manager /manager
COPY --from=ui /opt/app-root/src/dist /ui
USER 65532:65532
EXPOSE 8443 8080 8081
ENTRYPOINT ["/manager"]
