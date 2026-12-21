# PyLot 本地 CLI（pylot-cli）

供本机的其他 AI / 脚本操作 PyLot：新建脚本、新建工作流、改定时、触发运行、查看日志。
所有操作都走 PyLot 进程内的本地 HTTP API（复用桌面端 App 方法），因此调度器、运行态、界面和飞书通知保持同步。

## 架构

```
其他 AI / 终端 ──► pylot-cli.exe ──HTTP 127.0.0.1 + Bearer Token──► PyLot 进程内 API ──► App 方法
```

- 只监听 `127.0.0.1`，不暴露到局域网。
- 所有请求必须携带 `Authorization: Bearer <token>`，并校验 `Host` 为回环地址（防 DNS rebinding / 浏览器跨站请求）。
- 响应不设置任何 CORS 头。
- 写操作记录到 `api_audit` 表（保留最近 500 条，7 天清理），可通过 `pylot-cli audit` 查看。

## 启用

1. PyLot 桌面端 →「设置 → AI 接入（CLI）」。
2. 打开「本地 API」，按需设置端口（默认 17321，`0` 为自动分配）和「删除权限」。
3. 点「保存接入设置」，Token 会自动生成并写入 `%LOCALAPPDATA%\PyLot\api_token`；端口与 PID 写入 `%LOCALAPPDATA%\PyLot\runtime.json`。
4. 「重置」会立即作废旧 Token。

权限范围（同一 Token）：

| 操作 | 需要 |
|---|---|
| 查询脚本/工作流/定时/日志/运行状态 | Token（read） |
| 新建/修改脚本、工作流、定时 | Token（write） |
| 手动运行 / 停止（脚本、工作流、服务启停重启） | Token（run） |
| 删除脚本 / 工作流 / 定时 | Token + 设置中开启「删除权限」（admin） |

## 构建与安装

发布包（GitHub Releases）同时提供 `PyLot.exe` 与 `pylot-cli.exe`：下载 `pylot-cli.exe` 后把所在目录加入 PATH，或复制到 PATH 中的目录（例如 `%USERPROFILE%\.pi\agent\bin`）。

从源码构建：

```powershell
cd W:\WorkSpace\PyLot
go build -o build\bin\pylot-cli.exe .\cmd\pylot-cli
```
CLI 默认从 `%LOCALAPPDATA%\PyLot\` 读取端口与 Token，也可用环境变量覆盖：

- `PYLOT_API_URL`（如 `http://127.0.0.1:17321`）
- `PYLOT_API_TOKEN`

## 给其他 AI 用：Skill

`skills/pylot/SKILL.md` 是本仓库里的 skill 源文件，已安装到 Pi 用户技能目录：

```powershell
copy W:\WorkSpace\PyLot\skills\pylot\SKILL.md "$env:USERPROFILE\.pi\agent\skills\pylot\SKILL.md"
```

frontmatter 设了 `disable-model-invocation: true`：模型不会自动调用，必须用户显式 `/skill:pylot` 才加载（若客户端支持按名称 @ 提及，则通过 @/命令触发）。Skill 内容覆盖了前置检查、命令速查、字段与 graph 格式、脱敏与安全规则、常见需求做法。
其他使用 Agent Skills 规范的客户端（如 Claude Code）可把同一目录复制到对应的 skills 目录（如 `~/.claude/skills/pylot/`）。

## 常用命令

所有命令输出 JSON（便于其他 AI 解析）；错误写到 stderr 且退出码非 0。

```powershell
pylot-cli version                    # CLI 版本（JSON）
pylot-cli health                     # 连通性 / PyLot 版本 / 是否具备 admin
pylot-cli schema                       # 机器可读的命令/端点清单
pylot-cli scripts ls
pylot-cli scripts create --name 净值日报 --script W:\x\daily.py `
  --interpreter W:\x\.venv\Scripts\python.exe --workdir W:\x --cron "0 9 * * 1-5"
pylot-cli scripts run 3 --wait --follow
pylot-cli scripts logs 3 --lines 100
pylot-cli runs ls --limit 10
pylot-cli runs get 1234

pylot-cli workflows create --name 日报流水线 --graph graph.json
pylot-cli workflows run 2 --wait

pylot-cli schedules ls
pylot-cli schedules add --workflow 2 --cron "30 8 * * *"
pylot-cli schedules update 4 --cron "0 10 * * *" --enable
pylot-cli schedules delete 4 --yes

pylot-cli services ls
pylot-cli services restart 1
pylot-cli services logs 1 --lines 100
```

工作流 `graph.json` 格式（与界面保存的 Graph 一致，x/y 仅用于界面展示）：

```json
{
  "nodes": [{ "id": "n1", "scriptId": 3, "x": 0, "y": 0 }],
  "edges": [{ "source": "n1", "target": "n2" }]
}
```

## 脱敏约定

- 脚本的 `privateEnv` 与运行记录的 `envSnapshot` 在 API 输出中所有值均为 `<redacted>`。
- `PATCH /api/v1/scripts/{id}` 回传 `<redacted>` 会保留已存原值；`privateEnv` 整体替换，未出现的键会被移除。
  使用 `pylot-cli scripts update <id> --env K=V` / `--unset-env K` 时 CLI 会自动合并现有键，不会误删。
- 运行日志 `logOutput` 原样返回：脚本如果自己打印了密钥，日志里会有。

## 日志说明

- **脚本日志**：存在 `run_records.log_output`，运行中会持续追加写入。`pylot-cli scripts logs <id>` 读取最新一条运行记录的完整日志；`pylot-cli scripts logs <id> --follow` 或 `pylot-cli runs watch <recordId> --follow` 会把新增日志增量输出到 stderr，直到运行结束。
- **服务日志**：来自 PyLot 进程内的会话级内存缓冲（每个服务最多 1000 行，包含 stdout/stderr 标记），**PyLot 重启或服务重新 Start 会清空**；`pylot-cli services logs <id> [--lines N]` 读取。

## HTTP 端点

完整清单见 `pylot-cli schema`。摘要：

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/health` | 连通性 / 版本（`version`）/ 是否具备 admin |
| GET | `/api/v1/running` | 正在运行的脚本与工作流 |
| GET | `/api/v1/audit?limit=50` | 写操作审计 |
| GET/POST | `/api/v1/scripts` | 列表 / 新建 |
| GET/PATCH/DELETE | `/api/v1/scripts/{id}` | 详情 / 修改 / 删除(admin) |
| POST | `/api/v1/scripts/{id}/run` | 手动运行，返回 `recordId`（可带 `{"args":"..."}`） |
| POST | `/api/v1/scripts/{id}/stop` | 停止 |
| GET | `/api/v1/scripts/{id}/runs` | 顶层运行历史（不含日志正文） |
| GET | `/api/v1/runs?limit=30` | 最近顶层运行（脚本 + 工作流） |
| GET | `/api/v1/runs/{recordId}` | 运行详情（含 `logOutput`） |
| GET/POST | `/api/v1/script-lists` | 脚本列表 |
| GET/POST | `/api/v1/workflows` | 工作流（`graph` 为对象） |
| GET/PATCH/DELETE | `/api/v1/workflows/{id}` | 详情 / 修改 / 删除(admin) |
| POST | `/api/v1/workflows/{id}/run` / `stop` | 运行 / 停止 |
| GET | `/api/v1/workflows/{id}/runs` | 运行历史（含节点概览） |
| GET | `/api/v1/workflow-runs/{id}/nodes` | 某次运行的节点状态与 `runRecordId` |
| GET/POST | `/api/v1/schedules` | 列表（含 `nextRun`）/ 新建（`scriptId` 或 `workflowId` + `cronExpr`） |
| PATCH/DELETE | `/api/v1/schedules/{id}` | 改 cron / 启停 / 改绑 / 删除(admin) |
| GET | `/api/v1/services` | 服务列表（含运行状态、PID、端口/URL、最后错误） |
| GET | `/api/v1/services/{id}` | 服务详情 |
| GET | `/api/v1/services/{id}/logs?limit=N` | 服务日志（会话内存缓冲，可取末尾 N 行） |
| POST | `/api/v1/services/{id}/restart` / `start` / `stop` | 重启（等待停止与端口释放后启动）/ 启动 / 停止，返回最新服务信息 |

错误响应统一为 `{"error": "..."}`，状态码：400 校验失败、401 Token 无效、403 无权限或 Host 非法、404 不存在、409 运行中冲突或删除被工作流引用。

## 实现位置与测试

- `internal/apiconfig/` — `%LOCALAPPDATA%\PyLot` 下的 runtime/token 文件格式与 Token 生成。
- `internal/api/` — HTTP 服务、鉴权中间件、脱敏、路由与处理函数。
- `api_config.go` / `api_services.go` — App 侧的 API 配置读写、服务启停与审计适配。
- `cmd/pylot-cli/` — CLI 客户端。
- `frontend/src/components/SettingsView.vue` — 「AI 接入（CLI）」设置区块。
- Wails 事件 `data:changed` — 通过 CLI 写入后通知前端刷新脚本/定时列表。
- `skills/pylot/SKILL.md` — 给其他 AI 使用的 skill 源文件。

```powershell
go test ./internal/api/ ./cmd/pylot-cli/ ./internal/db/
```
