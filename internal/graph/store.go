package graph

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode"

	relate "github.com/relatedb/relate/clients/go"
)

const (
	// DefaultStatementTimeout bounds individual read queries against runaway traversals.
	DefaultStatementTimeout = 2 * time.Second
)

var (
	// ErrNotFound reports a symbol or entity lookup with no matching node.
	ErrNotFound = errors.New("graph: not found")
	// ErrReadOnly reports a rejected write or schema-mutation Cypher statement.
	ErrReadOnly = errors.New("graph: read-only store refuses write statements")
	// ErrInvalidInput reports an invalid caller argument at the store boundary.
	ErrInvalidInput = errors.New("graph: invalid input")
)

type readConfig struct {
	timeout time.Duration
}

// ReadOption configures a ReadStore handle.
type ReadOption func(*readConfig)

// WithStatementTimeout overrides the per-query Relate statement timeout.
// A zero duration disables the timeout; negative durations are rejected.
func WithStatementTimeout(d time.Duration) ReadOption {
	return func(cfg *readConfig) {
		cfg.timeout = d
	}
}

// ReadStore serves concurrent read-only queries over a shared *relate.Database.
// A bounded pool of warm *relate.Connection handles allows concurrent goroutines
// to overlap without serializing on one connection or recreating connections on
// every query.
type ReadStore struct {
	db            *relate.Database
	ownsDB        bool
	timeout       time.Duration
	readOnlyGuard bool

	mu     sync.Mutex
	closed bool
	pool   chan *relate.Connection
}

const defaultConnPoolSize = 8

// OpenReadOnly opens an existing Relate database (Parquet directory or .rl
// bundle) in read-only mode. Relate refuses all write statements at the engine
// boundary.
func OpenReadOnly(uri string, opts ...ReadOption) (*ReadStore, error) {
	if strings.TrimSpace(uri) == "" {
		return nil, fmt.Errorf("%w: database uri MUST be non-empty", ErrInvalidInput)
	}
	cfg := readConfig{timeout: DefaultStatementTimeout}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	if cfg.timeout < 0 {
		return nil, fmt.Errorf("%w: statement timeout MUST NOT be negative", ErrInvalidInput)
	}

	db, err := relate.OpenReadOnly(uri)
	if err != nil {
		return nil, fmt.Errorf("graph: open read-only %q: %w", uri, err)
	}
	return &ReadStore{
		db:            db,
		ownsDB:        true,
		timeout:       cfg.timeout,
		readOnlyGuard: false,
		pool:          make(chan *relate.Connection, defaultConnPoolSize),
	}, nil
}

// NewReadStoreFromDB wraps an already-open *relate.Database (for example an
// in-memory ":memory:" test database) as a read-only store. Because ":memory:"
// handles are writable at the Relate engine layer, this constructor enables a
// read-only statement guard on RunReadCypher and does not close db in Close.
func NewReadStoreFromDB(db *relate.Database, opts ...ReadOption) *ReadStore {
	cfg := readConfig{timeout: DefaultStatementTimeout}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	if cfg.timeout < 0 {
		cfg.timeout = DefaultStatementTimeout
	}
	return &ReadStore{
		db:            db,
		ownsDB:        false,
		timeout:       cfg.timeout,
		readOnlyGuard: true,
	}
}

// Close drains pooled connections and releases the underlying *relate.Database
// when owned by ReadStore.
func (s *ReadStore) Close() {
	if s == nil {
		return
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	pool := s.pool
	s.mu.Unlock()

	if pool != nil {
		for {
			select {
			case c := <-pool:
				if c != nil {
					c.Close()
				}
			default:
				goto drained
			}
		}
	}
drained:
	if s.db != nil && s.ownsDB {
		s.db.Close()
	}
}

func (s *ReadStore) acquireConn() (*relate.Connection, error) {
	if s == nil || s.db == nil {
		return nil, relate.ErrClosed
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil, relate.ErrClosed
	}
	pool := s.pool
	s.mu.Unlock()

	if pool != nil {
		select {
		case c := <-pool:
			if c != nil {
				return c, nil
			}
		default:
		}
	}

	conn, err := s.db.Connect()
	if err != nil {
		return nil, err
	}
	if s.timeout > 0 {
		if err := conn.SetStatementTimeout(s.timeout); err != nil {
			conn.Close()
			return nil, err
		}
	}
	return conn, nil
}

func (s *ReadStore) releaseConn(conn *relate.Connection) {
	if conn == nil {
		return
	}
	s.mu.Lock()
	closed := s.closed
	pool := s.pool
	s.mu.Unlock()
	if closed || pool == nil {
		conn.Close()
		return
	}
	select {
	case pool <- conn:
	default:
		conn.Close()
	}
}

func (s *ReadStore) withConn(fn func(conn *relate.Connection) error) error {
	conn, err := s.acquireConn()
	if err != nil {
		return err
	}
	defer s.releaseConn(conn)
	return fn(conn)
}

var writeKeywords = map[string]struct{}{
	"CREATE": {},
	"MERGE":  {},
	"DELETE": {},
	"DETACH": {},
	"SET":    {},
	"REMOVE": {},
	"DROP":   {},
	"LOAD":   {},
}

// isWriteCypher scans Cypher outside string literals, backticked identifiers,
// and comments for mutating or DDL keywords.
func isWriteCypher(cypher string) bool {
	stripped := stripCypherLiteralsAndComments(cypher)
	var tok strings.Builder
	flush := func() bool {
		if tok.Len() == 0 {
			return false
		}
		w := strings.ToUpper(tok.String())
		tok.Reset()
		_, isWrite := writeKeywords[w]
		return isWrite
	}

	for _, r := range stripped {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' {
			tok.WriteRune(r)
			continue
		}
		if flush() {
			return true
		}
	}
	return flush()
}

func stripCypherLiteralsAndComments(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	n := len(s)
	for i := 0; i < n; i++ {
		c := s[i]
		if c == '\'' || c == '"' || c == '`' {
			quote := c
			b.WriteByte(' ')
			i++
			for i < n {
				if s[i] == '\\' && quote != '`' {
					i += 2
					continue
				}
				if s[i] == quote {
					if quote == '`' && i+1 < n && s[i+1] == '`' {
						i += 2
						continue
					}
					break
				}
				i++
			}
			continue
		}
		if c == '/' && i+1 < n && s[i+1] == '/' {
			b.WriteByte(' ')
			i += 2
			for i < n && s[i] != '\n' {
				i++
			}
			continue
		}
		if c == '/' && i+1 < n && s[i+1] == '*' {
			b.WriteByte(' ')
			i += 2
			for i+1 < n && !(s[i] == '*' && s[i+1] == '/') {
				i++
			}
			i++
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}
