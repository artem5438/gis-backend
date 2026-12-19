package assistant

import (
	"fmt"
	"strings"
	"unicode"

	"gis-backend/parcels"
)

// Words that can stand next to a house number and are not a street name.
var addressFiller = map[string]bool{
	"мне": true, "пожалуйста": true, "где": true, "есть": true, "ли": true,
	"про": true, "что": true, "как": true, "это": true, "для": true, "или": true,
	"при": true, "над": true, "под": true, "все": true, "всех": true,
	"этот": true, "эта": true, "эти": true, "этом": true, "этой": true, "эту": true,
	"какой": true, "какая": true, "какие": true, "какое": true, "какого": true, "какую": true, "каком": true, "каких": true,
	"участок": true, "участка": true, "участку": true, "участки": true, "участком": true, "участке": true,
	"земельный": true, "земельного": true, "земельному": true, "земельным": true, "земельная": true, "земельные": true,
	"земля": true, "земли": true, "землю": true,
	"адрес": true, "адреса": true, "адресу": true, "адресом": true, "адресе": true,
	"карта": true, "карты": true, "карте": true, "карту": true,
	"номер": true, "номера": true, "номеру": true, "номером": true, "номере": true,
	"дом": true, "дома": true, "дому": true, "домом": true, "доме": true,
	"улица": true, "улицы": true, "улице": true, "улицу": true, "улицей": true,
	"город": true, "города": true, "городе": true, "городу": true,
	"норильск": true, "норильска": true, "норильске": true,
	"россия": true, "российская": true, "федерация": true, "федерации": true,
	"красноярский": true, "красноярского": true, "красноярском": true,
	"край": true, "края": true, "крае": true,
	"самый": true, "самая": true, "самого": true, "самые": true, "самым": true,
	"большой": true, "большого": true, "большим": true, "большая": true, "большие": true,
	"маленький": true, "маленького": true, "маленькая": true, "маленькие": true,
	"дорогой": true, "дорогого": true, "дорогая": true,
	"дешевый": true, "дешевого": true, "дешевая": true,
	"район": true, "района": true, "районе": true, "району": true,
	"талнах": true, "талнаха": true, "талнахе": true,
	"кайеркан": true, "кайеркана": true, "кайеркане": true,
	"оганер": true, "оганера": true, "оганере": true,
	"центральный": true, "центрального": true, "центральном": true,
	"зу": true, "з/у": true,
}

var addressVerbPrefix = []string{"покаж", "найд", "откр", "вывед", "расскаж", "подскаж", "посмотр"}

func matchAddressQuestion(question string) (string, bool) {
	text := strings.ToLower(strings.ReplaceAll(question, "ё", "е"))
	if blocksAddress(text) {
		return "", false
	}
	raw := strings.FieldsFunc(text, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '/'
	})
	tokens := make([]addressToken, 0, len(raw))
	for _, chunk := range raw {
		if chunk == "" {
			continue
		}
		if addressNumber(chunk) {
			tokens = append(tokens, addressToken{text: chunk, number: true})
			continue
		}
		if dropAddressToken(chunk) {
			continue
		}
		tokens = append(tokens, addressToken{text: chunk})
	}
	for index, token := range tokens {
		if !token.number {
			continue
		}
		street := streetBeside(tokens, index)
		if len(street) == 0 {
			continue
		}
		return strings.Join(append(street, token.text), " "), true
	}
	return "", false
}

type addressToken struct {
	text   string
	number bool
}

func blocksAddress(text string) bool {
	for _, stem := range []string{"балл", "документ", "формул", "медиан", "отчет"} {
		if strings.Contains(text, stem) {
			return true
		}
	}
	return false
}

func dropAddressToken(token string) bool {
	if addressFiller[token] || len([]rune(token)) < 3 {
		return true
	}
	for _, prefix := range addressVerbPrefix {
		if strings.HasPrefix(token, prefix) {
			return true
		}
	}
	return false
}

func addressNumber(value string) bool {
	digits := false
	for _, r := range value {
		if r == '/' {
			continue
		}
		if !unicode.IsDigit(r) {
			return false
		}
		digits = true
	}
	return digits
}

func streetKind(word string) bool {
	switch word {
	case "проспект", "проспекта", "проспекте",
		"переулок", "переулка", "переулке",
		"шоссе", "бульвар", "бульвара", "бульваре",
		"набережная", "набережной",
		"проезд", "проезда", "проезде",
		"тупик", "тупика",
		"площадь", "площади",
		"микрорайон", "микрорайона":
		return true
	default:
		return false
	}
}

// streetBeside takes the word next to the house number.
// A street kind pulls the name in front of it: «ленинский проспект 14».
func streetBeside(tokens []addressToken, numberAt int) []string {
	if words := streetBefore(tokens, numberAt); len(words) > 0 {
		return words
	}
	return streetAfter(tokens, numberAt)
}

func streetBefore(tokens []addressToken, numberAt int) []string {
	index := numberAt - 1
	for index >= 0 && tokens[index].number {
		index--
	}
	if index < 0 {
		return nil
	}
	word := tokens[index].text
	if !streetKind(word) {
		return []string{word}
	}
	if index-1 >= 0 && !tokens[index-1].number {
		return []string{tokens[index-1].text, word}
	}
	return nil
}

func streetAfter(tokens []addressToken, numberAt int) []string {
	index := numberAt + 1
	for index < len(tokens) && tokens[index].number {
		index++
	}
	if index >= len(tokens) {
		return nil
	}
	word := tokens[index].text
	if !streetKind(word) {
		return []string{word}
	}
	if index+1 < len(tokens) && !tokens[index+1].number {
		return []string{word, tokens[index+1].text}
	}
	return nil
}

func addressAnswer(plots []parcels.AddressPlot) (string, *ParcelSpot) {
	if len(plots) == 0 {
		return "Такого адреса среди сохранённых участков нет.", nil
	}
	first := plots[0]
	address := strings.TrimSpace(first.Address)
	lead := fmt.Sprintf("Участок %s. Адрес: %s.", first.Number, address)
	if len(plots) > 1 {
		lead = fmt.Sprintf("По этому адресу нашлось %d %s. На карте будет %s, %s.", len(plots), plotNoun(len(plots)), first.Number, address)
	}
	parts := []string{lead}
	parts = append(parts, parcelFacts(first.Hectares, first.LandCategory, first.PermittedUse, first.CadastralCost)...)
	if len(plots) > 1 {
		extra := make([]string, 0, len(plots)-1)
		for _, plot := range plots[1:] {
			extra = append(extra, plot.Number+" ("+strings.TrimSpace(plot.Address)+")")
		}
		parts = append(parts, "Ещё: "+strings.Join(extra, "; ")+".")
	}
	return strings.Join(parts, "\n"), plotSpot(first)
}

func plotSpot(plot parcels.AddressPlot) *ParcelSpot {
	if plot.Number == "" || plot.Lat == 0 || plot.Lng == 0 {
		return nil
	}
	return &ParcelSpot{Number: plot.Number, Lat: plot.Lat, Lng: plot.Lng}
}

func plotNoun(n int) string {
	if n%100 >= 11 && n%100 <= 14 {
		return "участков"
	}
	switch n % 10 {
	case 1:
		return "участок"
	case 2, 3, 4:
		return "участка"
	default:
		return "участков"
	}
}
