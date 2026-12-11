package opsbench

import (
	"fmt"
	"time"
)

// GraphNode represents a node in the 150-node shared operational knowledge graph.
type GraphNode struct {
	URN         string            `json:"urn"`
	Kind        string            `json:"kind"` // Service, CodeModule, ErrorSignature, Runbook
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Props       map[string]string `json:"props,omitempty"`
}

// GraphEdge represents a directed relationship in the operational knowledge graph.
type GraphEdge struct {
	From   string  `json:"from"`
	To     string  `json:"to"`
	Rel    string  `json:"rel"` // CALLS, OWNED_BY, SYMPTOM_OF, DOCUMENTS, SEE_ALSO
	Weight float64 `json:"weight,omitempty"`
}

// TraceSpan represents one span in a distributed trace.
type TraceSpan struct {
	SpanID     string `json:"span_id"`
	ParentID   string `json:"parent_id,omitempty"`
	Service    string `json:"service"`
	Operation  string `json:"operation"`
	DurationMs int    `json:"duration_ms"`
	Status     string `json:"status"` // OK, ERROR
	ModuleURN  string `json:"module_urn"`
	ErrorMsg   string `json:"error_msg,omitempty"`
}

// TraceRecord holds a complete distributed trace tree.
type TraceRecord struct {
	TraceID   string      `json:"trace_id"`
	Timestamp time.Time   `json:"timestamp"`
	Spans     []TraceSpan `json:"spans"`
}

// IncidentScenario defines a deterministic end-to-end ops incident requiring
// time-range log retrieval, Drain3/bucket analysis, trace localization,
// code/config patching, review, and deployment verification.
type IncidentScenario struct {
	ID             string        `json:"id"`
	Title          string        `json:"title"`
	SymptomService string        `json:"symptom_service"`
	SymptomSummary string        `json:"symptom_summary"`
	WindowStart    time.Time     `json:"window_start"`
	WindowEnd      time.Time     `json:"window_end"`
	RootService    string        `json:"root_service"`
	RootModuleURN  string        `json:"root_module_urn"`
	ExpectedKey    string        `json:"expected_key"`
	ExpectedValue  string        `json:"expected_value"`
	ErrorSignature string        `json:"error_signature"`
	Logs           []LogEntry    `json:"logs"`
	Traces         []TraceRecord `json:"traces"`
}

// OpsWorld holds the 150-node shared operational knowledge graph and 12
// incident scenarios.
type OpsWorld struct {
	Nodes     map[string]GraphNode
	Edges     []GraphEdge
	Scenarios []IncidentScenario
}

// BuildOpsWorld constructs the deterministic 150-node operational KG (20 services,
// 60 code/config modules, 40 error signatures, 30 runbooks/postmortems) and 12
// multi-hop incident scenarios.
func BuildOpsWorld() *OpsWorld {
	w := &OpsWorld{
		Nodes: make(map[string]GraphNode, 160),
	}

	services := []struct {
		name string
		tier string
		deps []string
	}{
		// Tier 0: Gateways (4)
		{"edge-gateway", "gateway", []string{"checkout-api", "catalog-api", "account-api"}},
		{"mobile-bff", "gateway", []string{"checkout-api", "search-api", "account-api"}},
		{"partner-api", "gateway", []string{"order-api", "catalog-api"}},
		{"admin-portal", "gateway", []string{"order-api", "account-api"}},
		// Tier 1: Core APIs (5)
		{"checkout-api", "api", []string{"payment-svc", "inventory-svc", "pricing-svc"}},
		{"catalog-api", "api", []string{"inventory-svc", "pricing-svc", "search-index"}},
		{"account-api", "api", []string{"auth-svc", "notification-svc"}},
		{"order-api", "api", []string{"payment-svc", "shipping-svc", "inventory-svc"}},
		{"search-api", "api", []string{"search-index", "pricing-svc"}},
		// Tier 2: Domain Services (6)
		{"payment-svc", "domain", []string{"ledger-db", "event-bus"}},
		{"inventory-svc", "domain", []string{"inventory-db", "event-bus"}},
		{"pricing-svc", "domain", []string{"session-redis", "inventory-db"}},
		{"auth-svc", "domain", []string{"session-redis", "ledger-db"}},
		{"shipping-svc", "domain", []string{"event-bus", "inventory-db"}},
		{"notification-svc", "domain", []string{"event-bus", "session-redis"}},
		// Tier 3: Storage & Infra (5)
		{"ledger-db", "storage", nil},
		{"inventory-db", "storage", nil},
		{"session-redis", "storage", nil},
		{"search-index", "storage", nil},
		{"event-bus", "storage", nil},
	}

	// 20 Services + 60 Code/Config Modules = 80 nodes
	for _, svc := range services {
		svcURN := "urn:ops:service:" + svc.name
		w.Nodes[svcURN] = GraphNode{
			URN:         svcURN,
			Kind:        "Service",
			Name:        svc.name,
			Description: fmt.Sprintf("%s-tier service %s", svc.tier, svc.name),
			Props:       map[string]string{"tier": svc.tier},
		}
		for _, dep := range svc.deps {
			w.Edges = append(w.Edges, GraphEdge{
				From:   svcURN,
				To:     "urn:ops:service:" + dep,
				Rel:    "CALLS",
				Weight: 1.0,
			})
		}
		for _, role := range []string{"handler", "client", "config"} {
			modURN := fmt.Sprintf("urn:ops:module:%s:%s", svc.name, role)
			w.Nodes[modURN] = GraphNode{
				URN:         modURN,
				Kind:        "CodeModule",
				Name:        fmt.Sprintf("%s/%s", svc.name, role),
				Description: fmt.Sprintf("%s %s artifact for %s", svc.name, role, svc.tier),
				Props:       map[string]string{"service": svc.name, "role": role},
			}
			w.Edges = append(w.Edges, GraphEdge{
				From:   modURN,
				To:     svcURN,
				Rel:    "OWNED_BY",
				Weight: 1.0,
			})
		}
	}

	// 40 Error Signatures (2 per service) -> 120 nodes total
	sigKinds := []string{"timeout", "saturation"}
	for _, svc := range services {
		for _, sk := range sigKinds {
			sigURN := fmt.Sprintf("urn:ops:sig:%s:%s", svc.name, sk)
			w.Nodes[sigURN] = GraphNode{
				URN:         sigURN,
				Kind:        "ErrorSignature",
				Name:        fmt.Sprintf("%s_%s", svc.name, sk),
				Description: fmt.Sprintf("Observed %s anomaly on %s", sk, svc.name),
			}
			w.Edges = append(w.Edges, GraphEdge{
				From:   sigURN,
				To:     "urn:ops:service:" + svc.name,
				Rel:    "SYMPTOM_OF",
				Weight: 1.0,
			})
		}
	}

	// 30 Runbooks / Postmortems -> 150 nodes total
	for i := range 30 {
		svc := services[i%len(services)]
		rbURN := fmt.Sprintf("urn:ops:runbook:rb_%02d", i+1)
		w.Nodes[rbURN] = GraphNode{
			URN:         rbURN,
			Kind:        "Runbook",
			Name:        fmt.Sprintf("runbook_%s_%02d", svc.name, i+1),
			Description: fmt.Sprintf("Operational runbook for %s triage and escalation", svc.name),
		}
		w.Edges = append(w.Edges, GraphEdge{
			From:   rbURN,
			To:     "urn:ops:service:" + svc.name,
			Rel:    "DOCUMENTS",
			Weight: 1.0,
		})
	}

	w.Scenarios = buildDefaultScenarios()
	return w
}

func buildDefaultScenarios() []IncidentScenario {
	base := time.Date(2026, 4, 1, 14, 0, 0, 0, time.UTC)

	type spec struct {
		id, title, symptomSvc, midSvc, rootSvc, role, key, val, errMsg, rootErr string
	}
	specs := []spec{
		{"inc-01", "Checkout 503 burst during flash sale", "checkout-api", "inventory-svc", "inventory-db", "config", "max_pool_size", "200", "upstream 503 from inventory-svc req=%s wait=%dms", "db pool exhausted on 10.0.4.12:5432 max_pool_size=20"},
		{"inc-02", "Mobile BFF login latency spike", "mobile-bff", "auth-svc", "session-redis", "config", "max_clients", "5000", "auth-svc token verify timeout req=%s wait=%dms", "redis ERR max number of clients reached limit=500"},
		{"inc-03", "Order creation deadlocks on payment", "order-api", "payment-svc", "ledger-db", "config", "lock_timeout_ms", "1500", "payment commit failed 500 req=%s wait=%dms", "ledger-db lock wait timeout exceeded current=200ms"},
		{"inc-04", "Catalog browse slow p99", "catalog-api", "search-index", "search-index", "config", "shard_cache_mb", "2048", "search-index query timeout req=%s wait=%dms", "index cache eviction storm shard_cache_mb=128"},
		{"inc-05", "Partner API webhook lag", "partner-api", "order-api", "event-bus", "config", "consumer_batch_size", "128", "event publish backpressure req=%s wait=%dms", "event-bus partition lag consumer_batch_size=8"},
		{"inc-06", "Checkout pricing mismatch errors", "checkout-api", "pricing-svc", "session-redis", "client", "retry_backoff_ms", "50", "pricing lookup 502 req=%s wait=%dms", "redis client retry storm retry_backoff_ms=0"},
		{"inc-07", "Account password reset failures", "account-api", "notification-svc", "event-bus", "config", "dlq_max_retries", "5", "notification enqueue failed req=%s wait=%dms", "event-bus dead-letter threshold hit dlq_max_retries=1"},
		{"inc-08", "Search API empty results storm", "search-api", "pricing-svc", "inventory-db", "client", "read_replica_enabled", "true", "pricing hydration timeout req=%s wait=%dms", "primary db saturated read_replica_enabled=false"},
		{"inc-09", "Admin portal order export 504", "admin-portal", "order-api", "shipping-svc", "handler", "page_limit", "500", "order export gateway 504 req=%s wait=%dms", "shipping batch query unbounded page_limit=100000"},
		{"inc-10", "Edge gateway TLS handshake failures", "edge-gateway", "account-api", "auth-svc", "config", "jwks_cache_ttl_sec", "300", "auth key fetch 503 req=%s wait=%dms", "jwks cache miss storm jwks_cache_ttl_sec=0"},
		{"inc-11", "Order fulfillment stalls on shipping", "order-api", "shipping-svc", "inventory-db", "config", "statement_timeout_ms", "5000", "shipping reserve failed req=%s wait=%dms", "inventory-db query canceled statement_timeout_ms=250"},
		{"inc-12", "Mobile BFF checkout cart errors", "mobile-bff", "checkout-api", "payment-svc", "client", "circuit_breaker_threshold", "20", "checkout payment 503 req=%s wait=%dms", "payment client circuit open circuit_breaker_threshold=1"},
	}

	scenarios := make([]IncidentScenario, 0, len(specs))
	for idx, sp := range specs {
		tStart := base.Add(time.Duration(idx) * time.Hour)
		tSpike := tStart.Add(5 * time.Minute)
		tEnd := tStart.Add(15 * time.Minute)
		traceID := fmt.Sprintf("tr-%s-001", sp.id)
		rootMod := fmt.Sprintf("urn:ops:module:%s:%s", sp.rootSvc, sp.role)

		logs := []LogEntry{
			{Timestamp: tStart.Add(1 * time.Minute), Service: sp.symptomSvc, Level: "INFO", Message: "request completed status=200 wait=18ms"},
			{Timestamp: tStart.Add(2 * time.Minute), Service: sp.symptomSvc, Level: "INFO", Message: "request completed status=200 wait=22ms"},
			{Timestamp: tStart.Add(3 * time.Minute), Service: sp.symptomSvc, Level: "INFO", Message: "request completed status=200 wait=19ms"},
			{Timestamp: tSpike, Service: sp.symptomSvc, Level: "ERROR", TraceID: traceID, Message: fmt.Sprintf(sp.errMsg, "550e8400-e29b-41d4-a716-446655440001", 5012)},
			{Timestamp: tSpike.Add(20 * time.Second), Service: sp.symptomSvc, Level: "ERROR", TraceID: traceID, Message: fmt.Sprintf(sp.errMsg, "550e8400-e29b-41d4-a716-446655440002", 5140)},
			{Timestamp: tSpike.Add(40 * time.Second), Service: sp.symptomSvc, Level: "ERROR", TraceID: traceID, Message: fmt.Sprintf(sp.errMsg, "550e8400-e29b-41d4-a716-446655440003", 5290)},
			{Timestamp: tSpike.Add(90 * time.Second), Service: sp.symptomSvc, Level: "INFO", Message: "request completed status=200 wait=31ms"},
			{Timestamp: tSpike.Add(2 * time.Minute), Service: sp.rootSvc, Level: "ERROR", TraceID: traceID, Message: sp.rootErr},
		}

		traces := []TraceRecord{
			{
				TraceID:   traceID,
				Timestamp: tSpike,
				Spans: []TraceSpan{
					{SpanID: "sp-1", Service: sp.symptomSvc, Operation: "HTTP POST /handle", DurationMs: 5120, Status: "ERROR", ModuleURN: fmt.Sprintf("urn:ops:module:%s:handler", sp.symptomSvc), ErrorMsg: "upstream failure"},
					{SpanID: "sp-2", ParentID: "sp-1", Service: sp.midSvc, Operation: "RPC /dispatch", DurationMs: 4980, Status: "ERROR", ModuleURN: fmt.Sprintf("urn:ops:module:%s:client", sp.midSvc), ErrorMsg: "downstream saturation"},
					{SpanID: "sp-3", ParentID: "sp-2", Service: sp.rootSvc, Operation: "Execute", DurationMs: 4910, Status: "ERROR", ModuleURN: rootMod, ErrorMsg: sp.rootErr},
				},
			},
		}

		scenarios = append(scenarios, IncidentScenario{
			ID:             sp.id,
			Title:          sp.title,
			SymptomService: sp.symptomSvc,
			SymptomSummary: fmt.Sprintf("%s on %s between %s and %s", sp.title, sp.symptomSvc, tStart.Format(time.RFC3339), tEnd.Format(time.RFC3339)),
			WindowStart:    tStart,
			WindowEnd:      tEnd,
			RootService:    sp.rootSvc,
			RootModuleURN:  rootMod,
			ExpectedKey:    sp.key,
			ExpectedValue:  sp.val,
			ErrorSignature: fmt.Sprintf("urn:ops:sig:%s:timeout", sp.symptomSvc),
			Logs:           logs,
			Traces:         traces,
		})
	}
	return scenarios
}
