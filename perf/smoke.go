//go:build ignore

package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"os"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

type sample struct {
	status int
	took   time.Duration
}

func main() {
	base := flag.String("url", "http://localhost:8080", "base URL")
	password := flag.String("password", "demo-pass-123", "seed password")
	rate := flag.Int("rate", 50, "requests per second")
	duration := flag.Duration("duration", 2*time.Minute, "run duration")
	out := flag.String("out", "", "write the summary as JSON to this file")
	flag.Parse()

	clients := make([]*http.Client, 10)
	for i := range clients {
		jar, _ := cookiejar.New(nil)
		client := &http.Client{Timeout: 5 * time.Second, Jar: jar}
		if err := login(client, *base, *password); err != nil {
			fmt.Fprintf(os.Stderr, "login failed: %v\n", err)
			os.Exit(2)
		}
		clients[i] = client
	}

	var mu sync.Mutex
	var results []sample
	var errorsCount int64
	var total int64
	deadline := time.Now().Add(*duration)
	ticker := time.NewTicker(time.Second / time.Duration(*rate))
	defer ticker.Stop()
	var wg sync.WaitGroup
	sem := make(chan struct{}, 100)
	paths := []string{
		"/api/v1/approvals/pending",
		"/api/v1/employees?per_page=20",
		"/api/v1/dashboard/summary",
		"/api/v1/notifications",
	}

	for i := 0; ; i++ {
		if time.Now().After(deadline) {
			break
		}
		<-ticker.C
		sem <- struct{}{}
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			defer func() { <-sem }()
			client := clients[i%len(clients)]
			path := paths[i%len(paths)]
			start := time.Now()
			resp, err := client.Get(*base + path)
			took := time.Since(start)
			atomic.AddInt64(&total, 1)
			status := 0
			if err == nil {
				status = resp.StatusCode
				resp.Body.Close()
			}
			if err != nil || status != http.StatusOK {
				atomic.AddInt64(&errorsCount, 1)
			}
			mu.Lock()
			results = append(results, sample{status: status, took: took})
			mu.Unlock()
		}(i)
	}
	wg.Wait()

	latencies := make([]time.Duration, 0, len(results))
	for _, r := range results {
		latencies = append(latencies, r.took)
	}
	sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
	var p95 time.Duration
	if len(latencies) > 0 {
		p95 = latencies[int(float64(len(latencies))*0.95)-1]
	}
	rateErr := float64(errorsCount) / float64(total) * 100
	summary := fmt.Sprintf("requests=%d errors=%d error_rate=%.2f%% p95_ms=%d\n", total, errorsCount, rateErr, p95.Milliseconds())
	fmt.Print(summary)
	if *out != "" {
		payload := map[string]any{"requests": total, "errors": errorsCount, "error_rate": rateErr, "p95_ms": p95.Milliseconds(), "rate": *rate, "duration": duration.String()}
		encoded, _ := json.MarshalIndent(payload, "", "  ")
		if err := os.WriteFile(*out, encoded, 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "write summary: %v\n", err)
		}
	}
	if p95 >= 500*time.Millisecond || rateErr >= 1 {
		os.Exit(1)
	}
}

func login(client *http.Client, base, password string) error {
	body, _ := json.Marshal(map[string]string{"email": "manager@acme.test", "password": password})
	resp, err := client.Post(base+"/api/v1/auth/login", "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d", resp.StatusCode)
	}
	return nil
}
