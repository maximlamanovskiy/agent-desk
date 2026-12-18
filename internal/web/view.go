package web

import (
	"agent-desk/internal/contract"
	"bytes"
	"context"
	"html/template"
	"net/http"
	"slices"
	"strconv"
	"time"
)

var pages = template.Must(template.New("desk").Funcs(template.FuncMap{
	"label": label, "when": when, "overdue": overdue, "active": active,
}).ParseFS(files, "templates/*.html"))

func render(w http.ResponseWriter, name string, value any) {
	var body bytes.Buffer
	if err := pages.ExecuteTemplate(&body, name, value); err != nil {
		failure(w, err, "")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(body.Bytes())
}

func (s *Server) view(w http.ResponseWriter, r *http.Request) {
	section := r.PathValue("section")
	f, err := params(r.URL.Query(), "sessionId topicId questionId cursor archived treeCursor noticeCursor host target")
	if err != nil {
		failure(w, err, "")
		return
	}
	host, target := f["host"], f["target"]
	delete(f, "host")
	delete(f, "target")
	revision, _ := s.snapshot()
	page, err := s.read(r.Context(), section, f)
	if err != nil {
		failure(w, err, "")
		return
	}
	w.Header().Set("X-Desk-Version", strconv.FormatUint(revision, 10))
	page["hosts"] = availableHosts(page["hosts"], host, target)
	page["panelHost"] = host
	page["panelTarget"] = target
	render(w, "page", page)
}

func (s *Server) read(ctx context.Context, section string, f map[string]string) (contract.Result, error) {
	if !slices.Contains([]string{"sessions", "assignments", "questions", "history", "settings"}, section) {
		return nil, contract.Fail("not_found")
	}
	page, err := s.call(ctx, contract.Command{Actor: "user", Op: "sessions", Fields: map[string]string{"cursor": f["treeCursor"]}})
	if err != nil {
		return nil, err
	}
	page["section"] = section
	page["filter"] = f
	page["treeCursor"] = page["cursor"]
	delete(page, "cursor")
	delete(f, "treeCursor")
	details, err := s.call(ctx, sectionCommand(section, f))
	if err != nil {
		return nil, err
	}
	for k, v := range details {
		page[k] = v
	}
	if section == "sessions" {
		notices, err := s.call(ctx, contract.Command{Actor: "user", Op: "deliveries", Fields: map[string]string{"cursor": f["noticeCursor"]}})
		if err != nil {
			return nil, err
		}
		page["deliveries"] = notices["messages"]
		page["noticeCursor"] = notices["cursor"]
	}
	return page, nil
}

func active(stage string) bool {
	return !slices.Contains([]string{"accepted", "cancelled", "failed"}, stage)
}
func overdue(stage, due string) bool {
	d, e := time.Parse(time.RFC3339, due)
	return active(stage) && e == nil && time.Now().After(d)
}

func when(value string) string {
	t, e := time.Parse(time.RFC3339, value)
	if e != nil {
		return value
	}
	return t.Local().Format("02.01.2006 15:04")
}

func label(key string) string {
	labels := map[string]string{
		"sessions": "Сессии", "questions": "Вопросы", "assignments": "Поручения", "history": "История", "settings": "Настройки",
		"blocking": "Блокирует", "decision": "Нужно решение", "later": "Можно позже",
		"reserved": "Запуск", "prepared": "К передаче", "delivered": "Передано", "working": "В работе", "review": "На проверке", "accepted": "Принято", "cancelling": "Отмена", "cancelled": "Отменено", "failed": "Ошибка",
		"blocked": "Заблокировано", "question": "Ждёт ответа", "agent": "Агент", "chat": "Чат", "panel": "Панель", "legacy": "Из прежней базы", "user": "Пользователь",
		"received": "Получено", "pending": "Ждёт подтверждения", "confirmed": "Получено", "connected": "На связи", "disconnected": "Нет связи", "online": "На связи", "offline": "Нет связи", "active": "Активна", "idle": "Ожидание", "running": "Работает", "sent": "Отправлено", "acknowledged": "Получено", "queued": "В очереди", "ready": "Готово к отправке", "uncertain": "Доставка не подтверждена", "sending": "Отправка", "unknown": "Нет подтверждения",
		"dispatcher": "Диспетчер", "worker": "Исполнитель", "independent": "Самостоятельная",
	}
	if v, ok := labels[key]; ok {
		return v
	}
	return key
}

func sectionCommand(section string, f map[string]string) contract.Command {
	cmd := contract.Command{Actor: "user", Op: section, Fields: f}
	switch section {
	case "questions":
		if f["questionId"] == "" {
			f["status"] = "open"
			f["archived"] = "false"
		}
	case "history":
		cmd.Op = "questions"
		if f["archived"] != "true" {
			f["status"] = "resolved"
			f["archived"] = "false"
		}
	case "sessions":
		cmd.Op = "assignments"
	case "settings":
		cmd.Op = "storage"
		cmd.Fields = nil
	}
	return cmd
}

func availableHosts(value any, host, target string) []map[string]any {
	options, _ := value.([]map[string]any)
	var available []map[string]any
	for _, option := range options {
		if option["needsTarget"] == true && (option["id"] != host || target == "") {
			continue
		}
		available = append(available, option)
	}
	return available
}
