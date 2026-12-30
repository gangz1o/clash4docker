package compiler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/dop251/goja"
	"gopkg.in/yaml.v3"
)

const (
	defaultScriptTimeout   = 5 * time.Second
	maxScriptBytes         = 512 * 1024
	maxScriptLogLines      = 200
	maxScriptLogLineLen    = 2048
	maxScriptLogTotalBytes = 64 * 1024
)

var errScriptTimeout = errors.New("script execution timeout")

// scriptPolyfills patches a small set of modern ES2020-2023 helpers commonly used
// in Clash Verge Rev / Mihomo Party override scripts when absent in the JS runtime.
const scriptPolyfills = `
(function () {
  function def(target, name, fn) {
    if (target && typeof target[name] !== 'function') {
      Object.defineProperty(target, name, {
        value: fn,
        writable: true,
        configurable: true,
        enumerable: false,
      });
    }
  }
  def(String.prototype, 'replaceAll', function (search, replacement) {
    if (search instanceof RegExp) {
      if (!search.global) {
        throw new TypeError('String.prototype.replaceAll called with a non-global RegExp argument');
      }
      return this.replace(search, replacement);
    }
    var s = String(this);
    var find = String(search);
    if (find === '') {
      if (typeof replacement === 'function') {
        var chars = s.split('');
        var out = String(replacement('', 0, s));
        for (var i = 0; i < chars.length; i++) {
          out += chars[i] + String(replacement('', i + 1, s));
        }
        return out;
      }
      var rep = String(replacement);
      return rep + s.split('').join(rep) + rep;
    }
    if (typeof replacement === 'function') {
      var res = '';
      var pos = 0;
      while (true) {
        var idx = s.indexOf(find, pos);
        if (idx === -1) return res + s.slice(pos);
        res += s.slice(pos, idx) + String(replacement(find, idx, s));
        pos = idx + find.length;
      }
    }
    return s.split(find).join(String(replacement));
  });
  def(Array.prototype, 'at', function (n) {
    var len = this.length >>> 0;
    var k = Math.trunc(Number(n)) || 0;
    if (k < 0) k += len;
    if (k < 0 || k >= len) return undefined;
    return this[k];
  });
  def(String.prototype, 'at', function (n) {
    var s = String(this);
    var k = Math.trunc(Number(n)) || 0;
    if (k < 0) k += s.length;
    if (k < 0 || k >= s.length) return undefined;
    return s.charAt(k);
  });
  def(Array.prototype, 'findLast', function (predicate, thisArg) {
    for (var i = this.length - 1; i >= 0; i--) {
      if (predicate.call(thisArg, this[i], i, this)) return this[i];
    }
    return undefined;
  });
  def(Array.prototype, 'findLastIndex', function (predicate, thisArg) {
    for (var i = this.length - 1; i >= 0; i--) {
      if (predicate.call(thisArg, this[i], i, this)) return i;
    }
    return -1;
  });
  def(Object, 'hasOwn', function (obj, prop) {
    return Object.prototype.hasOwnProperty.call(obj, prop);
  });
  if (typeof globalThis.structuredClone !== 'function') {
    globalThis.structuredClone = function (val) {
      return val === undefined ? undefined : JSON.parse(JSON.stringify(val));
    };
  }
})();
`

type scriptRunOptions struct {
	ProfileName string
	Timeout     time.Duration
}

// applyOverrideScripts runs one or more Clash Verge Rev compatible JS scripts
// (`function main(config, profileName) { return config; }`) in isolated pure-Go sandboxes.
func applyOverrideScripts(
	ctx context.Context,
	root *yaml.Node,
	scripts []string,
	opts scriptRunOptions,
) (*yaml.Node, *yaml.Node, []string, error) {
	if len(scripts) == 0 {
		return nil, root, nil, nil
	}
	curJSON, err := yamlMappingNodeToJSON(root)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("准备扩展脚本输入失败: %w", err)
	}
	nextJSON, allLogs, err := applyOverrideScriptsJSON(ctx, curJSON, scripts, opts)
	if err != nil {
		return nil, nil, allLogs, err
	}
	doc, nextRoot, err := jsonToYAMLMappingDoc(nextJSON)
	if err != nil {
		return nil, nil, allLogs, fmt.Errorf("转换扩展脚本输出为 YAML 失败: %w", err)
	}
	return doc, nextRoot, allLogs, nil
}

func applyOverrideScriptsJSON(
	ctx context.Context,
	curJSON []byte,
	scripts []string,
	opts scriptRunOptions,
) ([]byte, []string, error) {
	if len(scripts) == 0 {
		return curJSON, nil, nil
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = defaultScriptTimeout
	}

	var allLogs []string
	multi := len(scripts) > 1
	for idx, src := range scripts {
		if len(src) > maxScriptBytes {
			return nil, allLogs, fmt.Errorf("JS 扩展脚本体积超出上限（最大 %d KB）", maxScriptBytes/1024)
		}
		scriptName := "override.js"
		if multi {
			scriptName = fmt.Sprintf("override-%d.js", idx+1)
		}
		nextJSON, logs, err := runSingleOverrideScript(ctx, curJSON, src, scriptName, opts.ProfileName, timeout)
		if multi && len(logs) > 0 {
			prefix := fmt.Sprintf("[脚本#%d] ", idx+1)
			for _, line := range logs {
				allLogs = append(allLogs, prefix+line)
			}
		} else {
			allLogs = append(allLogs, logs...)
		}
		if err != nil {
			if multi {
				return nil, allLogs, fmt.Errorf("第 %d 段 %w", idx+1, err)
			}
			return nil, allLogs, err
		}
		curJSON = nextJSON
	}
	return curJSON, allLogs, nil
}

func runSingleOverrideScript(
	ctx context.Context,
	inputJSON []byte,
	scriptSrc string,
	scriptName string,
	profileName string,
	timeout time.Duration,
) ([]byte, []string, error) {
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	vm := goja.New()
	logs := make([]string, 0, 8)
	logBytes := 0
	logTruncated := false

	appendLog := func(level string, call goja.FunctionCall) goja.Value {
		if logTruncated {
			return goja.Undefined()
		}
		if len(logs) >= maxScriptLogLines || logBytes >= maxScriptLogTotalBytes {
			logTruncated = true
			logs = append(logs, "[warn] 控制台日志已达上限，后续输出已省略")
			return goja.Undefined()
		}
		parts := make([]string, 0, len(call.Arguments))
		for _, arg := range call.Arguments {
			parts = append(parts, formatJSLogArg(vm, arg))
		}
		msg := strings.Join(parts, " ")
		if len(msg) > maxScriptLogLineLen {
			msg = msg[:maxScriptLogLineLen] + "...(truncated)"
		}
		line := fmt.Sprintf("[%s] %s", level, msg)
		logs = append(logs, line)
		logBytes += len(line)
		return goja.Undefined()
	}

	consoleObj := vm.NewObject()
	_ = consoleObj.Set("log", func(c goja.FunctionCall) goja.Value { return appendLog("log", c) })
	_ = consoleObj.Set("info", func(c goja.FunctionCall) goja.Value { return appendLog("info", c) })
	_ = consoleObj.Set("warn", func(c goja.FunctionCall) goja.Value { return appendLog("warn", c) })
	_ = consoleObj.Set("error", func(c goja.FunctionCall) goja.Value { return appendLog("error", c) })
	_ = consoleObj.Set("debug", func(c goja.FunctionCall) goja.Value { return appendLog("debug", c) })
	_ = vm.Set("console", consoleObj)

	if _, err := vm.RunScript("polyfills.js", scriptPolyfills); err != nil {
		return nil, logs, fmt.Errorf("初始化 JS 运行时失败: %w", err)
	}

	// Wire cancellation / hard timeout via vm.Interrupt so infinite loops can never stall glashd.
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-runCtx.Done():
			vm.Interrupt(errScriptTimeout)
		case <-done:
		}
	}()

	if _, err := vm.RunScript(scriptName, scriptSrc); err != nil {
		return nil, logs, formatScriptError(err, timeout)
	}

	mainVal, err := vm.RunString("typeof main === 'function' ? main : undefined")
	if err != nil {
		return nil, logs, formatScriptError(err, timeout)
	}
	mainFn, ok := goja.AssertFunction(mainVal)
	if !ok {
		return nil, logs, errors.New("JS 扩展脚本未定义 main(config, profileName) 函数")
	}

	jsonObj := vm.Get("JSON").ToObject(vm)
	parseFn, ok := goja.AssertFunction(jsonObj.Get("parse"))
	if !ok {
		return nil, logs, errors.New("JS 运行时缺少 JSON.parse")
	}
	stringifyFn, ok := goja.AssertFunction(jsonObj.Get("stringify"))
	if !ok {
		return nil, logs, errors.New("JS 运行时缺少 JSON.stringify")
	}

	cfgVal, err := parseFn(jsonObj, vm.ToValue(string(inputJSON)))
	if err != nil {
		return nil, logs, formatScriptError(err, timeout)
	}

	resVal, err := mainFn(goja.Undefined(), cfgVal, vm.ToValue(profileName))
	if err != nil {
		return nil, logs, formatScriptError(err, timeout)
	}

	if resVal == nil || goja.IsUndefined(resVal) || goja.IsNull(resVal) {
		return nil, logs, errors.New("JS 扩展脚本 main() 必须返回配置对象（请检查是否遗漏 return config;）")
	}
	resObj, isObj := resVal.(*goja.Object)
	if !isObj || resObj.ClassName() != "Object" {
		return nil, logs, errors.New("JS 扩展脚本 main() 返回值必须是普通配置对象（不能是数组或基本类型）")
	}

	outVal, err := stringifyFn(jsonObj, resVal)
	if err != nil {
		return nil, logs, fmt.Errorf("JS 扩展脚本返回值无法序列化（可能存在循环引用）: %w", formatScriptError(err, timeout))
	}
	if outVal == nil || goja.IsUndefined(outVal) {
		return nil, logs, errors.New("JS 扩展脚本 main() 返回结果为空")
	}
	return []byte(outVal.String()), logs, nil
}

func formatScriptError(err error, timeout time.Duration) error {
	if err == nil {
		return nil
	}
	var interrupted *goja.InterruptedError
	if errors.As(err, &interrupted) {
		if cause, ok := interrupted.Value().(error); ok && errors.Is(cause, errScriptTimeout) {
			return fmt.Errorf("JS 扩展脚本执行超时（超过 %s，请检查是否存在死循环）", timeout.Round(time.Millisecond))
		}
		return fmt.Errorf("JS 扩展脚本被中断: %v", interrupted.Value())
	}
	var jsErr *goja.Exception
	if errors.As(err, &jsErr) {
		return fmt.Errorf("JS 扩展脚本执行错误: %s", strings.TrimSpace(jsErr.String()))
	}
	return fmt.Errorf("JS 扩展脚本语法或执行错误: %w", err)
}

func formatJSLogArg(vm *goja.Runtime, val goja.Value) string {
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

func yamlMappingNodeToJSON(root *yaml.Node) ([]byte, error) {
	var raw any
	if err := root.Decode(&raw); err != nil {
		return nil, err
	}
	normalized := normalizeYAMLForJSON(raw)
	if normalized == nil {
		normalized = map[string]any{}
	}
	return json.Marshal(normalized)
}

func normalizeYAMLForJSON(v any) any {
	switch val := v.(type) {
	case nil:
		return nil
	case map[string]any:
		out := make(map[string]any, len(val))
		for k, item := range val {
			out[k] = normalizeYAMLForJSON(item)
		}
		return out
	case map[any]any:
		out := make(map[string]any, len(val))
		for k, item := range val {
			out[fmt.Sprint(k)] = normalizeYAMLForJSON(item)
		}
		return out
	case []any:
		out := make([]any, len(val))
		for i, item := range val {
			out[i] = normalizeYAMLForJSON(item)
		}
		return out
	case float64:
		if math.IsNaN(val) || math.IsInf(val, 0) {
			return nil
		}
		return val
	case time.Time:
		return val.Format(time.RFC3339)
	default:
		return val
	}
}

const maxJSONYAMLDepth = 64

func jsonToYAMLMappingDoc(raw []byte) (*yaml.Node, *yaml.Node, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	tok, err := dec.Token()
	if err != nil {
		return nil, nil, err
	}
	root, err := decodeJSONTokenToYAMLNode(dec, tok, 0)
	if err != nil {
		return nil, nil, err
	}
	if root.Kind != yaml.MappingNode {
		return nil, nil, errors.New("脚本输出根节点必须是对象")
	}
	doc := &yaml.Node{
		Kind:    yaml.DocumentNode,
		Content: []*yaml.Node{root},
	}
	return doc, root, nil
}

// decodeJSONTokenToYAMLNode streams JSON directly into yaml.Node while preserving
// exact JavaScript property insertion order (critical for ordered Mihomo maps like
// dns.nameserver-policy where top entries take precedence).
func decodeJSONTokenToYAMLNode(dec *json.Decoder, tok json.Token, depth int) (*yaml.Node, error) {
	if depth > maxJSONYAMLDepth {
		return nil, fmt.Errorf("脚本输出 JSON 嵌套层级超过上限 (%d)", maxJSONYAMLDepth)
	}
	switch t := tok.(type) {
	case json.Delim:
		switch t {
		case '{':
			m := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
			for dec.More() {
				kTok, err := dec.Token()
				if err != nil {
					return nil, err
				}
				kStr, ok := kTok.(string)
				if !ok {
					return nil, fmt.Errorf("JSON 对象键必须为字符串: %v", kTok)
				}
				vTok, err := dec.Token()
				if err != nil {
					return nil, err
				}
				vNode, err := decodeJSONTokenToYAMLNode(dec, vTok, depth+1)
				if err != nil {
					return nil, err
				}
				m.Content = append(m.Content,
					&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: kStr},
					vNode,
				)
			}
			if _, err := dec.Token(); err != nil {
				return nil, err
			}
			return m, nil
		case '[':
			seq := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
			for dec.More() {
				itemTok, err := dec.Token()
				if err != nil {
					return nil, err
				}
				itemNode, err := decodeJSONTokenToYAMLNode(dec, itemTok, depth+1)
				if err != nil {
					return nil, err
				}
				seq.Content = append(seq.Content, itemNode)
			}
			if _, err := dec.Token(); err != nil {
				return nil, err
			}
			return seq, nil
		default:
			return nil, fmt.Errorf("意外的 JSON 分隔符: %v", t)
		}
	case json.Number:
		s := t.String()
		var val any = s
		if !strings.ContainsAny(s, ".eE") {
			if i, err := t.Int64(); err == nil {
				val = i
			} else if f, err := t.Float64(); err == nil {
				val = f
			}
		} else if f, err := t.Float64(); err == nil {
			val = f
		}
		var n yaml.Node
		if err := n.Encode(val); err != nil {
			return nil, err
		}
		return &n, nil
	default:
		var n yaml.Node
		if err := n.Encode(t); err != nil {
			return nil, err
		}
		return &n, nil
	}
}
