# glash OpenWrt 插件（`glash` + `luci-app-glash`）

面向 **OpenWrt 22.03 / 23.05 / 24.10 / 25.12+**（`fw4` nftables + LuCI2）的双包插件：

- **`glash`**（架构相关）：纯 Go 静态控制面 `/usr/bin/glashd` + `procd` 守护 + `fw4`（TUN / TProxy 双模式）透明代理 + 非破坏式 `dnsmasq` 上游转发 + Mihomo（Official/Smart）与 GeoData 下载器。
- **`luci-app-glash`**（`all` / `noarch`）：现代 LuCI2 JavaScript 界面（`服务 → Glash`），负责状态监控、服务启停、OpenWrt 透明代理与 DNS 联动设置、日志查看，并支持直接内嵌或一键打开原生 `glash` 完整 Web 控制台（`:9090`）。

## 硬件与系统要求

- **OpenWrt 版本**：22.03+（需使用 `firewall4` / `nftables`，同时支持旧版 `opkg` `.ipk` 与 25.12+ `apk` `.apk`）
- **建议配置**：内存 **≥ 256MB**（推荐 **≥ 512MB**；256MB 机型请保持低内存模式开启并使用轻量 `.mrs` 规则集），可用存储 **≥ 100MB**
- **架构与最新版直链速查**（一键软件源会自动识别；手动挑包时可先在路由器 SSH 执行 `opkg print-architecture` 或 `apk --print-arch`，并成对下载 [LuCI `.ipk`](https://gangz1o.github.io/clash4docker/latest/luci-app-glash_all.ipk) / [LuCI `.apk`](https://gangz1o.github.io/clash4docker/latest/luci-app-glash-noarch.apk)）：

| 架构名 | 典型设备 / 芯片 | 最新 `.ipk` | 最新 `.apk` |
| --- | --- | :---: | :---: |
| `x86_64` | Intel N100 / J4125 / N5105、PVE / ESXi 软路由 | [⬇️ .ipk](https://gangz1o.github.io/clash4docker/latest/glash_x86_64.ipk) | [⬇️ .apk](https://gangz1o.github.io/clash4docker/latest/glash-x86_64.apk) |
| `aarch64_cortex-a53` | 红米 AX6000、小米 AX3000T / WR30U、GL.iNet MT6000、NanoPi R2S / R4S、斐讯 N1（MT7981 / MT7986 / RK3328 等） | [⬇️ .ipk](https://gangz1o.github.io/clash4docker/latest/glash_aarch64_cortex-a53.ipk) | [⬇️ .apk](https://gangz1o.github.io/clash4docker/latest/glash-aarch64_cortex-a53.apk) |
| `aarch64_cortex-a72` | 树莓派 4B / CM4、部分 RK3399 平台 | [⬇️ .ipk](https://gangz1o.github.io/clash4docker/latest/glash_aarch64_cortex-a72.ipk) | [⬇️ .apk](https://gangz1o.github.io/clash4docker/latest/glash-aarch64_cortex-a72.apk) |
| `aarch64_cortex-a76` | 树莓派 5、NanoPi R6S / R6C、Orange Pi 5（RK3588 / BCM2712） | [⬇️ .ipk](https://gangz1o.github.io/clash4docker/latest/glash_aarch64_cortex-a76.ipk) | [⬇️ .apk](https://gangz1o.github.io/clash4docker/latest/glash-aarch64_cortex-a76.apk) |
| `aarch64_generic` | 通用 ARM64 OpenWrt / ImmortalWrt 固件、ARM64 虚拟机 | [⬇️ .ipk](https://gangz1o.github.io/clash4docker/latest/glash_aarch64_generic.ipk) | [⬇️ .apk](https://gangz1o.github.io/clash4docker/latest/glash-aarch64_generic.apk) |
| `arm_cortex-a7_neon-vfpv4` | 32 位 ARMv7 路由器（老款 IPQ40xx、树莓派 2/3 32 位系统等） | [⬇️ .ipk](https://gangz1o.github.io/clash4docker/latest/glash_arm_cortex-a7_neon-vfpv4.ipk) | [⬇️ .apk](https://gangz1o.github.io/clash4docker/latest/glash-arm_cortex-a7_neon-vfpv4.apk) |

## 安装方式

### 方式零（小白强烈推荐）：复制 Prompt 让 AI Agent 帮我装

如果你装了 **Claude Code / Codex / Antigravity / Cursor / OpenClaw** 等 AI Agent，直接复制下面这段话发给它即可（自动体检架构/内存/冲突插件、零断网安装并验收）：

```markdown
请通过 SSH 帮我在 OpenWrt 路由器（<填写 root@192.168.1.1>）上安装开源代理控制中心 glash（https://github.com/gangz1o/clash4docker）：
1. 先只读体检：检查 /etc/openwrt_release、fw4 (nft)、架构（25.12+ 读 /etc/apk/arch，24.10 及以前跑 opkg print-architecture）、内存/闪存、/dev/net/tun，以及是否已装 OpenClash / PassWall / Nikki / HomeProxy（若有冲突先汇报并等我确认）。
2. 优先运行官方签名源 `curl -fsSL https://gangz1o.github.io/clash4docker/feed.sh | sh`（无 curl 用 `uclient-fetch -qO-`），然后安装 `opkg install luci-app-glash`（22.03–24.10）或 `apk add luci-app-glash`（25.12+）；若 GitHub Pages 不可达则用 `GITHUB_MIRROR=https://ghfast.top` 回退执行 `install-openwrt.sh`。
3. 严守零断网原则：安装后保持 `proxy.mode=off` 和 `dns_mode=none`，不要在导入订阅前修改防火墙或 dnsmasq。
4. 验证 `ubus call luci.glash status` 和 `:9090/healthz` 正常后，把 LuCI 入口与原生面板地址发给我，并指导我下一步导入订阅和开启 TUN/TProxy。
```

### 方式一：添加官方签名软件源（最推荐 · 支持 LuCI 软件包直接搜索安装与升级）

添加官方软件源（托管于 `https://gangz1o.github.io/clash4docker/`，支持 `opkg` `usign` 签名与 OpenWrt 25.12+ `apk` ECDSA 签名）：

```sh
# 1. 一键导入公钥并配置软件源（自动识别 opkg/apk 与架构）
curl -fsSL https://gangz1o.github.io/clash4docker/feed.sh | sh
# 如无 curl 可用：uclient-fetch -qO- https://gangz1o.github.io/clash4docker/feed.sh | sh

# 2. 在 LuCI「系统 → 软件包」搜索 luci-app-glash 安装，或命令行安装：
opkg install luci-app-glash   # OpenWrt 22.03 / 23.05 / 24.10
apk add luci-app-glash        # OpenWrt 25.12+（已完整签名，无需 --allow-untrusted）
```

> 后续发新版本时，在 LuCI「系统 → 软件包」点击「更新列表 → 升级」即可自动升级；如需移除软件源，执行 `curl -fsSL https://gangz1o.github.io/clash4docker/feed.sh | sh -s -- --remove`。

### 方式二：单次一键脚本安装（适合不添加长期软件源或使用 GitHub 加速镜像）

```sh
# 直连 GitHub
curl -fsSL https://raw.githubusercontent.com/gangz1o/clash4docker/master/packaging/openwrt/install-openwrt.sh | sh

# 国内环境使用 GitHub 加速镜像
GITHUB_MIRROR=https://ghfast.top sh -c "$(curl -fsSL https://ghfast.top/https://raw.githubusercontent.com/gangz1o/clash4docker/master/packaging/openwrt/install-openwrt.sh)"
```

### 方式三：手动下载 Release 安装包（或 iStore 手动安装）

从 [GitHub Releases](https://github.com/gangz1o/clash4docker/releases) 下载对应架构的核心包与界面包：

- **OpenWrt 22.03 / 23.05 / 24.10（`opkg`）**：
  ```sh
  opkg update
  opkg install ./glash_<ver>-r1_<arch>.ipk ./luci-app-glash_<ver>-r1_all.ipk
  ```
- **OpenWrt 25.12+ / Snapshot（`apk`）**：
  ```sh
  apk update
  apk add --allow-untrusted ./glash-<ver>-r1-<arch>.apk ./luci-app-glash-<ver>-r1-noarch.apk
  ```
- **iStoreOS**：在 iStore 商店右上角点击「手动安装」，依次上传两个 `.ipk` 即可。

### 方式四：集成到 OpenWrt / ImmortalWrt 源码编译

`packaging/openwrt/glash` 与 `packaging/openwrt/luci-app-glash` 均包含标准 OpenWrt `Makefile`，可直接复制到源码树的 `package/` 目录，在 `make menuconfig` 中勾选 `LuCI → Applications → luci-app-glash` 编入固件。

## 首次使用建议（零断网流程）

1. 安装后 `glash` 默认以 **仅代理端口模式（`proxy.mode=off`）** 启动，不会改动路由器现有防火墙与 DNS，确保安装过程零断网；
2. 打开 LuCI **「服务 → Glash → 控制台与状态」**（或直接访问 `http://<路由器IP>:9090`）；
3. 若尚未下载 Mihomo 内核，可在 LuCI 中点击 **「下载 / 更新内核与 GeoData」**（国内可先在「OpenWrt 集成设置」填入 GitHub 加速镜像前缀）；
4. 在原生 `glash` 控制台中完成 30 秒订阅初始化，确认 Mihomo 内核已运行；
5. 切回 LuCI **「OpenWrt 集成设置 → 透明代理与 DNS 联动」**：
   - 选择 **TUN 模式（推荐）** 或 **TProxy 模式**；
   - 将 DNS 接管方式设为 **dnsmasq 上游转发至 Mihomo**；
   - 点击 **保存并应用** 即可全屋透明代理。

> **断网自愈保护**：透明代理与 `dnsmasq` 转发通过 `glashd` 生命周期钩子联动——仅在 Mihomo 实际就绪时生效；手动停止代理、内核连续崩溃熔断或路由器异常断电重启后均自动撤回规则与临时 `dnsmasq` 配置，不修改 `/etc/config/dhcp`。

## 本地构建 `.ipk` 与 `.apk`

```bash
# 构建全部默认架构的 .ipk 与 .apk（构建 .apk 需本机有 apk-tools v3 或 Docker）
bash packaging/openwrt/build-packages.sh --format all

# 仅构建 x86_64 的 .ipk
bash packaging/openwrt/build-packages.sh --arches x86_64 --format ipk
```
