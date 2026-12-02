package app

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/martin/archreg/engine/ingest"
)

func TestReplaceModelAndRestoreRevision(t *testing.T) {
	a := newTestApp(t)
	a.Init()
	a.DropPin(18.0818, 59.3420)
	raw, positions := ingest.Sample()
	encode := func(value any) []byte {
		t.Helper()
		b, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}

	first := a.LoadModel(encode(raw), positions)
	if first.Tab != "model" || first.Report == nil || !first.Model.Rebuild {
		t.Fatal("a successful import should open the model controls with a report")
	}
	a.Action("use", "house", "")
	a.Action("propertyArea", "350", "")
	a.MoveModel(18.0817, 59.3420)
	previous := a.Action("rotate", "24", "").Report
	a.Action("room-type", "bathroom", "student-override")
	a.Action("select", "0", "")
	saved := a.revisionReport()

	bad := a.LoadModel([]byte(`{"elements":[]}`), nil)
	if bad.Error == "" || bad.Model == nil || bad.Model.Rebuild || a.Output != saved.Output ||
		a.Building.FileName != raw.FileName || !reflect.DeepEqual(a.revisionReport().State, saved.State) {
		t.Fatal("failed replacement changed the active revision")
	}

	raw.FileName = "revision-2.ifc"
	next := a.LoadModel(encode(raw), positions)
	if next.Error != "" || next.Report == nil || !next.Model.Rebuild {
		t.Fatalf("replacement failed: %s", next.Error)
	}
	if next.Tab != "model" || next.ReportSequence <= first.ReportSequence || a.Selected != -1 {
		t.Fatal("replacement did not reset the model controls")
	}
	if !reflect.DeepEqual(next.Report.State.Placement, previous.State.Placement) ||
		!reflect.DeepEqual(next.Report.State.Pin, previous.State.Pin) ||
		!reflect.DeepEqual(next.Report.State.Project, previous.State.Project.siteOnly()) ||
		len(next.Report.State.RoomTypes) != 0 || a.plan().ID != "EXEMPEL-2023/01" {
		t.Fatal("replacement did not keep site facts and placement or clear model corrections")
	}

	raw.MapConversion = &ingest.MapConversion{CRS: "EPSG:3006", Eastings: 660000, Northings: 6570000}
	geo := a.LoadModel(encode(raw), positions)
	if geo.Report == nil || geo.Report.State.Placement.E > 661000 || !strings.Contains(geo.Error, "embedded coordinates") {
		t.Fatal("georeferenced replacement did not use and announce its new placement")
	}
	if previous.State.Placement.RotationDeg != 24 {
		t.Fatal("an earlier report's placement changed")
	}

	raw.MapConversion = nil
	restoredApp := newTestApp(t)
	restoredApp.Init()
	restored := restoredApp.RestoreModel(encode(raw), positions, encode(saved.State))
	if restored.Error != "" || restored.Report == nil || restored.Tab != "results" ||
		!reflect.DeepEqual(restored.Report.State, saved.State) {
		t.Fatalf("restoring the saved report did not recover its editable state: %s", restored.Error)
	}
}

func TestClearingUploadKeepsProjectAndSite(t *testing.T) {
	a := newTestApp(t)
	a.Init()
	a.DropPin(18.0818, 59.3420)
	raw, positions := ingest.Sample()
	rawJSON, err := json.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	a.LoadModel(rawJSON, positions)
	a.Action("propertyArea", "425", "")
	a.Action("room-type", "bathroom", "student-override")
	saved := a.revisionReport().State

	cleared := a.Action("clear-model", "", "")
	if cleared.Tab != "model" || cleared.Focus != "map" || cleared.Model == nil ||
		!cleared.Model.Clear || cleared.Report != nil || len(cleared.Map.Pin) != 2 {
		t.Fatalf("unexpected cleared view: %+v", cleared)
	}
	if a.Building != nil || a.Placement != nil || a.Selected != -1 || len(a.roomType) != 0 ||
		a.plan().ID != "EXEMPEL-2023/01" || !reflect.DeepEqual(a.Project, saved.Project) {
		t.Fatal("clearing an upload should remove its model state and retain the project and plan")
	}

	stateJSON, err := json.Marshal(saved)
	if err != nil {
		t.Fatal(err)
	}
	restoredApp := newTestApp(t)
	restoredApp.Init()
	restored, err := restoredApp.RestoreWorkspace(stateJSON)
	if err != nil {
		t.Fatal(err)
	}
	if restoredApp.Building != nil || restoredApp.Placement != nil || restored.Report != nil ||
		len(restoredApp.roomType) != 0 || !reflect.DeepEqual(restoredApp.Pin, saved.Pin) ||
		!reflect.DeepEqual(restoredApp.Project, saved.Project) || restoredApp.plan().ID != a.plan().ID {
		t.Fatal("restoring an empty workspace should restore context without an active revision")
	}
}
