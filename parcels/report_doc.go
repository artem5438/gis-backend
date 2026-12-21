package parcels

import (
	"fmt"
	"strings"
	"time"
)

type reportLine struct {
	Label string `json:"label"`
	Value string `json:"value"`
	Hint  string `json:"hint,omitempty"`
}

type reportSlice struct {
	Name  string  `json:"name"`
	Value float64 `json:"value"`
	Color string  `json:"color"`
}

type reportChart struct {
	Title  string        `json:"title"`
	Kind   string        `json:"kind"`
	Slices []reportSlice `json:"slices"`
}

type reportSection struct {
	Title string       `json:"title"`
	Note  string       `json:"note,omitempty"`
	Lines []reportLine `json:"lines"`
}

type reportDocument struct {
	Title    string         `json:"title"`
	FormedOn string         `json:"formed_on"`
	Author   string         `json:"author"`
	Number   string         `json:"number"`
	Order    []string       `json:"order,omitempty"`
	Note     string         `json:"note,omitempty"`
	ShowNote bool           `json:"show_note,omitempty"`
	Passport []reportLine   `json:"passport"`
	Score    *reportSection `json:"score,omitempty"`
	Quarter  *reportSection `json:"quarter,omitempty"`
	Water    *reportSection `json:"water,omitempty"`
	Power    *reportSection `json:"power,omitempty"`
	Charts   []reportChart  `json:"charts,omitempty"`
}

type reportChoices struct {
	Score    bool
	Quarter  bool
	Water    bool
	Power    bool
	Charts   bool
	Order    []string
	Title    string
	Note     string
	ShowNote bool
}

const defaultReportTitle = "Оценка инвестиционного потенциала участка"

var reportBlockIDs = []string{"header", "passport", "score", "quarter", "water", "power", "charts", "note"}

func normalizeOrder(order []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(reportBlockIDs))
	allowed := map[string]bool{}
	for _, id := range reportBlockIDs {
		allowed[id] = true
	}
	for _, id := range order {
		if !allowed[id] || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	for _, id := range reportBlockIDs {
		if !seen[id] {
			out = append(out, id)
		}
	}
	return out
}

func eachReportBlock(doc reportDocument, choices reportChoices, write func(id string)) {
	for _, id := range normalizeOrder(doc.Order) {
		switch id {
		case "header", "passport":
			write(id)
		case "score":
			if choices.Score && doc.Score != nil {
				write(id)
			}
		case "quarter":
			if choices.Quarter && doc.Quarter != nil {
				write(id)
			}
		case "water":
			if choices.Water && doc.Water != nil {
				write(id)
			}
		case "power":
			if choices.Power && doc.Power != nil {
				write(id)
			}
		case "charts":
			if choices.Charts && choices.Quarter && len(doc.Charts) > 0 {
				write(id)
			}
		case "note":
			if doc.ShowNote {
				write(id)
			}
		}
	}
}

func applyReportExtras(doc *reportDocument, title, note string, showNote bool) {
	title = strings.TrimSpace(title)
	if title == "" {
		title = defaultReportTitle
	}
	doc.Title = title
	doc.ShowNote = showNote
	if showNote {
		doc.Note = strings.TrimSpace(note)
		return
	}
	doc.Note = ""
}

func composeReport(card parcelCard, district, author string, when time.Time, quarter quarterReport) reportDocument {
	return reportDocument{
		Title:    defaultReportTitle,
		FormedOn: when.Format("02.01.2006"),
		Author:   strings.TrimSpace(author),
		Number:   card.CadastralNumber,
		Order:    normalizeOrder(nil),
		Passport: passportLines(card, district),
		Score:    scoreSection(card.Score),
		Quarter:  quarterSection(quarter),
		Water:    waterSection(card.Water),
		Power:    powerSection(card.Power),
		Charts:   quarterCharts(quarter),
	}
}

func passportLines(card parcelCard, district string) []reportLine {
	area := "не указано"
	if card.AreaHa != nil && *card.AreaHa > 0 {
		area = ruFloat(*card.AreaHa, 2) + " га"
	} else if card.AreaM2 != nil && *card.AreaM2 > 0 {
		area = ruFloat(*card.AreaM2, 2) + " кв. м"
	}
	cost := "не указано"
	if card.CadastralCost != nil {
		cost = ruFloat(*card.CadastralCost, 2) + " руб."
	}
	index := "не указано"
	if card.CostIndex != nil {
		index = ruFloat(*card.CostIndex, 2) + " руб./кв. м"
	}
	return []reportLine{
		{Label: "Адрес", Value: textOrEmpty(card.Address)},
		{Label: "Район", Value: textOrEmpty(district)},
		{Label: "Категория земель", Value: textOrEmpty(card.LandCategory)},
		{Label: "Вид разрешённого использования", Value: textOrEmpty(card.PermittedUse)},
		{Label: "Площадь", Value: area},
		{Label: "Кадастровая стоимость", Value: cost},
		{Label: "Удельный показатель кадастровой стоимости", Value: index},
		{Label: "Форма собственности", Value: textOrEmpty(card.OwnershipForm)},
		{Label: "Статус", Value: textOrEmpty(card.Status)},
		{Label: "Кадастровый квартал", Value: textOrEmpty(card.CadastralQuarter)},
	}
}

func scoreSection(score *parcelScore) *reportSection {
	if score == nil || !score.Ready {
		reason := "Оценка не собралась."
		if score != nil && strings.TrimSpace(score.Reason) != "" {
			reason = score.Reason
		}
		return &reportSection{Title: "Балл", Note: reason}
	}
	return &reportSection{
		Title: "Балл",
		Note:  "Балл не является ценой участка в рублях.",
		Lines: []reportLine{
			{Label: "Категория земель", Value: textOrEmpty(score.Category)},
			{Label: "Район", Value: textOrEmpty(score.District)},
			{Label: "Оценка", Value: ruFloat(score.Total, 1), Hint: "Общий балл участка от 0 до 100. Чем выше, тем удачнее место и размер."},
			{Label: "Местоположение", Value: fmt.Sprintf("%s из %s", ruFloat(score.LocationPoints, 1), ruFloat(score.LocationMax, 1)), Hint: "Баллы за место. Чем ближе участок к центру своего района, тем их больше. Максимум 75."},
			{Label: "До центра района", Value: ruMeters(score.DistanceM), Hint: "Как далеко участок от центра своего района."},
			{Label: "Площадь", Value: fmt.Sprintf("%s из %s", ruFloat(score.AreaPoints, 1), ruFloat(score.AreaMax, 1)), Hint: "Баллы за размер. Обычный для этого района размер получает больше. Максимум 25."},
			{Label: "Медиана площади", Value: ruFloat(score.MedianHa, 2) + " га", Hint: "Обычный размер таких же участков в этом районе."},
		},
	}
}

func waterSection(water *waterCard) *reportSection {
	if water == nil || !water.Ready {
		reason := "Блок воды не собрался."
		if water != nil && strings.TrimSpace(water.Reason) != "" {
			reason = water.Reason
		}
		return &reportSection{Title: "Вода", Note: reason}
	}
	lines := []reportLine{
		{Label: "Район", Value: textOrEmpty(water.District)},
		{Label: "Откуда питьевая вода", Value: textOrEmpty(water.Sources)},
		{Label: "Очистка", Value: textOrEmpty(water.Treatment)},
		{Label: "Кто ведёт сети", Value: textOrEmpty(water.Networks), Hint: "Длина и доля ветхих труб ниже — это сети МУП «КОС», не магистрали НТЭК."},
		{Label: "Длина сетей в районе", Value: textOrEmpty(water.Length)},
		{Label: "Доля ветхих труб", Value: textOrEmpty(water.Wear)},
	}
	if water.Itself {
		lines = append(lines, reportLine{Label: "Этот участок", Value: "Площадка водоснабжения из кадастра."})
	}
	if strings.TrimSpace(water.NearestName) != "" {
		nearest := water.NearestName
		if water.NearestNumber != "" {
			nearest += ", " + water.NearestNumber
		}
		if strings.TrimSpace(water.NearestAddress) != "" {
			nearest += ", " + strings.TrimSpace(water.NearestAddress)
		}
		nearest += ". " + ruMeters(water.DistanceM) + " по прямой."
		lines = append(lines, reportLine{Label: "Ближайшая площадка", Value: nearest, Hint: "Расстояние до середины границы участка. Это не трасса трубы."})
	}
	lines = append(lines, reportLine{Label: "Источник", Value: textOrEmpty(water.Citation)})
	return &reportSection{Title: "Вода", Lines: lines}
}

func powerSection(power *powerCard) *reportSection {
	if power == nil || !power.Ready {
		reason := "Блок электричества не собрался."
		if power != nil && strings.TrimSpace(power.Reason) != "" {
			reason = power.Reason
		}
		return &reportSection{Title: "Электричество", Note: reason}
	}
	lines := []reportLine{
		{Label: "Район", Value: textOrEmpty(power.District)},
		{Label: "Источник электроэнергии", Value: textOrEmpty(power.Sources)},
		{Label: "Кто поставляет", Value: textOrEmpty(power.Supply)},
		{Label: "Кто ведёт сети жилой зоны", Value: textOrEmpty(power.Networks), Hint: "Износ ниже — это сети МУП «КОС» по городу, не магистрали НТЭК."},
		{Label: "Износ электрических сетей", Value: textOrEmpty(power.Wear)},
		{Label: "Станции энергосистемы", Value: textOrEmpty(power.Plants)},
	}
	if power.Itself {
		name := "Площадка электроснабжения из кадастра."
		if strings.TrimSpace(power.ItselfName) != "" {
			name = power.ItselfName + ". Площадка электроснабжения из кадастра."
		}
		lines = append(lines, reportLine{Label: "Этот участок", Value: name})
	}
	if strings.TrimSpace(power.NearestName) != "" {
		nearest := power.NearestName
		if power.NearestNumber != "" {
			nearest += ", " + power.NearestNumber
		}
		if strings.TrimSpace(power.NearestAddress) != "" {
			nearest += ", " + strings.TrimSpace(power.NearestAddress)
		}
		nearest += ". " + ruMeters(power.DistanceM) + " по прямой."
		lines = append(lines, reportLine{Label: "Ближайшая площадка", Value: nearest, Hint: "Расстояние до середины границы участка. Это не трасса кабеля."})
	}
	lines = append(lines, reportLine{Label: "Источник", Value: textOrEmpty(power.Citation)})
	return &reportSection{Title: "Электричество", Lines: lines}
}

func quarterSection(quarter quarterReport) *reportSection {
	if !quarter.Ready {
		reason := "Сравнить не с чем."
		if strings.TrimSpace(quarter.Reason) != "" {
			reason = quarter.Reason
		}
		return &reportSection{Title: "Квартал", Note: reason}
	}
	ofNeighbors := func(value int) string {
		return fmt.Sprintf("%d из %d", value, quarter.NeighborCount)
	}
	return &reportSection{
		Title: "Квартал",
		Note:  strings.TrimSpace(quarter.Note + " Сравнение по текущему состоянию соседей."),
		Lines: []reportLine{
			{Label: "Соседей", Value: fmt.Sprintf("%d", quarter.NeighborCount)},
			{Label: "Площадь", Value: ruOptional(quarter.AreaHa, " га"), Hint: "Площадь этой карточки."},
			{Label: "Медиана площади", Value: ruOptional(quarter.AreaMedianHa, " га"), Hint: "Середина площадей соседних участков."},
			{Label: "Удельный показатель", Value: ruOptional(quarter.CostIndex, " руб./кв. м"), Hint: "Кадастровая стоимость на квадратный метр у этой карточки."},
			{Label: "Медиана показателя", Value: ruOptional(quarter.CostMedian, " руб./кв. м"), Hint: "Середина удельных показателей соседних участков."},
			{Label: "Та же категория", Value: ofNeighbors(quarter.SameCategory), Hint: "Сколько соседей в той же категории земель."},
			{Label: "То же использование", Value: ofNeighbors(quarter.SameUse), Hint: "Сколько соседей с тем же видом разрешённого использования."},
			{Label: "Оценка", Value: ruOptional(quarter.Score, ""), Hint: "Балл этой карточки, тот же, что на вкладке «Оценка»."},
			{Label: "Медиана оценки", Value: ruOptional(quarter.ScoreMedian, ""), Hint: "Середина баллов соседних участков."},
		},
	}
}

func quarterCharts(quarter quarterReport) []reportChart {
	if !quarter.Ready {
		return nil
	}
	charts := []reportChart{
		{Title: "Соседи по категориям", Kind: "donut", Slices: categoryChart(quarter.Categories)},
		{Title: "Соседи по виду использования", Kind: "horizontal", Slices: useChart(quarter.Uses)},
	}
	if quarter.AreaHa != nil && quarter.AreaMedianHa != nil {
		charts = append(charts, reportChart{
			Title: "Площадь",
			Kind:  "bar",
			Slices: []reportSlice{
				{Name: "Этот участок", Value: *quarter.AreaHa, Color: "#141414"},
				{Name: "Медиана соседей", Value: *quarter.AreaMedianHa, Color: "#7a5a3a"},
			},
		})
	}
	if quarter.CostIndex != nil && quarter.CostMedian != nil {
		charts = append(charts, reportChart{
			Title: "Удельный показатель",
			Kind:  "bar",
			Slices: []reportSlice{
				{Name: "Этот участок", Value: *quarter.CostIndex, Color: "#141414"},
				{Name: "Медиана соседей", Value: *quarter.CostMedian, Color: "#7a5a3a"},
			},
		})
	}
	return charts
}

func categoryChart(rows []quarterSlice) []reportSlice {
	slices := make([]reportSlice, 0, len(rows))
	for _, row := range rows {
		slices = append(slices, reportSlice{Name: row.Name, Value: float64(row.Count), Color: categoryStroke(row.Name)})
	}
	return slices
}

func useChart(rows []quarterSlice) []reportSlice {
	colors := []string{"#141414", "#7a5a3a", "#4d78b0", "#5d8a48", "#a85b55", "#8d6a96", "#8c7a22", "#6b7280"}
	slices := make([]reportSlice, 0, len(rows))
	for index, row := range rows {
		slices = append(slices, reportSlice{Name: row.Name, Value: float64(row.Count), Color: colors[index%len(colors)]})
	}
	return slices
}

func categoryStroke(name string) string {
	text := strings.ToLower(strings.ReplaceAll(name, "ё", "е"))
	switch {
	case strings.Contains(text, "сельскохозяй"):
		return "#8c7a22"
	case strings.Contains(text, "населен"):
		return "#a85b55"
	case strings.Contains(text, "промышлен") || strings.Contains(text, "энергетик") || strings.Contains(text, "транспорт") || strings.Contains(text, "специальн"):
		return "#7a5a3a"
	case strings.Contains(text, "особо охраня"):
		return "#4f6b3d"
	case strings.Contains(text, "лесн"):
		return "#5d8a48"
	case strings.Contains(text, "водн"):
		return "#4d78b0"
	case strings.Contains(text, "запас"):
		return "#8d6a96"
	default:
		return "#6b7280"
	}
}

func textOrEmpty(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "не указано"
	}
	return value
}

func ruOptional(value *float64, unit string) string {
	if value == nil {
		return "не указано"
	}
	text := ruFloat(*value, 2)
	if unit == "" {
		return ruFloat(*value, 1)
	}
	return text + unit
}

func ruMeters(value float64) string {
	if value >= 1000 {
		return ruFloat(value/1000, 2) + " км"
	}
	return ruFloat(value, 0) + " м"
}
