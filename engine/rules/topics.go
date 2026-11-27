package rules

import (
	"strings"

	"github.com/ctessum/polyclip-go"
	"github.com/martin/archreg/engine/i18n"
)

// Topic groups plan regulations for display, roughly following the chapters
// of Boverket's planbestämmelsekatalog.
type Topic string

const (
	TopicUse        Topic = "use"
	TopicPlacement  Topic = "placement"
	TopicSize       Topic = "size"
	TopicDesign     Topic = "design"
	TopicProtection Topic = "protection"
	TopicPermits    Topic = "permits"
	TopicReserve    Topic = "reserve"
	TopicOther      Topic = "other"
)

// Topics in display order: what matters most when designing a building first.
var Topics = []Topic{TopicUse, TopicPlacement, TopicSize, TopicDesign, TopicProtection, TopicPermits, TopicReserve, TopicOther}

var topicByCategory = map[string]Topic{
	"begränsning av markens utnyttjande": TopicPlacement,
	"placering":                          TopicPlacement,

	"höjd på byggnadsverk": TopicSize,
	"utnyttjandegrad":      TopicSize,
	"omfattning":           TopicSize,

	"utformning":                        TopicDesign,
	"utförande":                         TopicDesign,
	"utformning av allmän plats":        TopicDesign,
	"markens anordnande och vegetation": TopicDesign,
	"markens anordnande":                TopicDesign,

	"varsamhet":             TopicProtection,
	"skydd av kulturvärden": TopicProtection,
	"kulturvärden":          TopicProtection,
	"rivningsförbud":        TopicProtection,
	"skydd mot störningar":  TopicProtection,
	"störningsskydd":        TopicProtection,

	"ändrad lovplikt":                  TopicPermits,
	"villkor för lov":                  TopicPermits,
	"villkor för startbesked":          TopicPermits,
	"genomförandetid":                  TopicPermits,
	"huvudmannaskap":                   TopicPermits,
	"fastighetsindelningsbestämmelser": TopicPermits,
	"upphävande av strandskydd":        TopicPermits,
	"strandskydd":                      TopicPermits,
}

// TopicOf sorts a regulation into a Topic.
func TopicOf(r PlanRegulation) Topic {
	switch strings.ToLower(r.Type) {
	case "användningsbestämmelse":
		return TopicUse
	case "administrativ bestämmelse":
		return TopicPermits
	}
	switch classify(r) {
	case kindPrickmark, kindKorsmark, kindBoundaryDist:
		return TopicPlacement
	case kindRidgeHeight, kindTotalHeight, kindBuildingHeight, kindBuildingArea, kindFloorArea, kindStoreys:
		return TopicSize
	}
	c := strings.ToLower(strings.TrimSpace(r.Category))
	if t, ok := topicByCategory[c]; ok {
		return t
	}
	if strings.HasPrefix(c, "markreservat") {
		return TopicReserve
	}
	if isUse(r) {
		return TopicUse
	}
	return TopicOther
}

// Label is the heading shown for a topic.
func (t Topic) Label(l i18n.Lang) string {
	switch t {
	case TopicUse:
		return l.T("Land use")
	case TopicPlacement:
		return l.T("Where you can build")
	case TopicSize:
		return l.T("Height and size")
	case TopicDesign:
		return l.T("Design and materials")
	case TopicProtection:
		return l.T("Heritage and protection")
	case TopicPermits:
		return l.T("Permits and administration")
	case TopicReserve:
		return l.T("Reserved land and utilities")
	}
	return l.T("Other")
}

// Touches reports whether a regulation's area overlaps a footprint (SWEREF 99
// TM). Regulations without their own area apply to the whole plan.
func Touches(r PlanRegulation, footprint [][2]float64) bool {
	if len(footprint) < 3 {
		return false
	}
	if r.Geometry == nil {
		return true
	}
	rp, err := r.Geometry.polygons()
	if err != nil {
		return false
	}
	return intersectionArea(polyclip.Polygon{toContour(footprint)}, rp) > 0.01
}
