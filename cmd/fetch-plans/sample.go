package main

import (
	"encoding/json"
	"math"

	"github.com/ctessum/polyclip-go"
	"github.com/martin/archreg/engine/geo"
	"github.com/martin/archreg/engine/plans"
	"github.com/martin/archreg/engine/rules"
)

// samplePlans returns fictional plans on real Stockholm city blocks for trying
// the app before real data is fetched. IDs start with "EXEMPEL" and names say
// so. Together they cover every kind of plan regulation the engine checks.
func samplePlans() []rules.Plan {
	f := func(v float64) *float64 { return &v }

	// poly builds a closed WGS84 polygon from [lon, lat] vertices.
	poly := func(pts ...[2]float64) *rules.Geometry {
		ring := append(append([][2]float64{}, pts...), pts[0])
		return plans.FromWGS84Polygon([][][2]float64{ring})
	}

	// swerefRing decodes a SWEREF 99 TM Polygon into polyclip contour points.
	swerefRing := func(g *rules.Geometry) polyclip.Contour {
		var coords [][][2]float64
		_ = json.Unmarshal(g.Coordinates, &coords)
		if len(coords) == 0 {
			return nil
		}
		var c polyclip.Contour
		for _, p := range coords[0] {
			c = append(c, polyclip.Point{X: p[0], Y: p[1]})
		}
		return c
	}

	toGeom := func(p polyclip.Polygon) *rules.Geometry {
		if len(p) == 0 || len(p[0]) < 3 {
			return nil
		}
		var ring [][2]float64
		for _, pt := range p[0] {
			lo, la := geo.ToWGS84(pt.X, pt.Y)
			ring = append(ring, [2]float64{lo, la})
		}
		ring = append(ring, ring[0])
		return plans.FromWGS84Polygon([][][2]float64{ring})
	}

	// edgeStrip creates an inward setback strip of depthM along edge idx of a
	// CCW boundary polygon, clipped cleanly to stay inside the boundary.
	edgeStrip := func(boundary *rules.Geometry, idx int, depthM float64) *rules.Geometry {
		bc := swerefRing(boundary)
		if len(bc) < 4 {
			return nil
		}
		n := len(bc) - 1
		a, b := bc[idx%n], bc[(idx+1)%n]
		dx, dy := b.X-a.X, b.Y-a.Y
		L := math.Hypot(dx, dy)
		if L < 1 {
			return nil
		}
		// Inward normal for CCW contour; extend ends so adjacent angled edges clip cleanly.
		nx, ny := -dy/L, dx/L
		ux, uy := dx/L, dy/L
		ext := 40.0
		strip := polyclip.Polygon{{
			{X: a.X - ux*ext - nx*2, Y: a.Y - uy*ext - ny*2},
			{X: b.X + ux*ext - nx*2, Y: b.Y + uy*ext - ny*2},
			{X: b.X + ux*ext + nx*depthM, Y: b.Y + uy*ext + ny*depthM},
			{X: a.X - ux*ext + nx*depthM, Y: a.Y - uy*ext + ny*depthM},
		}}
		return toGeom(polyclip.Polygon{bc[:n]}.Construct(polyclip.INTERSECTION, strip))
	}

	// innerZone creates a rotated w × h zone offset (dx, dy) from the boundary
	// centroid and clipped inside the boundary.
	innerZone := func(boundary *rules.Geometry, rot, dx, dy, w, h float64) *rules.Geometry {
		bc := swerefRing(boundary)
		if len(bc) < 4 {
			return nil
		}
		n := len(bc) - 1
		var cx, cy float64
		for i := 0; i < n; i++ {
			cx += bc[i].X
			cy += bc[i].Y
		}
		cx /= float64(n)
		cy /= float64(n)
		s, c := math.Sincos(rot * math.Pi / 180)
		var rect polyclip.Contour
		for _, p := range [][2]float64{{dx, dy}, {dx + w, dy}, {dx + w, dy + h}, {dx, dy + h}} {
			rect = append(rect, polyclip.Point{X: cx + p[0]*c - p[1]*s, Y: cy + p[0]*s + p[1]*c})
		}
		return toGeom(polyclip.Polygon{bc[:n]}.Construct(polyclip.INTERSECTION, polyclip.Polygon{rect}))
	}

	use := func(id, label, text string) rules.PlanRegulation {
		return rules.PlanRegulation{ID: id, Label: label, Category: "Användning av kvartersmark", Text: text, UseForm: "Kvartersmark"}
	}
	limit := func(id, label, sub, text string) rules.PlanRegulation {
		return rules.PlanRegulation{ID: id, Label: label, Category: "Utformning", Subcategory: sub, Text: text}
	}
	area := func(id, label, text string, g *rules.Geometry) rules.PlanRegulation {
		return rules.PlanRegulation{ID: id, Label: label, Category: "Utformning", Subcategory: "Begränsning av markens utnyttjande", Text: text, Geometry: g}
	}
	const noBuild, outbuildingsOnly = "Marken får inte förses med byggnad.", "Marken får endast förses med komplementbyggnad."

	// Plan 1: Valhallavägen block (8-sided block polygon south of Valhallavägen).
	b1 := poly(
		[2]float64{18.081296, 59.341203},
		[2]float64{18.081966, 59.341436},
		[2]float64{18.082512, 59.341809},
		[2]float64{18.082739, 59.342094},
		[2]float64{18.082735, 59.342425},
		[2]float64{18.081504, 59.342732},
		[2]float64{18.081265, 59.342694},
		[2]float64{18.080915, 59.341281},
	)
	p1 := rules.Plan{
		ID: "EXEMPEL-2023/01", Name: "Exempelplan Valhallavägen (fiktiv)", Status: "laga kraft", LegallyBinding: "2023-06-15",
		Boundary: b1,
		Regulations: []rules.PlanRegulation{
			{ID: "ex1-b1", Label: "B", Category: "Användning av kvartersmark", Text: "Bostäder", UseForm: "Kvartersmark"},
			{ID: "ex1-pm", Label: "prickmark", Category: "Utformning", Subcategory: "Begränsning av markens utnyttjande",
				Text: noBuild, Geometry: edgeStrip(b1, 4, 10)},
			{ID: "ex1-km", Label: "korsmark", Category: "Utformning", Subcategory: "Begränsning av markens utnyttjande",
				Text: outbuildingsOnly, Geometry: innerZone(b1, -20, -30, -52, 26, 20)},
			{ID: "ex1-e1", Label: "e1", Category: "Utformning", Subcategory: "Utnyttjandegrad",
				Text: "Största byggnadsarea är 1200 m².", Value: f(1200), ValueType: "max", Unit: "m2"},
			{ID: "ex1-h1", Label: "h1", Category: "Utformning", Subcategory: "Höjd på byggnadsverk",
				Text: "Högsta nockhöjd är 16 meter.", Value: f(16), ValueType: "max", Unit: "meter"},
			{ID: "ex1-v1", Label: "v1", Category: "Utformning", Subcategory: "Höjd på byggnadsverk",
				Text: "Högsta antal våningar är 4.", Value: f(4), ValueType: "max"},
			{ID: "ex1-f1", Label: "f1", Category: "Utformning", Subcategory: "Utformning",
				Text: "Fasader ska utföras i tegel och anpassas till omgivande bebyggelse."},
		},
	}

	// Plan 2: Östermalm block (Kommendörsgatan / Linnégatan / Nybrogatan / Sibyllegatan).
	b2 := poly(
		[2]float64{18.079698, 59.337441},
		[2]float64{18.080695, 59.337234},
		[2]float64{18.081504, 59.338195},
		[2]float64{18.080449, 59.338409},
	)
	p2 := rules.Plan{
		ID: "EXEMPEL-1985/07", Name: "Exempelplan Östermalm (fiktiv, äldre plan)", Status: "laga kraft", LegallyBinding: "1985-03-01",
		Boundary: b2,
		Regulations: []rules.PlanRegulation{
			{ID: "ex2-b", Label: "BK", Text: "Bostäder och kontor"},
			{ID: "ex2-bh", Label: "", Text: "Högsta byggnadshöjd är 18,5 meter.", Value: f(18.5), Unit: "meter"},
			{ID: "ex2-e", Label: "e", Text: "Största byggnadsarea är 40 % av fastighetsarean.", Value: f(40), Unit: "%"},
			{ID: "ex2-pm", Label: "prickmark", Text: noBuild, Geometry: edgeStrip(b2, 2, 10)},
		},
	}

	// Plan 3: Gärdet block (5-sided block clear of Tessinparken and Rindögatan).
	p3 := rules.Plan{
		ID: "EXEMPEL-1962/12", Name: "Exempelplan Gärdet (fiktiv, endast PDF)", Status: "laga kraft", LegallyBinding: "1962-11-30",
		PDFOnly: true, URL: "https://www.boverket.se/sv/PBL-kunskapsbanken/planering/detaljplan/",
		Boundary: poly(
			[2]float64{18.093977, 59.346608},
			[2]float64{18.093725, 59.346635},
			[2]float64{18.093765, 59.345688},
			[2]float64{18.093989, 59.345697},
			[2]float64{18.095062, 59.345952},
		),
	}

	// Plan 4: Hornsgatan, Södermalm block (between Hornsgatan and Krukmakargatan).
	b4 := poly(
		[2]float64{18.060052, 59.317914},
		[2]float64{18.059825, 59.318382},
		[2]float64{18.057386, 59.318097},
		[2]float64{18.057620, 59.317610},
	)
	p4 := rules.Plan{
		ID: "EXEMPEL-2019/14", Name: "Exempelplan Hornsgatan, Södermalm (fiktiv)", Status: "laga kraft", LegallyBinding: "2019-09-12",
		Boundary: b4,
		Regulations: []rules.PlanRegulation{
			use("ex4-b", "B", "Bostäder"),
			use("ex4-c", "C", "Centrum"),
			area("ex4-pm", "prickmark", noBuild, edgeStrip(b4, 3, 7)),
			area("ex4-km", "korsmark", outbuildingsOnly, innerZone(b4, -10, -25, -8, 50, 18)),
			limit("ex4-h", "h1", "Höjd på byggnadsverk", "Högsta nockhöjd är 24 meter."),
			limit("ex4-v", "v1", "Höjd på byggnadsverk", "Högsta antal våningar är 7."),
			limit("ex4-e", "e1", "Utnyttjandegrad", "Största byggnadsarea är 4000 m²."),
			limit("ex4-f", "f1", "Utformning", "Bottenvåning mot gata ska ha en våningshöjd om minst 4 meter och användas för centrumändamål."),
		},
	}

	// Plan 5: Fridhemsplan, Kungsholmen block (Västermalmsgallerian block), height in RH 2000.
	b5 := poly(
		[2]float64{18.031601, 59.333403},
		[2]float64{18.032201, 59.334395},
		[2]float64{18.031029, 59.334563},
		[2]float64{18.030108, 59.333608},
	)
	p5 := rules.Plan{
		ID: "EXEMPEL-2016/03", Name: "Exempelplan Fridhemsplan, Kungsholmen (fiktiv)", Status: "laga kraft", LegallyBinding: "2016-04-21",
		Boundary: b5,
		Regulations: []rules.PlanRegulation{
			use("ex5-b", "B", "Bostäder"),
			use("ex5-c", "C", "Centrum"),
			area("ex5-pm", "prickmark", noBuild, edgeStrip(b5, 1, 8)),
			limit("ex5-t", "", "Höjd på byggnadsverk", "Högsta totalhöjd är +52,0 meter över nollplanet."),
			limit("ex5-ba", "e1", "Utnyttjandegrad", "Största bruttoarea är 12000 m²."),
		},
	}

	// Plan 6: Hammarby sjöstad triangular city block along Lugnets Allé.
	b6 := poly(
		[2]float64{18.102854, 59.301879},
		[2]float64{18.102193, 59.301385},
		[2]float64{18.104522, 59.301331},
	)
	p6 := rules.Plan{
		ID: "EXEMPEL-2021/08", Name: "Exempelplan Hammarby sjöstad (fiktiv)", Status: "laga kraft", LegallyBinding: "2021-11-04",
		Boundary: b6,
		Regulations: []rules.PlanRegulation{
			use("ex6-b", "B", "Bostäder"),
			area("ex6-pm", "prickmark", noBuild+" Kajpromenad.", edgeStrip(b6, 1, 8)),
			area("ex6-km", "korsmark", outbuildingsOnly, innerZone(b6, 0, -15, -5, 30, 14)),
			limit("ex6-h", "h1", "Höjd på byggnadsverk", "Högsta nockhöjd är 28 meter."),
			limit("ex6-v", "v1", "Höjd på byggnadsverk", "Högsta antal våningar är 8."),
			limit("ex6-ba", "e1", "Utnyttjandegrad", "Största bruttoarea är 9000 m²."),
		},
	}

	// Plan 7: Odenplan, Vasastan block (Västmannagatan / Odengatan / Upplandsgatan / Observatoriegatan).
	b7 := poly(
		[2]float64{18.050440, 59.340543},
		[2]float64{18.048760, 59.342221},
		[2]float64{18.047639, 59.341939},
		[2]float64{18.049295, 59.340251},
	)
	p7 := rules.Plan{
		ID: "EXEMPEL-1978/22", Name: "Exempelplan Odenplan, Vasastan (fiktiv, äldre plan)", Status: "laga kraft", LegallyBinding: "1978-05-30",
		Boundary: b7,
		Regulations: []rules.PlanRegulation{
			{ID: "ex7-bc", Label: "BC", Text: "Bostäder och centrum"},
			{ID: "ex7-bh", Text: "Högsta byggnadshöjd är 22,0 meter."},
			{ID: "ex7-e", Label: "e", Text: "Största byggnadsarea är 60 % av fastighetsarean."},
			{ID: "ex7-pm", Label: "prickmark", Text: noBuild, Geometry: edgeStrip(b7, 0, 9)},
		},
	}

	// Plan 8: Liljeholmen 7-sided block at Liljeholmstorget.
	b8 := poly(
		[2]float64{18.022691, 59.310304},
		[2]float64{18.024469, 59.309435},
		[2]float64{18.025166, 59.309936},
		[2]float64{18.025013, 59.310253},
		[2]float64{18.024412, 59.310619},
		[2]float64{18.023304, 59.310656},
		[2]float64{18.022568, 59.310395},
	)
	p8 := rules.Plan{
		ID: "EXEMPEL-2014/05", Name: "Exempelplan Liljeholmen (fiktiv)", Status: "laga kraft", LegallyBinding: "2014-02-13",
		Boundary: b8,
		Regulations: []rules.PlanRegulation{
			use("ex8-k", "K", "Kontor"),
			area("ex8-pm", "prickmark", noBuild, edgeStrip(b8, 0, 9)),
			limit("ex8-t", "", "Höjd på byggnadsverk", "Högsta totalhöjd är 40 meter."),
			limit("ex8-a", "", "Placering", "Byggnad ska placeras minst 4 meter från fastighetsgräns."),
		},
	}

	// Plan 9: Bromma villa block (Lillsjöbacken / Barrstigen / Sunnanstigen).
	b9 := poly(
		[2]float64{17.959256, 59.336276},
		[2]float64{17.959809, 59.336657},
		[2]float64{17.956006, 59.337413},
		[2]float64{17.955716, 59.336945},
	)
	p9 := rules.Plan{
		ID: "EXEMPEL-1999/31", Name: "Exempelplan Ulvsunda villaområde, Bromma (fiktiv)", Status: "laga kraft", LegallyBinding: "1999-06-17",
		Boundary: b9,
		Regulations: []rules.PlanRegulation{
			{ID: "ex9-b", Label: "BF", Text: "Bostäder, friliggande hus"},
			{ID: "ex9-e", Label: "e1", Text: "Största byggnadsarea är 160 m² per fastighet."},
			{ID: "ex9-bh", Text: "Högsta byggnadshöjd är 4,5 meter."},
			{ID: "ex9-a", Text: "Huvudbyggnad ska placeras minst 4,5 meter från fastighetsgräns."},
			{ID: "ex9-pm", Label: "prickmark", Text: noBuild, Geometry: edgeStrip(b9, 1, 7)},
		},
	}

	// Plan 10: Gamla stan single historic block (between Stora Nygatan and Lilla Nygatan).
	p10 := rules.Plan{
		ID: "EXEMPEL-1948/02", Name: "Exempelplan Gamla stan (fiktiv, endast PDF)", Status: "laga kraft", LegallyBinding: "1948-10-08",
		PDFOnly: true, URL: "https://www.boverket.se/sv/PBL-kunskapsbanken/planering/detaljplan/",
		Boundary: poly(
			[2]float64{18.068043, 59.324236},
			[2]float64{18.068315, 59.324068},
			[2]float64{18.068911, 59.324342},
			[2]float64{18.068674, 59.324496},
		),
	}

	return []rules.Plan{p1, p2, p3, p4, p5, p6, p7, p8, p9, p10}
}
