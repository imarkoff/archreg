package app

import (
	"encoding/json"
	"maps"

	"github.com/martin/archreg/engine/ingest"
	"github.com/martin/archreg/engine/rules"
)

// RevisionState is the editable state needed to reopen the latest revision.
// Browser storage keeps the loader input and mesh buffer alongside it.
type RevisionState struct {
	Pin           *Pin                     `json:"pin"`
	Plans         []*rules.Plan            `json:"plans"`
	PlanIdx       int                      `json:"planIdx"`
	Project       Project                  `json:"project"`
	Placement     *ingest.Placement        `json:"placement"`
	LayerKinds    map[string]string        `json:"layerKinds"`
	RoomTypes     map[string]string        `json:"roomTypes"`
	Escape        map[string]bool          `json:"escape"`
	External      map[string]bool          `json:"external"`
	PartOverrides map[string]rules.Element `json:"partOverrides,omitempty"`
}

// RevisionReport captures the original findings and their context independently
// of the active model and of later changes to the rules or site.
type RevisionReport struct {
	State          RevisionState     `json:"state"`
	Output         *rules.Output     `json:"output"`
	RulesetVersion string            `json:"rulesetVersion"`
	Names          map[string]string `json:"names"`
	Lang           string            `json:"lang"`
}

func writableMap[K comparable, V any](m map[K]V) map[K]V {
	if m == nil {
		return make(map[K]V)
	}
	return maps.Clone(m)
}

func clonePartOverrides(overrides map[string]rules.Element) map[string]rules.Element {
	cloned := make(map[string]rules.Element, len(overrides))
	for id, fields := range overrides {
		cloned[id] = maps.Clone(fields)
	}
	return cloned
}

func (a *App) revisionReport() *RevisionReport {
	state := RevisionState{
		Pin: a.Pin, Plans: a.Plans, PlanIdx: a.PlanIdx, Project: a.Project,
		LayerKinds: maps.Clone(a.layerKinds), RoomTypes: maps.Clone(a.roomType),
		Escape: maps.Clone(a.escape), External: maps.Clone(a.external),
		PartOverrides: clonePartOverrides(a.partOverrides),
	}
	if a.Placement != nil {
		p := *a.Placement
		state.Placement = &p
	}
	return &RevisionReport{
		State: state, Output: a.Output, RulesetVersion: a.ruleset.Version,
		Names: a.elementNames(), Lang: string(a.Lang),
	}
}

// RestoreModel reopens the latest saved workspace without submitting a new revision.
func (a *App) RestoreModel(rawJSON []byte, positions []float32, stateJSON []byte) *View {
	var state RevisionState
	if err := json.Unmarshal(stateJSON, &state); err != nil {
		a.mu.Lock()
		defer a.mu.Unlock()
		v := a.view()
		v.Error = a.Lang.F("Couldn't read the model: %s", err.Error())
		return v
	}
	return a.loadModel(rawJSON, positions, &state)
}

// RestoreWorkspace restores the site and project after the active upload was discarded.
func (a *App) RestoreWorkspace(stateJSON []byte) (*View, error) {
	var state RevisionState
	if err := json.Unmarshal(stateJSON, &state); err != nil {
		return nil, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.restoreSiteAndProject(state)
	a.Project = a.Project.siteOnly()
	a.recheck()
	return a.view(), nil
}

func (a *App) restoreSiteAndProject(state RevisionState) {
	a.siteRequest++
	a.Pin, a.Plans, a.PlanIdx = state.Pin, state.Plans, state.PlanIdx
	a.Project = state.Project
	if a.Pin != nil {
		a.flyTo = []float64{a.Pin.Lon, a.Pin.Lat, 18}
	}
}
