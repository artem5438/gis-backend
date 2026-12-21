package db

// Power tables hold the district facts from the city forecasts
// and the cadastral parcels that are electricity facilities.
func ensurePower() error {
	if err := DB.Exec(`
		CREATE TABLE IF NOT EXISTS power_districts (
			district text PRIMARY KEY,
			sources text NOT NULL,
			supply text NOT NULL,
			networks text NOT NULL,
			wear text NOT NULL,
			plants text NOT NULL,
			citation text NOT NULL,
			sort_order integer NOT NULL
		)
	`).Error; err != nil {
		return err
	}
	if err := DB.Exec(`
		CREATE TABLE IF NOT EXISTS power_sites (
			parcel_id bigint PRIMARY KEY REFERENCES parcels(id) ON DELETE CASCADE,
			title text NOT NULL,
			kind text NOT NULL
		)
	`).Error; err != nil {
		return err
	}
	var count int64
	if err := DB.Raw(`SELECT COUNT(*) FROM power_districts`).Scan(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	const citation = "Прогноз социально-экономического развития муниципального образования город Норильск на 2027 год и плановый период 2028–2029 годов, ноябрь 2026. Износ электрических сетей МУП «КОС» — прогноз на 2026–2028 годы, ноябрь 2025: 73,7 % ожидаемо на 2025 год. Мощность станций — прогноз на 2025–2027 годы, ноябрь 2024: на 01.01.2024 суммарно 1 655,64 МВт."
	const supply = "Единственный поставщик электроэнергии в Норильске — АО «НТЭК»."
	const networks = "Трансформаторные подстанции жилых зон и кабельные сети электроснабжения находятся в хозяйственном ведении МУП «КОС»."
	const wear = "73,7 % ожидаемо на 2025 год. Это сети МУП «КОС» по городу, без разбивки по районам."
	const plants = "На 01.01.2024 установленная мощность электростанций энергосистемы города — 1 655,64 МВт. Неравномерность нагрузки покрывают Усть-Хантайская и Курейская ГЭС."
	rows := [][]any{
		{"Центральный", "ТЭЦ-1. Зона действия: Центральный район и жилое образование Оганер.", supply, networks, wear, plants, citation, 1},
		{"Талнах", "ТЭЦ-2. Зона действия: район Талнах.", supply, networks, wear, plants, citation, 2},
		{"Кайеркан", "ТЭЦ-3. Зона действия: район Кайеркан.", supply, networks, wear, plants, citation, 3},
		{"Оганер", "ТЭЦ-1. Зона действия: Центральный район и жилое образование Оганер.", supply, networks, wear, plants, citation, 4},
	}
	for _, row := range rows {
		if err := DB.Exec(`
			INSERT INTO power_districts (district, sources, supply, networks, wear, plants, citation, sort_order)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		`, row...).Error; err != nil {
			return err
		}
	}
	return nil
}
