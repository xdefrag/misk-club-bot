package bot

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/go-telegram/bot/models"

	"misk-club-bot/internal/logx"
	"misk-club-bot/internal/store"
	"misk-club-bot/internal/telegram"
	"misk-club-bot/internal/texts"
)

const (
	// defaultRSVPLeadSeconds — опрос публикуется за 36 часов до встречи.
	defaultRSVPLeadSeconds = int64(36 * 60 * 60)
	// defaultRSVPDeadlineSeconds — голосование закрывается за час до встречи.
	defaultRSVPDeadlineSeconds = int64(60 * 60)
	// rsvpPollYes и rsvpPollNo — фиксированные индексы вариантов Telegram.
	rsvpPollYes = 0
	rsvpPollNo  = 1
	// stopPollRetryBaseSeconds — начальная пауза перед повтором остановки опроса.
	stopPollRetryBaseSeconds = int64(30)
	// stopPollRetryMaxSeconds — максимальная пауза между повторами.
	stopPollRetryMaxSeconds = int64(60 * 60)
)

// stopPollRetryDelay возвращает экспоненциальную задержку повтора остановки
// опроса: min(30 секунд × 2^(attempts−1), 1 час).
func stopPollRetryDelay(attempts int64) int64 {
	if attempts < 1 {
		attempts = 1
	}
	delay := stopPollRetryBaseSeconds
	for i := int64(1); i < attempts && delay < stopPollRetryMaxSeconds; i++ {
		delay *= 2
	}
	if delay > stopPollRetryMaxSeconds {
		delay = stopPollRetryMaxSeconds
	}
	return delay
}

// handlePoll фиксирует обновление опроса в журнале; состояние раунда меняет
// планировщик, а не клиентское обновление.
func (s *Service) handlePoll(ctx context.Context, poll *models.Poll) error {
	if poll == nil || poll.ID == "" {
		return nil
	}
	if _, err := s.store.RSVPRoundByPollID(ctx, poll.ID); err != nil {
		if store.ErrNoRows(err) {
			logx.From(ctx).Debug("rsvp.unknown_poll", "poll_id", poll.ID)
			return nil
		}
		return fmt.Errorf("find rsvp round: %w", err)
	}
	logx.From(ctx).Debug("rsvp.poll_update", "poll_id", poll.ID, "is_closed", poll.IsClosed)
	return nil
}

// handlePollAnswer применяет голос только для известного открытого раунда и
// только к пользовательской отметке, пришедшей в проверенном update.
func (s *Service) handlePollAnswer(ctx context.Context, answer *models.PollAnswer) error {
	if answer == nil {
		return nil
	}
	if answer.User == nil {
		logx.From(ctx).Debug("rsvp.answer_without_user", "poll_id", answer.PollID)
		return nil
	}
	round, err := s.store.RSVPRoundByPollID(ctx, answer.PollID)
	if err != nil {
		if store.ErrNoRows(err) {
			logx.From(ctx).Debug("rsvp.unknown_poll", "poll_id", answer.PollID)
			return nil
		}
		return fmt.Errorf("find rsvp round: %w", err)
	}
	if round.State != "open" {
		logx.From(ctx).Debug("rsvp.answer_ignored", "poll_id", answer.PollID, "state", round.State)
		return nil
	}
	now := s.now().Unix()
	if now >= round.DeadlineAt {
		logx.From(ctx).Debug("rsvp.answer_after_deadline", "poll_id", answer.PollID)
		return nil
	}

	state := ""
	switch {
	case len(answer.OptionIDs) == 0:
		state = "withdrawn"
	case len(answer.OptionIDs) == 1 && answer.OptionIDs[0] == rsvpPollYes:
		state = "yes"
	case len(answer.OptionIDs) == 1 && answer.OptionIDs[0] == rsvpPollNo:
		state = "no"
	default:
		logx.From(ctx).Debug("rsvp.answer_invalid_options", "poll_id", answer.PollID, "options", answer.OptionIDs)
		return nil
	}

	user := *answer.User
	if err := s.store.SaveUser(ctx, s.clubUser(user)); err != nil {
		return fmt.Errorf("save user: %w", err)
	}
	updateID, _ := updateIDFromContext(ctx)
	changed, err := s.store.ApplyPollAnswer(ctx, round.ID, user.ID, state, actorFromUser(user).Name, updateID, now, store.AuditEntry{})
	if err != nil {
		if errors.Is(err, store.ErrRSVPRoundClosed) {
			logx.From(ctx).Debug("rsvp.answer_round_closed", "round_id", round.ID)
			return nil
		}
		return fmt.Errorf("apply poll answer: %w", err)
	}
	if changed {
		logx.From(ctx).Info("rsvp.answer_applied", "round_id", round.ID, "user_id", user.ID, "state", state)
	}
	return nil
}

// scheduleRSVPForMeeting создаёт раунд и задачи публикации/закрытия, если до
// встречи остаётся не меньше настроенного срока публикации.
func (s *Service) scheduleRSVPForMeeting(ctx context.Context, m store.Meeting, who actor) (store.RSVPRound, bool, error) {
	if m.Status != "scheduled" {
		return store.RSVPRound{}, false, nil
	}
	now := s.now()
	lead, err := s.secondsSetting(ctx, "rsvp.lead_seconds", defaultRSVPLeadSeconds)
	if err != nil {
		return store.RSVPRound{}, false, err
	}
	deadlineLead, err := s.secondsSetting(ctx, "rsvp.deadline_seconds", defaultRSVPDeadlineSeconds)
	if err != nil {
		return store.RSVPRound{}, false, err
	}
	if m.StartsAt-now.Unix() < lead {
		logx.From(ctx).Debug("rsvp.round_not_needed", "meeting_id", m.ID, "starts_at", m.StartsAt)
		return store.RSVPRound{}, false, nil
	}
	// Не создавать новое расписание, пока не подтверждена остановка Telegram-
	// опроса ранее остановленного раунда: иначе два опроса будут активны.
	pendingClose, err := s.store.PendingRoundClosure(ctx, m.ID)
	if err != nil {
		return store.RSVPRound{}, false, err
	}
	if pendingClose {
		logx.From(ctx).Debug("rsvp.round_waiting_for_close", "meeting_id", m.ID)
		return store.RSVPRound{}, false, nil
	}
	if latest, err := s.store.LatestRSVPRound(ctx, m.ID); err == nil {
		if latest.State == "scheduled" || latest.State == "open" {
			if latest.StartsAt == m.StartsAt {
				return latest, false, nil
			}
			// Окно сбоя между изменением встречи и пересчётом: старый
			// раунд должен быть остановлен, а не продолжать действовать.
			if err := s.stopRSVPForMeeting(ctx, m.ID, "rescheduled", who); err != nil {
				return store.RSVPRound{}, false, err
			}
			// Для опубликованного опроса новый раунд появится только после
			// подтверждённой остановки старого.
			pendingClose, err := s.store.PendingRoundClosure(ctx, m.ID)
			if err != nil {
				return store.RSVPRound{}, false, err
			}
			if pendingClose {
				return store.RSVPRound{}, false, nil
			}
		}
	} else if !store.ErrNoRows(err) {
		return store.RSVPRound{}, false, err
	}

	start := meetingStart(m)
	place := m.Place
	if strings.TrimSpace(place) == "" {
		place = texts.DefaultPlace
	}
	round := store.RSVPRound{
		MeetingID:  m.ID,
		StartsAt:   m.StartsAt,
		LocalDate:  start.Format("2006-01-02"),
		LocalTime:  start.Format("15:04"),
		TZ:         texts.Location().String(),
		Place:      place,
		PublishAt:  m.StartsAt - lead,
		DeadlineAt: m.StartsAt - deadlineLead,
	}
	audit := auditEntry(who, "rsvp.round_created", "rsvp_round", 0, map[string]any{
		"meeting_id":  m.ID,
		"starts_at":   m.StartsAt,
		"publish_at":  round.PublishAt,
		"deadline_at": round.DeadlineAt,
	})
	if who.ID == 0 {
		audit.ActorType = "system"
	}
	created, err := s.store.CreateRSVPRound(ctx, round, audit)
	if err != nil {
		return store.RSVPRound{}, false, err
	}
	logx.From(ctx).Info("rsvp.round_created", "meeting_id", m.ID, "round_id", created.ID, "publish_at", created.PublishAt)
	return created, true, nil
}

// stopRSVPForMeeting останавливает активный раунд и оставляет остановку его
// Telegram-опроса восстанавливаемым действием rsvp_close.
func (s *Service) stopRSVPForMeeting(ctx context.Context, meetingID int64, reason string, who actor) error {
	stopped, err := s.store.StopActiveRounds(ctx, meetingID, reason, s.now().Unix(), auditEntry(who, "rsvp.round_stopped", "rsvp_round", 0, map[string]any{
		"meeting_id": meetingID,
		"reason":     reason,
	}))
	if err != nil {
		return err
	}
	for _, round := range stopped {
		logx.From(ctx).Info("rsvp.round_stopped", "round_id", round.ID, "meeting_id", meetingID, "reason", reason)
	}
	return nil
}

// recalcRSVPForMeeting останавливает прежний раунд и создаёт новый по новой дате.
func (s *Service) recalcRSVPForMeeting(ctx context.Context, m store.Meeting, who actor, reason string) error {
	if err := s.stopRSVPForMeeting(ctx, m.ID, reason, who); err != nil {
		return err
	}
	_, _, err := s.scheduleRSVPForMeeting(ctx, m, who)
	return err
}

func (s *Service) secondsSetting(ctx context.Context, key string, fallback int64) (int64, error) {
	raw, err := s.setting(ctx, key, strconv.FormatInt(fallback, 10))
	if err != nil {
		return 0, err
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value < 0 {
		return 0, fmt.Errorf("parse %s: %q", key, raw)
	}
	return value, nil
}

// notifyFailure записывает сбой, уведомляет настроенных адресатов и возвращает
// идентификатор записи error_entry.
func (s *Service) notifyFailure(ctx context.Context, operation string, err error, attempts int64, recovery string, attrs ...any) int64 {
	attrs = append(attrs, "attempts", attempts, "recovery_state", recovery)
	id := logx.Fail(ctx, s.store, operation, err, attrs...)
	recipients, recErr := s.store.ErrorNotificationRecipients(ctx)
	if recErr != nil {
		logx.Error(ctx, "rsvp.notification_recipients_failed", "error", recErr.Error())
		return id
	}
	if len(recipients) == 0 {
		logx.From(ctx).Debug("rsvp.notification_recipients_empty", "operation", operation)
		return id
	}
	out, renderErr := s.texts.Render(ctx, "error.notification", map[string]any{
		"Operation": operation,
		"Message":   err.Error(),
		"Context":   formatAttrs(attrs),
	})
	if renderErr != nil {
		logx.Error(ctx, "rsvp.notification_render_failed", "error", renderErr.Error())
		return id
	}
	for _, chatID := range recipients {
		if _, sendErr := s.tg.SendMessage(ctx, chatID, out.Text, telegram.Markup{}); sendErr != nil {
			logx.Error(ctx, "rsvp.notification_failed", "chat_id", chatID, "error", sendErr.Error())
		}
	}
	return id
}

func formatAttrs(attrs []any) string {
	var parts []string
	for i := 0; i+1 < len(attrs); i += 2 {
		key, ok := attrs[i].(string)
		if !ok {
			continue
		}
		parts = append(parts, fmt.Sprintf("%s=%v", key, attrs[i+1]))
	}
	return strings.Join(parts, ", ")
}

// rsvpCorrectionStarted не разрешает административную коррекцию до начала встречи.
func (s *Service) rsvpCorrectionStarted(ctx context.Context, chatID, meetingID int64) bool {
	meeting, err := s.store.Meeting(ctx, meetingID)
	if err != nil {
		if store.ErrNoRows(err) {
			s.sendKey(ctx, chatID, "bot.rsvp.not_found", nil, telegram.Markup{})
			return false
		}
		s.failDB(ctx, "meeting", err)
		s.sendCommonErrorCause(ctx, chatID, err)
		return false
	}
	if s.now().Unix() < meeting.StartsAt {
		s.sendKey(ctx, chatID, "bot.rsvp.too_early", nil, telegram.Markup{})
		return false
	}
	return true
}

// sendRSVPList показывает актуальные отметки «Буду» встречи.
func (s *Service) sendRSVPList(ctx context.Context, chatID, meetingID int64) error {
	round, err := s.store.LatestRSVPRound(ctx, meetingID)
	if err != nil {
		if store.ErrNoRows(err) {
			s.sendKey(ctx, chatID, "bot.rsvp.not_found", nil, telegram.Markup{})
			return nil
		}
		return fmt.Errorf("load latest rsvp round: %w", err)
	}
	if round.State != "open" && round.State != "closed" {
		s.sendKey(ctx, chatID, "bot.rsvp.not_found", nil, telegram.Markup{})
		return nil
	}
	if !s.rsvpCorrectionStarted(ctx, chatID, meetingID) {
		return nil
	}
	marks, err := s.store.AttendanceMarkList(ctx, round.ID, "yes")
	if err != nil {
		return fmt.Errorf("load attendance marks: %w", err)
	}
	start := time.Unix(round.StartsAt, 0).In(texts.Location())
	heading, ok := s.render(ctx, "bot.rsvp.list", map[string]any{
		"Date":  texts.Date(start),
		"Count": len(marks),
	})
	if !ok {
		return nil
	}
	var rows [][]telegram.Button
	for _, mark := range marks {
		name, username := markName(mark)
		label, ok := s.render(ctx, "bot.rsvp.list_item", map[string]any{
			"Name":     name,
			"Username": username,
		})
		if !ok {
			return nil
		}
		rows = append(rows, []telegram.Button{{
			Text: truncate(label.Text, 60),
			Data: fmt.Sprintf("%s%d:%d", cbRSVPRemove, round.ID, mark.UserTGID),
		}})
	}
	back, ok := s.button(ctx, "bot.btn.back")
	if ok {
		rows = append(rows, []telegram.Button{{Text: back, Data: fmt.Sprintf(cbRSVPBack+"%d", meetingID)}})
	}
	text := heading.Text
	if len(marks) == 0 {
		empty, ok := s.render(ctx, "bot.rsvp.empty", nil)
		if !ok {
			return nil
		}
		text = text + "\n\n" + empty.Text
	}
	if _, err := s.tg.SendMessage(ctx, chatID, text, telegram.Markup{Inline: &telegram.InlineKeyboard{Rows: rows}}); err != nil {
		return fmt.Errorf("send rsvp list: %w", err)
	}
	return nil
}

// confirmRemoveRSVPMark показывает подтверждение снятия отметки.
func (s *Service) confirmRemoveRSVPMark(ctx context.Context, chatID, roundID, userID int64) error {
	round, err := s.store.RSVPRound(ctx, roundID)
	if err != nil {
		if store.ErrNoRows(err) {
			s.sendKey(ctx, chatID, "bot.rsvp.not_found", nil, telegram.Markup{})
			return nil
		}
		return fmt.Errorf("load rsvp round: %w", err)
	}
	if !s.rsvpCorrectionStarted(ctx, chatID, round.MeetingID) {
		return nil
	}
	marks, err := s.store.AttendanceMarkList(ctx, roundID, "yes")
	if err != nil {
		return fmt.Errorf("load attendance marks: %w", err)
	}
	name := ""
	for _, mark := range marks {
		if mark.UserTGID == userID {
			name, _ = markName(mark)
			break
		}
	}
	if name == "" {
		s.sendKey(ctx, chatID, "bot.rsvp.remove_denied", nil, telegram.Markup{})
		return nil
	}
	heading, ok := s.render(ctx, "bot.rsvp.confirm", map[string]any{"Name": name})
	if !ok {
		return nil
	}
	yes, ok := s.button(ctx, "bot.btn.yes")
	if !ok {
		return nil
	}
	no, ok := s.button(ctx, "bot.btn.no")
	if !ok {
		return nil
	}
	rows := [][]telegram.Button{
		{{Text: yes, Data: fmt.Sprintf("%s%d:%d", cbRSVPRemoveYes, roundID, userID)}},
		{{Text: no, Data: fmt.Sprintf(cbRSVPList+"%d", round.MeetingID)}},
	}
	if _, err := s.tg.SendMessage(ctx, chatID, heading.Text, telegram.Markup{Inline: &telegram.InlineKeyboard{Rows: rows}}); err != nil {
		return fmt.Errorf("send rsvp confirmation: %w", err)
	}
	return nil
}

// removeRSVPMark снимает отметку «Буду» и показывает обновлённый список.
func (s *Service) removeRSVPMark(ctx context.Context, user models.User, roundID, targetID int64) error {
	who := actorFromUser(user)
	changed, err := s.store.AdminRemoveMark(ctx, roundID, targetID, s.now().Unix(), auditEntry(who, "rsvp.mark_removed", "rsvp_round", roundID, map[string]any{
		"user_tg_id": targetID,
	}))
	if err != nil {
		switch {
		case errors.Is(err, store.ErrRSVPNotYes):
			s.sendKey(ctx, user.ID, "bot.rsvp.remove_denied", nil, telegram.Markup{})
			return nil
		case errors.Is(err, store.ErrRSVPRoundClosed):
			s.sendKey(ctx, user.ID, "bot.rsvp.remove_denied", nil, telegram.Markup{})
			return nil
		case errors.Is(err, store.ErrRSVPTooEarly):
			s.sendKey(ctx, user.ID, "bot.rsvp.too_early", nil, telegram.Markup{})
			return nil
		default:
			return fmt.Errorf("remove attendance mark: %w", err)
		}
	}
	round, err := s.store.RSVPRound(ctx, roundID)
	if err != nil {
		return fmt.Errorf("load rsvp round: %w", err)
	}
	name := fmt.Sprintf("%d", targetID)
	if marks, err := s.store.AttendanceMarkList(ctx, roundID, ""); err == nil {
		for _, mark := range marks {
			if mark.UserTGID == targetID {
				name, _ = markName(mark)
				break
			}
		}
	}
	if changed {
		logx.From(ctx).Info("rsvp.mark_removed", "round_id", roundID, "user_id", targetID, "admin_id", who.ID)
		if removed, ok := s.render(ctx, "bot.rsvp.removed", map[string]any{"Name": name}); ok {
			if _, err := s.tg.SendMessage(ctx, user.ID, removed.Text, telegram.Markup{}); err != nil {
				s.failTelegram(ctx, "send_rsvp_removed", err)
			}
		}
	}
	return s.sendRSVPList(ctx, user.ID, round.MeetingID)
}

func markName(mark store.AttendanceMarkView) (string, string) {
	name := strings.TrimSpace(mark.FirstName + " " + mark.LastName)
	if name == "" {
		name = mark.Username
	}
	if name == "" {
		name = fmt.Sprintf("%d", mark.UserTGID)
	}
	return name, mark.Username
}
