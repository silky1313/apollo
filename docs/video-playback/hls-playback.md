# HLS 点播流程

本文说明 HLS 点播的协议、浏览器请求顺序、FFmpeg 处理方式，以及 Apollo 统一使用 HLS 后的推荐设计。文中的 Apollo 接口与组件属于设计建议，当前代码尚未实现。

## 1. 目标

Apollo Web 播放统一使用 HLS，达到以下效果：

- 输入媒体最终转换为浏览器兼容格式。
- 根据源视频生成不高于原始分辨率的质量梯度。
- 支持手动清晰度切换和自动 ABR。
- 支持多音轨、字幕、HDR 处理和硬件加速。
- 按需转码并复用缓存，不提前转换整个媒体库。
- Web、投屏和外部播放器统一使用 HLS，不保留 Direct 播放模式。

核心链路：

```text
源视频
  → ffprobe 分析
  → 创建播放会话
  → 返回总时长并异步增量分析关键帧
  → 返回 master.m3u8
  → 播放器选择清晰度和音轨
  → 轮询逐步增长的 EVENT index.m3u8
  → 请求 init.mp4 和媒体分片
  → 缓存命中则直接返回
  → 缓存未命中则 FFmpeg 生成
  → 播放器解码并按需切换清晰度
```

## 2. HLS 是什么

HLS（HTTP Live Streaming）是基于 HTTP 的播放协议。它不是视频编码格式，而是把媒体描述成播放清单和多个短分片。

Apollo 播放的是点播内容，但媒体清单采用 Kyoo 的 `EVENT` 方案：服务端增量分析源视频关键帧，清单只追加已确定的分片，分析完成后写入 `EXT-X-ENDLIST`。`EVENT` 在这里不表示直播。

### 2.1 文件组成

```text
master.m3u8
├── video/1080p/index.m3u8
│   ├── init.mp4
│   ├── segment-00000.m4s
│   └── ...
├── video/720p/index.m3u8
│   ├── init.mp4
│   └── ...
├── video/480p/index.m3u8
│   ├── init.mp4
│   └── ...
├── audio/2/index.m3u8
│   ├── init.mp4
│   └── ...
└── subtitle/5/index.m3u8
    ├── segment-00000.vtt
    └── ...
```

- `master.m3u8`：顶层清单，列出清晰度、码率、编码、音轨和字幕。
- `index.m3u8`：某个版本的媒体清单，随关键帧分析逐步追加分片。
- `init.mp4`：fMP4 初始化段，包含解码器配置和轨道信息。
- `segment-*.m4s`：实际视频或音频数据，通常接近 6 秒，最后一段可以更短。
- `segment-*.vtt`：与媒体分片时间线对齐的 WebVTT 字幕。

`.m3u8` 是 UTF-8 文本文件；`.m4s` 是二进制媒体分片。

### 2.2 HLS 不负责什么

HLS 不保证源格式能被浏览器解码。Apollo 保证提供以下 SDR 兼容输出：

```text
封装：fMP4
视频：H.264 8-bit，yuv420p
音频：AAC
字幕：WebVTT
```

客户端明确支持 HDR 时，会话也可以输出 HEVC Main10 HDR；不支持或能力未知时使用上述 H.264 SDR。

## 3. 为什么 Web 统一使用 HLS

浏览器支持的是“封装格式 + 视频编码 + 音频编码”的组合，而不是简单根据扩展名判断。

常见输入问题：

| 输入              | 可能的问题                   | HLS 处理                      |
| ----------------- | ---------------------------- | ----------------------------- |
| MP4 + H.264 + AAC | 浏览器通常可直接播放         | 转封装为 fMP4 HLS             |
| MKV + H.264 + AAC | 部分浏览器不支持 MKV         | 转封装或转码为 fMP4 HLS       |
| MKV + H.265 + DTS | 视频和音频兼容性都不稳定     | 转 H.264 + AAC                |
| AVI / WMV / FLV   | 浏览器兼容性差               | 转 H.264 + AAC                |
| 4K 高码率视频     | 网络无法稳定传输             | 生成 1080p、720p 等版本       |
| H.264 10-bit      | Web 解码兼容性差             | 转 H.264 8-bit                |
| ASS / PGS 字幕    | 浏览器不能原生作为文本轨播放 | 转 WebVTT、前端专用渲染或烧录 |

统一 HLS 的代价：

- 转码消耗 CPU 或 GPU。
- 首次播放可能等待首批分片。
- 重新编码会产生画质损失。
- 需要管理进程、缓存、并发和磁盘空间。

因此“统一 HLS”指统一播放协议，不代表提前转码整个媒体库。

## 4. 完整播放时序

```mermaid
sequenceDiagram
    participant Web as Web / Video.js
    participant Handler as Video Handler
    participant Service as Playback Service
    participant Probe as ffprobe
    participant Keyframes as Keyframe Analyzer
    participant Manager as Transcode Manager
    participant Store as HLS Cache
    participant FFmpeg as FFmpeg

    Web->>Handler: POST /api/videos/playback
    Handler->>Service: 创建播放会话
    Service->>Probe: 获取媒体信息
    Probe-->>Service: 容器、编码、分辨率、码率、时长
    Service->>Service: 计算质量梯度
    Service->>Keyframes: 异步增量分析关键帧
    Service-->>Web: sessionId + masterUrl + durationSec

    Web->>Handler: GET /api/playback/{sessionId}/master.m3u8
    Handler->>Service: 生成顶层清单
    Service-->>Web: master.m3u8

    loop 关键帧分析未完成
        Web->>Handler: GET /api/playback/{sessionId}/video/1080p/index.m3u8
        Handler->>Service: 获取当前已知媒体清单
        Keyframes-->>Service: 新增关键帧边界
        Service-->>Web: EVENT index.m3u8
    end

    Web->>Handler: GET /api/playback/{sessionId}/video/1080p/init.mp4
    Handler->>Manager: 确保初始化段存在
    Manager->>Store: 查询缓存
    alt 缓存未命中
        Manager->>FFmpeg: 启动转封装或转码
        FFmpeg->>Store: 原子写入 init 和分片
    end
    Store-->>Web: init.mp4

    loop 顺序播放或拖动
        Web->>Handler: GET /api/playback/{sessionId}/video/1080p/segment-{index}.m4s
        Handler->>Manager: 确保分片存在
        Manager->>Store: 查询缓存
        alt 缓存未命中
            Manager->>FFmpeg: 从目标时间附近生成
            FFmpeg->>Store: 写入目标及后续分片
        end
        Store-->>Web: segment-{index}.m4s
    end

    Web->>Handler: DELETE /api/playback/{sessionId}
    Handler->>Service: 释放播放会话引用
    Service-->>Web: 204 No Content
```

### 4.1 前端完整请求顺序

```text
1. POST   /api/videos/playback
2. GET    /api/playback/{sessionId}/master.m3u8
3. GET    /api/playback/{sessionId}/video/{quality}/index.m3u8
4. GET    /api/playback/{sessionId}/video/{quality}/init.mp4
5. GET    /api/playback/{sessionId}/video/{quality}/segment-{index}.m4s
6. GET    /api/playback/{sessionId}/audio/{trackId}/index.m3u8
7. GET    /api/playback/{sessionId}/audio/{trackId}/init.mp4
8. GET    /api/playback/{sessionId}/audio/{trackId}/segment-{index}.m4s
9. GET    /api/playback/{sessionId}/subtitle/{trackId}/index.m3u8
10. GET   /api/playback/{sessionId}/subtitle/{trackId}/segment-{index}.vtt
11. DELETE /api/playback/{sessionId}
```

其中：

- `{sessionId}`：第 1 个接口返回的播放会话 ID。
- `{quality}`：master 中列出的质量，例如 `1080p`、`720p`。
- `{trackId}`：master 中音频或字幕 URL 使用的轨道 ID。
- `{index}`：媒体清单列出的分片编号，例如 `00031`。

第 6～10 个请求由播放器根据 master 中选中的音轨和字幕按需并行发起，不是每次播放都请求所有轨道。

所有接口都需要登录态。Web 同源部署时，浏览器自动携带 HttpOnly Cookie。

#### 4.1.1 创建播放会话

由 Apollo 前端主动调用。服务端校验媒体访问权限，执行或读取基础媒体探测，创建会话并启动后台关键帧分析。

请求：

```http
POST /api/videos/playback
Content-Type: application/json

{
  "collection": "Movies",
  "path": "科幻/Movie.mkv",
  "videoTrackId": 0,
  "burnSubtitleTrackId": null,
  "capabilities": {
    "maxHeight": 2160,
    "videoCodecs": ["h264", "hevc-main10"],
    "dynamicRanges": ["sdr", "pq"]
  }
}
```

- `collection`：Video Collection 名称。
- `path`：该 Collection 下的相对路径，禁止传磁盘绝对路径。
- `videoTrackId`：可选；省略时使用 ffprobe 标记的默认视频轨。
- `burnSubtitleTrackId`：可选；图片字幕或需要保留复杂样式时，把该轨烧录进所有视频质量。
- `capabilities`：可选；前端通过浏览器媒体能力检测后上报。省略或无法确认时只生成 H.264 SDR master。

响应：

```http
HTTP/1.1 201 Created
Content-Type: application/json

{
  "sessionId": "01J...",
  "masterUrl": "/api/playback/01J.../master.m3u8",
  "durationSec": 7200.35,
  "expiresAt": "2026-11-04T12:00:00Z",
  "selectedVideoTrackId": 0,
  "videoTracks": [
    {
      "id": 0,
      "name": "Main",
      "width": 3840,
      "height": 2160,
      "default": true
    }
  ],
  "subtitleTracks": [
    {
      "id": 5,
      "name": "简体中文",
      "language": "zh",
      "delivery": "webvtt"
    },
    {
      "id": 6,
      "name": "中文 PGS",
      "language": "zh",
      "delivery": "burn"
    }
  ]
}
```

- `sessionId`：后续所有播放请求使用的会话 ID。
- `masterUrl`：交给 Video.js 的 HLS 地址。
- `durationSec`：视频总时长，单位为秒。
- `expiresAt`：会话过期时间，使用 RFC 3339 格式。
- `videoTracks`：可选视频轨列表；切换视频轨时用目标 `id` 创建新会话。
- `subtitleTracks`：字幕及其交付方式；`webvtt` 由 HLS 字幕组切换，`burn` 需要用该轨 ID 创建新会话。

#### 4.1.2 获取 master 清单

Video.js 使用 `masterUrl` 自动请求。请求体为空。

请求：

```http
GET /api/playback/{sessionId}/master.m3u8
```

响应：

```http
HTTP/1.1 200 OK
Content-Type: application/vnd.apple.mpegurl
Cache-Control: no-cache

#EXTM3U
#EXT-X-VERSION:7
#EXT-X-INDEPENDENT-SEGMENTS
#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="audio",NAME="普通话",LANGUAGE="zh",DEFAULT=YES,AUTOSELECT=YES,URI="audio/2/index.m3u8"
#EXT-X-MEDIA:TYPE=SUBTITLES,GROUP-ID="subs",NAME="简体中文",LANGUAGE="zh",DEFAULT=NO,AUTOSELECT=YES,FORCED=NO,URI="subtitle/5/index.m3u8"
#EXT-X-STREAM-INF:BANDWIDTH=8000000,AVERAGE-BANDWIDTH=6000000,RESOLUTION=1920x1080,CODECS="avc1.640028,mp4a.40.2",AUDIO="audio",SUBTITLES="subs"
video/1080p/index.m3u8
#EXT-X-STREAM-INF:BANDWIDTH=4000000,AVERAGE-BANDWIDTH=3000000,RESOLUTION=1280x720,CODECS="avc1.64001f,mp4a.40.2",AUDIO="audio",SUBTITLES="subs"
video/720p/index.m3u8
```

响应体是 m3u8 文本，列出可用质量、音轨、字幕及其媒体清单 URL，不包含视频总时长。

#### 4.1.3 获取媒体清单

播放器选择质量后自动请求，并在关键帧分析期间重复刷新。请求体为空。

请求：

```http
GET /api/playback/{sessionId}/video/{quality}/index.m3u8
```

响应：

```http
HTTP/1.1 200 OK
Content-Type: application/vnd.apple.mpegurl
Cache-Control: no-cache

#EXTM3U
#EXT-X-VERSION:7
#EXT-X-PLAYLIST-TYPE:EVENT
#EXT-X-TARGETDURATION:6
#EXT-X-MAP:URI="init.mp4"
#EXTINF:5.960,
segment-00000.m4s
```

响应体是动态增长的 m3u8 文本，只公布已确定的分片边界和 URL，不表示 `.m4s` 已经生成。

#### 4.1.4 获取初始化段

播放器根据媒体清单中的 `EXT-X-MAP` 自动请求。请求体为空。

请求：

```http
GET /api/playback/{sessionId}/video/{quality}/init.mp4
```

响应：

```http
HTTP/1.1 200 OK
Content-Type: video/mp4
Cache-Control: private, max-age=86400, immutable

<fMP4 初始化段二进制数据>
```

响应体是二进制，不是 JSON。缓存未命中时，该请求会等待 FFmpeg 生成 init。

#### 4.1.5 获取媒体分片

播放器根据 `index.m3u8` 自动请求。请求体为空。

请求：

```http
GET /api/playback/{sessionId}/video/{quality}/segment-{index}.m4s
```

响应：

```http
HTTP/1.1 200 OK
Content-Type: video/mp4
Cache-Control: private, max-age=86400, immutable

<fMP4 媒体分片二进制数据>
```

响应体是实际视频二进制。缓存未命中时，该请求等待 FFmpeg 生成目标分片。

#### 4.1.6 获取音频清单、初始化段和分片

播放器根据 master 选择默认音轨，并与视频请求并行发起：

```http
GET /api/playback/{sessionId}/audio/{trackId}/index.m3u8
GET /api/playback/{sessionId}/audio/{trackId}/init.mp4
GET /api/playback/{sessionId}/audio/{trackId}/segment-{index}.m4s
```

音频清单返回 `application/vnd.apple.mpegurl`，结构与视频清单相同；初始化段和分片返回 `audio/mp4` 二进制数据。切换音轨后，请求相同时间范围的新轨道分片。

#### 4.1.7 获取字幕清单和分片

用户启用字幕后，播放器请求：

```http
GET /api/playback/{sessionId}/subtitle/{trackId}/index.m3u8
GET /api/playback/{sessionId}/subtitle/{trackId}/segment-{index}.vtt
```

字幕清单返回 `application/vnd.apple.mpegurl`；字幕分片返回 `text/vtt; charset=utf-8`。字幕没有 fMP4 初始化段。

#### 4.1.8 关闭播放会话

前端停止播放或离开页面时调用。请求体为空。

请求：

```http
DELETE /api/playback/{sessionId}
```

响应：

```http
HTTP/1.1 204 No Content
```

响应体为空。未主动关闭的会话仍由 `expiresAt` 和服务端空闲回收策略清理。

`ffprobe`、关键帧分析器和 FFmpeg 都是服务端内部进程，不是前端 HTTP 接口。

## 5. 阶段一（创建会话内部）：媒体信息与关键帧分析

HLS 播放前先执行 ffprobe：

```bash
ffprobe \
  -v error \
  -show_format \
  -show_streams \
  -show_chapters \
  -of json \
  input.mkv
```

至少读取：

- 文件时长和大小。
- 容器格式。
- 视频轨编码、宽高、帧率、像素格式、码率、HDR 信息。
- 音频轨编码、声道数、采样率、语言、码率。
- 字幕轨类型和语言。
- 章节。

分析结果按源文件指纹缓存，避免每次播放都运行 ffprobe。

建议的文件指纹：

```text
collection ID + 相对路径 + 文件大小 + mtime + 探测版本
```

只使用路径不够；只使用 mtime 也可能在文件被原地替换且时间未变化时命中旧缓存。

### 5.1 基础媒体信息：`POST /api/videos/playback`

Apollo 不单独提供媒体信息接口。前端调用 `POST /api/videos/playback` 后，Playback Service 在该请求内部读取基础探测缓存；缓存未命中时执行 ffprobe，获得总时长、轨道和编码信息。

该请求只等待基础探测，不等待完整关键帧分析，因此前端能尽快得到 `durationSec` 和 `masterUrl`：

```text
POST /api/videos/playback
→ 服务端读取基础媒体信息缓存
→ 缓存未命中时执行 ffprobe
→ 创建播放会话
→ 启动后台关键帧分析
→ 响应 durationSec + masterUrl
→ 前端进度条总时长
```

因此基础媒体信息的前端接口就是 `POST /api/videos/playback`；ffprobe 只是该接口内部的实现。总时长不来自 `master.m3u8`。

### 5.2 增量关键帧分析：无独立 HTTP 接口

该任务由 `POST /api/videos/playback` 在后台启动。前端不会直接调用关键帧分析接口；后续 `GET index.m3u8` 只读取当前分析结果。

服务端启动一个 ffprobe 顺序扫描视频包，并在进程结束前持续消费 stdout：

```bash
ffprobe \
  -loglevel error \
  -select_streams V:0 \
  -show_entries packet=pts_time,flags \
  -fflags +genpts \
  -of csv=print_section=0 \
  input.mkv
```

服务端只保留 flags 含 `K` 的视频包，其 `pts_time` 就是源视频关键帧时间。边界规划器以 6 秒为目标，从关键帧候选中选择最接近目标且不违反时长限制的切点；没有合适源关键帧时，记录一个需要转码强制生成 IDR 的目标切点。

读取到首批可发布边界后立即唤醒媒体清单请求，之后按批次继续追加，不等待 ffprobe 扫描完整文件：

```text
已发布边界：[0]
→ [0, 5.96]
→ [0, 5.96, 11.98]
→ [0, 5.96, 11.98, 17.99]
→ ...
→ [0, ..., 最后一个切点, durationSec]
```

相邻边界决定一个分片的开始时间、结束时间和 `EXTINF`。源关键帧和规划后的分片边界按源文件指纹、分析版本及边界策略版本缓存，后续播放可以直接复用完整结果。

分析要求：

- 列表只能追加，已发布边界不得修改。
- 所有清晰度使用同一组规划后的时间边界。
- 普通分片以 6 秒为目标；最后一个分片使用剩余时长。
- 源关键帧不能满足边界时，转码版本在该边界强制生成 IDR。
- 分析速度应明显快于实际播放。
- 只发布起止边界都已确定、并已为 FFmpeg 预留必要后继边界的分片。
- 分析完成后补充最后一个分片并在清单末尾写入 `EXT-X-ENDLIST`。
- 如果用户拖动到尚未分析的区间，等待顺序分析推进到目标时间；EVENT 清单不能跳过中间边界。

## 6. 阶段二：生成质量梯度

根据源视频宽高生成不超过原始分辨率的版本。下表是 H.264 SDR 的视频平均码率起始值，master 中的总带宽还要加上所选音轨：

| 名称  | 高度 | 建议平均码率 |
| ----- | ---: | -----------: |
| 2160p | 2160 |   12–20 Mbps |
| 1440p | 1440 |    8–12 Mbps |
| 1080p | 1080 |     4–8 Mbps |
| 720p  |  720 |     2–4 Mbps |
| 480p  |  480 |     1–2 Mbps |
| 360p  |  360 |   0.5–1 Mbps |

```text
3840×2160 → 2160p、1440p、1080p、720p、480p、360p
1920×1080 → 1080p、720p、480p、360p
1280×720  → 720p、480p、360p
```

生成规则：

- 不放大源视频。
- 保持宽高比，输出宽高取偶数。
- 输出码率不明显高于源视频码率。
- 不因横屏、竖屏或非标准比例强制裁剪。

## 7. 阶段三：master.m3u8

Video.js 使用创建会话响应中的 `masterUrl` 请求：

```http
GET /api/playback/{sessionId}/master.m3u8
```

`master.m3u8` 由后端根据播放会话动态拼接，不需要 FFmpeg 先生成视频。

master 描述可选质量、码率、编码、音轨和字幕，不包含视频总时长。前端从创建播放会话的 `durationSec` 获取总时长。

示例：

```m3u8
#EXTM3U
#EXT-X-VERSION:7
#EXT-X-INDEPENDENT-SEGMENTS

#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="audio",NAME="普通话",LANGUAGE="zh",DEFAULT=YES,AUTOSELECT=YES,URI="audio/2/index.m3u8"
#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="audio",NAME="English",LANGUAGE="en",DEFAULT=NO,AUTOSELECT=YES,URI="audio/3/index.m3u8"
#EXT-X-MEDIA:TYPE=SUBTITLES,GROUP-ID="subs",NAME="简体中文",LANGUAGE="zh",DEFAULT=NO,AUTOSELECT=YES,FORCED=NO,URI="subtitle/5/index.m3u8"

#EXT-X-STREAM-INF:BANDWIDTH=8000000,AVERAGE-BANDWIDTH=6000000,RESOLUTION=1920x1080,CODECS="avc1.640028,mp4a.40.2",AUDIO="audio",SUBTITLES="subs"
video/1080p/index.m3u8

#EXT-X-STREAM-INF:BANDWIDTH=4000000,AVERAGE-BANDWIDTH=3000000,RESOLUTION=1280x720,CODECS="avc1.64001f,mp4a.40.2",AUDIO="audio",SUBTITLES="subs"
video/720p/index.m3u8

#EXT-X-STREAM-INF:BANDWIDTH=1800000,AVERAGE-BANDWIDTH=1200000,RESOLUTION=854x480,CODECS="avc1.4d401e,mp4a.40.2",AUDIO="audio",SUBTITLES="subs"
video/480p/index.m3u8
```

关键字段：

- `BANDWIDTH`：该版本需要的峰值带宽。
- `AVERAGE-BANDWIDTH`：平均带宽。
- `RESOLUTION`：输出宽高。
- `CODECS`：浏览器用于判断能否解码。
- `AUDIO`、`SUBTITLES`：该视频版本关联的音频组和字幕组。
- `EXT-X-MEDIA`：某条音轨或字幕轨及其语言、名称和默认状态。
- 下一行：该版本的媒体清单 URL。

响应：

```http
HTTP/1.1 200 OK
Content-Type: application/vnd.apple.mpegurl
Cache-Control: no-cache
```

播放器读取清单后选择初始质量，并可在对齐的分片边界切换。

## 8. 阶段四：媒体清单 index.m3u8

播放器选择 1080p 后请求：

```http
GET /api/playback/{sessionId}/video/1080p/index.m3u8
```

响应头：

```http
HTTP/1.1 200 OK
Content-Type: application/vnd.apple.mpegurl
Cache-Control: no-cache
```

关键帧分析尚未完成时，响应体返回当前已知的 fMP4 EVENT 清单：

```m3u8
#EXTM3U
#EXT-X-VERSION:7
#EXT-X-PLAYLIST-TYPE:EVENT
#EXT-X-START:TIME-OFFSET=0
#EXT-X-TARGETDURATION:6
#EXT-X-MEDIA-SEQUENCE:0
#EXT-X-INDEPENDENT-SEGMENTS
#EXT-X-MAP:URI="init.mp4"

#EXTINF:5.960,
segment-00000.m4s
#EXTINF:6.020,
segment-00001.m4s
```

关键帧分析继续后，播放器再次请求相同 URL，清单只在末尾追加：

```m3u8
#EXTM3U
#EXT-X-VERSION:7
#EXT-X-PLAYLIST-TYPE:EVENT
#EXT-X-START:TIME-OFFSET=0
#EXT-X-TARGETDURATION:6
#EXT-X-MEDIA-SEQUENCE:0
#EXT-X-INDEPENDENT-SEGMENTS
#EXT-X-MAP:URI="init.mp4"

#EXTINF:5.960,
segment-00000.m4s
#EXTINF:6.020,
segment-00001.m4s
#EXTINF:6.010,
segment-00002.m4s
```

关键字段：

- `EXT-X-PLAYLIST-TYPE:EVENT`：清单只追加，不删除和改写已发布分片。
- `EXT-X-START:TIME-OFFSET=0`：要求播放器从片头开始，而不是把增长中的 EVENT 当作直播并靠近末尾开始。
- `EXT-X-TARGETDURATION`：整数目标时长，所有 `EXTINF` 四舍五入后都不能超过该值，首次发布后不能变化。
- `EXT-X-MAP`：该版本的初始化段。
- `EXTINF`：下一个分片的准确时长。
- `EXT-X-ENDLIST`：关键帧分析完成后追加，表示不会再有新分片。

Apollo 固定采用以下策略：

```text
目标分片时长：6 秒
EXT-X-TARGETDURATION：6
普通分片实际时长：尽量接近 6 秒，且必须小于 6.5 秒
最后一个分片：使用剩余时长，可以明显短于 6 秒
```

[Apple HLS Authoring Specification](https://developer.apple.com/streaming/hls-authoring-specification-for-apple-devices.html) 建议目标时长和普通分片名义时长均为 6 秒。HLS 协议按最接近的整数校验 `EXTINF`，因此 `6.020` 可以配合 `TARGETDURATION:6`，但 `6.500` 不可以。

边界规划算法：

1. 从上一个边界开始，把下一个目标设为 `start + 6s`。
2. 在分片时长 `[5.5s, 6.5s)` 内选择最接近 6 秒的源关键帧。
3. 窗口内没有源关键帧时，使用 `start + 6s` 作为转码边界。
4. 重复以上步骤；文件结尾直接使用 `durationSec`。

需要合成边界的媒体不能走纯转封装快路径，必须通过 FFmpeg 在目标边界强制生成 IDR。

清单响应必须使用 `Cache-Control: no-cache`，让播放器能够定期重新获取新增分片。

清单列出某个分片只表示时间边界已经确定，不表示 `.m4s` 已提前生成。播放器真正请求该 URL 时，服务端再查询缓存或启动 FFmpeg。

### 8.1 为什么使用 EVENT

基础 ffprobe 很快就能得到总时长，但完整关键帧列表需要继续分析。使用 EVENT 后，播放器不必等待全片关键帧分析完成：

```text
ffprobe 返回 durationSec
→ 前端立即显示总时长
→ index.m3u8 先发布开头已知分片
→ 播放器开始播放
→ 后台继续分析关键帧
→ 播放器轮询并获得新增分片
→ 分析完成后追加 EXT-X-ENDLIST
```

总时长与当前 HLS 可播放范围是两个概念：

- 总时长：来自播放会话的 `durationSec`，从一开始就可显示。
- 可播放范围：来自当前 EVENT 清单，随关键帧分析逐步增长。

如果关键帧列表已有完整缓存，第一次请求就返回全部分片和 `EXT-X-ENDLIST`，但仍保持 EVENT 类型，避免同一接口因缓存状态切换清单语义。

最终清单示意：

```m3u8
#EXTINF:5.960,
segment-00000.m4s
#EXTINF:6.020,
segment-00001.m4s
#EXTINF:6.010,
segment-00002.m4s
#EXTINF:2.317,
segment-00003.m4s
#EXT-X-ENDLIST
```

## 9. 阶段五：初始化段与媒体分片

播放器读取 `EXT-X-MAP:URI="init.mp4"` 后，先请求：

```http
GET /api/playback/{sessionId}/video/{quality}/init.mp4
```

它包含：

- MP4 `moov` 等初始化信息。
- 视频轨和时间基。
- H.264 解码配置。

随后根据媒体清单中的相对 URL 按顺序请求：

```http
GET /api/playback/{sessionId}/video/{quality}/segment-00000.m4s
GET /api/playback/{sessionId}/video/{quality}/segment-00001.m4s
GET /api/playback/{sessionId}/video/{quality}/segment-00002.m4s
```

init 和分片响应：

```http
HTTP/1.1 200 OK
Content-Type: video/mp4
Cache-Control: private, max-age=86400, immutable
```

同一源文件指纹和转码参数产生的分片内容固定时，可以长期缓存。源文件或转码配置变化后使用新的缓存键，而不是覆盖旧内容。

音频轨使用自己的 `init.mp4` 和 `.m4s` 分片，响应类型为 `audio/mp4`；播放器按相同时间边界把选中的音频与视频同步播放。

## 10. FFmpeg 的两种处理

Apollo 负责根据规划后的边界列表生成对外的 EVENT 清单；FFmpeg 只负责生成请求窗口内的 init 和媒体分片。不能直接把 FFmpeg 生成的 VOD 清单作为接口响应。

一次按需任务的输入为：

```text
startSegment       = 起始分片编号
endSegmentExclusive = 结束分片编号，不包含该分片
startTime          = boundaries[startSegment]
endTime            = boundaries[endSegmentExclusive]
splitTimes         = boundaries[startSegment + 1 ... endSegmentExclusive]
输出编号            = startSegment ... endSegmentExclusive - 1
```

后端把 `startTime`、`endTime` 和 `splitTimes` 作为参数传给 FFmpeg，并用 `startSegment` 命名第一个输出分片。标准 FFmpeg HLS muxer 只有固定目标时长的 `hls_time`，不能接收任意边界列表；实现应使用 `segment_times`、按边界窗口生成 fMP4，或经过验证的等价方案，并确认所有批次能共用同一 init。

### 10.1 转封装

视频或音频编码已经兼容时，只需要从 MKV 等容器转换成独立的 HLS fMP4 轨道：

```text
H.264 视频：copy
AAC 音频：copy
MKV 容器：改为 fMP4 分片
```

关键参数的职责：

```text
-ss / -to            只处理本次请求窗口
-map                  为当前输出选择一个视频轨或音频轨
-c:v copy             不重新编码视频
-c:a copy             音频兼容时不重新编码
-hls_segment_type fmp4
-start_number N       从目标分片编号开始命名
-hls_segment_filename segment-%05d.m4s
```

转封装速度快且没有重新编码的画质损失，但不能改变分辨率，也不能随意改变已有关键帧位置。

### 10.2 转码

以下情况需要重新编码：

- 输入编码浏览器不兼容。
- 需要降低分辨率或码率。
- 需要在规划边界生成 IDR。
- 需要把音频转换成 AAC。
- 需要 HDR 色调映射或烧录图片字幕。

关键参数的职责：

```text
-vf scale=...,format=yuv420p  缩放并转成常见 8-bit 像素格式
-c:v libx264                  转成 H.264
-b:v / -maxrate / -bufsize    控制视频码率
-force_key_frames <时间列表>  在规划分片边界强制产生 IDR
-c:a aac                      转成 AAC
-hls_segment_type fmp4        输出 fMP4
```

`force_key_frames` 必须使用服务端规划的实际边界时间。边界以 6 秒为目标，但会受帧率和源关键帧影响，不能直接在命令中写死固定表达式。所有质量必须在相同时间点切分。

正式实现不能直接拼接 shell 字符串，应使用参数数组启动 FFmpeg，避免路径和参数注入。

### 10.3 硬件加速

启动时对已配置的编码器执行一次真实短片转码，成功后才能启用：

- macOS：VideoToolbox。
- Intel：Quick Sync Video。
- Linux：VA-API。
- NVIDIA：NVENC。
- AMD：AMF 或 VA-API。

任务优先使用可用的硬件 H.264 编码器，没有可用设备时使用 `libx264`。硬件任务失败后删除本次临时输出，并用软件编码从该批次起点重新生成，不能把两种编码器的输出混在同一版本中。缓存键包含编码器实现和参数版本。

### 10.4 HDR 与特殊媒体

- HDR 源至少生成一组经过色调映射的 SDR H.264 版本，保证普通浏览器可播放。
- 支持 HDR 的客户端可使用 HEVC Main10 HDR Variant；master 用 `CODECS` 和 `VIDEO-RANGE=PQ` 或 `HLG` 标记。服务端根据创建会话时上报的能力只返回一个动态范围的 ABR 组，不能在 SDR 与 HDR 之间自动切换。
- 根据旋转元数据确定显示宽高后再缩放。
- 非方形像素先转换为方形像素，避免输出画面变形。
- 可变帧率保留原始时间戳，分片仍按统一时间边界对齐。
- 默认选择 FFprobe 标记的主视频轨；其他视频轨由创建会话时的轨道选择决定。
- 多声道音频保留声道布局；客户端不支持时另生成 AAC 立体声版本。
- 异常起始时间戳先归零；时间戳不单调时重新编码并生成时间戳，仍无法得到连续时间线则返回播放准备失败。
- 源关键帧间隔过短时仍按规划边界重新编码，不按每个源关键帧切分。

## 11. 清晰度切换

### 11.1 手动切换

前端展示 master 中的质量列表。用户选择 720p 后，播放器固定请求 720p 清单；切回“自动”后恢复 ABR。

切换发生在分片边界：

```text
播放 1080p segment-00010.m4s
→ 用户选择 720p
→ 请求 720p segment-00011.m4s
→ 连续播放
```

### 11.2 自动切换

自动模式直接使用 Video.js/VHS 内置的 ABR。播放器根据近期下载速度、缓冲区、版本带宽和视口选择 Variant；服务端只提供标准 master 和对齐分片，不自行实现客户端带宽算法。

### 11.3 分片对齐

分片对齐不是为了让不同质量共用缓存，而是保证播放器切换质量时不会跳跃、重复、黑屏或音画不同步。

“对齐”表示所有质量中，相同分片编号必须覆盖相同的播放时间：

```text
1080p segment-00010：59.940～65.960 秒
720p  segment-00010：59.940～65.960 秒
480p  segment-00010：59.940～65.960 秒
```

例如播放器正在播放 1080p 的 `segment-00010`，用户选择 720p：

```text
播放 1080p segment-00010
→ 在 65.960 秒结束
→ 请求 720p segment-00011
→ 从 65.960 秒继续播放
```

如果 720p 的 `segment-00011` 从 64 秒或 67 秒开始，切换后就会重复或跳过画面；如果分片开头不是可独立解码的 IDR，还可能出现黑屏或花屏。

因此所有质量必须满足：

- 使用同一组分片时间边界和编号。
- 时间戳映射到同一条从 0 开始的播放时间轴，不能逐渐漂移。
- 每个分片起点都有可独立解码的 IDR。
- 音频分片与视频分片覆盖相同时间范围。
- 每个质量的 init 与自己的全部媒体分片匹配。
- 完整分析结束后，各质量具有相同的分片数量。

转码版本可以让 FFmpeg 在规划边界强制生成 IDR；转封装不能创造新的 IDR，只能使用源视频已有的关键帧。

因此只有完整边界分析证明源视频在全片边界都有合适的 IDR 时，源质量版本才能转封装。否则源质量也必须重新编码。分析未完成的会话默认转码；完整分析缓存可供后续会话启用转封装。同一个 HLS 版本不能播放到一半再从转封装改为转码。

缓存仍然按质量分别保存。1080p 和 720p 的 `segment-00010` 时间范围相同，但字节内容不同，不能共用同一个缓存文件。

## 12. 按需生成策略

不预转码整个媒体库。播放器请求某个质量的 init 或媒体分片时才查询缓存并按需启动 FFmpeg：

- 从当前请求的质量和分片开始生成。
- 连续生成若干后续分片，减少逐段启动进程的开销。
- 播放稳定后可以预热相邻的一个较低质量，降低 ABR 降级等待。
- 用户拖动后，可以从新的目标位置启动任务。
- 同一源文件和转码配置的结果允许不同用户共享。
- 没有播放引用的任务按空闲时间停止。

这样可以减少首次扫描时间和磁盘占用，代价是首次播放或大幅拖动时可能等待转码。

## 13. 分片缓存

建议缓存键：

```text
源文件指纹
+ 流类型和轨道 ID
+ 输出质量和动态范围
+ 视频、音频或字幕参数
+ 烧录字幕轨和字体附件指纹
+ 编码器实现
+ 关键帧分析版本
+ 分片边界策略版本
+ 转码配置版本
```

目录示例：

```text
cache/hls/
└── {sourceFingerprint}/
    └── {profileHash}/
        ├── video/{quality}/...
        ├── audio/{trackId}/...
        └── subtitle/{trackId}/...
```

EVENT `index.m3u8` 根据当前关键帧分析状态动态生成，不作为不可变媒体分片缓存。

写入要求：

- FFmpeg 先写临时文件。
- 分片完整关闭后原子重命名。
- HTTP 服务不得返回仍在写入的文件。
- 相同缓存键并发请求只允许一个生成任务，其余请求等待同一结果。
- 失败或超时不能把残缺文件标记为可用。

清理策略：

- 活跃播放引用的缓存不清理。
- 空闲超过 TTL 后可删除。
- 超出磁盘配额时按最近最少使用清理。
- 源文件指纹变化后，旧缓存自然失效并等待清理。

## 14. 拖动进度条

播放器根据媒体清单中累计的 `EXTINF` 计算目标时间对应的分片编号，服务端则可直接在规划边界列表中查找：

```text
boundaries[n] <= targetTime < boundaries[n + 1]
→ 目标是 segment-n.m4s
```

例如：

```text
拖动到 125 秒
→ boundaries[20] = 119.980
→ boundaries[21] = 125.990
→ 125 位于二者之间
→ 请求 segment-00020.m4s
```

不能直接用 `floor(125 / 6)` 计算，因为实际边界会受帧率和关键帧位置影响。

如果 EVENT 清单尚未增长到 125 秒，播放器还不能请求该分片。前端显示加载状态并重新获取 `index.m3u8`，直到顺序关键帧分析覆盖目标位置。正常情况下分析速度应远快于播放速度。

目标分片已出现在清单后，缓存命中时直接返回。

缓存未命中时：

1. 找到目标分片的准确起始时间。
2. FFmpeg 从前一个安全关键帧开始读取。
3. 丢弃目标时间之前不需要的数据。
4. 生成目标分片和若干后续分片。
5. 当前 HTTP 请求等待目标分片就绪。

随机拖动是按需 HLS 最复杂的部分之一。必须限制同时运行的 FFmpeg 任务，并停止已经远离所有播放位置的任务。

## 15. 音频与字幕

### 15.1 多音轨

每条音轨生成独立 HLS 媒体清单，master 使用 `EXT-X-MEDIA` 声明语言、名称和默认轨：

```m3u8
#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="audio",NAME="普通话",LANGUAGE="zh",DEFAULT=YES,AUTOSELECT=YES,URI="audio/2/index.m3u8"
#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="audio",NAME="English",LANGUAGE="en",DEFAULT=NO,AUTOSELECT=YES,URI="audio/3/index.m3u8"

#EXT-X-STREAM-INF:BANDWIDTH=8000000,AVERAGE-BANDWIDTH=6000000,RESOLUTION=1920x1080,CODECS="avc1.640028,mp4a.40.2",AUDIO="audio",SUBTITLES="subs"
video/1080p/index.m3u8
```

接口：

```http
GET /api/playback/{sessionId}/audio/{trackId}/index.m3u8
GET /api/playback/{sessionId}/audio/{trackId}/init.mp4
GET /api/playback/{sessionId}/audio/{trackId}/segment-{number}.m4s
```

音频与所有视频质量共用分片边界。浏览器不兼容的音频编码统一转为 AAC；兼容且边界对齐时可以转封装。

默认轨优先级为：用户语言偏好、源文件 `disposition.default`、第一条可播放音轨。`NAME` 优先使用轨道标题，否则使用语言和声道布局；多声道轨通过 `CHANNELS` 标记，并为不支持多声道的客户端提供 AAC 立体声版本。

### 15.2 多字幕

master 同样声明字幕轨：

```m3u8
#EXT-X-MEDIA:TYPE=SUBTITLES,GROUP-ID="subs",NAME="简体中文",LANGUAGE="zh",DEFAULT=NO,AUTOSELECT=YES,FORCED=NO,URI="subtitle/5/index.m3u8"
#EXT-X-MEDIA:TYPE=SUBTITLES,GROUP-ID="subs",NAME="English",LANGUAGE="en",DEFAULT=NO,AUTOSELECT=YES,FORCED=NO,URI="subtitle/6/index.m3u8"
```

接口：

```http
GET /api/playback/{sessionId}/subtitle/{trackId}/index.m3u8
GET /api/playback/{sessionId}/subtitle/{trackId}/segment-{number}.vtt
```

嵌入字幕和同目录下通过安全路径校验的外挂字幕都加入会话的字幕列表。SRT 和简单 ASS/SSA 字幕转换成分段 WebVTT，并加入 master 的字幕组。

复杂 ASS/SSA 样式及其字体附件由 libass 烧录，PGS、VobSub 等图片字幕也使用烧录版本。这些轨道不会伪装成 WebVTT：前端选择后，携带 `burnSubtitleTrackId` 创建新会话、载入新 master 并恢复原播放位置。烧录结果的缓存键必须包含字幕轨和字体附件指纹。

前端通过播放器的音轨和字幕菜单切换，不重新创建播放会话。

## 16. 前端播放器

Apollo 当前使用 Video.js。统一 HLS 后只需要把 master URL 设置为播放源：

```ts
videojs(videoElement, {
	controls: true,
	sources: [
		{
			src: "/api/playback/01J.../master.m3u8",
			type: "application/x-mpegURL",
		},
	],
});
```

- Safari 可以使用系统原生 HLS。
- Chrome、Edge、Firefox 由 Video.js 的 HLS 实现通过 Media Source Extensions 播放。
- 默认使用 Video.js/VHS 内置 ABR。
- 质量菜单通过 Video.js Quality Levels 启用指定 Variant；“自动”表示重新启用全部 Variant。
- 音轨和 WebVTT 字幕菜单读取 master 中的 `EXT-X-MEDIA`；烧录字幕读取创建会话响应中的 `subtitleTracks`。

播放进度上报仍是独立业务请求，不应和分片接口耦合。

## 17. 外部播放、投屏与原文件下载

### 17.1 外部播放器和投屏

外部播放器、Chromecast 或其他接收端仍播放 HLS，不读取服务器磁盘路径。接收端通常无法携带 Apollo 的 HttpOnly Cookie，因此先为已有会话签发短期 URL：

```http
POST /api/playback/{sessionId}/access-tokens
Content-Type: application/json

{
  "purpose": "cast",
  "expiresInSec": 3600,
  "capabilities": {
    "maxHeight": 1080,
    "videoCodecs": ["h264"],
    "dynamicRanges": ["sdr"]
  }
}
```

响应：

```json
{
	"tokenId": "01J...T",
	"url": "https://apollo.example/api/playback/01J.../master.m3u8?token=eyJ...",
	"expiresAt": "2026-11-04T13:00:00Z"
}
```

HTTP 状态为 `201 Created`，响应类型为 `application/json`。

`purpose` 可为 `external_player` 或 `cast`。接收端能力未知时省略 `capabilities`，服务端使用 H.264 SDR。token 只允许读取指定会话和能力配置的 HLS 资源；服务端生成的 master 和子清单必须显式把 token 带到每个下级 URL。

主动撤销：

```http
DELETE /api/playback/{sessionId}/access-tokens/{tokenId}
```

成功返回 `204 No Content`。token 过期、被撤销、会话关闭或源文件变化后立即失效。跨域接收端只开放 HLS 读取所需的 `GET`、`HEAD` 和 `OPTIONS`，允许来源由配置白名单控制。

### 17.2 原文件下载

下载不复用播放接口，使用语义明确的原文件接口：

```http
GET /api/videos/download?collection={collection}&path={urlEncodedPath}
Range: bytes=0-
```

响应示例：

```http
HTTP/1.1 206 Partial Content
Content-Type: video/x-matroska
Content-Disposition: attachment; filename*=UTF-8''Movie.mkv
Content-Length: 1048576
Content-Range: bytes 0-1048575/53687091200
Accept-Ranges: bytes

<原文件二进制数据>
```

服务端必须校验 Collection 权限，并把相对路径限制在 Collection 根目录内。响应保留原文件容器和编码；没有 `Range` 时返回 `200 OK`，合法范围请求返回 `206 Partial Content`。Web 播放器不得把该接口作为 Direct 播放源。

## 18. 鉴权与 URL

master、媒体清单、初始化段和媒体分片都必须鉴权，不能只保护 master。

Apollo Web 使用同源 HttpOnly Cookie。外部播放器和投屏使用第 17 节的短期签名 token，两种凭证执行相同的会话授权检查。

注意：

- 播放 URL 不包含磁盘绝对路径。
- 播放会话必须绑定用户和媒体。
- 会话到期后拒绝新的清单和分片请求。
- 日志必须脱敏 URL 中的 token，token 也不能进入媒体缓存键。

推荐路由如下，调用顺序和职责见 [4.1 前端完整请求顺序](#41-前端完整请求顺序)：

```text
POST   /api/videos/playback
GET    /api/playback/{sessionId}/master.m3u8
GET    /api/playback/{sessionId}/video/{quality}/index.m3u8
GET    /api/playback/{sessionId}/video/{quality}/init.mp4
GET    /api/playback/{sessionId}/video/{quality}/segment-{index}.m4s
GET    /api/playback/{sessionId}/audio/{trackId}/index.m3u8
GET    /api/playback/{sessionId}/audio/{trackId}/init.mp4
GET    /api/playback/{sessionId}/audio/{trackId}/segment-{index}.m4s
GET    /api/playback/{sessionId}/subtitle/{trackId}/index.m3u8
GET    /api/playback/{sessionId}/subtitle/{trackId}/segment-{index}.vtt
POST   /api/playback/{sessionId}/access-tokens
DELETE /api/playback/{sessionId}/access-tokens/{tokenId}
DELETE /api/playback/{sessionId}
GET    /api/videos/download?collection={collection}&path={path}
```

## 19. Apollo 服务端职责

遵循现有四层边界：

### handler

- 解析播放会话、质量、轨道、清单和分片请求。
- 读取当前用户。
- 校验路径参数和分片编号。
- 设置正确的 Content-Type、缓存和状态码。
- 签发外部播放 token，处理原文件下载和 Range。
- 不拼 FFmpeg 参数，不直接管理进程。

### service

- 校验用户是否可以访问 Video Collection。
- 解析安全的媒体路径。
- 创建和维护播放会话。
- 计算质量梯度和共享分片边界。
- 生成 master、视频、音频和字幕清单。
- 编排探测、转码、缓存和任务复用。
- 选择软件或硬件编码及 HDR/SDR 输出策略。
- 管理并发、超时、空闲回收和磁盘配额。

### client

- `ffprobe`：媒体探测。
- `ffmpeg`：转封装和转码。
- 使用参数数组启动进程。
- 收集退出码和 stderr。
- 探测并验证可用硬件编码器。
- 支持优雅停止和强制终止。

### store

- 保存媒体探测缓存。
- 保存各质量与轨道的 HLS 初始化段、媒体分片、字幕和临时文件。
- 原子发布完整分片。
- 提供缓存大小统计和清理。

### dao

只有需要持久化播放会话或媒体探测索引时才使用数据库。FFmpeg 进程和本地分片文件不属于 DAO。

## 20. 转码任务管理

任务至少包含以下状态：

```text
pending
→ probing
→ transcoding
→ ready / idle
→ stopped

任意阶段 → failed
```

建议任务键：

```text
source fingerprint
+ video/audio/subtitle track
+ quality
+ dynamic range
+ encoder implementation
+ profile version
```

并发规则：

- 同一任务键只运行一个 FFmpeg。
- 多个请求等待同一个分片结果。
- 限制全局视频转码数量。
- 音频转码与视频转码可以设置不同限额。
- 新的随机拖动任务启动时，终止已不再服务任何播放位置的旧任务。
- 一个 HTTP 请求断开时，不能直接停止被其他用户共享的任务。

## 21. 错误处理

常见失败：

| 场景                          | 建议行为                                 |
| ----------------------------- | ---------------------------------------- |
| 源文件不存在                  | 404                                      |
| 用户无权限                    | 403                                      |
| 登录态或签名 token 无效       | 401                                      |
| 会话已过期或关闭              | 410                                      |
| quality 或 trackId 不属于会话 | 404                                      |
| 分片编号越界                  | 404                                      |
| Range 非法或越界              | 416                                      |
| ffprobe 失败                  | 播放准备失败并记录 stderr                |
| FFmpeg 启动失败               | 503                                      |
| 分片生成超时                  | 504                                      |
| 转码并发已满                  | 429 或排队                               |
| 缓存磁盘已满                  | 清理后重试，仍失败则 507                 |
| 硬件编码任务失败              | 删除临时输出并回退软件编码               |
| 客户端中断                    | 停止该请求；共享任务按引用和空闲策略处理 |

错误响应不能把 FFmpeg 命令、磁盘绝对路径或敏感环境变量返回给前端。

## 22. 可观测性

建议指标：

- 活跃播放会话数。
- 活跃 FFmpeg 进程数。
- 按质量、轨道、编码器和转码配置统计的任务数。
- ffprobe 和 FFmpeg 失败次数。
- 首帧等待时间。
- 分片生成耗时。
- 分片缓存命中率。
- 转码速度与实时倍率。
- HLS 缓存占用空间。
- 各质量请求量和 ABR 切换次数。
- 硬件编码使用率、失败率和软件回退次数。
- 因并发限制排队的任务数。
- 因空闲、拖动或会话结束停止的任务数。

日志使用会话 ID、媒体 ID、缓存键、转码配置和分片编号关联，不记录用户可控的完整命令字符串。

## 23. 测试重点

### 协议

- 创建会话返回准确的 `durationSec`，master 不承担总时长传递。
- master 包含正确的质量梯度、码率、编码、音频组、字幕组和相对 URL。
- media playlist 使用 EVENT，分析期间不包含 `EXT-X-ENDLIST`。
- 每次刷新只能在末尾追加，已发布的边界、编号和内容不变。
- 分析完成后追加最后分片和 `EXT-X-ENDLIST`。
- 最终所有 `EXTINF` 之和与 `durationSec` 在允许误差内一致。
- 普通分片接近 6 秒，最后一个分片可以更短。
- 每个 `EXTINF` 四舍五入后都不超过 `EXT-X-TARGETDURATION:6`。
- init 与对应分片可连续解码。
- 所有质量、音轨和字幕的同编号分片覆盖相同时间范围。

### 播放

- Chrome、Firefox、Safari、Edge 首次播放。
- 任意位置拖动。
- 暂停后继续。
- 页面刷新和断点续播。
- 手动切换每个质量后时间线连续。
- 自动 ABR 在限速和恢复网络时正确升降质量。
- 切换音轨和字幕后时间线连续。
- 切换烧录字幕会话后恢复原播放位置。
- 源质量只在全片边界满足条件时转封装，同一版本不会中途切换处理方式。

### 输入格式

- MP4 + H.264 + AAC。
- MKV + H.264 + AAC。
- MKV + H.265 + DTS。
- 4K、1080p、720p 和竖屏视频。
- HDR10、HLG、非方形像素和可变帧率视频。
- 多音轨、多声道、SRT、ASS、PGS 和字体附件。
- 损坏文件和时间戳异常文件。

### 并发与缓存

- 同一分片并发请求只启动一个生成任务。
- 多用户复用相同缓存。
- 转码进程失败后等待者都能收到错误。
- 不返回仍在写入的文件。
- 达到磁盘配额后正确清理。
- 服务重启后残留临时文件可以恢复或删除。

### 硬件与外部访问

- 每种已配置硬件编码器完成真实转码和播放冒烟测试。
- 硬件任务失败后软件回退不发布混合或残缺分片。
- 短期 URL 能被外部播放器和投屏设备读取，过期或撤销后拒绝访问。
- Cookie 和签名 token 均不能越权读取其他会话。
- 原文件下载支持权限检查、Range 和断点续传，且不被 Web 播放器使用。

## 24. 推荐实施顺序

以下步骤属于同一版本，只表示依赖顺序：

1. 完成 ffprobe 基础探测、关键帧增量分析、播放会话和 EVENT 清单。
2. 完成质量梯度、共享分片边界、多 Variant master、手动切换和自动 ABR。
3. 完成独立音轨、HLS 字幕、HDR/SDR、特殊媒体及软硬件编码回退。
4. 完成按需生成、同请求合并、随机拖动、共享缓存、任务回收和磁盘配额。
5. 完成外部播放器、投屏短期 URL、原文件下载、鉴权、指标及全部兼容性测试。

## 25. 最终边界

Apollo 的推荐边界：

```text
Web 播放
→ 始终使用 HLS
→ 提供多质量、自动与手动切换、多音轨和字幕
→ 分片按需生成并缓存

外部播放器与投屏
→ 使用短期签名 HLS URL
→ 不依赖浏览器 Cookie

原文件
→ 只作为服务端转封装或转码输入
→ 不提供 Direct 播放接口
→ 仅通过独立下载接口返回
```

播放始终走同一套 HLS 协议；按需生成、共享缓存和硬件编码用于控制服务器成本，软件编码保证没有硬件时仍能工作。

媒体相关术语及常见值见 [媒体播放术语](./media-glossary.md)。
