# 贡献指南 & 加入 Glash 插件联盟

欢迎为 **Glash** 生态开发插件！我们支持两种发布方式：
1. **提 PR 上架官方精选仓**（本仓库 `gangz1o/glash-plugins`）：所有 Glash 用户开箱可见，带 `官方` 徽章。
2. **自建第三方仓并加入「Glash 插件联盟」**（类似 MoviePilot 多仓库生态）：完全自主维护发版，审核收录到 [`alliance.json`](./alliance.json) 后，用户在面板「仓库管理」中一键勾选订阅，带 `联盟` 徽章。

---

## 方式一：提交 PR 上架官方插件仓

### 1. 环境准备（仅需 Node.js 18+，无需 Docker / Go）
```bash
git clone https://github.com/gangz1o/glash-plugins.git
cd glash-plugins
```

### 2. 一键生成插件骨架
```bash
# 编译覆写类（如分流、去广告、节点加工）
npm run create -- --id my-routing --type compile

# 定时/探测/状态面板类（如解锁检测、健康巡检）
npm run create -- --id my-checker --type runtime

# 自定义通知渠道类（如 PushPlus、ntfy、Discord）
npm run create -- --id notify-demo --type notify
```

### 3. 开发与本地 1 秒试跑（免启动 Docker）
```bash
# 编辑 plugins/<your-id>/plugin.json、main.js、icon.svg、README.md
# 本地沙箱模拟执行（测试 onCompile / onAction / onCron / onNotify / getView）
npm run test:plugin -- my-routing

# 执行规范与语法全量校验（与 GitHub Action 完全一致）
npm run check
```

### 4. 提交 Pull Request
- **请勿手动修改 `registry.json`**（合入 `main` 后 GitHub Action 会自动计算 SHA256 并重新生成）；
- 每个 PR 建议只包含一个插件的新增或升级；
- 升级现有插件时，请务必同步递增 `plugin.json` 的 `version` 并在 `history` 中补充该版本的更新说明。

### 审核标准（红线）
- 严禁混淆/加密压缩代码（`main.js` 必须清晰可读，方便社区公开审阅）；
- 严禁最小权限外过度申请权限（纯配置修改插件必须保持 `permissions: []`）；
- 严禁夹带恶意推广节点、暗改 DNS 劫持流量或窃取用户配置信息；
- `configSchema` 中必填项需给出合理默认值或清晰引导文案，确保小白零代码也能上手。

---

## 方式二：自建第三方仓 & 申请加入「Glash 插件联盟」

如果你想独立维护一整套个人或社区插件库：

1. Fork 本仓库或保留以下最小结构即可成为标准 Glash 插件源：
   ```text
   your-glash-plugins/
   ├── .github/workflows/build-registry.yml
   ├── scripts/build-registry.mjs
   ├── registry.json
   └── plugins/<your-plugin-id>/...
   ```
2. 修改 `scripts/build-registry.mjs` 中的 `repoName` 与 `description`，执行 `node scripts/build-registry.mjs` 生成你的 `registry.json` 并推送到 GitHub。
3. **立即可用**：任何用户在 Glash「插件 → 仓库管理 → 添加第三方插件仓库」粘贴你的仓库 URL 即可安装你的全部插件，**且自动接入官方下载量统计！**
4. **申请联盟推荐**：向本仓库提交 PR，在 [`alliance.json`](./alliance.json) 中新增你的仓库条目（仓库内至少包含 1 个已验证可用的开源插件且代码规范清晰），审核合入后所有 Glash 用户即可在「社区插件联盟推荐源」中一键订阅。
