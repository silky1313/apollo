-- 时间由 MySQL 生成。updated_at 没有 ON UPDATE，只在设置标题和读到 [DONE] 时显式更新。

-- +goose Up
CREATE TABLE chats (
  id         CHAR(36)        NOT NULL,
  user_id    BIGINT UNSIGNED NOT NULL,
  title      VARCHAR(80)     NOT NULL DEFAULT '',
  created_at DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id),
  KEY idx_user_updated (user_id, updated_at),
  CONSTRAINT fk_chats_user FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- +goose Down
DROP TABLE IF EXISTS chats;
