// Benchmark runs load tests against the ShardVault media service (presign, upload, download-url).
//
// Usage:
//
//	go run ./cmd/benchmark -base http://localhost:8080 -concurrency 4 -uploads 100 -size 102400
//
// Or benchmark only download-url (after uploading some objects):
//
//	go run ./cmd/benchmark -base http://localhost:8080 -downloads 200 -key images/test.jpg
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/url"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

func main() {
	base := flag.String("base", "http://localhost:8080", "Media service base URL (no trailing slash)")
	concurrency := flag.Int("concurrency", 4, "Number of concurrent workers")
	uploads := flag.Int("uploads", 0, "Number of upload cycles (presign -> PUT -> confirm) to run; 0 = skip upload benchmark")
	downloads := flag.Int("downloads", 0, "Number of download-url requests; 0 = skip. Requires -key for existing object or run uploads first with -key-prefix")
	size := flag.Int64("size", 10240, "Payload size in bytes for uploads (default 10KB)")
	keyPrefix := flag.String("key-prefix", "bench/", "Object key prefix for uploads")
	userID := flag.String("user", "bench-user", "User ID for API requests")
	duration := flag.Duration("duration", 0, "Run for this duration instead of fixed count (e.g. 30s). Uses -uploads or -downloads as concurrency.")
	flag.Parse()

	client := &http.Client{Timeout: 30 * time.Second}
	baseURL := *base

	if *duration > 0 {
		// Run for duration with concurrency workers; total ops = workers * (duration / per-op time)
		*uploads = 1
		*downloads = 1
	}

	if *uploads > 0 {
		runUploadBench(client, baseURL, *concurrency, *uploads, *size, *keyPrefix, *userID, *duration)
	}
	if *downloads > 0 {
		key := flag.Arg(0)
		if key == "" {
			key = *keyPrefix + "sample"
		}
		runDownloadURLBench(client, baseURL, *concurrency, *downloads, key, *userID, *duration)
	}
	if *uploads == 0 && *downloads == 0 {
		fmt.Println("Usage: benchmark -uploads N and/or -downloads N. See -h for options.")
	}
}

func runUploadBench(client *http.Client, base string, concurrency, uploads int, size int64, keyPrefix, userID string, duration time.Duration) {
	fmt.Printf("\n--- Upload benchmark (presign -> PUT -> confirm), size=%d bytes, concurrency=%d ---\n", size, concurrency)
	payload := make([]byte, size)
	rand.New(rand.NewSource(0)).Read(payload)

	var latencies []int64
	var mu sync.Mutex
	var errCount int64
	done := make(chan struct{})
	if duration > 0 {
		uploads = 0
		go func() {
			time.Sleep(duration)
			close(done)
		}()
	}

	start := time.Now()
	var ops int64
	var wg sync.WaitGroup
	for i := 0; i < concurrency; i++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for {
				select {
				case <-done:
					return
				default:
				}
				if duration == 0 && int(atomic.LoadInt64(&ops)) >= uploads {
					return
				}
				t0 := time.Now()
				key := fmt.Sprintf("%s%d-%d", keyPrefix, time.Now().UnixNano(), worker)
				err := uploadOne(client, base, key, userID, payload)
				elapsed := time.Since(t0).Milliseconds()
				if err != nil {
					atomic.AddInt64(&errCount, 1)
					continue
				}
				atomic.AddInt64(&ops, 1)
				mu.Lock()
				latencies = append(latencies, elapsed)
				mu.Unlock()
			}
		}(i)
	}
	wg.Wait()
	elapsed := time.Since(start).Seconds()
	total := atomic.LoadInt64(&ops)
	errs := atomic.LoadInt64(&errCount)

	fmt.Printf("Completed: %d uploads in %.2fs, %.1f uploads/s, %d errors\n", total, elapsed, float64(total)/elapsed, errs)
	if len(latencies) > 0 {
		printPercentiles(latencies)
	}
}

func uploadOne(client *http.Client, base, key, userID string, body []byte) error {
	// 1. Get presigned URL
	reqBody := fmt.Sprintf(`{"key":"%s","content_type":"application/octet-stream","content_length":%d,"user_id":"%s"}`,
		key, len(body), userID)
	resp, err := client.Post(base+"/upload-url", "application/json", bytes.NewReader([]byte(reqBody)))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		return fmt.Errorf("upload-url: %d", resp.StatusCode)
	}
	var out struct {
		UploadURL string `json:"upload_url"`
	}
	if err := jsonDecode(resp.Body, &out); err != nil {
		resp.Body.Close()
		return err
	}
	resp.Body.Close()

	// 2. PUT to presigned URL
	putReq, _ := http.NewRequest(http.MethodPut, out.UploadURL, bytes.NewReader(body))
	putReq.ContentLength = int64(len(body))
	putReq.Header.Set("Content-Type", "application/octet-stream")
	putResp, err := client.Do(putReq)
	if err != nil {
		return err
	}
	putResp.Body.Close()
	if putResp.StatusCode != http.StatusOK && putResp.StatusCode != http.StatusCreated {
		return fmt.Errorf("put: %d", putResp.StatusCode)
	}

	// 3. Confirm
	confirmBody := fmt.Sprintf(`{"key":"%s","user_id":"%s","content_type":"application/octet-stream","size":%d,"etag":""}`,
		key, userID, len(body))
	resp2, err := client.Post(base+"/upload/confirm", "application/json", bytes.NewReader([]byte(confirmBody)))
	if err != nil {
		return err
	}
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusNoContent && resp2.StatusCode != http.StatusOK {
		return fmt.Errorf("confirm: %d", resp2.StatusCode)
	}
	return nil
}

func runDownloadURLBench(client *http.Client, base string, concurrency, downloads int, key, userID string, duration time.Duration) {
	fmt.Printf("\n--- Download-URL benchmark (GET /download-url), key=%s, concurrency=%d ---\n", key, concurrency)

	var latencies []int64
	var mu sync.Mutex
	var errCount int64
	done := make(chan struct{})
	if duration > 0 {
		downloads = 0
		go func() {
			time.Sleep(duration)
			close(done)
		}()
	}

	start := time.Now()
	var ops int64
	var wg sync.WaitGroup
	for i := 0; i < concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-done:
					return
				default:
				}
				if duration == 0 && int(atomic.LoadInt64(&ops)) >= downloads {
					return
				}
				t0 := time.Now()
				url := base + "/download-url?key=" + escape(key) + "&user_id=" + escape(userID)
				resp, err := client.Get(url)
				elapsed := time.Since(t0).Milliseconds()
				if err != nil {
					atomic.AddInt64(&errCount, 1)
					continue
				}
				io.Copy(io.Discard, resp.Body)
				resp.Body.Close()
				if resp.StatusCode != http.StatusOK {
					atomic.AddInt64(&errCount, 1)
					continue
				}
				atomic.AddInt64(&ops, 1)
				mu.Lock()
				latencies = append(latencies, elapsed)
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	elapsed := time.Since(start).Seconds()
	total := atomic.LoadInt64(&ops)
	errs := atomic.LoadInt64(&errCount)

	fmt.Printf("Completed: %d download-url requests in %.2fs, %.1f req/s, %d errors\n", total, elapsed, float64(total)/elapsed, errs)
	if len(latencies) > 0 {
		printPercentiles(latencies)
	}
}

func printPercentiles(ms []int64) {
	sort.Slice(ms, func(i, j int) bool { return ms[i] < ms[j] })
	n := len(ms)
	p50 := ms[n*50/100]
	p95 := ms[n*95/100]
	p99 := ms[n*99/100]
	fmt.Printf("Latency ms: p50=%d p95=%d p99=%d\n", p50, p95, p99)
}

func jsonDecode(r io.Reader, v interface{}) error {
	return json.NewDecoder(r).Decode(v)
}

func escape(s string) string {
	return url.QueryEscape(s)
}
