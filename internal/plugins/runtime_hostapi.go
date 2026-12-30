package plugins

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/dop251/goja"
)

func (r *Runtime) bindHostAPIs(
	vm *goja.Runtime,
	runCtx context.Context,
	inst InstalledPlugin,
	hookName string,
	profileName string,
	strictCompileSandbox bool,
	appendLog func(level string, call goja.FunctionCall) goja.Value,
) (func() error, error) {
	ctxObj := vm.NewObject()
	_ = ctxObj.Set("plugin", map[string]any{
		"id":      inst.ID,
		"name":    inst.Manifest.Name,
		"version": inst.Manifest.Version,
	})
	_ = ctxObj.Set("profileName", profileName)
	_ = ctxObj.Set("settings", EffectiveSettings(inst.Manifest, inst.Settings))
	_ = ctxObj.Set("log", func(c goja.FunctionCall) goja.Value { return appendLog("info", c) })
	_ = ctxObj.Set("info", func(c goja.FunctionCall) goja.Value { return appendLog("info", c) })
	_ = ctxObj.Set("warn", func(c goja.FunctionCall) goja.Value { return appendLog("warn", c) })
	_ = ctxObj.Set("error", func(c goja.FunctionCall) goja.Value { return appendLog("error", c) })
	_ = ctxObj.Set("now", func(goja.FunctionCall) goja.Value { return vm.ToValue(time.Now().UTC().Format(time.RFC3339)) })

	bindCryptoAndHelpers(vm, ctxObj)

	flushKV := func() error { return nil }
	if !strictCompileSandbox && inst.EffectivePermission(PermStorage) && r.store != nil {
		flushKV = r.bindStorageAPI(vm, ctxObj, inst.ID, hookName)
	}

	if !strictCompileSandbox && r.bridge != nil {
		r.bindRuntimeBridgeAPIs(vm, ctxObj, runCtx, inst, hookName)
	}

	_ = vm.Set("__glash_ctx", ctxObj)
	return flushKV, nil
}

func bindCryptoAndHelpers(vm *goja.Runtime, ctxObj *goja.Object) {
	hashObj := vm.NewObject()
	_ = hashObj.Set("sha256Hex", func(s string) string {
		sum := sha256.Sum256([]byte(s))
		return hex.EncodeToString(sum[:])
	})
	_ = hashObj.Set("sha256Base64", func(s string) string {
		sum := sha256.Sum256([]byte(s))
		return base64.StdEncoding.EncodeToString(sum[:])
	})
	_ = hashObj.Set("hmacSha256Hex", func(key, msg string) string {
		m := hmac.New(sha256.New, []byte(key))
		m.Write([]byte(msg))
		return hex.EncodeToString(m.Sum(nil))
	})
	_ = hashObj.Set("hmacSha256Base64", func(key, msg string) string {
		m := hmac.New(sha256.New, []byte(key))
		m.Write([]byte(msg))
		return base64.StdEncoding.EncodeToString(m.Sum(nil))
	})
	_ = ctxObj.Set("hash", hashObj)

	b64Obj := vm.NewObject()
	_ = b64Obj.Set("encode", func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) })
	_ = b64Obj.Set("decode", func(s string) string {
		raw, err := base64.StdEncoding.DecodeString(s)
		if err != nil {
			panic(vm.NewGoError(err))
		}
		return string(raw)
	})
	_ = ctxObj.Set("base64", b64Obj)

	if helpersVal, err := vm.RunScript("helpers.js", compileHelpersJS); err == nil {
		_ = ctxObj.Set("helpers", helpersVal)
	}
}

func (r *Runtime) bindStorageAPI(vm *goja.Runtime, ctxObj *goja.Object, pluginID, hookName string) func() error {
	kvData, _ := r.store.LoadKV(pluginID)
	if kvData == nil {
		kvData = map[string]any{}
	}
	keySizes := make(map[string]int, len(kvData))
	totalBytes := 2 // JSON "{}"
	for k, v := range kvData {
		sz := estimateKVEntryBytes(k, v)
		keySizes[k] = sz
		totalBytes += sz
	}

	dirty := false
	storageObj := vm.NewObject()
	_ = storageObj.Set("get", func(key string) any {
		v, ok := kvData[key]
		if !ok {
			return nil
		}
		return v
	})
	_ = storageObj.Set("set", func(key string, val any) {
		if hookName == "view" {
			return
		}
		if val == nil {
			if prevSz, existed := keySizes[key]; existed {
				totalBytes -= prevSz
				delete(keySizes, key)
			}
			delete(kvData, key)
			dirty = true
			return
		}
		normalized, valBytes := normalizeForJSONWithSize(val)
		entrySize := len(key) + valBytes + 6 // quotes, colon, comma overhead
		projected := totalBytes - keySizes[key] + entrySize
		if projected > MaxKVBytes {
			panic(vm.NewGoError(fmt.Errorf("插件持久化存储体积超出上限（最大 %d KB）", MaxKVBytes/1024)))
		}
		kvData[key] = normalized
		keySizes[key] = entrySize
		totalBytes = projected
		dirty = true
	})
	_ = storageObj.Set("delete", func(key string) {
		if hookName == "view" {
			return
		}
		if prevSz, existed := keySizes[key]; existed {
			totalBytes -= prevSz
			delete(keySizes, key)
		}
		delete(kvData, key)
		dirty = true
	})
	_ = storageObj.Set("keys", func() []string {
		keys := make([]string, 0, len(kvData))
		for k := range kvData {
			keys = append(keys, k)
		}
		return keys
	})
	_ = ctxObj.Set("storage", storageObj)
	return func() error {
		if !dirty {
			return nil
		}
		return r.store.SaveKV(pluginID, kvData)
	}
}

func estimateKVEntryBytes(key string, val any) int {
	raw, err := json.Marshal(val)
	if err != nil {
		return len(key) + len(fmt.Sprint(val)) + 6
	}
	return len(key) + len(raw) + 6
}

func (r *Runtime) bindRuntimeBridgeAPIs(vm *goja.Runtime, ctxObj *goja.Object, runCtx context.Context, inst InstalledPlugin, hookName string) {
	hasHTTP := inst.EffectivePermission(PermHTTP) || inst.EffectivePermission(PermHTTPLan)
	hasProxyHTTP := inst.EffectivePermission(PermProxyHTTP)
	if (hasHTTP || hasProxyHTTP) && hookName != "view" {
		httpCount := 0
		proxyHTTPCount := 0
		allowLAN := inst.EffectivePermission(PermHTTPLan) || r.allowPrivateHTTPForTest
		httpObj := vm.NewObject()
		if hasHTTP {
			_ = httpObj.Set("request", func(opts map[string]any) map[string]any {
				httpCount++
				if httpCount > MaxHTTPRequests {
					panic(vm.NewGoError(fmt.Errorf("单次运行 HTTP 请求次数超出上限（%d）", MaxHTTPRequests)))
				}
				return r.doPluginHTTP(runCtx, opts, "", allowLAN)
			})
		}
		if hasProxyHTTP {
			_ = httpObj.Set("requestThroughNode", func(nodeName string, opts map[string]any) map[string]any {
				proxyHTTPCount++
				if proxyHTTPCount > MaxProxyHTTPReqs {
					panic(vm.NewGoError(fmt.Errorf("单次运行节点探测请求次数超出上限（%d）", MaxProxyHTTPReqs)))
				}
				return r.doPluginProxyHTTP(runCtx, nodeName, opts, allowLAN)
			})
		}
		_ = ctxObj.Set("http", httpObj)
	}

	hasRead := inst.EffectivePermission(PermMihomoRead)
	hasSelect := inst.EffectivePermission(PermMihomoSelect)
	if hasRead || hasSelect {
		mihomoObj := vm.NewObject()
		if hasRead {
			_ = mihomoObj.Set("getStatus", func() map[string]any { return r.bridge.GetMihomoStatus() })
			_ = mihomoObj.Set("getProxies", func() map[string]any {
				res, err := r.bridge.GetMihomoProxies(runCtx)
				if err != nil {
					panic(vm.NewGoError(err))
				}
				return res
			})
			_ = mihomoObj.Set("testDelay", func(name, testURL string, timeoutMs int) int {
				if timeoutMs <= 0 || timeoutMs > 15000 {
					timeoutMs = 5000
				}
				d, err := r.bridge.TestProxyDelay(runCtx, name, testURL, timeoutMs)
				if err != nil {
					return -1
				}
				return d
			})
		}
		if hasSelect && hookName != "view" {
			_ = mihomoObj.Set("selectProxy", func(group, node string) bool {
				if err := r.bridge.SelectProxy(runCtx, group, node); err != nil {
					panic(vm.NewGoError(err))
				}
				return true
			})
		}
		_ = ctxObj.Set("mihomo", mihomoObj)
	}

	if inst.EffectivePermission(PermNotify) && hookName != "notify" && hookName != "view" {
		sent := 0
		notifyObj := vm.NewObject()
		_ = notifyObj.Set("send", func(opts map[string]any) bool {
			sent++
			if sent > MaxNotifyPerRun {
				panic(vm.NewGoError(fmt.Errorf("单次运行通知发送次数超出上限（%d）", MaxNotifyPerRun)))
			}
			if opts == nil {
				opts = map[string]any{}
			}
			title, _ := opts["title"].(string)
			message, _ := opts["message"].(string)
			level, _ := opts["level"].(string)
			key, _ := opts["key"].(string)
			if level == "" {
				level = "info"
			}
			var cooldown time.Duration
			if cd, ok := toInt64(opts["cooldownSec"]); ok && cd > 0 {
				cooldown = time.Duration(cd) * time.Second
			}
			if err := r.bridge.SendNotify(runCtx, inst.ID, title, message, level, key, cooldown); err != nil {
				panic(vm.NewGoError(err))
			}
			return true
		})
		_ = ctxObj.Set("notify", notifyObj)
	}
}

func resolveHookFn(vm *goja.Runtime, names ...string) (goja.Callable, error) {
	for _, name := range names {
		val := vm.Get(name)
		if val == nil || goja.IsUndefined(val) || goja.IsNull(val) {
			continue
		}
		if fn, ok := goja.AssertFunction(val); ok {
			return fn, nil
		}
	}
	return nil, errors.New("hook function not found")
}

func formatGojaError(err error, timeout time.Duration) error {
	if err == nil {
		return nil
	}
	var interrupted *goja.InterruptedError
	if errors.As(err, &interrupted) {
		if cause, ok := interrupted.Value().(error); ok && errors.Is(cause, errPluginTimeout) {
			return fmt.Errorf("插件执行超时（超过 %s）", timeout.Round(time.Millisecond))
		}
		return fmt.Errorf("插件执行被中断: %v", interrupted.Value())
	}
	var jsErr *goja.Exception
	if errors.As(err, &jsErr) {
		return fmt.Errorf("插件 JS 执行错误: %s", strings.TrimSpace(jsErr.String()))
	}
	return fmt.Errorf("插件脚本错误: %w", err)
}

func formatJSArg(vm *goja.Runtime, val goja.Value) string {
	if val == nil || goja.IsUndefined(val) {
		return "undefined"
	}
	if goja.IsNull(val) {
		return "null"
	}
	if obj, ok := val.(*goja.Object); ok {
		if jsonVal := vm.Get("JSON"); jsonVal != nil {
			if jsonObj := jsonVal.ToObject(vm); jsonObj != nil {
				if stringifyFn, ok := goja.AssertFunction(jsonObj.Get("stringify")); ok {
					if strVal, err := stringifyFn(jsonObj, obj); err == nil && strVal != nil && !goja.IsUndefined(strVal) {
						return strVal.String()
					}
				}
			}
		}
	}
	return val.String()
}

func formatLogStrings(entries []LogEntry) []string {
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, fmt.Sprintf("[%s] %s", e.Level, e.Message))
	}
	return out
}

func normalizeForJSONWithSize(v any) (any, int) {
	raw, err := json.Marshal(v)
	if err != nil {
		s := fmt.Sprint(v)
		return s, len(s) + 2
	}
	var out any
	if err := json.Unmarshal(raw, &out); err != nil {
		s := fmt.Sprint(v)
		return s, len(s) + 2
	}
	return out, len(raw)
}

func toInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case int:
		return int64(n), true
	case int64:
		return n, true
	case float64:
		return int64(n), true
	case json.Number:
		i, err := n.Int64()
		return i, err == nil
	default:
		return 0, false
	}
}
