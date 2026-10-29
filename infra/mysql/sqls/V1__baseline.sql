CREATE TABLE users (
  id            BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  username      VARCHAR(32)  NOT NULL,
  password_hash VARCHAR(255) NOT NULL,
  created_at    DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  UNIQUE KEY uk_username (username)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- collection_name、path 用二进制排序，确保大小写不同的名字互不冲突。
-- path 是 collection 内的相对路径。主键长度须低于 InnoDB 3072 字节。
CREATE TABLE video_view_history (
  user_id         BIGINT UNSIGNED NOT NULL,
  collection_name VARCHAR(128) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
  path            VARCHAR(512) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
  position_sec    DOUBLE NOT NULL DEFAULT 0,
  duration_sec    DOUBLE NOT NULL DEFAULT 0,
  created_at      DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at      DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (user_id, collection_name, path),
  KEY idx_user_updated (user_id, updated_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE chats (
  id         CHAR(36)        NOT NULL,
  user_id    BIGINT UNSIGNED NOT NULL,
  title      VARCHAR(80)     NOT NULL DEFAULT '',
  created_at DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  deleted_at DATETIME(3)         NULL,
  PRIMARY KEY (id),
  KEY idx_user_deleted_updated (user_id, deleted_at, updated_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE chat_messages (
  id             BIGINT UNSIGNED   NOT NULL AUTO_INCREMENT,
  parent_id      BIGINT UNSIGNED       NULL,
  user_id        BIGINT UNSIGNED   NOT NULL,
  chat_id        CHAR(36)          NOT NULL,
  format_version SMALLINT UNSIGNED NOT NULL DEFAULT 1,
  payload        JSON              NOT NULL,
  created_at     DATETIME(3)       NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  deleted_at     DATETIME(3)           NULL,
  PRIMARY KEY (id),
  KEY idx_user_chat_deleted_id (user_id, chat_id, deleted_at, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
