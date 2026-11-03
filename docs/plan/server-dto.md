# Server DTO 命名与集中管理

## 目标

- 保留 `server/internal/dto`，集中管理 handler 和 service 的边界数据结构。
- DTO 只承载数据，业务判断留在 service。
- 保持路由、状态码和 JSON 协议不变。

## 命名规则

- DTO 后缀仅允许 `Request`、`Response`、`Query`、`Params`、`Result`。
- `Request`、`Query` 表示 HTTP 输入；`Params` 表示 service 输入。
- `Result` 表示 service 输出，可在结构一致时直接作为 HTTP 响应。
- `Response` 只用于与 Result 不同的协议响应，禁止创建字段相同的重复类型。
- `Request`、`Params` 包含用例动作，不跨创建、更新等操作复用通用类型。
- 后缀前只保留必要业务语义，不使用 `DTO`、`Input`、`Details`、`Info`、`Item`、`Record` 等结尾。
- DTO 包内不允许无后缀类型。

## 改造

- 新增 `.cursor/rules/dto-naming.mdc`，作用于 `server/**/*.go`。
- 将 handler 的 Request、Response、Query 移入 `internal/dto`。
- 用户：`User` 改为 `UserResult`，直接用于注册、登录和当前用户响应。
- Video Collection：使用 `CreateVideoCollectionRequest`、`UpdateVideoCollectionRequest`、对应 Params 及两个 Result。
- 视频：`FileInfo`、`VideoHit`、`Subtitle` 改为 `VideoResult`、`VideoSearchResult`、`SubtitleResult`。
- 观看历史：使用 `UpdateVideoViewHistoryParams`、`VideoViewProgressResult`、`VideoViewHistoryResult` 及分类 Result。
- `history.go` 改为 `video_view_history.go`；观看状态和续播计算移入 service。
- 更新 handler/service 接口、调用点和测试。

## 验收

- `internal/dto` 中全部类型使用白名单后缀且不包含业务方法。
- handler/service 不再自行定义边界结构。
- `make test`、`make e2e-dev` 通过，接口 JSON 保持不变。
