-- Очередь объектов на удаление из файлового хранилища. Ключ попадает сюда в той же
-- транзакции, что и удаление метаданных, поэтому сбой хранилища не оставляет
-- файлов-сирот: удаление повторяется, пока не завершится успешно.
CREATE TABLE object_deletions (
    object_key TEXT PRIMARY KEY,
    attempts   INT         NOT NULL DEFAULT 0,
    last_error TEXT        NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    next_try   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX object_deletions_next_try_idx ON object_deletions (next_try);
