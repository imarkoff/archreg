package rules

import (
	"encoding/json"
	"testing"
)

func TestTopicOf(t *testing.T) {
	cases := []struct {
		r    PlanRegulation
		want Topic
	}{
		{PlanRegulation{Type: "användningsbestämmelse", Category: "Centrum", Text: "Centrum"}, TopicUse},
		{PlanRegulation{Label: "B", Text: "Bostäder"}, TopicUse},
		{PlanRegulation{Category: "Höjd på byggnadsverk", Text: "Högsta nockhöjd är 23.4 meter"}, TopicSize},
		{PlanRegulation{Category: "Begränsning av markens utnyttjande", Text: "Marken får inte förses med byggnadsverk."}, TopicPlacement},
		{PlanRegulation{Category: "Utformning", Text: "Tak ska vara av plåt."}, TopicDesign},
		{PlanRegulation{Category: "Rivningsförbud", Text: "Byggnad får inte rivas"}, TopicProtection},
		{PlanRegulation{Category: "Ändrad lovplikt", Text: "Bygglov krävs även för underhåll."}, TopicPermits},
		{PlanRegulation{Category: "Markreservat för allmännyttiga ändamål", Text: "Markreservat för tunnelbana."}, TopicReserve},
		{PlanRegulation{Category: "Något nytt", Text: "?"}, TopicOther},
	}
	for _, c := range cases {
		if got := TopicOf(c.r); got != c.want {
			t.Errorf("TopicOf(%q) = %s, want %s", c.r.Text, got, c.want)
		}
	}
}

func TestTouches(t *testing.T) {
	sq := func(x0, y0, s float64) *Geometry {
		c, _ := json.Marshal([][][2]float64{{{x0, y0}, {x0 + s, y0}, {x0 + s, y0 + s}, {x0, y0 + s}, {x0, y0}}})
		return &Geometry{Type: "Polygon", Coordinates: c}
	}
	fp := [][2]float64{{0, 0}, {10, 0}, {10, 10}, {0, 10}}
	if !Touches(PlanRegulation{Geometry: sq(5, 5, 10)}, fp) {
		t.Error("overlapping area should touch")
	}
	if Touches(PlanRegulation{Geometry: sq(20, 20, 5)}, fp) {
		t.Error("distant area should not touch")
	}
	if !Touches(PlanRegulation{}, fp) {
		t.Error("plan-wide regulation should touch")
	}
	if Touches(PlanRegulation{}, nil) {
		t.Error("no footprint should not touch")
	}
}

func TestRegValueAfterKeyword(t *testing.T) {
	r := PlanRegulation{Text: "Kioskbyggnad får uppföras om maximalt 31 kvadratmeter med nockhöjd om 3,5 meter. Utöver angiven nockhöjd tillåts nockhöjd om 4,5 meter."}
	if v, ok := regValue(r); !ok || v != 3.5 {
		t.Errorf("regValue = %v, %v; want 3.5", v, ok)
	}
	r = PlanRegulation{Text: "Huvudbyggnad ska placeras minst 4 meter från fastighetsgräns."}
	if v, ok := regValue(r); !ok || v != 4 {
		t.Errorf("regValue = %v, %v; want 4", v, ok)
	}
}
