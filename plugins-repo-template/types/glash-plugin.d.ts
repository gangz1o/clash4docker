/**
 * Glash Plugin Runtime Host API Type Definitions (Spec v1)
 *
 * 在插件 main.js 第一行添加以下三斜线引用，即可在 VS Code / Cursor 中获得完整智能补全：
 *   /// <reference path="../../types/glash-plugin.d.ts" />
 */

interface GlashPluginMeta {
  readonly id: string;
  readonly name: string;
  readonly version: string;
}

interface GlashHashAPI {
  sha256Hex(input: string): string;
  sha256Base64(input: string): string;
  hmacSha256Hex(key: string, message: string): string;
  hmacSha256Base64(key: string, message: string): string;
}

interface GlashBase64API {
  encode(input: string): string;
  decode(input: string): string;
}

interface GlashCompileHelpers {
  ensureArray<T = unknown>(obj: Record<string, unknown>, key: string): T[];
  /** 将去重后的规则数组前置插入到 config.rules 最顶部 */
  prependRules(config: MihomoConfig, rules: string[]): void;
  /** 插入或覆盖 config['rule-providers'][name] */
  upsertRuleProvider(config: MihomoConfig, name: string, def: Record<string, unknown>): void;
  /** 插入或更新策略组；position 支持 'top' | 'bottom' */
  upsertProxyGroup(
    config: MihomoConfig,
    group: Record<string, unknown> & { name: string },
    position?: 'top' | 'bottom',
  ): void;
  /** 过滤节点后自动清理所有策略组中指向已删除节点的悬空引用，防 mihomo -t 报错 */
  cleanDanglingGroupRefs(config: MihomoConfig): void;
}

interface GlashStorageAPI {
  get<T = unknown>(key: string): T | null;
  /** 写入持久化键值（单插件总配额 256KB；在 getView 中调用会被忽略） */
  set(key: string, value: unknown): void;
  delete(key: string): void;
  keys(): string[];
}

interface GlashHTTPRequestOptions {
  url: string;
  method?: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE' | 'HEAD';
  headers?: Record<string, string>;
  body?: string | Record<string, unknown>;
  /** 单次请求超时毫秒数（500 ~ 30000，默认 10000） */
  timeoutMs?: number;
  /** 代理策略：'direct'（默认直连）| 'local' | 'auto'（经本机 Mihomo） */
  proxy?: 'direct' | 'local' | 'auto';
  followRedirects?: boolean;
}

interface GlashHTTPResponse {
  ok: boolean;
  status: number;
  headers?: Record<string, string>;
  body?: string;
  finalUrl?: string;
  elapsedMs: number;
  error: string;
}

interface GlashHTTPAPI {
  /** 需要权限 `http`（访问局域网还需 `http:lan`），单次运行上限 30 次，响应体上限 1MB */
  request?(opts: GlashHTTPRequestOptions): GlashHTTPResponse;
  /** 需要权限 `proxy_http`，通过 __glash_probe__ 隔离通道指定节点发起探测，上限 60 次 */
  requestThroughNode?(nodeName: string, opts: GlashHTTPRequestOptions): GlashHTTPResponse;
}

interface GlashMihomoProxyInfo {
  name?: string;
  type: string;
  now?: string;
  all?: string[];
  udp?: boolean;
  history?: Array<{ time: string; delay: number }>;
  [key: string]: unknown;
}

interface GlashMihomoAPI {
  /** 需要权限 `mihomo:read` */
  getStatus?(): { running: boolean; pid: number; version: string; variant?: string; restartCount?: number };
  /** 需要权限 `mihomo:read` */
  getProxies?(): Record<string, GlashMihomoProxyInfo>;
  /** 需要权限 `mihomo:read`，失败返回 -1 */
  testDelay?(nodeName: string, testUrl?: string, timeoutMs?: number): number;
  /** 需要高危权限 `mihomo:select` */
  selectProxy?(group: string, node: string): boolean;
}

interface GlashNotifyAPI {
  /** 需要权限 `notify`，单次运行上限 5 次（onNotify 中自动禁用防递归） */
  send(opts: {
    title: string;
    message: string;
    level?: 'info' | 'warn' | 'error';
    key?: string;
    cooldownSec?: number;
  }): boolean;
}

interface GlashPluginContext<TSettings = Record<string, any>> {
  readonly plugin: GlashPluginMeta;
  readonly profileName: string;
  readonly settings: TSettings;
  readonly hash: GlashHashAPI;
  readonly base64: GlashBase64API;
  readonly helpers: GlashCompileHelpers;
  /** 仅当授予 `storage` 权限且在非 compile 钩子中可用 */
  readonly storage?: GlashStorageAPI;
  /** 仅当授予 `http`/`http:lan`/`proxy_http` 权限且在 cron/action/notify 中可用 */
  readonly http?: GlashHTTPAPI;
  /** 仅当授予 `mihomo:read`/`mihomo:select` 权限且在非 compile 钩子中可用 */
  readonly mihomo?: GlashMihomoAPI;
  /** 仅当授予 `notify` 权限且在 cron/action 中可用 */
  readonly notify?: GlashNotifyAPI;
  log(...args: unknown[]): void;
  info(...args: unknown[]): void;
  warn(...args: unknown[]): void;
  error(...args: unknown[]): void;
  now(): string;
}

interface MihomoConfig {
  proxies?: Array<Record<string, any>>;
  'proxy-groups'?: Array<Record<string, any>>;
  'proxy-providers'?: Record<string, Record<string, any>>;
  'rule-providers'?: Record<string, Record<string, any>>;
  rules?: string[];
  dns?: Record<string, any>;
  [key: string]: any;
}

interface GlashNotifyEvent {
  category: string;
  level: 'info' | 'warn' | 'error' | string;
  title: string;
  message: string;
  timestamp: string;
}

interface GlashViewSpec {
  updatedAt?: string;
  summary?: Array<{ label: string; value: string; hint?: string; tone?: 'neutral' | 'ok' | 'info' | 'warn' | 'err' }>;
  alerts?: Array<{ tone?: 'info' | 'ok' | 'warn' | 'err'; text: string }>;
  tables?: Array<{
    title?: string;
    columns: string[];
    rows: Array<Array<{ text: string; badge?: 'ok' | 'info' | 'warn' | 'err' | 'muted'; mono?: boolean }>>;
  }>;
  actions?: Array<{ id: string; label: string; description?: string; confirm?: string }>;
}

interface GlashActionReturn {
  message?: string;
  refreshView?: boolean;
}

/** 生命周期钩子签名声明（按需在 main.js 中定义） */
declare function onCompile(config: MihomoConfig, ctx: GlashPluginContext): MihomoConfig;
declare function onCron(ctx: GlashPluginContext): void;
declare function onAction(
  actionId: string,
  payload: Record<string, any>,
  ctx: GlashPluginContext,
): string | GlashActionReturn | void;
declare function onNotify(event: GlashNotifyEvent, ctx: GlashPluginContext): void;
declare function getView(ctx: GlashPluginContext): GlashViewSpec;
