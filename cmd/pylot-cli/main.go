// pylot-cli is a small command line client for the local PyLot HTTP API.
// It discovers the listening port and bearer token from the files PyLot writes
// under %LOCALAPPDATA%\PyLot (see internal/apiconfig). Output is always JSON.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"script-manager/internal/apiconfig"
	"script-manager/internal/version"
)

type client struct {
	base  string
	token string
	httpc *http.Client
}

type apiError struct {
	Status  int
	Message string
}

func (e *apiError) Error() string {
	return fmt.Sprintf("%s (HTTP %d)", e.Message, e.Status)
}

func newClient() (*client, error) {
	base := strings.TrimRight(strings.TrimSpace(os.Getenv("PYLOT_API_URL")), "/")
	if base == "" {
		info, err := apiconfig.ReadRuntime()
		if err != nil || info.Port <= 0 {
			return nil, fmt.Errorf("找不到 PyLot 运行时信息 (%s)：PyLot 可能未运行，或未在「设置 → AI 接入」中启用 CLI API", apiconfig.RuntimeFilePath())
		}
		base = fmt.Sprintf("http://127.0.0.1:%d", info.Port)
	}
	token := strings.TrimSpace(os.Getenv("PYLOT_API_TOKEN"))
	if token == "" {
		token = apiconfig.ReadTokenFile()
	}
	if token == "" {
		return nil, fmt.Errorf("找不到 API token（%s 或环境变量 PYLOT_API_TOKEN）：请在 PyLot「设置 → AI 接入」中启用并查看 Token", apiconfig.TokenFilePath())
	}
	return &client{
		base:  base,
		token: token,
		httpc: &http.Client{Timeout: 30 * time.Second},
	}, nil
}

func (c *client) do(method, path string, body any) (json.RawMessage, error) {
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, c.base+path, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.httpc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("无法连接 PyLot (%s)：%w", c.base, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		var e struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(raw, &e) == nil && e.Error != "" {
			return nil, &apiError{Status: resp.StatusCode, Message: e.Error}
		}
		return nil, &apiError{Status: resp.StatusCode, Message: strings.TrimSpace(string(raw))}
	}
	return json.RawMessage(raw), nil
}

func printRaw(raw json.RawMessage) {
	var buf bytes.Buffer
	if err := json.Indent(&buf, raw, "", "  "); err != nil {
		fmt.Println(string(raw))
		return
	}
	fmt.Println(buf.String())
}

func printAny(v any) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		fmt.Println("null")
		return
	}
	fmt.Println(string(b))
}

// tracker wraps a FlagSet and records which flags were explicitly provided.
type tracker struct {
	fs  *flag.FlagSet
	set map[string]bool
}

func newTracker(name string) *tracker {
	fs := flag.NewFlagSet(name, flag.ExitOnError)
	fs.SetOutput(os.Stderr)
	return &tracker{fs: fs, set: map[string]bool{}}
}

func (t *tracker) parse(args []string) {
	if err := t.fs.Parse(args); err != nil {
		os.Exit(2)
	}
	t.fs.Visit(func(f *flag.Flag) { t.set[f.Name] = true })
}

func (t *tracker) has(name string) bool { return t.set[name] }

type kvFlag map[string]string

func (k kvFlag) String() string { return "" }

func (k kvFlag) Set(v string) error {
	i := strings.Index(v, "=")
	if i <= 0 {
		return fmt.Errorf("expected KEY=VALUE, got %q", v)
	}
	k[v[:i]] = v[i+1:]
	return nil
}

// multiFlag collects repeated string flags.
type multiFlag []string

func (m *multiFlag) String() string { return strings.Join(*m, ",") }

func (m *multiFlag) Set(v string) error {
	*m = append(*m, v)
	return nil
}

func splitID(args []string, cmd string) (int, []string, error) {
	if len(args) == 0 {
		return 0, nil, fmt.Errorf("用法: pylot-cli %s <id> [flags]", cmd)
	}
	id, err := atoiPositive(args[0])
	if err != nil {
		return 0, nil, fmt.Errorf("无效的 id: %q", args[0])
	}
	return id, args[1:], nil
}

func atoiPositive(s string) (int, error) {
	var v int
	if _, err := fmt.Sscanf(strings.TrimSpace(s), "%d", &v); err != nil || v <= 0 {
		return 0, errors.New("invalid id")
	}
	return v, nil
}

func parseDurationFlag(v string) (time.Duration, error) {
	v = strings.TrimSpace(v)
	if v == "" || v == "0" {
		return 0, nil
	}
	return time.ParseDuration(v)
}

func requireYes(yes bool, what string) error {
	if !yes {
		return fmt.Errorf("删除%s需要显式加上 --yes 确认", what)
	}
	return nil
}

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		fmt.Print(usageText)
		return
	}
	switch args[0] {
	case "-h", "--help", "help":
		fmt.Print(usageText)
		return
	case "version", "--version", "-v":
		printAny(map[string]string{"name": "pylot-cli", "version": version.Version})
		return
	case "schema":
		printAny(schemaDoc())
		return
	}

	resource := args[0]
	rest := args[1:]
	var err error
	switch resource {
	case "health":
		err = cmdHealth()
	case "running":
		err = cmdRunning()
	case "audit":
		err = cmdAudit(rest)
	case "scripts":
		err = cmdScripts(rest)
	case "runs":
		err = cmdRuns(rest)
	case "workflows":
		err = cmdWorkflows(rest)
	case "workflow-runs":
		err = cmdWorkflowRuns(rest)
	case "schedules":
		err = cmdSchedules(rest)
	case "services":
		err = cmdServices(rest)
	case "lists":
		err = cmdLists(rest)
	default:
		err = fmt.Errorf("未知命令 %q，运行 pylot-cli --help 查看用法", resource)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func cmdHealth() error {
	c, err := newClient()
	if err != nil {
		return err
	}
	raw, err := c.do("GET", "/api/v1/health", nil)
	if err != nil {
		return err
	}
	printRaw(raw)
	return nil
}

func cmdRunning() error {
	c, err := newClient()
	if err != nil {
		return err
	}
	raw, err := c.do("GET", "/api/v1/running", nil)
	if err != nil {
		return err
	}
	printRaw(raw)
	return nil
}

func cmdAudit(args []string) error {
	t := newTracker("audit")
	limit := t.fs.Int("limit", 50, "返回条数")
	t.parse(args)
	c, err := newClient()
	if err != nil {
		return err
	}
	raw, err := c.do("GET", fmt.Sprintf("/api/v1/audit?limit=%d", *limit), nil)
	if err != nil {
		return err
	}
	printRaw(raw)
	return nil
}

const usageText = `pylot-cli — PyLot 本地 CLI（输出均为 JSON）

版本：
  version / --version           输出 CLI 版本（JSON）

连接方式：
  从 %LOCALAPPDATA%\PyLot\runtime.json 读取端口、从 api_token 读取 Token；
  可用环境变量 PYLOT_API_URL / PYLOT_API_TOKEN 覆盖。
  需先在 PyLot「设置 → AI 接入」中启用。

查询：
  health                        检查连接与权限
  running                       查看正在运行的脚本/工作流
  audit [--limit N]             查看 API 写操作审计

脚本：
  scripts ls
  scripts get <id>
  scripts create --name N --script PATH --interpreter PATH --workdir DIR
                 [--mode script|module|custom] [--args STR] [--description D]
                 [--list ID] [--timeout SEC] [--env K=V]... [--cron CRON]
  scripts update <id> [同上字段] [--unset-env K]...
  scripts delete <id> --yes
  scripts run <id> [--args STR] [--wait] [--follow] [--timeout 10m]
  scripts stop <id>
  scripts logs <id> [--record ID] [--lines N] [--follow] [--timeout 10m]
                                                默认最后一条运行记录；--follow 增量跟随到结束

运行记录：
  runs ls [--limit N]
  runs get <recordId>
  runs watch <recordId> [--follow] [--timeout 10m]

工作流（graph: {"nodes":[{"id","scriptId","x","y"}],"edges":[{"source","target"}]}）：
  workflows ls | get <id>
  workflows create --name N --graph FILE|-
  workflows update <id> [--name N] [--graph FILE|-]
  workflows delete <id> --yes
  workflows run <id> [--wait] [--timeout 30m]
  workflows stop <id>
  workflows runs <id>
  workflow-runs nodes <workflowRunId>

定时任务：
  schedules ls
  schedules add (--script ID | --workflow ID) --cron "0 9 * * 1-5" [--disabled]
  schedules update <id> [--cron CRON] [--enable|--disable] [--script ID|--workflow ID]
  schedules delete <id> --yes

脚本列表：
  lists ls
  lists create <name>

服务（长期运行进程；日志为本次会话内存缓冲）：
  services ls | get <id>
  services restart <id> | start <id> | stop <id>
  services logs <id> [--lines N]

示例：
  pylot-cli scripts create --name 净值日报 --script W:\x\daily.py --interpreter W:\x\.venv\Scripts\python.exe --workdir W:\x --cron "0 9 * * 1-5"
  pylot-cli scripts run 3 --wait --follow
  pylot-cli workflows create --name 日报流水线 --graph graph.json
  pylot-cli schedules update 2 --cron "30 8 * * *" --enable
`
