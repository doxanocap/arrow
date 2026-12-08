package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/doxanocap/arrow/cli/internal/clients/engine"
	"github.com/doxanocap/arrow/cli/internal/clients/engine/types"
)

type workspaceForm struct {
	kind     rune
	title    string
	fields   []workspaceField
	index    int
	parentID string
	replyTo  string
}

type workspaceField struct {
	label     string
	value     string
	multiline bool
}

func (w *workspace) openForm(key rune) {
	w.notice = ""
	switch key {
	case 'e':
		if w.session.id == "" || w.session.harness == ownerHarness {
			w.notice = "Свою запись агент меняет из своего чата: arrow cli register."
			return
		}
		w.form = &workspaceForm{kind: key, title: "Моя регистрация", fields: []workspaceField{
			{label: "Адрес", value: w.self.ID},
			{label: "Роль", value: w.self.Role},
			{label: "Описание", value: w.self.Description},
		}}
	case 'E':
		w.form = &workspaceForm{kind: key, title: "Регистрация по ID сессии", fields: []workspaceField{
			{label: "Провайдер · codex или claude", value: "claude"},
			{label: "ID сессии"},
			{label: "Рабочая папка · абсолютный путь"},
			{label: "Адрес"},
			{label: "Роль"},
			{label: "Описание"},
		}}
	default:
		if !w.canAct() {
			w.notice = "Откройте ящик своей зарегистрированной сессии."
			return
		}
		w.form = w.messageForm(key)
	}
}

func (w *workspace) messageForm(key rune) *workspaceForm {
	message, _ := w.selectedMessage()
	peer := w.peer
	if peer == "" && message.ID != "" {
		peer = messagePeer(message, w.mailbox)
	}

	form := workspaceForm{kind: key}
	switch key {
	case 'y':
		if !w.canReply(message) {
			w.notice = "Итог доступен для своего принятого поручения."
			return nil
		}
		form.title, form.replyTo = "Итог для "+messageSender(message), message.ID
	case 's', 'g':
		if key == 'g' && !w.isIncoming(message) {
			w.notice = "Для делегирования выберите входящее сообщение."
			return nil
		}
		if w.isIncoming(message) {
			form.parentID = message.ID
		}
		if key == 's' {
			form.title = "Короткая заметка · до 256 символов"
		} else {
			form.title, peer = "Делегировать поручение", ""
		}
	default:
		form.title = "Новое поручение"
	}

	if key != 'y' {
		label := "Кому"
		if key != 's' {
			label += " · через запятую"
		}
		form.fields = append(form.fields, workspaceField{label: label, value: peer})
	}
	if key == 'n' || key == 'g' {
		form.fields = append(form.fields, workspaceField{label: "Срок в секундах · по желанию"})
	}
	form.fields = append(form.fields, workspaceField{label: "Текст", multiline: true})

	return &form
}

func (w *workspace) isIncoming(m engine.Message) bool {
	return w.canAct() && m.ID != "" && m.To == w.self.ID
}

func (w *workspace) canReply(m engine.Message) bool {
	return w.isIncoming(m) && m.Type == types.MessageRequest && m.ReceivedAt != nil && m.RespondedAt == nil
}

func (w *workspace) markMessage(ctx context.Context, action string) {
	message, _ := w.selectedMessage()
	success := "Поручение принято."
	if action == "ack" {
		success = "Получение итога подтверждено."
	}
	if !w.isIncoming(message) || (action == "take" && !canTake(message)) || (action == "ack" && !canAck(message)) {
		w.notice = "Для выбранной записи это действие недоступно."
		return
	}

	_, err := execute(ctx, w.client, command{name: action, id: message.ID})
	if err != nil {
		w.notice = workspaceMutationError(err, action)
		return
	}

	w.refresh(ctx)
	w.notice = success
}

func canTake(m engine.Message) bool {
	if !waitingRequest(m) || m.DeliveryState == nil {
		return false
	}
	switch *m.DeliveryState {
	case "queued", "unknown":
		return true
	default:
		return false
	}
}

func waitingRequest(m engine.Message) bool {
	return m.Type == types.MessageRequest && m.ReceivedAt == nil && m.RespondedAt == nil
}

func canAck(m engine.Message) bool {
	return m.Type == types.MessageResponse && m.AckAt == nil
}

func (w *workspace) editForm(ctx context.Context, key rune) {
	form := w.form
	field := &form.fields[form.index]
	switch key {
	case 27:
		w.form = nil
	case '\t', '\r':
		form.index = (form.index + 1) % len(form.fields)
	case 19:
		w.submitForm(ctx)
	case '\n':
		if field.multiline {
			field.insert("\n")
		}
	case 21:
		field.value = ""
	case 127, 8:
		_, size := utf8.DecodeLastRuneInString(field.value)
		field.value = field.value[:len(field.value)-size]
	default:
		if unicode.IsPrint(key) {
			field.insert(string(key))
		}
	}
}

func (f *workspaceField) insert(text string) {
	if !f.multiline {
		text = oneLine(text)
	}
	if len(f.value)+len(text) <= engine.MaxRequestBody {
		f.value += text
	}
}

func (w *workspace) submitForm(ctx context.Context) {
	form := w.form
	switch form.kind {
	case 'e', 'E':
		w.saveRegistration(ctx, form)
		return
	}

	if !w.canAct() {
		w.notice = "Сессия больше не подтверждена. Обновите реестр."
		w.form = nil
		return
	}
	cmd, err := form.sendCommand()
	if err != nil {
		w.notice = workspaceError(err)
		return
	}

	result, err := execute(ctx, w.client, cmd)
	if err != nil {
		w.notice = workspaceMutationError(err, "send")
		if clientFailure(err, true, "send").OutcomeUnknown {
			w.form = nil
		}
		return
	}

	// Partial sends can already have stored messages, so close the form.
	w.form = nil
	w.refresh(ctx)
	w.notice = summarizeWorkspaceSend(result, cmd)
}

func (form *workspaceForm) sendCommand() (command, error) {
	body := form.fields[len(form.fields)-1].value
	args := []string{"send", "--text=" + body}
	if form.replyTo != "" {
		args = append(args, "--reply_to="+form.replyTo)
		return parseCommand(args, nil)
	}

	peers := strings.Split(form.fields[0].value, ",")
	if len(peers) > 32 {
		return command{}, fmt.Errorf("Укажите до 32 адресатов через запятую.")
	}
	for _, peer := range peers {
		peer = strings.TrimSpace(peer)
		if peer == "" {
			return command{}, fmt.Errorf("Укажите каждый адрес явно.")
		}
		args = append(args, "--to="+peer)
	}
	if form.parentID != "" {
		args = append(args, "--parent_uid="+form.parentID)
	}
	if strings.TrimSpace(body) == "" {
		return command{}, fmt.Errorf("Введите текст.")
	}
	if form.kind == 's' {
		if len(peers) != 1 || utf8.RuneCountInString(body) > 256 {
			return command{}, fmt.Errorf("Для заметки нужен один адрес и до 256 символов.")
		}
		args = append(args, "--steer")
	} else if timeout := strings.TrimSpace(form.fields[1].value); timeout != "" {
		if seconds, err := strconv.ParseInt(timeout, 10, 64); err != nil || seconds <= 0 {
			return command{}, fmt.Errorf("Укажите положительное число секунд.")
		}
		args = append(args, "--timeout_seconds="+timeout)
	}

	return parseCommand(args, nil)
}

func (w *workspace) saveRegistration(ctx context.Context, form *workspaceForm) {
	fields := form.fields
	identity := w.session
	var cwd *string
	if form.kind == 'E' {
		identity = sessionIdentity{
			harness: strings.TrimSpace(fields[0].value),
			id:      strings.TrimSpace(fields[1].value),
		}
		if identity.harness != "codex" && identity.harness != "claude" {
			w.notice = "Выберите провайдера codex или claude."
			return
		}
		if _, problem := identity.header(); problem != nil || (identity.harness == "claude" && !isClaudeUUID(identity.id)) {
			w.notice = "Укажите корректный ID выбранной сессии."
			return
		}
		dir, problem := sessionDir(fields[2].value)
		if problem != nil {
			w.notice = problem.Message
			return
		}
		cwd = &dir
		fields = fields[3:]
	}

	key, role := strings.TrimSpace(fields[0].value), strings.TrimSpace(fields[1].value)
	if key == "" || role == "" {
		w.notice = "Укажите адрес и роль."
		return
	}

	request := engine.RegisterRequest{
		Key:         key,
		Role:        role,
		Description: fields[2].value,
		Harness:     identity.harness,
		SessionID:   identity.id,
		CWD:         cwd,
	}
	existing, err := prepareRegistration(ctx, w.client, &request, true, identity == w.session)
	if err != nil {
		w.notice = workspaceError(err)
		return
	}
	result, err := submitRegistration(ctx, w.client, request, existing)
	if err != nil {
		w.notice = workspaceMutationError(err, "register")
		if clientFailure(err, true, "register").OutcomeUnknown {
			w.form = nil
		}
		return
	}
	var agent engine.Agent
	w.form = nil
	if json.Unmarshal(result.Body, &agent) != nil || agent.ID != key {
		w.notice = "Ответ регистрации неясен. Обновите реестр перед повтором."
		return
	}

	w.refresh(ctx)
	w.openMailbox(ctx, agent.ID)
	w.notice = "Регистрация сохранена · " + agent.ID
}

func workspaceMutationError(err error, action string) string {
	if clientFailure(err, true, action).OutcomeUnknown {
		return "Исход неизвестен. Обновите реестр или историю перед повтором."
	}
	return workspaceError(err)
}

func summarizeWorkspaceSend(result engine.Result, cmd command) string {
	var response engine.SendResult
	if json.Unmarshal(result.Body, &response) != nil {
		return "Исход неизвестен. Проверьте историю перед повтором."
	}
	problem := classifySend(result, cmd.send.To, cmd.send.ReplyTo != "")
	var notices []string
	for _, row := range response.Results {
		switch {
		case row.ID != "":
			notices = append(notices, strings.TrimSpace(row.To+" #"+shortID(row.ID)))
		case row.Error != "":
			recipient := row.To
			if recipient == "" {
				recipient = "#" + cmd.send.ReplyTo
			}
			notices = append(notices, strings.TrimSpace(recipient+" · "+workspaceRecipientError(row.Error)))
		}
	}
	summary := "Отклонено или сохранено частично."
	switch {
	case problem == nil:
		summary = "Отправлено."
	case problem.OutcomeUnknown:
		summary = "Исход неизвестен. Проверьте историю."
	}
	return strings.Join(append([]string{summary}, notices...), " · ")
}

func workspaceRecipientError(reason types.RecipientError) string {
	switch reason {
	case types.RecipientNotFound:
		return "Получатель не найден"
	case types.RecipientDeliveryRejected:
		return "Отклонено"
	case types.RecipientReplyNotFound:
		return "Исходное поручение недоступно"
	case types.RecipientReplyConflict:
		return "Итог конфликтует с состоянием поручения"
	default:
		return string(reason)
	}
}

// shortID keeps a UUID recognizable in one-line notices.
func shortID(id string) string {
	if len(id) > 8 {
		return id[:8] + "…"
	}
	return id
}

// sendInput sends typed text as a new request to the open conversation.
func (w *workspace) sendInput(ctx context.Context) {
	if w.screen != screenChat || w.peer == "" {
		return
	}
	if !w.canAct() {
		w.notice = "Писать можно из ящика своей сессии: откройте Arrow из чата Codex или Claude."
		return
	}
	if strings.TrimSpace(w.input) == "" {
		w.input = ""
		return
	}
	cmd, err := parseCommand([]string{"send", "--to=" + w.peer, "--text=" + w.input}, nil)
	if err != nil {
		w.notice = workspaceError(err)
		return
	}
	result, err := execute(ctx, w.client, cmd)
	if err != nil {
		w.notice = workspaceMutationError(err, "send")
		if clientFailure(err, true, "send").OutcomeUnknown {
			w.input = ""
		}
		return
	}
	w.refresh(ctx)
	w.openChat(w.peer, "")
	w.notice = summarizeWorkspaceSend(result, cmd)
}
