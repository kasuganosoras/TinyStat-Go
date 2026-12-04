# TinyStat-Go

A simple, lightweight service status page and uptime monitor written in **Go** and **Vue 3** (with Tailwind CSS & Lucide Icons), refactored from [TinyStat](https://github.com/kasuganosoras/TinyStat).

[🗒️ 中文介绍](README_zh.md)

## Features

* **Multi-protocol Monitoring**: HTTP(S) (custom method, headers, body, status code, response body, SSL verification), TCP, UDP, and ICMP ping
* **90-Day Uptime Timeline**: Calendar-aligned 90-day status bars with hover incident breakdown and accurate uptime percentage
* **Multi-language & Theme**: Built-in `zh`, `en`, `fr`, `de` locales and `light` / `dark` themes
* **Markdown Support**: Rich, XSS-sanitized Markdown for broadcast banners and past incident logs
* **Multi-channel Notifications**: Email (SMTP / STARTTLS / SSL), Discord, Kook, DingTalk (signed), WeCom, and FreeMobile
* **Dual Database Support**: SQLite (zero-dependency, default) and MySQL / MariaDB
* **Single Binary Deployment**: Frontend assets embedded directly into the Go binary via `embed.FS`
* **Security Hardened**: CSRF token verification, `HttpOnly` + `SameSite=Lax` sessions, login rate limiting, parameterized SQL, and security headers

## Requirements

* Go >= 1.24 (for building from source)
* Node.js >= 20 & npm (for building the frontend)
* MySQL / MariaDB with InnoDB (optional; SQLite works out of the box)

## Build & Installation

1. Clone the repository:
```bash
git clone https://github.com/kasuganosoras/TinyStat-Go.git
cd TinyStat-Go
```

2. Build the frontend:
```bash
cd web
npm install
npm run build
cd ..
```

3. Build the Go binary:
```bash
go build -o tinystat ./cmd/tinystat
```

4. Create and edit your configuration file:
```bash
cp config.example.yaml config.yaml
```

5. Create an admin user:
```bash
./tinystat createuser
```

6. Start the server (includes built-in monitoring loop):
```bash
./tinystat serve
```

> By default, the server listens on `http://0.0.0.0:8080`. You can also run `./tinystat cron` separately with `./tinystat serve --no-cron`.

## CLI Commands

```text
Usage: tinystat [flags] <action>
Flags:
  -config string   Path to configuration file (default "config.yaml")
  -no-cron         Disable built-in monitoring loop in serve mode
  -yes             Skip confirmation prompts

Actions:
  serve            Start HTTP server and built-in monitor (default)
  cron             Run monitor worker only
  install          Initialize/reset database tables
  createuser       Create a new admin user
  changepassword   Change user password
  getconfig        Print site config
  setconfig        Set site config <key> <value>
  testnotify       Send test notification <channel>
```

## Systemd Service

File: `/etc/systemd/system/tinystat.service`

```ini
[Unit]
Description=TinyStat-Go Service
After=network.target

[Service]
WorkingDirectory=/opt/tinystat
ExecStart=/opt/tinystat/tinystat -config /opt/tinystat/config.yaml serve
Restart=always
RestartSec=5s

[Install]
WantedBy=multi-user.target
```

## License

This project is open source under the MIT license.
