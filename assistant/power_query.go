package assistant

import (
	"context"
	"fmt"
	"strings"

	"gis-backend/db"
)

type powerQuestion struct {
	District string
	Number   string
	Kind     string
}

func matchPowerQuestion(question string) (powerQuestion, bool) {
	text := strings.ToLower(strings.ReplaceAll(question, "ё", "е"))
	number := cadastralNumber.FindString(question)
	district, districtOK := oneDistrict(text)
	powerWords := hasAny(text, "электр", "подстанц", "тэц", "гэс", "гпп", "лэп", "энерг")
	if !powerWords {
		return powerQuestion{}, false
	}
	switch {
	case number != "" && hasAny(text, "ближайш", "рядом"):
		return powerQuestion{Number: number, Kind: "nearest"}, true
	case districtOK && hasAny(text, "износ", "ветх", "сет"):
		return powerQuestion{District: district, Kind: "networks"}, true
	case districtOK && hasAny(text, "откуда", "источник", "тэц", "станц"):
		return powerQuestion{District: district, Kind: "sources"}, true
	case districtOK && hasAny(text, "площадк", "какие", "список", "подстанц"):
		return powerQuestion{District: district, Kind: "sites"}, true
	case districtOK:
		return powerQuestion{District: district, Kind: "summary"}, true
	case hasAny(text, "мощност", "гэс", "станц"):
		return powerQuestion{Kind: "plants"}, true
	default:
		return powerQuestion{}, false
	}
}

func powerAnswer(ctx context.Context, query powerQuestion) (string, *ParcelSpot, error) {
	if query.Kind == "nearest" {
		return nearestPowerAnswer(ctx, query.Number)
	}
	if query.Kind == "plants" {
		var plants, citation string
		err := db.DB.WithContext(ctx).Raw(`
			SELECT plants, citation FROM power_districts ORDER BY sort_order LIMIT 1
		`).Row().Scan(&plants, &citation)
		if err != nil {
			return "", nil, err
		}
		if plants == "" {
			return "В базе нет сведений о станциях энергосистемы.", nil, nil
		}
		return plants + "\n" + citation, nil, nil
	}
	var row struct {
		Sources  string
		Supply   string
		Networks string
		Wear     string
		Plants   string
		Citation string
	}
	err := db.DB.WithContext(ctx).Raw(`
		SELECT sources, supply, networks, wear, plants, citation
		FROM power_districts
		WHERE district = ?
	`, query.District).Scan(&row).Error
	if err != nil {
		return "", nil, err
	}
	if row.Sources == "" {
		return "В базе нет сведений об электричестве для этого района.", nil, nil
	}
	switch query.Kind {
	case "networks":
		return fmt.Sprintf("В районе %s сети жилой зоны ведёт МУП «КОС».\nИзнос электрических сетей — %s.\n%s", query.District, row.Wear, row.Citation), nil, nil
	case "sources":
		return fmt.Sprintf("В районе %s источник электроэнергии: %s\n%s", query.District, row.Sources, row.Citation), nil, nil
	case "sites":
		return powerSitesAnswer(ctx, query.District)
	default:
		return fmt.Sprintf("В районе %s источник электроэнергии: %s\n%s\n%s\nИзнос электрических сетей МУП «КОС» — %s.\n%s\n%s",
			query.District, row.Sources, row.Supply, row.Networks, row.Wear, row.Plants, row.Citation), nil, nil
	}
}

func powerSitesAnswer(ctx context.Context, district string) (string, *ParcelSpot, error) {
	var rows []struct {
		Number  string
		Title   string
		Address string
	}
	err := db.DB.WithContext(ctx).Raw(`
		SELECT p.cadastral_number AS number, s.title, COALESCE(p.address, '') AS address
		FROM power_sites s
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
		FROM power_sites s
		JOIN parcels p ON p.id = s.parcel_id
		WHERE p.district = ?
	`, district).Scan(&total).Error; err != nil {
		return "", nil, err
	}
	if total == 0 {
		return fmt.Sprintf("В районе %s площадок электроснабжения в базе нет.", district), nil, nil
	}
	parts := []string{fmt.Sprintf("В районе %s площадок электроснабжения: %d.", district, total)}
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

func nearestPowerAnswer(ctx context.Context, number string) (string, *ParcelSpot, error) {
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
			power.title,
			COALESCE(site.address, '') AS address,
			ST_DistanceSphere(ST_Centroid(site.boundary), ST_Centroid(plot.boundary)) AS meters,
			ST_Y(ST_PointOnSurface(site.boundary))::float8 AS lat,
			ST_X(ST_PointOnSurface(site.boundary))::float8 AS lng
		FROM parcels AS plot
		JOIN power_sites AS power ON power.parcel_id <> plot.id
		JOIN parcels AS site ON site.id = power.parcel_id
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
		return "Ближайшая площадка электроснабжения не нашлась.", nil, nil
	}
	text := fmt.Sprintf("Ближайшая площадка электроснабжения к участку %s — %s, %s", number, near.Title, near.Number)
	if strings.TrimSpace(near.Address) != "" {
		text += ", " + near.Address
	}
	text += fmt.Sprintf(". Расстояние по прямой %.0f м. Это не трасса кабеля.", near.Meters)
	var spot *ParcelSpot
	if near.Lat != nil && near.Lng != nil {
		spot = &ParcelSpot{Number: near.Number, Lat: *near.Lat, Lng: *near.Lng}
	}
	return text, spot, nil
}
