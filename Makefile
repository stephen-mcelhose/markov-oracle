SHELL := /bin/zsh

RELATE_LIB_DIR ?= ../relate/target/release
RELATE_LIB_ABS := $(abspath $(RELATE_LIB_DIR))
MARKOV_DIR ?= ../markov
RULES_DIR ?= $(HOME)/.cursor/rules
DB_PATH ?= data/markov.rl
PORT ?= 8080

CGO_ENV := CGO_LDFLAGS="-L$(RELATE_LIB_ABS)" DYLD_LIBRARY_PATH="$(RELATE_LIB_ABS)"

.PHONY: fmt-check vet test bench build ingest run web mcp eval eval-live check

fmt-check:
	@unformatted=$$(gofmt -l .); \
	if [ -n "$$unformatted" ]; then \
		echo "Unformatted files:"; echo "$$unformatted"; exit 1; \
	fi

vet:
	$(CGO_ENV) go vet ./...

test:
	$(CGO_ENV) go test -count=1 ./...

bench:
	$(CGO_ENV) go test -run=^$$ -bench=. -benchmem ./...

build:
	@mkdir -p bin
	$(CGO_ENV) go build -o bin/oracle-ingest ./cmd/oracle-ingest
	$(CGO_ENV) go build -o bin/markov-oracle ./cmd/markov-oracle
	$(CGO_ENV) go build -o bin/markov-oracle-mcp ./cmd/markov-oracle-mcp

ingest:
	@mkdir -p $(dir $(DB_PATH))
	$(CGO_ENV) go run ./cmd/oracle-ingest -markov "$(MARKOV_DIR)" -rules "$(RULES_DIR)" -out "$(DB_PATH)"

run:
	$(CGO_ENV) go run ./cmd/markov-oracle -db "$(DB_PATH)" -markov "$(MARKOV_DIR)"

web:
	$(CGO_ENV) go run ./cmd/markov-oracle -db "$(DB_PATH)" -markov "$(MARKOV_DIR)" web -port "$(PORT)" api -webui_address "localhost:$(PORT)" webui -api_server_address "http://localhost:$(PORT)/api"

mcp:
	$(CGO_ENV) go run ./cmd/markov-oracle-mcp -db "$(DB_PATH)" -markov "$(MARKOV_DIR)"

eval:
	$(CGO_ENV) go test -v -count=1 ./internal/eval/...

eval-live:
	ORACLE_EVAL_LIVE=1 $(CGO_ENV) go test -v -count=1 -run TestEvalLive ./internal/eval/...

check: fmt-check vet test
