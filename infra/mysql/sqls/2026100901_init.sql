-- 保留 IF NOT EXISTS：0.1.0 时期由旧逻辑建好表的库，首次接入迁移时直接记为已执行。

-- +goose Up
CREATE TABLE IF NOT EXISTS users (
  id            BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  username      VARCHAR(32)  NOT NULL,
  password_hash VARCHAR(255) NOT NULL,
  created_at    DATETIME(3)  NOT NULL,
  UNIQUE KEY uk_username (username)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- path 用 utf8mb4_bin：文件名区分大小写，默认排序规则会把「A.mp4」和「a.mp4」当成同一行。
CREATE TABLE IF NOT EXISTS playback (
  user_id         BIGINT UNSIGNED NOT NULL,
  path            VARCHAR(512) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
  position_sec    DOUBLE NOT NULL DEFAULT 0,
  duration_sec    DOUBLE NOT NULL DEFAULT 0,
  open_count      INT UNSIGNED NOT NULL DEFAULT 0,
  first_opened_at DATETIME(3) NOT NULL,
  last_opened_at  DATETIME(3) NOT NULL,
  updated_at      DATETIME(3) NOT NULL,
  PRIMARY KEY (user_id, path),
  KEY idx_user_last_opened (user_id, last_opened_at),
  CONSTRAINT fk_playback_user FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- +goose Down
DROP TABLE IF EXISTS playback;
DROP TABLE IF EXISTS users;
