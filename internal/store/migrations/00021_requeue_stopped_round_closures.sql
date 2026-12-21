-- +goose Up
-- Разовая миграция данных: действия закрытия остановленных раундов с
-- сохранённым Telegram-опросом, ошибочно оставленные в cancelled, возвращаются
-- в scheduled. Рантайм-восстановление было удалено из планировщика.
UPDATE scheduled_action
SET state = 'scheduled',
    run_at = unixepoch(),
    updated_at = unixepoch()
WHERE kind = 'rsvp_close'
  AND state = 'cancelled'
  AND round_id IN (
      SELECT id FROM rsvp_round
      WHERE state = 'stopped' AND chat_id <> 0 AND message_id <> 0
  );
