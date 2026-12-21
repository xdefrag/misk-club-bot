-- +goose Up
-- Технические журналы теперь очищаются планировщиком по срокам хранения.
DROP TRIGGER error_entry_no_delete;
DROP TRIGGER inbound_update_no_delete;
