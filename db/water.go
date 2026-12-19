package db

// Water tables hold the district facts from the 2027 water scheme
// and the cadastral parcels that are water facilities.
func ensureWater() error {
	if err := DB.Exec(`
		CREATE TABLE IF NOT EXISTS water_districts (
			district text PRIMARY KEY,
			sources text NOT NULL,
			treatment text NOT NULL,
			networks text NOT NULL,
			length text NOT NULL,
			wear text NOT NULL,
			citation text NOT NULL,
			sort_order integer NOT NULL
		)
	`).Error; err != nil {
		return err
	}
	if err := DB.Exec(`
		CREATE TABLE IF NOT EXISTS water_sites (
			parcel_id bigint PRIMARY KEY REFERENCES parcels(id) ON DELETE CASCADE,
			title text NOT NULL,
			kind text NOT NULL
		)
	`).Error; err != nil {
		return err
	}
	var count int64
	if err := DB.Raw(`SELECT COUNT(*) FROM water_districts`).Scan(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	const citation = "Схема водоснабжения и водоотведения муниципального образования город Норильск на период до 2045 года (на 2027 год), распоряжение администрации от 10.11.2026 № 6854."
	const networks = "Городские сети ведёт МУП «КОС». Воду забирает АО «НТЭК»."
	rows := [][]any{
		{"Центральный", "Водозабор № 1 на реке Норильской и Ергалахский подземный водозабор.", "Вода с водозабора № 1 проходит очистные. Вода Ергалаха подаётся без очистки.", networks, "99,1 км", "57 %", citation, 1},
		{"Талнах", "Талнахский подземный водозабор.", "Вода подаётся без очистки.", networks, "41,1 км", "44 %", citation, 2},
		{"Кайеркан", "Часть воды Центрального района и Амбарнинский подземный водозабор.", "Вода с водозабора № 1 проходит очистные. Подземная вода подаётся без очистки.", networks, "25,1 км", "72 %", citation, 3},
		{"Оганер", "Водозабор № 1 на реке Норильской и Ергалахский подземный водозабор.", "Вода с водозабора № 1 проходит очистные. Вода Ергалаха подаётся без очистки.", networks, "4,2 км", "99 %", citation, 4},
	}
	for _, row := range rows {
		if err := DB.Exec(`
			INSERT INTO water_districts (district, sources, treatment, networks, length, wear, citation, sort_order)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		`, row...).Error; err != nil {
			return err
		}
	}
	return nil
}
