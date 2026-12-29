<div align="center">
  <h1>🧩 Glash 官方插件商店仓库</h1>
  <p><b>面向 Glash（Mihomo 一体化控制中心）的官方精选插件库、开发者 SDK 规范与社区插件联盟标准模板</b></p>
  <p>
    <a href="./docs/PLUGIN_SPEC.md">📘 插件开发规范</a> ·
    <a href="./docs/openapi.yaml">📡 OpenAPI 3.1 文档</a> ·
    <a href="./CONTRIBUTING.md">🤝 贡献与插件联盟</a> ·
    <a href="./templates/">🚀 快速起步模板</a> ·
    <a href="https://github.com/gangz1o/clash4docker">🏠 Glash 主仓库</a>
  </p>
</div>

---

## 👋 小白用户怎么用？

**无需下载本仓库！** 直接打开你的 Glash 控制台（默认 `:9090`），点击左侧 **「插件」** 即可像 MoviePilot 插件商店一样：
- 按热门下载量 / 分类标签浏览插件、查看图标、作者主页、文档与权限清单；
- **一键安装 → 可视化表单配置（策略组/节点自动下拉联动）→ 试运行校验 → 开启生效**；
- 在「仓库管理」中一键订阅社区 **插件联盟源** 或粘贴任意第三方 GitHub 仓库地址。

---

## 📦 官方精选插件一览（已上架）

| 插件 | ID | 能力类型 | 权限 | 说明 |
| :--- | :--- | :--- | :--- | :--- |
| **AdGuard 去广告与 DNS 净化** | [`adguard-adblock`](./plugins/adguard-adblock) | 编译 | 零网络权限 | 三档 AdGuard DNS (`.mrs`) + 秋风 AWAvenue 去广告、防误杀白名单与 AdGuard Home 联动 |
| **全地区自动分组与主流分流** | [`region-auto-routing`](./plugins/region-auto-routing) | 编译 | 零网络权限 | 按国旗/地区动态建组（跳过空地区零报错），一键生成 AI/流媒体/TG/直连规则 |
| **AI 专属分流与家宽链式落地** | [`ai-chain-proxy`](./plugins/ai-chain-proxy) | 编译 | 零网络权限 | OpenAI / Claude / Gemini / Cursor 专属分流 + 一键 `dialer-proxy` 住宅 IP 链式落地 |
| **节点清洗与高倍率过滤** | [`node-cleaner`](./plugins/node-cleaner) | 编译 | 零网络权限 | 保留原分组，精准清洗信息假节点与高倍率节点、批量开 UDP 并清理悬空引用 |
| **流媒体与 AI 解锁检测** | [`media-unlock-check`](./plugins/media-unlock-check) | 定时 · 操作 · 状态页 | `proxy_http` · `mihomo:read` · `storage` · `notify` | 借用 `__glash_probe__` 隔离通道无感批量探测 ChatGPT/Claude/Netflix/YouTube 解锁矩阵 |
| **节点健康每日巡检日报** | [`sub-expiry-digest`](./plugins/sub-expiry-digest) | 定时 · 操作 · 状态页 | `mihomo:read` · `storage` · `notify` | 定时巡检策略组存活率与平均延迟，生成明细报表并在低存活时告警 |
| **钉钉自定义机器人通知** | [`notify-dingtalk`](./plugins/notify-dingtalk) | 通知渠道 | `http` | 将 Glash 全部系统与插件告警推送到钉钉群，内置 HMAC-SHA256 加签 |

---

## 🛠️ 开发者 3 分钟快速起步

本仓库内置 **零依赖脚手架 + 本地沙箱试跑器 + IDE 类型补全 + JSON Schema 实时校验**（仅需 Node.js 18+）：

```bash
# 1. 克隆仓库
git clone https://github.com/gangz1o/glash-plugins.git && cd glash-plugins

# 2. 一键生成新插件（可选模板：compile | runtime | notify）
npm run create -- --id my-awesome-plugin --type compile

# 3. 免 Docker 本地沙箱 1 秒试跑（自动模拟 ctx、策略组/节点与配置编译）
npm run test:plugin -- my-awesome-plugin

# 4. 提交 PR 前执行规范与语法检查（与 CI 一致）
npm run check
```

### 仓库内开发者资源导航

| 文件 / 目录 | 用途 |
| :--- | :--- |
| [`docs/PLUGIN_SPEC.md`](./docs/PLUGIN_SPEC.md) | **完整中文开发手册**：全字段说明、12 种表单控件、5 类钩子、`ctx.*` 宿主 API、声明式状态页、权限与安全红线 |
| [`docs/openapi.yaml`](./docs/openapi.yaml) | **OpenAPI 3.1 完整接口规范**：覆盖静态仓库协议、Cloudflare Workers 下载量统计 API 与 Glash 控制面全部 `/api/glash/plugins/*` 接口 |
| [`schemas/plugin.schema.json`](./schemas/plugin.schema.json) | `plugin.json` JSON Schema（VS Code / Cursor 自动补全与红线报错） |
| [`schemas/registry.schema.json`](./schemas/registry.schema.json) | 第三方仓 / 联盟仓 `registry.json` 索引 Schema |
| [`schemas/alliance.schema.json`](./schemas/alliance.schema.json) | 插件联盟名录 `alliance.json` Schema |
| [`types/glash-plugin.d.ts`](./types/glash-plugin.d.ts) | 完整 `ctx.*` 与钩子 TypeScript 声明（在 `main.js` 首行加 `/// <reference path="../../types/glash-plugin.d.ts" />` 即可获得 IDE 补全） |
| [`templates/`](./templates/) | 3 套带详细注释的起步框架：`compile-starter` / `runtime-view-starter` / `notify-starter` |
| [`scripts/create-plugin.mjs`](./scripts/create-plugin.mjs) | 脚手架生成器（支持交互式与 CLI 参数） |
| [`scripts/test-plugin.mjs`](./scripts/test-plugin.mjs) | 免 Docker 本地沙箱模拟器（支持试跑所有 5 类钩子与模拟编译审计） |
| [`CONTRIBUTING.md`](./CONTRIBUTING.md) | PR 提交审核指南 & 自建第三方仓库加入「Glash 插件联盟」流程 |

---

<details>
<summary><b>🤖 AI Agent 一键帮你开发 Glash 插件（复制 Prompt 发给 Claude Code / Cursor / Codex / Antigravity）</b></summary>

```markdown
请基于当前仓库 `glash-plugins` 的官方规范帮我开发一个新的 Glash 插件：
- 插件 ID：<如 pt-direct-helper>
- 插件功能：<描述你希望插件实现的功能，例如：一键添加 PT 站直连规则集并自动把下载机 IP 直连>
- 插件类型：<compile 编译覆写类 / runtime 定时+状态面板类 / notify 自定义通知渠道类>

请严格遵守以下步骤：
1. 先阅读 `docs/PLUGIN_SPEC.md`、`schemas/plugin.schema.json` 与 `types/glash-plugin.d.ts`。
2. 运行 `npm run create -- --id <插件ID> --type <类型>` 生成基础骨架。
3. 编写清晰的 `plugin.json`（保留 `$schema` 引用、声明最小权限、为小白设计直观的 `configSchema` 表单）、`main.js`（顶部保留 `/// <reference path="../../types/glash-plugin.d.ts" />`，避免 `async/await`，严格使用同步宿主 API）、64×64 扁平圆角 `icon.svg` 和中文 `README.md`。
4. 运行 `npm run test:plugin -- <插件ID>` 和 `npm run check`，确保全部零错误通过。
```

</details>
