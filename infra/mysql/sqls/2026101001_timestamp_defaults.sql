-- 时间由 MySQL 生成；连接会话时区固定为 UTC（见 store.Open），与驱动 loc=UTC 一致。

-- +goose Up
ALTER TABLE users
  MODIFY created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3);

-- updated_at 只表示进度保存时间，点开不应刷新它，所以不加 ON UPDATE，由 SQL 显式更新。
ALTER TABLE playback
  MODIFY first_opened_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  MODIFY last_opened_at  DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  MODIFY updated_at      DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3);

-- +goose Down
ALTER TABLE playback
  MODIFY first_opened_at DATETIME(3) NOT NULL,
  MODIFY last_opened_at  DATETIME(3) NOT NULL,
  MODIFY updated_at      DATETIME(3) NOT NULL;

ALTER TABLE users
  MODIFY created_at DATETIME(3) NOT NULL;
