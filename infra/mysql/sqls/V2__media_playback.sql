CREATE TABLE media_info (
  id                  BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  video_collection_id BIGINT UNSIGNED NOT NULL,
  path                VARCHAR(512) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
  sha                 CHAR(40) NOT NULL,
  extension           VARCHAR(16) NULL,
  mime_codec          VARCHAR(1024) NULL,
  size                BIGINT NOT NULL,
  duration            DOUBLE NOT NULL,
  container           VARCHAR(256) NULL,
  fonts               JSON NOT NULL,
  ver_info            INT NOT NULL,
  ver_extract         INT NOT NULL,
  ver_keyframes       INT NOT NULL,
  created_at          DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at          DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id),
  UNIQUE KEY uk_media_info (video_collection_id, path),
  KEY idx_media_info_sha (sha),
  KEY idx_media_info_collection (video_collection_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE media_videos (
  media_info_id BIGINT UNSIGNED NOT NULL,
  idx           INT NOT NULL,
  title         VARCHAR(1024) NULL,
  language      VARCHAR(256) NULL,
  codec         VARCHAR(256) NOT NULL,
  mime_codec    VARCHAR(256) NULL,
  width         INT NOT NULL,
  height        INT NOT NULL,
  bitrate       INT NOT NULL,
  is_default    TINYINT(1) NOT NULL,
  keyframes     JSON NULL,
  created_at    DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at    DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (media_info_id, idx)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE media_audios (
  media_info_id BIGINT UNSIGNED NOT NULL,
  idx           INT NOT NULL,
  title         VARCHAR(1024) NULL,
  language      VARCHAR(256) NULL,
  codec         VARCHAR(256) NOT NULL,
  mime_codec    VARCHAR(256) NULL,
  channels      INT NOT NULL,
  bitrate       INT NOT NULL,
  is_default    TINYINT(1) NOT NULL,
  keyframes     JSON NULL,
  created_at    DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at    DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (media_info_id, idx)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE media_subtitles (
  media_info_id       BIGINT UNSIGNED NOT NULL,
  idx                 INT NOT NULL,
  title               VARCHAR(1024) NULL,
  language            VARCHAR(256) NULL,
  codec               VARCHAR(256) NOT NULL,
  extension           VARCHAR(16) NULL,
  is_default          TINYINT(1) NOT NULL,
  is_forced           TINYINT(1) NOT NULL,
  is_hearing_impaired TINYINT(1) NOT NULL,
  created_at          DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at          DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (media_info_id, idx)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE media_chapters (
  media_info_id BIGINT UNSIGNED NOT NULL,
  start_ms      INT NOT NULL,
  end_ms        INT NOT NULL,
  name          VARCHAR(1024) NOT NULL,
  type          VARCHAR(16) NOT NULL,
  created_at    DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at    DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (media_info_id, start_ms)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
