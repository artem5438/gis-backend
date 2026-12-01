package assistant

import "strings"

func guestReply(question string, signedIn bool) string {
	text := strings.ToLower(strings.ReplaceAll(question, "ё", "е"))
	text = strings.Trim(text, " \t\r\n.,!?;:…\"'«»")
	switch text {
	case "привет", "здравствуй", "здравствуйте", "добрый день", "доброе утро", "добрый вечер", "хай", "hello", "hi":
		return guestHello(signedIn)
	case "спасибо", "спасибо большое", "благодарю":
		return "Пожалуйста."
	case "пока", "до свидания", "до встречи":
		return "До свидания."
	}
	if guestAccess(text) {
		return guestApply(signedIn)
	}
	if guestAbout(text) {
		return guestSite()
	}
	return guestClosed(signedIn)
}

func guestHello(signedIn bool) string {
	if signedIn {
		return "Здравствуйте. Пока роль не назначена, я могу коротко рассказать о сайте и подсказать, как оставить заявку."
	}
	return "Здравствуйте. Я могу коротко рассказать о сайте. Чтобы открыть участки, войдите и оставьте заявку на роль."
}

func guestSite() string {
	return "Сайт показывает карту Норильска: Центральный район, Талнах, Кайеркан и Оганер. На ней видны категории земли и места города. Участки, их оценка и ответы по документам открываются после назначения роли."
}

func guestApply(signedIn bool) string {
	if signedIn {
		return "Откройте личный кабинет и напишите, зачем нужна роль. Модератор посмотрит заявку и назначит роль."
	}
	return "Сначала войдите или зарегистрируйтесь. Затем в личном кабинете напишите, зачем нужна роль."
}

func guestClosed(signedIn bool) string {
	if signedIn {
		return "Пока роль не назначена, я не ищу участки и документы. Заявку можно оставить в личном кабинете, в поле «Зачем нужна роль»."
	}
	return "Пока вы не вошли, я не ищу участки и документы. Войдите и оставьте заявку в личном кабинете."
}

func guestAccess(text string) bool {
	return hasAny(text, "заявк", "роль", "доступ", "регистрац", "кабинет", "как войти", "как получ")
}

func guestAbout(text string) bool {
	if hasAny(text, "участ", "адрес", "балл", "документ", "кадастр", "площад", "стоим") {
		return false
	}
	return hasAny(text, "сайт", "норильск", "район", "что это", "что уме", "чем заним", "кто ты", "что ты", "кто вы", "что вы", "о себе")
}
