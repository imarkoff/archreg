package app

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/martin/archreg/engine/ingest"
	"github.com/martin/archreg/engine/rules"
)

func TestReviewInputsAndReset(t *testing.T) {
	a := newTestApp(t)
	a.Init()
	raw, positions := ingest.Sample()
	rawJSON, err := json.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	a.LoadModel(rawJSON, positions)

	v := selectCheck(t, a, "bfs2026-4.bikeParking")
	for _, field := range []string{"apartments:", "bikeParking:"} {
		if !strings.Contains(v.Panel, `data-check-input="`+field+`"`) {
			t.Fatalf("bicycle check should expose %s", field)
		}
	}
	if strings.Contains(v.Panel, `data-check-input="propertyArea:"`) {
		t.Fatal("an unrelated fact should not be editable from the bicycle check")
	}
	a.Action("correct-input", "12", "apartments:")
	bad := a.Action("correct-input", "1.5", "bikeParking:")
	if bad.Error == "" || a.Project.BikeParking != nil {
		t.Fatal("fractional counts must be rejected")
	}
	a.Action("correct-input", "26", "bikeParking:")
	if a.selectedResult() == nil || a.selectedResult().Status != rules.Pass {
		t.Fatal("entered bicycle counts should recalculate the selected result")
	}

	v = selectCheck(t, a, "bfs2024-12.door.entrance")
	if !strings.Contains(v.Panel, `data-check-input="clearWidth:D01"`) {
		t.Fatal("the door check should allow reviewing the measured door")
	}
	v = a.Action("correct-input", "0.84", "width:D01")
	if a.partCorrection("D01", "width") != 0.84 || !strings.Contains(v.Panel, "Original value 0.78 m") {
		t.Fatal("correcting a detected width should retain its original value")
	}
	a.Action("reset-input", "", "width:D01")
	if a.partCorrection("D01", "width") != nil || a.selectedResult().Status != rules.Fail {
		t.Fatal("reset should restore the detected width and original finding")
	}
	a.Action("correct-input", "0,85", "clearWidth:D01")
	if a.selectedResult() == nil || a.selectedResult().Status == rules.Fail {
		t.Fatal("correcting the clear width should update the selected result")
	}
	saved := a.revisionReport()
	if a.Building.Doors[len(a.Building.Doors)-1]["clearWidth"] != nil {
		t.Fatal("editing a check must leave the imported door value intact")
	}
	v = a.Action("tab", "model", "")
	if !strings.Contains(v.Panel, "User supplied") || !strings.Contains(v.Panel, "0.85 m") {
		t.Fatal("the inventory should show the corrected clear width")
	}
	stateJSON, err := json.Marshal(saved.State)
	if err != nil {
		t.Fatal(err)
	}
	reopened := newTestApp(t)
	reopened.Init()
	v = reopened.RestoreModel(rawJSON, positions, stateJSON)
	if v.Error != "" || reopened.partCorrection("D01", "clearWidth") != 0.85 {
		t.Fatal("restoring the same revision should restore the correction")
	}
	selectCheck(t, reopened, "bfs2024-12.door.entrance")
	reopened.Action("reset-input", "", "clearWidth:D01")
	if reopened.partCorrection("D01", "clearWidth") != nil || reopened.selectedResult().Status != rules.Fail {
		t.Fatal("reset should restore the original failing door check")
	}
	if saved.State.PartOverrides["D01"]["clearWidth"] != 0.85 {
		t.Fatal("the earlier snapshot should retain its own correction")
	}

	a.LoadModel(rawJSON, positions)
	if a.partCorrection("D01", "clearWidth") != nil || a.Project.Apartments != nil || a.Project.BikeParking != nil {
		t.Fatal("a new upload should use the new file without old model corrections")
	}
}

func TestModelInventoryFromUpload(t *testing.T) {
	a := newTestApp(t)
	a.Init()
	raw, positions := ingest.Sample()
	raw.Source, raw.FileName, raw.BuildingName, raw.BuildingFacts = "ifc", "separate.ifc", "Studio East", nil
	raw.Elements = append(raw.Elements, ingest.RawElement{
		ID: "1000", Kind: "space", IfcType: "IFCSPACE", Name: "Archive office", Storey: "storey-0",
		Attrs: map[string]any{"NetFloorArea": 15.0},
	})
	bytes, err := json.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	v := a.LoadModel(bytes, positions)
	for _, want := range []string{"Studio East", "Archive office", "IFCSPACE", "No preview geometry", "From file", "Estimated from geometry"} {
		if !strings.Contains(v.Panel, want) {
			t.Errorf("inventory is missing %q", want)
		}
	}
	if strings.Contains(v.Panel, "Sample data") || strings.Contains(v.Panel, "Project details") || a.buildingFacts()["use"] != nil {
		t.Fatal("ordinary uploads must use their own inventory and leave unknown use unresolved")
	}
}
