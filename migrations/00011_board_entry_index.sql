-- +goose NO TRANSACTION
-- +goose Up
CREATE INDEX CONCURRENTLY idx_kanban_board_entry
    ON kanban_board (kanban_project_id, position) INCLUDE (id)
    WHERE deleted_at IS NULL;

-- +goose Down
DROP INDEX CONCURRENTLY idx_kanban_board_entry;
