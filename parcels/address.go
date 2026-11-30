package parcels

import (
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"unicode"

	"gis-backend/auth"
	"gis-backend/db"
	"gis-backend/models"
)

type addressHit struct {
	Number  string  `json:"number"`
	Address string  `json:"address"`
	Lat     float64 `json:"lat"`
	Lng     float64 `json:"lng"`
}

type parcelOutline struct {
	Parcel  parcelCard      `json:"parcel"`
	GeoJSON json.RawMessage `json:"geojson"`
}

var addressSkip = map[string]bool{
	"россия": true, "российская": true, "федерация": true,
	"красноярский": true, "край": true,
	"город": true, "норильск": true,
	"улица": true, "ул": true,
	"зу": true, "участок": true,
	"дом": true,
	"г":   true, "го": true, "о": true, "д": true,
}

func foldAddress(value string) string {
	value = strings.ToLower(strings.ReplaceAll(value, "ё", "е"))
	value = strings.ReplaceAll(value, "з/у", " ")
	value = strings.ReplaceAll(value, "з.у.", " ")
	return value
}

func addressParts(value string) (words []string, numbers []string) {
	chunks := strings.FieldsFunc(foldAddress(value), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '/'
	})
	for _, chunk := range chunks {
		if chunk == "" || addressSkip[chunk] {
			continue
		}
		if numberLike(chunk) {
			numbers = append(numbers, chunk)
			continue
		}
		words = append(words, chunk)
	}
	return words, numbers
}

func numberLike(value string) bool {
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

func wordHit(query string, words []string) bool {
	if len([]rune(query)) < 3 {
		return false
	}
	for _, word := range words {
		if word == query || strings.HasPrefix(word, query) {
			return true
		}
	}
	return false
}

func numberHit(query string, numbers []string) bool {
	for _, number := range numbers {
		if number == query || strings.HasPrefix(number, query+"/") {
			return true
		}
	}
	return false
}

func addressCovers(query, address string) bool {
	words, numbers := addressParts(query)
	if len(words) == 0 && len(numbers) == 0 {
		return false
	}
	haveWords, haveNumbers := addressParts(address)
	for _, word := range words {
		if !wordHit(word, haveWords) {
			return false
		}
	}
	for _, number := range numbers {
		if !numberHit(number, haveNumbers) {
			return false
		}
	}
	return true
}

func likeNeedle(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `%`, `\%`)
	value = strings.ReplaceAll(value, `_`, `\_`)
	return "%" + value + "%"
}

func addressNeedle(words, numbers []string) string {
	best := ""
	for _, word := range words {
		if len([]rune(word)) > len([]rune(best)) {
			best = word
		}
	}
	if best != "" {
		return best
	}
	if len(numbers) > 0 {
		return numbers[0]
	}
	return ""
}

// AddressSearch finds saved plots by a short address, such as "Кирова 29".
func AddressSearch(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.RequireUser(w, r)
	if !ok {
		return
	}
	if user.VerificationStatus != models.StatusVerified {
		writeError(w, http.StatusForbidden, "кадастровая карта доступна после проверки")
		return
	}
	words, numbers := addressParts(r.URL.Query().Get("q"))
	needle := addressNeedle(words, numbers)
	hits := make([]addressHit, 0)
	if needle == "" {
		writeJSON(w, http.StatusOK, hits)
		return
	}
	var rows []addressHit
	err := db.DB.Raw(`
		SELECT cadastral_number AS number, address,
			ST_Y(ST_PointOnSurface(boundary))::float8 AS lat,
			ST_X(ST_PointOnSurface(boundary))::float8 AS lng
		FROM parcels
		WHERE boundary IS NOT NULL AND address <> '' AND address ILIKE ?
		LIMIT 200
	`, likeNeedle(needle)).Scan(&rows).Error
	if err != nil {
		writeError(w, http.StatusInternalServerError, "не удалось найти адрес")
		return
	}
	query := r.URL.Query().Get("q")
	for _, row := range rows {
		if addressCovers(query, row.Address) {
			hits = append(hits, row)
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		return len(hits[i].Address) < len(hits[j].Address)
	})
	if len(hits) > 8 {
		hits = hits[:8]
	}
	writeJSON(w, http.StatusOK, hits)
}

// Outline returns one saved plot and its contour for the map highlight.
func Outline(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.RequireUser(w, r)
	if !ok {
		return
	}
	if user.VerificationStatus != models.StatusVerified {
		writeError(w, http.StatusForbidden, "кадастровая карта доступна после проверки")
		return
	}
	number := strings.TrimSpace(r.URL.Query().Get("number"))
	if number == "" {
		writeError(w, http.StatusBadRequest, "нужен кадастровый номер")
		return
	}
	card, raw, found, err := readOutline(number)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "не удалось открыть участок")
		return
	}
	if !found || raw == "" {
		writeError(w, http.StatusNotFound, "участок не найден")
		return
	}
	attachScore(&card)
	writeJSON(w, http.StatusOK, parcelOutline{Parcel: card, GeoJSON: json.RawMessage(raw)})
}

func readOutline(number string) (parcelCard, string, bool, error) {
	card, _, err := loadReportParcel(0, number)
	if err == errParcelMissing {
		return parcelCard{}, "", false, nil
	}
	if err != nil {
		return parcelCard{}, "", false, err
	}
	var row struct {
		GeoJSON string
	}
	err = db.DB.Raw(`SELECT COALESCE(ST_AsGeoJSON(boundary)::text, '') AS geo_json FROM parcels WHERE id = ?`, card.ID).Scan(&row).Error
	if err != nil {
		return parcelCard{}, "", false, err
	}
	if row.GeoJSON == "" {
		return parcelCard{}, "", false, nil
	}
	return card, row.GeoJSON, true, nil
}
