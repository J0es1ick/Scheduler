package localization

import "strings"

func (l Language) AssistantInput(text string) string {
	if l != English {
		return text
	}
	for _, control := range []string{"Подтвердить", "Отмена", "Начать заново", "Конфиденциальность", "Отключить обучение", "Помогать улучшать Scheduler AI", "Да", "Нет"} {
		if strings.EqualFold(text, l.Text(control)) {
			return control
		}
	}
	for _, action := range []string{"Подписаться", "Сделать основной", "Подробнее"} {
		if target, ok := strings.CutPrefix(text, l.Text(action)+" "); ok {
			return action + " " + target
		}
	}
	return text
}
