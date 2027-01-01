<div align="center">
  <img src="./web/public/icon-512.png" alt="glash Logo" width="88" height="88" />
  <h1>glash</h1>
  <p><b>AI 时代的下一代全平台一体化 Mihomo 代理控制中心</b></p>
  <p>纯 Go 控制面 · 桌面端（macOS / Win / Linux）+ Android + 路由 / NAS 全平台覆盖 · WebDAV 跨端加密同步 · 回家网关 · MCP AI 运维 · 链式代理 · 插件商店</p>

  <p>
    <a href="https://github.com/gangz1o/clash4docker/stargazers"><img src="https://img.shields.io/github/stars/gangz1o/clash4docker?style=flat-square&color=f59e0b" alt="GitHub Stars" /></a>
    <a href="https://hub.docker.com/r/gangz1o/glash"><img src="https://img.shields.io/docker/pulls/gangz1o/glash?style=flat-square&color=2563eb" alt="Docker Pulls" /></a>
    <a href="https://github.com/gangz1o/clash4docker/releases"><img src="https://img.shields.io/github/v/release/gangz1o/clash4docker?style=flat-square&color=10b981" alt="Latest Release" /></a>
    <a href="https://t.me/chat4glash"><img src="https://img.shields.io/badge/Telegram-%40chat4glash-26A5E4?style=flat-square&logo=telegram&logoColor=white" alt="Telegram Group" /></a>
    <a href="#feature-mcp"><img src="https://img.shields.io/badge/MCP-Streamable%20HTTP-7c3aed?style=flat-square" alt="MCP Ready" /></a>
    <a href="#clients"><img src="https://img.shields.io/badge/Desktop-macOS%20%7C%20Windows%20%7C%20Linux-0f172a?style=flat-square" alt="Desktop Clients" /></a>
    <a href="#clients"><img src="https://img.shields.io/badge/Android-APK-3ddc84?style=flat-square&logo=android&logoColor=white" alt="Android Client" /></a>
    <img src="https://img.shields.io/badge/OpenWrt-22.03%2B-00b5e2?style=flat-square" alt="OpenWrt Plugin" />
    <img src="https://img.shields.io/badge/Merlin-Koolcenter-e63946?style=flat-square" alt="Merlin Plugin" />
  </p>

  <p>
    <a href="#features">🔥 核心亮点</a> ·
    <a href="#choose">🧭 10 秒选包</a> ·
    <a href="#quickstart">🚀 30 秒上手</a> ·
    <a href="#gallery">🖼️ 更多界面</a> ·
    <a href="#reference">⚙️ 进阶与排障</a> ·
    <a href="https://gangz1o.github.io/clash4docker/">📦 OpenWrt 软件源</a> ·
    <a href="https://t.me/chat4glash">💬 TG 交流群</a>
  </p>
</div>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="./docs/assets/screenshots/hero-overview-dark.png" />
    <source media="(prefers-color-scheme: light)" srcset="./docs/assets/screenshots/hero-overview-light.png" />
    <img src="./docs/assets/screenshots/hero-overview-light.png" alt="glash 控制台概览、3D 全球路由雷达与双栈出口纯净度（自动适配浅色与深色模式）" width="100%" />
  </picture>
</p>

<!-- DolOffer 赞助广告开始 -->
<div align="center">
  <table>
    <tr>
      <td align="center" width="140">
        <a href="https://doloffer.com" target="_blank">
          <img src="https://cdn.nodeimage.com/i/MbENUNiyjRdvIRrt0GjLTv6mhi41zPO0.webp" alt="DolOffer Logo" height="56" />
        </a>
      </td>
      <td align="left">
        <b>DolOffer · ChatGPT Plus / Claude Pro 会员充值平台</b> — 多通道稳定续费，售后无忧<br/>
        🎁 专属 <b>9 折</b> 优惠码：<code>ai8888</code> ｜ <a href="https://doloffer.com" target="_blank"><b>官方网站</b></a> ｜ <a href="https://github.com/doloffer-g/guide" target="_blank"><b>使用指南</b></a>
      </td>
    </tr>
  </table>
</div>
<!-- DolOffer 赞助广告结束 -->

---

<a id="features"></a>

## 🔥 为什么选择 glash？

相比传统裸跑 Mihomo、手改 YAML 或强绑定单一系统的路由插件，**glash** 用一套轻量纯 Go 底座打通 **电脑桌面端、Android 手机端、NAS/Docker、OpenWrt 与华硕梅林**，把 **WebDAV 跨端同步、一键回家网关、AI 运维、链式落地、插件生态与零断网工程底座** 一次配齐：

<a id="feature-cross-platform"></a>

### 🖥️ 1. 全平台原生客户端 + WebDAV 跨端加密同步

一套控制台贯通路由器、NAS、电脑与手机，所有客户端安装包均**内置对应平台 Mihomo 内核**，装完即用：

- **macOS / Windows / Linux 原生桌面端**（[`desktop/README.md`](./desktop/README.md)）：基于纯 Go 无 CGO 框架构建；macOS 提供 **Apple 正式签名与公证 `.dmg`**（支持 Apple Silicon & Intel）、原生菜单栏实时网速与 Metal 磨砂浮窗；Windows 提供 NSIS 安装包与绿色便携 `.zip`、Mica 毛玻璃托盘浮窗与系统代理自动接管；Linux 提供 `.AppImage` / `.deb` / `.rpm` / `.tar.gz` 与 GTK4 原生窗口。
- **Android 原生客户端**（[`android/README.md`](./android/README.md)）：内嵌 Go 控制面（`libglashd.so`）+ gVisor IPv4/IPv6 TUN 协议栈 + Mihomo 内核，支持系统下拉快捷磁贴、前台实时速率通知与分应用代理白/黑名单，**切换订阅、改规则或重启内核时 Android 系统 VPN 始终在线不断连**。
- **WebDAV 跨平台云同步与 E2EE 加密备份**：在 **「设置 → 云端同步」** 一次配置即可在路由器、NAS、电脑和手机间自动同步订阅、规则、链式代理、策略图标与插件，默认隔离各端端口 / TUN / 回家网关；支持端到端加密（E2EE）、冲突检测、历史快照灾备回滚以及**首次引导向导直接从云端一键恢复**。

---

<a id="feature-home-gateway"></a>

### 🏠 2. 内置回家网关 · 随时无感连回家里内网与 NAS

不用再折腾一堆单独的 FRPS / WireGuard / 节点面板！在 **「设置 → 回家网关」** 一站打通多种回家方案：

- **A · 多协议回家入站**：可视化创建 **Snell / Shadowsocks / VLESS-Reality / Hysteria2** 回家入口，支持「仅回内网 / 回家直连 / 走全规则 / 指定策略组」四种路由策略，一键生成二维码或导出 Surge / Shadowrocket / Clash 配置。
- **B1 · Tailscale / Headscale 零公网穿透**：使用内置 [`docker-compose.home.yml`](./docker-compose.home.yml) 自动识别 Tailscale 状态、展示登录授权链接，并一键开启 **Mihomo 防冲突共存**。
- **B2 · 轻量反向中继 (`glash-relay`)**：无公网 IP 时由家里 `glashd` 通过 TLS 1.3 主动反向连向你的轻量公网 VPS（支持 TCP 与 Hysteria2/SS UDP 透传），外网 iOS 手机仅开 Surge / Shadowrocket 单 App 即可无感回家，**不抢 iOS VPN 槽位**。

---

<a id="feature-mcp"></a>

### 🤖 3. 原生内置 MCP 服务 · 一句话让 AI 帮你管代理

开启 **「设置 → AI / MCP」** 后自动识别局域网 IP 并生成独立 `glash_mcp_*` 令牌，一键复制 Prompt 即可接入 **Claude Code / Cursor / Antigravity / WorkBuddy / OpenClaw / Cherry Studio**（原生 Streamable HTTP，自动兼容 `mcp-remote`）。

- **安全到敢让 AI 改生产路由**：默认关闭、独立 Token、三档权限（只读诊断 / 标准运维 / 完全控制）、订阅链接脱敏；所有写操作均经 `mihomo -t` 预检 + 快照自动回滚 + 审计日志，还能安全桥接已安装插件能力。
- **一句话直接干活**：*「把 m-team.cc、hdsky.me 设成直连」* · *「拉取 OpenAI 与去广告规则集」* · *「排查 claude.ai 为何 403」*（[查看一键接入 Prompt](#mcp-guide)）。

<p align="center">
  <img src="./docs/assets/screenshots/feature-mcp.png" alt="glash 内置 MCP 服务与一键复制 AI 接入 Prompt" width="100%" />
</p>

---

### ⛓️ 4. 可视化链式代理 · 机场中转 + 住宅家宽一键落地

告别手写易错的 `dialer-proxy` YAML！在 **「代理节点 → 链式代理」** 中可视化编排多跳路径，专治 ChatGPT / Claude / Gemini / TikTok 降智与人机验证。

- **三跳自由组合**：入口可直接绑定现有机场节点或策略组，支持可选中继，出口支持住宅 SOCKS5 / HTTP 代理、分享链接或自建节点。
- **所见即所得**：自动注入目标策略组，面板实时展示每条链路的连通状态、端到端延迟与路由拓扑。

<p align="center">
  <img src="./docs/assets/screenshots/feature-chains.png" alt="glash 可视化多跳链式代理编排" width="100%" />
</p>

---

### 🧩 5. 插件商店 & 社区插件联盟

内置官方与社区 <a href="https://github.com/gangz1o/glash-plugins"><b>glash-plugins</b></a> 插件生态，支持一键安装、在线升级、可视化表单配置与 Goja 沙箱隔离运行。

- **开箱即用精品插件**：**AdGuard 去广告与 DNS 0ms 拦截**（`rcode://success` + 白名单双层穿透）、**AI 专属分流与家宽链式落地**、**流媒体与 AI 解锁检测**、**全地区自动分组**、**节点清洗过滤**、**每日巡检日报**、**钉钉告警**等。
- **原生兼容扩展脚本**：同时支持 Clash Verge Rev `main(config, profileName)` JS 扩展脚本与增量 YAML 覆写（`+<key>` / `<key>+`）。

<p align="center">
  <img src="./docs/assets/screenshots/feature-plugins.png" alt="glash 官方与社区插件商店" width="100%" />
</p>

---

### 📚 6. 一键添加远程规则集（3,000+ 开源规则库）& 穿透排障

不用再到处找 Raw 链接手粘 `rule-providers`！在 **「规则与覆写 → 规则库」** 直接检索并一键引入。

- **四大源全量索引**：内置 **精选推荐 / MetaCubeX (`.mrs`) / blackmatrix7 / Loyalsoldier**，搜索 `openai / claude / gemini / telegram / steam / ads` 一键绑定目标策略组并自动按天更新。
- **穿透排障实验室**：支持穿透 `RULE-SET` 的实时规则命中模拟、DNS / Fake-IP 查询实验室，定位分流问题一步到位。

<p align="center">
  <img src="./docs/assets/screenshots/feature-rules-library.png" alt="glash 3000+ 开源远程规则库一键引入" width="100%" />
</p>

---

### 🛡️ 7. 独家「延迟 + IP 风控」智能选路 & 全平台零断网底座

- **多源纯净度风控 + 隔离无感选路**：不止看延迟，更通过隔离探测通道与多源纯净度级联（`ippure.com` → `proxycheck.io` → `ipquery.io` → `ip-api.com` + `ping0.cc`）精准识别住宅 ISP 与机房/高风控 IP，支持同 IP 去重、滞回防抖与高风控自动熔断；策略组卡片实时展示选中链路延时并支持自定义编辑 `GLOBAL` 全局策略组。
- **全平台一套代码**：覆盖 **macOS / Windows / Linux 桌面端、Android、Docker / NAS、原生 Linux、OpenWrt（`.ipk/.apk` 官方签名源）与华硕梅林（免 U 盘内存盘模式）**；支持 **Official + Smart (LightGBM)** 双内核、**多机场本地融合**、**`mihomo -t` 预检 + 10 份快照回滚**、**免 `docker.sock` 面板内热更新**、低内存自适配与 5 通道告警。

<p align="center">
  <img src="./docs/assets/screenshots/feature-autoswitch.png" alt="glash 延迟与 IP 风控智能选路评分榜" width="100%" />
</p>

<details>
<summary><b>📊 与主流方案核心能力对比（OpenClash / ShellCrash / 裸跑 Mihomo）</b></summary>

| 能力维度 | 裸跑 Mihomo | OpenClash | ShellCrash | **glash** |
| :--- | :---: | :---: | :---: | :---: |
| 桌面端（macOS / Win / Linux）+ Android 客户端 | ❌ | ❌ | ❌ | ✅ **内置内核开箱即用 + Apple 公证 + Android 无断连 VPN** |
| WebDAV 跨平台云同步 & 端到端加密备份 | ❌ | ❌ | ❌ | ✅ **多端三向同步 + 冲突检测 + 端口/TUN 自动隔离** |
| 一键回家网关（入站 + Tailscale 共存 + 反向中继） | ❌ | ❌ | ❌ | ✅ **Snell/SS/VLESS/Hy2 + Tailscale + `glash-relay` 穿透** |
| 原生内置 MCP AI 运维（一句话管代理） | ❌ | ❌ | ❌ | ✅ **Streamable HTTP + 三档权限 + 预检回滚** |
| 可视化多跳链式代理（中转 → 家宽落地） | ❌ | ❌ | ❌ | ✅ **三跳编排 + 实时拓扑与测速** |
| 插件商店 & Clash Verge JS 扩展脚本 | ❌ | ❌ | ❌ | ✅ **Goja 沙箱插件市场 + `main()` 兼容** |
| 3,000+ 开源远程规则库一键引入 | ❌ | ⚠️ 需手填 URL | ⚠️ 有限 | ✅ **4 大源全量检索 + 一键绑定 + 穿透排障** |
| 延迟 + 多源 IP 风控纯净度智能选路 | ❌ | ❌ | ❌ | ✅ **多源纯净度级联 + 滞回防抖 + 高风险熔断** |
| 改错预检 + 自动回滚不断网 | ❌ | ⚠️ 部分校验 | ⚠️ CLI 校验 | ✅ **`mihomo -t` + 10 份快照 + 崩溃自愈** |

</details>

---

<a id="choose"></a>

## 🧭 10 秒选对安装方式

| 你的设备 / 系统 | 推荐方案 | 硬件建议 | 一句话指引 |
| :--- | :--- | :--- | :--- |
| 🍎 **macOS 电脑**<br/><sub>Apple Silicon (M 系列) · Intel Mac</sub> | **[官方公证 `.dmg`](#clients)** | macOS 13.0+ | 双击拖入应用即可，内置 Mihomo 内核 + 菜单栏实时网速与磨砂浮窗 |
| 🪟 **Windows 电脑**<br/><sub>Windows 11 / 10 (64 位)</sub> | **[NSIS 安装包 / 便携 `.zip`](#clients)** | x86_64 | 一键安装或绿色解压即用，内置内核 + Fluent 托盘浮窗自动接管系统代理 |
| 💻 **Linux 桌面**<br/><sub>Ubuntu · Debian · Fedora · Arch</sub> | **[`.AppImage` / `.deb` / `.rpm`](#clients)** | x86_64 (GTK4) | 原生窗口 + GNOME/KDE 系统代理接管，内置内核开箱即用 |
| 📱 **Android 手机 / 平板**<br/><sub>Android 7.0+ (`arm64-v8a`)</sub> | **[官方 `.apk`](#clients)** | Android 7.0+ (API 24+) | 内置 Go 控制面 + gVisor TUN + Mihomo，切配置不断连，支持分应用代理 |
| 🐳 **NAS / 服务器 / VPS**<br/><sub>群晖 · 飞牛OS · 威联通 · Unraid · PVE</sub> | **[Docker Compose](#docker)** | 内存 ≥ 256MB（推荐 512MB+）<br/>存储 ≥ 150MB | **服务端首选**，自动匹配 `amd64/arm64/armv7`；回家网关配套 `docker-compose.home.yml` |
| 📡 **OpenWrt / iStoreOS**<br/><sub>22.03 / 23.05 / 24.10 / 25.12+ (`fw4`)</sub> | **[官方签名软件源](#openwrt)** | 内存 ≥ 256MB（推荐 512MB+）<br/>存储 ≥ 100MB | 一键加源自动识别 `opkg/apk` 与芯片架构，LuCI 直接装与升级 |
| 🛡️ **华硕梅林 / 官改**<br/><sub>Koolcenter 软件中心</sub> | **[离线安装包 `.tar.gz`](#merlin)** | 内存 ≥ 512MB（推荐 1GB+）<br/>JFFS ≥ 15MB（**免插 U 盘**） | 下载对应平台 **1 个 `.tar.gz`** 上传即可，自动启用无 U 盘内存盘模式；不支持老款 AC68U/AC88U |
| 🐧 **纯 Linux 裸机 / 单板机**<br/><sub>Debian · Ubuntu · Alpine · 树莓派 · N1</sub> | **[Systemd 一键脚本](#linux)** | 内存 ≥ 256MB（推荐 512MB+）<br/>存储 ≥ 150MB | 无 Docker 环境直装静态二进制与 `glashd.service` |

> [!TIP]
> **不会查 CPU 架构、不想敲命令、怕把路由器搞断网？**
> 展开下方 **「🤖 AI Agent 一键全自动安装」**，把 Prompt 直接发给 Claude Code / Cursor / Codex / Antigravity / OpenClaw，它会自动体检设备、选包并零断网验收。

<details>
<summary><b>🤖 AI Agent 一键全自动安装 Prompt（复制发给你的 AI 助手）</b></summary>

```markdown
请帮我部署开源代理控制中心 glash（仓库：https://github.com/gangz1o/clash4docker）。
目标设备：<填写「本机」或「SSH 地址，例如 root@192.168.1.1，端口 22」>
期望用途：<填写「仅代理端口」或「全屋透明代理网关（旁路由/主路由）」；不确定可先仅安装面板>

请严格按以下步骤执行：
1. 环境体检（只读，先汇报再操作）：
   - 检测设备类型与系统：OpenWrt（/etc/openwrt_release）、华硕梅林 Koolcenter（/koolshare/.valid）、Docker/NAS（docker --version）或原生 Linux（systemctl）。
   - 检查 CPU 架构（uname -m；OpenWrt 25.12+ 读 /etc/apk/arch，24.10 及以前跑 opkg print-architecture）、可用内存（free -m）、可用存储/JFFS/USB 挂载点（df -h）、端口占用（9090/7890/7891/7892）以及是否已运行冲突代理插件（OpenClash / PassWall / Nikki / HomeProxy / FancySS / MerlinClash）。
   - 若内存/空间不足、架构不支持（如梅林老款 arm384/386）或存在冲突插件/端口占用，先暂停并向我说明处理方案，不要擅自删除已有服务。

2. 按设备类型执行官方推荐安装（国内下载慢或失败时自动回退 https://ghfast.top 镜像或 ghcr.io）：
   - OpenWrt 22.03+（fw4）：优先添加官方签名源 `curl -fsSL https://gangz1o.github.io/clash4docker/feed.sh | sh`（无 curl 用 `uclient-fetch -qO-`），然后安装 `opkg install luci-app-glash`（22.03–24.10）或 `apk add luci-app-glash`（25.12+）；若 GitHub Pages 不可达，改用 `GITHUB_MIRROR=https://ghfast.top` 执行 `packaging/openwrt/install-openwrt.sh`。
   - 华硕梅林 Koolcenter：根据 `/koolshare/.valid` 与 `uname -m` 匹配最新 Release 的 `glash_merlin_<平台>.tar.gz`（hnd_arm64 / hnd_armv7 / mtk_arm64 / ipq64_arm64 / qca_armv7），检查是否开启 JFFS custom scripts 及是否建议将内核放到 USB U 盘，帮我下载好离线包并指导（或经我确认后）完成安装。
   - Docker / NAS（群晖 / 飞牛OS / 威联通 / Unraid / PVE）：生成规范的 `docker-compose.yml`（透明旁路由用 `docker-compose.gateway.yml` 并检查 `net.ipv4.ip_forward=1` 与 `/dev/net/tun`），如 9090 被占用自动改 `GLASH_LISTEN` 避让，拉取 `gangz1o/glash:latest`（或 `ghcr.io/gangz1o/glash:latest`）并启动。
   - 原生 Linux 裸机（无 Docker）：克隆仓库并执行 `sudo bash scripts/install-linux.sh --variant official`（按需加 `--mirror https://ghfast.top`）。

3. 零断网安全护栏（必须遵守）：
   - 安装阶段保持路由器透明代理与 DNS 接管为关闭状态（proxy_mode=off、dns_mode=none），严禁在我导入订阅并确认 Mihomo 正常运行前劫持防火墙或修改 dnsmasq，禁止破坏现有网络与 `/etc/config/dhcp`。

4. 安装验收与新手交付：
   - 验证控制面健康接口 `/healthz` 返回正常（OpenWrt 同时检查 `ubus call luci.glash status`，Docker 检查 `docker ps`，Linux 检查 `systemctl is-active glashd`）。
   - 用通俗中文给我汇总：可直接点击访问的 Web 面板地址（以及 OpenWrt LuCI / 梅林软件中心入口）、如何在 30 秒向导里导入订阅，以及等我确认节点连通后如何一步开启全屋 TUN / TProxy 透明代理。
```

> 切勿把路由器/NAS 密码贴到公开页面，仅在本地私有 Agent 对话中使用，推荐 SSH 密钥登录。

</details>

<details>
<summary><b>📦 最新版直链下载 & 具体机型挑包速查表（v3.9.2 全平台直链）</b></summary>

#### 1. 桌面端与 Android 客户端一键下载（v3.9.2 · 全部内置 Mihomo 内核）

> 也可随时前往 [GitHub Releases](https://github.com/gangz1o/clash4docker/releases/latest) 查看全部文件与 `client-checksums.txt` 校验和。

| 平台 / 架构 | 安装包格式 | 说明 | 直链下载 |
| :--- | :--- | :--- | :--- |
| **macOS Apple Silicon** (`arm64`) | `.dmg` | M1/M2/M3/M4 专用，Apple 正式签名与公证 | [⬇️ GitHub](https://github.com/gangz1o/clash4docker/releases/download/v3.9.2/glash-3.9.2-arm64.dmg) · [⚡ 国内加速](https://ghfast.top/https://github.com/gangz1o/clash4docker/releases/download/v3.9.2/glash-3.9.2-arm64.dmg) |
| **macOS Intel** (`amd64`) | `.dmg` | Intel 芯片 Mac，Apple 正式签名与公证 | [⬇️ GitHub](https://github.com/gangz1o/clash4docker/releases/download/v3.9.2/glash-3.9.2-amd64.dmg) · [⚡ 国内加速](https://ghfast.top/https://github.com/gangz1o/clash4docker/releases/download/v3.9.2/glash-3.9.2-amd64.dmg) |
| **Windows 64 位** (`amd64`) | NSIS 安装包 `.exe` | 推荐，支持安装向导与开始菜单快捷方式 | [⬇️ GitHub](https://github.com/gangz1o/clash4docker/releases/download/v3.9.2/glash-setup-3.9.2-amd64.exe) · [⚡ 国内加速](https://ghfast.top/https://github.com/gangz1o/clash4docker/releases/download/v3.9.2/glash-setup-3.9.2-amd64.exe) |
| **Windows 64 位** (`amd64`) | 绿色便携 `.zip` | 免安装解压即运行 | [⬇️ GitHub](https://github.com/gangz1o/clash4docker/releases/download/v3.9.2/glash-3.9.2-windows-amd64-portable.zip) · [⚡ 国内加速](https://ghfast.top/https://github.com/gangz1o/clash4docker/releases/download/v3.9.2/glash-3.9.2-windows-amd64-portable.zip) |
| **Linux 桌面** (`x86_64`) | `.AppImage` | 通用发行版免安装运行 | [⬇️ GitHub](https://github.com/gangz1o/clash4docker/releases/download/v3.9.2/glash-3.9.2-linux-x86_64.AppImage) · [⚡ 国内加速](https://ghfast.top/https://github.com/gangz1o/clash4docker/releases/download/v3.9.2/glash-3.9.2-linux-x86_64.AppImage) |
| **Linux 桌面** (`amd64`) | `.deb` / `.rpm` | Debian / Ubuntu (`deb`) · Fedora / RHEL (`rpm`) | [⬇️ .deb](https://github.com/gangz1o/clash4docker/releases/download/v3.9.2/glash_3.9.2_amd64.deb) · [⬇️ .rpm](https://github.com/gangz1o/clash4docker/releases/download/v3.9.2/glash-3.9.2-1.x86_64.rpm) |
| **Android 手机 / 平板** (`arm64-v8a`) | `.apk` | 主流 64 位 Android 设备（Android 7.0+） | [⬇️ GitHub](https://github.com/gangz1o/clash4docker/releases/download/v3.9.2/Glash-3.9.2-android-arm64-v8a-release.apk) · [⚡ 国内加速](https://ghfast.top/https://github.com/gangz1o/clash4docker/releases/download/v3.9.2/Glash-3.9.2-android-arm64-v8a-release.apk) |

#### 2. 华硕梅林（Koolcenter）一键下载（始终指向最新 Release）

| 平台 / 架构 | 典型华硕机型 | 推荐透明代理模式 | 最新版直链下载 |
| :--- | :--- | :--- | :--- |
| **`hnd` 64位** (`arm64`) | **RT-BE88U** · RT-BE86U · GT-BE96 · RT-AX88U Pro · GT-AX6000 · RT-AX86U(Pro) · RT-AX88U · RT-AC86U · GT-AX11000 | **TUN**（3006 首选）或 **REDIRECT+TProxy** | [⬇️ GitHub](https://github.com/gangz1o/clash4docker/releases/latest/download/glash_merlin_hnd_arm64.tar.gz) · [⚡ 国内加速](https://ghfast.top/https://github.com/gangz1o/clash4docker/releases/latest/download/glash_merlin_hnd_arm64.tar.gz) |
| **`hnd` 32位** (`armv7`) | RT-AX56U · RT-AX58U · TUF-AX3000 | **REDIRECT+TProxy**（开低内存） | [⬇️ GitHub](https://github.com/gangz1o/clash4docker/releases/latest/download/glash_merlin_hnd_armv7.tar.gz) · [⚡ 国内加速](https://ghfast.top/https://github.com/gangz1o/clash4docker/releases/latest/download/glash_merlin_hnd_armv7.tar.gz) |
| **`mtk` 64位** (`arm64`) | 天选 TX-AX6000 · TUF-AX4200Q | **TUN** 或 **REDIRECT+TProxy** | [⬇️ GitHub](https://github.com/gangz1o/clash4docker/releases/latest/download/glash_merlin_mtk_arm64.tar.gz) · [⚡ 国内加速](https://ghfast.top/https://github.com/gangz1o/clash4docker/releases/latest/download/glash_merlin_mtk_arm64.tar.gz) |
| **`ipq64`** (`arm64`) | 64 位高通 IPQ 平台 | **TUN** 或 **REDIRECT+TProxy** | [⬇️ GitHub](https://github.com/gangz1o/clash4docker/releases/latest/download/glash_merlin_ipq64_arm64.tar.gz) · [⚡ 国内加速](https://ghfast.top/https://github.com/gangz1o/clash4docker/releases/latest/download/glash_merlin_ipq64_arm64.tar.gz) |
| **`qca` 32位** (`armv7`) | RT-AX89X 等 32 位高通平台 | **REDIRECT+TProxy** | [⬇️ GitHub](https://github.com/gangz1o/clash4docker/releases/latest/download/glash_merlin_qca_armv7.tar.gz) · [⚡ 国内加速](https://ghfast.top/https://github.com/gangz1o/clash4docker/releases/latest/download/glash_merlin_qca_armv7.tar.gz) |

> SSH 执行 `uname -m`：`aarch64` 选 `arm64`，`armv7l` 选 `armv7`。老款 `arm384`/`arm386`（AC68U / AC88U，Linux 2.6 内核）不支持。

#### 3. OpenWrt 22.03+ 手动安装包直链（始终联动最新 Release）

> 优先推荐使用下方 **[官方签名软件源](#openwrt)** 自动安装；若需手动下载（含 iStoreOS），请**成对下载**「对应架构核心包」+「LuCI 界面包」：
> - **LuCI 界面包（必装）**：[⬇️ `luci-app-glash_all.ipk` (22.03–24.10)](https://gangz1o.github.io/clash4docker/latest/luci-app-glash_all.ipk) ｜ [⬇️ `luci-app-glash-noarch.apk` (25.12+)](https://gangz1o.github.io/clash4docker/latest/luci-app-glash-noarch.apk)

| 架构后缀 | 典型软路由 / 硬路由 | `.ipk` (22.03–24.10) | `.apk` (25.12+) |
| :--- | :--- | :---: | :---: |
| `x86_64` | Intel N100 / J4125 / N5105 · PVE / ESXi 软路由 | [⬇️ 下载 .ipk](https://gangz1o.github.io/clash4docker/latest/glash_x86_64.ipk) | [⬇️ 下载 .apk](https://gangz1o.github.io/clash4docker/latest/glash-x86_64.apk) |
| `aarch64_cortex-a53` | 红米 AX6000 · 小米 AX3000T / WR30U · GL.iNet MT6000 · NanoPi R2S/R4S · 斐讯 N1 · 360 T7 | [⬇️ 下载 .ipk](https://gangz1o.github.io/clash4docker/latest/glash_aarch64_cortex-a53.ipk) | [⬇️ 下载 .apk](https://gangz1o.github.io/clash4docker/latest/glash-aarch64_cortex-a53.apk) |
| `aarch64_cortex-a72` | 树莓派 4B / CM4 · 部分 RK3399 | [⬇️ 下载 .ipk](https://gangz1o.github.io/clash4docker/latest/glash_aarch64_cortex-a72.ipk) | [⬇️ 下载 .apk](https://gangz1o.github.io/clash4docker/latest/glash-aarch64_cortex-a72.apk) |
| `aarch64_cortex-a76` | 树莓派 5 · NanoPi R6S / R6C · Orange Pi 5（RK3588） | [⬇️ 下载 .ipk](https://gangz1o.github.io/clash4docker/latest/glash_aarch64_cortex-a76.ipk) | [⬇️ 下载 .apk](https://gangz1o.github.io/clash4docker/latest/glash-aarch64_cortex-a76.apk) |
| `aarch64_generic` | 通用 ARM64 OpenWrt / ImmortalWrt 固件、ARM64 虚拟机 | [⬇️ 下载 .ipk](https://gangz1o.github.io/clash4docker/latest/glash_aarch64_generic.ipk) | [⬇️ 下载 .apk](https://gangz1o.github.io/clash4docker/latest/glash-aarch64_generic.apk) |
| `arm_cortex-a7_neon-vfpv4` | 32 位 ARMv7 路由器（老款 IPQ40xx、树莓派 2/3 32 位等） | [⬇️ 下载 .ipk](https://gangz1o.github.io/clash4docker/latest/glash_arm_cortex-a7_neon-vfpv4.ipk) | [⬇️ 下载 .apk](https://gangz1o.github.io/clash4docker/latest/glash-arm_cortex-a7_neon-vfpv4.apk) |

> SSH 执行 `opkg print-architecture`（22.03–24.10）或 `apk --print-arch`（25.12+）可一行确认架构。Release 中的 `glashd-linux-*.gz` 仅供 Docker / Linux 面板在线热更新使用，路由器用户请忽略。

#### 4. 硬件分档配置建议

| 档次 | 典型设备 | 推荐参数 |
| :--- | :--- | :--- |
| **入门（256MB）** | 小米 AX3000T / WR30U 等 OpenWrt | 开启 **低内存模式** + 官方内核 + 轻量 `.mrs` 规则集，避免下完整 `geosite.dat` |
| **甜点（512MB–1GB）** | 红米 AX6000 · R4S · AX86U / AX88U Pro / GT-AX6000 / TX-AX6000 | 全功能流畅运行；梅林若 JFFS 剩余 < 40MB 建议数据目录一键切到 USB U 盘 |
| **旗舰 / NAS（≥ 2GB）** | **RT-BE88U** · N100 软路由 · 群晖/飞牛 NAS · 树莓派 4/5 | 关闭低内存模式，Official / Smart（LightGBM）双内核、3D 雷达与全量规则搜索满血畅跑 |

</details>

---

<a id="quickstart"></a>

## 🚀 30 秒极速上手

<a id="clients"></a>

### 💻 桌面端（macOS / Windows / Linux）与 Android 客户端

1. 前往 **[GitHub Releases](https://github.com/gangz1o/clash4docker/releases/latest)**（或展开上方 **「最新版直链下载速查表」**）下载对应平台的 `.dmg` / `.exe` / `.AppImage` / `.deb` / `.apk`。
2. 首次启动即可按 30 秒引导粘贴订阅，或者直接填入你的 **WebDAV 地址与加密口令**，一键同步路由器/NAS 上已有的全部订阅、规则、链式代理与插件！
3. 桌面端快捷键：`⌘,` / `Ctrl+,` 打开原生桌面偏好设置（开机自启、系统代理绕过、菜单栏网速）、`⌘⇧P` / `Ctrl+Shift+P` 一键开关系统代理、`⌘⇧G` / `Ctrl+Shift+G` 唤出主窗；Android 端支持通知栏下拉快捷磁贴与分应用白/黑名单代理。

> 桌面端与 Android 客户端详细特性及本地打包教程见 [`desktop/README.md`](./desktop/README.md) 与 [`android/README.md`](./android/README.md)。

<a id="docker"></a>

### 🐳 Docker Compose（NAS / Linux 首选）

```yaml
services:
  glash:
    image: gangz1o/glash:latest # 国内可用 ghcr.io/gangz1o/glash:latest ｜ Smart 内核改用 :smart
    container_name: glash
    restart: unless-stopped
    stop_grace_period: 15s
    ports:
      - '7890:7890' # HTTP
      - '7891:7891' # SOCKS5
      - '7892:7892' # Mixed (HTTP + SOCKS5)
      - '9090:9090' # glash Web 控制台 & Mihomo API
    volumes:
      - ./config:/root/.config/mihomo
    environment:
      - TZ=Asia/Shanghai
```

```bash
docker compose up -d
```

打开浏览器访问 **`http://<宿主机或 NAS IP>:9090`**，按向导粘贴订阅或分享链接即可起飞！

<details>
<summary><b>⚡ 透明旁路由网关（TUN）、Docker Run、只读单文件（:ro）与各家 NAS 抄作业</b></summary>

#### 1. NAS / Linux 透明旁路由网关（TUN）& 一键回家网关

- **透明旁路由网关**：使用内置模板 [`docker-compose.gateway.yml`](./docker-compose.gateway.yml)：

```bash
sudo sysctl -w net.ipv4.ip_forward=1
sudo sysctl -w net.ipv6.conf.all.forwarding=1
docker compose -f docker-compose.gateway.yml up -d
```

- **一键回家网关（含 Tailscale 零公网穿透与防冲突共存）**：使用内置模板 [`docker-compose.home.yml`](./docker-compose.home.yml)：

```bash
docker compose -f docker-compose.home.yml up -d
```

随后在控制台「设置 → TUN 旁路由」一键开启 TUN，或在「设置 → 回家网关」配置多协议入站、Tailscale 共存或 `glash-relay` 反向中继。

#### 2. Docker Run & 只读单文件模式（`:ro`）

```bash
# Docker Run
docker run -d --name glash --restart unless-stopped --stop-timeout 15 \
  -p 7890:7890 -p 7891:7891 -p 7892:7892 -p 9090:9090 \
  -v /path/to/config:/root/.config/mihomo -e TZ=Asia/Shanghai gangz1o/glash:latest

# 只读单文件模式（完全本地维护 config.yaml，不落盘）
# 将 volumes 改为：- ./config.yaml:/root/.config/mihomo/config.yaml:ro
```

#### 3. 飞牛OS / 群晖 / 威联通 / Unraid / PVE LXC 要点

- **飞牛OS（fnOS）**：Docker Compose 新建项目直接粘贴上面 YAML；旁路由在 SSH 执行 `sudo sysctl -w net.ipv4.ip_forward=1`。
- **群晖 DSM**：默认不强绑 `/dev/net/tun` 零报错首启；需 TUN 旁路由时在计划任务开机执行：
  ```bash
  insmod /lib/modules/tun.ko && mkdir -p /dev/net && mknod /dev/net/tun c 10 200
  ```
  老内核若报 `auto-redirect` 错，在控制台关闭 `auto-redirect` 即可。
- **Unraid / 威联通**：旁路由切 `Host` 网络；如 9090 冲突，加 `GLASH_LISTEN=:19090`。
- **PVE 无特权 LXC**：在 `/etc/pve/lxc/<CTID>.conf` 追加 `lxc.cgroup2.devices.allow: c 10:200 rwm` 与 `lxc.mount.entry: /dev/net/tun dev/net/tun none bind,create=file`。

</details>

<a id="openwrt"></a>

### 📡 OpenWrt 22.03+ 插件（官方签名软件源）

```sh
# 1. 添加官方签名软件源（自动识别 opkg/apk 与架构）
curl -fsSL https://gangz1o.github.io/clash4docker/feed.sh | sh

# 2. 安装插件（安装后打开 LuCI「服务 → Glash」）
opkg install luci-app-glash   # OpenWrt 22.03 / 23.05 / 24.10
apk add luci-app-glash        # OpenWrt 25.12+（完整签名，免 --allow-untrusted）
```

> [!IMPORTANT]
> **零断网保护**：首次安装默认 `proxy.mode=off`、`dns_mode=none`，请先在 `:9090` 导入订阅确认 Mihomo 运行正常，再切回 LuCI 一键开启 **TUN / TProxy** 与 **`dnsmasq` 上游转发**。
> 国内 GitHub 加速脚本、手动 `.ipk/.apk` 安装与源码编入固件见 [`packaging/openwrt/README.md`](./packaging/openwrt/README.md) · [官方软件源页](https://gangz1o.github.io/clash4docker/)。

<a id="merlin"></a>

### 🛡️ 华硕梅林 Koolcenter 软件中心插件

1. 在华硕后台 **系统管理 → 系统设置** 开启 **Enable JFFS custom scripts and configs**；
2. 直接点击下载对应平台最新离线包（主流 64 位博通如 **RT-BE88U / AX88U Pro / GT-AX6000 / AX86U**：[⬇️ GitHub 直链](https://github.com/gangz1o/clash4docker/releases/latest/download/glash_merlin_hnd_arm64.tar.gz) ｜ [⚡ 国内加速](https://ghfast.top/https://github.com/gangz1o/clash4docker/releases/latest/download/glash_merlin_hnd_arm64.tar.gz)，其他平台见上方速查表），进入 **软件中心 → 离线安装** 上传安装；
3. 打开 **Glash** 插件页：**无需插 U 盘**（JFFS 剩余 < 45MB 时自动启用「内存盘内核模式」，配置永久存 JFFS、内核与 GeoData 放 `/tmp` 内存盘且重启自动后台恢复；插 U 盘也可一键切换持久化）→ 打开 `:9090` 导入订阅 → 开启 **TUN（BE88U 推荐）** 或 **TCP REDIRECT + UDP TProxy** 与 **`dnsmasq.postconf`（断电自动恢复）**；后续可直接在插件页点 **「检查 / 更新插件」** 一键在线升级。

> 完整机型清单、防断网机制与本地打包见 [`packaging/merlin/README.md`](./packaging/merlin/README.md)。

<a id="linux"></a>

<details>
<summary><b>🐧 原生 Linux 裸机一键部署（Systemd，无需 Docker）</b></summary>

```bash
git clone https://github.com/gangz1o/clash4docker.git && cd clash4docker
sudo bash scripts/install-linux.sh --variant official   # Smart 内核改为 --variant smart；国内可加 --mirror https://ghfast.top
# 卸载（保留 /etc/glash 配置）：sudo bash scripts/install-linux.sh --uninstall
```

自动部署 `/usr/local/bin/glashd`、`/usr/local/bin/mihomo`、GeoData 与 [`glashd.service`](./packaging/systemd/glashd.service)。

</details>

---

<a id="gallery"></a>

## 🖼️ 更多界面全景

<table>
  <tr>
    <td width="50%" align="center">
      <img src="./docs/assets/screenshots/gallery-radar-2d.png" alt="2D 世界地图路由雷达与活跃地理链路" /><br/>
      <sub><b>🗺️ 2D 全球路由雷达与跨国活跃流量链路追踪</b></sub>
    </td>
    <td width="50%" align="center">
      <img src="./docs/assets/screenshots/gallery-proxies-groups.png" alt="双列代理策略组与国旗徽章" /><br/>
      <sub><b>🧩 默认双列策略组（支持单/双列切换）、Smart 组与在线编辑</b></sub>
    </td>
  </tr>
  <tr>
    <td width="50%" align="center">
      <img src="./docs/assets/screenshots/gallery-devices.png" alt="局域网设备与历史流量统计" /><br/>
      <sub><b>📊 局域网设备持久化流量统计、别名备注与单设备一键分流</b></sub>
    </td>
    <td width="50%" align="center">
      <img src="./docs/assets/screenshots/gallery-maintenance.png" alt="双栏设置页与免 docker.sock 面板内热更新" /><br/>
      <sub><b>🔄 双栏设置页 · 免 docker.sock 面板热更新、Smart 内核与定时任务</b></sub>
    </td>
  </tr>
</table>

---

<a id="reference"></a>

## ⚙️ 进阶配置与常见问题

<details>
<summary><b>🔄 全平台在线更新支持（桌面端 / Android / Docker / Linux / OpenWrt / 华硕梅林）</b></summary>

全平台均支持 **Mihomo 内核 + GeoData** 与 **Glash 控制面 / 客户端本体** 全链路更新：

| 平台 | Mihomo 内核 & GeoData | Glash 本体 / 客户端 | 更新入口 |
| :--- | :---: | :---: | :--- |
| 🖥️ **macOS / Win / Linux 桌面端** | ✅ 一键 + 定时自动 | ✅ **托盘 & 面板一键检测下载安装包** | 托盘菜单「检查更新」或面板「设置 → 系统维护」（SHA256 校验后自动拉起安装） |
| 📱 **Android 客户端** | ✅ 一键 + 定时自动 | ✅ **面板内一键检测下载新 APK** | App 内「设置 → 系统维护」（SHA256 校验后一键调起系统安装器） |
| 🐳 **Docker / NAS** | ✅ 一键 + 定时自动 | ✅ **免 `docker.sock` 面板原地热更新** | `:9090` 面板「设置 → 系统维护」（SHA256 校验 + 崩溃自动回滚；亦支持 Watchtower） |
| 🐧 **Linux 裸机** | ✅ 一键 + 定时自动 | ✅ **面板原地热更新 + 定时自动** | `:9090` 面板「设置 → 系统维护」 |
| 📡 **OpenWrt 22.03+** | ✅ 一键 + 定时自动 | ✅ **官方签名软件源在线升级** | LuCI「系统 → 软件包 → 更新列表 → 升级」或 `opkg upgrade` / `apk upgrade` |
| 🛡️ **华硕梅林 Koolcenter** | ✅ 一键 + 定时自动<br/><sub>（无 U 盘模式直写内存盘，0 JFFS 占用）</sub> | ✅ **插件页一键在线原地更新** | 软件中心 Glash 插件页点击 **「检查 / 更新插件」**（SHA256 校验 + 低余量 JFFS 零额外空间安全替换） |

</details>

<a id="mcp-guide"></a>

<details>
<summary><b>🤖 MCP 完整接入指南与通用 AI Agent 一键接入 Prompt</b></summary>

在控制台 **「设置 → AI / MCP」** 开启内置 MCP 服务后，面板会自动填好真实局域网地址与独立 `glash_mcp_*` Token，直接点击 **「复制 Prompt」** 发送给任意 AI 客户端即可自动完成配置与连通性验收（亦可直接复制原生 HTTP JSON 或 `mcp-remote` 配置）。

```markdown
请帮我把我的 Glash（Mihomo/Clash 代理控制中心）内置 MCP 服务接入到你当前所在的 AI 客户端中，完成后做一次连通性验收。

连接信息：
- 服务名称：glash
- 协议类型：Streamable HTTP（远程 MCP）
- 端点 URL：<在 Glash 设置 → AI / MCP 页自动生成的真实地址，例如 http://192.168.1.10:9090/mcp>
- 鉴权请求头：Authorization: Bearer <glash_mcp_你的专用令牌>

请按以下步骤执行：
1. 自动识别你当前运行的客户端环境（WorkBuddy、Claude Code、Cursor、Antigravity、OpenClaw、Codex、Windsurf、Cline、Claude Desktop、Cherry Studio 等），定位对应的 MCP 配置文件或注册命令（不要改动其他已有 MCP 配置）。
2. 优先配置原生 Streamable HTTP 远程 MCP（url + Authorization Bearer Header）；仅当客户端不支持远程 HTTP、只支持 stdio 时，回退为 `npx -y mcp-remote <URL> --header "Authorization: Bearer <TOKEN>"`。
3. 接入后调用 `glash_get_overview` 和 `glash_list_groups` 验证连通，汇报 Glash 版本、Mihomo 运行状态和当前策略组列表，再询问我第一步要做什么。
```

</details>

<details>
<summary><b>🔌 客户端接入、PAC 自动代理与局域网设备分流</b></summary>

- **常规代理端口**：HTTP `http://<IP>:7890` · SOCKS5 `socks5://<IP>:7891` · Mixed `<IP>:7892`
- **PAC 自动代理（免装客户端）**：系统代理填 `http://<IP>:9090/proxy.pac`（自动绕过局域网私有段）
- **终端 / Docker 容器**：`export http_proxy=http://<IP>:7892 https_proxy=http://<IP>:7892`（同 Docker 网络用 `http://glash:7892`）
- **单设备独立分流**：在「连接与日志 → 局域网设备」中给 Apple TV / PS5 / NAS 起别名并一键绑定 `DIRECT` 或指定策略组
- **代理认证**：在「设置 → 基础与端口」可视化管理多账号 `用户名:密码`

</details>

<details>
<summary><b>🧬 环境变量、目录结构与运维命令</b></summary>

常规部署仅需 `TZ=Asia/Shanghai`，业务配置均已在面板持久化。可选基础变量：

| 变量 | 默认值 | 说明 |
| :--- | :--- | :--- |
| `TZ` | `Asia/Shanghai` | 时区，控制 Cron 定时任务、流量统计分桶与日志时间 |
| `GLASH_LISTEN` | `:9090` | Web UI 与 API 监听地址，健康检查与更新脚本自动跟随 |
| `GLASH_START_TIMEOUT` | `25s` | Mihomo 启动就绪超时（低功耗 ARM/机械盘可适当调大） |
| `GLASH_SETUP_TOKEN` | 空 | 首次引导一次性保护口令（公网/共享局域网推荐设置） |
| `CONFIG_DIR` | `/root/.config/mihomo` | 运行配置与 `glash/` 控制面状态目录 |
| `SAFE_PATHS` / `HOOK_DIR` | 空 / `/app/hooks.d` | Mihomo 额外安全路径 / 订阅后可执行 Hook 目录 |

> [!NOTE]
> **v2 老用户平滑升级**：直接 `docker compose pull && docker compose up -d --force-recreate`，原有 `SUB_URL` / `SECRET` / `TUN_ENABLED` 等变量会自动导入持久化存储。

**常用运维命令：**
```bash
docker ps --filter name=glash          # 查看真实健康状态（/healthz）
docker logs --tail=200 glash           # 查看控制面日志
docker exec glash /app/update_sub.sh   # 手动触发订阅更新
# 忘记登录密码：编辑 ./config/glash/settings.yaml 中 secret: "" 后重启
```

**免 `docker.sock` 原地热更新**：在「设置 → 系统维护」可一键或按 Cron 更新 `glashd`（SHA256 校验 + `--version` 探活 + 崩溃自动回滚）与 Mihomo 内核；也支持可选对接 Watchtower HTTP API 重建完整镜像。

</details>

<details>
<summary><b>❓ 常见问题（Q&A）</b></summary>

1. **订阅更新或切换机场会冲掉自定义规则吗？**
   不会。所有覆写与原始订阅解耦并走 `mihomo -t` 预检，多机场可按需设为 `isolated`（独立隔离）或 `merged`（全局+独立叠加）。
2. **YAML 覆写如何给数组追加而不整段覆盖？**
   支持增量合并语法：`+<key>` 前置追加、`<key>+` 后置追加（例如 `fake-ip-filter+:`）。
3. **国内冷启动更新内核 / GeoData / 规则集慢？**
   在「设置 → 系统维护 → GitHub 加速镜像前缀」填入 `https://ghfast.top` 等镜像即可自动回退加速。
4. **PT / BT 下载机怎么快速直连？**
   在「规则与覆写」点击「一键加入 PT 直连模板」，或在「局域网设备」中选中下载机 IP 绑定 `DIRECT`。
5. **Nginx / Caddy 反代 HTTPS 后实时流量图和日志不动？**
   请确保反代透传了 WebSocket 升级头（`Upgrade` 与 `Connection "upgrade"`）。

</details>

<details>
<summary><b>🛠️ 项目架构与本地构建</b></summary>

```text
cmd/
├── glashd/                 # Go 1.24 控制面入口（内置 --healthcheck）
└── glash-relay/            # 轻量公网反向中继服务端（支持 TCP / UDP 回家穿透）
internal/                   # api · app · autoswitch · compiler · config · diagnostics · home · mcp · memguard · mihomo · netprobe · notify · plugins · relay · rulesets · scheduler · selfupdate · subparser · telemetry · webdav
desktop/                    # macOS / Windows / Linux 跨平台原生桌面端（mygo 纯 Go 框架）
android/                    # Android 原生 VPN 客户端（Kotlin + 内置 libglashd.so gVisor TUN + libmihomo.so）
packaging/
├── openwrt/                # OpenWrt 22.03+ 双包插件与签名 Feed 构建脚本
├── merlin/                 # 华硕梅林 Koolcenter 软件中心离线插件（.tar.gz）
└── systemd/                # Linux 原生 systemd 服务单元
web/                        # React 19 + TypeScript + Vite + Tailwind v4 嵌入式控制台
```

```bash
go vet ./... && go test -race ./...                    # Go 静态检查与竞态测试
pnpm --dir web install && pnpm --dir web check         # 前端类型检查与构建
./desktop/build.sh all                                 # 打包 macOS / Windows / Linux 桌面端安装包
./android/build.sh                                     # 打包 Android Release APK
bash packaging/openwrt/build-packages.sh --format all  # 构建 OpenWrt .ipk/.apk
bash packaging/merlin/build-packages.sh                # 构建梅林 Koolcenter .tar.gz
bash tests/test_openwrt_scripts.sh                     # OpenWrt 脚本回归测试
bash tests/test_merlin_package.sh                      # 梅林 arm64 容器全流程实测
```

</details>

---

## 💬 社区与支持

- 💬 **Telegram 官方交流群**：[**@chat4glash**](https://t.me/chat4glash)（使用交流、机型适配、插件分享与版本动态）
- 🧩 **官方插件与社区联盟仓库**：[gangz1o/glash-plugins](https://github.com/gangz1o/glash-plugins)
- 🐛 **问题反馈与需求建议**：[GitHub Issues](https://github.com/gangz1o/clash4docker/issues) · [linux.do](https://linux.do/)

<p align="center">
  <a href="https://star-history.dera.page/#gangz1o/clash4docker&type=date">
    <img src="https://star-history.dera.page/svg?repos=gangz1o/clash4docker&type=date&legend=top-left" alt="Star History Chart" width="600" />
  </a>
</p>

<p align="center">
  <sub>如果 <b>glash</b> 帮你省下了折腾时间，欢迎请作者喝杯咖啡 ☕（也可点击右上角 <b>Sponsor</b>）</sub><br/><br/>
  <img src="./docs/assets/wechat-sponsor.jpg" alt="微信赞赏码" width="200" />
</p>

<div align="center">
  <sub>感谢 <a href="https://github.com/MetaCubeX/mihomo">Mihomo</a> · <a href="https://github.com/vernesong/mihomo">Smart Mihomo</a> · <a href="https://github.com/MetaCubeX/meta-rules-dat">meta-rules-dat</a> · <a href="https://github.com/blackmatrix7/ios_rule_script">blackmatrix7</a> · <a href="https://github.com/Loyalsoldier/clash-rules">Loyalsoldier</a></sub><br/>
  <sub>Released under the <b>MIT License</b></sub>
</div>
