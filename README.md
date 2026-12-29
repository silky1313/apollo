# Apollo

Apollo is a self-hosted local media library. It browses and plays videos on disk, remembers watch progress, and uses an AI agent to recommend titles from the library and watch history.

[中文文档](README.zh.md)

## Features

- Multi-folder libraries and filename search
- HTTP Range playback, resume, and watch history
- Subtitle selection and timing offset
- Per-user accounts and isolated data
- Streaming AI chat with DeepSeek
- Agent tools for library search, watch history, and optional TMDB lookups
- Chinese / English UI
- Docker Compose startup and Flyway migrations

### Library

Browse collections, open folders, and search by filename.

![Library](docs/images/readme/library-en.png)

![Folder](docs/images/readme/files-en.png)

### Playback

Play a file directly, resume from the last position, and adjust subtitles.

![Player](docs/images/readme/player-en.png)

### AI recommendations

Ask the agent for a title. It can search the library, read watch history, and look up TMDB when a key is configured.

![Agent](docs/images/readme/agent-en.png)

### Settings

Manage media folders and inspect active playback and transcode cache.

![Libraries](docs/images/readme/settings-en.png)

![Playback status](docs/images/readme/streams-en.png)

## Quick start

### 1. Requirements

- Docker
- Docker Compose v2
- Make (optional)

Building the Web and Agent Server images needs Node.js 22. Running Video Server locally also needs Go 1.24.

### 2. Media root

Set the host media root in `.env`:

```dotenv
MEDIA_ROOT=/Users/your-name/Media
```

- The directory is mounted read-only at `/media` in the video-server container.
- After startup, add a Video Collection in Settings.
- Example: host `Media/Movies` maps to `/media/Movies`.

### 3. Secrets

Create `.env.local` in the project root:

```dotenv
MYSQL_PASSWORD=<database password>
MYSQL_ROOT_PASSWORD=<database root password>
AUTH_JWT_SECRET=<long random string>
AGENT_INTERNAL_TOKEN=<long random string>
AI_API_KEY=<DeepSeek API key>
TMDB_API_KEY=<TMDB API Read Access Token or v3 API key>
```

- `.env.local` is gitignored.
- Ports, model name, and database name live in `.env`.
- `TMDB_API_KEY` is optional. Without it, the agent can still search the library and read watch history.
- Compose builds `MYSQL_DSN` from these variables. A standalone Video Server needs a full go-sql-driver DSN.

### 4. Start

```bash
make up
```

Without Make:

```bash
npm run image:prepare
docker compose --env-file .env --env-file .env.local up --build
```

- Open <http://localhost:5173>.
- Register an account on first use.
- Switch language from the login page or Settings → General.

Stop:

```bash
make down
```

## Commands

```bash
make up            # build and start all services
make down          # stop services
make logs-video-server # Video Server logs
make logs-agent-server # Agent Server logs
make logs-nginx    # web gateway logs
make test          # Video Server checks and unit tests
make e2e           # rebuild the test environment and run E2E
```

- `make e2e` deletes the current Compose volumes and recreates the database.
- Live agent tests call the model and incur cost.
- Skip live model calls with `E2E_AGENT=0 make e2e`.

## Layout

```text
apollo/
├── agent-server/   # agent chat service and tools
├── infra/          # MySQL migrations and Nginx config
├── library/        # agent loop and chat protocol
├── locales/        # server-side Chinese and English copy
├── video-server/   # Go API, auth, media, and watch history
├── test/           # E2E tests and fixtures
├── web/            # React + Vite frontend
├── docker-compose.yml
└── docker-compose.infra.yml
```

- Nginx is the single entry point.
- `/api/agent/*` goes to Agent Server.
- Other `/api/*` routes go to Video Server.
- Both services share MySQL.
- Media directories are mounted read-only into Video Server.

## Development checks

```bash
# Video Server
make test

# Node workspace (Agent Server, shared protocol, and Web)
npm ci
npm run build
npm test
npm run lint
```

- Video Server defaults live in `video-server/config.yaml`.
- Environment variables override the same keys, for example `mysql.log_level` maps to `MYSQL_LOG_LEVEL`.

## Media formats

- Video index: MP4, MKV, AVI, WebM, FLV, MOV
- Subtitles: SRT, ASS, VTT

Playback still depends on the container and codecs the browser can decode.
