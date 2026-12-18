---
name: pylot
description: 操作 PyLot 桌面任务管理器：新建/修改脚本任务、工作流、定时任务，手动运行与停止，查看脚本/服务日志与运行状态，启停重启长期服务。仅当用户明确要求操作 PyLot 时使用。
license: MIT
disable-model-invocation: true
compatibility: 需要 PyLot 桌面端正在运行且已在「设置 → AI 接入（CLI）」启用本地 API；pylot-cli 已在 PATH（否则用完整路径 W:\WorkSpace\PyLot\build\bin\pylot-cli.exe）。
metadata:
  agent_created: true
---

# PyLot 任务 / 工作流 / 定时操作

**只用 `pylot-cli` 操作。** 不要直接读写 PyLot 的 `script-manager.db`，不要 `taskkill` 或重启 `PyLot.exe`。
CLI 走 PyLot 进程内的本地 HTTP API（仅 127.0.0.1 + Bearer Token），调度器、运行态、界面和飞书通知会同步生效。

## 前置检查

```bash
pylot-cli health
```

- 报「找不到 PyLot 运行时信息 / API token」：让用户在 PyLot「设置 → AI 接入（CLI）」打开本地 API 并保存，再重试。
- 报 `unauthorized (HTTP 401)`：Token 已失效或在设置页点过重置，让用户重新复制 Token，或设置环境变量 `PYLOT_API_TOKEN`。
- `pylot-cli` 不在 PATH 时用完整路径 `W:\WorkSpace\PyLot\build\bin\pylot-cli.exe`。
- 不确定命令或字段时执行 `pylot-cli schema`（JSON：全部命令、端点、字段、graph 格式、脱敏约定）。

## 输出与错误约定

- 成功：stdout 为缩进 JSON；失败：stderr `error: <消息> (HTTP <状态码>)`，退出码 1。
- 运行状态值：`running | success | error | timeout | killed`。
- 状态码含义：400 参数/校验错误；401 Token 无效；403 无权限（admin 删除权限未开启）；404 不存在；409 冲突（正在运行 / 删除被工作流引用）。

## 命令速查

| 需求 | 命令 |
|---|---|
| 看所有脚本 / 单个脚本 | `pylot-cli scripts ls` / `pylot-cli scripts get <id>` |
| 新建脚本 | `pylot-cli scripts create --name N --script PATH --interpreter PATH --workdir DIR [--mode script\|module\|custom] [--args STR] [--description D] [--list ID] [--timeout SEC] [--env K=V]... [--cron CRON]` |
| 修改脚本（只发改动字段） | `pylot-cli scripts update <id> [同上字段] [--unset-env K]...` |
| 删除脚本 | `pylot-cli scripts delete <id> --yes` |
| 运行脚本 | `pylot-cli scripts run <id> [--args STR] [--wait] [--follow] [--timeout 10m]` |
| 停止脚本 | `pylot-cli scripts stop <id>` |
| 看脚本日志 | `pylot-cli scripts logs <id> [--record ID] [--lines N] [--follow] [--timeout 10m]` |
| 最近运行记录 | `pylot-cli runs ls [--limit N]` / `pylot-cli runs get <recordId>` / `pylot-cli runs watch <recordId> [--follow]` |
| 正在运行 | `pylot-cli running` |
| 服务列表 / 详情 | `pylot-cli services ls` / `pylot-cli services get <id>` |
| 重启 / 启动 / 停止服务 | `pylot-cli services restart <id>` / `services start <id>` / `services stop <id>` |
| 看服务日志 | `pylot-cli services logs <id> [--lines N]` |
| 脚本列表 | `pylot-cli lists ls` / `pylot-cli lists create <name>` |
| 工作流 | `pylot-cli workflows ls \| get <id> \| create --name N --graph FILE\|- \| update <id> [--name N] [--graph FILE\|-] \| delete <id> --yes \| run <id> [--wait] \| stop <id> \| runs <id>` |
| 工作流某次运行的节点 | `pylot-cli workflow-runs nodes <workflowRunId>` |
| 定时任务 | `pylot-cli schedules ls \| add (--script ID \| --workflow ID) --cron CRON [--disabled] \| update <id> [--cron CRON] [--enable\|--disable] [--script ID\|--workflow ID] \| delete <id> --yes` |
| 写操作审计 | `pylot-cli audit [--limit N]` |
| 机器可读说明 | `pylot-cli schema` |

## 脚本任务要点

- `--script` 是脚本路径（`.py`）；`--interpreter` 是解释器（通常是项目 `.venv\Scripts\python.exe`）；`--workdir` 是工作目录（相对路径/导入的基准）。
- `--mode custom` 时 `--script` 填完整命令（如 `python -m pkg run`），`--workdir` 必填，`--interpreter` 忽略。
- `--args` 是固定参数（命令行规则解析，支持带引号参数）；`run --args` 可临时覆盖。
- `--env K=V` 写入脚本私有环境变量；`update` 时 CLI 会先取回现有键再合并，只改传入的键，`--unset-env K` 删除键。
- `--list ID` 归属脚本列表，先 `lists ls` 查已有列表。
- `--cron` 会在创建脚本后自动加一条启用定时，输出 `{script, schedule}`。

## 工作流要点

graph JSON（`--graph -` 从 stdin 读）：

```json
{
  "nodes": [
    { "id": "n1", "scriptId": 3, "x": 0, "y": 0 },
    { "id": "n2", "scriptId": 4, "x": 0, "y": 0 }
  ],
  "edges": [{ "source": "n1", "target": "n2" }]
}
```

- `x` / `y` 只用于界面展示，填 0 即可；执行顺序由 `edges` 决定，必须是有向无环图。
- 所有 `scriptId` 必须已存在（先用 `scripts ls` 查真实 id，不要猜）。
- 按层并发，任一节点失败则后续层不再执行；`workflows run --wait` 输出 `{run, nodes}`，节点里的 `runRecordId` 可交给 `runs get` 看该节点完整日志。

## 定时任务要点

- cron 是 5 位标准表达式（分 时 日 月 周），如 `"0 9 * * 1-5"` = 工作日 9:00，`"30 8 * * *"` = 每天 8:30。
- `add` 立即生效（注册到进程内调度器），不需要重启 PyLot。
- `schedules ls` 返回 `id / scriptId / workflowId / targetName / targetType / cronExpr / enabled / nextRun / upcomingRuns`。
- 改 cron、启停、改绑目标统一用 `schedules update <id>`；`--enable` 与 `--disable` 互斥。
- 工作流定时内部用负 `scriptId` 存储，CLI 已封装：创建/改绑工作流用 `--workflow ID`，不要在命令里手写负数。

## 运行与日志要点

- `scripts run <id>` 默认立即返回 `{scriptId, recordId, status:"running"}`；`--wait` 等到终态并输出完整运行记录（含 `logOutput`）；`--follow` 额外把日志增量打到 stderr（stdout 仍是最终 JSON）。
- `scripts logs <id>` 默认取最新一条运行记录；脚本从未运行过会报错。加 `--follow` 可在脚本运行中持续跟随直到结束（日志增量走 stderr，结束时 stdout 输出完整记录 JSON）；`--record ID` 看指定记录。
- 正在运行的任务不能重复运行（409），先 `running` 或 `runs ls` 查看。
- 运行日志是脚本原始输出，可能包含脚本自己打印的敏感信息，转述给用户前注意。

## 服务（长期运行进程）要点

- `services ls` 返回每个服务的 `id / name / command / workDir / port / url / autoStart / running / status / pid / lastError`。`status` 取值：`starting | running | stopping | exited | failed | stopped`。
- `services restart <id>` 会先停止进程树、等待进程退出和端口释放（最多 5 秒），再重新启动；返回最新的服务信息（含新 PID/状态/错误）。如果服务本来没在跑，restart 等同于 start。
- `services start <id>` / `services stop <id>` 同样返回最新服务信息；端口冲突、命令解析失败等会直接报错（stderr）。
- `services logs <id> [--lines N]` 返回日志条目数组（`{id, line, isError, timestamp}`）。**服务日志是 PyLot 本次会话的内存缓冲（最多 1000 行），PyLot 重启或服务重新启动后会清空**；需要留存请让用户从界面日志或其他方式归档。
- 服务运行状态变更会实时反映到 PyLot 界面（Wails 事件），不会有额外确认步骤。
- 服务目前只支持查看/启停重启/日志，不支持通过 CLI 新建或删除服务（只能看已有服务；需要新建请让用户在 PyLot 界面操作）。

## 安全 / 脱敏规则（务必遵守）

- API 返回的 `privateEnv`、`envSnapshot` 中所有值都是 `<redacted>`。`scripts update` / PATCH 回传 `<redacted>` 会保留原值，不会清除密钥。
- 不要读 `%LOCALAPPDATA%\PyLot\api_token` 内容并展示给用户或写入其他文件；CLI 会自动读取（环境变量 `PYLOT_API_TOKEN` / `PYLOT_API_URL` 可覆盖）。
- 删除类操作需要 `--yes`，且 PyLot 设置里必须开启「删除权限」；被工作流引用的脚本不能删（409）。
- 所有写操作记入 audit（`pylot-cli audit`）；通过 CLI 新建/运行的任务会立刻出现在 PyLot 界面并触发飞书通知。

## 常见需求 → 做法

1. **「建一个每天 9 点的任务」**：确认脚本路径、venv 解释器和 workdir → `scripts create ... --cron "0 9 * * *"` → 检查返回的 `script.id` 和 `schedule.id`。
2. **「跑一下并给我看日志」**：`scripts run <id> --wait --follow`，stdout 的 JSON 里取 `status` / `logOutput`（失败时看日志末尾错误）。
3. **「改定时」**：`schedules ls` 按 `targetName` 找到 `id` → `schedules update <id> --cron "..." --enable`。
4. **「把 A、B 串成工作流」**：`scripts ls` 拿 id → 生成 graph.json → `workflows create --name ... --graph graph.json` → 可选 `schedules add --workflow <id> --cron "..."`。
5. **用户说「跑失败了」**：`runs ls --limit 10` 找最新记录 → `runs get <recordId>` 看 `logOutput`；工作流任务用 `workflows runs <id>` + `workflow-runs nodes <runId>` 定位失败节点。
6. **用户说「重启一下某个服务 / 服务挂了」**：`services ls` 按 `name` 找 `id` → `services logs <id> --lines 100` 看报错 → `services restart <id>` → 检查返回的 `running/status/pid/lastError`。

## 不要做

- 不要直接读写 `W:\WorkSpace\PyLot\build\bin\script-manager.db`（或任何 PyLot 数据库文件），也不要 `taskkill` / 重启 / 拉起 `PyLot.exe`。
- 不要绕过 CLI 自己手写 HTTP 请求（接口需要 Bearer Token 和回环 Host 校验，且没有 CORS 头）；排查 CLI 问题时才考虑 `curl`。
- 不要猜测脚本 / 工作流 / 定时 / 记录 id，先 `ls` 查。
