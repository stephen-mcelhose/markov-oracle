package kb

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/stephen-mcelhose/markov-oracle/internal/schema"
)

type wikiFrontmatter struct {
	Type        string   `yaml:"type"`
	Title       string   `yaml:"title"`
	Description string   `yaml:"description"`
	Resource    string   `yaml:"resource"`
	Tags        []string `yaml:"tags"`
	Timestamp   string   `yaml:"timestamp"`
}

var (
	reMarkdownLink = regexp.MustCompile(`!?\[[^\]]*\]\(([^)\s]+)(?:\s+"[^"]*")?\)`)
	wikiSlugToPkg  = map[string]string{
		"core":    "markov",
		"reduce":  "reduce",
		"solve":   "solve",
		"infer":   "infer",
		"control": "control",
	}
)

// ParseWikiDir walks docs/wiki/**/*.md and parses every Markdown page into a
// deterministic, ID-sorted slice of WikiPage nodes.
func ParseWikiDir(wikiDir string, surface *schema.SurfaceGraph) ([]WikiPage, error) {
	idx := newSurfaceIndex(surface)
	var pages []WikiPage

	err := filepath.WalkDir(wikiDir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || !strings.HasSuffix(d.Name(), ".md") {
			return nil
		}
		rel, err := filepath.Rel(wikiDir, p)
		if err != nil {
			return fmt.Errorf("wiki rel path %q: %w", p, err)
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return fmt.Errorf("read wiki page %q: %w", p, err)
		}
		page, err := parseWikiPageWithIndex(rel, string(raw), idx)
		if err != nil {
			return err
		}
		pages = append(pages, page)
		return nil
	})
	if err != nil {
		return nil, err
	}

	sort.Slice(pages, func(i, j int) bool { return pages[i].ID < pages[j].ID })
	return pages, nil
}

// ParseWikiPage parses a single wiki Markdown document given its path relative
// to docs/wiki/ (for example, "core.md" or "math/schur-complement.md").
func ParseWikiPage(relPath, content string, surface *schema.SurfaceGraph) (WikiPage, error) {
	return parseWikiPageWithIndex(relPath, content, newSurfaceIndex(surface))
}

func parseWikiPageWithIndex(relPath, content string, idx *surfaceIndex) (WikiPage, error) {
	cleanRel := strings.TrimPrefix(path.Clean(filepath.ToSlash(relPath)), "./")
	cleanRel = strings.TrimPrefix(cleanRel, "/")
	slug := strings.TrimSuffix(cleanRel, ".md")
	id := "urn:markov:wiki:" + slug

	category := "root"
	if slash := strings.IndexByte(slug, '/'); slash != -1 {
		category = slug[:slash]
	}

	fmRaw, body, hasFM, err := splitFrontmatter(content)
	if err != nil {
		return WikiPage{}, fmt.Errorf("%w: %s: %v", ErrInvalidFrontmatter, cleanRel, err)
	}

	page := WikiPage{
		ID:       id,
		Slug:     slug,
		Category: category,
		Body:     body,
	}

	if hasFM {
		var fm wikiFrontmatter
		if err := unmarshalFrontmatter(fmRaw, &fm); err != nil {
			return WikiPage{}, fmt.Errorf("%w: %s: %v", ErrInvalidFrontmatter, cleanRel, err)
		}
		page.PageType = strings.TrimSpace(fm.Type)
		if page.PageType == "" {
			page.PageType = "concept"
		}
		page.Title = strings.TrimSpace(fm.Title)
		page.Description = strings.TrimSpace(fm.Description)
		page.Resource = strings.TrimSpace(fm.Resource)
		page.Timestamp = strings.TrimSpace(fm.Timestamp)
		for _, tag := range fm.Tags {
			if t := strings.TrimSpace(tag); t != "" {
				page.Tags = append(page.Tags, t)
			}
		}
	} else {
		page.PageType = "structural"
		page.Title = firstMarkdownHeading(body)
		if page.Title == "" {
			page.Title = slug
		}
	}

	page.LinksTo = extractWikiLinks(cleanRel, slug, body)

	hintPkg := wikiSlugToPkg[slug]
	pkgs, syms := idx.extractMentions(body, hintPkg)
	if hintPkg != "" {
		if pid, ok := idx.packageID(hintPkg); ok {
			pkgs = sortedUnique(append(pkgs, pid))
		}
	}
	page.DocumentsPackages = pkgs
	page.DocumentsSymbols = syms

	return page, nil
}

func extractWikiLinks(relPath, selfSlug, body string) []string {
	stripped := stripCodeSpans(body)
	baseDir := path.Dir(relPath)
	var links []string

	for _, m := range reMarkdownLink.FindAllStringSubmatch(stripped, -1) {
		rawTarget := strings.TrimSpace(m[1])
		if rawTarget == "" ||
			strings.HasPrefix(rawTarget, "#") ||
			strings.HasPrefix(rawTarget, "http://") ||
			strings.HasPrefix(rawTarget, "https://") ||
			strings.HasPrefix(rawTarget, "mailto:") {
			continue
		}
		// Strip anchor and query components before checking .md extension.
		target := rawTarget
		if hash := strings.IndexByte(target, '#'); hash != -1 {
			target = target[:hash]
		}
		if q := strings.IndexByte(target, '?'); q != -1 {
			target = target[:q]
		}
		if !strings.HasSuffix(target, ".md") {
			continue
		}

		resolved := path.Clean(path.Join(baseDir, target))
		if resolved == "." || resolved == ".." || strings.HasPrefix(resolved, "../") || strings.HasPrefix(resolved, "/") {
			continue
		}
		targetSlug := strings.TrimSuffix(resolved, ".md")
		if targetSlug == "" || targetSlug == selfSlug {
			continue
		}
		links = append(links, "urn:markov:wiki:"+targetSlug)
	}

	return sortedUnique(links)
}
