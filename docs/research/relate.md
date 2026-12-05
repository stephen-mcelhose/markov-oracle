# Research reference for Relate (relatedb)

Source repository: `/Users/stephen.mcelhose.ext/repos/relate`.
Go client module: `github.com/relatedb/relate/clients/go` (package `relate`, `go 1.22`, C ABI v2 via cgo).

Note on docs drift: `docs/reference/go-client.md` still mentions JSON param encoding, whereas the real implementation in `clients/go/relate.go` and `clients/go/params.go` uses typed C ABI v2 parameter builders directly. Trust `clients/go/*.go` and `docs/api/go/spec.md`.

## Go client API

### Entry points and handles (`clients/go/relate.go`)

```go
var ErrClosed = errors.New("relate: handle is closed")

func Open(uri string) (*Database, error)
func OpenReadOnly(uri string) (*Database, error)

func (d *Database) Close()
func (d *Database) Connect() (*Connection, error)
func (d *Database) ConnectNamespace(name string) (*Connection, error)
func (d *Database) Checkpoint() error

func (c *Connection) Close()
func (c *Connection) SetNamespace(name string) error
func (c *Connection) SetStatementTimeout(d time.Duration) error
func (c *Connection) Begin() error
func (c *Connection) Commit() (string, error)
func (c *Connection) Rollback() error
func (c *Connection) Query(cypher string) (*Result, error)
func (c *Connection) QueryParams(cypher string, params map[string]any) (*Result, error)
```

There is no exported `Params` struct; pass `map[string]any` to `QueryParams`.

### Results, errors, and values (`result.go`, `value.go`, `notification.go`)

- `Result` exposes `Columns []string`, `Rows [][]any`, `QueryType` (`"r"`, `"w"`, `"rw"`, `"s"`), `Namespace` (`"neo4j"`, `"system"`, `"system_ontologies"`), `Bookmark string`, `Stats` (11 mutation counters), `Notifications []Notification`, and `Plan *PlanDocument`.
- Decoded cell types in `Rows`: `nil`, `bool`, `int64`, `float64`, `string`, `[]any`, `map[string]any`, plus typed structs `Node`, `Relationship`, `Path`, `Date`, `LocalTime`, `Time`, `LocalDateTime`, `DateTime`, `Duration`, `Point`, `Vector`.
- Engine and boundary failures return `*relate.Error` (`Code`, `GQLStatus`, `Stage` in `compile`/`runtime`/`internal`, `Retryable bool`, `Message`). Match with `errors.As`. Closed-handle calls return plain `ErrClosed` (match with `errors.Is`).

## Concurrency and locking contracts

```mermaid
flowchart LR
    G1["Goroutine 1"] --> C1["Connection 1 (callsSerialize)"]
    G2["Goroutine 2"] --> C2["Connection 2 (callsSerialize)"]
    C1 --> DB["Shared *relate.Database (callsOverlap RWMutex)"]
    C2 --> DB
```

- `Database` uses `callsOverlap` (read side of `sync.RWMutex`), so one `*relate.Database` is safe to share across goroutines concurrently.
- `Connection` uses `callsSerialize` (write side of `sync.RWMutex`) because C ABI `relate_connection` allows only one in-flight call at a time. Sharing a single `*Connection` across goroutines serializes all queries. Open one `Connection` per request or maintain a small pool for parallel reads.
- `Close` takes the write lock, waits for in-flight calls to finish, and is idempotent.

### `Open` versus `OpenReadOnly`

- `Open(uri)` creates a missing store and allows writes and `Checkpoint()`.
- `OpenReadOnly(uri)` fails on a missing store and refuses all writes (`CREATE`, `MERGE`, `SET`, `DELETE`, DDL) and `Checkpoint()` with an error containing `read-only`.
- Store lock caveat (ADR-0136):
  - Single-file `.rl` bundle acquires an exclusive file lock, so a read-only reader cannot open the same `.rl` file while a writer holds it open.
  - Native Parquet directory store supports concurrent read-only readers alongside an active writer via shared identity lock plus writer lease.
  - `":memory:"` is process-ephemeral and requires no disk files.

## Parameter binding and transactions

### Parameter binding (`clients/go/params.go`)

- Supported Go types: `nil`, `bool`, signed/unsigned integers (`uint > math.MaxInt64` is refused), `float32`/`float64`, `string` (interior NUL allowed in data values), slices/arrays (note: `[]byte` binds as a Cypher LIST of INT), `map[string]T`, and structs (encoded as MAP via exported fields and `json` tags).
- Caveat: embedded Go structs bind as nested maps under the embedded field's name rather than being flattened.
- Interior NUL bytes in statement text, parameter key names, URIs, or namespace names are refused by `cString`.

### Transactions and checkpoints

- Auto-commit statements commit one WAL record each and return `Result.Bookmark` (`"relate:<n>"`) on writes.
- Explicit transactions (`Begin` / `Commit` / `Rollback`) share an overlay. A statement error inside an explicit transaction poisons the transaction until `Rollback()`.
- Write-write conflicts return `*relate.Error` with `Retryable == true` (`Neo.TransientError.Transaction.Outdated`).
- `Database.Checkpoint()` flushes the live graph to storage and rewrites `.relate/schema/` (`graph-type.cypher`, optional ontology file, `schema.cypher`). Hand-editing `.relate/schema/` causes open-time drift refusal until that mirror directory is deleted.

## Linking and build mechanics (macOS arm64)

`clients/go` embeds these cgo directives in `relate.go`, `params.go`, and `result.go`:

```c
#cgo CFLAGS: -I${SRCDIR}/include
#cgo LDFLAGS: -L${SRCDIR}/../../target/debug -L${SRCDIR}/../../target/release -lrelate_ffi
```

Current build artifacts in `/Users/stephen.mcelhose.ext/repos/relate`:

- `target/debug/librelate_ffi.dylib` (~110 MB) and `target/debug/librelate_ffi.a` (~919 MB) exist and are built for ABI v2.
- `target/release/` does not exist yet in this checkout.

Linking from an external module (`markov-oracle`):

1. Add `replace github.com/relatedb/relate/clients/go => ../relate/clients/go` in `go.mod`.
2. For dynamic linking in development: set `CGO_LDFLAGS="-L../relate/target/debug"` at build/test time and `DYLD_LIBRARY_PATH=../relate/target/debug` at run time.
3. For a self-contained static binary on macOS: copy `librelate_ffi.a` alone into a staging directory (the linker prefers `.dylib` when both coexist) and pass `CGO_LDFLAGS="-L<static-dir> -lrelate_ffi -framework CoreFoundation"`.

## Cypher dialect and limitations

### Supported features relevant to `markov-oracle`

- Property indexes: `CREATE INDEX idx_name IF NOT EXISTS FOR (n:Label) ON (n.prop)`.
- Full-text indexes: `CREATE FULLTEXT INDEX idx FOR (n:Label) ON EACH [n.title, n.body]`, queried with `SEARCH ... FULLTEXT INDEX ... LIMIT n` or `CALL db.index.fulltext.queryNodes(...)`.
- Constraints: `CREATE CONSTRAINT name [IF NOT EXISTS] FOR (n:Label) REQUIRE n.id IS UNIQUE` (also `IS NOT NULL`, `IS NODE KEY`). Note: `IF NOT EXISTS` is supported in the engine (`surfaces/relate-load/src/schema.rs`) even though `cypher-syntax.md` omits it from its short example block.
- Idempotent loading: `UNWIND $rows AS row MERGE (n:Label {id: row.id}) ON CREATE SET ... ON MATCH SET ...`.
- Multi-hop traversal: variable-length paths `-[:REL*1..3]->` (default max explicit bound 500 hops; unbounded `-[*]->` caps at 32 hops), `OPTIONAL MATCH`, `WITH`, `collect(...)`, `COLLECT { ... }`.
- String filtering: `CONTAINS`, `toLower(...)`, `=~` regex (note: `=~` performs whole-string matching, not substring matching, so substring regexes require `.*pattern.*`).
- Statement timeout: `Connection.SetStatementTimeout(d)` cancels runaway read queries with `Neo.ClientError.Transaction.TransactionTimedOutClientConfiguration` while keeping the connection usable.

### Dialect gotchas and unsupported features

- **No APOC**: Only a small set of graduated text helpers exist; do not rely on `apoc.*` procedures.
- **Multi-label MERGE**: `MERGE (n:A:B {id: $id})` matches only nodes already having both labels. Use single-label `MERGE (n:Primary {id: $id})` followed by `SET n:Secondary` (ADR-0401).
- **Full-text regex**: `/re/` regex syntax inside Lucene full-text queries is not implemented.
- **Ontology procedures**: `db.ontology.*` and the `system_ontologies` namespace require `RELATE_PREVIEW=ontology` at open time. Stick to standard graph nodes and Cypher `CREATE CONSTRAINT`/`CREATE INDEX` for zero-flag portability.
- **Working set**: Entire graph stays in RAM (hot queries never hit disk). Our full `markov` knowledge base (~200-400 nodes and ~1,000 edges) fits trivially in a few megabytes of memory.

## Storage formats

- **Parquet directory store** (default when path does not end in `.rl`): `manifest.json`, `nodes/*.parquet`, `relationships/*.parquet`, `wal/`, and `.relate/schema/`. Reloads fastest and allows concurrent readers beside a writer.
- **`.rl` single-file bundle** (path ending in `.rl`): zip archive of the store tree. Portable single artifact, but holds an exclusive file lock when opened for writing.
- **`:memory:`**: in-process WAL, zero disk I/O, ideal for fast unit tests.
