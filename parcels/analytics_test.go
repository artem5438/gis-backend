package parcels

import "testing"

func TestSummarizeKeepsEveryDistrictAndCategory(t *testing.T) {
	cells := summarize([]catalogArea{
		{District: "Талнах", LandCategory: "Земли населённых пунктов", Hectares: 1, Cost: 10},
		{District: "Талнах", LandCategory: "Земли населенных пунктов", Hectares: 0.5, Cost: 5},
		{District: "Кайеркан", LandCategory: "", Hectares: 2},
		{District: "Чужой", LandCategory: "Земли запаса", Hectares: 9, Cost: 100},
	})
	if len(cells) != 4*8 {
		t.Fatalf("cells %d", len(cells))
	}
	var talnakhTown, kayerkanUnset, foreign int
	var talnakhArea, talnakhCost float64
	var talnakhKnown int
	for _, cell := range cells {
		if cell.District == "Чужой" {
			foreign += cell.Count
		}
		if cell.District == "Талнах" && cell.Category == "Земли населенных пунктов" {
			talnakhTown = cell.Count
			talnakhArea = cell.AreaHa
			talnakhKnown = cell.AreaN
			talnakhCost = cell.CostSum
		}
		if cell.District == "Кайеркан" && cell.Category == "Категория не установлена" {
			kayerkanUnset = cell.Count
		}
		if cell.District == "Оганер" && cell.Count != 0 {
			t.Fatalf("oganer %#v", cell)
		}
	}
	if talnakhTown != 2 || talnakhArea != 1.5 || talnakhKnown != 2 || talnakhCost != 15 || kayerkanUnset != 1 || foreign != 0 {
		t.Fatalf("talnakh %d area %v known %d cost %v unset %d foreign %d", talnakhTown, talnakhArea, talnakhKnown, talnakhCost, kayerkanUnset, foreign)
	}
}
