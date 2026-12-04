# TinyStat-Go

一个简洁轻量的服务状态监控与展示页面程序，使用 **Go + Vue 3 + Tailwind CSS + Lucide Icons** 重构自 [TinyStat](https://github.com/kasuganosoras/TinyStat)。

[🗒️ English](README.md)

## 功能特性

* **多协议服务监控**：支持 HTTP(S)（自定义请求方法、请求头、请求体、期望状态码、响应内容匹配、SSL 验证开关）、TCP、UDP、ICMP Ping
* **90 天可用性时间线**：按自然日历对齐的 90 天状态条、鼠标悬停查看当日事件时间轴与精确在线率
* **多语言与双主题**：内置 `zh`、`en`、`fr`、`de` 四种语言以及 `light` / `dark` 双主题
* **Markdown 支持**：公告横幅与历史事件均支持 Markdown 语法并经过严格 XSS 过滤
* **多渠道状态通知**：支持 Email (SMTP / STARTTLS / SSL)、Discord、Kook（开黑啦）、钉钉（加签）、企业微信、FreeMobile
* **双数据库支持**：默认开箱即用的 SQLite（纯 Go 无 CGO 依赖），同时兼容 MySQL / MariaDB
* **单文件部署**：前端构建产物通过 `embed.FS` 内嵌进 Go 可执行文件
* **安全加固**：CSRF Token 校验、`HttpOnly` + `SameSite=Lax` 会话 Cookie、登录速率限制、全量参数化 SQL 与 HTTP 安全响应头

## 环境需求

* Go >= 1.24（从源码构建）
* Node.js >= 20 与 npm（构建前端）
* 支持 InnoDB 的 MySQL / MariaDB（可选，默认使用 SQLite）

## 构建与安装

1. 克隆仓库：
```bash
git clone https://github.com/kasuganosoras/TinyStat-Go.git
cd TinyStat-Go
```

2. 构建前端资源：
```bash
cd web
npm install
npm run build
cd ..
```

3. 编译 Go 可执行文件：
```bash
go build -o tinystat ./cmd/tinystat
```

4. 复制并编辑配置文件：
```bash
cp config.example.yaml config.yaml
```

5. 创建管理员账户：
```bash
./tinystat createuser
```

6. 启动服务（内置并发监控引擎）：
```bash
./tinystat serve
```

> 默认监听 `http://0.0.0.0:8080`。如需将 Web 与监控进程分离，可使用 `./tinystat serve --no-cron` 搭配 `./tinystat cron`。

## CLI 命令说明

```text
Usage: tinystat [flags] <action>
Flags:
  -config string   配置文件路径 (默认 "config.yaml")
  -no-cron         在 serve 模式下禁用内置监控循环
  -yes             跳过交互确认提示

Actions:
  serve            启动 HTTP 服务与内置监控引擎（默认）
  cron             仅运行后台监控任务
  install          初始化 / 重置数据库表结构
  createuser       创建新管理员用户
  changepassword   修改用户密码
  getconfig        查看站点配置
  setconfig        设置站点配置 <key> <value>
  testnotify       发送测试通知 <channel>
```

## Systemd 服务配置

文件：`/etc/systemd/system/tinystat.service`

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

## 许可证

本项目使用 MIT 协议开源。
