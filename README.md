# 🐕 DevVault

> File audit, snapshot, and alert monitor — powered by [watchDog](https://github.com/Mritunjay2005/watchDog)

DevVault watches a directory tree in real time, logs every file-system event to a dated audit log, auto-snapshots changed files, and raises alerts on sensitive file types (`.env`, `.sql`, `.key`, etc.).

---

## Features

| Feature | Detail |
|---|---|
| **Live audit log** | Every Create / Modify / Delete / Rename event written to `logs/audit-YYYY-MM-DD.log` |
| **Auto-snapshot** | Copies any modified/created file to `snapshots/<timestamp>/` before it changes again |
| **Sensitive-file alerts** | Configurable extension list (`.env`, `.sql`, `.pem`) triggers a console banner |
| **Typed handlers** | Separate watchers for `.go`, `.yaml`, `.json`, `.env`, `.sql`, `.md` |
| **Debouncing** | Rapid saves (e.g. editor auto-save) collapsed into one event (default 250 ms) |
| **Session summary** | Prints a per-op count table on Ctrl+C |

---

## Project structure

```
devvault/
├── main.go              # all application logic
├── config.json          # local config (watch ./watched)
├── config.docker.json   # docker config (watch /watch)
├── go.mod
├── go.sum
├── Dockerfile
├── docker-compose.yml
├── devvault.service     # systemd unit
├── watched/             # demo directory to watch
│   ├── src/
│   ├── config/
│   └── assets/
└── logs/                # audit logs written here
```

---

## Quick start (local)

```bash
# 1. Clone / enter the project
cd devvault

# 2. Download dependencies
go mod tidy

# 3. Run
go run . -config config.json

# 4. In another terminal, make some changes
echo "hello" > watched/src/hello.go
touch watched/config/app.yaml
echo "SECRET=abc" > watched/config/.env
```

You'll see live output like:

```
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
  🐕  DevVault — File Audit & Snapshot Monitor
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
  📁  Watching : /home/you/devvault/watched
  📋  Log dir  : ./logs
  ⏱️   Debounce : 250ms
  Press Ctrl+C to stop
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
[10:23:01] 🔵  Created     hello.go
[10:23:04] 🟡  Created     app.yaml
[10:23:07] 🔴  Created     .env

  ┌─────────────────────────────────┐
  │  🚨  ALERT: sensitive file Created │
  │  .env
  └─────────────────────────────────┘
```

---

## Configuration (`config.json`)

```json
{
  "watch_dir":   "./watched",
  "log_dir":     "./logs",
  "debounce_ms": 250000000,       // nanoseconds → 250 ms
  "ignore_dirs": ["vendor", "node_modules", ".git"],
  "alert_on_ext": [".env", ".sql", ".pem", ".key"]
}
```

---

## Deploy — Option 1: Build a binary

```bash
# Build
go build -ldflags="-s -w" -o devvault .

# Run (Linux/macOS)
./devvault -config config.json

# Cross-compile for Linux from macOS/Windows
GOOS=linux GOARCH=amd64 go build -o devvault-linux .
```

Copy `devvault-linux` + `config.json` to your server and run it.

---

## Deploy — Option 2: Docker

```bash
# Build image
docker build -t devvault .

# Run — mount the directory you want to watch
docker run -d \
  --name devvault \
  -v /path/to/your/project:/watch \
  -v $(pwd)/logs:/app/logs \
  -v $(pwd)/snapshots:/app/snapshots \
  devvault
```

View logs:

```bash
docker logs -f devvault
```

---

## Deploy — Option 3: Docker Compose

Edit `docker-compose.yml` to point `./watched` at your real project directory, then:

```bash
docker compose up -d

# Follow logs
docker compose logs -f

# Stop
docker compose down
```

---

## Deploy — Option 4: systemd (Linux server daemon)

```bash
# 1. Build the binary
go build -o devvault .

# 2. Create a dedicated user
sudo useradd -r -s /bin/false devvault

# 3. Install
sudo mkdir -p /opt/devvault/watched /opt/devvault/logs /opt/devvault/snapshots
sudo cp devvault config.json /opt/devvault/
sudo chown -R devvault:devvault /opt/devvault

# 4. Install the service
sudo cp devvault.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable devvault
sudo systemctl start devvault

# 5. Check status
sudo systemctl status devvault
journalctl -u devvault -f
```

---

## Audit log format

Each line in `logs/audit-YYYY-MM-DD.log`:

```
[2026-06-08T10:23:01+05:30] [GO] [Created] path=/home/.../hello.go size=6
[2026-06-08T10:23:04+05:30] [CONFIG] [Created] path=/home/.../app.yaml size=0
```

---

## License

MIT
