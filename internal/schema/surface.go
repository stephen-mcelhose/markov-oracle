package schema

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"strings"
)

var (
	// ErrInvalidSurface reports malformed JSON-LD or schema violations in surface.jsonld.
	ErrInvalidSurface = errors.New("schema: invalid surface graph")
	// ErrDanglingReference reports an IRI edge whose target does not exist in the graph.
	ErrDanglingReference = errors.New("schema: dangling IRI reference")
	// ErrDuplicateID reports two nodes sharing the same IRI.
	ErrDuplicateID = errors.New("schema: duplicate node ID")
)

var reBacktickErr = regexp.MustCompile("`(Err[A-Z][A-Za-z0-9]*)`")

type rawSource struct {
	Type     string `json:"@type"`
	Citation string `json:"citation"`
	URL      string `json:"url"`
}

type rawInvariant struct {
	ID         string   `json:"@id"`
	Type       string   `json:"@type"`
	Name       string   `json:"name"`
	Expr       string   `json:"expr"`
	References []string `json:"references"`
}

type rawSymbol struct {
	ID           string         `json:"@id"`
	Type         string         `json:"@type"`
	Name         string         `json:"name"`
	Signature    string         `json:"signature"`
	Def          string         `json:"def"`
	Req          string         `json:"req"`
	Err          string         `json:"err"`
	ReceiverType string         `json:"receiverType"`
	DelegatesTo  string         `json:"delegatesTo"`
	References   []string       `json:"references"`
	Sources      []rawSource    `json:"src"`
	Invariants   []rawInvariant `json:"invariants"`
}

type rawFile struct {
	ID      string      `json:"@id"`
	Type    string      `json:"@type"`
	Path    string      `json:"path"`
	Symbols []rawSymbol `json:"symbols"`
}

// ParseSurfaceFile opens and parses a surface.jsonld file from disk.
func ParseSurfaceFile(path string) (*SurfaceGraph, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open surface file %q: %w", path, err)
	}
	defer f.Close()
	return ParseSurface(f)
}

// ParseSurface decodes markov's surface.jsonld into a validated SurfaceGraph.
// It accepts both "layer1" and "markov" as the top-level root package key and
// normalizes them to package "markov".
func ParseSurface(r io.Reader) (*SurfaceGraph, error) {
	var root map[string]json.RawMessage
	if err := json.NewDecoder(r).Decode(&root); err != nil {
		return nil, fmt.Errorf("%w: decode json: %v", ErrInvalidSurface, err)
	}

	var id, typ, module string
	if raw, ok := root["@id"]; ok {
		_ = json.Unmarshal(raw, &id)
	}
	if raw, ok := root["@type"]; ok {
		_ = json.Unmarshal(raw, &typ)
	}
	if raw, ok := root["module"]; ok {
		_ = json.Unmarshal(raw, &module)
	}
	if id == "" || typ != "SurfaceGraph" || module == "" {
		return nil, fmt.Errorf("%w: missing required @id, @type=SurfaceGraph, or module", ErrInvalidSurface)
	}

	g := &SurfaceGraph{
		ID:            id,
		Module:        module,
		PackageByID:   make(map[string]*PackageNode),
		FileByID:      make(map[string]*FileNode),
		SymbolByID:    make(map[string]*SymbolNode),
		ErrorByID:     make(map[string]*ErrorNode),
		InvariantByID: make(map[string]*InvariantNode),
	}

	pkgKeys := extractPackageKeys(root)
	if len(pkgKeys) == 0 {
		return nil, fmt.Errorf("%w: no Package entries found", ErrInvalidSurface)
	}

	sourceSeen := make(map[string]SourceNode)
	seenNodeIDs := make(map[string]struct{})
	errorIDByName := make(map[string]string)

	for _, key := range pkgKeys {
		pkgNode, err := parsePackage(key, root[key], seenNodeIDs, sourceSeen, errorIDByName)
		if err != nil {
			return nil, err
		}
		g.Packages = append(g.Packages, pkgNode)
	}

	// Build stable pointer indexes after all slices are finalized.
	for i := range g.Packages {
		pkg := &g.Packages[i]
		g.PackageByID[pkg.ID] = pkg
		for j := range pkg.Files {
			f := &pkg.Files[j]
			g.FileByID[f.ID] = f
			for k := range f.Errors {
				e := &f.Errors[k]
				g.ErrorByID[e.ID] = e
			}
			for k := range f.Symbols {
				s := &f.Symbols[k]
				g.SymbolByID[s.ID] = s
				for m := range s.Invariants {
					inv := &s.Invariants[m]
					g.InvariantByID[inv.ID] = inv
				}
			}
		}
	}

	for _, src := range sourceSeen {
		g.Sources = append(g.Sources, src)
	}
	sort.Slice(g.Sources, func(i, j int) bool { return g.Sources[i].ID < g.Sources[j].ID })

	if err := resolveAndValidateEdges(g, errorIDByName); err != nil {
		return nil, err
	}
	return g, nil
}

func extractPackageKeys(root map[string]json.RawMessage) []string {
	var keys []string
	for k, raw := range root {
		var probe struct {
			Type string `json:"@type"`
		}
		if json.Unmarshal(raw, &probe) == nil && probe.Type == "Package" {
			keys = append(keys, k)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		ni, nj := NormalizePackageKey(keys[i]), NormalizePackageKey(keys[j])
		if ni == "markov" && nj != "markov" {
			return true
		}
		if nj == "markov" && ni != "markov" {
			return false
		}
		return ni < nj
	})
	return keys
}

func parsePackage(
	key string,
	raw json.RawMessage,
	seenNodeIDs map[string]struct{},
	sourceSeen map[string]SourceNode,
	errorIDByName map[string]string,
) (PackageNode, error) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return PackageNode{}, fmt.Errorf("%w: package %q: %v", ErrInvalidSurface, key, err)
	}

	var meta struct {
		ID            string   `json:"@id"`
		Package       string   `json:"package"`
		ImportPath    string   `json:"importPath"`
		Dir           string   `json:"dir"`
		DependsOn     []string `json:"dependsOn"`
		Files         []string `json:"files"`
		ErrorList     []string `json:"errorList"`
		KnownUnknowns []string `json:"known_unknowns"`
	}
	if err := json.Unmarshal(raw, &meta); err != nil {
		return PackageNode{}, fmt.Errorf("%w: package %q metadata: %v", ErrInvalidSurface, key, err)
	}
	if meta.Package == "" {
		meta.Package = NormalizePackageKey(key)
	}
	if meta.ID == "" || meta.ImportPath == "" {
		return PackageNode{}, fmt.Errorf("%w: package %q missing @id or importPath", ErrInvalidSurface, key)
	}
	if err := claimID(seenNodeIDs, meta.ID); err != nil {
		return PackageNode{}, err
	}

	pkg := PackageNode{
		ID:            meta.ID,
		Name:          meta.Package,
		ImportPath:    meta.ImportPath,
		Dir:           meta.Dir,
		DependsOn:     meta.DependsOn,
		ErrorList:     meta.ErrorList,
		KnownUnknowns: meta.KnownUnknowns,
	}

	filesByPath := make(map[string]rawFile)
	var extraPaths []string
	for fk, fraw := range obj {
		if fk == "files" || fk == "dependsOn" || fk == "errorList" || fk == "known_unknowns" {
			continue
		}
		var rf rawFile
		if json.Unmarshal(fraw, &rf) == nil && rf.Type == "File" {
			if rf.ID == "" || rf.Path == "" {
				return PackageNode{}, fmt.Errorf("%w: package %q file %q missing @id or path", ErrInvalidSurface, pkg.Name, fk)
			}
			filesByPath[rf.Path] = rf
			extraPaths = append(extraPaths, rf.Path)
		}
	}

	orderedPaths := make([]string, 0, len(filesByPath))
	usedPath := make(map[string]bool)
	for _, p := range meta.Files {
		if _, ok := filesByPath[p]; ok && !usedPath[p] {
			orderedPaths = append(orderedPaths, p)
			usedPath[p] = true
		}
	}
	sort.Strings(extraPaths)
	for _, p := range extraPaths {
		if !usedPath[p] {
			orderedPaths = append(orderedPaths, p)
			usedPath[p] = true
		}
	}

	for _, path := range orderedPaths {
		rf := filesByPath[path]
		if err := claimID(seenNodeIDs, rf.ID); err != nil {
			return PackageNode{}, err
		}
		fn := FileNode{
			ID:        rf.ID,
			PackageID: pkg.ID,
			Path:      rf.Path,
		}
		for _, rs := range rf.Symbols {
			if rs.ID == "" || rs.Name == "" || rs.Signature == "" {
				return PackageNode{}, fmt.Errorf("%w: file %q contains symbol missing @id, name, or signature", ErrInvalidSurface, rf.Path)
			}
			kind := SymbolKind(rs.Type)
			if !kind.Valid() {
				return PackageNode{}, fmt.Errorf("%w: symbol %q has unknown @type %q", ErrInvalidSurface, rs.ID, rs.Type)
			}
			if err := claimID(seenNodeIDs, rs.ID); err != nil {
				return PackageNode{}, err
			}

			if kind == SymbolKindError {
				fn.Errors = append(fn.Errors, ErrorNode{
					ID:        rs.ID,
					PackageID: pkg.ID,
					FileID:    fn.ID,
					Name:      rs.Name,
					Signature: rs.Signature,
				})
				errorIDByName[rs.Name] = rs.ID
				continue
			}

			sym := SymbolNode{
				ID:           rs.ID,
				PackageID:    pkg.ID,
				FileID:       fn.ID,
				Kind:         kind,
				Name:         rs.Name,
				Signature:    rs.Signature,
				Def:          rs.Def,
				Req:          rs.Req,
				Err:          rs.Err,
				ReceiverType: rs.ReceiverType,
				DelegatesTo:  rs.DelegatesTo,
				References:   rs.References,
			}
			if strings.TrimSpace(rs.Req) != "" {
				sym.Precondition = &PreconditionNode{
					ID:       preconditionID(rs.ID),
					SymbolID: rs.ID,
					Expr:     strings.TrimSpace(rs.Req),
				}
			}
			for _, rsrc := range rs.Sources {
				if strings.TrimSpace(rsrc.Citation) == "" {
					return PackageNode{}, fmt.Errorf("%w: symbol %q has empty source citation", ErrInvalidSurface, rs.ID)
				}
				src := SourceNode{
					ID:       sourceID(rsrc.Citation, rsrc.URL),
					Citation: strings.TrimSpace(rsrc.Citation),
					URL:      strings.TrimSpace(rsrc.URL),
				}
				sourceSeen[src.ID] = src
				sym.Sources = append(sym.Sources, src)
			}
			for _, rinv := range rs.Invariants {
				if rinv.ID == "" || rinv.Name == "" || rinv.Expr == "" {
					return PackageNode{}, fmt.Errorf("%w: symbol %q has invariant missing @id, name, or expr", ErrInvalidSurface, rs.ID)
				}
				if err := claimID(seenNodeIDs, rinv.ID); err != nil {
					return PackageNode{}, err
				}
				sym.Invariants = append(sym.Invariants, InvariantNode{
					ID:         rinv.ID,
					SymbolID:   rs.ID,
					Name:       rinv.Name,
					Expr:       rinv.Expr,
					References: rinv.References,
				})
			}
			fn.Symbols = append(fn.Symbols, sym)
		}
		pkg.Files = append(pkg.Files, fn)
	}

	return pkg, nil
}

func resolveAndValidateEdges(g *SurfaceGraph, errorIDByName map[string]string) error {
	for i := range g.Packages {
		pkg := &g.Packages[i]
		for _, depID := range pkg.DependsOn {
			if _, ok := g.PackageByID[depID]; !ok {
				return fmt.Errorf("%w: package %q dependsOn unknown package %q", ErrDanglingReference, pkg.ID, depID)
			}
		}
		for j := range pkg.Files {
			f := &pkg.Files[j]
			for k := range f.Symbols {
				s := &f.Symbols[k]
				if s.ReceiverType != "" {
					if _, ok := g.SymbolByID[s.ReceiverType]; !ok {
						return fmt.Errorf("%w: symbol %q receiverType %q not found", ErrDanglingReference, s.ID, s.ReceiverType)
					}
				}
				if s.DelegatesTo != "" {
					if _, ok := g.SymbolByID[s.DelegatesTo]; !ok {
						return fmt.Errorf("%w: symbol %q delegatesTo %q not found", ErrDanglingReference, s.ID, s.DelegatesTo)
					}
				}
				throwsSeen := make(map[string]bool)
				for _, ref := range s.References {
					_, isSym := g.SymbolByID[ref]
					_, isErr := g.ErrorByID[ref]
					if !isSym && !isErr {
						return fmt.Errorf("%w: symbol %q references unknown IRI %q", ErrDanglingReference, s.ID, ref)
					}
					if isErr && !throwsSeen[ref] {
						s.Throws = append(s.Throws, ref)
						throwsSeen[ref] = true
					}
				}
				for _, match := range reBacktickErr.FindAllStringSubmatch(s.Err, -1) {
					if errID, ok := errorIDByName[match[1]]; ok && !throwsSeen[errID] {
						s.Throws = append(s.Throws, errID)
						throwsSeen[errID] = true
					}
				}
				sort.Strings(s.Throws)

				for m := range s.Invariants {
					inv := &s.Invariants[m]
					for _, ref := range inv.References {
						_, isSym := g.SymbolByID[ref]
						_, isErr := g.ErrorByID[ref]
						if !isSym && !isErr {
							return fmt.Errorf("%w: invariant %q references unknown IRI %q", ErrDanglingReference, inv.ID, ref)
						}
					}
				}
			}
		}
	}
	return nil
}

func claimID(seen map[string]struct{}, id string) error {
	if _, exists := seen[id]; exists {
		return fmt.Errorf("%w: %s", ErrDuplicateID, id)
	}
	seen[id] = struct{}{}
	return nil
}

func preconditionID(symbolID string) string {
	const prefix = "urn:markov:sym:"
	if strings.HasPrefix(symbolID, prefix) {
		return "urn:markov:req:" + strings.TrimPrefix(symbolID, prefix)
	}
	return symbolID + ":req"
}

func sourceID(citation, url string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(citation) + "|" + strings.TrimSpace(url)))
	return "urn:markov:src:" + hex.EncodeToString(sum[:8])
}

// Counts summarizes the parsed SurfaceGraph for verification and telemetry.
type Counts struct {
	Packages   int
	Files      int
	Symbols    int
	Errors     int
	Invariants int
	Sources    int
}

// Counts returns total node counts across the graph.
// Symbols includes Error nodes to match markov's tools/surface reporting.
func (g *SurfaceGraph) Counts() Counts {
	totalSourceRefs := 0
	for _, s := range g.SymbolByID {
		totalSourceRefs += len(s.Sources)
	}
	return Counts{
		Packages:   len(g.Packages),
		Files:      len(g.FileByID),
		Symbols:    len(g.SymbolByID) + len(g.ErrorByID),
		Errors:     len(g.ErrorByID),
		Invariants: len(g.InvariantByID),
		Sources:    totalSourceRefs,
	}
}
