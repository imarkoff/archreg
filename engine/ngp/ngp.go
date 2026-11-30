// Package ngp talks to Lantmäteriet's Nationella geodataplattformen:
// Geodatakatalog Sökning, detaljplan v2 (OGC API Features / STAC search,
// OAuth2 client credentials). Native only: the browser never sees the keys.
package ngp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/martin/archreg/engine/plans"
	"github.com/martin/archreg/engine/rules"
)

// Client is safe for concurrent use and renews its token when it expires.
type Client struct {
	base, api, id, secret string
	http                  *http.Client

	mu    sync.Mutex
	token string
	exp   time.Time
}

// New makes a client. env is "prod" (default) or "ver" (Lantmäteriet's test
// environment).
func New(id, secret, env string) (*Client, error) {
	if id == "" || secret == "" {
		return nil, fmt.Errorf("set LM_CLIENT_ID and LM_CLIENT_SECRET (in .env or the environment)")
	}
	base := "https://api.lantmateriet.se"
	if env == "ver" {
		base = "https://api-ver.lantmateriet.se"
	}
	return &Client{base: base, api: base + "/distribution/geodatakatalog/sokning/v1/detaljplan/v2",
		id: id, secret: secret, http: &http.Client{Timeout: 60 * time.Second}}, nil
}

func (c *Client) accessToken() (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.token != "" && time.Now().Before(c.exp) {
		return c.token, nil
	}
	req, _ := http.NewRequest("POST", c.base+"/token", strings.NewReader("grant_type=client_credentials"))
	req.SetBasicAuth(c.id, c.secret)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("token: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("token: HTTP %d: %s", resp.StatusCode, trim(body))
	}
	var t struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &t); err != nil || t.AccessToken == "" {
		return "", fmt.Errorf("token: unexpected response: %s", trim(body))
	}
	if t.ExpiresIn <= 0 {
		t.ExpiresIn = 3600
	}
	c.token = t.AccessToken
	c.exp = time.Now().Add(time.Duration(t.ExpiresIn)*time.Second - time.Minute)
	return c.token, nil
}

// Search returns every feature (plans and regulations) intersecting the box,
// given in SWEREF 99 TM as minE, minN, maxE, maxN. Each raw page is passed to
// raw if it isn't nil.
func (c *Client) Search(box [4]float64, raw func([]byte)) ([]Feature, error) {
	body, _ := json.Marshal(map[string]any{"bbox": box, "limit": 1000})
	crs := "http://www.opengis.net/def/crs/EPSG/0/3006"
	u := c.api + "/search?" + url.Values{"crs": {crs}, "bbox-crs": {crs}}.Encode()
	method := "POST"
	var all []Feature
	for pageNo := 1; u != ""; pageNo++ {
		p, b, err := c.do(method, u, body)
		if err != nil {
			return nil, err
		}
		all = append(all, p.Features...)
		if raw != nil {
			raw(b)
		}
		u = ""
		for _, l := range p.Links {
			if l.Rel != "next" {
				continue
			}
			u = l.Href
			method = "GET"
			if strings.EqualFold(l.Method, "POST") {
				method = "POST"
				if len(l.Body) > 0 {
					if l.Merge {
						body = mergeJSON(body, l.Body)
					} else {
						body = l.Body
					}
				}
			} else {
				body = nil
			}
		}
		if pageNo > 500 {
			return nil, fmt.Errorf("too many pages; use a smaller box")
		}
	}
	return all, nil
}

type link struct {
	Rel    string          `json:"rel"`
	Href   string          `json:"href"`
	Method string          `json:"method"`
	Body   json.RawMessage `json:"body"`
	Merge  bool            `json:"merge"`
}

// Feature is one item from the search API.
type Feature struct {
	ID         string          `json:"id"`
	Geometry   json.RawMessage `json:"geometry"`
	Properties struct {
		Feature struct {
			Typ     string `json:"typ"`
			Etikett string `json:"etikett"`
		} `json:"feature"`
		Title      string `json:"title"`
		Detaljplan *struct {
			Objektidentitet string `json:"objektidentitet"`
			Beteckning      string `json:"beteckning"`
			Namn            string `json:"namn"`
			Status          string `json:"status"`
			DatumLagakraft  string `json:"datumLagakraft"`
		} `json:"detaljplan"`
		Planbestammelse *struct {
			Katalogref  string `json:"planbestammelsekatalogreferens"`
			Formulering string `json:"bestammelseformulering"`
			Varde       *struct {
				Variabelvarde *float64 `json:"variabelvarde"`
				Vardetyp      string   `json:"vardetyp"`
				Enhet         string   `json:"enhet"`
			} `json:"bestammelsevarde"`
			Anvandningsform string `json:"anvandningsform"`
			Kategori        string `json:"kategori"`
			Underkategori   string `json:"underkategori"`
		} `json:"planbestammelse"`
	} `json:"properties"`
	Links  []link `json:"links"`
	Assets map[string]struct {
		Href  string   `json:"href"`
		Title string   `json:"title"`
		Roles []string `json:"roles"`
	} `json:"assets"`
	Collection string `json:"collection"`
}

type page struct {
	Features []Feature `json:"features"`
	Links    []link    `json:"links"`
}

func (c *Client) do(method, u string, body []byte) (*page, []byte, error) {
	p, b, status, err := c.try(method, u, body)
	if status == http.StatusUnauthorized {
		// Another client with the same keys got a new token, which revokes
		// ours. Get a fresh one and try once more.
		c.mu.Lock()
		c.token = ""
		c.mu.Unlock()
		p, b, _, err = c.try(method, u, body)
	}
	return p, b, err
}

func (c *Client) try(method, u string, body []byte) (*page, []byte, int, error) {
	var r io.Reader
	if body != nil {
		r = bytes.NewReader(body)
	}
	tok, err := c.accessToken()
	if err != nil {
		return nil, nil, 0, err
	}
	req, _ := http.NewRequest(method, u, r)
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Accept", "application/geo+json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, nil, 0, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return nil, nil, resp.StatusCode, fmt.Errorf("%s %s: HTTP %d: %s", method, u, resp.StatusCode, trim(b))
	}
	var p page
	if err := json.Unmarshal(b, &p); err != nil {
		return nil, nil, resp.StatusCode, fmt.Errorf("%s: %w", u, err)
	}
	return &p, b, resp.StatusCode, nil
}

// Normalise turns search features into plans with their regulations,
// keeping only plans with the given status (empty = all).
func Normalise(fs []Feature, status string) []rules.Plan {
	byID := map[string]*rules.Plan{}
	var order []string
	parentOf := func(f Feature) string {
		for _, l := range f.Links {
			if l.Rel == "huvudobjekt" {
				h, _, _ := strings.Cut(l.Href, "?") // links carry ?crs=…
				return h[strings.LastIndex(h, "/")+1:]
			}
		}
		if d := f.Properties.Detaljplan; d != nil {
			return d.Objektidentitet
		}
		return ""
	}
	// Plans first.
	for _, f := range fs {
		d := f.Properties.Detaljplan
		if f.Properties.Feature.Typ != "detaljplan" || d == nil {
			continue
		}
		if status != "" && !strings.EqualFold(d.Status, status) {
			continue
		}
		p := &rules.Plan{
			ID: firstNonEmpty(d.Beteckning, d.Objektidentitet, f.ID), Name: d.Namn, Status: d.Status,
			LegallyBinding: firstN(d.DatumLagakraft, 10),
			Boundary:       &rules.Geometry{},
		}
		if err := json.Unmarshal(f.Geometry, p.Boundary); err != nil || (p.Boundary.Type != "Polygon" && p.Boundary.Type != "MultiPolygon") {
			continue
		}
		for _, a := range f.Assets {
			for _, r := range a.Roles {
				if r == "beslutshandling" && p.URL == "" {
					p.URL = a.Href
				}
			}
		}
		byID[f.ID] = p
		order = append(order, f.ID)
	}
	// Then regulations.
	for _, f := range fs {
		pb := f.Properties.Planbestammelse
		if pb == nil {
			continue
		}
		p := byID[parentOf(f)]
		if p == nil {
			continue
		}
		r := rules.PlanRegulation{
			ID: f.ID, Type: f.Properties.Feature.Typ, Label: f.Properties.Feature.Etikett, Category: pb.Kategori, Subcategory: pb.Underkategori,
			Text: pb.Formulering, CatalogRef: pb.Katalogref, UseForm: pb.Anvandningsform,
		}
		if pb.Varde != nil {
			r.Value, r.ValueType, r.Unit = pb.Varde.Variabelvarde, pb.Varde.Vardetyp, pb.Varde.Enhet
		}
		if len(f.Geometry) > 0 && string(f.Geometry) != "null" {
			g := &rules.Geometry{}
			if json.Unmarshal(f.Geometry, g) == nil && (g.Type == "Polygon" || g.Type == "MultiPolygon") {
				r.Geometry = g
			}
		}
		p.Regulations = append(p.Regulations, r)
	}
	out := make([]rules.Plan, 0, len(order))
	for _, id := range order {
		out = append(out, *byID[id])
	}
	return out
}

func mergeJSON(a, b []byte) []byte {
	var ma, mb map[string]any
	json.Unmarshal(a, &ma)
	json.Unmarshal(b, &mb)
	if ma == nil {
		ma = map[string]any{}
	}
	for k, v := range mb {
		ma[k] = v
	}
	out, _ := json.Marshal(ma)
	return out
}

func trim(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 300 {
		s = s[:300] + "…"
	}
	return s
}

func firstNonEmpty(s ...string) string {
	for _, x := range s {
		if x != "" {
			return x
		}
	}
	return ""
}

func firstN(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// LoadDotEnv sets variables from a .env file that aren't already set.
func LoadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(strings.TrimPrefix(line, "export "), "=")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.Trim(strings.TrimSpace(v), `"'`)
		if os.Getenv(k) == "" {
			os.Setenv(k, v)
		}
	}
}

// Secret returns a trimmed secret from the environment variable name, or from
// the file path in <name>_FILE when the direct variable is empty (Docker/systemd
// file-mounted secrets). It returns "" if neither is set or the file cannot be read.
func Secret(name string) string {
	if v := strings.TrimSpace(os.Getenv(name)); v != "" {
		return v
	}
	p := strings.TrimSpace(os.Getenv(name + "_FILE"))
	if p == "" {
		return ""
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// Cell fetches the plans for one grid cell of the static layout (see package
// plans). The query box is padded so that regulations of a building that
// straddles the cell edge are still included.
func (c *Client) Cell(key string, size, pad float64, status string) (plans.Cell, error) {
	var x, y int
	if _, err := fmt.Sscanf(key, "%d_%d", &x, &y); err != nil {
		return plans.Cell{}, fmt.Errorf("bad cell %q", key)
	}
	box := [4]float64{float64(x)*size - pad, float64(y)*size - pad, float64(x+1)*size + pad, float64(y+1)*size + pad}
	fs, err := c.Search(box, nil)
	if err != nil {
		return plans.Cell{}, err
	}
	ps := Normalise(fs, status)
	if ps == nil {
		ps = []rules.Plan{}
	}
	return plans.Cell{Plans: ps}, nil
}
