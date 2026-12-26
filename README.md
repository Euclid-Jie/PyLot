<div align="center">

# PyLot

**Windows 桌面端 Python 脚本调度、DAG 工作流与本地服务管理系统**

[![Release](https://img.shields.io/github/v/release/Euclid-Jie/PyLot?color=blue)](https://github.com/Euclid-Jie/PyLot/releases)
[![License: MIT](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)
[![Platform](https://img.shields.io/badge/Platform-Windows%2010%2F11-0078D6?logo=windows)](https://github.com/Euclid-Jie/PyLot/releases)
[![Wails v2](https://img.shields.io/badge/Built%20with-Wails%20v2%20%2B%20Go%20%2B%20Vue%203-42b883)](https://wails.io)

**简体中文** | [English](README_EN.md)

</div>

---

**PyLot** 是一个轻量、免安装的 Windows 桌面端 Python 脚本调度管理工具。它把分散的 Python 脚本、虚拟环境解释器、运行参数、环境变量、cron 定时策略、DAG 工作流依赖、常驻服务和历史日志统一收进一个本地应用，消除手动开终端、拼命令、跑完忘记看日志的重复工作；同时内置本地 HTTP API 与 `pylot-cli`，可安全接入 AI Agent 实现自动化编排。

## 功能概览

| 模块 | 功能 |
|------|------|
| **脚本** | 注册 Python 脚本，自动发现 `.venv` 解释器，配置参数与环境变量，手动运行并查看实时日志和历史记录 |
| **工作流** | 将多个脚本连成有向无环图（DAG），按拓扑排序分层并发执行，失败即止 |
| **定时任务** | 用 cron 表达式调度任意脚本或工作流，统一视图管理所有调度规则 |
| **服务** | 托管需要长期运行的本地进程（API 服务、监听器、守护进程），支持开机/随应用自启与实时日志 |
| **系统托盘** | 关闭主窗口后调度持续运行，左键点图标直接打开主窗口，托盘图标实时反映执行状态 |
| **通知** | 可选接入飞书 `lark-cli`，脚本或工作流执行结束后推送结果 |
| **本地 CLI（AI 接入）** | 进程内 `127.0.0.1` HTTP API + `pylot-cli`，供本机 AI Agent / 脚本管理任务与日志；默认关闭，Bearer Token 鉴权 |

---

## 界面预览

**脚本管理**

![脚本管理](docs/screenshots/scripts.png)

**工作流编辑器**

![工作流编辑器](docs/screenshots/workflow.png)

**定时任务**

![定时任务](docs/screenshots/schedule.png)

**服务管理**

![服务管理](docs/screenshots/services.png)

---

## 安装与下载

前往 [Releases](https://github.com/Euclid-Jie/PyLot/releases) 页面下载最新版本的 **`PyLot.exe`**，双击运行即可，无需安装，无需额外配置运行环境。

如需使用命令行客户端或接入 AI Agent，可同时下载 **`pylot-cli.exe`** 并放到 `PATH` 中的目录，然后在 PyLot「设置 → AI 接入（CLI）」启用本地 API，详见 [docs/pylot-cli.md](docs/pylot-cli.md)。

数据库文件（`script-manager.db`）会创建在与 exe 相同的目录下。**建议将 exe 放在一个固定的文件夹里，而不是桌面或下载目录。**

---

## 快速上手

1. 启动 PyLot，进入 **设置** 页，按需配置主题、字体和全局 `.env` 路径。
2. 在左侧脚本列表里点击 **+** 新建一个分组（如“数据处理”）。
3. 在分组中新增脚本，选择 `.py` 文件路径——PyLot 会自动推断虚拟环境解释器（向上查找 `.venv` 目录）和工作目录。
4. 确认配置后点击 **运行**，在底部日志面板查看输出。
5. 如果需要定时执行，点击脚本名右侧的时钟图标，添加 cron 规则。
6. 多个脚本有先后依赖时，进入 **工作流** 页进行 DAG 编排。
7. 长期运行的本地进程（如本地 API、代理服务）进入 **服务** 页托管。

关闭主窗口后应用会最小化到系统托盘，调度继续运行。左键点击托盘图标直接显示并聚焦窗口；右键菜单里选择 **退出程序** 才会真正退出。

---

## 功能说明

### 脚本

每个脚本记录包含：

- **解释器路径**：指向 `python.exe` 或虚拟环境中的 `python.exe`。
- **工作目录**：脚本运行时的 `cwd`。
- **启动模式**：`script`（直接运行 `.py` 文件）、`module`（`python -m` 方式，自动转换模块名）或 `custom`（直接执行完整命令）。
- **固定参数 / 临时参数**：可在每次运行时临时覆盖。
- **超时**：若脚本超过指定秒数无任何输出，自动终止并标记 `timeout`。
- **私有 `.env`**：单脚本独有的环境变量，会覆盖全局同名变量。
- **程序说明**：自由文本字段，记录用途、来源和注意事项。

脚本列表支持自定义分组，分组可重命名、排序和删除（删除不会影响脚本）。**运行历史**保存在 SQLite 中，默认保留最近 7 天，每次运行的完整日志随记录一起存储。

### 工作流

工作流使用可视化画布编辑有向无环图（DAG）：

- 从脚本列表拖拽节点到画布，用连线表达先后依赖。
- 执行时按拓扑排序分层：同层节点并发运行，依赖层等待前层全部完成。
- 任意节点失败，后续未执行的节点标记为“未执行”并中止。
- 双击节点可跳转到对应脚本配置。
- 工作流可复制、可单独配置定时任务。

历史运行视图展示每次执行的节点状态、耗时、各节点日志，失败时自动定位到第一个失败节点。

### 定时任务

定时任务页合并展示所有脚本和工作流的调度规则，基于 cron 表达式驱动。支持在主窗口关闭后托盘常驻执行，随时启停单条调度规则。

### 服务

服务用于托管需要**持续运行**的本地进程：

- 填写名称、启动命令（支持相对路径和命令行参数）和工作目录。
- 可选配置端口号（http / https），PyLot 会监测端口状态并在端口冲突时提示。
- 开启 **跟随 PyLot 启动** 后，PyLot 启动完成即自动拉起该服务。
- 实时查看 stdout / stderr 日志，重启服务时会等待端口释放后再启动。

服务状态：`starting` → `running` → `stopping` → `stopped / exited / failed`

> 一次性任务请使用脚本或工作流，服务仅适合需要持续运行的进程。

### 环境变量

PyLot 支持两级环境变量：

- **全局 `.env`**：在设置页指定 `.env` 文件路径，所有脚本运行时都会注入。
- **脚本私有 `.env`**：在脚本配置中以 JSON 格式填写，只对该脚本生效，同名变量优先级高于全局。

运行时，PyLot 会将系统环境变量、全局 `.env` 和私有 `.env` 三者合并后传入子进程，并自动注入 `PYTHONIOENCODING=utf-8` 避免中文乱码。

### 通知（可选）

PyLot 支持通过 [lark-cli](https://github.com/chyroc/lark_cli) 在脚本或工作流执行结束后发送飞书消息。在设置页填写 `lark-cli` 路径和接收人 OpenID 即可启用。不配置时此功能静默跳过。

### 本地 CLI（AI 接入）

在设置页「AI 接入（CLI）」启用后，PyLot 会在进程内启动一个只监听 `127.0.0.1` 的 HTTP API，配套命令行客户端 `pylot-cli` 让本机的 AI Agent / 脚本直接操作 PyLot：

- 新建/修改脚本任务、工作流（graph JSON）、定时任务，手动运行/停止，查询运行状态与日志，管理长期服务（查看日志、启动/停止/重启）。
- 所有操作复用桌面端 App 方法：调度逻辑、运行态、界面刷新（Wails 事件 `data:changed`）和飞书通知与手动操作一致。
- **鉴权**：`Authorization: Bearer <token>` + 回环 Host 校验，不返回 CORS 头；Token 在启用时自动生成，存于 `%LOCALAPPDATA%\PyLot\api_token`，可在设置页复制或重置。
- **权限**：读取 / 修改 / 运行由 Token 控制；删除类操作需在设置页额外开启「删除权限」。
- **脱敏**：API 返回的脚本 `privateEnv`、运行 `envSnapshot` 的值统一为 `<redacted>`，回传占位符会保留原值。
- **审计**：写操作记入 `api_audit` 表（最近 500 条，7 天清理），可通过 `pylot-cli audit` 查看。

```powershell
pylot-cli version
pylot-cli health
pylot-cli scripts create --name 净值日报 --script W:\x\daily.py --interpreter W:\x\.venv\Scripts\python.exe --workdir W:\x --cron "0 9 * * 1-5"
pylot-cli scripts run 3 --wait --follow
pylot-cli schedules ls
```

完整命令、HTTP 端点、脱敏约定，以及给其他 AI 使用的 Skill（`skills/pylot/SKILL.md`，设置了 `disable-model-invocation`，必须显式调用、不会自动触发）见 [docs/pylot-cli.md](docs/pylot-cli.md)。

---

## 数据与存储

| 内容 | 位置 |
|------|------|
| 脚本配置、运行历史、日志 | exe 同目录的 `script-manager.db`（SQLite） |
| 全局 `.env` 路径、通知配置 | 同上，存入数据库 |
| 本地 CLI API 开关 / 端口 / 权限 / Token | 同上，存入数据库 `global_config`；端口与 Token 另写入 `%LOCALAPPDATA%\PyLot\{runtime.json,api_token}` 供 `pylot-cli` 读取 |
| API 写操作审计 | 同上，`api_audit` 表（最近 500 条，7 天清理） |
| 窗口大小、主题、字体 | 浏览器 `localStorage`（Wails WebView2） |
| 服务日志缓冲 | 内存，PyLot 退出后清空 |

历史运行日志默认保留 **7 天**，启动时自动清理过期记录。

---

## 从源码构建

**依赖**

- Go 1.21+
- Node.js 18+
- [Wails CLI v2](https://wails.io/docs/gettingstarted/installation)：`go install github.com/wailsapp/wails/v2/cmd/wails@latest`

**构建**

```bash
# 桌面端
wails build

# CLI 客户端（可选，产物在 build/bin/pylot-cli.exe）
go build -o build/bin/pylot-cli.exe ./cmd/pylot-cli
```

产物位于 `build/bin/` 目录下。

**开发模式**（热重载）

```bash
wails dev
```

---

## 技术栈

| 层 | 技术 |
|----|------|
| 桌面框架 | [Wails v2](https://wails.io)（Go + WebView2） |
| 后端 | Go，SQLite（[modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite)，纯 Go，无 CGo） |
| 前端 | Vue 3 + Vite + Pinia |
| 定时调度 | [robfig/cron v3](https://github.com/robfig/cron) |
| 系统托盘 | [fyne.io/systray](https://github.com/fyne-io/systray)（维护 fork，支持左键/右键分开绑定） |

---

## 注意事项

- **仅支持 Windows**。进程树终止（`taskkill /F /T`）、端口检测（`GetExtendedTcpTable`）和进程快照（`CreateToolhelp32Snapshot`）均使用 Windows API。
- PyLot 以**单实例**运行，重复启动时会激活已有窗口。
- 退出应用时，PyLot 会并发终止所有运行中的脚本和服务，最多等待 5 秒，超时后强制退出。进程终止不会弹出控制台窗口。
- 请勿直接删除或移动 `script-manager.db`，所有脚本配置均存储于此。

---

## License

[MIT](LICENSE) © 2026 WeiJie Ou
