SET NAMES utf8mb4;

INSERT INTO users (id, username, password_hash)
VALUES (
  1,
  'apollo_e2e_dev',
  '$argon2id$v=19$m=19456,t=2,p=1$zi6SkXV/BKvP0gAdzIbJhg$Vv8wSeFikk6B4oa7MvOgF75qnXLOBGnf2a4yHuQRNcM'
);

INSERT INTO playback (
  user_id,
  path,
  position_sec,
  duration_sec,
  open_count,
  first_opened_at,
  last_opened_at,
  updated_at
) VALUES
  (
    1,
    '电影/美剧/权力的游戏.S01E01.mp4',
    1500,
    3600,
    3,
    CURRENT_TIMESTAMP(3) - INTERVAL 7 DAY,
    CURRENT_TIMESTAMP(3) - INTERVAL 1 DAY,
    CURRENT_TIMESTAMP(3) - INTERVAL 1 DAY
  ),
  (
    1,
    '电影/科幻/星际穿越.2014.mp4',
    4800,
    10140,
    4,
    CURRENT_TIMESTAMP(3) - INTERVAL 14 DAY,
    CURRENT_TIMESTAMP(3) - INTERVAL 2 DAY,
    CURRENT_TIMESTAMP(3) - INTERVAL 2 DAY
  ),
  (
    1,
    '电影/美剧/苍穹浩瀚.S01E01.mp4',
    1800,
    3600,
    2,
    CURRENT_TIMESTAMP(3) - INTERVAL 10 DAY,
    CURRENT_TIMESTAMP(3) - INTERVAL 3 DAY,
    CURRENT_TIMESTAMP(3) - INTERVAL 3 DAY
  ),
  (
    1,
    '电影/历史/王冠.S01E01.mp4',
    1200,
    3600,
    2,
    CURRENT_TIMESTAMP(3) - INTERVAL 12 DAY,
    CURRENT_TIMESTAMP(3) - INTERVAL 4 DAY,
    CURRENT_TIMESTAMP(3) - INTERVAL 4 DAY
  ),
  (
    1,
    '电影/诺兰/蝙蝠侠黑暗骑士.2008.mp4',
    4200,
    9120,
    3,
    CURRENT_TIMESTAMP(3) - INTERVAL 20 DAY,
    CURRENT_TIMESTAMP(3) - INTERVAL 5 DAY,
    CURRENT_TIMESTAMP(3) - INTERVAL 5 DAY
  ),
  (
    1,
    '电影/宫崎骏/哈尔的移动城堡.2004.mp4',
    3000,
    7140,
    2,
    CURRENT_TIMESTAMP(3) - INTERVAL 16 DAY,
    CURRENT_TIMESTAMP(3) - INTERVAL 6 DAY,
    CURRENT_TIMESTAMP(3) - INTERVAL 6 DAY
  ),
  (
    1,
    '电影/美剧/无耻之徒.S01E01.mp4',
    3600,
    3600,
    2,
    CURRENT_TIMESTAMP(3) - INTERVAL 14 DAY,
    CURRENT_TIMESTAMP(3) - INTERVAL 7 DAY,
    CURRENT_TIMESTAMP(3) - INTERVAL 7 DAY
  ),
  (
    1,
    '电影/历史/奥本海默.2023.mp4',
    10800,
    10800,
    2,
    CURRENT_TIMESTAMP(3) - INTERVAL 30 DAY,
    CURRENT_TIMESTAMP(3) - INTERVAL 8 DAY,
    CURRENT_TIMESTAMP(3) - INTERVAL 8 DAY
  ),
  (
    1,
    '电影/宫崎骏/千与千寻.2001.mp4',
    7500,
    7500,
    2,
    CURRENT_TIMESTAMP(3) - INTERVAL 40 DAY,
    CURRENT_TIMESTAMP(3) - INTERVAL 9 DAY,
    CURRENT_TIMESTAMP(3) - INTERVAL 9 DAY
  ),
  (
    1,
    '电影/历史/兄弟连.S01E01.mp4',
    3600,
    3600,
    2,
    CURRENT_TIMESTAMP(3) - INTERVAL 20 DAY,
    CURRENT_TIMESTAMP(3) - INTERVAL 10 DAY,
    CURRENT_TIMESTAMP(3) - INTERVAL 10 DAY
  ),
  (
    1,
    '电影/诺兰/盗梦空间.2010.mp4',
    8880,
    8880,
    3,
    CURRENT_TIMESTAMP(3) - INTERVAL 60 DAY,
    CURRENT_TIMESTAMP(3) - INTERVAL 11 DAY,
    CURRENT_TIMESTAMP(3) - INTERVAL 11 DAY
  ),
  (
    1,
    '电影/科幻/黑客帝国.1999.mp4',
    8160,
    8160,
    2,
    CURRENT_TIMESTAMP(3) - INTERVAL 50 DAY,
    CURRENT_TIMESTAMP(3) - INTERVAL 12 DAY,
    CURRENT_TIMESTAMP(3) - INTERVAL 12 DAY
  ),
  (
    1,
    '电影/美剧/绝命毒师.S01E01.mp4',
    10,
    3600,
    1,
    CURRENT_TIMESTAMP(3) - INTERVAL 2 DAY,
    CURRENT_TIMESTAMP(3) - INTERVAL 2 DAY,
    CURRENT_TIMESTAMP(3) - INTERVAL 2 DAY
  ),
  (
    1,
    '电影/科幻/沙丘.2021.mp4',
    20,
    9360,
    1,
    CURRENT_TIMESTAMP(3) - INTERVAL 3 DAY,
    CURRENT_TIMESTAMP(3) - INTERVAL 3 DAY,
    CURRENT_TIMESTAMP(3) - INTERVAL 3 DAY
  ),
  (
    1,
    '电影/美剧/真探.S01E01.mp4',
    0,
    3600,
    1,
    CURRENT_TIMESTAMP(3) - INTERVAL 4 DAY,
    CURRENT_TIMESTAMP(3) - INTERVAL 4 DAY,
    CURRENT_TIMESTAMP(3) - INTERVAL 4 DAY
  ),
  (
    1,
    '电影/宫崎骏/风之谷.1984.mp4',
    15,
    7020,
    1,
    CURRENT_TIMESTAMP(3) - INTERVAL 5 DAY,
    CURRENT_TIMESTAMP(3) - INTERVAL 5 DAY,
    CURRENT_TIMESTAMP(3) - INTERVAL 5 DAY
  );
