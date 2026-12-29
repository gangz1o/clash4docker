# glash 梅林 Koolcenter 软件中心插件

面向 **华硕梅林改版 / 官改 Koolcenter 软件中心** 的一体化离线插件，采用「**极薄软件中心壳 (`Module_glash.asp`) + 原生 Go 控制面 (`glashd`, `:9090`) + 生命周期防断网联动**」架构。

## 支持机型与最新版直链下载（自动联动最新 Release）

| 离线安装包 | 平台 (`.valid`) | 架构 | 典型适用机型 | 最新版下载 |
| --- | :---: | :---: | --- | :---: |
| **`glash_merlin_hnd_arm64.tar.gz`** | `hnd` | `arm64` | **RT-BE88U**、RT-BE86U、GT-BE96、RT-AX88U Pro、GT-AX6000、RT-AX86U / Pro、RT-AX88U、RT-AC86U、GT-AX11000（**主流首选**） | [⬇️ GitHub](https://github.com/gangz1o/clash4docker/releases/latest/download/glash_merlin_hnd_arm64.tar.gz) · [⚡ 加速](https://ghfast.top/https://github.com/gangz1o/clash4docker/releases/latest/download/glash_merlin_hnd_arm64.tar.gz) |
| `glash_merlin_hnd_armv7.tar.gz` | `hnd` | `armv7` | RT-AX56U、RT-AX58U、TUF-AX3000 等 32 位博通 HND 机型 | [⬇️ GitHub](https://github.com/gangz1o/clash4docker/releases/latest/download/glash_merlin_hnd_armv7.tar.gz) · [⚡ 加速](https://ghfast.top/https://github.com/gangz1o/clash4docker/releases/latest/download/glash_merlin_hnd_armv7.tar.gz) |
| `glash_merlin_mtk_arm64.tar.gz` | `mtk` | `arm64` | 天选路由 TX-AX6000、TUF-AX4200Q 等联发科平台 | [⬇️ GitHub](https://github.com/gangz1o/clash4docker/releases/latest/download/glash_merlin_mtk_arm64.tar.gz) · [⚡ 加速](https://ghfast.top/https://github.com/gangz1o/clash4docker/releases/latest/download/glash_merlin_mtk_arm64.tar.gz) |
| `glash_merlin_ipq64_arm64.tar.gz` | `ipq64` | `arm64` | 64 位高通 IPQ 平台 | [⬇️ GitHub](https://github.com/gangz1o/clash4docker/releases/latest/download/glash_merlin_ipq64_arm64.tar.gz) · [⚡ 加速](https://ghfast.top/https://github.com/gangz1o/clash4docker/releases/latest/download/glash_merlin_ipq64_arm64.tar.gz) |
| `glash_merlin_qca_armv7.tar.gz` | `qca` | `armv7` | 32 位高通 QCA 平台（如 RT-AX89X） | [⬇️ GitHub](https://github.com/gangz1o/clash4docker/releases/latest/download/glash_merlin_qca_armv7.tar.gz) · [⚡ 加速](https://ghfast.top/https://github.com/gangz1o/clash4docker/releases/latest/download/glash_merlin_qca_armv7.tar.gz) |

> **不支持**：老款 `arm384`/`arm386`（如 AC68U / AC88U / AC5300，Linux 2.6.36 内核，Go 1.24 与新版 Mihomo 均要求 Linux ≥ 3.2）。
>
> **建议配置**：内存 ≥ 512MB（如 RT-BE88U 2GB 内存可满血流畅运行）；离线包仅 **4.4 MB**（解压约 9.7 MB）。**无需插 U 盘**：安装脚本检测到 JFFS 剩余 < 45MB 时会自动开启 **「无 U 盘内存盘内核模式」**——订阅/规则配置永久存在 JFFS（仅占 ~1MB），Mihomo 内核与 GeoData 放 `/tmp` 内存盘，路由器重启自动后台恢复（插 U 盘也可一键切为 USB 持久化）。

## 安装与零断网首次配置

### 小白推荐：让 AI Agent 帮你自动识别机型与安装

如果手头有 **Claude Code / Codex / Antigravity / Cursor / OpenClaw** 等 AI Agent，直接复制发给它：

```markdown
请通过 SSH 帮我在华硕梅林路由器（<填写 admin@192.168.50.1>）上准备并安装 glash 梅林软件中心插件（https://github.com/gangz1o/clash4docker）：
1. 先只读体检：检查 `/koolshare/.valid`、CPU 架构（`uname -m`）、内核版本（确认非 Linux 2.6 老款 arm384/386）、内存、JFFS 剩余空间、USB 挂载点（`/tmp/mnt/*`）、是否已开启 JFFS custom scripts，以及是否已装 FancySS / MerlinClash 等冲突插件。
2. 根据平台匹配最新 Release 的 `glash_<ver>_merlin_<平台>.tar.gz`（hnd_arm64 / hnd_armv7 / mtk_arm64 / ipq64_arm64 / qca_armv7），国内慢则走 https://ghfast.top 加速下载。
3. 严守零断网原则：安装后保持 `proxy_mode=off`、`dns_mode=none`，待我在 `:9090` 导入订阅并确认 Mihomo 运行正常后再开启 TUN / 透明代理与 dnsmasq 转发；如 JFFS 空间紧张请提示我将内核与数据目录切到 USB U 盘。
```

### 1. 前置准备（梅林改版强烈推荐）

进入路由器后台 **「系统管理 → 系统设置」**，确认已勾选：

- **Enable JFFS custom scripts and configs** = **是**（用于 `dnsmasq.postconf` 断电自动恢复及 `nat-start` 防火墙重载联动）

### 2. 软件中心离线安装

1. 点击上方表格直接下载对应机型的最新 `.tar.gz`（例如 **RT-BE88U** 选择 `glash_merlin_hnd_arm64.tar.gz`）；
2. 打开路由器后台 **「软件中心 → 离线安装」**，选择该 `.tar.gz` 点击 **上传并安装**；
3. 安装后 `glashd` 默认以 **仅代理端口模式（`proxy_mode=off`、`dns_mode=none`）** 启动，不会改动任何防火墙与 DNS，**安装过程 100% 零断网**。

### 3. 下载内核与导入订阅

1. 在软件中心点开 **Glash** 图标进入插件页面；
2. 若路由器 JFFS 剩余 < 45MB（如 RT-BE88U 默认 44MB JFFS），安装时已自动开启 **「无 U 盘内存盘内核模式」** 并会在后台自动拉取 Mihomo 内核（国内直连失败会自动回退 `https://ghfast.top`）；若已插 U 盘也可切到 USB 目录持久化；
3. 也可在插件首页随时点击 **「下载 / 更新 Mihomo 内核」** 查看实时进度；
4. 点击 **「打开 Glash 完整控制台 ↗」**（或直接访问 `http://<路由器IP>:9090`），30 秒向导粘贴订阅或分享链接，确认 Mihomo 显示运行中且节点测速正常。

### 4. 开启全屋透明代理（RT-BE88U 推荐配置）

回到软件中心 **Glash → 透明代理与存储设置**：

- **透明代理模式**：
  - **RT-BE88U / 3006 固件推荐**：**`TUN 虚拟网卡模式`**（已自动禁用 `tun.auto-redirect` 规避无 `nf_tables` 报错，全协议 TCP+UDP 稳定接管，且支持按源 IP 绕过 NAS/PT 机）；
  - **经典兼容模式**：**`iptables TCP REDIRECT + UDP TProxy`**（若某内核缺少 `xt_TPROXY`，会自动安全降级为纯 TCP REDIRECT）；
  - **全 TProxy 模式**：TCP + UDP 统一走 `mangle` + `TPROXY`；
  - **纯 TCP REDIRECT**：零内核模块依赖兜底模式。
- **DNS 接管方式**：选择 **`dnsmasq 上游转发至 Mihomo`**，勾选 **「劫持局域网 53 端口」**；
- 点击 **「保存并应用设置」** 即可全屋透明代理。

## 防断网安全机制

- **生命周期联动**：`iptables` 透明代理与 `dnsmasq` 上游接管完全由 `glashd` 的 `GLASH_LIFECYCLE_HOOK` 驱动——仅在 Mihomo 真正就绪时挂载，停服、崩溃熔断或订阅异常时自动撤回。
- **断电自动恢复 DNS**：在梅林改版固件上采用 `dnsmasq.postconf` + 内存标志位（`/var/run/glash-dnsmasq.active`），断电重启后标志位自动消失，路由器立即恢复原厂 ISP DNS，绝不会重启断网。
- **WAN 重拨自动重挂**：通过 `/koolshare/init.d/N99glash.sh` 监听 `nat-start` 事件，华硕重载防火墙或宽带重拨后自动重新挂载透明代理规则。
- **一键紧急恢复**：插件首页提供 **「紧急恢复网络」** 按钮，一键撤回全部防火墙与 DNS 接管规则，同时保留 `:9090` 管理面板在线方便排障。

## 在线更新（内核 + 插件本体）

- **更新 Mihomo 内核与 GeoData**：可在 `:9090` 控制台「设置 → 系统维护」开启一键或定时更新（无 U 盘模式下直接更新到 `/tmp/glash-runtime`，不占 JFFS），也可在软件中心 Glash 页点击「下载 / 更新 Mihomo 内核」。
- **一键在线更新 Glash 插件本体**：在软件中心 Glash 插件首页点击 **「检查 / 更新插件」**，自动检测最新 Release、经 SHA256 与可执行架构校验后原地覆盖升级（自动保留全部配置与订阅，JFFS 剩余 < 12MB 时自动启用零额外空间安全替换）。

## 本地构建离线安装包

```bash
# 仅构建 RT-BE88U (hnd_arm64) 离线包
bash packaging/merlin/build-packages.sh --targets hnd_arm64

# 构建全部 5 个 Koolcenter 平台离线包
bash packaging/merlin/build-packages.sh
```
