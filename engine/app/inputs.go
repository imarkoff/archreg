package app

import (
	"maps"
	"math"
	"strconv"
	"strings"

	"github.com/martin/archreg/engine/ingest"
	"github.com/martin/archreg/engine/rules"
)

type inputField struct {
	Key, Label, Unit, Kind string
}

var buildingInputs = []inputField{
	{"use", "Building type", "", "use"},
	{"apartments", "Apartments", "", "count"},
	{"bikeParking", "Bike spaces", "", "count"},
	{"carParking", "Car spaces", "", "count"},
	{"chargingPoints", "EV chargers", "", "count"},
	{"elevators", "Lifts", "", "count"},
	{"baseElevation", "Ground level (RH 2000)", "m", "elevation"},
	{"propertyArea", "Property area", "m²", "measure"},
}

var partInputs = []inputField{
	{"type", "Room type", "", "room"},
	{"escape", "Escape window", "", "bool"},
	{"isExternal", "External opening", "", "bool"},
	{"area", "Room floor area", "m²", "measure"},
	{"ceilingHeight", "Ceiling height", "m", "measure"},
	{"minDimension", "Shortest room dimension", "m", "measure"},
	{"width", "Overall width", "m", "measure"},
	{"height", "Overall height", "m", "measure"},
	{"clearWidth", "Clear width", "m", "measure"},
	{"clearHeight", "Clear height", "m", "measure"},
	{"openingWidth", "Opening width", "m", "measure"},
	{"openingHeight", "Opening height", "m", "measure"},
	{"sillHeight", "Sill height", "m", "measure"},
}

type inputOption struct {
	Value, Label string
}

type reviewInput struct {
	ID, Target, Label, Unit, Kind, Value, Display, Original, Source string
	Corrected                                                       bool
	Options                                                         []inputOption
}

func (p *Project) number(key string) **float64 {
	switch key {
	case "apartments":
		return &p.Apartments
	case "bikeParking":
		return &p.BikeParking
	case "carParking":
		return &p.CarParking
	case "chargingPoints":
		return &p.ChargingPoints
	case "elevators":
		return &p.Elevators
	case "baseElevation":
		return &p.BaseElevation
	case "propertyArea":
		return &p.PropertyArea
	}
	return nil
}

func (p Project) siteOnly() Project {
	return Project{BaseElevation: p.BaseElevation, PropertyArea: p.PropertyArea}
}

func normalizedUse(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "house", "single-family", "single family", "enbostadshus", "småhus":
		return "house"
	case "apartments", "apartment building", "flerbostadshus":
		return "apartments"
	case "nonresidential", "non-residential", "lokalbyggnad":
		return "nonResidential"
	}
	return ""
}

func (a *App) fileBuildingFact(key string) any {
	if a.raw == nil {
		return nil
	}
	if key == "use" {
		if text, ok := a.raw.BuildingFacts[key].(string); ok {
			if use := normalizedUse(text); use != "" {
				return use
			}
		}
		return nil
	}
	if key == "propertyArea" {
		if p := a.plan(); p != nil && p.Property != nil && p.Property.Area != nil {
			return *p.Property.Area
		}
		return nil
	}
	if key == "baseElevation" {
		return nil
	}
	if n, ok := a.raw.BuildingFacts[key].(float64); ok && n >= 0 && math.Trunc(n) == n && !math.IsInf(n, 0) {
		return n
	}
	if key == "elevators" && (a.Building.Elevators > 0 || a.raw.Source == "sample") {
		return float64(a.Building.Elevators)
	}
	return nil
}

func (a *App) projectFact(key string) any {
	if key == "use" && a.Project.Use != "" {
		return a.Project.Use
	}
	if ptr := a.Project.number(key); ptr != nil && *ptr != nil {
		return **ptr
	}
	return nil
}

func (a *App) buildingFacts() rules.Element {
	facts := rules.Element{}
	for _, field := range buildingInputs {
		if field.Key == "baseElevation" || field.Key == "propertyArea" {
			continue
		}
		if v := a.projectFact(field.Key); v != nil {
			facts[field.Key] = v
		} else if v := a.fileBuildingFact(field.Key); v != nil {
			facts[field.Key] = v
		}
	}
	return facts
}

func (a *App) effectiveProject() Project {
	project := a.Project
	for key, value := range a.buildingFacts() {
		if key == "use" {
			project.Use, _ = value.(string)
		} else if ptr := project.number(key); ptr != nil {
			if n, ok := value.(float64); ok {
				*ptr = &n
			}
		}
	}
	return project
}

func (a *App) partCorrection(id, key string) any {
	if v, ok := a.partOverrides[id][key]; ok {
		return v
	}
	switch key {
	case "type":
		if v, ok := a.roomType[id]; ok {
			return v
		}
	case "escape":
		if v, ok := a.escape[id]; ok {
			return v
		}
	case "isExternal":
		if v, ok := a.external[id]; ok {
			return v
		}
	}
	return nil
}

func (a *App) effectiveParts(original []rules.Element) []rules.Element {
	if len(a.partOverrides)+len(a.roomType)+len(a.escape)+len(a.external) == 0 {
		return original
	}
	parts := make([]rules.Element, 0, len(original))
	for _, element := range original {
		fields := maps.Clone(element)
		id, _ := element["id"].(string)
		for _, field := range partInputs {
			if v := a.partCorrection(id, field.Key); v != nil {
				fields[field.Key] = v
			}
		}
		parts = append(parts, fields)
	}
	return parts
}

func (a *App) parts(kind string) []rules.Element {
	switch kind {
	case "room":
		return a.Building.Rooms
	case "window":
		return a.Building.Windows
	case "door":
		return a.Building.Doors
	}
	return nil
}

// Derived rule properties edit the underlying facts, not the calculated ratio.
func inputKeys(key string) []string {
	switch key {
	case "bikeParkingPerApartment":
		return []string{"bikeParking", "apartments"}
	case "chargingPointsPerCarParking":
		return []string{"chargingPoints", "carParking"}
	case "openingWidthPlusHeight":
		return []string{"openingWidth", "openingHeight"}
	case "widthPlusHeight":
		return []string{"width", "height"}
	}
	return []string{key}
}

func addKeys(keys map[string]bool, property string) {
	for _, key := range inputKeys(property) {
		keys[key] = true
	}
}

func (a *App) reviewInputs(results []rules.Result) []reviewInput {
	if len(results) == 0 || a.Building == nil {
		return nil
	}
	result := results[0]
	facts, fields := map[string]bool{}, map[string]bool{}
	var parts []rules.Element
	if result.ReviewInput != "" {
		addKeys(facts, result.ReviewInput)
	} else if result.Group == rules.GroupRegulations {
		for _, rule := range a.ruleset.Rules {
			if rule.ID != result.RuleID {
				continue
			}
			for _, cond := range rule.When {
				addKeys(facts, cond.Property)
			}
			checkKeys := fields
			if rule.AppliesTo == "building" {
				checkKeys = facts
			}
			for key := range rule.Where {
				addKeys(checkKeys, key)
			}
			ids := map[string]bool{}
			for _, id := range issueElements(results) {
				ids[id] = true
			}
			if rule.AppliesTo == "building" || len(ids) != 0 {
				if rule.Check != nil {
					addKeys(checkKeys, rule.Check.Property)
					addKeys(checkKeys, rule.Check.Upper)
				}
				for _, cond := range rule.Checks {
					addKeys(checkKeys, cond.Property)
					addKeys(checkKeys, cond.Upper)
				}
			}
			for _, part := range a.parts(rule.AppliesTo) {
				id, _ := part["id"].(string)
				if ids[id] || (len(ids) == 0 && len(rule.Where) != 0) {
					parts = append(parts, part)
				}
			}
			// A count of named room types is derived from the room labels.
			if facts["bathroomCount"] || facts["kitchenCount"] {
				fields["type"] = true
				parts = a.Building.Rooms
			}
			break
		}
	}
	var inputs []reviewInput
	for _, field := range buildingInputs {
		if facts[field.Key] {
			inputs = append(inputs, a.buildingReviewInput(field))
		}
	}
	if len(parts) == 0 {
		return inputs
	}
	rawParts := make(map[string]ingest.RawElement, len(a.raw.Elements))
	for _, raw := range a.raw.Elements {
		rawParts[raw.ID] = raw
	}
	for _, part := range parts {
		id, _ := part["id"].(string)
		name, _ := part["name"].(string)
		target := name + " · " + id
		for _, field := range partInputs {
			if fields[field.Key] {
				inputs = append(inputs, a.newReviewInput(field, id, target, part[field.Key], a.partCorrection(id, field.Key), a.partSource(rawParts[id], field.Key)))
			}
		}
	}
	return inputs
}

func (a *App) buildingReviewInput(field inputField) reviewInput {
	original, edited := a.fileBuildingFact(field.Key), a.projectFact(field.Key)
	input := a.newReviewInput(field, "", "", original, edited, a.buildingFactSource(field.Key))
	if field.Key == "use" && original == nil {
		if label, ok := a.raw.BuildingFacts["use"].(string); ok && strings.TrimSpace(label) != "" {
			input.Original = label
		}
	}
	return input
}

func (a *App) newReviewInput(field inputField, id, target string, original, edit any, source string) reviewInput {
	input := reviewInput{ID: field.Key + ":" + id, Target: target, Label: a.Lang.T(field.Label), Unit: field.Unit,
		Kind: field.Kind, Corrected: edit != nil, Source: source}
	switch field.Kind {
	case "use":
		input.Options = []inputOption{{"house", a.Lang.T("One- or two-family house (en-/tvåbostadshus)")},
			{"apartments", a.Lang.T("Apartment building (flerbostadshus)")},
			{"nonResidential", a.Lang.T("Non-residential (lokalbyggnad)")}}
	case "room":
		for _, kind := range ingest.RoomTypes {
			input.Options = append(input.Options, inputOption{kind, a.Lang.T(kind)})
		}
	case "bool":
		input.Options = []inputOption{{"true", a.Lang.T("Yes")}, {"false", a.Lang.T("No")}}
	}
	input.Original = a.inputDisplay(input, original)
	value := original
	if input.Corrected {
		input.Source = a.Lang.T("User supplied")
		value = edit
	} else if original == nil {
		input.Source = ""
	}
	if value != nil {
		// Form values keep the full precision of the detected or corrected fact.
		switch v := value.(type) {
		case float64:
			input.Value = strconv.FormatFloat(v, 'f', -1, 64)
		case bool:
			input.Value = strconv.FormatBool(v)
		case string:
			input.Value = v
		}
	}
	input.Display = a.inputDisplay(input, value)
	return input
}

func (a *App) inputDisplay(input reviewInput, value any) string {
	if value == nil {
		return a.Lang.T("Not available")
	}
	formatted := num(value)
	for _, option := range input.Options {
		if option.Value == formatted {
			return option.Label
		}
	}
	if input.Unit != "" {
		return a.Lang.Dec(formatted) + " " + input.Unit
	}
	return formatted
}

func (a *App) editReviewInput(token, value string, reset bool) bool {
	for _, input := range a.reviewInputs(a.selectedIssue()) {
		if input.ID != token {
			continue
		}
		var parsed any
		if !reset {
			if len(input.Options) > 0 {
				for _, option := range input.Options {
					if value == option.Value {
						parsed = value
						if input.Kind == "bool" {
							parsed = value == "true"
						}
					}
				}
			} else {
				n, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(value), ",", "."), 64)
				if err == nil && !math.IsNaN(n) && !math.IsInf(n, 0) &&
					(n >= 0 || input.Kind == "elevation") && (input.Kind != "count" || math.Trunc(n) == n) &&
					(token != "propertyArea:" || n > 0) {
					parsed = n
				}
			}
			if parsed == nil {
				return false
			}
		}
		key, id, _ := strings.Cut(token, ":")
		if id == "" {
			if key == "use" {
				a.Project.Use, _ = parsed.(string)
			} else if ptr := a.Project.number(key); ptr != nil {
				*ptr = nil
				if n, ok := parsed.(float64); ok {
					*ptr = &n
				}
			}
		} else {
			switch key {
			case "type":
				delete(a.roomType, id)
			case "escape":
				delete(a.escape, id)
			case "isExternal":
				delete(a.external, id)
			}
			if reset {
				delete(a.partOverrides[id], key)
				if len(a.partOverrides[id]) == 0 {
					delete(a.partOverrides, id)
				}
			} else {
				if a.partOverrides[id] == nil {
					a.partOverrides[id] = rules.Element{}
				}
				a.partOverrides[id][key] = parsed
			}
		}
		return true
	}
	return false
}
