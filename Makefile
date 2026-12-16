.PHONY: build docker-build migrate m0-mcp m0-mcp-http m0-mcp-stdio lint vet test clean compose-up compose-down

# --- M1 Production ---

build:
	go build -trimpath -o bin/thirdbrain ./cmd/thirdbrain/
	go build -trimpath -o bin/thirdbrainctl ./cmd/thirdbrainctl/

docker-build:
	docker build -t thirdbrain:latest .

migrate:
	./bin/thirdbrainctl migrate up

# --- M0 Spike ---

m0-mcp:
	go build -o bin/thirdbrain-m0 ./experiments/m0/mcp/

m0-mcp-http: m0-mcp
	./bin/thirdbrain-m0 -transport http -bind 127.0.0.1:8090

m0-mcp-stdio: m0-mcp
	./bin/thirdbrain-m0 -transport stdio

# --- Quality ---

lint: vet
	@echo "lint: go vet passed"

vet:
	go vet ./...

test:
	go test -race ./...

# --- Infrastructure ---

compose-up:
	docker compose -f deploy/compose/docker-compose.yml up -d

compose-down:
	docker compose -f deploy/compose/docker-compose.yml down

# --- Cleanup ---

clean:
	rm -rf bin/
