package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"

	"github.com/martin/archreg/engine/ngp"
	"github.com/martin/archreg/engine/plans"
)

const (
	cellSize = 1000.0
	// cellPad widens each query so a building straddling the cell edge
	// still gets every regulation it touches.
	cellPad = 200.0
)

var cellRe = regexp.MustCompile(`^/data/plans/(-?\d+_-?\d+)\.json$`)

// live serves data/plans from Lantmäteriet's API on demand, so plans work
// anywhere in Sweden without fetching the whole country first. Cells are
// cached on disk for maxAge; a stale copy is served if the API fails.
type live struct {
	client *ngp.Client
	dir    string
	maxAge time.Duration
	status string

	mu       sync.Mutex
	inflight map[string]*sync.WaitGroup
	sem      chan struct{} // limits parallel API calls
}

func newLive(c *ngp.Client, dir string, maxAge time.Duration, status string) (*live, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return &live{client: c, dir: dir, maxAge: maxAge, status: status,
		inflight: map[string]*sync.WaitGroup{}, sem: make(chan struct{}, 4)}, nil
}

// handle serves the request if it is for plan data, and reports whether it did.
func (l *live) handle(w http.ResponseWriter, r *http.Request) bool {
	if r.URL.Path == "/data/plans/index.json" {
		writeJSON(w, plans.Index{
			Generated: time.Now().UTC().Format(time.RFC3339),
			Source:    "Lantmäteriet, Nationella geodataplattformen (detaljplan), fetched on demand",
			CRS:       "EPSG:3006", CellSize: cellSize, Live: true,
		})
		return true
	}
	m := cellRe.FindStringSubmatch(r.URL.Path)
	if m == nil {
		return false
	}
	path, err := l.cell(m[1])
	if err != nil {
		log.Printf("plans %s: %v", m[1], err)
		if _, serr := os.Stat(path); serr != nil {
			http.Error(w, "plan data unavailable", http.StatusBadGateway)
			return true
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "max-age=3600")
	http.ServeFile(w, r, path)
	return true
}

// cell makes sure the cache has a fresh copy of the cell and returns its path.
// Concurrent requests for the same cell share one API call.
func (l *live) cell(key string) (string, error) {
	path := filepath.Join(l.dir, key+".json")
	if fi, err := os.Stat(path); err == nil && time.Since(fi.ModTime()) < l.maxAge {
		return path, nil
	}
	l.mu.Lock()
	if wg, ok := l.inflight[key]; ok {
		l.mu.Unlock()
		wg.Wait()
		return path, nil
	}
	wg := &sync.WaitGroup{}
	wg.Add(1)
	l.inflight[key] = wg
	l.mu.Unlock()
	defer func() {
		l.mu.Lock()
		delete(l.inflight, key)
		l.mu.Unlock()
		wg.Done()
	}()

	l.sem <- struct{}{}
	start := time.Now()
	c, err := l.client.Cell(key, cellSize, cellPad, l.status)
	<-l.sem
	if err != nil {
		return path, err
	}
	b, _ := json.Marshal(c)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return path, err
	}
	log.Printf("plans %s: %d plans from API in %s", key, len(c.Plans), time.Since(start).Round(time.Millisecond))
	return path, os.Rename(tmp, path)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-cache")
	json.NewEncoder(w).Encode(v)
}
