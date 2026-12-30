package plugins

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/dop251/goja"
	"github.com/gangz1o/clash4docker/internal/memguard"
)

const (
	compileTimeout = 5 * time.Second
	viewTimeout    = 5 * time.Second
	notifyTimeout  = 15 * time.Second
	taskTimeout    = 180 * time.Second
)

var errPluginTimeout = errors.New("plugin execution timeout")

type Runtime struct {
	store     *Store
	bridge    HostBridge
	globalSem chan struct{}

	mu          sync.Mutex
	pluginLocks map[string]*sync.Mutex

	allowPrivateHTTPForTest bool
}

func NewRuntime(store *Store, bridge HostBridge) *Runtime {
	return &Runtime{
		store:       store,
		bridge:      bridge,
		globalSem:   make(chan struct{}, MaxConcurrentRuns),
		pluginLocks: map[string]*sync.Mutex{},
	}
}

func (r *Runtime) lockPlugin(id string) func() {
	r.mu.Lock()
	pm, ok := r.pluginLocks[id]
	if !ok {
		pm = &sync.Mutex{}
		r.pluginLocks[id] = pm
	}
	r.mu.Unlock()
	pm.Lock()
	return pm.Unlock
}

// DeletePluginLock releases the per-plugin execution mutex after uninstall so pluginLocks never grows unboundedly.
func (r *Runtime) DeletePluginLock(id string) {
	r.mu.Lock()
	delete(r.pluginLocks, id)
	r.mu.Unlock()
}

func (r *Runtime) acquireGlobal(ctx context.Context) error {
	select {
	case r.globalSem <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (r *Runtime) releaseGlobal() { <-r.globalSem }

// EffectiveSettings merges manifest configSchema defaults with user-configured values.
func EffectiveSettings(manifest Manifest, userSettings map[string]any) map[string]any {
	out := make(map[string]any, len(manifest.ConfigSchema)+len(userSettings))
	for _, f := range manifest.ConfigSchema {
		if f.Default != nil {
			out[f.Key] = f.Default
		}
	}
	for k, v := range userSettings {
		if v != nil {
			out[k] = v
		}
	}
	return out
}

// RunCompile executes onCompile(config, ctx) inside a strict zero-network Goja sandbox.
func (r *Runtime) RunCompile(
	ctx context.Context,
	inst InstalledPlugin,
	scriptSrc string,
	configJSON []byte,
	profileName string,
) (outBytes []byte, outLogs []LogEntry, outErr error) {
	defer func() {
		if rec := recover(); rec != nil {
			outErr = fmt.Errorf("插件 %s 编译期异常中断: %v", inst.ID, rec)
		}
	}()
	if len(scriptSrc) > MaxScriptBytes {
		return nil, nil, fmt.Errorf("插件 %s 脚本体积超限（最大 %d KB）", inst.ID, MaxScriptBytes/1024)
	}
	runCtx, cancel := context.WithTimeout(ctx, compileTimeout)
	defer cancel()

	vm, logs, flushKV, cleanup, err := r.prepareVM(runCtx, compileTimeout, inst, "compile", scriptSrc, profileName, true)
	if err != nil {
		return nil, *logs, err
	}
	defer cleanup()

	fn, err := resolveHookFn(vm, "onCompile", "main")
	if err != nil {
		return nil, *logs, fmt.Errorf("插件 %s 未定义 onCompile(config, ctx) 入口函数", inst.ID)
	}

	jsonObj := vm.Get("JSON").ToObject(vm)
	parseFn, _ := goja.AssertFunction(jsonObj.Get("parse"))
	stringifyFn, _ := goja.AssertFunction(jsonObj.Get("stringify"))
	cfgVal, err := parseFn(jsonObj, vm.ToValue(string(configJSON)))
	if err != nil {
		return nil, *logs, formatGojaError(err, compileTimeout)
	}

	resVal, err := fn(goja.Undefined(), cfgVal, vm.Get("__glash_ctx"))
	if err != nil {
		return nil, *logs, formatGojaError(err, compileTimeout)
	}
	if resVal == nil || goja.IsUndefined(resVal) || goja.IsNull(resVal) {
		return nil, *logs, fmt.Errorf("插件 %s 的 onCompile() 必须返回配置对象", inst.ID)
	}
	resObj, isObj := resVal.(*goja.Object)
	if !isObj || resObj.ClassName() != "Object" {
		return nil, *logs, fmt.Errorf("插件 %s 的 onCompile() 返回值必须是普通对象", inst.ID)
	}
	outVal, err := stringifyFn(jsonObj, resVal)
	if err != nil || outVal == nil || goja.IsUndefined(outVal) {
		return nil, *logs, fmt.Errorf("插件 %s 返回配置无法序列化: %v", inst.ID, err)
	}
	_ = flushKV()
	return []byte(outVal.String()), *logs, nil
}

// RunCron executes onCron(ctx) with granted runtime permissions.
func (r *Runtime) RunCron(ctx context.Context, inst InstalledPlugin, scriptSrc string) (outLogs []LogEntry, outErr error) {
	if err := r.acquireGlobal(ctx); err != nil {
		return nil, err
	}
	defer r.releaseGlobal()
	unlock := r.lockPlugin(inst.ID)
	defer unlock()
	defer memguard.ReleaseOSMemory()
	defer func() {
		if rec := recover(); rec != nil {
			outErr = fmt.Errorf("插件 %s 定时任务异常中断: %v", inst.ID, rec)
		}
	}()

	runCtx, cancel := context.WithTimeout(ctx, taskTimeout)
	defer cancel()

	vm, logs, flushKV, cleanup, err := r.prepareVM(runCtx, taskTimeout, inst, "cron", scriptSrc, "", false)
	if err != nil {
		return *logs, err
	}
	defer cleanup()

	fn, err := resolveHookFn(vm, "onCron")
	if err != nil {
		return *logs, fmt.Errorf("插件 %s 未定义 onCron(ctx) 函数", inst.ID)
	}
	if _, err := fn(goja.Undefined(), vm.Get("__glash_ctx")); err != nil {
		_ = flushKV()
		return *logs, formatGojaError(err, taskTimeout)
	}
	if err := flushKV(); err != nil {
		return *logs, err
	}
	return *logs, nil
}

// RunAction executes onAction(actionId, payload, ctx) with granted runtime permissions.
func (r *Runtime) RunAction(ctx context.Context, inst InstalledPlugin, scriptSrc, actionID string, payload map[string]any) (outRes ActionResult, outLogs []LogEntry, outErr error) {
	if err := r.acquireGlobal(ctx); err != nil {
		return ActionResult{}, nil, err
	}
	defer r.releaseGlobal()
	unlock := r.lockPlugin(inst.ID)
	defer unlock()
	defer memguard.ReleaseOSMemory()

	started := time.Now()
	defer func() {
		if rec := recover(); rec != nil {
			outRes = ActionResult{OK: false, DurationMs: time.Since(started).Milliseconds()}
			outErr = fmt.Errorf("插件 %s 操作异常中断: %v", inst.ID, rec)
		}
	}()

	runCtx, cancel := context.WithTimeout(ctx, taskTimeout)
	defer cancel()

	vm, logs, flushKV, cleanup, err := r.prepareVM(runCtx, taskTimeout, inst, "action:"+actionID, scriptSrc, "", false)
	if err != nil {
		return ActionResult{OK: false, DurationMs: time.Since(started).Milliseconds()}, *logs, err
	}
	defer cleanup()

	fn, err := resolveHookFn(vm, "onAction")
	if err != nil {
		return ActionResult{OK: false, DurationMs: time.Since(started).Milliseconds()}, *logs, fmt.Errorf("插件 %s 未定义 onAction(actionId, payload, ctx) 函数", inst.ID)
	}
	if payload == nil {
		payload = map[string]any{}
	}
	resVal, err := fn(goja.Undefined(), vm.ToValue(actionID), vm.ToValue(payload), vm.Get("__glash_ctx"))
	if err != nil {
		_ = flushKV()
		return ActionResult{OK: false, DurationMs: time.Since(started).Milliseconds()}, *logs, formatGojaError(err, taskTimeout)
	}
	if err := flushKV(); err != nil {
		return ActionResult{OK: false, DurationMs: time.Since(started).Milliseconds()}, *logs, err
	}

	out := ActionResult{
		OK:         true,
		DurationMs: time.Since(started).Milliseconds(),
		Logs:       formatLogStrings(*logs),
	}
	if resVal != nil && !goja.IsUndefined(resVal) && !goja.IsNull(resVal) {
		switch exported := resVal.Export().(type) {
		case string:
			out.Message = exported
		case map[string]any:
			if msg, ok := exported["message"].(string); ok {
				out.Message = msg
			}
			if rv, ok := exported["refreshView"].(bool); ok {
				out.RefreshView = rv
			}
		}
	}
	return out, *logs, nil
}

// RunNotify executes onNotify(event, ctx) for custom notification channel plugins with concurrency limiting.
func (r *Runtime) RunNotify(ctx context.Context, inst InstalledPlugin, scriptSrc string, evt NotifyPayload) (outLogs []LogEntry, outErr error) {
	if err := r.acquireGlobal(ctx); err != nil {
		return nil, err
	}
	defer r.releaseGlobal()
	defer func() {
		if rec := recover(); rec != nil {
			outErr = fmt.Errorf("通知插件 %s 异常中断: %v", inst.ID, rec)
		}
	}()

	runCtx, cancel := context.WithTimeout(ctx, notifyTimeout)
	defer cancel()

	vm, logs, flushKV, cleanup, err := r.prepareVM(runCtx, notifyTimeout, inst, "notify", scriptSrc, "", false)
	if err != nil {
		return *logs, err
	}
	defer cleanup()

	fn, err := resolveHookFn(vm, "onNotify")
	if err != nil {
		return *logs, fmt.Errorf("插件 %s 未定义 onNotify(event, ctx) 函数", inst.ID)
	}
	evMap := map[string]any{
		"category":  evt.Category,
		"level":     evt.Level,
		"title":     evt.Title,
		"message":   evt.Message,
		"timestamp": evt.Timestamp,
	}
	if _, err := fn(goja.Undefined(), vm.ToValue(evMap), vm.Get("__glash_ctx")); err != nil {
		_ = flushKV()
		return *logs, formatGojaError(err, notifyTimeout)
	}
	_ = flushKV()
	return *logs, nil
}

// RunGetView executes getView(ctx) to build a declarative status view JSON.
func (r *Runtime) RunGetView(ctx context.Context, inst InstalledPlugin, scriptSrc string) (outSpec ViewSpec, outLogs []LogEntry, outErr error) {
	defer func() {
		if rec := recover(); rec != nil {
			outErr = fmt.Errorf("插件 %s 状态页渲染异常: %v", inst.ID, rec)
		}
	}()
	runCtx, cancel := context.WithTimeout(ctx, viewTimeout)
	defer cancel()

	vm, logs, _, cleanup, err := r.prepareVM(runCtx, viewTimeout, inst, "view", scriptSrc, "", false)
	if err != nil {
		return ViewSpec{}, *logs, err
	}
	defer cleanup()

	fn, err := resolveHookFn(vm, "getView")
	if err != nil {
		return ViewSpec{}, *logs, fmt.Errorf("插件 %s 未定义 getView(ctx) 函数", inst.ID)
	}
	resVal, err := fn(goja.Undefined(), vm.Get("__glash_ctx"))
	if err != nil {
		return ViewSpec{}, *logs, formatGojaError(err, viewTimeout)
	}
	if resVal == nil || goja.IsUndefined(resVal) || goja.IsNull(resVal) {
		return ViewSpec{Actions: inst.Manifest.Actions}, *logs, nil
	}

	jsonObj := vm.Get("JSON").ToObject(vm)
	stringifyFn, _ := goja.AssertFunction(jsonObj.Get("stringify"))
	outVal, err := stringifyFn(jsonObj, resVal)
	if err != nil || outVal == nil || goja.IsUndefined(outVal) {
		return ViewSpec{}, *logs, fmt.Errorf("插件 %s 的 getView() 返回值无法序列化", inst.ID)
	}
	var spec ViewSpec
	if err := json.Unmarshal([]byte(outVal.String()), &spec); err != nil {
		return ViewSpec{}, *logs, fmt.Errorf("解析 getView() 视图结构失败: %w", err)
	}
	if len(spec.Actions) == 0 && len(inst.Manifest.Actions) > 0 {
		spec.Actions = inst.Manifest.Actions
	}
	return spec, *logs, nil
}

func (r *Runtime) prepareVM(
	runCtx context.Context,
	timeout time.Duration,
	inst InstalledPlugin,
	hookName string,
	scriptSrc string,
	profileName string,
	strictCompileSandbox bool,
) (*goja.Runtime, *[]LogEntry, func() error, func(), error) {
	vm := goja.New()
	logs := make([]LogEntry, 0, 8)
	logTruncated := false

	appendLog := func(level string, call goja.FunctionCall) goja.Value {
		if logTruncated {
			return goja.Undefined()
		}
		if len(logs) >= 120 {
			logTruncated = true
			logs = append(logs, LogEntry{
				Time:    time.Now().UTC(),
				Level:   "warn",
				Hook:    hookName,
				Message: "单次执行日志已达上限，后续输出已省略",
			})
			return goja.Undefined()
		}
		parts := make([]string, 0, len(call.Arguments))
		for _, arg := range call.Arguments {
			parts = append(parts, formatJSArg(vm, arg))
		}
		msg := strings.Join(parts, " ")
		if len(msg) > MaxLogLineBytes {
			msg = msg[:MaxLogLineBytes] + "...(truncated)"
		}
		logs = append(logs, LogEntry{Time: time.Now().UTC(), Level: level, Hook: hookName, Message: msg})
		return goja.Undefined()
	}

	consoleObj := vm.NewObject()
	_ = consoleObj.Set("log", func(c goja.FunctionCall) goja.Value { return appendLog("info", c) })
	_ = consoleObj.Set("info", func(c goja.FunctionCall) goja.Value { return appendLog("info", c) })
	_ = consoleObj.Set("warn", func(c goja.FunctionCall) goja.Value { return appendLog("warn", c) })
	_ = consoleObj.Set("error", func(c goja.FunctionCall) goja.Value { return appendLog("error", c) })
	_ = consoleObj.Set("debug", func(c goja.FunctionCall) goja.Value { return appendLog("debug", c) })
	_ = vm.Set("console", consoleObj)

	if _, err := vm.RunScript("polyfills.js", runtimePolyfills); err != nil {
		return nil, &logs, func() error { return nil }, func() {}, fmt.Errorf("初始化插件运行时失败: %w", err)
	}

	flushKV, err := r.bindHostAPIs(vm, runCtx, inst, hookName, profileName, strictCompileSandbox, appendLog)
	if err != nil {
		return nil, &logs, func() error { return nil }, func() {}, err
	}

	done := make(chan struct{})
	go func() {
		select {
		case <-runCtx.Done():
			vm.Interrupt(errPluginTimeout)
		case <-done:
		}
	}()
	cleanup := func() { close(done) }

	if _, err := vm.RunScript(inst.ID+"/main.js", scriptSrc); err != nil {
		cleanup()
		return nil, &logs, func() error { return nil }, func() {}, formatGojaError(err, timeout)
	}
	return vm, &logs, flushKV, cleanup, nil
}
