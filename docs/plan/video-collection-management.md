# Video Collection 持久化与设置页

## 目标

- Video Collection 独立持久化，数据库成为运行时唯一数据源。
- `video_view_history` 关联 Video Collection ID；重命名保留历史，删除时同步硬删除历史。
- 设置页支持 Video Collection 新增、编辑、删除。

## 决定

- Video Collection 是全局媒体配置，不按用户隔离；接口沿用现有登录鉴权，权限分级不在本次范围。
- 普通视频路由和 API 继续使用 `collection` name，避免改动现有链接和 Agent 协议。
- 数据库是 Video Collection 唯一来源；移除 `video.folders`、`VIDEO_FOLDERS` 及启动同步逻辑。
- 当前仅为 dev 环境，不迁移旧数据；修改基线后直接重建数据库。
- 删除时 Video Collection 和关联历史都硬删除。同名重新新增时自然创建新 Video Collection ID。
- 用户新增或更新的路径保存为清理后的绝对路径；必须存在且是目录。允许多个 Video Collection 指向同一路径。
- 不根据目录是否为空、路径或视频是否暂时缺失自动修改 Video Collection 或历史。
- 不创建 MySQL 外键，关联完整性由业务事务保证。

## 数据模型

直接修改 `infra/mysql/sqls/V1__baseline.sql`，不新增迁移版本。

```sql
CREATE TABLE video_collections (
  id         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  name       VARCHAR(128) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
  path       VARCHAR(1024) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id),
  UNIQUE KEY uk_video_collections_name (name)
);
```

`video_view_history`：

- `collection_name` 改为 `video_collection_id BIGINT UNSIGNED NOT NULL`。
- 主键改为 `(user_id, video_collection_id, path)`。
- 保留 `idx_user_updated (user_id, updated_at)`，新增 `idx_history_video_collection (video_collection_id)`。
- `updated_at` 由 MySQL 在更新时自动刷新。
- 不添加 `FOREIGN KEY`、`REFERENCES` 或外键 `CONSTRAINT`。

## 运行一致性

- 不执行启动检查、同步或自动清理。
- 删除 Video Collection 与关联历史在同一数据库事务中硬删除。
- 观看进度写入时锁定并确认 Video Collection 仍有效，避免删除与上报并发后重新产生孤儿记录。
- 目录为空、路径或视频缺失时只返回当前读取错误，不修改数据库。

## 服务端改造

### DAO

- 新增 `dao/video_collection.go`：按 ID/name 查询、列表、新增、更新、锁定及单表硬删除。
- `dao/video_view_history.go` 仅按 `video_collection_id` 操作历史单表。
- `dao/mysql.go` 注册 repository 和基于 Context 传递事务的 Transactor。

### Service

- 新增 `VideoCollectionService`：
  - Video Collection CRUD、name/path 校验。
  - name 冲突校验；在事务内编排 Video Collection/history 级联硬删除。
- `VideoService` 不再持有配置快照；每次操作通过 Video Collection repository 解析存在且已配置的 Video Collection。
- `VideoViewHistoryService` 负责 name/ID 解析及历史与 Video Collection 的结果组装；写入时在事务内锁定 Video Collection。
- 文件浏览、播放、字幕、搜索及历史校验均只使用存在且已配置的 Video Collection。

### Handler 与路由

新增受登录保护的接口：

```text
GET    /api/settings/videos/collections
POST   /api/settings/videos/collections
PUT    /api/settings/videos/collections/:id
DELETE /api/settings/videos/collections/:id
```

- 列表响应：`[{ id, name, path }]`，按 ID 升序。
- POST/PUT 请求：`{ name, path }`。
- POST 返回 `201` 和新记录；PUT 返回更新后记录；DELETE 返回 `204`。
- name 为空、超过 128 字符或 path 无效返回 `400`；name 冲突返回 `409`；ID 不存在返回 `404`。
- `GET /api/videos/collections` 保持 `[{ name }]` 契约，只返回已配置项。

## 前端改造

- `web/src/api/index.ts` 增加设置页 Video Collection CRUD。
- `web/src/types/index.ts` 区分视频列表 Video Collection 与带 `id/path` 的设置项。
- `SettingsPage.tsx`：
  - 展示 name/path 列表。
  - 支持新增、编辑、保存、取消。
  - 删除前二次确认。
  - 请求中禁用重复提交，展示加载、空状态和接口错误。
- CRUD 成功后重新加载列表；视频页无需改变路由结构。

## 配置与文档

- 删除服务端 `MediaConfig`、`video.folders`、Compose 的 `VIDEO_FOLDERS` 和相关测试配置。
- 更新 `.env`、`README.md`：Video Collection 统一从设置页维护。
- 增加 Video Collection 相关中英文错误文案。

## 并行实施

评审通过后启动两个 subagent 并行修改：

- 后端：仅修改 `server/`、`infra/mysql/`、`locales/` 及后端单元测试。
- 前端：启动 subagent 时显式指定 Muse Wonder，不使用默认模型；仅修改 `web/`，实现 API、类型和设置页。
- 主 agent：修改 Compose、`.env`、README、fixture、E2E 和 Plan，负责接口对齐、集成检查及最终验证。

两个 subagent 不修改同一文件；接口以本 Plan 为准，跨端调整由主 agent 统一处理。

## 实施顺序

1. 修改 `V1__baseline.sql` 并调整测试 fixture，重建 dev 数据库。
2. 实现 Video Collection DAO 及历史关联改造。
3. 改造 Video Collection/Video/Video View History Service 和依赖组装。
4. 增加设置接口、错误文案和路由。
5. 实现设置页 CRUD。
6. 更新配置说明、README 和 `docs/plan/todo.md`。
7. 完成测试后将本文件改名为 `video-collection-management.md`。

## 验收

- 单元测试覆盖 name 冲突、删除后同名新增产生新 ID、重命名、级联硬删除和删除/进度并发。
- 路由测试覆盖四个设置接口和原视频接口。
- E2E 覆盖：
  - fixture 中的 Video Collection 可正常浏览。
  - 新增 Video Collection 后可浏览；重命名后原历史保留并返回新 name。
  - 删除后 Video Collection 及关联历史均不存在，视频接口返回不存在。
  - 服务重启后设置页修改仍保留。
- 执行 `make test`、前端 build/lint、`E2E_AGENT=0 make e2e-dev` 全部通过。

## 不在本次范围

- 管理员角色和 Video Collection 级权限。
- 在线修改 Docker volume。
- 扫描媒体目录建立文件索引。
- 清理暂时不存在的单个视频历史。
