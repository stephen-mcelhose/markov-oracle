# Multi-stage Dockerfile: builds Rust relate-ffi on Linux x86_64, then compiles Go binaries
FROM rust:1.85-bookworm AS rust-builder
WORKDIR /src/relate
RUN apt-get update && apt-get install -y --no-install-recommends clang llvm libclang-dev pkg-config cmake git ca-certificates && rm -rf /var/lib/apt/lists/*
RUN git clone https://github.com/relatedb/relate.git . && git checkout 78738a27b4e292829e6785e9b9ec6b19da5c1588
RUN cargo build --release -p relate-ffi

FROM golang:1.24-bookworm AS go-builder
WORKDIR /src/markov-oracle
COPY --from=rust-builder /src/relate /src/relate

# Clone markov and adk-go pinned to exact compatible commits
RUN git clone https://github.com/stephen-mcelhose/markov.git /src/markov && cd /src/markov && git checkout v0.1.0
RUN git clone https://github.com/google/adk-go.git /src/adk-go && cd /src/adk-go && git checkout da1d6a560463aba60c28bee44ab1ece320c29c83

COPY . .

ENV RELATE_LIB_DIR=/src/relate/target/release
ENV CGO_LDFLAGS="-L${RELATE_LIB_DIR} -Wl,-rpath,\$ORIGIN/../lib -Wl,-rpath,${RELATE_LIB_DIR}"
ENV CGO_ENABLED=1

RUN mkdir -p bin lib && \
    cp /src/relate/target/release/librelate_ffi.so lib/ && \
    go build -o bin/oracle-ingest ./cmd/oracle-ingest && \
    go build -o bin/markov-oracle ./cmd/markov-oracle && \
    go build -o bin/markov-oracle-mcp ./cmd/markov-oracle-mcp

# Final runtime image
FROM debian:bookworm-slim
WORKDIR /app
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates bash curl && rm -rf /var/lib/apt/lists/*

COPY --from=go-builder /src/markov-oracle/bin /app/bin
COPY --from=go-builder /src/markov-oracle/lib /app/lib
COPY --from=go-builder /src/markov-oracle/data /app/data
COPY --from=go-builder /src/markov-oracle/.env.example /app/.env.example
COPY --from=go-builder /src/markov /src/markov

ENV LD_LIBRARY_PATH=/app/lib:${LD_LIBRARY_PATH:-}
ENV ORACLE_DB_PATH=/app/data/markov.rl
ENV ORACLE_MARKOV_DIR=/src/markov

EXPOSE 8080
ENTRYPOINT ["/app/bin/markov-oracle"]
CMD ["web"]
