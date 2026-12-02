package app

import (
	"fmt"
	"path"
	"strings"

	"github.com/martin/archreg/engine/ingest"
	"github.com/martin/archreg/engine/rules"
)

type modelInventory struct {
	Name, Format string
	Facts        []reviewInput
	Groups       []inventoryGroup
}

type inventoryGroup struct {
	Key, Title string
	Items      []inventoryItem
}

type inventoryItem struct {
	Name, Context string
	NoPreview     bool
	Properties    []reviewInput
}

func (a *App) fileSource() string {
	if a.raw.Source == "sample" {
		return a.Lang.T("Sample data")
	}
	return a.Lang.T("From file")
}

func (a *App) buildingFactSource(key string) string {
	if key == "propertyArea" {
		return a.Lang.T("From plan")
	}
	return a.fileSource()
}

func (a *App) partSource(raw ingest.RawElement, key string) string {
	switch key {
	case "type":
		if ingest.RoomType(raw.LongName+" "+raw.Name+" "+raw.ObjectType) == "other" {
			return ""
		}
		return a.Lang.T("Inferred from labels")
	case "escape", "isExternal", "clearWidth", "clearHeight", "openingWidth", "openingHeight":
		return a.fileSource()
	case "area":
		if fileNumber(raw, "NetFloorArea") > 0 {
			return a.fileSource()
		}
	case "ceilingHeight":
		if fileNumber(raw, "FinishCeilingHeight") > 0 {
			return a.fileSource()
		}
	case "width":
		if fileNumber(raw, "OverallWidth") > 0 {
			return a.fileSource()
		}
	case "height":
		if fileNumber(raw, "OverallHeight") > 0 {
			return a.fileSource()
		}
	case "sillHeight":
		if raw.Attrs["SillHeight"] != nil {
			return a.fileSource()
		}
	}
	return a.Lang.T("Estimated from geometry")
}

func fileNumber(raw ingest.RawElement, key string) float64 {
	value, _ := raw.Attrs[key].(float64)
	return value
}

func (a *App) modelInventory() *modelInventory {
	if a.raw == nil || a.Building == nil {
		return nil
	}
	raw := a.raw
	inv := &modelInventory{Name: raw.BuildingName}
	switch raw.Source {
	case "sample":
		inv.Format = a.Lang.T("Sample data")
		inv.Name = ""
	case "ifc":
		inv.Format = "IFC"
	case "3dm":
		inv.Format = "Rhino 3DM"
	}
	if strings.EqualFold(inv.Name, strings.TrimSuffix(raw.FileName, path.Ext(raw.FileName))) {
		inv.Name = ""
	}
	for _, field := range buildingInputs {
		switch field.Key {
		case "propertyArea", "baseElevation":
			continue
		}
		original, edited := a.fileBuildingFact(field.Key), a.projectFact(field.Key)
		if original != nil || edited != nil {
			fact := a.buildingReviewInput(field)
			if fact.Source == inv.Format {
				fact.Source = ""
			}
			inv.Facts = append(inv.Facts, fact)
		} else if field.Key == "use" {
			// A file can name its use without using a classification recognized by the checks.
			if label, ok := raw.BuildingFacts["use"].(string); ok && strings.TrimSpace(label) != "" {
				inv.Facts = append(inv.Facts, reviewInput{Label: a.Lang.T("Building type"), Display: label, Source: a.fileSource()})
			}
		}
	}
	inv.Groups = []inventoryGroup{
		{Key: "storey", Title: a.Lang.T("Storeys")},
		{Key: "space", Title: a.Lang.T("Rooms")},
		{Key: "window", Title: a.Lang.T("Windows")},
		{Key: "door", Title: a.Lang.T("Doors")},
		{Key: "layer", Title: a.Lang.T("Layers")},
		{Key: "other", Title: a.Lang.T("Other components")},
	}
	groups := make(map[string]*inventoryGroup, len(inv.Groups))
	for i := range inv.Groups {
		groups[inv.Groups[i].Key] = &inv.Groups[i]
	}
	partValues := map[string]rules.Element{}
	for _, kind := range []string{"room", "window", "door"} {
		for _, part := range a.parts(kind) {
			id, _ := part["id"].(string)
			partValues[id] = part
		}
	}
	storeys, layerCounts := map[string]string{}, map[string]int{}
	measuredStoreys := 0
	for _, item := range raw.Elements {
		if item.Kind == "storey" {
			storeys[item.ID] = firstNonblank(item.LongName, item.Name, item.ID)
			if _, available := item.Attrs["Elevation"].(float64); available {
				measuredStoreys++
			}
		}
		if item.Layer != "" {
			layerCounts[item.Layer]++
		}
	}
	if measuredStoreys == 0 {
		inv.Facts = append(inv.Facts, reviewInput{
			Label: a.Lang.T("Storeys"), Display: num(a.Building.Storeys), Source: a.Lang.T("Estimated from geometry"),
		})
	}
	for _, layer := range a.Building.Layers {
		groups["layer"].Items = append(groups["layer"].Items, inventoryItem{Name: layer, Context: a.Lang.F("%d objects", layerCounts[layer])})
	}
	for _, item := range raw.Elements {
		kind := item.ClassifiedKind(a.layerKinds)
		if kind == "site" {
			continue
		}
		group := groups[kind]
		if group == nil {
			group = groups["other"]
		}
		if kind == "other" && firstNonblank(item.LongName, item.Name, item.Tag, item.ObjectType, item.IfcType) == "" {
			continue
		}
		component := inventoryItem{
			Name:      firstNonblank(item.LongName, item.Name, item.Tag, item.ObjectType, item.IfcType, item.ID),
			Context:   joinInventoryContext(item.IfcType, storeys[item.Storey], item.Layer),
			NoPreview: item.Len == 0 && kind != "storey",
		}
		if item.Tag != "" && item.Tag != component.Name {
			component.Properties = append(component.Properties, reviewInput{Label: a.Lang.T("Tag"), Display: item.Tag, Source: a.fileSource()})
		}
		if classification := firstNonblank(item.ObjectType, item.Predefined); classification != "" && classification != component.Name && !strings.EqualFold(classification, "NOTDEFINED") {
			component.Properties = append(component.Properties, reviewInput{Label: a.Lang.T("Type"), Display: classification, Source: a.fileSource()})
		}
		if item.Description != "" && item.Description != component.Name {
			component.Properties = append(component.Properties, reviewInput{Label: a.Lang.T("Description"), Display: item.Description, Source: a.fileSource()})
		}
		for _, field := range partInputs {
			original := partValues[item.ID][field.Key]
			edit := a.partCorrection(item.ID, field.Key)
			if original != nil || edit != nil {
				component.Properties = append(component.Properties, a.newReviewInput(field, item.ID, "", original, edit, a.partSource(item, field.Key)))
			}
		}
		if kind == "storey" {
			if elevation, ok := item.Attrs["Elevation"].(float64); ok {
				scale := raw.UnitScale
				if scale == 0 {
					scale = 1
				}
				component.Properties = append(component.Properties, reviewInput{
					Label: a.Lang.T("Level elevation"), Display: a.Lang.Dec(fmt.Sprintf("%.2f", elevation*scale)) + " m", Source: a.fileSource(),
				})
			}
		}
		group.Items = append(group.Items, component)
	}
	return inv
}

func firstNonblank(values ...string) string {
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}
	return ""
}

func joinInventoryContext(values ...string) string {
	var context []string
	for _, value := range values {
		if value != "" {
			context = append(context, value)
		}
	}
	return strings.Join(context, " · ")
}
