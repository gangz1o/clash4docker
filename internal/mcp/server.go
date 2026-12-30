package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"runtime/debug"
	"sort"
	"strings"
	"time"

	"github.com/gangz1o/clash4docker/internal/app"
	"github.com/gangz1o/clash4docker/internal/audit"
	"github.com/gangz1o/clash4docker/internal/config"
)

const serverInstructions = `你是 Glash（Mihomo/Clash 代理控制中心）的内置 MCP 服务。操作前请遵守以下最佳实践：
1. 添加自定义规则或挂载规则集前，先调用 glash_list_groups 确认当前真实存在的策略组名称（或使用内置目标 DIRECT / REJECT / REJECT-DROP），不要猜测策略组名。
2. 挂载外部规则集前，先调用 glash_browse_rulesets 从 MetaCubeX / blackmatrix7 / Loyalsoldier 真实目录中检索，优先选用 MetaCubeX .mrs 二进制规则集（低内存、加载快），禁止凭空编造 GitHub URL。
3. 网络故障排查时，按顺序检查：glash_get_overview → glash_probe_network → glash_query_dns → glash_simulate_rule_match → glash_list_connections，用实测证据定位根因后再动手修改。
4. 所有写操作均会经过编译器校验、mihomo -t 预检与快照备份；重大变更建议先传 dry_run: true 预览；如需撤销改动，使用 glash_list_snapshots + glash_rollback_snapshot 一键回滚。`

type toolHandler func(ctx context.Context, args map[string]any) (any, error)

const (
	defaultToolTimeout = 45 * time.Second
	longToolTimeout    = 120 * time.Second
)

type registeredTool struct {
	def           ToolDef
	requiredTier  config.MCPAccessMode
	requiresWrite bool
	pluginBridge  bool
	timeout       time.Duration
	handler       toolHandler
}

// InfoSummary exposes live MCP capability metadata for the Web Console settings page.
type InfoSummary struct {
	Enabled            bool                 `json:"enabled"`
	Endpoint           string               `json:"endpoint"`
	SuggestedEndpoints []string             `json:"suggestedEndpoints"`
	AccessMode         config.MCPAccessMode `json:"accessMode"`
	ExposePlugins      bool                 `json:"exposePlugins"`
	ReadOnlyHost       bool                 `json:"readOnlyHost"`
	ActiveSessions     int                  `json:"activeSessions"`
	ToolCount          int                  `json:"toolCount"`
	PromptCount        int                  `json:"promptCount"`
	ResourceCount      int                  `json:"resourceCount"`
	Tools              []ToolSummaryItem    `json:"tools"`
	Prompts            []PromptDef          `json:"prompts"`
	RecentEvents       []audit.Event        `json:"recentEvents"`
}

type ToolSummaryItem struct {
	Name        string               `json:"name"`
	Description string               `json:"description"`
	Tier        config.MCPAccessMode `json:"tier"`
	ReadOnly    bool                 `json:"readOnly"`
	Plugin      bool                 `json:"plugin,omitempty"`
}

type Server struct {
	svc       *app.Service
	sessions  *sessionStore
	tools     map[string]registeredTool
	toolOrder []string
	resources []ResourceDef
	prompts   []PromptDef
}

func NewServer(svc *app.Service) *Server {
	s := &Server{
		svc:      svc,
		sessions: newSessionStore(),
		tools:    make(map[string]registeredTool),
	}
	s.registerReadCoreTools()
	s.registerReadRuleTools()
	s.registerReadNetTools()
	s.registerWriteTools()
	s.registerHomeTools()
	s.registerPluginTools()
	s.registerResourcesAndPrompts()
	return s
}

func (s *Server) registerTool(t registeredTool) {
	s.tools[t.def.Name] = t
	s.toolOrder = append(s.toolOrder, t.def.Name)
}

func (s *Server) currentConfig() config.MCPSettings {
	cfg, err := s.svc.Store().LoadMCPSettings()
	if err != nil {
		return config.DefaultMCPSettings()
	}
	return cfg
}

// InfoSnapshot returns active MCP status, visible tools for the current tier, prompts, and recent MCP audit events.
func (s *Server) InfoSnapshot() InfoSummary {
	cfg := s.currentConfig()
	visible := s.visibleTools(cfg)
	toolItems := make([]ToolSummaryItem, 0, len(visible))
	for _, t := range visible {
		ro := t.def.Annotations != nil && t.def.Annotations.ReadOnlyHint
		toolItems = append(toolItems, ToolSummaryItem{
			Name:        t.def.Name,
			Description: t.def.Description,
			Tier:        t.requiredTier,
			ReadOnly:    ro,
			Plugin:      t.pluginBridge,
		})
	}

	recent := make([]audit.Event, 0, 12)
	if s.svc.Audit() != nil {
		for _, evt := range s.svc.Audit().List(80) {
			if evt.Category == "mcp" {
				recent = append(recent, evt)
				if len(recent) >= 12 {
					break
				}
			}
		}
	}

	return InfoSummary{
		Enabled:        cfg.Enabled,
		Endpoint:       "/mcp",
		AccessMode:     cfg.AccessMode,
		ExposePlugins:  cfg.ExposePlugins,
		ReadOnlyHost:   s.svc.Store().IsReadOnly(),
		ActiveSessions: s.sessions.count(),
		ToolCount:      len(toolItems),
		PromptCount:    len(s.prompts),
		ResourceCount:  len(s.resources),
		Tools:          toolItems,
		Prompts:        s.prompts,
		RecentEvents:   recent,
	}
}

// HandleHTTP serves the MCP Streamable HTTP endpoint (/mcp).
// Authentication and Origin checks are enforced by the API layer before calling HandleHTTP.
func (s *Server) HandleHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodDelete:
		if sid := strings.TrimSpace(r.Header.Get("Mcp-Session-Id")); sid != "" {
			s.sessions.delete(sid)
		}
		w.WriteHeader(http.StatusNoContent)
		return
	case http.MethodGet:
		// Server-initiated SSE notifications are not used; return 405 per Streamable HTTP spec.
		w.Header().Set("Allow", "POST, DELETE")
		writeRPCJSON(w, http.StatusMethodNotAllowed, map[string]string{
			"error": "GET SSE stream is not enabled; send JSON-RPC requests via POST /mcp",
		})
		return
	case http.MethodPost:
		// Continue below.
	default:
		w.Header().Set("Allow", "POST, DELETE")
		writeRPCJSON(w, http.StatusMethodNotAllowed, map[string]string{
			"error": "method not allowed",
		})
		return
	}

	raw, err := io.ReadAll(io.LimitReader(r.Body, maxRequestBodyBytes+1))
	if err != nil {
		writeRPCJSON(w, http.StatusBadRequest, rpcErrorResponse(nil, errCodeParseError, "failed to read request body"))
		return
	}
	if len(raw) > maxRequestBodyBytes {
		writeRPCJSON(w, http.StatusRequestEntityTooLarge, rpcErrorResponse(nil, errCodeInvalidRequest, "request body exceeds 1MB limit"))
		return
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		writeRPCJSON(w, http.StatusBadRequest, rpcErrorResponse(nil, errCodeParseError, "empty request body"))
		return
	}

	cfg := s.currentConfig()
	sessionHeader := strings.TrimSpace(r.Header.Get("Mcp-Session-Id"))

	// Handle JSON-RPC batch array or single object.
	if trimmed[0] == '[' {
		var batch []rpcRequest
		if err := json.Unmarshal(trimmed, &batch); err != nil || len(batch) == 0 {
			writeRPCJSON(w, http.StatusBadRequest, rpcErrorResponse(nil, errCodeParseError, "invalid JSON-RPC batch"))
			return
		}
		if len(batch) > 32 {
			writeRPCJSON(w, http.StatusBadRequest, rpcErrorResponse(nil, errCodeInvalidRequest, "batch size exceeds limit (32)"))
			return
		}
		if sessionHeader != "" && !batchHasInitialize(batch) {
			if !s.sessions.touch(sessionHeader) {
				writeRPCJSON(w, http.StatusNotFound, rpcErrorResponse(nil, errCodeInvalidRequest, "unknown or expired Mcp-Session-Id; please re-initialize"))
				return
			}
		}
		responses := make([]rpcResponse, 0, len(batch))
		var newSessionID string
		for _, req := range batch {
			resp, sid := s.dispatchRequest(r.Context(), req, cfg)
			if sid != "" {
				newSessionID = sid
			}
			if resp != nil {
				responses = append(responses, *resp)
			}
		}
		if newSessionID != "" {
			w.Header().Set("Mcp-Session-Id", newSessionID)
		}
		if len(responses) == 0 {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		writeRPCJSON(w, http.StatusOK, responses)
		return
	}

	var req rpcRequest
	if err := json.Unmarshal(trimmed, &req); err != nil {
		writeRPCJSON(w, http.StatusBadRequest, rpcErrorResponse(nil, errCodeParseError, "invalid JSON-RPC payload"))
		return
	}
	if req.Method != "initialize" && sessionHeader != "" {
		if !s.sessions.touch(sessionHeader) {
			writeRPCJSON(w, http.StatusNotFound, rpcErrorResponse(req.ID, errCodeInvalidRequest, "unknown or expired Mcp-Session-Id; please re-initialize"))
			return
		}
	}

	resp, newSessionID := s.dispatchRequest(r.Context(), req, cfg)
	if newSessionID != "" {
		w.Header().Set("Mcp-Session-Id", newSessionID)
	}
	if resp == nil {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	writeRPCJSON(w, http.StatusOK, resp)
}

func batchHasInitialize(batch []rpcRequest) bool {
	for _, r := range batch {
		if r.Method == "initialize" {
			return true
		}
	}
	return false
}

func (s *Server) dispatchRequest(ctx context.Context, req rpcRequest, cfg config.MCPSettings) (*rpcResponse, string) {
	if req.JSONRPC != "" && req.JSONRPC != "2.0" {
		if req.isNotification() {
			return nil, ""
		}
		r := rpcErrorResponse(req.ID, errCodeInvalidRequest, "only JSON-RPC 2.0 is supported")
		return &r, ""
	}
	if strings.TrimSpace(req.Method) == "" {
		if req.isNotification() {
			return nil, ""
		}
		r := rpcErrorResponse(req.ID, errCodeInvalidRequest, "missing method")
		return &r, ""
	}

	// Notifications do not produce JSON-RPC responses.
	if req.isNotification() {
		return nil, ""
	}

	switch req.Method {
	case "initialize":
		return s.handleInitialize(req)
	case "ping":
		return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{}}, ""
	case "tools/list":
		return s.handleToolsList(req, cfg), ""
	case "tools/call":
		return s.handleToolsCall(ctx, req, cfg), ""
	case "resources/list":
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result:  map[string]any{"resources": s.resources},
		}, ""
	case "resources/templates/list":
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result:  map[string]any{"resourceTemplates": []any{}},
		}, ""
	case "resources/read":
		return s.handleResourcesRead(ctx, req), ""
	case "prompts/list":
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result:  map[string]any{"prompts": s.prompts},
		}, ""
	case "prompts/get":
		return s.handlePromptsGet(req), ""
	default:
		r := rpcErrorResponse(req.ID, errCodeMethodNotFound, fmt.Sprintf("method %q not found", req.Method))
		return &r, ""
	}
}

func (s *Server) handleInitialize(req rpcRequest) (*rpcResponse, string) {
	var params struct {
		ProtocolVersion string `json:"protocolVersion"`
		ClientInfo      struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"clientInfo"`
	}
	if len(req.Params) > 0 {
		_ = json.Unmarshal(req.Params, &params)
	}
	version := negotiateProtocolVersion(params.ProtocolVersion)
	clientName := strings.TrimSpace(params.ClientInfo.Name)
	sessionID := s.sessions.create(version, clientName)
	if clientName != "" {
		s.svc.AuditMCP("info", fmt.Sprintf("客户端「%s」建立 MCP 会话（协议 %s）", clientName, version))
	}

	return &rpcResponse{
		JSONRPC: "2.0",
		ID:      req.ID,
		Result: map[string]any{
			"protocolVersion": version,
			"capabilities": map[string]any{
				"tools":     map[string]any{"listChanged": false},
				"resources": map[string]any{"subscribe": false, "listChanged": false},
				"prompts":   map[string]any{"listChanged": false},
			},
			"serverInfo": map[string]any{
				"name":    "glash",
				"version": s.svc.Version(),
			},
			"instructions": serverInstructions,
		},
	}, sessionID
}

func (s *Server) handleToolsList(req rpcRequest, cfg config.MCPSettings) *rpcResponse {
	visible := s.visibleTools(cfg)
	defs := make([]ToolDef, 0, len(visible))
	for _, t := range visible {
		defs = append(defs, t.def)
	}
	return &rpcResponse{
		JSONRPC: "2.0",
		ID:      req.ID,
		Result: map[string]any{
			"tools": defs,
		},
	}
}

func (s *Server) handleToolsCall(ctx context.Context, req rpcRequest, cfg config.MCPSettings) *rpcResponse {
	var params struct {
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments"`
	}
	if err := json.Unmarshal(req.Params, &params); err != nil || strings.TrimSpace(params.Name) == "" {
		r := rpcErrorResponse(req.ID, errCodeInvalidParams, "invalid tools/call params: name is required")
		return &r
	}
	tool, ok := s.tools[params.Name]
	if !ok {
		r := rpcErrorResponse(req.ID, errCodeInvalidParams, fmt.Sprintf("unknown tool: %s", params.Name))
		return &r
	}
	if tool.pluginBridge && !cfg.ExposePlugins {
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result:  toolErrorResult("插件能力桥接已关闭，请在 Glash 设置 → AI / MCP 中开启「桥接已安装插件能力」"),
		}
	}
	if !accessTierAllowed(cfg.AccessMode, tool.requiredTier) {
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result:  toolErrorResult(fmt.Sprintf("当前 MCP 权限档位为 %s，工具 %s 需要 %s 档位；请在 Glash 控制台「设置 → AI / MCP」中调整权限", cfg.AccessMode, tool.def.Name, tool.requiredTier)),
		}
	}
	if tool.requiresWrite && s.svc.Store().IsReadOnly() {
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result:  toolErrorResult("当前 Glash 运行在只读模式（config 目录不可写），无法执行修改操作"),
		}
	}

	args := params.Arguments
	if args == nil {
		args = map[string]any{}
	}
	timeout := tool.timeout
	if timeout <= 0 {
		timeout = defaultToolTimeout
	}
	toolCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	data, err, panicked := executeToolSafely(toolCtx, tool, args)
	if panicked {
		r := rpcErrorResponse(req.ID, errCodeInternalError, err.Error())
		return &r
	}
	if err != nil {
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result:  toolErrorResult(err.Error()),
		}
	}
	return &rpcResponse{
		JSONRPC: "2.0",
		ID:      req.ID,
		Result:  toolJSONResult(data),
	}
}

func executeToolSafely(ctx context.Context, tool registeredTool, args map[string]any) (data any, err error, panicked bool) {
	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("[glash-mcp] panic in tool %s: %v\n%s", tool.def.Name, rec, string(debug.Stack()))
			err = fmt.Errorf("internal error executing tool %s", tool.def.Name)
			panicked = true
		}
	}()
	data, err = tool.handler(ctx, args)
	return data, err, false
}

func (s *Server) visibleTools(cfg config.MCPSettings) []registeredTool {
	out := make([]registeredTool, 0, len(s.toolOrder))
	isROHost := s.svc.Store().IsReadOnly()
	for _, name := range s.toolOrder {
		t := s.tools[name]
		if t.pluginBridge && !cfg.ExposePlugins {
			continue
		}
		if !accessTierAllowed(cfg.AccessMode, t.requiredTier) {
			continue
		}
		if t.requiresWrite && isROHost {
			continue
		}
		out = append(out, t)
	}
	return out
}

func accessTierAllowed(current, required config.MCPAccessMode) bool {
	return tierRank(current) >= tierRank(required)
}

func tierRank(mode config.MCPAccessMode) int {
	switch mode {
	case config.MCPAccessFull:
		return 3
	case config.MCPAccessStandard:
		return 2
	case config.MCPAccessReadOnly:
		return 1
	default:
		return 2
	}
}

func toolJSONResult(v any) ToolCallResult {
	var text string
	switch s := v.(type) {
	case string:
		text = s
	default:
		raw, err := json.MarshalIndent(v, "", "  ")
		if err != nil {
			text = fmt.Sprint(v)
		} else {
			text = string(raw)
		}
	}
	return ToolCallResult{
		Content: []ContentBlock{{Type: "text", Text: text}},
	}
}

func toolErrorResult(msg string) ToolCallResult {
	return ToolCallResult{
		Content: []ContentBlock{{Type: "text", Text: msg}},
		IsError: true,
	}
}

func rpcErrorResponse(id json.RawMessage, code int, msg string) rpcResponse {
	if len(id) == 0 {
		id = json.RawMessage("null")
	}
	return rpcResponse{
		JSONRPC: "2.0",
		ID:      id,
		Error:   &rpcError{Code: code, Message: msg},
	}
}

func writeRPCJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// Argument extraction helpers

func argString(args map[string]any, key string) string {
	v, ok := args[key]
	if !ok || v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s)
	}
	return strings.TrimSpace(fmt.Sprint(v))
}

func argBool(args map[string]any, key string, def bool) bool {
	v, ok := args[key]
	if !ok || v == nil {
		return def
	}
	if b, ok := v.(bool); ok {
		return b
	}
	return def
}

func argInt(args map[string]any, key string, def int) int {
	v, ok := args[key]
	if !ok || v == nil {
		return def
	}
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case int64:
		return int(n)
	case json.Number:
		if i, err := n.Int64(); err == nil {
			return int(i)
		}
	}
	return def
}

func argStringSlice(args map[string]any, key string) []string {
	v, ok := args[key]
	if !ok || v == nil {
		return nil
	}
	rawList, ok := v.([]any)
	if !ok {
		if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
			return []string{strings.TrimSpace(s)}
		}
		return nil
	}
	out := make([]string, 0, len(rawList))
	for _, item := range rawList {
		if s := strings.TrimSpace(fmt.Sprint(item)); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// redactURL masks secret path tokens and query strings while preserving scheme + host.
func redactURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "[redacted]"
	}
	if u.Path == "" && u.RawQuery == "" {
		return u.Scheme + "://" + u.Host
	}
	return u.Scheme + "://" + u.Host + "/***"
}

func sortedMapKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
