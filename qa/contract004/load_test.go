//go:build contract004

package contract004

import (
	"os"
	"sort"
	"sync"
	"testing"
	"time"
)

func TestContractLoadP95(t *testing.T) {
	if os.Getenv("AGORA_CONTRACT_RUN_LOAD") != "1" {
		t.Skip("set AGORA_CONTRACT_RUN_LOAD=1 after recovery from isolated outage/limit phases")
	}
	h := newHarness(t)
	const requests = 100
	latencies := make([]time.Duration, 0, requests)
	var mu sync.Mutex
	var wg sync.WaitGroup
	jobs := make(chan struct{}, 10)
	for i := 0; i < requests; i++ {
		wg.Add(1)
		jobs <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-jobs }()
			started := time.Now()
			resp, err := h.client.Get(h.base + "/v1/regions")
			mu.Lock()
			latencies = append(latencies, time.Since(started))
			mu.Unlock()
			if err != nil {
				t.Errorf("load request: %v", err)
				return
			}
			_ = resp.Body.Close()
			if resp.StatusCode != 200 {
				t.Errorf("load status=%d", resp.StatusCode)
			}
		}()
	}
	wg.Wait()
	sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
	p95 := latencies[(requests*95+99)/100-1]
	if p95 >= 500*time.Millisecond {
		t.Errorf("p95=%s, want <500ms", p95)
	}
}
