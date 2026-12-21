package parcels

import (
	"log"
	"net/http"

	"gis-backend/auth"
	"gis-backend/db"
	"gis-backend/models"
)

// powerWhere is used only to fill power_sites from saved parcels.
// The map, the card and the assistant read power_sites, not this rule.
const powerWhere = `
(
	COALESCE(permitted_use, '') ~* 'подстанц|гпп[[:space:]-]*[0-9]|главн[[:alpha:]]*[[:space:]]+пони[зж]'
	OR COALESCE(permitted_use, '') ~* '^[[:space:]]*энергетика[[:space:]]*$'
	OR COALESCE(permitted_use, '') ~* 'лэп|линии электропередач|вл[[:space:]]*[0-9]+[[:space:]]*кв'
)
AND COALESCE(permitted_use, '') !~* 'железнодорож|гараж|склад|водозабор'
`

const powerTitleSQL = `
CASE
	WHEN COALESCE(permitted_use, '') ~* 'гпп[[:space:]-]*[0-9]' THEN 'ГПП-' || COALESCE((regexp_match(permitted_use, 'ГПП[[:space:]-]*([0-9]+)', 'i'))[1], '')
	WHEN COALESCE(permitted_use, '') ~* 'тп[[:space:]-]*[0-9]' THEN 'ТП-' || COALESCE((regexp_match(permitted_use, 'ТП[[:space:]-]*([0-9]+)', 'i'))[1], '')
	WHEN COALESCE(permitted_use, '') ~* 'подстанц' THEN 'Подстанция'
	WHEN COALESCE(permitted_use, '') ~* '^[[:space:]]*энергетика[[:space:]]*$' THEN 'Площадка энергетики'
	WHEN COALESCE(permitted_use, '') ~* 'лэп|линии электропередач|вл[[:space:]]*[0-9]' THEN 'Линия электропередачи'
	ELSE 'Площадка электроснабжения'
END
`

const powerKindSQL = `
CASE
	WHEN COALESCE(permitted_use, '') ~* 'гпп|главн[[:alpha:]]*[[:space:]]+пони[зж]' THEN 'гпп'
	WHEN COALESCE(permitted_use, '') ~* 'подстанц' THEN 'подстанция'
	WHEN COALESCE(permitted_use, '') ~* '^[[:space:]]*энергетика[[:space:]]*$' THEN 'энергетика'
	ELSE 'линия'
END
`

type powerCard struct {
	Ready          bool    `json:"ready"`
	Reason         string  `json:"reason,omitempty"`
	District       string  `json:"district,omitempty"`
	Sources        string  `json:"sources,omitempty"`
	Supply         string  `json:"supply,omitempty"`
	Networks       string  `json:"networks,omitempty"`
	Wear           string  `json:"wear,omitempty"`
	Plants         string  `json:"plants,omitempty"`
	Itself         bool    `json:"itself"`
	ItselfName     string  `json:"itself_name,omitempty"`
	NearestName    string  `json:"nearest_name,omitempty"`
	NearestNumber  string  `json:"nearest_number,omitempty"`
	NearestAddress string  `json:"nearest_address,omitempty"`
	DistanceM      float64 `json:"distance_m,omitempty"`
	Citation       string  `json:"citation"`
}

type powerNetworkRow struct {
	District string `json:"district"`
	Sources  string `json:"sources"`
	Wear     string `json:"wear"`
	Sites    int    `json:"sites"`
}

type powerNetworkResponse struct {
	Rows     []powerNetworkRow `json:"rows"`
	Citation string            `json:"citation"`
}

// RefreshPowerSites rebuilds the list of electricity parcels from the saved cadastre.
func RefreshPowerSites() error {
	if err := db.DB.Exec(`DELETE FROM power_sites`).Error; err != nil {
		return err
	}
	return db.DB.Exec(`
		INSERT INTO power_sites (parcel_id, title, kind)
		SELECT id, ` + powerTitleSQL + `, ` + powerKindSQL + `
		FROM parcels
		WHERE ` + powerWhere + `
	`).Error
}

func attachPower(card *parcelCard) {
	if card == nil || card.ID == 0 {
		return
	}
	note, err := powerFor(card.ID)
	if err != nil {
		log.Printf("power: %v", err)
		return
	}
	card.Power = note
}

func powerFor(id uint) (*powerCard, error) {
	var row struct {
		District string
		Itself   bool
		Title    string
	}
	err := db.DB.Raw(`
		SELECT COALESCE(p.district, '') AS district,
			EXISTS (SELECT 1 FROM power_sites s WHERE s.parcel_id = p.id) AS itself,
			COALESCE((SELECT s.title FROM power_sites s WHERE s.parcel_id = p.id), '') AS title
		FROM parcels p
		WHERE p.id = ?
	`, id).Scan(&row).Error
	if err != nil {
		return nil, err
	}

	note := &powerCard{District: row.District, Itself: row.Itself, ItselfName: row.Title}
	var supply struct {
		Sources  string
		Supply   string
		Networks string
		Wear     string
		Plants   string
		Citation string
	}
	err = db.DB.Raw(`
		SELECT sources, supply, networks, wear, plants, citation
		FROM power_districts
		WHERE district = ?
	`, row.District).Scan(&supply).Error
	if err != nil {
		return nil, err
	}
	if supply.Sources == "" {
		note.Reason = "У участка нет района из прогноза города, блок электричества не собрался."
		return note, nil
	}
	note.Ready = true
	note.Sources = supply.Sources
	note.Supply = supply.Supply
	note.Networks = supply.Networks
	note.Wear = supply.Wear
	note.Plants = supply.Plants
	note.Citation = supply.Citation

	var near struct {
		Number  string
		Name    string
		Address string
		Meters  float64
	}
	err = db.DB.Raw(`
		SELECT site.cadastral_number AS number,
			power.title AS name,
			COALESCE(site.address, '') AS address,
			ST_DistanceSphere(ST_Centroid(site.boundary), ST_Centroid(plot.boundary)) AS meters
		FROM parcels AS plot
		JOIN power_sites AS power ON power.parcel_id <> plot.id
		JOIN parcels AS site ON site.id = power.parcel_id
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

// PowerNetworks returns the city electricity facts for the four districts.
// @Summary      Сети электричества по районам
// @Tags         участки
// @Produce      json
// @Success      200  {object}  powerNetworkResponse
// @Failure      401  {object}  errorResponse
// @Failure      403  {object}  errorResponse
// @Router       /api/analytics/power [get]
func PowerNetworks(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.RequireUser(w, r)
	if !ok {
		return
	}
	if user.RoleID == nil {
		writeError(w, http.StatusForbidden, "аналитика доступна после назначения роли")
		return
	}
	var rows []powerNetworkRow
	if err := db.DB.Raw(`
		SELECT d.district, d.sources, d.wear,
			(
				SELECT COUNT(*)
				FROM power_sites s
				JOIN parcels p ON p.id = s.parcel_id
				WHERE p.district = d.district
			) AS sites
		FROM power_districts d
		ORDER BY d.sort_order
	`).Scan(&rows).Error; err != nil {
		writeError(w, http.StatusInternalServerError, "не удалось прочитать сети электричества")
		return
	}
	var citation string
	_ = db.DB.Raw(`SELECT citation FROM power_districts ORDER BY sort_order LIMIT 1`).Scan(&citation).Error
	if rows == nil {
		rows = []powerNetworkRow{}
	}
	writeJSON(w, http.StatusOK, powerNetworkResponse{Rows: rows, Citation: citation})
}

// PowerLayer returns the cadastral parcels that are electricity facilities.
// @Summary      Слой электричества
// @Description  Участки подстанций, площадок энергетики и линий из своей базы. Кабелей по улицам нет.
// @Tags         участки
// @Produce      json
// @Success      200  {object}  featureCollection
// @Failure      401  {object}  errorResponse
// @Failure      403  {object}  errorResponse
// @Router       /api/parcels/power [get]
func PowerLayer(w http.ResponseWriter, r *http.Request) {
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
		FROM power_sites s
		JOIN parcels p ON p.id = s.parcel_id
		WHERE p.boundary IS NOT NULL
		ORDER BY p.id
	`).Scan(&rows).Error
	if err != nil {
		log.Printf("power layer: %v", err)
		writeError(w, http.StatusInternalServerError, "не удалось прочитать слой электричества")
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
				"power_title":      row.Title,
			},
		})
	}
	writeJSON(w, http.StatusOK, featureCollection{Type: "FeatureCollection", Features: features})
}
