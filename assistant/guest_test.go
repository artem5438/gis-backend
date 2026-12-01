package assistant

import "testing"

func TestGuestHelloStaysShort(t *testing.T) {
	reply := guestReply("Здравствуйте", true)
	if reply == "" || reply == guestSite() {
		t.Fatalf("got %q", reply)
	}
	if guestReply("Привет!", false) == guestReply("Привет!", true) {
		t.Fatal("a visitor and a signed-in guest need different greetings")
	}
}

func TestGuestExplainsTheSite(t *testing.T) {
	reply := guestReply("Что это за сайт?", false)
	if reply != guestSite() {
		t.Fatalf("got %q", reply)
	}
	if guestReply("Какие районы есть в Норильске?", true) != guestSite() {
		t.Fatal("districts are public")
	}
}

func TestGuestPointsToTheApplication(t *testing.T) {
	signed := guestReply("Как получить роль?", true)
	if signed != guestApply(true) {
		t.Fatalf("got %q", signed)
	}
	open := guestReply("Как оставить заявку?", false)
	if open != guestApply(false) {
		t.Fatalf("got %q", open)
	}
}

func TestGuestDoesNotOpenPlots(t *testing.T) {
	reply := guestReply("Покажи участок на Таймырской 10", true)
	if reply != guestClosed(true) {
		t.Fatalf("got %q", reply)
	}
	if guestReply("какой балл у участка", false) != guestClosed(false) {
		t.Fatal("a score question must stay closed")
	}
}
