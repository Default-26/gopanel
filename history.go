package main

import (
	"encoding/json"
	"net/http"
	"os"
	"sync/atomic"
	"time"
)

// Point is one minute: CPU %, server RAM MB, hits, and per site {hits, RAM MB}.
type Point struct {
	T       int64
	C, R, H uint64
	S       map[string][2]uint64
}

var (
	hist                      []Point // guarded by mu
	nowCPU, nowTotal, nowUsed uint64  // atomic
)

const tick = 5 * time.Second

// sample is the only caller of metrics, so CPU is always measured over one tick.
func sample() {
	if b, err := os.ReadFile(dir("history.json")); err == nil {
		mu.Lock()
		json.Unmarshal(b, &hist)
		mu.Unlock()
	}
	last := map[string]int64{}
	var cpuSum, n, minutes uint64
	read := func() uint64 {
		c, t, u := metrics()
		atomic.StoreUint64(&nowCPU, c)
		atomic.StoreUint64(&nowTotal, t)
		atomic.StoreUint64(&nowUsed, u)
		return c
	}
	read()
	for range time.Tick(tick) {
		cpuSum += read()
		if n++; n < 12 {
			continue
		}
		p := Point{T: time.Now().Unix(), C: cpuSum / n, R: atomic.LoadUint64(&nowUsed), S: map[string][2]uint64{}}
		cpuSum, n = 0, 0
		mu.Lock()
		for _, s := range cfg.Sites {
			total := stat(s.Name).Hits
			d := uint64(total - last[s.Name])
			last[s.Name] = total
			var mb uint64
			if alive[s.Name] {
				mb = procMB(pids[s.Name])
			}
			p.H += d
			p.S[s.Name] = [2]uint64{d, mb}
		}
		hist = append(hist, p)
		for len(hist) > 0 && (len(hist) > 1440 || hist[0].T < p.T-86400) {
			hist = hist[1:]
		}
		var b []byte
		if minutes++; minutes%10 == 0 {
			b, _ = json.Marshal(hist)
		}
		mu.Unlock()
		if b != nil && os.WriteFile(dir("history.tmp"), b, 0600) == nil {
			os.Rename(dir("history.tmp"), dir("history.json"))
		}
	}
}

// history returns rows of [time, cpu, ram, hits] for the server or one site.
func history(w http.ResponseWriter, name string) {
	rows := [][]interface{}{}
	mu.Lock()
	for _, p := range hist {
		if name == "" {
			rows = append(rows, []interface{}{p.T, p.C, p.R, p.H})
		} else if v, ok := p.S[name]; ok {
			rows = append(rows, []interface{}{p.T, nil, v[1], v[0]})
		}
	}
	mu.Unlock()
	json.NewEncoder(w).Encode(rows)
}
