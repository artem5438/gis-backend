package parcels

import "testing"

func TestAddressCoversStreetAndPlot(t *testing.T) {
	full := "Российская Федерация, Красноярский край, г.о. город Норильск, г. Норильск, ул. Кирова, з/у 29"
	if !addressCovers("Кирова 29", full) || !addressCovers("кирова 29", full) {
		t.Fatal("short address missed")
	}
	if addressCovers("Кирова 129", full) || addressCovers("Ленина 29", full) {
		t.Fatal("foreign address matched")
	}
	slash := "ул. Федоровского, з/у 1/1"
	if !addressCovers("Федоровского 1", slash) {
		t.Fatal("slash number missed")
	}
}
