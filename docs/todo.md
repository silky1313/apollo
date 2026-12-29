# 紧急且重要（按照先后顺序排序）

## 监控

当前服务的稳定性很弱，所以我我们以监控需求优先，先确定播放的稳定性再说

- [x] 播放与转码状态查看：方案见 `docs/plan/playback-streams.md`。设置页查看当前播放会话、转码 head 与分片缓存。
- [x] 查询log太麻烦了，来个轻量级的trace log方案。方案见 `docs/plan/observability.md` 第一步。
- [x] 增加服务端的性能监控，cpu，内存，gpu啥的。方案见同文档第二步、第三步。（第二步 Profile 已完成，第三步 Metrics 暂不做）

## 其他

- [x] 播放会话追踪与孤儿转码回收：参照 Kyoo `tracker.go`，按 `clientId` 追踪活跃流与分片位置。切音轨或画质、拖动超过 100 个分片、客户端闲置超时后终止无用流或孤儿 `Head`；无人观看且超过保留期后移除 `FileStream` 并清理 `transcodeDir`。
- [x] 长期偏好记忆：按用户保存 Agent 写入的明确偏好，跨对话保留；推荐先读记忆，再用观看历史。改口时同主题更新 content，不保留旧版本，不从观看状态自动生成。设置页只读展示。
- [x] 设置页当前功能太多，可以来个二级菜单栏选择具体设置项
- [x] Web 端搜索框：片库页按文件名全库搜索，点击直接播放。复用现有搜索逻辑并新增 protected 端点；`/internal/agent/videos/search` 仍是 Agent 专用。
- [x] v键盘隐藏打开字幕
- [x] 暂停的时候也应该回收播放器的状态栏
- [x] 前端重构，当前前端太丑了，丑到爆炸
- [x] 推荐直接开播：`search_videos` 命中在对话里变成播放卡片，点击走现有 collection + path 播放页；片库外推荐仍是文本。
- [x] TMDB 工具：Agent 用 TMDB 回答评分、演职员与简介，并推荐片库外的片子（保持文本，不出播放卡片）；API key 走 `.env.local`，不进仓库。豆瓣也可以，这个具体实现我还不太清楚
- [x] ASS/SSA 特效字幕原样渲染：播放页用 `JASSUB` 画布层渲染 `.ass` / `.ssa`，与 `PgsSubtitle` 并列并复用时间偏移；用 `MediaInfoResult.Fonts`（`GetAttachment`）还原内嵌字体、排版与特效，不再转 VTT。
- [x] GPU 硬件加速转码：参照 Kyoo `hwaccel.go`，在 `config` 配置加速后端（默认 CPU，支持 `videotoolbox` / `nvenc` / `vaapi` / `qsv`）与编码预设，补齐 `video_stream.go` 的硬件编解码与缩放；解码回退时衔接像素格式转换与 GPU 缩放滤镜。
- [x] readme增加一些截图，体现功能
- [x] 前端做国际化，可以选择中英文
- [ ] 支持更多模型：当前仅支持 DeepSeek
- [ ] 历史记录功能可以考虑做
- [x] 左边增加可以折叠

# 不紧急不重要（按照先后顺序排序）

- [ ] 跳过片头片尾：章节名能对上时用 `intro` / `credits` / `recap` / `preview` 在进度条标出区间，可选手动或自动跳过。没有章节名时补 Kyoo 音频指纹，同一部剧 OP/ED 对上后标记 `firstAppearance`，新片头至少看一次。
- [ ] 进度条预览图：按固定间隔抽帧合成 sprite，用 WebVTT 对时间，拖动或悬停进度条时出预览。
- [ ] 快捷键、关闭字幕与同目录连播：保持点击文件直接播放。补播放/暂停（`Space` / `K`）、快进快退（`←/→` ±5s、`J/L` ±10s）、音量、全屏（`F`）、切换字幕（`C`）与关闭字幕；同目录按文件顺序支持上一集/下一集（`P` / `N`）与片尾自动连播。
- [ ] 观影洞察：Agent 从 `video_view_history` 与 `media_info` 读统计，生成总时长、偏好、弃剧率的周报，不单独做页面。生成一个观影记录，不过这种功能感觉优先级非常非常低
