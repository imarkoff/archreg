package app

import (
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/martin/archreg/engine/ingest"
	"github.com/martin/archreg/engine/plans"
	ruleset "github.com/martin/archreg/rules"
)

func newTestApp(t *testing.T) *App {
	t.Helper()
	prevStatus := aiStatusFn
	aiStatusFn = func(string) bool { return false }
	t.Cleanup(func() { aiStatusFn = prevStatus })

	a, err := New("http://localhost/", ruleset.Boverket2026)
	if err != nil {
		t.Fatal(err)
	}
	a.store = plans.NewStore(func(name string) ([]byte, error) {
		return os.ReadFile(filepath.Join("testdata/plans", name))
	})
	reverseGeocodeFn = func(lon, lat float64) string { return "Valhallavägen 201, Stockholm" }
	return a
}

func TestFlow(t *testing.T) {
	a := newTestApp(t)
	v := a.Init()
	if !strings.Contains(v.Panel, "Pick a site") || !strings.Contains(v.Panel, `class="rail"`) {
		t.Fatalf("start panel: %s", v.Panel)
	}

	v = a.DropPin(18.0835, 59.3468) // centre of sample plan 1
	if !strings.Contains(v.Panel, "EXEMPEL-2023/01") || !strings.Contains(v.Panel, "Valhallavägen 201") ||
		!strings.Contains(v.Panel, "Ridge height ≤ 16 m") || !strings.Contains(v.Panel, ">sample<") {
		t.Fatalf("pin panel: %s", v.Panel)
	}
	if len(v.Map.Regs["features"].([]map[string]any)) != 2 {
		t.Errorf("regulation areas: %v", v.Map.Regs)
	}

	raw, pos := ingest.Sample()
	rj, _ := json.Marshal(raw)
	v = a.LoadModel(rj, pos)
	if v.Error != "" {
		t.Fatal(v.Error)
	}
	if v.Model == nil || !v.Model.Rebuild || len(v.Map.Footprint["features"].([]map[string]any)) != 1 {
		t.Fatalf("model view %+v", v.Model)
	}
	for _, tab := range []string{"model", "results", "site", "ask"} {
		v = a.Action("tab", tab, "")
		if strings.Contains(v.Panel, "Template error") {
			t.Fatalf("%s: %s", tab, v.Panel)
		}
	}
	// Issues: worst first, one row per rule. The three failing escape
	// windows are one row with a figure, not three sentences.
	v = a.Action("tab", "results", "")
	for _, want := range []string{"4 to fix", "Must fix", "Escape window <span class=\"muted\">×3</span>",
		"1.1 m · needs ≥ 1.5 m", "Entrance door width", "Check by hand", "Passed"} {
		if !strings.Contains(v.Panel, want) {
			t.Errorf("issues panel lacks %q", want)
		}
	}
	if n := strings.Count(v.Panel, ">Escape window"); n != 1 {
		t.Errorf("escape window rows: %d, want 1", n)
	}
	// The sample sits in the middle of plan 1: 24×12 m, 3 storeys, 9.4 m.
	fails := map[string]bool{}
	for _, r := range a.Output.Results {
		if r.Status == "fail" {
			fails[r.RuleID] = true
		}
	}
	for _, id := range []string{"bfs2024-12.bathroom.turning", "bfs2024-7.escapeWindow", "bfs2024-12.elevator", "bfs2024-12.door.entrance"} {
		if !fails[id] {
			t.Errorf("expected %s to fail; fails: %v", id, fails)
		}
	}

	childManual := false
	for _, r := range a.Output.Results {
		if r.RuleID == "bfs2024-9.window.childSafety" && r.Status == "manual" {
			childManual = true
		}
	}
	if !childManual {
		t.Error("the 0.4 m sill window should need a child safety check")
	}

	// Moving onto the prickmark strip (south edge of plan 1) fails dp.prickmark.
	v = a.MoveModel(18.0835, 59.3468-55/111320.0)
	found := false
	for _, r := range a.Output.Results {
		if r.RuleID == "dp.prickmark" && r.Status != "pass" {
			found = true
		}
	}
	if !found {
		t.Error("prickmark not flagged after moving onto it")
	}

	// Select a result → focus 3D and highlight.
	for i, r := range a.Output.Results {
		if r.RuleID == "bfs2024-7.escapeWindow" {
			v = a.Action("select", itoa(i), "")
			if v.Focus != "3d" || len(v.Model.Highlight) != 3 { // all three windows
				t.Errorf("select: focus %q highlight %v", v.Focus, v.Model.Highlight)
			}
		}
	}

	// Chat.
	v = a.Action("ask", "what does e1 mean?", "")
	if !strings.Contains(v.Chat, "1200") {
		t.Errorf("chat e1: %s", v.Chat)
	}
	v = a.Action("ask", "why does the window fail?", "")
	if !strings.Contains(strings.ToLower(v.Chat), "escape window") {
		t.Errorf("chat why: %s", v.Chat)
	}

	// Project info changes results.
	a.Action("bikeParking", "40", "")
	a.Action("apartments", "12", "")
	for _, r := range a.Output.Results {
		if r.RuleID == "bfs2026-4.bikeParking" && r.Status != "pass" {
			t.Errorf("bike parking 40/12 should pass: %+v", r)
		}
	}
}

func itoa(i int) string { b, _ := json.Marshal(i); return string(b) }

func TestPlacementOnMap(t *testing.T) {
	a := newTestApp(t)
	a.Init()
	a.DropPin(18.0835, 59.3468) // centre of EXEMPEL-2023/01
	raw, pos := ingest.Sample()
	rj, _ := json.Marshal(raw)
	v := a.LoadModel(rj, pos)

	// The 3D map gets the plan's height limit and where the model stands.
	env := v.Map.Envelope["features"].([]map[string]any)
	if len(env) != 1 || env[0]["properties"].(map[string]any)["height"] != 16.0 {
		t.Fatalf("envelope: %v", env)
	}
	p := v.Map.Place
	if p == nil || p.Scale != 1 || p.Radius < 13 || p.Radius > 14 {
		t.Fatalf("place: %+v", p)
	}
	if d := math.Hypot(p.Origin[0]-18.0835, p.Origin[1]-59.3468); d > 1e-6 {
		t.Errorf("model not centred on the pin: %v", p.Origin)
	}
	state := func(v *View) string {
		return v.Map.Footprint["features"].([]map[string]any)[0]["properties"].(map[string]any)["state"].(string)
	}
	if s := state(v); s != "ok" {
		t.Errorf("clear site: state %q", s)
	}
	// Onto the prickmark strip along the south edge (55 m south).
	v = a.MoveModel(18.0835, 59.3468-55/111320.0)
	if s := state(v); s != "conflict" {
		t.Errorf("on prickmark: state %q", s)
	}
}

func TestMoveToNewSite(t *testing.T) {
	a := newTestApp(t)
	a.Init()
	a.DropPin(18.0835, 59.3468)
	raw, pos := ingest.Sample()
	rj, _ := json.Marshal(raw)
	a.LoadModel(rj, pos)
	a.Action("rotate", "30", "")
	e0, n0 := a.Placement.E, a.Placement.N

	// A click on the same site (here 40 m away) leaves the building alone.
	a.DropPin(18.0835, 59.3468+40/111320.0)
	if a.Placement.E != e0 || a.Placement.N != n0 {
		t.Fatal("building moved on a nearby click")
	}
	// A pin on another site (Södermalm) takes the building along, rotation kept.
	a.DropPin(18.0585, 59.3172)
	if math.Hypot(a.Placement.E-a.Pin.E, a.Placement.N-a.Pin.N) > 0.01 || a.Placement.RotationDeg != 30 {
		t.Fatalf("building didn't follow: %+v vs pin %+v", a.Placement, a.Pin)
	}
	// Reset: back on the pin, unrotated.
	a.MoveModel(18.0590, 59.3175)
	a.Action("reset-placement", "", "")
	if math.Hypot(a.Placement.E-a.Pin.E, a.Placement.N-a.Pin.N) > 0.01 || a.Placement.RotationDeg != 0 {
		t.Fatalf("reset: %+v", a.Placement)
	}
}

func TestSwedish(t *testing.T) {
	a := newTestApp(t)
	a.Init()
	a.Action("lang", "sv", "")
	a.DropPin(18.0835, 59.3468)
	raw, pos := ingest.Sample()
	rj, _ := json.Marshal(raw)
	a.LoadModel(rj, pos)

	v := a.Action("tab", "results", "")
	for _, want := range []string{"4 att åtgärda", "Måste åtgärdas", "Utrymningsfönster", "krav ≥ 1,5 m", "Vändzon i badrum", "Kontrollera för hand", "Godkänt", "BFS 2024:12"} {
		if !strings.Contains(v.Panel, want) {
			t.Errorf("issues lack %q", want)
		}
	}
	for _, en := range []string{"Must fix", "needs ≥", "Check by hand", "Escape window", "Passed", "to fix"} {
		if strings.Contains(v.Panel, en) {
			t.Errorf("issues still say %q", en)
		}
	}
	// Open a row: the explanation is Swedish too.
	for i, r := range a.Output.Results {
		if r.RuleID == "bfs2024-7.escapeWindow" {
			v = a.Action("select", itoa(i), "")
			break
		}
	}
	if !strings.Contains(v.Panel, "Fönster sovrum (utrymning): bredd plus höjd") || !strings.Contains(v.Panel, "säkert under 1,5 m") {
		t.Errorf("explanation not Swedish:\n%s", v.Panel)
	}
	v = a.Action("tab", "site", "")
	if !strings.Contains(v.Panel, "Nockhöjd ≤ 16 m") || !strings.Contains(v.Panel, "Ej byggnad (prickmark)") || !strings.Contains(v.Panel, ">Plats<") {
		t.Errorf("site panel not Swedish:\n%s", v.Panel)
	}
	v = a.Action("tab", "model", "")
	if !strings.Contains(v.Panel, "Projektuppgifter") || !strings.Contains(v.Panel, "Återställ till nålen") || !strings.Contains(v.Panel, ">sovrum<") {
		t.Errorf("model panel not Swedish")
	}
	v = a.Action("ask", "vad betyder e1?", "")
	if !strings.Contains(v.Chat, "e1 i plan") || !strings.Contains(v.Chat, "Största byggnadsarea") {
		t.Errorf("chat: %s", v.Chat)
	}
	// And back.
	v = a.Action("lang", "en", "")
	if !strings.Contains(v.Panel, "Project details") || v.Lang != "en" {
		t.Error("switching back to English")
	}
}

func TestAskGeminiAndFallback(t *testing.T) {
	var statusCode int
	var gotPayload aiAskPayload
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/ai/status":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"enabled":true}`))
		case "/api/ask":
			if statusCode != 0 && statusCode != http.StatusOK {
				w.WriteHeader(statusCode)
				return
			}
			if err := json.NewDecoder(r.Body).Decode(&gotPayload); err != nil {
				t.Fatalf("decode payload: %v", err)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"answer":"Window W-04 fails BFS 2024:7 2 kap. 26 § because width + height is 1.1 m."}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	prevStatus := aiStatusFn
	aiStatusFn = fetchAIStatus
	t.Cleanup(func() { aiStatusFn = prevStatus })

	a, err := New(srv.URL+"/", ruleset.Boverket2026)
	if err != nil {
		t.Fatal(err)
	}
	a.store = plans.NewStore(func(name string) ([]byte, error) {
		return os.ReadFile(filepath.Join("testdata/plans", name))
	})
	reverseGeocodeFn = func(lon, lat float64) string { return "Valhallavägen 201, Stockholm" }

	a.Init()
	if !a.aiEnabled {
		t.Fatal("expected Init to detect AI enabled")
	}
	a.DropPin(18.0835, 59.3468)
	raw, pos := ingest.Sample()
	rj, _ := json.Marshal(raw)
	a.LoadModel(rj, pos)

	statusCode = http.StatusOK
	v := a.Action("ask", "Why does my window fail?", "")
	if !strings.Contains(v.Chat, "BFS 2024:7 2 kap. 26 §") || !strings.Contains(v.Chat, "ai-tag") {
		t.Fatalf("expected Gemini AI answer and badge, got: %s", v.Chat)
	}
	if gotPayload.Context == nil || gotPayload.Context.Plan == nil || gotPayload.Context.Plan.ID != "EXEMPEL-2023/01" {
		t.Fatalf("expected plan context sent to AI, got %+v", gotPayload.Context)
	}
	if gotPayload.Context.Results == nil || len(gotPayload.Context.Results.Issues) == 0 {
		t.Fatalf("expected failing issues in AI context")
	}

	// Rate limit (429) surfaces friendly limit message.
	statusCode = http.StatusTooManyRequests
	v = a.Action("ask", "Another question", "")
	if !strings.Contains(v.Chat, "Too many AI requests") {
		t.Fatalf("expected rate limit message, got: %s", v.Chat)
	}

	// Server error (503) falls back to deterministic rule-based answer.
	statusCode = http.StatusServiceUnavailable
	v = a.Action("ask", "what does e1 mean?", "")
	if !strings.Contains(v.Chat, "1200") {
		t.Fatalf("expected rule-based fallback on 503, got: %s", v.Chat)
	}
}

func TestRenderMarkdownAndPrepareFinish(t *testing.T) {
	htmlOut := string(renderMarkdown("### Heading\n\n- **Bold** item with `W-04`\n- <script>alert(1)</script>\n\n1. First step\n\n> Quoted rule"))
	for _, want := range []string{"<h4>Heading</h4>", "<ul><li><strong>Bold</strong> item with <code>W-04</code></li>", "&lt;script&gt;alert(1)&lt;/script&gt;", "<ol><li>First step</li></ol>", "<blockquote>Quoted rule</blockquote>"} {
		if !strings.Contains(htmlOut, want) {
			t.Fatalf("markdown missing %q in:\n%s", want, htmlOut)
		}
	}
	if strings.Contains(htmlOut, "<script>") {
		t.Fatalf("raw script tag leaked: %s", htmlOut)
	}

	a := newTestApp(t)
	a.Init()
	a.aiEnabled = true
	prep := a.PrepareAsk("Why does W-04 fail?")
	if prep.Fallback || prep.Payload == nil || prep.Payload.Question != "Why does W-04 fail?" {
		t.Fatalf("unexpected prep: %+v", prep)
	}
	v := a.FinishAsk("Why does W-04 fail?", "**W-04** fails.", true, false)
	if !strings.Contains(v.Chat, "<strong>W-04</strong> fails.") || !strings.Contains(v.Chat, "ai-tag") {
		t.Fatalf("unexpected finished chat HTML: %s", v.Chat)
	}
}
