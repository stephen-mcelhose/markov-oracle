package leandag

import (
	"fmt"
	"sort"
	"strings"

	"github.com/stephen-mcelhose/markov-oracle/internal/hypotree"
)

// ClusterConfig controls the graph partitioning parameters.
type ClusterConfig struct {
	ClusterCount    int    `json:"cluster_count"`
	MinHotspotScore int    `json:"min_hotspot_score"`
	TrainTheorems   int    `json:"train_theorems"`
	HeldOutTheorems int    `json:"held_out_theorems"`
	CorpusPrefix    string `json:"corpus_prefix"`
}

// SubTheoryCluster represents a cohesive partition of the proof-DAG.
type SubTheoryCluster struct {
	ID           int                     `json:"id"`
	Name         string                  `json:"name"`
	PrimaryTopic string                  `json:"primary_topic"`
	Modules      []string                `json:"modules"`
	ModuleCount  int                     `json:"module_count"`
	DeclCount    int                     `json:"declaration_count"`
	Hotspots     []Hotspot               `json:"hotspots"`
	Suite        *hypotree.SuiteManifest `json:"suite,omitempty"`
	SuitePath    string                  `json:"suite_path,omitempty"`
}

// ClusterReport summarizes the global corpus partitioning result.
type ClusterReport struct {
	TotalModules      int                 `json:"total_modules"`
	TotalDeclarations int                 `json:"total_declarations"`
	ClusterCount      int                 `json:"cluster_count"`
	Clusters          []*SubTheoryCluster `json:"clusters"`
	Status            string              `json:"status"`
}

// ClusterGraph partitions an in-memory or loaded CorpusGraph into K sub-theory clusters.
func ClusterGraph(corpus *CorpusGraph, cfg ClusterConfig) (*ClusterReport, error) {
	if corpus == nil {
		return nil, fmt.Errorf("cluster graph: corpus is nil")
	}
	if cfg.ClusterCount <= 0 {
		cfg.ClusterCount = 8
	}
	if cfg.TrainTheorems <= 0 {
		cfg.TrainTheorems = 3
	}
	if cfg.HeldOutTheorems <= 0 {
		cfg.HeldOutTheorems = 3
	}

	// 1. Extract hotspots
	hotspots := RankHotspots(corpus, 5, 2000)

	hotspotsByMod := make(map[string][]Hotspot)
	for _, h := range hotspots {
		if h.Score >= cfg.MinHotspotScore {
			hotspotsByMod[h.ModuleName] = append(hotspotsByMod[h.ModuleName], h)
		}
	}

	// 2. Group modules into high-level mathematical domain trees based on namespace prefix
	domainGroups := make(map[string][]string)
	for _, m := range corpus.Modules {
		topic := extractPrimaryTopic(m.Name)
		domainGroups[topic] = append(domainGroups[topic], m.Name)
	}

	// 3. Form K clusters by aggregating domain groups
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

	// Sort buckets by total hotspot score descending
	sort.Slice(buckets, func(i, j int) bool {
		scoreI := sumHotspotScores(buckets[i].hotspotList)
		scoreJ := sumHotspotScores(buckets[j].hotspotList)
		if scoreI != scoreJ {
			return scoreI > scoreJ
		}
		return len(buckets[i].modules) > len(buckets[j].modules)
	})

	k := cfg.ClusterCount
	if len(buckets) < k {
		k = len(buckets)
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
			c.Name = sanitizeClusterName(b.topic)
		} else {
			c.Name = c.Name + "_" + sanitizeClusterName(b.topic)
		}
		c.Modules = append(c.Modules, b.modules...)
		c.Hotspots = append(c.Hotspots, b.hotspotList...)
	}

	// 4. Build Declarative Benchmark Suites for each cluster
	totalDecls := 0
	for _, c := range clusters {
		c.ModuleCount = len(c.Modules)
		sort.Slice(c.Hotspots, func(i, j int) bool {
			return c.Hotspots[i].Score > c.Hotspots[j].Score
		})

		c.DeclCount = c.ModuleCount * 11
		c.Name = formatCleanClusterName(c.ID, c.PrimaryTopic)

		suite := buildClusterSuite(c, cfg)
		c.Suite = suite
		totalDecls += c.DeclCount
	}

	return &ClusterReport{
		TotalModules:      len(corpus.Modules),
		TotalDeclarations: totalDecls,
		ClusterCount:      len(clusters),
		Clusters:          clusters,
		Status:            "partitioned",
	}, nil
}

func extractPrimaryTopic(modName string) string {
	parts := strings.Split(modName, ".")
	if len(parts) >= 3 {
		return parts[0] + "." + parts[1] + "." + parts[2]
	}
	if len(parts) >= 2 {
		return parts[0] + "." + parts[1]
	}
	return modName
}

func sanitizeClusterName(topic string) string {
	s := strings.ReplaceAll(topic, ".", "_")
	s = strings.ReplaceAll(s, "-", "_")
	return s
}

func formatCleanClusterName(id int, primaryTopic string) string {
	clean := sanitizeClusterName(primaryTopic)
	clean = strings.TrimPrefix(clean, "Lib_")
	clean = strings.TrimPrefix(clean, "New_")
	return fmt.Sprintf("cluster_%03d_%s", id, clean)
}

func sumHotspotScores(hs []Hotspot) int {
	sum := 0
	for _, h := range hs {
		sum += h.Score
	}
	return sum
}

func buildClusterSuite(c *SubTheoryCluster, cfg ClusterConfig) *hypotree.SuiteManifest {
	suite := &hypotree.SuiteManifest{
		SuiteName:   fmt.Sprintf("cluster_%03d", c.ID),
		Domain:      hypotree.DomainLean4,
		OracleImage: "markov-oracle/lean4-oracle:v4.37.0-rc1-mathlib",
		Items:       []hypotree.SuiteItem{},
	}

	trainCount := cfg.TrainTheorems
	heldOutCount := cfg.HeldOutTheorems

	var usable []Hotspot
	for _, h := range c.Hotspots {
		if !h.HasSorry && h.Signature != "" {
			usable = append(usable, h)
		}
	}

	trainAdded := 0
	heldOutAdded := 0

	for idx, h := range usable {
		item := hypotree.SuiteItem{
			Name:         h.QualifiedName,
			Signature:    h.Signature,
			Track:        c.PrimaryTopic,
			Tier:         mapComplexity(h.ProofLines),
			BaselineCode: fmt.Sprintf("-- Baseline %s\n%s := by\n  sorry\n", h.QualifiedName, h.Signature),
		}

		if trainAdded < trainCount {
			item.ID = fmt.Sprintf("C%d_T%d", c.ID, trainAdded+1)
			item.Split = "train"
			suite.Items = append(suite.Items, item)
			trainAdded++
		} else if heldOutAdded < heldOutCount {
			item.ID = fmt.Sprintf("C%d_H%d", c.ID, heldOutAdded+1)
			item.Split = "heldout"
			suite.Items = append(suite.Items, item)
			heldOutAdded++
		} else {
			break
		}
		_ = idx
	}

	return suite
}

func mapComplexity(lines int) string {
	if lines < 20 {
		return "simple"
	}
	if lines < 50 {
		return "medium"
	}
	return "hard"
}
