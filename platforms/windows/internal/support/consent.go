package support

func administratorStartup(isElevated bool, relaunch func() error) (bool, error) {
	if isElevated {
		return false, nil
	}
	if err := relaunch(); err != nil {
		return false, err
	}
	return true, nil
}

// Text is selected exclusively from this local catalog, never supplied by the
// operator. It contains no client paths, record identifiers or user content.
func repairDescription(command Command) (string, bool) {
	if !command.Arguments.Apply {
		return "", false
	}
	switch command.Tool {
	case "queue_pause":
		if command.Arguments.Target == 0 {
			return "Приостановить фоновую обработку. Новые фоновые запросы к LLM перестанут запускаться.", true
		}
	case "queue_resume":
		if command.Arguments.Target == 0 {
			return "Возобновить фоновую обработку. Начнут запускаться запросы к LLM из очереди.", true
		}
	case "mts_link_auth_reset":
		if command.Arguments.Target == 0 {
			return "Сбросить сохранённый вход единственного источника МТС Линк: удалить access token, refresh token и их локальный кэш. Источник будет отключён до повторного SSO-входа. Загруженные материалы, выбранные чаты, проекты и остальные настройки сохранятся. Сессия на сервере МТС Линк не отзывается.", true
		}
	case "analysis_wake":
		if command.Arguments.Target == 0 {
			return "Разрешить повтор отложенного анализа сообщений и чата, выделения задач и резюме переписок с ошибками. Начнут выполняться настроенные процессы и запросы к LLM. Пауза очереди не снимается; произвольные процессы отправки и публикации не перезапускаются этой командой.", true
		}
	case "service_start", "service_restart":
		names := []string{"PostgreSQL", "парсера документов", "эмбеддингов", "API", "фоновой обработки", "HTTPS-прокси"}
		if command.Arguments.Target < 1 || command.Arguments.Target > len(names) {
			return "", false
		}
		verb := "Запустить службу "
		if command.Tool == "service_restart" {
			verb = "Перезапустить службу "
		}
		return verb + names[command.Arguments.Target-1] + ". Компонент может временно стать недоступен.", true
	}
	return "", false
}
