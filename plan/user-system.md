# 用户系统

电影是全局共享资源，浏览记录按用户隔开。这一份只定用户身份：谁可以登录，登录后接口怎么认出这个人。观影记录仍按 `plan/watch-history.md`，等用户系统定稿后再把播放记录改成按人存储。

## 资源怎么分

电影不入库、不归属某个用户。分类、文件列表、视频流、字幕仍来自配置里的目录，所有已登录用户看到的是同一套片库。

跟具体某个人有关的数据才进库，并且带 `user_id`。这一期只有用户。之后的播放记录主键是 `(user_id, path)`：同一部电影每人一行位置，A 停在 5分44秒不影响 B。推荐对话也只读当前用户的播放记录。

未登录不能看列表、不能拉流、不能用推荐。登录只证明「是哪个用户」，不限制能看哪些电影。

## 数据库

MySQL 8.4，编排在 `docker-compose.infra.yml`，数据放在命名卷 `mysql-data`。`.env` 里设了 `COMPOSE_FILE=docker-compose.yml:docker-compose.infra.yml`，`make up` 会一起拉起 MySQL；后端在 MySQL 健康检查通过后才启动。端口只绑定 `127.0.0.1`，方便本机用客户端查看。

| 变量 | 位置 | 用途 |
|------|------|------|
| `MYSQL_HOST` / `MYSQL_PORT` / `MYSQL_DATABASE` / `MYSQL_USER` | `.env` | 连接参数，容器内 host 为 `mysql` |
| `MYSQL_PASSWORD` / `MYSQL_ROOT_PASSWORD` | `.env.local` | 密码 |
| `AUTH_JWT_TTL` | `.env` | 令牌有效期，Go duration，30 天写 `720h` |
| `AUTH_JWT_SECRET` | `.env.local` | 签发 JWT 的密钥 |

后端使用 `github.com/go-sql-driver/mysql`，连接串带 `parseTime=true&charset=utf8mb4&loc=UTC`。启动时用 goose 执行 `infra/mysql/sqls` 下未执行过的迁移，版本记录在 `goose_db_version` 表。

### users

```sql
CREATE TABLE users (
  id            BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  username      VARCHAR(32)  NOT NULL,
  password_hash VARCHAR(255) NOT NULL,
  created_at    DATETIME(3)  NOT NULL,
  UNIQUE KEY uk_username (username)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
```

用户名 2 到 32 个字符，只允许字母、数字、下划线。密码 8 到 128 个字符，`password_hash` 是 Argon2id（OWASP 参数 m=19MiB、t=2、p=1），不存明文。没有邮箱、昵称、角色。所有用户权限相同。

电影没有表，也不建会话表。

## 登录态：JWT

登录成功后签发 HS256 JWT。有效期读 `AUTH_JWT_TTL`，不写死；启动时按 Go duration 解析，解析失败或不大于 0 就拒绝启动。当前 `.env` 里是 `720h`（30 天）。载荷：

```json
{ "sub": "42", "iat": 1760000000, "exp": 1762592000 }
```

`sub` 是 `users.id`。使用 `github.com/golang-jwt/jwt/v5`，只接受 HS256。校验只看签名和过期时间，通过后 `sub` 就是 `user_id`，不再查库。视频拖动时会连续打很多次流请求，这样不用每次都访问 MySQL。

令牌放在 Cookie `apollo_token` 里，由浏览器自动带上，前端代码不读这个值。

- `HttpOnly`：页面脚本读不到这枚 Cookie，脚本被注入时也拿不走令牌。
- `SameSite=Lax`：只有访问 Apollo 自己的页面时才带上。别的网站偷偷向这里发请求时，浏览器不附带这枚 Cookie。
- `Path=/`：这个主机下所有路径都带上，包括页面和 `/api/videos/stream`。

播放器用 `<video src="/api/videos/stream?...">` 拉流。这个请求是浏览器自己发的，加不上 `Authorization` 头。Cookie 会随同源请求自动带上，所以流接口也能认出用户。令牌不放进查询参数，避免出现在访问日志和复制出去的链接里。

退出时服务端清掉这枚 Cookie，当前浏览器需要重新登录。令牌如果已经被复制走，在 `AUTH_JWT_TTL` 到期前仍然有效。这里不做提前作废。

## 接口

```
POST /api/auth/register    { "username", "password" }
POST /api/auth/login       { "username", "password" }
POST /api/auth/logout
GET  /api/auth/me
```

注册成功直接写下 Cookie，响应与登录相同：`{ "id", "username" }`。用户名已存在返回 409。用户名或密码不符合规则返回 400。登录失败统一返回 401，不区分用户不存在和密码错误。

除 `register` 和 `login` 以外，`/api` 都先校验 JWT。现有接口走页面同源的 `/api`（开发时 Vite 代理，部署时 nginx 反代），视频地址同样带这个 Cookie，不把令牌放进查询参数。

## 前端

进入应用先请求 `GET /api/auth/me`。401 时整页换成登录，同一页可以切到注册。成功后进入现在的电影和推荐界面。

侧栏底部显示当前用户名和退出。退出调用 `POST /api/auth/logout`，清掉内存里的对话，回到登录页。

请求沿用现在的 `/api` 路径。收到 401 时回到登录页。

## 实施顺序

1. 连接 MySQL、`users` 表迁移、注册登录退出和当前用户接口、JWT 签发与校验。
2. 现有 `/api` 加上登录校验；前端登录页、侧栏用户名和退出。
3. 再改观影记录：播放记录表放进 MySQL，加上 `user_id`，续播和推荐都只使用当前用户的行。
