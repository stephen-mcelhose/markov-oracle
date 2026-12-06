package graph

import (
	"fmt"
	"sort"

	relate "github.com/relatedb/relate/clients/go"
	"github.com/stephen-mcelhose/markov-oracle/internal/kb"
	"github.com/stephen-mcelhose/markov-oracle/internal/schema"
)

// LoadStats summarizes the nodes per primary label and total relationships
// present after LoadKnowledgeGraph completes.
type LoadStats struct {
	Packages          int `json:"packages"`
	Files             int `json:"files"`
	Symbols           int `json:"symbols"`
	Errors            int `json:"errors"`
	Preconditions     int `json:"preconditions"`
	Invariants        int `json:"invariants"`
	Sources           int `json:"sources"`
	WikiPages         int `json:"wiki_pages"`
	Terms             int `json:"terms"`
	AntiTerms         int `json:"anti_terms"`
	InvariantSections int `json:"invariant_sections"`
	Personas          int `json:"personas"`
	SituationalMaxims int `json:"situational_maxims"`
	Runbooks          int `json:"runbooks"`
	Rules             int `json:"rules"`
	ShapeConstraints  int `json:"shape_constraints"`
	Edges             int `json:"edges"`
}

// TotalNodes returns the sum of all 16 primary node label counts.
func (s LoadStats) TotalNodes() int {
	return s.Packages + s.Files + s.Symbols + s.Errors +
		s.Preconditions + s.Invariants + s.Sources +
		s.WikiPages + s.Terms + s.AntiTerms +
		s.InvariantSections + s.Personas + s.SituationalMaxims +
		s.Runbooks + s.Rules + s.ShapeConstraints
}

type edgePair struct {
	from string
	to   string
}

// LoadKnowledgeGraph idempotently merges all SurfaceGraph and KnowledgeBundle
// nodes and relationships into db using single-label MERGE batches inside an
// explicit transaction, followed by db.Checkpoint().
func LoadKnowledgeGraph(db *relate.Database, surface *schema.SurfaceGraph, bundle *kb.KnowledgeBundle) (LoadStats, error) {
	if db == nil {
		return LoadStats{}, fmt.Errorf("%w: nil database", ErrInvalidInput)
	}
	if surface == nil && bundle == nil {
		return LoadStats{}, fmt.Errorf("%w: surface and bundle cannot both be nil", ErrInvalidInput)
	}

	conn, err := db.Connect()
	if err != nil {
		return LoadStats{}, fmt.Errorf("graph: connect: %w", err)
	}
	defer conn.Close()

	if err := ApplySchema(conn); err != nil {
		return LoadStats{}, err
	}

	if err := conn.Begin(); err != nil {
		return LoadStats{}, fmt.Errorf("graph: begin tx: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = conn.Rollback()
		}
	}()

	var stats LoadStats

	if surface != nil {
		if err := loadSurface(conn, surface, &stats); err != nil {
			return LoadStats{}, err
		}
	}

	if bundle != nil {
		if err := loadBundle(conn, surface, bundle, &stats); err != nil {
			return LoadStats{}, err
		}
	}

	edgeCount, err := countEdges(conn)
	if err != nil {
		return LoadStats{}, err
	}
	stats.Edges = int(edgeCount)

	if _, err := conn.Commit(); err != nil {
		return LoadStats{}, fmt.Errorf("graph: commit tx: %w", err)
	}
	committed = true

	if err := db.Checkpoint(); err != nil {
		return LoadStats{}, fmt.Errorf("graph: checkpoint: %w", err)
	}

	return stats, nil
}

func loadSurface(conn *relate.Connection, surface *schema.SurfaceGraph, stats *LoadStats) error {
	pkgRows := make([]map[string]any, 0, len(surface.Packages))
	fileRows := make([]map[string]any, 0, len(surface.FileByID))
	symRows := make([]map[string]any, 0, len(surface.SymbolByID))
	errRows := make([]map[string]any, 0, len(surface.ErrorByID))
	reqRows := make([]map[string]any, 0)
	invRows := make([]map[string]any, 0, len(surface.InvariantByID))
	srcRows := make([]map[string]any, 0, len(surface.Sources))

	var (
		pkgContainsFile []edgePair
		fileContainsSym []edgePair
		fileContainsErr []edgePair
		pkgDependsOn    []edgePair
		symRequires     []edgePair
		symThrows       []edgePair
		symProves       []edgePair
		symCitedIn      []edgePair
		symDelegatesTo  []edgePair
		symReceiver     []edgePair
		symRefSym       []edgePair
		symRefErr       []edgePair
		invRefSym       []edgePair
		invRefErr       []edgePair
	)

	for i := range surface.Packages {
		pkg := &surface.Packages[i]
		pkgRows = append(pkgRows, map[string]any{
			"id":             pkg.ID,
			"name":           pkg.Name,
			"import_path":    pkg.ImportPath,
			"dir":            pkg.Dir,
			"error_list":     nonNilStrings(pkg.ErrorList),
			"known_unknowns": nonNilStrings(pkg.KnownUnknowns),
		})
		for _, depID := range pkg.DependsOn {
			pkgDependsOn = append(pkgDependsOn, edgePair{from: pkg.ID, to: depID})
		}

		for j := range pkg.Files {
			f := &pkg.Files[j]
			fileRows = append(fileRows, map[string]any{
				"id":         f.ID,
				"package_id": f.PackageID,
				"path":       f.Path,
			})
			pkgContainsFile = append(pkgContainsFile, edgePair{from: pkg.ID, to: f.ID})

			for k := range f.Errors {
				e := &f.Errors[k]
				errRows = append(errRows, map[string]any{
					"id":           e.ID,
					"package_id":   e.PackageID,
					"package_name": pkg.Name,
					"file_id":      e.FileID,
					"name":         e.Name,
					"signature":    e.Signature,
				})
				fileContainsErr = append(fileContainsErr, edgePair{from: f.ID, to: e.ID})
			}

			for k := range f.Symbols {
				s := &f.Symbols[k]
				symRows = append(symRows, map[string]any{
					"id":             s.ID,
					"package_id":     s.PackageID,
					"package_name":   pkg.Name,
					"file_id":        s.FileID,
					"kind":           string(s.Kind),
					"name":           s.Name,
					"qualified_name": pkg.Name + "." + s.Name,
					"signature":      s.Signature,
					"def":            s.Def,
					"req":            s.Req,
					"err":            s.Err,
					"receiver_type":  s.ReceiverType,
					"delegates_to":   s.DelegatesTo,
				})
				fileContainsSym = append(fileContainsSym, edgePair{from: f.ID, to: s.ID})

				if s.Precondition != nil {
					reqRows = append(reqRows, map[string]any{
						"id":        s.Precondition.ID,
						"symbol_id": s.Precondition.SymbolID,
						"expr":      s.Precondition.Expr,
					})
					symRequires = append(symRequires, edgePair{from: s.ID, to: s.Precondition.ID})
				}
				for _, errID := range s.Throws {
					symThrows = append(symThrows, edgePair{from: s.ID, to: errID})
				}
				for m := range s.Sources {
					symCitedIn = append(symCitedIn, edgePair{from: s.ID, to: s.Sources[m].ID})
				}
				if s.DelegatesTo != "" {
					symDelegatesTo = append(symDelegatesTo, edgePair{from: s.ID, to: s.DelegatesTo})
				}
				if s.ReceiverType != "" {
					symReceiver = append(symReceiver, edgePair{from: s.ID, to: s.ReceiverType})
				}
				for _, ref := range s.References {
					if _, ok := surface.SymbolByID[ref]; ok {
						symRefSym = append(symRefSym, edgePair{from: s.ID, to: ref})
					} else if _, ok := surface.ErrorByID[ref]; ok {
						symRefErr = append(symRefErr, edgePair{from: s.ID, to: ref})
					}
				}
				for m := range s.Invariants {
					inv := &s.Invariants[m]
					invRows = append(invRows, map[string]any{
						"id":        inv.ID,
						"symbol_id": inv.SymbolID,
						"name":      inv.Name,
						"expr":      inv.Expr,
					})
					symProves = append(symProves, edgePair{from: s.ID, to: inv.ID})
					for _, ref := range inv.References {
						if _, ok := surface.SymbolByID[ref]; ok {
							invRefSym = append(invRefSym, edgePair{from: inv.ID, to: ref})
						} else if _, ok := surface.ErrorByID[ref]; ok {
							invRefErr = append(invRefErr, edgePair{from: inv.ID, to: ref})
						}
					}
				}
			}
		}
	}

	for _, src := range surface.Sources {
		srcRows = append(srcRows, map[string]any{
			"id":       src.ID,
			"citation": src.Citation,
			"url":      src.URL,
		})
	}

	nodeBatches := []struct {
		label string
		query string
		rows  []map[string]any
		count *int
	}{
		{
			label: "Package",
			query: `UNWIND $rows AS row
MERGE (n:Package {id: row.id})
SET n.name = row.name,
    n.import_path = row.import_path,
    n.dir = row.dir,
    n.error_list = row.error_list,
    n.known_unknowns = row.known_unknowns`,
			rows:  pkgRows,
			count: &stats.Packages,
		},
		{
			label: "File",
			query: `UNWIND $rows AS row
MERGE (n:File {id: row.id})
SET n.package_id = row.package_id,
    n.path = row.path`,
			rows:  fileRows,
			count: &stats.Files,
		},
		{
			label: "Symbol",
			query: `UNWIND $rows AS row
MERGE (n:Symbol {id: row.id})
SET n.package_id = row.package_id,
    n.package_name = row.package_name,
    n.file_id = row.file_id,
    n.kind = row.kind,
    n.name = row.name,
    n.qualified_name = row.qualified_name,
    n.signature = row.signature,
    n.def = row.def,
    n.req = row.req,
    n.err = row.err,
    n.receiver_type = row.receiver_type,
    n.delegates_to = row.delegates_to`,
			rows:  symRows,
			count: &stats.Symbols,
		},
		{
			label: "Error",
			query: `UNWIND $rows AS row
MERGE (n:Error {id: row.id})
SET n.package_id = row.package_id,
    n.package_name = row.package_name,
    n.file_id = row.file_id,
    n.name = row.name,
    n.signature = row.signature`,
			rows:  errRows,
			count: &stats.Errors,
		},
		{
			label: "Precondition",
			query: `UNWIND $rows AS row
MERGE (n:Precondition {id: row.id})
SET n.symbol_id = row.symbol_id,
    n.expr = row.expr`,
			rows:  reqRows,
			count: &stats.Preconditions,
		},
		{
			label: "Invariant",
			query: `UNWIND $rows AS row
MERGE (n:Invariant {id: row.id})
SET n.symbol_id = row.symbol_id,
    n.name = row.name,
    n.expr = row.expr`,
			rows:  invRows,
			count: &stats.Invariants,
		},
		{
			label: "Source",
			query: `UNWIND $rows AS row
MERGE (n:Source {id: row.id})
SET n.citation = row.citation,
    n.url = row.url`,
			rows:  srcRows,
			count: &stats.Sources,
		},
	}

	for _, b := range nodeBatches {
		if err := runRowsBatch(conn, b.label, b.query, b.rows); err != nil {
			return err
		}
		*b.count = len(b.rows)
	}

	edgeBatches := []struct {
		fromLabel string
		rel       string
		toLabel   string
		pairs     []edgePair
	}{
		{"Package", "CONTAINS", "File", pkgContainsFile},
		{"File", "CONTAINS", "Symbol", fileContainsSym},
		{"File", "CONTAINS", "Error", fileContainsErr},
		{"Package", "DEPENDS_ON", "Package", pkgDependsOn},
		{"Symbol", "REQUIRES", "Precondition", symRequires},
		{"Symbol", "THROWS", "Error", symThrows},
		{"Symbol", "PROVES", "Invariant", symProves},
		{"Symbol", "CITED_IN", "Source", symCitedIn},
		{"Symbol", "DELEGATES_TO", "Symbol", symDelegatesTo},
		{"Symbol", "RECEIVER", "Symbol", symReceiver},
		{"Symbol", "REFERENCES", "Symbol", symRefSym},
		{"Symbol", "REFERENCES", "Error", symRefErr},
		{"Invariant", "REFERENCES", "Symbol", invRefSym},
		{"Invariant", "REFERENCES", "Error", invRefErr},
	}

	for _, eb := range edgeBatches {
		if err := mergeEdges(conn, eb.fromLabel, eb.rel, eb.toLabel, eb.pairs); err != nil {
			return err
		}
	}

	return nil
}

func loadBundle(conn *relate.Connection, surface *schema.SurfaceGraph, bundle *kb.KnowledgeBundle, stats *LoadStats) error {
	isErrorID := func(id string) bool {
		return surface != nil && surface.ErrorByID[id] != nil
	}
	isPackageID := func(id string) bool {
		return surface != nil && surface.PackageByID[id] != nil
	}

	wikiRows := make([]map[string]any, 0, len(bundle.WikiPages))
	termRows := make([]map[string]any, 0, len(bundle.Terms))
	antiRows := make([]map[string]any, 0, len(bundle.AntiTerms))
	invSecRows := make([]map[string]any, 0, len(bundle.InvariantSections))
	personaRows := make([]map[string]any, 0, len(bundle.Personas))
	maximRows := make([]map[string]any, 0)
	runbookRows := make([]map[string]any, 0, len(bundle.Runbooks))
	ruleRows := make([]map[string]any, 0, len(bundle.Rules))
	shapeRows := make([]map[string]any, 0, len(bundle.ShapeConstraints))

	var (
		wikiLinksTo   []edgePair
		wikiDocPkg    []edgePair
		wikiDocSym    []edgePair
		wikiDocErr    []edgePair
		termMapsSym   []edgePair
		termMapsErr   []edgePair
		termMapsWiki  []edgePair
		termAvoids    []edgePair
		invSecGovSym  []edgePair
		invSecGovErr  []edgePair
		invSecGovInv  []edgePair
		personaMaxim  []edgePair
		maximAppPkg   []edgePair
		maximAppSym   []edgePair
		maximAppErr   []edgePair
		runbookCovPkg []edgePair
		runbookCovSym []edgePair
		runbookCovErr []edgePair
		ruleGovPkg    []edgePair
		ruleGovSym    []edgePair
		ruleGovErr    []edgePair
	)

	for _, p := range bundle.WikiPages {
		wikiRows = append(wikiRows, map[string]any{
			"id":          p.ID,
			"slug":        p.Slug,
			"category":    p.Category,
			"page_type":   p.PageType,
			"title":       p.Title,
			"description": p.Description,
			"resource":    p.Resource,
			"tags":        nonNilStrings(p.Tags),
			"body":        p.Body,
			"timestamp":   p.Timestamp,
		})
		for _, target := range p.LinksTo {
			wikiLinksTo = append(wikiLinksTo, edgePair{from: p.ID, to: target})
		}
		for _, pid := range p.DocumentsPackages {
			wikiDocPkg = append(wikiDocPkg, edgePair{from: p.ID, to: pid})
		}
		for _, sid := range p.DocumentsSymbols {
			if isErrorID(sid) {
				wikiDocErr = append(wikiDocErr, edgePair{from: p.ID, to: sid})
			} else {
				wikiDocSym = append(wikiDocSym, edgePair{from: p.ID, to: sid})
			}
		}
	}

	for _, t := range bundle.Terms {
		termRows = append(termRows, map[string]any{
			"id":          t.ID,
			"name":        t.Name,
			"category":    t.Category,
			"definition":  t.Definition,
			"avoid_terms": nonNilStrings(t.AvoidTerms),
		})
		for _, sid := range t.MapsToSymbols {
			if isErrorID(sid) {
				termMapsErr = append(termMapsErr, edgePair{from: t.ID, to: sid})
			} else {
				termMapsSym = append(termMapsSym, edgePair{from: t.ID, to: sid})
			}
		}
		for _, wid := range t.MapsToWiki {
			termMapsWiki = append(termMapsWiki, edgePair{from: t.ID, to: wid})
		}
	}

	for _, a := range bundle.AntiTerms {
		antiRows = append(antiRows, map[string]any{
			"id":   a.ID,
			"name": a.Name,
		})
		for _, termID := range a.AvoidedBy {
			termAvoids = append(termAvoids, edgePair{from: termID, to: a.ID})
		}
	}

	for _, sec := range bundle.InvariantSections {
		invSecRows = append(invSecRows, map[string]any{
			"id":                   sec.ID,
			"section_number":       sec.SectionNumber,
			"title":                sec.Title,
			"package":              sec.Package,
			"formula":              sec.Formula,
			"property_test_prefix": sec.PropertyTestPrefix,
		})
		for _, sid := range sec.GovernsSymbols {
			if isErrorID(sid) {
				invSecGovErr = append(invSecGovErr, edgePair{from: sec.ID, to: sid})
			} else {
				invSecGovSym = append(invSecGovSym, edgePair{from: sec.ID, to: sid})
			}
		}
		for _, invID := range sec.GovernsInvariants {
			invSecGovInv = append(invSecGovInv, edgePair{from: sec.ID, to: invID})
		}
	}

	for _, p := range bundle.Personas {
		personaRows = append(personaRows, map[string]any{
			"id":          p.ID,
			"title":       p.Title,
			"stage":       p.Stage,
			"description": p.Description,
		})
		for _, m := range p.Maxims {
			maximRows = append(maximRows, map[string]any{
				"id":              m.ID,
				"persona_id":      m.PersonaID,
				"number":          int64(m.Number),
				"name":            m.Name,
				"trigger_symptom": m.TriggerSymptom,
				"math_object":     m.MathObject,
				"guidance":        m.Guidance,
			})
			personaMaxim = append(personaMaxim, edgePair{from: p.ID, to: m.ID})
			for _, pid := range m.AppliesToPackages {
				maximAppPkg = append(maximAppPkg, edgePair{from: m.ID, to: pid})
			}
			for _, sid := range m.AppliesToSymbols {
				if isErrorID(sid) {
					maximAppErr = append(maximAppErr, edgePair{from: m.ID, to: sid})
				} else {
					maximAppSym = append(maximAppSym, edgePair{from: m.ID, to: sid})
				}
			}
		}
	}

	for _, rb := range bundle.Runbooks {
		runbookRows = append(runbookRows, map[string]any{
			"id":            rb.ID,
			"title":         rb.Title,
			"description":   rb.Description,
			"when_to_use":   rb.WhenToUse,
			"preconditions": rb.Preconditions,
			"steps":         rb.Steps,
			"verification":  rb.Verification,
		})
		for _, pid := range rb.CoversPackages {
			runbookCovPkg = append(runbookCovPkg, edgePair{from: rb.ID, to: pid})
		}
		for _, sid := range rb.CoversSymbols {
			if isErrorID(sid) {
				runbookCovErr = append(runbookCovErr, edgePair{from: rb.ID, to: sid})
			} else {
				runbookCovSym = append(runbookCovSym, edgePair{from: rb.ID, to: sid})
			}
		}
	}

	for _, r := range bundle.Rules {
		ruleRows = append(ruleRows, map[string]any{
			"id":       r.ID,
			"source":   r.Source,
			"category": r.Category,
			"modality": string(r.Modality),
			"title":    r.Title,
			"body":     r.Body,
			"scope":    r.Scope,
		})
		for _, target := range r.GovernsTargets {
			switch {
			case isPackageID(target):
				ruleGovPkg = append(ruleGovPkg, edgePair{from: r.ID, to: target})
			case isErrorID(target):
				ruleGovErr = append(ruleGovErr, edgePair{from: r.ID, to: target})
			default:
				ruleGovSym = append(ruleGovSym, edgePair{from: r.ID, to: target})
			}
		}
	}

	for _, sc := range bundle.ShapeConstraints {
		var minCount any
		if sc.MinCount != nil {
			minCount = int64(*sc.MinCount)
		}
		var maxCount any
		if sc.MaxCount != nil {
			maxCount = int64(*sc.MaxCount)
		}
		shapeRows = append(shapeRows, map[string]any{
			"id":           sc.ID,
			"shape_name":   sc.ShapeName,
			"target_class": sc.TargetClass,
			"path":         sc.Path,
			"pattern":      sc.Pattern,
			"min_count":    minCount,
			"max_count":    maxCount,
			"message":      sc.Message,
			"source_file":  sc.SourceFile,
		})
	}

	nodeBatches := []struct {
		label string
		query string
		rows  []map[string]any
		count *int
	}{
		{
			label: "WikiPage",
			query: `UNWIND $rows AS row
MERGE (n:WikiPage {id: row.id})
SET n.slug = row.slug,
    n.category = row.category,
    n.page_type = row.page_type,
    n.title = row.title,
    n.description = row.description,
    n.resource = row.resource,
    n.tags = row.tags,
    n.body = row.body,
    n.timestamp = row.timestamp`,
			rows:  wikiRows,
			count: &stats.WikiPages,
		},
		{
			label: "Term",
			query: `UNWIND $rows AS row
MERGE (n:Term {id: row.id})
SET n.name = row.name,
    n.category = row.category,
    n.definition = row.definition,
    n.avoid_terms = row.avoid_terms`,
			rows:  termRows,
			count: &stats.Terms,
		},
		{
			label: "AntiTerm",
			query: `UNWIND $rows AS row
MERGE (n:AntiTerm {id: row.id})
SET n.name = row.name`,
			rows:  antiRows,
			count: &stats.AntiTerms,
		},
		{
			label: "InvariantSection",
			query: `UNWIND $rows AS row
MERGE (n:InvariantSection {id: row.id})
SET n.section_number = row.section_number,
    n.title = row.title,
    n.package = row.package,
    n.formula = row.formula,
    n.property_test_prefix = row.property_test_prefix`,
			rows:  invSecRows,
			count: &stats.InvariantSections,
		},
		{
			label: "Persona",
			query: `UNWIND $rows AS row
MERGE (n:Persona {id: row.id})
SET n.title = row.title,
    n.stage = row.stage,
    n.description = row.description`,
			rows:  personaRows,
			count: &stats.Personas,
		},
		{
			label: "SituationalMaxim",
			query: `UNWIND $rows AS row
MERGE (n:SituationalMaxim {id: row.id})
SET n.persona_id = row.persona_id,
    n.number = row.number,
    n.name = row.name,
    n.trigger_symptom = row.trigger_symptom,
    n.math_object = row.math_object,
    n.guidance = row.guidance`,
			rows:  maximRows,
			count: &stats.SituationalMaxims,
		},
		{
			label: "Runbook",
			query: `UNWIND $rows AS row
MERGE (n:Runbook {id: row.id})
SET n.title = row.title,
    n.description = row.description,
    n.when_to_use = row.when_to_use,
    n.preconditions = row.preconditions,
    n.steps = row.steps,
    n.verification = row.verification`,
			rows:  runbookRows,
			count: &stats.Runbooks,
		},
		{
			label: "Rule",
			query: `UNWIND $rows AS row
MERGE (n:Rule {id: row.id})
SET n.source = row.source,
    n.category = row.category,
    n.modality = row.modality,
    n.title = row.title,
    n.body = row.body,
    n.scope = row.scope`,
			rows:  ruleRows,
			count: &stats.Rules,
		},
		{
			label: "ShapeConstraint",
			query: `UNWIND $rows AS row
MERGE (n:ShapeConstraint {id: row.id})
SET n.shape_name = row.shape_name,
    n.target_class = row.target_class,
    n.path = row.path,
    n.pattern = row.pattern,
    n.min_count = row.min_count,
    n.max_count = row.max_count,
    n.message = row.message,
    n.source_file = row.source_file`,
			rows:  shapeRows,
			count: &stats.ShapeConstraints,
		},
	}

	for _, b := range nodeBatches {
		if err := runRowsBatch(conn, b.label, b.query, b.rows); err != nil {
			return err
		}
		*b.count = len(b.rows)
	}

	edgeBatches := []struct {
		fromLabel string
		rel       string
		toLabel   string
		pairs     []edgePair
	}{
		{"WikiPage", "LINKS_TO", "WikiPage", wikiLinksTo},
		{"WikiPage", "DOCUMENTS", "Package", wikiDocPkg},
		{"WikiPage", "DOCUMENTS", "Symbol", wikiDocSym},
		{"WikiPage", "DOCUMENTS", "Error", wikiDocErr},
		{"Term", "MAPS_TO", "Symbol", termMapsSym},
		{"Term", "MAPS_TO", "Error", termMapsErr},
		{"Term", "MAPS_TO", "WikiPage", termMapsWiki},
		{"Term", "AVOIDS", "AntiTerm", termAvoids},
		{"InvariantSection", "GOVERNS", "Symbol", invSecGovSym},
		{"InvariantSection", "GOVERNS", "Error", invSecGovErr},
		{"InvariantSection", "GOVERNS", "Invariant", invSecGovInv},
		{"Persona", "HAS_MAXIM", "SituationalMaxim", personaMaxim},
		{"SituationalMaxim", "APPLIES_TO", "Package", maximAppPkg},
		{"SituationalMaxim", "APPLIES_TO", "Symbol", maximAppSym},
		{"SituationalMaxim", "APPLIES_TO", "Error", maximAppErr},
		{"Runbook", "COVERS", "Package", runbookCovPkg},
		{"Runbook", "COVERS", "Symbol", runbookCovSym},
		{"Runbook", "COVERS", "Error", runbookCovErr},
		{"Rule", "GOVERNS", "Package", ruleGovPkg},
		{"Rule", "GOVERNS", "Symbol", ruleGovSym},
		{"Rule", "GOVERNS", "Error", ruleGovErr},
	}

	for _, eb := range edgeBatches {
		if err := mergeEdges(conn, eb.fromLabel, eb.rel, eb.toLabel, eb.pairs); err != nil {
			return err
		}
	}

	if len(shapeRows) > 0 {
		if err := linkShapeConstraints(conn); err != nil {
			return err
		}
	}

	return nil
}

// linkShapeConstraints wires (:ShapeConstraint)-[:CONSTRAINS]->(target) edges
// for matching domain node classes (Package, File, Error, Source, Invariant,
// Persona, Runbook, and Symbol by kind: Function, Method, Type).
func linkShapeConstraints(conn *relate.Connection) error {
	directLabelTargets := []string{
		"Package",
		"File",
		"Error",
		"Source",
		"Invariant",
		"Persona",
		"Runbook",
	}
	for _, label := range directLabelTargets {
		q := fmt.Sprintf(
			"MATCH (sc:ShapeConstraint {target_class: $tc}), (t:%s) MERGE (sc)-[:CONSTRAINS]->(t)",
			label,
		)
		if _, err := conn.QueryParams(q, map[string]any{"tc": label}); err != nil {
			return fmt.Errorf("graph: link ShapeConstraint -> %s: %w", label, err)
		}
	}

	symbolKinds := []string{"Function", "Method", "Type"}
	for _, kind := range symbolKinds {
		q := "MATCH (sc:ShapeConstraint {target_class: $kind}), (s:Symbol {kind: $kind}) MERGE (sc)-[:CONSTRAINS]->(s)"
		if _, err := conn.QueryParams(q, map[string]any{"kind": kind}); err != nil {
			return fmt.Errorf("graph: link ShapeConstraint -> Symbol(%s): %w", kind, err)
		}
	}

	return nil
}

func runRowsBatch(conn *relate.Connection, label, query string, rows []map[string]any) error {
	if len(rows) == 0 {
		return nil
	}
	if _, err := conn.QueryParams(query, map[string]any{"rows": rows}); err != nil {
		return fmt.Errorf("graph: merge %s nodes: %w", label, err)
	}
	return nil
}

func mergeEdges(conn *relate.Connection, fromLabel, rel, toLabel string, pairs []edgePair) error {
	deduped := dedupeEdgePairs(pairs)
	if len(deduped) == 0 {
		return nil
	}
	rows := make([]map[string]any, len(deduped))
	for i, p := range deduped {
		rows[i] = map[string]any{"from": p.from, "to": p.to}
	}
	q := fmt.Sprintf(
		"UNWIND $rows AS row MATCH (a:%s {id: row.from}), (b:%s {id: row.to}) MERGE (a)-[:%s]->(b)",
		fromLabel, toLabel, rel,
	)
	if _, err := conn.QueryParams(q, map[string]any{"rows": rows}); err != nil {
		return fmt.Errorf("graph: merge (%s)-[:%s]->(%s): %w", fromLabel, rel, toLabel, err)
	}
	return nil
}

func dedupeEdgePairs(pairs []edgePair) []edgePair {
	if len(pairs) == 0 {
		return nil
	}
	seen := make(map[edgePair]struct{}, len(pairs))
	out := make([]edgePair, 0, len(pairs))
	for _, p := range pairs {
		if p.from == "" || p.to == "" {
			continue
		}
		if _, ok := seen[p]; ok {
			continue
		}
		seen[p] = struct{}{}
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].from != out[j].from {
			return out[i].from < out[j].from
		}
		return out[i].to < out[j].to
	})
	return out
}

func countEdges(conn *relate.Connection) (int64, error) {
	res, err := conn.Query("MATCH ()-[r]->() RETURN count(r)")
	if err != nil {
		return 0, fmt.Errorf("graph: count edges: %w", err)
	}
	if len(res.Rows) == 0 || len(res.Rows[0]) == 0 {
		return 0, nil
	}
	return asInt64(res.Rows[0][0]), nil
}

func nonNilStrings(in []string) []string {
	if len(in) == 0 {
		return []string{}
	}
	out := make([]string, len(in))
	copy(out, in)
	return out
}
