package leandag

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/stephen-mcelhose/markov-oracle/internal/hypotree"
)

// SubdivideSuite partitions a specific parent suite or sub-namespace into N child clusters.
func SubdivideSuite(corpus *CorpusGraph, parentSuitePath string, cfg ClusterConfig) (*ClusterReport, error) {
	if corpus == nil {
		return nil, fmt.Errorf("subdivide: corpus is nil")
	}

	data, err := os.ReadFile(parentSuitePath)
	if err != nil {
		return nil, fmt.Errorf("read parent suite: %w", err)
	}

	var parent hypotree.SuiteManifest
	if err := json.Unmarshal(data, &parent); err != nil {
		return nil, fmt.Errorf("parse parent suite: %w", err)
	}

	parentBase := strings.TrimSuffix(filepath.Base(parentSuitePath), ".json")

	// Determine matching namespace prefixes from items in the parent suite
	prefixSet := make(map[string]struct{})
	for _, it := range parent.Items {
		if it.Track != "" {
			prefixSet[it.Track] = struct{}{}
		}
		// Also extract from declaration namespace
		parts := strings.Split(it.Name, ".")
		if len(parts) >= 2 {
			prefixSet[parts[0]+"."+parts[1]] = struct{}{}
		}
	}

	// Filter corpus modules that match the parent's domain
	var subModules []Module
	for _, m := range corpus.Modules {
		matched := false
		for p := range prefixSet {
			if strings.HasPrefix(m.Name, p) || strings.HasPrefix(p, m.Name) {
				matched = true
				break
			}
		}
		if matched {
			subModules = append(subModules, m)
		}
	}

	// If no strict prefix matched, take all modules in the same top-level directory
	if len(subModules) == 0 {
		subModules = corpus.Modules
	}

	// Group sub-modules by deeper namespace level (level 3 or 4)
	domainGroups := make(map[string][]string)
	for _, m := range subModules {
		topic := extractDeeperTopic(m.Name)
		domainGroups[topic] = append(domainGroups[topic], m.Name)
	}

	hotspots := RankHotspots(corpus, 3, 2000)
	hotspotsByMod := make(map[string][]Hotspot)
	for _, h := range hotspots {
		if h.Score >= cfg.MinHotspotScore {
			hotspotsByMod[h.ModuleName] = append(hotspotsByMod[h.ModuleName], h)
		}
	}

	type topicBucket struct {
		topic       string
		modules     []string
		hotspotList []Hotspot
	}
	var buckets []topicBucket
	for topic, modNames := range domainGroups {
		var hs []Hotspot
		for _, mn := range modNames {
			hs = append(hs, hotspotsByMod[mn]...)
		}
		sort.Slice(hs, func(i, j int) bool {
			return hs[i].Score > hs[j].Score
		})
		buckets = append(buckets, topicBucket{
			topic:       topic,
			modules:     modNames,
			hotspotList: hs,
		})
	}

	sort.Slice(buckets, func(i, j int) bool {
		scoreI := sumHotspotScores(buckets[i].hotspotList)
		scoreJ := sumHotspotScores(buckets[j].hotspotList)
		if scoreI != scoreJ {
			return scoreI > scoreJ
		}
		return len(buckets[i].modules) > len(buckets[j].modules)
	})

	k := cfg.ClusterCount
	if k <= 0 {
		k = 8
	}
	if len(buckets) < k {
		k = len(buckets)
	}
	if k == 0 {
		k = 1
	}

	clusters := make([]*SubTheoryCluster, k)
	for i := 0; i < k; i++ {
		clusters[i] = &SubTheoryCluster{
			ID:      i + 1,
			Modules: make([]string, 0),
		}
	}

	for _, b := range buckets {
		minIdx := 0
		minCount := len(clusters[0].Modules)
		for i := 1; i < k; i++ {
			if len(clusters[i].Modules) < minCount {
				minCount = len(clusters[i].Modules)
				minIdx = i
			}
		}

		c := clusters[minIdx]
		if c.PrimaryTopic == "" {
			c.PrimaryTopic = b.topic
		}
		c.Modules = append(c.Modules, b.modules...)
		c.Hotspots = append(c.Hotspots, b.hotspotList...)
	}

	totalDecls := 0
	for _, c := range clusters {
		c.ModuleCount = len(c.Modules)
		sort.Slice(c.Hotspots, func(i, j int) bool {
			return c.Hotspots[i].Score > c.Hotspots[j].Score
		})

		c.DeclCount = c.ModuleCount * 11
		cleanTopic := sanitizeClusterName(c.PrimaryTopic)
		cleanTopic = strings.TrimPrefix(cleanTopic, "Lib_")
		cleanTopic = strings.TrimPrefix(cleanTopic, "New_")
		c.Name = fmt.Sprintf("%s_sub%03d_%s", parentBase, c.ID, cleanTopic)

		suite := buildClusterSuite(c, cfg)
		suite.SuiteName = c.Name
		c.Suite = suite
		totalDecls += c.DeclCount
	}

	return &ClusterReport{
		TotalModules:      len(subModules),
		TotalDeclarations: totalDecls,
		ClusterCount:      len(clusters),
		Clusters:          clusters,
		Status:            "subdivided",
	}, nil
}

func extractDeeperTopic(modName string) string {
	parts := strings.Split(modName, ".")
	if len(parts) >= 4 {
		return parts[0] + "." + parts[1] + "." + parts[2] + "." + parts[3]
	}
	if len(parts) >= 3 {
		return parts[0] + "." + parts[1] + "." + parts[2]
	}
	return modName
}
