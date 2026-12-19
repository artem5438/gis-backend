package assistant

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"gis-backend/db"
)

var cadastralNumber = regexp.MustCompile(`\d{2}:\d{2}:\d{6,7}:\d+`)

type waterQuestion struct {
	District string
	Number   string
	Kind     string
}

func matchWaterQuestion(question string) (waterQuestion, bool) {
	text := strings.ToLower(strings.ReplaceAll(question, "ё", "е"))
	number := cadastralNumber.FindString(question)
	district, districtOK := oneDistrict(text)
	waterWords := hasAny(text, "вод", "водозабор", "очист", "водовод")
	networkWords := hasAny(text, "износ", "ветх", "сет")
	if !waterWords && (!districtOK || !networkWords) {
		return waterQuestion{}, false
	}
	switch {
	case number != "" && hasAny(text, "ближайш", "рядом"):
		return waterQuestion{Number: number, Kind: "nearest"}, true
	case districtOK && networkWords:
		return waterQuestion{District: district, Kind: "networks"}, true
	case districtOK && hasAny(text, "чист", "очист"):
		return waterQuestion{District: district, Kind: "treatment"}, true
	case districtOK && hasAny(text, "откуда", "источник", "питьев", "водозабор"):
		return waterQuestion{District: district, Kind: "sources"}, true
	case districtOK && hasAny(text, "площадк", "какие", "список"):
		return waterQuestion{District: district, Kind: "sites"}, true
	case districtOK:
		return waterQuestion{District: district, Kind: "summary"}, true
	default:
		return waterQuestion{}, false
	}
}

func waterAnswer(ctx context.Context, query waterQuestion) (string, *ParcelSpot, error) {
	if query.Kind == "nearest" {
		return nearestWaterAnswer(ctx, query.Number)
	}
	var row struct {
		Sources   string
		Treatment string
		Networks  string
		Length    string
		Wear      string
		Citation  string
	}
	err := db.DB.WithContext(ctx).Raw(`
		SELECT sources, treatment, networks, length, wear, citation
		FROM water_districts
		WHERE district = ?
	`, query.District).Scan(&row).Error
	if err != nil {
		return "", nil, err
	}
	if row.Sources == "" {
		return "В базе нет сведений о воде для этого района.", nil, nil
	}
	switch query.Kind {
	case "networks":
		return fmt.Sprintf("В районе %s длина сетей МУП «КОС» — %s.\nДоля ветхих труб — %s.\n%s", query.District, row.Length, row.Wear, row.Citation), nil, nil
	case "treatment":
		return fmt.Sprintf("В районе %s: %s\n%s", query.District, row.Treatment, row.Citation), nil, nil
	case "sources":
		return fmt.Sprintf("В районе %s питьевая вода: %s\n%s", query.District, row.Sources, row.Citation), nil, nil
	case "sites":
		return waterSitesAnswer(ctx, query.District)
	default:
		return fmt.Sprintf("В районе %s питьевая вода: %s\n%s\n%s\nДлина сетей МУП «КОС» — %s.\nДоля ветхих труб — %s.\n%s",
			query.District, row.Sources, row.Treatment, row.Networks, row.Length, row.Wear, row.Citation), nil, nil
	}
}

func waterSitesAnswer(ctx context.Context, district string) (string, *ParcelSpot, error) {
	var rows []struct {
		Number  string
		Title   string
		Address string
	}
	err := db.DB.WithContext(ctx).Raw(`
		SELECT p.cadastral_number AS number, s.title, COALESCE(p.address, '') AS address
		FROM water_sites s
		JOIN parcels p ON p.id = s.parcel_id
		WHERE p.district = ?
		ORDER BY p.cadastral_number
		LIMIT 8
	`, district).Scan(&rows).Error
	if err != nil {
		return "", nil, err
	}
	var total int64
	if err := db.DB.WithContext(ctx).Raw(`
		SELECT COUNT(*)
		FROM water_sites s
		JOIN parcels p ON p.id = s.parcel_id
		WHERE p.district = ?
	`, district).Scan(&total).Error; err != nil {
		return "", nil, err
	}
	if total == 0 {
		return fmt.Sprintf("В районе %s площадок водоснабжения в базе нет.", district), nil, nil
	}
	parts := []string{fmt.Sprintf("В районе %s площадок водоснабжения: %d.", district, total)}
	for _, row := range rows {
		line := row.Title + ", " + row.Number
		address := strings.TrimRight(strings.TrimSpace(row.Address), ".")
		if address != "" {
			line += ", " + address
		}
		parts = append(parts, line+".")
	}
	if total > int64(len(rows)) {
		parts = append(parts, "Показаны первые восемь.")
	}
	return strings.Join(parts, "\n"), nil, nil
}

func nearestWaterAnswer(ctx context.Context, number string) (string, *ParcelSpot, error) {
	var plot struct {
		ID uint
	}
	if err := db.DB.WithContext(ctx).Raw(`SELECT id FROM parcels WHERE cadastral_number = ?`, number).Scan(&plot).Error; err != nil {
		return "", nil, err
	}
	if plot.ID == 0 {
		return "Такого участка в базе нет.", nil, nil
	}
	var near struct {
		Number  string
		Title   string
		Address string
		Meters  float64
		Lat     *float64
		Lng     *float64
	}
	err := db.DB.WithContext(ctx).Raw(`
		SELECT site.cadastral_number AS number,
			water.title,
			COALESCE(site.address, '') AS address,
			ST_DistanceSphere(ST_Centroid(site.boundary), ST_Centroid(plot.boundary)) AS meters,
			ST_Y(ST_PointOnSurface(site.boundary))::float8 AS lat,
			ST_X(ST_PointOnSurface(site.boundary))::float8 AS lng
		FROM parcels AS plot
		JOIN water_sites AS water ON water.parcel_id <> plot.id
		JOIN parcels AS site ON site.id = water.parcel_id
		WHERE plot.id = ?
			AND plot.boundary IS NOT NULL
			AND site.boundary IS NOT NULL
		ORDER BY ST_Centroid(site.boundary) <-> ST_Centroid(plot.boundary)
		LIMIT 1
	`, plot.ID).Scan(&near).Error
	if err != nil {
		return "", nil, err
	}
	if near.Number == "" {
		return "Ближайшая площадка водоснабжения не нашлась.", nil, nil
	}
	text := fmt.Sprintf("Ближайшая площадка водоснабжения к участку %s — %s, %s", number, near.Title, near.Number)
	if strings.TrimSpace(near.Address) != "" {
		text += ", " + near.Address
	}
	text += fmt.Sprintf(". Расстояние по прямой %.0f м. Это не трасса трубы.", near.Meters)
	var spot *ParcelSpot
	if near.Lat != nil && near.Lng != nil {
		spot = &ParcelSpot{Number: near.Number, Lat: *near.Lat, Lng: *near.Lng}
	}
	return text, spot, nil
}
