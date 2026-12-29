# Glash 插件开发规范（Spec v1）

本文档是 **Glash 插件生态** 的完整权威开发手册，涵盖清单规范、12 种可视化表单控件、5 类生命周期钩子、Goja 沙箱宿主 API (`ctx.*`)、声明式状态面板、权限与安全红线以及路由器低内存最佳实践。

- **机器可读 JSON Schema**：[`../schemas/plugin.schema.json`](../schemas/plugin.schema.json) · [`../schemas/registry.schema.json`](../schemas/registry.schema.json) · [`../schemas/alliance.schema.json`](../schemas/alliance.schema.json)
- **IDE 智能补全类型**：[`../types/glash-plugin.d.ts`](../types/glash-plugin.d.ts)
- **OpenAPI 3.1 接口文档**：[`./openapi.yaml`](./openapi.yaml)

---

## 一、目录结构与文件体积限制

每个插件存放在 `plugins/<plugin-id>/` 下，目录名必须与 `plugin.json` 中的 `id` 完全一致（正则：`^[a-z0-9][a-z0-9-]{1,48}$`）：

```text
plugins/<plugin-id>/
├── plugin.json    # 必填：插件清单与表单 Schema（≤ 64 KB）
├── main.js        # 必填：插件逻辑源码，ES2020+ Goja 沙箱执行（≤ 512 KB）
├── icon.svg       # 推荐：插件图标（SVG/PNG/WebP，推荐 64×64 圆角底图，≤ 128 KB）
└── README.md      # 推荐：使用说明与常见问题，商店详情抽屉直接渲染（≤ 128 KB）
```

> **图标建议**：Glash 商店直接饱满展示图标（无外层灰框），推荐提供 `viewBox="0 0 64 64"`、自带圆角矩形底色（`rx="16"`）的扁平 SVG 图标，在深浅色模式下均清晰锐利。

---

## 二、`plugin.json` 全字段规范

在 `plugin.json` 顶部添加 `"$schema": "../../schemas/plugin.schema.json"` 可直接在 VS Code / Cursor 获得实时校验与中文提示。

| 字段 | 必填 | 类型 | 说明 |
| :--- | :---: | :--- | :--- |
| `id` | ✅ | `string` | 唯一标识，2–49 位小写字母/数字/短横线，需与目录名一致 |
| `name` | ✅ | `string` | 商店展示名称（≤ 64 字） |
| `description` | ✅ | `string` | 两行内简明简介（≤ 300 字） |
| `author` | ✅ | `string` | 作者名称或组织名 |
| `authorUrl` | 推荐 | `string` | 作者主页 / GitHub 链接（商店卡片可直接点击跳转） |
| `homepage` | 推荐 | `string` | 插件源码/文档主页 |
| `icon` | 推荐 | `string` | 同目录文件名（如 `icon.svg`）、仓库相对路径（`icons/foo.svg`）或外链 HTTPS URL |
| `version` | ✅ | `string` | 语义化版本号（如 `1.0.0`）；每次修改代码必须递增且同步写入 `history` |
| `minGlashVersion` | 可选 | `string` | 最低兼容 Glash 版本（如 `3.2.0`） |
| `labels` | 推荐 | `string[]` | 分类标签（最多 8 个），如 `["分流", "AI", "去广告", "探测", "通知"]` |
| `capabilities` | ✅ | `string[]` | 至少一项：`compile` \| `cron` \| `action` \| `notify` \| `view` |
| `permissions` | 可选 | `string[]` | 运行时权限列表，纯编译类插件留空 `[]` 可获得「零网权限」绿色安全徽章 |
| `defaultCron` | 可选 | `string` | `cron` 能力默认 5 段 Cron 表达式（分 时 日 月 周，如 `0 */6 * * *`） |
| `actions` | 可选 | `ActionSpec[]` | `action` 能力暴露的操作按钮：`{ id, label, description?, confirm? }` |
| `history` | 推荐 | `Record<string,string>` | 版本更新日志，**必须包含当前 `version`** |
| `configSchema` | 可选 | `ConfigField[]` | 可视化配置表单定义 |

---

## 三、`configSchema` 12 种可视化表单控件

Glash 控制面自动将 `configSchema` 渲染为统一风格的表单，支持基础控件和 **Glash 动态联动控件**（自动读取当前订阅的策略组/节点，小白零手抄）：

| `type` | 渲染控件 | JS 中拿到的值类型 | 典型场景 |
| :--- | :--- | :--- | :--- |
| `string` | 单行文本输入框 | `string` | 策略组名称、URL、关键词正则 |
| `password` | 带显示/隐藏开关密码框 | `string` | Webhook 加签密钥、Token（可同时设 `secret: true`） |
| `number` | 数字输入框（支持 `min`/`max`） | `number` | 倍率上限、测速间隔、节点数量上限 |
| `boolean` | 拨动开关 (`Switch`) | `boolean` | 开启 UDP、排除香港节点、完成后推送 |
| `textarea` | 多行等宽文本域 | `string` | 自定义规则片段、多行模板 |
| `select` | 下拉单选框（需配 `options`） | `string` | 去广告强度档位、拦截动作 `REJECT`/`REJECT-DROP` |
| `multiselect` | 胶囊标签多选（需配 `options`） | `string[]` | 勾选待检测平台（ChatGPT / Claude / Netflix / YouTube） |
| `tags` | 多行标签列表（每行一项） | `string[]` | 白名单域名、黑名单域名、排除关键词 |
| `cron` | Cron 输入框 + 常用预设快捷胶囊 | `string` | 自定义定时计划 |
| `proxy_group_select` | **动态可搜索策略组下拉** | `string` | 选择目标策略组 / 前置中转组 |
| `proxy_select` | **动态可搜索代理节点下拉** | `string` | 选择家宽 / 住宅 IP 落地节点 |
| `profile_select` | **动态订阅配置源下拉** | `string` | 限定仅对某个订阅生效 |

```json
{
  "key": "landingNode",
  "label": "家宽 / 住宅 IP 落地节点（可选）",
  "type": "proxy_select",
  "description": "自动从当前订阅节点列表中下拉选择"
}
```

---

## 四、5 类生命周期钩子（`main.js`）

在 `main.js` 顶部添加三斜线引用即可获得全量 IDE 自动补全：

```js
/// <reference path="../../types/glash-plugin.d.ts" />
```

| 钩子函数 | 对应 `capabilities` | 超时上限 | 触发时机与返回值规范 |
| :--- | :---: | :---: | :--- |
| `onCompile(config, ctx)` | `compile` | **5s** | 订阅更新 / 配置编译 / 试运行校验。**必须返回修改后的 `config` 对象**。严格离线纯函数，绝不开放网络权限。 |
| `onCron(ctx)` | `cron` | **90s** | 按用户配置的 5 段 Cron 自动调度触发，或用户在卡片点击「运行」触发。 |
| `onAction(actionId, payload, ctx)` | `action` | **90s** | 用户在已安装卡片或状态页点击按钮触发。可返回 `{ message: "提示语", refreshView: true }`。 |
| `onNotify(event, ctx)` | `notify` | **15s** | Glash 产生系统告警（内核崩溃/订阅失败/智能选路切换）或测试通知时触发。`event` 含 `{ category, level, title, message, timestamp }`。 |
| `getView(ctx)` | `view` | **5s** | 用户打开插件「状态页」时触发。返回声明式 `ViewSpec` JSON，**禁止修改存储或发起网络请求**（只读渲染）。 |

> **JavaScript 运行时说明**：插件运行在纯 Go **Goja** 引擎内（兼容 ES2015–ES2023 常用特性，已内置 `replaceAll`、`at`、`findLast`、`findLastIndex`、`Object.hasOwn`、`structuredClone` Polyfill）。所有宿主 API 均为**同步调用**（无需 `async/await`），降低开发复杂度且避免路由器微任务泄漏。

---

## 五、宿主上下文 API 全参考 (`ctx.*`)

### 5.1 通用零权限能力（所有钩子均可用）
- `ctx.plugin`：`{ id, name, version }`
- `ctx.profileName`：当前编译的订阅名称（仅 `onCompile` 有值）
- `ctx.settings`：合并 `configSchema` 默认值后的用户表单配置对象
- `ctx.log(...)` / `ctx.info(...)` / `ctx.warn(...)` / `ctx.error(...)`：输出到插件专属 200 条持久化环形日志
- `ctx.now()`：返回 UTC ISO-8601 时间字符串
- `ctx.hash`：
  - `sha256Hex(str)` / `sha256Base64(str)`
  - `hmacSha256Hex(key, msg)` / `hmacSha256Base64(key, msg)`（对接钉钉/飞书/签名 Webhook 极方便）
- `ctx.base64`：`encode(str)` / `decode(str)`
- `ctx.helpers`（编译辅助工具集）：
  - `ensureArray(obj, key)`
  - `prependRules(config, rules)`：去重后前置插入到 `config.rules` 顶部
  - `upsertRuleProvider(config, name, providerDef)`：新增或覆盖 `config['rule-providers'][name]`
  - `upsertProxyGroup(config, groupObj, 'top' | 'bottom')`：新增或更新策略组
  - `cleanDanglingGroupRefs(config)`：过滤节点后自动清理所有策略组中的悬空节点引用，防止空组导致 `mihomo -t` 报错

### 5.2 权限受控能力（仅非 `onCompile` 钩子 + 用户明确授权后注入）

| 权限标识 | 风险 | 注入 API | 配额与安全护栏 |
| :--- | :---: | :--- | :--- |
| `storage` | 常规 | `ctx.storage.get(k)` / `set(k, v)` / `delete(k)` / `keys()` | 独立落盘 `kv/<id>.json`，单插件总上限 **256 KB**；`getView` 中只读 |
| `notify` | 常规 | `ctx.notify.send({ title, message, level, key, cooldownSec })` | 单次运行上限 **5 次**；`onNotify` 内自动禁用防递归风暴 |
| `mihomo:read` | 常规 | `ctx.mihomo.getStatus()` / `getProxies()` / `testDelay(name, url, timeoutMs)` | 只读，不暴露管理员 `secret` 与原始订阅链接 |
| `http` | 常规 | `ctx.http.request({ url, method, headers, body, timeoutMs, proxy, followRedirects })` | 单次运行上限 **30 次**，单响应 ≤ **1 MB**；屏蔽 `localhost`/内网 IPv4/云元数据 `169.254`，兼容透明代理 Fake-IP |
| `proxy_http` | 常规 | `ctx.http.requestThroughNode(nodeName, opts)` | 单次运行上限 **60 次**；自动借用 `__glash_probe__` 隔离通道与互斥锁，**不切换业务节点、不打断用户连接** |
| `http:lan` | ⚠️高敏感 | 允许 `ctx.http.request` 访问局域网/回环地址 | 仅内网 Webhook / HomeAssistant / 局域网通知类插件申请 |
| `mihomo:select` | ⚠️高敏感 | `ctx.mihomo.selectProxy(group, node)` | 切换策略组当前选中节点，安装时高危高亮提示 |
| `config:add_proxies` | ⚠️高敏感 | 允许 `onCompile` 新增未知 `proxies` 或 `proxy-providers` | 未声明此权限却偷偷注入代理节点会被编译审计器直接拦截 |

### 5.3 编译期安全审计红线（不可绕过）
无论是否授予权限，Glash 编译层始终执行以下强约束：
1. `onCompile` 执行期**绝对不注入** `ctx.http`、`ctx.storage`、`ctx.mihomo`、`ctx.notify`；
2. 任何插件都**绝对禁止**篡改 `external-controller`、`secret`、`authentication`；
3. 插件与用户自定义脚本执行后，Glash 会自动执行 **受管设置回写**（端口 / `allow-lan` / 受管 DNS / TUN / Sniffer / Smart）与 `mihomo -t` 预检，并保留 10 份配置快照自动回滚，保证插件出错也**不会让路由器断网**。

---

## 六、声明式状态面板 (`getView`) 规范

为了杜绝第三方前端 JS 引发的 XSS 会话劫持风险，Glash 状态面板采用**声明式 JSON 渲染**，原生适配深浅色模式与移动端：

```js
function getView(ctx) {
  return {
    updatedAt: ctx.now(),
    summary: [
      { label: '检测节点', value: '12', hint: 'PROXY 策略组', tone: 'neutral' },
      { label: 'ChatGPT 解锁', value: '9/12', tone: 'ok' },
    ],
    alerts: [
      { tone: 'info', text: '每隔 6 小时自动检测一次' },
    ],
    tables: [
      {
        title: '节点解锁明细',
        columns: ['节点', 'ChatGPT', '延迟'],
        rows: [
          [
            { text: '🇯🇵 日本 01' },
            { text: '支持 (JP)', badge: 'ok' },
            { text: '42 ms', mono: true },
          ],
        ],
      },
    ],
  };
}
```

- `summary[].tone`：`neutral` \| `ok` \| `info` \| `warn` \| `err`
- `alerts[].tone`：`info` \| `ok` \| `warn` \| `err`
- `tables[].rows[][].badge`：`ok`（绿）\| `info`（蓝）\| `warn`（黄）\| `err`（红）\| `muted`（灰）

---

## 七、完整性校验（SHA256）与低内存最佳实践

### Bundle SHA256 算法
Glash 安装与升级插件时会校验 `registry.json` 中的 `sha256` 字段，其计算方式为：

```text
SHA256("plugin.json\n" + rawBytes(plugin.json) + "\nmain.js\n" + rawBytes(main.js))
```

仓库内 [`scripts/build-registry.mjs`](../scripts/build-registry.mjs) 与 GitHub Action 会自动生成并保持与 Glash Go 后端 `ComputeBundleSHA256` 100% 一致。

### 256MB 路由器（OpenWrt / 梅林）编写建议
- 优先使用 MetaCubeX 二进制 `.mrs` 规则集（相比大型 YAML 省 30–50MB 内存）；
- `onCron` / `onAction` 中合理控制单次探测节点数上限（建议默认 ≤ 15 个，最大 ≤ 25 个）；
- 写入 `ctx.storage` 前只保留最新一份聚合报告与必要字段，避免无限追加历史数组触碰 256KB 配额上限；
- 升级插件若新增了 `permissions`，Glash 会自动拦截静默升级并弹出权限确认框，请在 `history` 中清楚写明新增权限的用途。
