# 部署到 WSL 的 Docker

本机只当 Docker 客户端，镜像在 WSL 里的 Docker 引擎上构建和运行。代码留在本机，不用推到远端再 clone。

当前这台机器：

- SSH：`ssh -p 2222 silky@192.168.0.115`
- Docker context 名字：`wsl`
- 片库：`/mnt/g/dufs/dufs/vedio`，挂进容器后是 `/media`
- 页面：`http://192.168.0.115:5173`
- 显卡：RTX 4060，转码后端 `nvenc`

`make up` 仍然走本机引擎。`make up-wsl` 才连这台 WSL。

## 引擎怎么连

在本机创建 context，不要把它设成默认：

```bash
docker context create wsl --docker "host=ssh://silky@192.168.0.115:2222"
docker --context wsl info
```

Compose 在本机读取项目文件，把构建上下文传到 WSL。构建和容器都发生在 WSL。绑定挂载看的是 WSL 上的路径，不是本机路径。

WSL 上需要：

- 用户能直接跑 `docker`，已加入 `docker` 组
- NVIDIA 容器运行时。`docker run --gpus all` 能看到显卡还不够，还要能加载 `libnvcuvid.so.1` 和 `libnvidia-encode.so.1`。`docker-compose.gpu.yml` 里设置了 `NVIDIA_DRIVER_CAPABILITIES=all`，否则只有 `nvidia-smi`，没有 CUDA 解码和 NVENC

## SSH 端口转发

`ssh -p 2222 silky@192.168.0.115` 和上面的 docker context 走的是 Windows portproxy：本机 `0.0.0.0:2222` 转发到 WSL 的 `192.168.100.2:22`（WSL 里的 sshd 只监听 22）。监听器由 IP Helper 服务（`iphlpsvc`）托管，规则持久化在注册表 `HKLM\SYSTEM\CurrentControlSet\Services\PortProxy\v4tov4`。防火墙有入站放行规则 `WSL SSH 2222`。

连不上时依次查：

- `netsh interface portproxy show all`：规则是否还在、后端端口是不是 22
- `netstat -ano | findstr :2222`：`0.0.0.0:2222` 是否 LISTENING
- `netsh int ipv4 show excludedportrange protocol=tcp`：2222 是否被 WinNAT 圈占

第三个坑在这台机器上实际发生过：动态端口范围被改宽成 1024–15377（Windows 默认 49152–65535），WinNAT 圈占段落到了低端口并盖住 2222，监听器永远起不来。管理员修复（也封装在 `fix-wsl-ssh.ps1`）：

```powershell
net stop winnat
net stop iphlpsvc
net start iphlpsvc
net start winnat
```

重启电脑后 WinNAT 会重新圈占，可能复发；根治办法是把动态端口范围恢复默认（改完重启生效）：

```powershell
netsh int ipv4 set dynamicport tcp start=49152 num=16384
```

另外 WSL 的 IP 重启后可能变，先 `wsl hostname -I` 确认，再更新 portproxy 规则的 `connectaddress`。这台机器的 `wsl-static-ip.sh` 在发行版启动时会给 eth0 固定加 `192.168.100.2/24`，转发目标就是这个固定地址，不随 DHCP 变。

重启后 WSL 虚拟机默认不运行，sshd 随之消失。用计划任务在用户登录时拉起并保活（`wsl-autostart.ps1`：常驻 WSL、等 sshd 就绪、幂等重建转发规则）：

```powershell
schtasks /create /tn "WSL Autostart" /tr "powershell.exe -NoProfile -ExecutionPolicy Bypass -File c:\work\code\wsl-autostart.ps1" /sc onlogon /rl highest /f
```

`ssh.service` 已 enable，发行版一起动 sshd 就上线，无需额外处理。

## 配置文件

远程部署只用 `.env.wsl.local`。这个文件在 `.gitignore` 里，不提交。

以 `.env` 为底，把 `.env.local` 里的密钥抄进去，再改这几项：

```text
COMPOSE_FILE=docker-compose.yml:docker-compose.infra.yml:docker-compose.observability.yml:docker-compose.observability.host.yml:docker-compose.gpu.yml
MEDIA_ROOT=/mnt/g/dufs/dufs/vedio
VIDEO_SERVER_CORS_ALLOWED_ORIGINS=http://localhost:5173,http://192.168.0.115:5173
```

`COMPOSE_FILE` 末尾的 `docker-compose.gpu.yml` 把 GPU 交给 video-server，并把 `PLAYBACK_HWACCEL_NAME` 设为 `nvenc`。

浏览器从哪个地址打开页面，`VIDEO_SERVER_CORS_ALLOWED_ORIGINS` 里就要有这个来源。少了的话，接口会直接 403。本机的 `.env` 只放行 `http://localhost:5173`，不要把局域网地址写进去。

编排文件里没有 `env_file`。`make up-wsl` 通过 `--env-file .env.wsl.local` 给 `${...}` 赋值，容器要读的变量写在 `docker-compose.yml` 的 `environment` 里。

## 启动和停止

在仓库根目录：

```bash
make up-wsl
make down-wsl
```

`make up-wsl` 会先在本机编译 Web 和 Agent 的产物，再在 WSL 上构建并后台启动。Flyway 的 SQL 打进 `apollo-flyway` 镜像，不从 WSL 磁盘挂迁移目录。MySQL 数据在 WSL 的 Docker 卷 `apollo_mysql-data` 里。

构建 `FROM` 镜像时，匿名令牌由运行 `make` 的本机 Docker 客户端向 `https://auth.docker.io/token` 请求。这个请求只认进程里的 `HTTPS_PROXY`。macOS 系统代理和 WSL 守护进程上的 Clash 都不会被用到。没走代理时，`auth.docker.io` 会被解析到污染地址，连接直接被拒绝，看起来像拉基础镜像失败。本机 Clash 监听 `127.0.0.1:7897` 时这样启动：

```bash
HTTPS_PROXY=http://127.0.0.1:7897 HTTP_PROXY=http://127.0.0.1:7897 make up-wsl
```

## 片库和页面

在设置里新增片库时，绝对路径填容器里的 `/media`。宿主机上的 `/mnt/g/dufs/dufs/vedio` 在容器里不存在，填那个路径会报「路径必须是现存目录」。

页面用 HTTP 打开。播放器不能调用 `crypto.randomUUID()`，那个接口只在 HTTPS 或 localhost 上可用。现在的客户端 ID 用 `crypto.getRandomValues()` 生成。

端口发布在 WSL 里。Windows 把 `5173` 转到局域网之后，其他电脑才能打开 `http://192.168.0.115:5173`。只在 Windows 本机打开时用 `http://localhost:5173`，这个来源也要留在 CORS 列表里。
