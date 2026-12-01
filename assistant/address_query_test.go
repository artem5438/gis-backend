package assistant

import (
	"strings"
	"testing"

	"gis-backend/parcels"
)

func TestMatchPlainStreetAddress(t *testing.T) {
	query, ok := matchAddressQuestion("Кирова 29")
	if !ok || query != "кирова 29" {
		t.Fatalf("got %q %v", query, ok)
	}
	query, ok = matchAddressQuestion("кирова 29")
	if !ok || query != "кирова 29" {
		t.Fatalf("got %q %v", query, ok)
	}
}

func TestMatchAddressInsideASentence(t *testing.T) {
	query, ok := matchAddressQuestion("покажи участок на Кирова 29")
	if !ok || query != "кирова 29" {
		t.Fatalf("got %q %v", query, ok)
	}
	query, ok = matchAddressQuestion("найди мне земельный участок по адресу ул. Кирова, дом 29")
	if !ok || query != "кирова 29" {
		t.Fatalf("got %q %v", query, ok)
	}
}

func TestMatchProspectAndSlashNumber(t *testing.T) {
	query, ok := matchAddressQuestion("Ленинский проспект, 14")
	if !ok || query != "ленинский проспект 14" {
		t.Fatalf("got %q %v", query, ok)
	}
	query, ok = matchAddressQuestion("Фёдоровского 1/1")
	if !ok || query != "федоровского 1/1" {
		t.Fatalf("got %q %v", query, ok)
	}
}

func TestMatchTalnakhStreetIsNotTheDistrict(t *testing.T) {
	query, ok := matchAddressQuestion("Талнахская 78")
	if !ok || query != "талнахская 78" {
		t.Fatalf("got %q %v", query, ok)
	}
}

func TestScoreQuestionIsNotAnAddress(t *testing.T) {
	if _, ok := matchAddressQuestion("какой балл у участка в Талнахе"); ok {
		t.Fatal("a score question should stay with the documents")
	}
	if _, ok := matchAddressQuestion("какой балл у Кирова 29"); ok {
		t.Fatal("a score question should stay with the documents")
	}
}

func TestExtremeQuestionIsNotAnAddress(t *testing.T) {
	if _, ok := matchAddressQuestion("самый маленький участок в Талнахе"); ok {
		t.Fatal("a district extreme should stay on the compare branch")
	}
}

func TestStreetWithoutNumberIsNotAnAddress(t *testing.T) {
	if _, ok := matchAddressQuestion("Кирова"); ok {
		t.Fatal("a street without a house number is not a plot lookup")
	}
}

func TestCadastralNumberIsNotAnAddress(t *testing.T) {
	if _, ok := matchAddressQuestion("24:55:010101:123"); ok {
		t.Fatal("a cadastral number is not a street address")
	}
}

func TestAddressAnswerNamesThePlot(t *testing.T) {
	area := 0.08
	cost := 1250000.0
	text, spot := addressAnswer([]parcels.AddressPlot{{
		Number:        "24:55:010101:1",
		Address:       "ул. Кирова, з/у 29",
		Lat:           69.34,
		Lng:           88.21,
		Hectares:      &area,
		CadastralCost: &cost,
		LandCategory:  "Земли населенных пунктов",
	}})
	if spot == nil || spot.Number != "24:55:010101:1" || spot.Lat != 69.34 {
		t.Fatalf("spot %+v", spot)
	}
	for _, part := range []string{"24:55:010101:1", "ул. Кирова, з/у 29", "0,08 га", "1 250 000 ₽", "Земли населенных пунктов"} {
		if !strings.Contains(text, part) {
			t.Fatalf("missing %q in %s", part, text)
		}
	}
}

func TestAddressAnswerListsTheRest(t *testing.T) {
	text, spot := addressAnswer([]parcels.AddressPlot{
		{Number: "24:55:1:1", Address: "ул. Кирова, з/у 29", Lat: 69.3, Lng: 88.2},
		{Number: "24:55:1:2", Address: "ул. Кирова, з/у 29а"},
	})
	if spot == nil || spot.Number != "24:55:1:1" {
		t.Fatalf("spot %+v", spot)
	}
	if !strings.Contains(text, "2 участка") || !strings.Contains(text, "24:55:1:2") {
		t.Fatalf("got %s", text)
	}
}

func TestAddressAnswerWhenNothingSaved(t *testing.T) {
	text, spot := addressAnswer(nil)
	if spot != nil || text != "Такого адреса среди сохранённых участков нет." {
		t.Fatalf("got %q %+v", text, spot)
	}
}
