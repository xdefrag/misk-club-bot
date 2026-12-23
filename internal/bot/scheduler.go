package bot

import (
	"context"
	"errors"
	"time"

	"misk-club-bot/internal/logx"
	"misk-club-bot/internal/store"
	"misk-club-bot/internal/telegram"
	"misk-club-bot/internal/texts"
)

const (
	// schedulerInterval — период проверки просроченных действий.
	schedulerInterval = 30 * time.Second
	// schedulerBatch — максимум действий за один тик.
	schedulerBatch = 50
	// backgroundActionTimeout — сколько времени даётся уже взятой работе
	// после отмены контекста остановки, чтобы она завершилась и записала результат.
	backgroundActionTimeout = 60 * time.Second
	// updateRetention — срок хранения обработанных обновлений Telegram.
	updateRetention = 30 * 24 * time.Hour
	// errorRetention — срок хранения записей журнала ошибок.
	errorRetention = 90 * 24 * time.Hour
	// pruneInterval — очистка технических журналов выполняется не чаще раза в сутки.
	pruneInterval = 24 * time.Hour
)

// RunScheduler запускает фоновую обработку отложенных действий и переживает
// перезапуск: прерванные отправки не повторяются автоматически.
func (s *Service) RunScheduler(ctx context.Context) {
	s.RunSchedulerOnce(ctx)

	ticker := time.NewTicker(schedulerInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.RunSchedulerOnce(ctx)
		}
	}
}

// RunSchedulerOnce выполняет один полный проход планировщика: сверку раундов,
// создание расписаний, очистку журналов и запуск просроченных действий.
func (s *Service) RunSchedulerOnce(ctx context.Context) {
	s.telegramGate.Lock()
	defer s.telegramGate.Unlock()
	if ctx.Err() != nil {
		return
	}
	s.reconcileRSVPRounds(ctx)
	if ctx.Err() != nil {
		return
	}
	s.ensureUpcomingRounds(ctx)
	if ctx.Err() != nil {
		return
	}
	s.recoverInterruptedActions(ctx)
	if ctx.Err() != nil {
		return
	}
	s.pruneHistory(ctx)
	if ctx.Err() != nil {
		return
	}
	s.RunDueActions(ctx)
}

// failBackground записывает фоновый сбой, не считая отмену контекста при
// остановке процесса ошибкой.
func (s *Service) failBackground(ctx context.Context, operation string, err error, attrs ...any) {
	if canceledDuringShutdown(ctx, err) {
		logx.From(ctx).Debug("scheduler.suppressed_canceled", "operation", operation)
		return
	}
	logx.Fail(ctx, s.store, operation, err, attrs...)
}

// pruneHistory удаляет устаревшие обновления и записи журнала ошибок
// не чаще раза в сутки; первый вызов при старте выполняется сразу.
func (s *Service) pruneHistory(ctx context.Context) {
	now := s.now()
	if !s.lastPrune.IsZero() && now.Sub(s.lastPrune) < pruneInterval {
		return
	}
	s.lastPrune = now
	updates, err := s.store.PruneUpdates(ctx, now.Add(-updateRetention).Unix())
	if err != nil {
		s.failBackground(ctx, "database.cleanup_failed", err, "table", "inbound_update")
		if ctx.Err() != nil {
			return
		}
	}
	errorsCount, err := s.store.PruneErrors(ctx, now.Add(-errorRetention).Unix())
	if err != nil {
		s.failBackground(ctx, "database.cleanup_failed", err, "table", "error_entry")
		if ctx.Err() != nil {
			return
		}
	}
	if updates > 0 || errorsCount > 0 {
		logx.From(ctx).Info("database.pruned", "updates", updates, "errors", errorsCount)
	}
}

// reconcileRSVPRounds останавливает раунды отменённых встреч и раунды,
// расписание которых разошлось с встречей после сбоя между операциями.
func (s *Service) reconcileRSVPRounds(ctx context.Context) {
	rounds, err := s.store.ActiveRSVPRounds(ctx)
	if err != nil {
		s.failBackground(ctx, "rsvp.reconcile_rounds_failed", err, "attempts", 0, "recovery_state", "next_tick")
		return
	}
	for _, round := range rounds {
		if ctx.Err() != nil {
			return
		}
		meeting, err := s.store.Meeting(ctx, round.MeetingID)
		if err != nil {
			s.failBackground(ctx, "rsvp.reconcile_meeting_failed", err, "round_id", round.ID, "attempts", 0, "recovery_state", "next_tick")
			if ctx.Err() != nil {
				return
			}
			continue
		}
		reason := ""
		switch {
		case meeting.Status == "cancelled":
			reason = "cancelled"
		case meeting.StartsAt != round.StartsAt:
			reason = "rescheduled"
		}
		if reason == "" {
			continue
		}
		stopErr := s.stopRSVPForMeeting(ctx, meeting.ID, reason, actor{Name: "system"})
		if stopErr != nil {
			s.notifyFailure(ctx, "rsvp.reconcile_stop_round", stopErr, 0, "scheduler_error", "meeting_id", meeting.ID, "round_id", round.ID)
			if ctx.Err() != nil {
				return
			}
			continue
		}
		logx.From(ctx).Info("rsvp.round_reconciled", "meeting_id", meeting.ID, "round_id", round.ID, "reason", reason)
	}
}

// ensureUpcomingRounds создаёт расписание для подходящих предстоящих встреч,
// которые появились до миграции или были пропущены при создании.
func (s *Service) ensureUpcomingRounds(ctx context.Context) {
	meetings, err := s.store.UpcomingScheduled(ctx, s.now().Unix())
	if err != nil {
		s.failBackground(ctx, "rsvp.upcoming_meetings_failed", err)
		return
	}
	for _, meeting := range meetings {
		if ctx.Err() != nil {
			return
		}
		round, created, err := s.scheduleRSVPForMeeting(ctx, meeting, actor{Name: "system"})
		if err != nil {
			s.notifyFailure(ctx, "rsvp.schedule_round", err, 0, "scheduler_error", "meeting_id", meeting.ID)
			if ctx.Err() != nil {
				return
			}
			continue
		}
		if created {
			logx.From(ctx).Info("rsvp.round_created", "meeting_id", meeting.ID, "round_id", round.ID)
		}
	}
}

// recoverInterruptedActions помечает действия, прерванные остановкой процесса,
// как требующие внимания: результат внешнего вызова неизвестен.
func (s *Service) recoverInterruptedActions(ctx context.Context) {
	actions, err := s.store.InterruptedActions(ctx)
	if err != nil {
		s.failBackground(ctx, "rsvp.recover_actions_failed", err, "attempts", 0, "recovery_state", "startup_retry")
		return
	}
	now := s.now().Unix()
	for _, action := range actions {
		if ctx.Err() != nil {
			return
		}
		if action.Kind == "rsvp_close" {
			// Закрытие идемпотентно: повторная остановка уже закрытого опроса
			// безопасна, поэтому действие возвращается в очередь.
			if finishErr := s.store.FinishScheduledAction(ctx, action.ID, "scheduled", 0, now); finishErr != nil {
				s.failBackground(ctx, "rsvp.finish_action_failed", finishErr, "action_id", action.ID, "attempts", action.Attempts, "recovery_state", "manual_review")
			}
			continue
		}
		errID := s.notifyFailure(ctx, "rsvp.action_interrupted",
			errors.New("background action was interrupted; verify the Telegram state before retrying"),
			action.Attempts, "manual_review", "action_id", action.ID, "kind", action.Kind, "round_id", action.RoundID.Int64)
		if ctx.Err() != nil {
			return
		}
		if finishErr := s.store.FinishScheduledAction(ctx, action.ID, "needs_attention", errID, now); finishErr != nil {
			s.failBackground(ctx, "rsvp.finish_action_failed", finishErr, "action_id", action.ID, "attempts", action.Attempts, "recovery_state", "manual_review")
		}
	}
}

// RunDueActions выполняет все действия, время которых наступило.
func (s *Service) RunDueActions(ctx context.Context) {
	actions, err := s.store.DueScheduledActions(ctx, s.now().Unix(), schedulerBatch)
	if err != nil {
		s.failBackground(ctx, "rsvp.due_actions_failed", err, "attempts", 0, "recovery_state", "next_tick")
		return
	}
	for _, action := range actions {
		if ctx.Err() != nil {
			// Остановка процесса: не начатые действия остаются scheduled.
			return
		}
		runErr := s.runScheduledAction(ctx, action)
		if runErr != nil {
			s.failBackground(ctx, "rsvp.action_failed", runErr, "action_id", action.ID, "kind", action.Kind, "attempts", action.Attempts+1, "recovery_state", "manual_review")
		}
	}
}

func (s *Service) runScheduledAction(ctx context.Context, action store.ScheduledAction) error {
	now := s.now().Unix()
	claimed, err := s.store.ClaimScheduledAction(ctx, action.ID, now)
	if err != nil {
		return err
	}
	if !claimed {
		return nil
	}
	// Действие уже взято в работу: отмена контекста остановки не должна
	// обрывать отправку или запись результата. Собственный таймаут ограничивает
	// время завершения.
	actionCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), backgroundActionTimeout)
	defer cancel()
	switch action.Kind {
	case "rsvp_publish":
		return s.runPublishAction(actionCtx, action, now)
	case "rsvp_close":
		return s.runCloseAction(actionCtx, action, now)
	default:
		return s.store.FinishScheduledAction(actionCtx, action.ID, "cancelled", 0, now)
	}
}

func (s *Service) runPublishAction(ctx context.Context, action store.ScheduledAction, now int64) error {
	if !action.RoundID.Valid {
		return s.store.FinishScheduledAction(ctx, action.ID, "cancelled", 0, now)
	}
	round, err := s.store.RSVPRound(ctx, action.RoundID.Int64)
	if err != nil {
		if store.ErrNoRows(err) {
			return s.store.FinishScheduledAction(ctx, action.ID, "cancelled", 0, now)
		}
		return err
	}
	if round.State != "scheduled" {
		return s.store.FinishScheduledAction(ctx, action.ID, "cancelled", 0, now)
	}
	meeting, err := s.store.Meeting(ctx, round.MeetingID)
	if err != nil {
		return err
	}
	if meeting.Status != "scheduled" {
		return s.store.FinishScheduledAction(ctx, action.ID, "cancelled", 0, now)
	}
	if now >= round.DeadlineAt {
		if err := s.store.MarkRoundSkipped(ctx, round.ID, "deadline_passed", now, s.systemAudit("rsvp.round_skipped", round.ID)); err != nil {
			return err
		}
		logx.From(ctx).Info("rsvp.round_skipped", "round_id", round.ID, "reason", "deadline_passed")
		return s.store.FinishScheduledAction(ctx, action.ID, "skipped", 0, now)
	}

	question, ok := s.render(ctx, "rsvp.poll.question", map[string]any{
		"Date":  texts.Date(time.Unix(round.StartsAt, 0).In(texts.Location())),
		"Time":  round.LocalTime,
		"Place": round.Place,
	})
	if !ok {
		errID := s.notifyFailure(ctx, "rsvp.poll_render", errors.New("poll question template is not available"),
			action.Attempts+1, "manual_review", "round_id", round.ID, "action_id", action.ID)
		return s.store.FinishScheduledAction(ctx, action.ID, "needs_attention", errID, now)
	}
	yes, ok := s.button(ctx, "rsvp.poll.yes")
	if !ok {
		errID := s.notifyFailure(ctx, "rsvp.poll_render", errors.New("poll yes option template is not available"),
			action.Attempts+1, "manual_review", "round_id", round.ID, "action_id", action.ID)
		return s.store.FinishScheduledAction(ctx, action.ID, "needs_attention", errID, now)
	}
	no, ok := s.button(ctx, "rsvp.poll.no")
	if !ok {
		errID := s.notifyFailure(ctx, "rsvp.poll_render", errors.New("poll no option template is not available"),
			action.Attempts+1, "manual_review", "round_id", round.ID, "action_id", action.ID)
		return s.store.FinishScheduledAction(ctx, action.ID, "needs_attention", errID, now)
	}

	sent, err := s.tg.SendPoll(ctx, s.clubChatID, question.Text, []string{yes, no})
	if err != nil {
		errID := s.notifyFailure(ctx, "rsvp.publish_poll", err, action.Attempts+1, "manual_review", "round_id", round.ID, "action_id", action.ID)
		return s.store.FinishScheduledAction(ctx, action.ID, "needs_attention", errID, now)
	}
	if sent.PollID == "" {
		errID := s.notifyFailure(ctx, "rsvp.publish_poll", errors.New("telegram returned empty poll id"),
			action.Attempts+1, "manual_review", "round_id", round.ID, "action_id", action.ID)
		return s.store.FinishScheduledAction(ctx, action.ID, "needs_attention", errID, now)
	}
	audit := s.systemAudit("rsvp.poll_published", round.ID)
	audit.Details = `{"poll_saved":true}`
	if err := s.store.CompletePollPublication(ctx, round.ID, sent.PollID, s.clubChatID, sent.ID, action.ID, now, audit); err != nil {
		// Telegram уже опубликовал опрос: повторная отправка запрещена, пока
		// локальный результат не подтверждён оператором.
		errID := s.notifyFailure(ctx, "rsvp.save_poll_ids", err, action.Attempts+1, "manual_review",
			"round_id", round.ID, "action_id", action.ID,
			"chat_id", s.clubChatID, "poll_id", sent.PollID, "message_id", sent.ID)
		if finishErr := s.store.FinishScheduledAction(ctx, action.ID, "needs_attention", errID, now); finishErr != nil {
			// База недоступна: действие остаётся running и при следующем
			// запуске будет переведено в needs_attention без повторной отправки.
			return finishErr
		}
		return nil
	}
	logx.From(ctx).Info("rsvp.poll_published", "round_id", round.ID, "message_id", sent.ID)

	if err := s.tg.PinChatMessage(ctx, s.clubChatID, sent.ID); err != nil {
		s.notifyFailure(ctx, "rsvp.pin_poll", err, action.Attempts+1, "poll_open_pin_failed", "round_id", round.ID)
	} else {
		logx.From(ctx).Info("rsvp.poll_pinned", "round_id", round.ID, "message_id", sent.ID)
	}
	return nil
}

func (s *Service) runCloseAction(ctx context.Context, action store.ScheduledAction, now int64) error {
	if !action.RoundID.Valid {
		return s.store.FinishScheduledAction(ctx, action.ID, "cancelled", 0, now)
	}
	round, err := s.store.RSVPRound(ctx, action.RoundID.Int64)
	if err != nil {
		if store.ErrNoRows(err) {
			return s.store.FinishScheduledAction(ctx, action.ID, "cancelled", 0, now)
		}
		return err
	}
	switch round.State {
	case "closed", "stopped":
	case "open":
	default:
		return s.store.FinishScheduledAction(ctx, action.ID, "cancelled", 0, now)
	}
	switch {
	case round.ChatID == 0 || round.MessageID == 0:
	case s.foreignPoll(round):
		// Раунд закрывается только в локальной базе: чужой опрос закроет прод.
		logx.From(ctx).Info("rsvp.foreign_poll_skipped", "round_id", round.ID, "chat_id", round.ChatID)
	default:
		if err := s.tg.StopPoll(ctx, round.ChatID, round.MessageID); err != nil && !telegram.IsPollClosed(err) {
			attempts := action.Attempts + 1
			errID := s.notifyFailure(ctx, "rsvp.close_poll", err, attempts, "stop_poll_retry", "round_id", round.ID, "action_id", action.ID)
			// Раунд не переводится в closed: успех не подтверждён. Для
			// переноса/отмены он уже stopped, для дедлайна остаётся open,
			// но поздние голоса отсекает проверка deadline_at.
			return s.store.RequeueScheduledAction(ctx, action.ID, now+stopPollRetryDelay(attempts), errID, now)
		}
		logx.From(ctx).Info("rsvp.poll_stopped", "round_id", round.ID)
	}
	if round.State == "open" {
		if _, err := s.store.CloseRound(ctx, round.ID, "deadline", now, s.systemAudit("rsvp.round_closed", round.ID)); err != nil {
			// Telegram уже закрыт: локальный сбой не должен оставлять действие
			// в running до перезапуска процесса. Повтор безопасен, потому что
			// уже закрытый опрос распознаётся как успех.
			return s.requeueCloseAfterLocalError(ctx, action, "rsvp.close_round", err, now)
		}
	}
	if err := s.store.FinishScheduledAction(ctx, action.ID, "done", 0, now); err != nil {
		return s.requeueCloseAfterLocalError(ctx, action, "rsvp.finish_close_action", err, now)
	}
	logx.From(ctx).Info("rsvp.round_closed", "round_id", round.ID)
	if round.State == "stopped" {
		// После подтверждённой остановки старого опроса перечитываем встречу и
		// строим расписание от её актуального состояния.
		meeting, err := s.store.Meeting(ctx, round.MeetingID)
		if err != nil {
			if store.ErrNoRows(err) {
				return nil
			}
			return err
		}
		if _, _, err := s.scheduleRSVPForMeeting(ctx, meeting, actor{Name: "system"}); err != nil {
			s.notifyFailure(ctx, "rsvp.reschedule_round", err, attemptsOf(action), "round_not_rescheduled", "meeting_id", meeting.ID)
		}
	}
	return nil
}

// foreignPoll сообщает, что опрос опубликован не этим экземпляром: база тестовой
// среды — снимок прода, и её раунды ссылаются на чат прода. На проде чужой чат
// означает ошибку конфигурации, поэтому там проверка среды отправки не обходится.
func (s *Service) foreignPoll(round store.RSVPRound) bool {
	return s.env == "test" && round.ChatID != s.clubChatID
}

// requeueCloseAfterLocalError возвращает действие закрытия в очередь, если
// внешний StopPoll уже успел выполниться, а локальная фиксация — нет.
func (s *Service) requeueCloseAfterLocalError(ctx context.Context, action store.ScheduledAction, operation string, cause error, now int64) error {
	attempts := action.Attempts + 1
	errID := s.notifyFailure(ctx, operation, cause, attempts, "close_local_persist_retry",
		"round_id", action.RoundID.Int64, "action_id", action.ID)
	if requeueErr := s.store.RequeueScheduledAction(ctx, action.ID, now+stopPollRetryDelay(attempts), errID, now); requeueErr != nil {
		// База недоступна и для постановки в очередь: действие остаётся
		// running и будет восстановлено при следующем запуске.
		return errors.Join(cause, requeueErr)
	}
	return cause
}

func attemptsOf(action store.ScheduledAction) int64 {
	return action.Attempts + 1
}

func (s *Service) systemAudit(action string, entityID int64) store.AuditEntry {
	return store.AuditEntry{
		Action:     action,
		EntityType: "rsvp_round",
		EntityID:   entityID,
		ActorType:  "system",
		Details:    "{}",
	}
}
