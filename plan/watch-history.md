# 观影记录

一张表：每个用户、每个点开过的视频一行，记下上次播到的时间位置。下次打开从这里继续，例如上次停在 5分44秒，下次就从 5分44秒开始。

电影是全局共享的，记录按用户隔开：A 停在 5分44秒不影响 B。用户身份见 `plan/user-system.md`，接口只认登录态里的 `user_id`，不接受客户端传用户 id。

推荐不另建表。生成对话上下文时读当前用户的记录，在内存里整理成一段文字塞进提示词。

## 播放记录表 playback

文件身份沿用列表里的 `path`，例如 `电影/星际穿越.mp4`。这是 `VideoPage` 点开文件后交给 `VideoPlayer` 的同一个字符串。主键 `(user_id, path)`，后来的播放覆盖这一行的位置，不按每次点击追加。

```sql
CREATE TABLE playback (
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
);
```

- `position_sec`：上次播放到的位置，单位秒。5分44秒记为 `344`。
- `duration_sec`：影片总时长，用来判断是中途停下还是已经看完。
- `path` 用 `utf8mb4_bin`，文件名区分大小写。最长 512 字节，超过的请求返回 400。
- 删除用户时，他的播放记录一起删除。

位置按秒保存，不存百分比，也不存「正在看 / 已看完」这类状态，读取时再算：

- 看完：剩余不足 30 秒，或 `position_sec / duration_sec >= 0.9`。下次从片头开始，表里的位置保留到下一次进度上报覆盖它。
- 点开未看：没看完，且位置不到 30 秒。
- 续播：没看完且位置不少于 5 秒时，从 `position_sec` 开始；否则从片头开始。没有记录的文件从片头开始。

文件被改名、移动或分类从配置里去掉后，旧 `path` 对不上。写入时不清理。推荐读表时丢掉当前片库里已经不存在的路径。

## 谁来写

播放位置由播放器上报。`/api/videos/stream` 的 Range 是字节区间，对不上时间轴。

都在 `VideoPlayer`：

1. **点开**。播放器挂载时 `POST /api/videos/history/open`。没有行就插入，已有行则 `open_count` 加 1 并更新 `last_opened_at`，位置不动。响应带回这一行和服务端算好的 `resumeSec`，播放器拿到元数据后跳到这个位置，并提示「已从 5:44 继续播放」，可以点「从头播放」。目录点击不写。
2. **进度**。续播位置生效之后才开始上报，避免片头的 0 秒覆盖掉上次的位置。播放中每 5 秒一次；暂停、结束、返回、页面隐藏时立刻再写一次。离开页面时用 `keepalive` 发送，关掉标签页也能送达。位置和上次上报相差不到 1 秒时跳过。请求体：

```json
{ "path": "电影/星际穿越.mp4", "positionSec": 344, "durationSec": 6120, "ended": false }
```

`ended: true` 时把位置写成总时长，表里留下的是片尾，而不是结束前几秒。服务端拒绝负数，拒绝 `durationSec <= 0`，拒绝位置大于总时长的 1.05 倍；略超总时长的位置截到总时长。

打开和进度接口都复用现有的目录解析和路径校验，并要求目标是已配置目录下真实存在的视频文件。校验失败返回 400，不写入。

## 接口

```
POST /api/videos/history/open       { "path" }
POST /api/videos/history/progress   { "path", "positionSec", "durationSec", "ended" }
GET  /api/videos/history?path=电影/星际穿越.mp4
GET  /api/videos/history
```

`GET` 带 `path` 返回这一行，没有记录返回 404；不带 `path` 返回当前用户最近打开的 500 行。返回的每一行都带 `resumeSec`。列表页这一期不展示进度。

## 提供给推荐

不建推荐表，也不把摘要落盘。电影推荐对话在片库清单之后追加当前用户的记录，只保留片库里仍然存在的文件，按最近打开从新到旧分三类：

```
当前用户的观影记录：
正在看：
- 电影/星际穿越.mp4  上次看到 5分44秒 / 共 1小时42分0秒  上次 2026-10-09
已看完：
- 电影/盗梦空间.mkv  上次 2026-10-09
点开未看：
- 电影/寄生虫.mp4  打开 1 次  上次 2026-10-09
```

系统提示词里写明规则：可以提醒用户续看「正在看」并说出位置；「已看完」的不再推荐，除非用户明确想重看或找类似的，可以据此判断口味；「点开未看」只说明有兴趣。每类条数上限：正在看 30、已看完 50、点开未看 20。读表失败时只记日志，推荐照常进行，只是不带观影记录。

## 代码位置

- `server/internal/history`：表的读写和看完、续播的判断。
- `server/internal/handler/history_handler.go`：三个接口和路径校验。
- `server/internal/handler/watch_context.go`：推荐提示词里的观影记录。
- `web/src/pages/VideoPlayer.tsx`：点开、续播、进度上报。
