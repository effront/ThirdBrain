# Third Brain Sec - Multi-stage build
# Builder: compile server and admin CLI
# Runtime: distroless static image

# --- Builder ---
FROM golang:1.26 AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/thirdbrain ./cmd/thirdbrain/
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/thirdbrainctl ./cmd/thirdbrainctl/
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/thirdbrain-worker ./cmd/thirdbrain-worker/

# --- Runtime ---
FROM gcr.io/distroless/static-debian12:nonroot

LABEL org.opencontainers.image.title="Third Brain Sec"
LABEL org.opencontainers.image.description="Self-hosted security intelligence engine - MCP server"
LABEL org.opencontainers.image.source="https://github.com/effront/ThirdBrain"
LABEL org.opencontainers.image.vendor="Effront Cybersecurity"

COPY --from=builder /out/thirdbrain /usr/local/bin/thirdbrain
COPY --from=builder /out/thirdbrainctl /usr/local/bin/thirdbrainctl
COPY --from=builder /out/thirdbrain-worker /usr/local/bin/thirdbrain-worker
COPY --from=builder /src/migrations /migrations

USER nonroot:nonroot

EXPOSE 8080

ENTRYPOINT ["thirdbrain"]
