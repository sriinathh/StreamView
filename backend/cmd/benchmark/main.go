package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"math/rand"
	"net/http"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

type Config struct {
	Profile        string
	BaseURL        string
	NumWorkers     int
	TotalEvents    int
	Cardinality    int
	TargetRate     int // events/sec per worker (0 = unthrottled)
	WarmupEvents   int
	StreamPrefix   string
	TargetMode     string
	ClusterWorkers int
}

type AggCheck struct {
	Count int64
	Sum   float64
	Min   float64
	Max   float64
}

func main() {
	profile := flag.String("profile", "smoke", "Benchmark profile: smoke, moderate, high")
	baseURL := flag.String("url", "http://localhost:8080", "Base URL of StreamView backend")
	workers := flag.Int("workers", 0, "Number of concurrent producer goroutines (overrides profile)")
	events := flag.Int("events", 0, "Total number of events to ingest (overrides profile)")
	cardinality := flag.Int("cardinality", 0, "Group-by key cardinality (overrides profile)")
	rate := flag.Int("rate", 0, "Target events/sec per worker, 0 for maximum throughput")
	mode := flag.String("mode", "combined", "Cluster execution mode (combined, api, worker)")
	clusterWorkers := flag.Int("cluster-workers", 1, "Number of backend cluster consumer workers running in cluster")
	flag.Parse()

	cfg := Config{
		Profile:        *profile,
		BaseURL:        *baseURL,
		StreamPrefix:   "bench_",
		TargetRate:     *rate,
		TargetMode:     *mode,
		ClusterWorkers: *clusterWorkers,
	}

	switch *profile {
	case "smoke":
		cfg.NumWorkers = 2
		cfg.TotalEvents = 50
		cfg.Cardinality = 3
		cfg.WarmupEvents = 5
	case "moderate":
		cfg.NumWorkers = 8
		cfg.TotalEvents = 500
		cfg.Cardinality = 10
		cfg.WarmupEvents = 20
	case "high":
		cfg.NumWorkers = 16
		cfg.TotalEvents = 2000
		cfg.Cardinality = 25
		cfg.WarmupEvents = 50
	default:
		cfg.NumWorkers = 4
		cfg.TotalEvents = 200
		cfg.Cardinality = 5
		cfg.WarmupEvents = 10
	}

	if *workers > 0 {
		cfg.NumWorkers = *workers
	}
	if *events > 0 {
		cfg.TotalEvents = *events
	}
	if *cardinality > 0 {
		cfg.Cardinality = *cardinality
	}

	runBenchmark(cfg)
}

func runBenchmark(cfg Config) {
	fmt.Printf("\n======================================================================\n")
	fmt.Printf(" STREAMVIEW LOAD BENCHMARK — PROFILE: %s\n", stringsToUpper(cfg.Profile))
	fmt.Printf(" Target URL: %s | Mode: %s | Cluster Workers: %d\n",
		cfg.BaseURL, cfg.TargetMode, cfg.ClusterWorkers)
	fmt.Printf(" Producer Concurrency: %d | Events: %d | Cardinality: %d\n",
		cfg.NumWorkers, cfg.TotalEvents, cfg.Cardinality)
	fmt.Printf("======================================================================\n\n")

	client := &http.Client{
		Timeout: 10 * time.Second,
		Transport: &http.Transport{
			MaxIdleConns:        100,
			MaxIdleConnsPerHost: 50,
			IdleConnTimeout:     90 * time.Second,
		},
	}

	ctx := context.Background()

	// 0. Probe Target Status & Cluster Mode
	probeStatus(client, cfg.BaseURL)

	// 1. Setup Benchmark Stream
	streamID, err := createStream(ctx, client, cfg.BaseURL, fmt.Sprintf("stream_%s_%d", cfg.Profile, time.Now().Unix()))
	if err != nil {
		fmt.Printf("[FATAL] Failed to create benchmark stream: %v\n", err)
		return
	}
	fmt.Printf("[1/6] Created benchmark stream: %s\n", streamID)

	// 2. Setup Benchmark Materialized View (COUNT, SUM, AVG, MIN, MAX)
	viewID, err := createView(ctx, client, cfg.BaseURL, streamID, fmt.Sprintf("view_%s_%d", cfg.Profile, time.Now().Unix()))
	if err != nil {
		fmt.Printf("[FATAL] Failed to create benchmark view: %v\n", err)
		return
	}
	fmt.Printf("[2/6] Created benchmark materialized view: %s\n", viewID)

	// Pre-generate deterministic dataset with ground truth
	expected := make(map[string]*AggCheck)
	categories := make([]string, cfg.Cardinality)
	for i := 0; i < cfg.Cardinality; i++ {
		categories[i] = fmt.Sprintf("cat_%03d", i)
		expected[categories[i]] = &AggCheck{Min: math.MaxFloat64, Max: -math.MaxFloat64}
	}

	type TestEvent struct {
		EventID  string
		Category string
		Amount   float64
		Payload  []byte
	}

	testEvents := make([]TestEvent, cfg.TotalEvents)
	r := rand.New(rand.NewSource(1337)) // deterministic seed

	for i := 0; i < cfg.TotalEvents; i++ {
		cat := categories[r.Intn(cfg.Cardinality)]
		amt := math.Round(r.Float64()*1000.0*100.0) / 100.0 // 0.00 to 1000.00
		evtID := fmt.Sprintf("evt_%s_%06d", cfg.Profile, i)

		payloadBytes, _ := json.Marshal(map[string]any{
			"category": cat,
			"amount":   amt,
			"user_id":  fmt.Sprintf("usr_%d", i%50),
			"seq":      i,
		})

		testEvents[i] = TestEvent{
			EventID:  evtID,
			Category: cat,
			Amount:   amt,
			Payload:  payloadBytes,
		}

		// Update ground truth expectations
		exp := expected[cat]
		exp.Count++
		exp.Sum += amt
		if amt < exp.Min {
			exp.Min = amt
		}
		if amt > exp.Max {
			exp.Max = amt
		}
	}

	// 3. Warm-up phase
	if cfg.WarmupEvents > 0 {
		fmt.Printf("[3/6] Running warm-up (%d events on isolated warm-up stream)...\n", cfg.WarmupEvents)
		warmupStreamID, err := createStream(ctx, client, cfg.BaseURL, fmt.Sprintf("warmup_%d", time.Now().UnixNano()))
		if err == nil {
			for i := 0; i < cfg.WarmupEvents; i++ {
				_ = sendEvent(client, cfg.BaseURL, warmupStreamID, fmt.Sprintf("warm_%d", i), testEvents[i%len(testEvents)].Payload)
			}
			time.Sleep(300 * time.Millisecond)
		}
	}

	// 4. Ingestion Benchmark Run
	fmt.Printf("[4/6] Starting sustained load ingestion (%d concurrent workers)...\n", cfg.NumWorkers)

	eventsPerWorker := cfg.TotalEvents / cfg.NumWorkers
	var acceptedCount int64
	var failedCount int64

	latencies := make([]time.Duration, cfg.TotalEvents)
	var latenciesMu sync.Mutex

	startTime := time.Now()
	var wg sync.WaitGroup

	for w := 0; w < cfg.NumWorkers; w++ {
		startIdx := w * eventsPerWorker
		endIdx := startIdx + eventsPerWorker
		if w == cfg.NumWorkers-1 {
			endIdx = cfg.TotalEvents
		}

		wg.Add(1)
		go func(workerID int, slice []TestEvent) {
			defer wg.Done()
			var localLats []time.Duration

			for _, e := range slice {
				reqStart := time.Now()
				err := sendEvent(client, cfg.BaseURL, streamID, e.EventID, e.Payload)
				reqDur := time.Since(reqStart)

				if err == nil {
					atomic.AddInt64(&acceptedCount, 1)
					localLats = append(localLats, reqDur)
				} else {
					atomic.AddInt64(&failedCount, 1)
				}

				if cfg.TargetRate > 0 {
					time.Sleep(time.Second / time.Duration(cfg.TargetRate))
				}
			}

			latenciesMu.Lock()
			latencies = append(latencies, localLats...)
			latenciesMu.Unlock()
		}(w, testEvents[startIdx:endIdx])
	}

	wg.Wait()
	ingestionDuration := time.Since(startTime)
	fmt.Printf("      Ingestion finished: %d events submitted in %v (Accepted: %d, Failed: %d)\n",
		cfg.TotalEvents, ingestionDuration, acceptedCount, failedCount)

	// 5. Drain & Consumer Processing Verification
	fmt.Printf("[5/6] Waiting for broker consumer and database transaction drain...\n")
	drainStart := time.Now()
	var finalViewData *ViewDataResponse
	var drainSuccess bool

	for i := 0; i < 60; i++ { // wait up to 30 seconds
		time.Sleep(500 * time.Millisecond)
		vd, err := getViewData(client, cfg.BaseURL, viewID)
		if err == nil {
			var totalProcessed int64
			for _, r := range vd.Rows {
				if c, ok := r["total_events"].(float64); ok {
					totalProcessed += int64(c)
				}
			}
			if totalProcessed >= acceptedCount {
				finalViewData = vd
				drainSuccess = true
				break
			}
		}
	}
	drainDuration := time.Since(drainStart)
	totalE2EDuration := ingestionDuration + drainDuration

	if drainSuccess {
		fmt.Printf("      Drain completed successfully in %v\n", drainDuration)
	} else {
		fmt.Printf("      [WARN] Drain timed out after %v\n", drainDuration)
	}

	// 6. Aggregate Correctness Verification
	fmt.Printf("[6/6] Verifying aggregate correctness against ground truth...\n")
	correctnessPass := true
	groupsChecked := 0

	if finalViewData != nil {
		for _, row := range finalViewData.Rows {
			catStr, _ := row["category"].(string)
			exp, exists := expected[catStr]
			if !exists {
				continue
			}
			groupsChecked++

			actualCount := int64(row["total_events"].(float64))
			actualSum := row["total_revenue"].(float64)
			actualMin := row["min_amount"].(float64)
			actualMax := row["max_amount"].(float64)
			actualAvg := row["avg_amount"].(float64)
			expectedAvg := exp.Sum / float64(exp.Count)

			countMatch := actualCount == exp.Count
			sumMatch := math.Abs(actualSum-exp.Sum) < 0.01
			avgMatch := math.Abs(actualAvg-expectedAvg) < 0.01
			minMatch := math.Abs(actualMin-exp.Min) < 0.01
			maxMatch := math.Abs(actualMax-exp.Max) < 0.01

			if !countMatch || !sumMatch || !avgMatch || !minMatch || !maxMatch {
				correctnessPass = false
				fmt.Printf("      [MISMATCH] Group '%s': Expected(cnt=%d, sum=%.2f, avg=%.2f, min=%.2f, max=%.2f) Actual(cnt=%d, sum=%.2f, avg=%.2f, min=%.2f, max=%.2f)\n",
					catStr, exp.Count, exp.Sum, expectedAvg, exp.Min, exp.Max,
					actualCount, actualSum, actualAvg, actualMin, actualMax)
			}
		}
	} else {
		correctnessPass = false
	}

	// Calculate latency quantiles
	sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
	var p50, p95, p99 time.Duration
	if len(latencies) > 0 {
		p50 = latencies[int(float64(len(latencies))*0.50)]
		p95 = latencies[int(float64(len(latencies))*0.95)]
		p99 = latencies[int(float64(len(latencies))*0.99)]
	}

	ingestionThroughput := float64(acceptedCount) / ingestionDuration.Seconds()
	e2eThroughput := float64(acceptedCount) / totalE2EDuration.Seconds()

	statusStr := "PASSED"
	if !correctnessPass || failedCount > 0 {
		statusStr = "FAILED"
	}

	fmt.Printf("\n----------------------------------------------------------------------\n")
	fmt.Printf(" RESULTS SUMMARY — %s\n", stringsToUpper(cfg.Profile))
	fmt.Printf("----------------------------------------------------------------------\n")
	fmt.Printf(" Status                     : %s\n", statusStr)
	fmt.Printf(" Target Cluster Mode        : %s\n", cfg.TargetMode)
	fmt.Printf(" Cluster Processing Workers : %d\n", cfg.ClusterWorkers)
	fmt.Printf(" Submitted Events           : %d\n", cfg.TotalEvents)
	fmt.Printf(" Accepted Events            : %d\n", acceptedCount)
	fmt.Printf(" Failed Events              : %d\n", failedCount)
	fmt.Printf(" Ingestion Throughput       : %.2f events/sec\n", ingestionThroughput)
	fmt.Printf(" End-to-End Throughput      : %.2f events/sec (including DB commit drain)\n", e2eThroughput)
	fmt.Printf(" Ingestion Duration         : %v\n", ingestionDuration)
	fmt.Printf(" Drain / Processing Time    : %v\n", drainDuration)
	fmt.Printf(" Total E2E Time             : %v\n", totalE2EDuration)
	fmt.Printf(" Producer Ack Latency (p50) : %v\n", p50)
	fmt.Printf(" Producer Ack Latency (p95) : %v\n", p95)
	fmt.Printf(" Producer Ack Latency (p99) : %v\n", p99)
	fmt.Printf(" Distinct Groups Verified   : %d / %d\n", groupsChecked, cfg.Cardinality)
	fmt.Printf(" Mathematical Correctness   : %v\n", correctnessPass)
	fmt.Printf("----------------------------------------------------------------------\n\n")
}

func createStream(ctx context.Context, client *http.Client, baseURL, name string) (string, error) {
	body, _ := json.Marshal(map[string]any{
		"name":        name,
		"description": "Benchmark evaluation stream",
		"fields": []map[string]any{
			{"name": "category", "type": "string"},
			{"name": "amount", "type": "float"},
			{"name": "user_id", "type": "string"},
			{"name": "seq", "type": "integer"},
		},
	})

	resp, err := client.Post(baseURL+"/api/v1/streams", "application/json", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	var result struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", err
	}
	return result.ID, nil
}

func createView(ctx context.Context, client *http.Client, baseURL, streamID, name string) (string, error) {
	body, _ := json.Marshal(map[string]any{
		"name":      name,
		"stream_id": streamID,
		"group_by":  "category",
		"aggregates": []map[string]any{
			{"function": "count", "field": "*", "as": "total_events"},
			{"function": "sum", "field": "amount", "as": "total_revenue"},
			{"function": "avg", "field": "amount", "as": "avg_amount"},
			{"function": "min", "field": "amount", "as": "min_amount"},
			{"function": "max", "field": "amount", "as": "max_amount"},
		},
	})

	resp, err := client.Post(baseURL+"/api/v1/views", "application/json", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	var result struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", err
	}
	return result.ID, nil
}

func sendEvent(client *http.Client, baseURL, streamID, idempotencyKey string, payload []byte) error {
	req, err := http.NewRequest(http.MethodPost, fmt.Sprintf("%s/api/v1/streams/%s/events", baseURL, streamID), bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)

	if resp.StatusCode != http.StatusAccepted && resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status: %d", resp.StatusCode)
	}
	return nil
}

type ViewDataResponse struct {
	ViewID string                   `json:"view_id"`
	Rows   []map[string]interface{} `json:"rows"`
}

func getViewData(client *http.Client, baseURL, viewID string) (*ViewDataResponse, error) {
	resp, err := client.Get(fmt.Sprintf("%s/api/v1/views/%s/data", baseURL, viewID))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var vd ViewDataResponse
	if err := json.NewDecoder(resp.Body).Decode(&vd); err != nil {
		return nil, err
	}
	return &vd, nil
}

func stringsToUpper(s string) string {
	b := []byte(s)
	for i := range b {
		if b[i] >= 'a' && b[i] <= 'z' {
			b[i] -= 32
		}
	}
	return string(b)
}

func probeStatus(client *http.Client, baseURL string) {
	resp, err := client.Get(fmt.Sprintf("%s/api/v1/status", baseURL))
	if err != nil {
		fmt.Printf("[PROBE] Status endpoint offline or unreachable at %s (%v)\n\n", baseURL, err)
		return
	}
	defer resp.Body.Close()

	var st struct {
		Service  string `json:"service"`
		Version  string `json:"version"`
		Mode     string `json:"mode"`
		WorkerID string `json:"worker_id"`
		Database string `json:"database"`
		Uptime   string `json:"uptime"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&st); err == nil {
		modeStr := st.Mode
		if modeStr == "" {
			modeStr = "combined"
		}
		workerStr := st.WorkerID
		if workerStr == "" {
			workerStr = "standalone"
		}
		fmt.Printf("[PROBE] Target node verified: Service=%s v%s | Mode=%s | WorkerID=%s | DB=%s | Uptime=%s\n\n",
			st.Service, st.Version, modeStr, workerStr, st.Database, st.Uptime)
	}
}
