package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"script-manager/internal/apiconfig"
	"script-manager/internal/version"
)

// --- scripts ---

func cmdScripts(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("用法: pylot-cli scripts ls|get|create|update|delete|run|stop|logs")
	}
	action, rest := args[0], args[1:]
	switch action {
	case "ls":
		return cmdScriptsList()
	case "get":
		return cmdScriptGet(rest)
	case "create":
		return cmdScriptCreate(rest)
	case "update":
		return cmdScriptUpdate(rest)
	case "delete":
		return cmdScriptDelete(rest)
	case "run":
		return cmdScriptRun(rest)
	case "stop":
		return cmdScriptStop(rest)
	case "logs":
		return cmdScriptLogs(rest)
	default:
		return fmt.Errorf("未知子命令 scripts %s", action)
	}
}

func cmdScriptsList() error {
	c, err := newClient()
	if err != nil {
		return err
	}
	raw, err := c.do("GET", "/api/v1/scripts", nil)
	if err != nil {
		return err
	}
	printRaw(raw)
	return nil
}

func cmdScriptGet(args []string) error {
	id, _, err := splitID(args, "scripts get")
	if err != nil {
		return err
	}
	c, err := newClient()
	if err != nil {
		return err
	}
	raw, err := c.do("GET", fmt.Sprintf("/api/v1/scripts/%d", id), nil)
	if err != nil {
		return err
	}
	printRaw(raw)
	return nil
}

func cmdScriptCreate(args []string) error {
	t := newTracker("scripts create")
	name := t.fs.String("name", "", "脚本名称（必填）")
	scriptPath := t.fs.String("script", "", "脚本路径；custom 模式下为完整命令")
	interpreter := t.fs.String("interpreter", "", "解释器路径")
	workDir := t.fs.String("workdir", "", "工作目录")
	mode := t.fs.String("mode", "script", "启动模式 script|module|custom")
	fixedArgs := t.fs.String("args", "", "固定参数")
	description := t.fs.String("description", "", "说明")
	listID := t.fs.Int("list", 0, "所属脚本列表 ID")
	timeout := t.fs.Int("timeout", 0, "超时秒数，0 表示不限制")
	cron := t.fs.String("cron", "", "创建后同时添加定时（5 位 cron 表达式）")
	env := kvFlag{}
	t.fs.Var(env, "env", "环境变量 KEY=VALUE，可重复")
	t.parse(args)

	payload := map[string]any{
		"name":            strings.TrimSpace(*name),
		"description":     *description,
		"interpreterPath": *interpreter,
		"workDir":         *workDir,
		"scriptPath":      *scriptPath,
		"launchMode":      *mode,
		"fixedArgs":       *fixedArgs,
		"listId":          *listID,
		"timeoutSeconds":  *timeout,
	}
	if len(env) > 0 {
		payload["privateEnv"] = map[string]string(env)
	}
	c, err := newClient()
	if err != nil {
		return err
	}
	created, err := c.do("POST", "/api/v1/scripts", payload)
	if err != nil {
		return err
	}
	if strings.TrimSpace(*cron) == "" {
		printRaw(created)
		return nil
	}
	var obj struct {
		ID int `json:"id"`
	}
	if err := json.Unmarshal(created, &obj); err != nil || obj.ID == 0 {
		printRaw(created)
		return fmt.Errorf("脚本已创建，但无法解析 id，未添加定时")
	}
	sched, err := c.do("POST", "/api/v1/schedules", map[string]any{
		"scriptId": obj.ID,
		"cronExpr": *cron,
		"enabled":  true,
	})
	if err != nil {
		printAny(map[string]any{"script": json.RawMessage(created), "scheduleError": err.Error()})
		return fmt.Errorf("脚本 %d 已创建，但添加定时失败: %w", obj.ID, err)
	}
	printAny(map[string]any{"script": json.RawMessage(created), "schedule": json.RawMessage(sched)})
	return nil
}

func cmdScriptUpdate(args []string) error {
	id, rest, err := splitID(args, "scripts update")
	if err != nil {
		return err
	}
	t := newTracker("scripts update")
	name := t.fs.String("name", "", "脚本名称")
	scriptPath := t.fs.String("script", "", "脚本路径；custom 模式下为完整命令")
	interpreter := t.fs.String("interpreter", "", "解释器路径")
	workDir := t.fs.String("workdir", "", "工作目录")
	mode := t.fs.String("mode", "", "启动模式 script|module|custom")
	fixedArgs := t.fs.String("args", "", "固定参数")
	description := t.fs.String("description", "", "说明")
	listID := t.fs.Int("list", 0, "所属脚本列表 ID")
	timeout := t.fs.Int("timeout", 0, "超时秒数")
	env := kvFlag{}
	t.fs.Var(env, "env", "设置/覆盖环境变量 KEY=VALUE，可重复")
	var unsetEnv multiFlag
	t.fs.Var(&unsetEnv, "unset-env", "删除环境变量 KEY，可重复")
	t.parse(rest)

	fieldMap := map[string]any{
		"name":        name,
		"script":      scriptPath,
		"interpreter": interpreter,
		"workdir":     workDir,
		"mode":        mode,
		"args":        fixedArgs,
		"description": description,
		"list":        listID,
		"timeout":     timeout,
	}
	jsonKeys := map[string]string{
		"name":        "name",
		"script":      "scriptPath",
		"interpreter": "interpreterPath",
		"workdir":     "workDir",
		"mode":        "launchMode",
		"args":        "fixedArgs",
		"description": "description",
		"list":        "listId",
		"timeout":     "timeoutSeconds",
	}
	payload := map[string]any{}
	for flagName, ptr := range fieldMap {
		if !t.has(flagName) {
			continue
		}
		switch v := ptr.(type) {
		case *string:
			payload[jsonKeys[flagName]] = *v
		case *int:
			payload[jsonKeys[flagName]] = *v
		}
	}
	c, err := newClient()
	if err != nil {
		return err
	}
	if t.has("env") || len(unsetEnv) > 0 {
		rawExisting, err := c.do("GET", fmt.Sprintf("/api/v1/scripts/%d", id), nil)
		if err != nil {
			return err
		}
		var existing struct {
			PrivateEnv map[string]string `json:"privateEnv"`
		}
		if err := json.Unmarshal(rawExisting, &existing); err != nil {
			return err
		}
		merged := map[string]string{}
		for k, v := range existing.PrivateEnv {
			merged[k] = v // 原样回传 <redacted>，服务端会保留旧值
		}
		for k, v := range env {
			merged[k] = v
		}
		for _, k := range unsetEnv {
			delete(merged, k)
		}
		payload["privateEnv"] = merged
	}
	if len(payload) == 0 {
		return fmt.Errorf("没有要更新的字段，使用 --help 查看可用参数")
	}
	raw, err := c.do("PATCH", fmt.Sprintf("/api/v1/scripts/%d", id), payload)
	if err != nil {
		return err
	}
	printRaw(raw)
	return nil
}

func cmdScriptDelete(args []string) error {
	id, rest, err := splitID(args, "scripts delete")
	if err != nil {
		return err
	}
	t := newTracker("scripts delete")
	yes := t.fs.Bool("yes", false, "确认删除")
	t.parse(rest)
	if err := requireYes(*yes, "脚本"); err != nil {
		return err
	}
	c, err := newClient()
	if err != nil {
		return err
	}
	raw, err := c.do("DELETE", fmt.Sprintf("/api/v1/scripts/%d", id), nil)
	if err != nil {
		return err
	}
	printRaw(raw)
	return nil
}

func cmdScriptRun(args []string) error {
	id, rest, err := splitID(args, "scripts run")
	if err != nil {
		return err
	}
	t := newTracker("scripts run")
	runArgs := t.fs.String("args", "", "临时参数（替代固定参数）")
	wait := t.fs.Bool("wait", false, "等待运行结束并输出最终运行记录")
	follow := t.fs.Bool("follow", false, "等待运行结束并把日志增量输出到 stderr")
	timeout := t.fs.Duration("timeout", 0, "等待超时，如 10m（0 不限）")
	t.parse(rest)

	c, err := newClient()
	if err != nil {
		return err
	}
	raw, err := c.do("POST", fmt.Sprintf("/api/v1/scripts/%d/run", id), map[string]any{"args": *runArgs})
	if err != nil {
		return err
	}
	if !*wait && !*follow {
		printRaw(raw)
		return nil
	}
	var started struct {
		RecordID int `json:"recordId"`
	}
	if err := json.Unmarshal(raw, &started); err != nil || started.RecordID == 0 {
		printRaw(raw)
		return fmt.Errorf("无法解析运行记录 id")
	}
	final, err := waitRun(c, started.RecordID, *follow, *timeout)
	if err != nil {
		return err
	}
	printRaw(final)
	return nil
}

func cmdScriptStop(args []string) error {
	id, _, err := splitID(args, "scripts stop")
	if err != nil {
		return err
	}
	c, err := newClient()
	if err != nil {
		return err
	}
	raw, err := c.do("POST", fmt.Sprintf("/api/v1/scripts/%d/stop", id), nil)
	if err != nil {
		return err
	}
	printRaw(raw)
	return nil
}

func cmdScriptLogs(args []string) error {
	id, rest, err := splitID(args, "scripts logs")
	if err != nil {
		return err
	}
	t := newTracker("scripts logs")
	record := t.fs.Int("record", 0, "指定运行记录 id（默认最新一条）")
	lines := t.fs.Int("lines", 0, "只保留日志末尾 N 行（0 输出完整日志）")
	follow := t.fs.Bool("follow", false, "跟随该运行记录直到结束，日志增量输出到 stderr")
	timeout := t.fs.Duration("timeout", 0, "follow 等待超时，如 10m（0 不限）")
	t.parse(rest)

	c, err := newClient()
	if err != nil {
		return err
	}
	recID := *record
	if recID <= 0 {
		raw, err := c.do("GET", fmt.Sprintf("/api/v1/scripts/%d/runs", id), nil)
		if err != nil {
			return err
		}
		var runs []struct {
			ID int `json:"id"`
		}
		if err := json.Unmarshal(raw, &runs); err != nil {
			return err
		}
		if len(runs) == 0 {
			return fmt.Errorf("脚本 %d 还没有运行记录", id)
		}
		recID = runs[0].ID
	}
	var raw json.RawMessage
	if *follow {
		raw, err = waitRun(c, recID, true, *timeout)
	} else {
		raw, err = c.do("GET", fmt.Sprintf("/api/v1/runs/%d", recID), nil)
	}
	if err != nil {
		return err
	}
	if *lines <= 0 {
		printRaw(raw)
		return nil
	}
	var rec map[string]any
	if err := json.Unmarshal(raw, &rec); err != nil {
		printRaw(raw)
		return nil
	}
	if logText, ok := rec["logOutput"].(string); ok {
		parts := strings.Split(strings.TrimRight(logText, "\n"), "\n")
		if len(parts) > *lines {
			parts = parts[len(parts)-*lines:]
		}
		if len(parts) == 1 && parts[0] == "" {
			rec["logOutput"] = ""
		} else {
			rec["logOutput"] = strings.Join(parts, "\n")
		}
	}
	printAny(rec)
	return nil
}

// --- runs ---

func cmdRuns(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("用法: pylot-cli runs ls|get|watch")
	}
	action, rest := args[0], args[1:]
	switch action {
	case "ls":
		t := newTracker("runs ls")
		limit := t.fs.Int("limit", 30, "返回条数")
		t.parse(rest)
		c, err := newClient()
		if err != nil {
			return err
		}
		raw, err := c.do("GET", fmt.Sprintf("/api/v1/runs?limit=%d", *limit), nil)
		if err != nil {
			return err
		}
		printRaw(raw)
		return nil
	case "get":
		id, _, err := splitID(rest, "runs get")
		if err != nil {
			return err
		}
		c, err := newClient()
		if err != nil {
			return err
		}
		raw, err := c.do("GET", fmt.Sprintf("/api/v1/runs/%d", id), nil)
		if err != nil {
			return err
		}
		printRaw(raw)
		return nil
	case "watch":
		id, rest, err := splitID(rest, "runs watch")
		if err != nil {
			return err
		}
		t := newTracker("runs watch")
		follow := t.fs.Bool("follow", false, "把新增日志实时输出到 stderr")
		timeout := t.fs.Duration("timeout", 0, "等待超时，如 10m（0 不限）")
		t.parse(rest)
		c, err := newClient()
		if err != nil {
			return err
		}
		raw, err := waitRun(c, id, *follow, *timeout)
		if err != nil {
			return err
		}
		printRaw(raw)
		return nil
	default:
		return fmt.Errorf("未知子命令 runs %s", action)
	}
}

func waitRun(c *client, recordID int, follow bool, timeout time.Duration) (json.RawMessage, error) {
	var deadline time.Time
	if timeout > 0 {
		deadline = time.Now().Add(timeout)
	}
	printed := 0
	for {
		raw, err := c.do("GET", fmt.Sprintf("/api/v1/runs/%d", recordID), nil)
		if err != nil {
			return nil, err
		}
		var rec struct {
			Status    string `json:"status"`
			LogOutput string `json:"logOutput"`
		}
		if err := json.Unmarshal(raw, &rec); err != nil {
			return nil, err
		}
		if follow && len(rec.LogOutput) > printed {
			os.Stderr.WriteString(rec.LogOutput[printed:])
			printed = len(rec.LogOutput)
		}
		if rec.Status != "running" {
			if follow && printed == 0 && rec.LogOutput != "" {
				os.Stderr.WriteString(rec.LogOutput)
			}
			return raw, nil
		}
		if !deadline.IsZero() && time.Now().After(deadline) {
			return nil, fmt.Errorf("等待运行 %d 超时（当前状态 %s）", recordID, rec.Status)
		}
		time.Sleep(500 * time.Millisecond)
	}
}

// --- workflows ---

type wfRun struct {
	ID            int     `json:"id"`
	WorkflowID    int     `json:"workflowId"`
	Status        string  `json:"status"`
	StartedAt     string  `json:"startedAt"`
	EndedAt       *string `json:"endedAt"`
	TriggerSource string  `json:"triggerSource"`
	ScheduleID    int     `json:"scheduleId"`
}

func cmdWorkflows(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("用法: pylot-cli workflows ls|get|create|update|delete|run|stop|runs")
	}
	action, rest := args[0], args[1:]
	switch action {
	case "ls":
		c, err := newClient()
		if err != nil {
			return err
		}
		raw, err := c.do("GET", "/api/v1/workflows", nil)
		if err != nil {
			return err
		}
		printRaw(raw)
		return nil
	case "get":
		id, _, err := splitID(rest, "workflows get")
		if err != nil {
			return err
		}
		c, err := newClient()
		if err != nil {
			return err
		}
		raw, err := c.do("GET", fmt.Sprintf("/api/v1/workflows/%d", id), nil)
		if err != nil {
			return err
		}
		printRaw(raw)
		return nil
	case "create":
		return cmdWorkflowCreate(rest)
	case "update":
		return cmdWorkflowUpdate(rest)
	case "delete":
		id, rest, err := splitID(rest, "workflows delete")
		if err != nil {
			return err
		}
		t := newTracker("workflows delete")
		yes := t.fs.Bool("yes", false, "确认删除")
		t.parse(rest)
		if err := requireYes(*yes, "工作流"); err != nil {
			return err
		}
		c, err := newClient()
		if err != nil {
			return err
		}
		raw, err := c.do("DELETE", fmt.Sprintf("/api/v1/workflows/%d", id), nil)
		if err != nil {
			return err
		}
		printRaw(raw)
		return nil
	case "run":
		return cmdWorkflowRun(rest)
	case "stop":
		id, _, err := splitID(rest, "workflows stop")
		if err != nil {
			return err
		}
		c, err := newClient()
		if err != nil {
			return err
		}
		raw, err := c.do("POST", fmt.Sprintf("/api/v1/workflows/%d/stop", id), nil)
		if err != nil {
			return err
		}
		printRaw(raw)
		return nil
	case "runs":
		id, _, err := splitID(rest, "workflows runs")
		if err != nil {
			return err
		}
		c, err := newClient()
		if err != nil {
			return err
		}
		raw, err := c.do("GET", fmt.Sprintf("/api/v1/workflows/%d/runs", id), nil)
		if err != nil {
			return err
		}
		printRaw(raw)
		return nil
	default:
		return fmt.Errorf("未知子命令 workflows %s", action)
	}
}

func readGraph(spec string) (any, error) {
	var data []byte
	var err error
	if strings.TrimSpace(spec) == "-" {
		data, err = io.ReadAll(os.Stdin)
	} else {
		data, err = os.ReadFile(spec)
	}
	if err != nil {
		return nil, fmt.Errorf("读取 graph 失败: %w", err)
	}
	var g any
	if err := json.Unmarshal(data, &g); err != nil {
		return nil, fmt.Errorf("graph 不是有效的 JSON: %w", err)
	}
	return g, nil
}

func cmdWorkflowCreate(args []string) error {
	t := newTracker("workflows create")
	name := t.fs.String("name", "", "工作流名称（必填）")
	graph := t.fs.String("graph", "", "graph JSON 文件路径，- 表示从 stdin 读取（必填）")
	t.parse(args)
	if strings.TrimSpace(*name) == "" {
		return fmt.Errorf("--name 必填")
	}
	if strings.TrimSpace(*graph) == "" {
		return fmt.Errorf("--graph 必填（JSON 文件路径或 -）")
	}
	g, err := readGraph(*graph)
	if err != nil {
		return err
	}
	c, err := newClient()
	if err != nil {
		return err
	}
	raw, err := c.do("POST", "/api/v1/workflows", map[string]any{"name": strings.TrimSpace(*name), "graph": g})
	if err != nil {
		return err
	}
	printRaw(raw)
	return nil
}

func cmdWorkflowUpdate(args []string) error {
	id, rest, err := splitID(args, "workflows update")
	if err != nil {
		return err
	}
	t := newTracker("workflows update")
	name := t.fs.String("name", "", "工作流名称")
	graph := t.fs.String("graph", "", "graph JSON 文件路径，- 表示从 stdin 读取")
	t.parse(rest)
	payload := map[string]any{}
	if t.has("name") {
		payload["name"] = strings.TrimSpace(*name)
	}
	if t.has("graph") {
		g, err := readGraph(*graph)
		if err != nil {
			return err
		}
		payload["graph"] = g
	}
	if len(payload) == 0 {
		return fmt.Errorf("没有要更新的字段（--name 或 --graph）")
	}
	c, err := newClient()
	if err != nil {
		return err
	}
	raw, err := c.do("PATCH", fmt.Sprintf("/api/v1/workflows/%d", id), payload)
	if err != nil {
		return err
	}
	printRaw(raw)
	return nil
}

func cmdWorkflowRun(args []string) error {
	id, rest, err := splitID(args, "workflows run")
	if err != nil {
		return err
	}
	t := newTracker("workflows run")
	wait := t.fs.Bool("wait", false, "等待工作流结束并输出运行结果与节点状态")
	timeout := t.fs.Duration("timeout", 0, "等待超时，如 30m（0 不限）")
	t.parse(rest)
	c, err := newClient()
	if err != nil {
		return err
	}
	if !*wait {
		raw, err := c.do("POST", fmt.Sprintf("/api/v1/workflows/%d/run", id), nil)
		if err != nil {
			return err
		}
		printRaw(raw)
		return nil
	}
	result, err := runWorkflowWait(c, id, *timeout)
	if err != nil {
		return err
	}
	printAny(result)
	return nil
}

func fetchWorkflowRuns(c *client, id int) ([]wfRun, error) {
	raw, err := c.do("GET", fmt.Sprintf("/api/v1/workflows/%d/runs", id), nil)
	if err != nil {
		return nil, err
	}
	var runs []wfRun
	if err := json.Unmarshal(raw, &runs); err != nil {
		return nil, err
	}
	return runs, nil
}

func runWorkflowWait(c *client, id int, timeout time.Duration) (any, error) {
	var deadline time.Time
	if timeout > 0 {
		deadline = time.Now().Add(timeout)
	}
	expired := func() bool { return !deadline.IsZero() && time.Now().After(deadline) }

	lastID := 0
	if runs, err := fetchWorkflowRuns(c, id); err == nil && len(runs) > 0 {
		lastID = runs[0].ID
	}
	if _, err := c.do("POST", fmt.Sprintf("/api/v1/workflows/%d/run", id), nil); err != nil {
		return nil, err
	}

	runID := 0
	for runID == 0 {
		runs, err := fetchWorkflowRuns(c, id)
		if err != nil {
			return nil, err
		}
		for _, run := range runs {
			if run.ID > lastID {
				runID = run.ID
				break
			}
		}
		if runID != 0 {
			break
		}
		if expired() {
			return nil, fmt.Errorf("等待工作流 %d 创建运行记录超时", id)
		}
		time.Sleep(300 * time.Millisecond)
	}

	var final wfRun
	for {
		runs, err := fetchWorkflowRuns(c, id)
		if err != nil {
			return nil, err
		}
		found := false
		for _, run := range runs {
			if run.ID == runID {
				final = run
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("工作流运行记录 %d 未找到", runID)
		}
		if final.Status != "running" {
			break
		}
		if expired() {
			return nil, fmt.Errorf("等待工作流运行 %d 超时（当前状态 %s）", runID, final.Status)
		}
		time.Sleep(500 * time.Millisecond)
	}

	nodesRaw, err := c.do("GET", fmt.Sprintf("/api/v1/workflow-runs/%d/nodes", runID), nil)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"run":   final,
		"nodes": json.RawMessage(nodesRaw),
	}, nil
}

// --- workflow runs ---

func cmdWorkflowRuns(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("用法: pylot-cli workflow-runs nodes <workflowRunId>")
	}
	action, rest := args[0], args[1:]
	if action != "nodes" {
		return fmt.Errorf("未知子命令 workflow-runs %s", action)
	}
	id, _, err := splitID(rest, "workflow-runs nodes")
	if err != nil {
		return err
	}
	c, err := newClient()
	if err != nil {
		return err
	}
	raw, err := c.do("GET", fmt.Sprintf("/api/v1/workflow-runs/%d/nodes", id), nil)
	if err != nil {
		return err
	}
	printRaw(raw)
	return nil
}

// --- schedules ---

func cmdSchedules(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("用法: pylot-cli schedules ls|add|update|delete")
	}
	action, rest := args[0], args[1:]
	switch action {
	case "ls":
		c, err := newClient()
		if err != nil {
			return err
		}
		raw, err := c.do("GET", "/api/v1/schedules", nil)
		if err != nil {
			return err
		}
		printRaw(raw)
		return nil
	case "add":
		t := newTracker("schedules add")
		scriptID := t.fs.Int("script", 0, "目标脚本 id")
		workflowID := t.fs.Int("workflow", 0, "目标工作流 id")
		cronExpr := t.fs.String("cron", "", "5 位 cron 表达式（必填）")
		disabled := t.fs.Bool("disabled", false, "创建为禁用状态")
		t.parse(rest)
		if !t.has("script") && !t.has("workflow") {
			return fmt.Errorf("需要 --script ID 或 --workflow ID")
		}
		if strings.TrimSpace(*cronExpr) == "" {
			return fmt.Errorf("--cron 必填")
		}
		payload := map[string]any{"cronExpr": *cronExpr, "enabled": !*disabled}
		if t.has("script") {
			payload["scriptId"] = *scriptID
		}
		if t.has("workflow") {
			payload["workflowId"] = *workflowID
		}
		c, err := newClient()
		if err != nil {
			return err
		}
		raw, err := c.do("POST", "/api/v1/schedules", payload)
		if err != nil {
			return err
		}
		printRaw(raw)
		return nil
	case "update":
		id, rest, err := splitID(rest, "schedules update")
		if err != nil {
			return err
		}
		t := newTracker("schedules update")
		cronExpr := t.fs.String("cron", "", "新的 cron 表达式")
		enable := t.fs.Bool("enable", false, "启用")
		disable := t.fs.Bool("disable", false, "禁用")
		scriptID := t.fs.Int("script", 0, "改绑到脚本 id")
		workflowID := t.fs.Int("workflow", 0, "改绑到工作流 id")
		t.parse(rest)
		if *enable && *disable {
			return fmt.Errorf("--enable 与 --disable 不能同时使用")
		}
		payload := map[string]any{}
		if t.has("cron") {
			payload["cronExpr"] = *cronExpr
		}
		if t.has("enable") {
			payload["enabled"] = true
		}
		if t.has("disable") {
			payload["enabled"] = false
		}
		if t.has("script") {
			payload["scriptId"] = *scriptID
		}
		if t.has("workflow") {
			payload["workflowId"] = *workflowID
		}
		if len(payload) == 0 {
			return fmt.Errorf("没有要更新的字段（--cron / --enable / --disable / --script / --workflow）")
		}
		c, err := newClient()
		if err != nil {
			return err
		}
		raw, err := c.do("PATCH", fmt.Sprintf("/api/v1/schedules/%d", id), payload)
		if err != nil {
			return err
		}
		printRaw(raw)
		return nil
	case "delete":
		id, rest, err := splitID(rest, "schedules delete")
		if err != nil {
			return err
		}
		t := newTracker("schedules delete")
		yes := t.fs.Bool("yes", false, "确认删除")
		t.parse(rest)
		if err := requireYes(*yes, "定时任务"); err != nil {
			return err
		}
		c, err := newClient()
		if err != nil {
			return err
		}
		raw, err := c.do("DELETE", fmt.Sprintf("/api/v1/schedules/%d", id), nil)
		if err != nil {
			return err
		}
		printRaw(raw)
		return nil
	default:
		return fmt.Errorf("未知子命令 schedules %s", action)
	}
}

// --- services ---

func cmdServices(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("用法: pylot-cli services ls|get|restart|start|stop|logs")
	}
	action, rest := args[0], args[1:]
	switch action {
	case "ls":
		c, err := newClient()
		if err != nil {
			return err
		}
		raw, err := c.do("GET", "/api/v1/services", nil)
		if err != nil {
			return err
		}
		printRaw(raw)
		return nil
	case "get":
		id, _, err := splitID(rest, "services get")
		if err != nil {
			return err
		}
		c, err := newClient()
		if err != nil {
			return err
		}
		raw, err := c.do("GET", fmt.Sprintf("/api/v1/services/%d", id), nil)
		if err != nil {
			return err
		}
		printRaw(raw)
		return nil
	case "restart":
		return cmdServiceAction(rest, "services restart", "restart")
	case "start":
		return cmdServiceAction(rest, "services start", "start")
	case "stop":
		return cmdServiceAction(rest, "services stop", "stop")
	case "logs":
		id, rest, err := splitID(rest, "services logs")
		if err != nil {
			return err
		}
		t := newTracker("services logs")
		lines := t.fs.Int("lines", 0, "只保留末尾 N 行（0 输出全部缓冲，最多 1000 行）")
		t.parse(rest)
		c, err := newClient()
		if err != nil {
			return err
		}
		path := fmt.Sprintf("/api/v1/services/%d/logs", id)
		if *lines > 0 {
			path += fmt.Sprintf("?limit=%d", *lines)
		}
		raw, err := c.do("GET", path, nil)
		if err != nil {
			return err
		}
		printRaw(raw)
		return nil
	default:
		return fmt.Errorf("未知子命令 services %s", action)
	}
}

func cmdServiceAction(args []string, cmdName, action string) error {
	id, _, err := splitID(args, cmdName)
	if err != nil {
		return err
	}
	c, err := newClient()
	if err != nil {
		return err
	}
	raw, err := c.do("POST", fmt.Sprintf("/api/v1/services/%d/%s", id, action), nil)
	if err != nil {
		return err
	}
	printRaw(raw)
	return nil
}

// --- script lists ---

func cmdLists(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("用法: pylot-cli lists ls|create")
	}
	action, rest := args[0], args[1:]
	switch action {
	case "ls":
		c, err := newClient()
		if err != nil {
			return err
		}
		raw, err := c.do("GET", "/api/v1/script-lists", nil)
		if err != nil {
			return err
		}
		printRaw(raw)
		return nil
	case "create":
		if len(rest) == 0 || strings.TrimSpace(rest[0]) == "" {
			return fmt.Errorf("用法: pylot-cli lists create <name>")
		}
		c, err := newClient()
		if err != nil {
			return err
		}
		raw, err := c.do("POST", "/api/v1/script-lists", map[string]string{"name": strings.TrimSpace(rest[0])})
		if err != nil {
			return err
		}
		printRaw(raw)
		return nil
	default:
		return fmt.Errorf("未知子命令 lists %s", action)
	}
}

// --- schema ---

func schemaDoc() any {
	return map[string]any{
		"name":        "pylot-cli",
		"version":     version.Version,
		"description": "PyLot 本地任务/工作流/定时 CLI。所有命令输出 JSON；错误输出到 stderr 且退出码非 0。",
		"connection": map[string]any{
			"transport":   "HTTP loopback 127.0.0.1",
			"runtimeFile": apiconfig.RuntimeFilePath(),
			"tokenFile":   apiconfig.TokenFilePath(),
			"envOverride": []string{"PYLOT_API_URL", "PYLOT_API_TOKEN"},
			"authHeader":  "Authorization: Bearer <token>",
			"note":        "需先在 PyLot 桌面端「设置 → AI 接入」启用；API 仅监听 127.0.0.1。",
		},
		"scopes": map[string]any{
			"read":  "全部 GET 查询",
			"write": "新建/修改脚本、工作流、定时",
			"run":   "手动运行与停止",
			"admin": "删除操作（需在设置中允许删除权限）",
		},
		"commands": []string{
			"version",
			"health",
			"running",
			"audit [--limit N]",
			"scripts ls | get <id> | create ... | update <id> ... | delete <id> --yes | run <id> [--args S] [--wait] [--follow] [--timeout D] | stop <id> | logs <id> [--record ID] [--lines N] [--follow] [--timeout D]",
			"runs ls [--limit N] | get <recordId> | watch <recordId> [--follow] [--timeout D]",
			"workflows ls | get <id> | create --name N --graph FILE|- | update <id> [--name N] [--graph FILE|-] | delete <id> --yes | run <id> [--wait] [--timeout D] | stop <id> | runs <id>",
			"workflow-runs nodes <workflowRunId>",
			"schedules ls | add (--script ID|--workflow ID) --cron CRON [--disabled] | update <id> [--cron CRON] [--enable|--disable] [--script ID|--workflow ID] | delete <id> --yes",
			"services ls | get <id> | restart <id> | start <id> | stop <id> | logs <id> [--lines N]",
			"lists ls | create <name>",
			"schema",
		},
		"endpoints": []map[string]string{
			{"method": "GET", "path": "/api/v1/health"},
			{"method": "GET", "path": "/api/v1/running"},
			{"method": "GET", "path": "/api/v1/audit?limit=50"},
			{"method": "GET", "path": "/api/v1/scripts"},
			{"method": "POST", "path": "/api/v1/scripts"},
			{"method": "GET", "path": "/api/v1/scripts/{id}"},
			{"method": "PATCH", "path": "/api/v1/scripts/{id}"},
			{"method": "DELETE", "path": "/api/v1/scripts/{id}"},
			{"method": "POST", "path": "/api/v1/scripts/{id}/run"},
			{"method": "POST", "path": "/api/v1/scripts/{id}/stop"},
			{"method": "GET", "path": "/api/v1/scripts/{id}/runs"},
			{"method": "GET", "path": "/api/v1/runs?limit=30"},
			{"method": "GET", "path": "/api/v1/runs/{recordId}"},
			{"method": "GET", "path": "/api/v1/script-lists"},
			{"method": "POST", "path": "/api/v1/script-lists"},
			{"method": "GET", "path": "/api/v1/workflows"},
			{"method": "POST", "path": "/api/v1/workflows"},
			{"method": "GET", "path": "/api/v1/workflows/{id}"},
			{"method": "PATCH", "path": "/api/v1/workflows/{id}"},
			{"method": "DELETE", "path": "/api/v1/workflows/{id}"},
			{"method": "POST", "path": "/api/v1/workflows/{id}/run"},
			{"method": "POST", "path": "/api/v1/workflows/{id}/stop"},
			{"method": "GET", "path": "/api/v1/workflows/{id}/runs"},
			{"method": "GET", "path": "/api/v1/workflow-runs/{id}/nodes"},
			{"method": "GET", "path": "/api/v1/schedules"},
			{"method": "POST", "path": "/api/v1/schedules"},
			{"method": "PATCH", "path": "/api/v1/schedules/{id}"},
			{"method": "DELETE", "path": "/api/v1/schedules/{id}"},
			{"method": "GET", "path": "/api/v1/services"},
			{"method": "GET", "path": "/api/v1/services/{id}"},
			{"method": "GET", "path": "/api/v1/services/{id}/logs?limit=N"},
			{"method": "POST", "path": "/api/v1/services/{id}/restart"},
			{"method": "POST", "path": "/api/v1/services/{id}/start"},
			{"method": "POST", "path": "/api/v1/services/{id}/stop"},
		},
		"graphFormat": map[string]any{
			"nodes":  "[] {id: string, scriptId: number, x: number, y: number}",
			"edges":  "[] {source: nodeId, target: nodeId}",
			"layout": "x/y 仅用于界面展示，可填 0；执行顺序由 edges 决定（有向无环图）。",
		},
		"notes": []string{
			"privateEnv 与 envSnapshot 的值一律脱敏为 <redacted>；PATCH 时原样回传 <redacted> 会保留已存值。",
			"PATCH 脚本时 privateEnv 整体替换，但值等于 <redacted> 的键保留原值；未出现的键被移除。",
			"cron 使用 5 位标准表达式（分 时 日 月 周），如 \"0 9 * * 1-5\"。",
			"schedules 的 scriptId 为负表示目标是工作流（-workflowId），正常情况请用 workflowId 字段。",
			"运行记录中的 status: running | success | error | timeout | killed。",
			"服务日志来自本次会话的内存缓冲（每个服务最多最近 1000 行，PyLot 重启或服务重新 Start 会清空）；脚本日志存在 run_records.log_output，运行中也会持续写入。",
			"所有写操作都会记录到 audit；运行与修改立即在 PyLot 界面生效。",
		},
	}
}
