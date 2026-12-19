package parcels

import (
	"log"
	"net/http"

	"gis-backend/auth"
	"gis-backend/db"
	"gis-backend/models"
)

// waterWhere is used only to fill water_sites from saved parcels.
// The map, the card and the assistant read water_sites, not this rule.
const waterWhere = `
(
	(
		COALESCE(permitted_use, '') ~* 'водозабор|водовод|водопроводн|очистн[[:alpha:]]*[[:space:]]+сооружен[[:alpha:]]*[[:space:]]+водоснабжен'
		AND COALESCE(permitted_use, '') !~* 'шахтн|оборотн'
	)
	OR (
		COALESCE(address, '') ~* 'талнахск(ий|ого)[[:space:]]+водозабор'
		AND COALESCE(permitted_use, '') ~* 'производствен'
	)
)
AND COALESCE(permitted_use, '') !~* 'гараж|рекреац|автомобильн'
`

const waterTitleSQL = `
CASE
	WHEN COALESCE(address, '') ~* 'ергалах' OR COALESCE(permitted_use, '') ~* 'ергалах' THEN 'Ергалахский водозабор'
	WHEN COALESCE(address, '') ~* 'талнахск' THEN 'Талнахский водозабор'
	WHEN COALESCE(permitted_use, '') ~* '1 водозабора' THEN 'Насосная водозабора № 1'
	WHEN COALESCE(address, '') ~* 'аэропорт' OR COALESCE(permitted_use, '') ~* 'аэропорт' THEN 'Водозабор у аэропорта'
	WHEN COALESCE(permitted_use, '') ~* 'очистн|водопроводн' THEN 'Очистные водоснабжения'
	WHEN COALESCE(permitted_use, '') ~* 'водовод' THEN 'Водовод'
	ELSE 'Площадка водоснабжения'
END
`

const waterKindSQL = `
CASE
	WHEN COALESCE(permitted_use, '') ~* 'водовод' THEN 'водовод'
	WHEN COALESCE(permitted_use, '') ~* 'очистн|водопроводн' THEN 'очистные'
	ELSE 'водозабор'
END
`

type waterCard struct {
	Ready          bool    `json:"ready"`
	Reason         string  `json:"reason,omitempty"`
	District       string  `json:"district,omitempty"`
	Sources        string  `json:"sources,omitempty"`
	Treatment      string  `json:"treatment,omitempty"`
	Networks       string  `json:"networks,omitempty"`
	Length         string  `json:"length,omitempty"`
	Wear           string  `json:"wear,omitempty"`
	Itself         bool    `json:"itself"`
	NearestName    string  `json:"nearest_name,omitempty"`
	NearestNumber  string  `json:"nearest_number,omitempty"`
	NearestAddress string  `json:"nearest_address,omitempty"`
	DistanceM      float64 `json:"distance_m,omitempty"`
	Citation       string  `json:"citation"`
}

type waterNetworkRow struct {
	District string `json:"district"`
	Length   string `json:"length"`
	Wear     string `json:"wear"`
}

type waterNetworkResponse struct {
	Rows     []waterNetworkRow `json:"rows"`
	Citation string            `json:"citation"`
}

// RefreshWaterSites rebuilds the list of water parcels from the saved cadastre.
func RefreshWaterSites() error {
	if err := db.DB.Exec(`DELETE FROM water_sites`).Error; err != nil {
		return err
	}
	return db.DB.Exec(`
		INSERT INTO water_sites (parcel_id, title, kind)
		SELECT id, ` + waterTitleSQL + `, ` + waterKindSQL + `
		FROM parcels
		WHERE ` + waterWhere + `
	`).Error
}

func attachWater(card *parcelCard) {
	if card == nil || card.ID == 0 {
		return
	}
	note, err := waterFor(card.ID)
	if err != nil {
		log.Printf("water: %v", err)
		return
	}
	card.Water = note
}

func waterFor(id uint) (*waterCard, error) {
	var row struct {
		District string
		Itself   bool
	}
	err := db.DB.Raw(`
		SELECT COALESCE(p.district, '') AS district,
			EXISTS (SELECT 1 FROM water_sites s WHERE s.parcel_id = p.id) AS itself
		FROM parcels p
		WHERE p.id = ?
	`, id).Scan(&row).Error
	if err != nil {
		return nil, err
	}

	note := &waterCard{District: row.District, Itself: row.Itself}
	var supply struct {
		Sources   string
		Treatment string
		Networks  string
		Length    string
		Wear      string
		Citation  string
	}
	err = db.DB.Raw(`
		SELECT sources, treatment, networks, length, wear, citation
		FROM water_districts
		WHERE district = ?
	`, row.District).Scan(&supply).Error
	if err != nil {
		return nil, err
	}
	if supply.Sources == "" {
		note.Reason = "У участка нет района из схемы, блок воды не собрался."
		return note, nil
	}
	note.Ready = true
	note.Sources = supply.Sources
	note.Treatment = supply.Treatment
	note.Networks = supply.Networks
	note.Length = supply.Length
	note.Wear = supply.Wear
	note.Citation = supply.Citation

	var near struct {
		Number  string
		Name    string
		Address string
		Meters  float64
	}
	err = db.DB.Raw(`
		SELECT site.cadastral_number AS number,
			water.title AS name,
			COALESCE(site.address, '') AS address,
			ST_DistanceSphere(ST_Centroid(site.boundary), ST_Centroid(plot.boundary)) AS meters
		FROM parcels AS plot
		JOIN water_sites AS water ON water.parcel_id <> plot.id
		JOIN parcels AS site ON site.id = water.parcel_id
		WHERE plot.id = ?
			AND plot.boundary IS NOT NULL
			AND site.boundary IS NOT NULL
		ORDER BY ST_Centroid(site.boundary) <-> ST_Centroid(plot.boundary)
		LIMIT 1
	`, id).Scan(&near).Error
	if err != nil {
		return nil, err
	}
	if near.Number != "" {
		note.NearestNumber = near.Number
		note.NearestName = near.Name
		note.NearestAddress = near.Address
		note.DistanceM = near.Meters
	}
	return note, nil
}

// WaterNetworks returns the city water-network length and wear for the four districts.
// @Summary      Сети воды по районам
// @Tags         участки
// @Produce      json
// @Success      200  {object}  waterNetworkResponse
// @Failure      401  {object}  errorResponse
// @Failure      403  {object}  errorResponse
// @Router       /api/analytics/water [get]
func WaterNetworks(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.RequireUser(w, r)
	if !ok {
		return
	}
	if user.RoleID == nil {
		writeError(w, http.StatusForbidden, "аналитика доступна после назначения роли")
		return
	}
	var rows []waterNetworkRow
	if err := db.DB.Raw(`
		SELECT district, length, wear
		FROM water_districts
		ORDER BY sort_order
	`).Scan(&rows).Error; err != nil {
		writeError(w, http.StatusInternalServerError, "не удалось прочитать сети воды")
		return
	}
	var citation string
	_ = db.DB.Raw(`SELECT citation FROM water_districts ORDER BY sort_order LIMIT 1`).Scan(&citation).Error
	if rows == nil {
		rows = []waterNetworkRow{}
	}
	writeJSON(w, http.StatusOK, waterNetworkResponse{Rows: rows, Citation: citation})
}

// WaterLayer returns the cadastral parcels that are water facilities.
// @Summary      Слой воды
// @Description  Участки водозаборов, водоводов и очистных из своей базы. Труб по улицам нет.
// @Tags         участки
// @Produce      json
// @Success      200  {object}  featureCollection
// @Failure      401  {object}  errorResponse
// @Failure      403  {object}  errorResponse
// @Router       /api/parcels/water [get]
func WaterLayer(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.RequireUser(w, r)
	if !ok {
		return
	}
	if user.VerificationStatus != models.StatusVerified {
		writeError(w, http.StatusForbidden, "кадастровая карта доступна после проверки")
		return
	}

	var rows []struct {
		ID      uint
		Number  string
		Title   string
		GeoJSON string
	}
	err := db.DB.Raw(`
		SELECT p.id,
			p.cadastral_number AS number,
			s.title,
			ST_AsGeoJSON(p.boundary)::text AS geo_json
		FROM water_sites s
		JOIN parcels p ON p.id = s.parcel_id
		WHERE p.boundary IS NOT NULL
		ORDER BY p.id
	`).Scan(&rows).Error
	if err != nil {
		log.Printf("water layer: %v", err)
		writeError(w, http.StatusInternalServerError, "не удалось прочитать слой воды")
		return
	}

	features := make([]feature, 0, len(rows))
	for _, row := range rows {
		if row.GeoJSON == "" {
			continue
		}
		features = append(features, feature{
			Type:     "Feature",
			ID:       row.ID,
			Geometry: []byte(row.GeoJSON),
			Properties: map[string]any{
				"cadastral_number": row.Number,
				"water_title":      row.Title,
			},
		})
	}
	writeJSON(w, http.StatusOK, featureCollection{Type: "FeatureCollection", Features: features})
}
