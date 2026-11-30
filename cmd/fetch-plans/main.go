// Command fetch-plans downloads digital detaljplaner from Lantmäteriet's
// Nationella geodataplattformen (NGP) and publishes them as static JSON in a
// 1 km grid under web/data/plans, for the app to load.
//
// Credentials (from the environment or .env in the working directory):
//
//	LM_CLIENT_ID      consumer key from Lantmäteriet's API portal
//	LM_CLIENT_SECRET  consumer secret
//	LM_ENV            "prod" (default) or "ver" (Lantmäteriet's test environment)
//
// Usage:
//
//	go run ./cmd/fetch-plans                       # Stockholm inner city
//	go run ./cmd/fetch-plans -bbox 667000,6575000,680000,6588000
//	go run ./cmd/fetch-plans -sample               # fictional demo plans, no credentials
//
// API: Geodatakatalog Sökning, detaljplan v2 (OGC API Features / STAC search).
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/martin/archreg/engine/ngp"
	"github.com/martin/archreg/engine/plans"
	"github.com/martin/archreg/engine/rules"
)

const cellSize = 1000.0

func main() {
	out := flag.String("out", "web/data/plans", "output directory")
	bbox := flag.String("bbox", "667000,6575000,680000,6588000", "area to fetch, SWEREF 99 TM: minE,minN,maxE,maxN")
	sample := flag.Bool("sample", false, "write fictional demo plans instead of fetching")
	statusFilter := flag.String("status", "laga kraft", "only keep plans with this status (empty = all)")
	dump := flag.String("dump", "", "also save the raw API features to this file (for debugging)")
	flag.Parse()
	ngp.LoadDotEnv(".env")

	var ps []rules.Plan
	source := "Lantmäteriet, Nationella geodataplattformen (detaljplan)"
	if *sample {
		ps = samplePlans()
		source = "FICTIONAL SAMPLE DATA — not real plans"
	} else {
		var err error
		ps, err = fetchNGP(*bbox, *statusFilter, *dump)
		if err != nil {
			log.Fatal(err)
		}
	}
	if err := write(*out, ps, source, *sample); err != nil {
		log.Fatal(err)
	}
	log.Printf("wrote %d plans to %s", len(ps), *out)
}

func write(dir string, ps []rules.Plan, source string, sample bool) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	// Remove old cells so stale plans don't linger.
	old, _ := filepath.Glob(filepath.Join(dir, "*_*.json"))
	for _, f := range old {
		os.Remove(f)
	}
	cells := map[string][]rules.Plan{}
	for _, p := range ps {
		for _, c := range plans.Cells(p.Boundary, cellSize) {
			cells[c] = append(cells[c], p)
		}
	}
	idx := plans.Index{
		Generated: time.Now().UTC().Format(time.RFC3339), Source: source,
		CRS: "EPSG:3006", CellSize: cellSize, Sample: sample, Count: len(ps),
	}
	for k, v := range cells {
		idx.Cells = append(idx.Cells, k)
		if err := writeJSON(filepath.Join(dir, k+".json"), plans.Cell{Plans: v}); err != nil {
			return err
		}
	}
	sort.Strings(idx.Cells)
	return writeJSON(filepath.Join(dir, "index.json"), idx)
}

func writeJSON(path string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

// --- NGP -------------------------------------------------------------------

func fetchNGP(bbox, status, dump string) ([]rules.Plan, error) {
	c, err := ngp.New(ngp.Secret("LM_CLIENT_ID"), ngp.Secret("LM_CLIENT_SECRET"), os.Getenv("LM_ENV"))
	if err != nil {
		return nil, fmt.Errorf("%v, or use -sample", err)
	}
	var box [4]float64
	parts := strings.Split(bbox, ",")
	if len(parts) != 4 {
		return nil, fmt.Errorf("-bbox needs 4 numbers")
	}
	for i, s := range parts {
		if _, err := fmt.Sscan(strings.TrimSpace(s), &box[i]); err != nil {
			return nil, fmt.Errorf("bad -bbox: %v", err)
		}
	}
	var raw [][]byte
	pageNo, total := 0, 0
	fs, err := c.Search(box, func(b []byte) {
		pageNo++
		if dump != "" {
			raw = append(raw, b)
		}
		var p struct{ Features []json.RawMessage }
		json.Unmarshal(b, &p)
		total += len(p.Features)
		log.Printf("page %d: %d features (total %d)", pageNo, len(p.Features), total)
	})
	if err != nil {
		return nil, err
	}
	if dump != "" {
		os.WriteFile(dump, []byte("["+string(bytes.Join(raw, []byte(",")))+"]"), 0o644)
	}
	return ngp.Normalise(fs, status), nil
}
