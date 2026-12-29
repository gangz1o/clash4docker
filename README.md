<div align="center">
  <img src="./web/public/icon-512.png" alt="glash Logo" width="96" height="96" />
  <h1>glash · Clash for Docker, Linux &amp; OpenWrt</h1>
  <p><b>专为 NAS、Linux 与 OpenWrt 打造的下一代一体化 Mihomo 代理控制中心</b><br/>
  零环境变量开箱 · 延迟+IP风控智能选路 · 多机场融合 · 旁路由与 OpenWrt 插件 · 崩溃自愈与多通道告警</p>
  <p>
    <a href="https://github.com/gangz1o/clash4docker/stargazers"><img src="https://img.shields.io/github/stars/gangz1o/clash4docker?style=for-the-badge" alt="GitHub Stars" /></a>
    <a href="https://github.com/gangz1o/clash4docker/forks"><img src="https://img.shields.io/github/forks/gangz1o/clash4docker?style=for-the-badge" alt="GitHub Forks" /></a>
    <a href="https://hub.docker.com/r/gangz1o/glash"><img src="https://img.shields.io/docker/pulls/gangz1o/glash?style=for-the-badge" alt="Docker Pulls" /></a>
    <a href="https://github.com/gangz1o/clash4docker/releases"><img src="https://img.shields.io/github/v/release/gangz1o/clash4docker?style=for-the-badge" alt="Latest Release" /></a>
    <img src="https://img.shields.io/badge/Arch-amd64%20%7C%20arm64%20%7C%20armv7-107c4e?style=for-the-badge" alt="Multi-Arch" />
    <img src="https://img.shields.io/badge/OpenWrt-22.03%2B%20(.ipk%20%7C%20.apk)-00b5e2?style=for-the-badge" alt="OpenWrt Plugin" />
  </p>
  <p>
    <a href="#界面预览">界面预览</a> ·
    <a href="#为什么选择-glash">为什么选择 glash</a> ·
    <a href="#核心能力全景">核心能力</a> ·
    <a href="#30-秒极速上手">极速上手</a> ·
    <a href="#方式四openwrt-2203-插件glash--luci-app-glash">OpenWrt 插件</a> ·
    <a href="#常见-nas-部署指引">NAS 适配</a> ·
    <a href="#接入代理与旁路由">接入代理</a> ·
    <a href="#环境变量">环境变量</a> ·
    <a href="#常见问题与故障排查qa">Q&amp;A</a>
  </p>
</div>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="./docs/assets/screenshots/overview-dark.png" />
    <source media="(prefers-color-scheme: light)" srcset="./docs/assets/screenshots/overview-light.png" />
    <img src="./docs/assets/screenshots/overview-light.png" alt="glash v3.4 控制台概览与 3D 全球路由雷达（自动适配浅色与深色模式）" width="100%" />
  </picture>
</p>

<!-- DolOffer 赞助广告开始 -->
<div align="center">
  <table border="0">
    <tr>
      <td align="center" bgcolor="#f6f8fa" style="padding: 20px; border-radius: 8px; border: 1px solid #d0d7de;">
        <a href="https://doloffer.com" target="_blank">
          <img src="https://cdn.nodeimage.com/i/MbENUNiyjRdvIRrt0GjLTv6mhi41zPO0.webp" alt="DolOffer Logo" height="160"/>
        </a>
        <p align="left" style="font-size: 15px; color: #24292f; margin: 10px 0;">
          全网超划算的 <b>ChatGPT Plus / Claude Pro</b> 会员充值平台。多通道稳定续费，售后无忧。
        </p>
        <p align="left" style="font-size: 14px; color: #57606a;">
          🎁 专属 <b>9 折</b> 优惠码：<code>ai8888</code><br>
          🔗 <a href="https://doloffer.com" target="_blank"><b>DolOffer 官方网站</b></a> ｜ <a href="https://github.com/doloffer-g/guide" target="_blank"><b>使用指南</b></a>
        </p>
      </td>
    </tr>
  </table>
</div>
<!-- DolOffer 赞助广告结束 -->

---

## 为什么选择 glash？

在群晖、飞牛OS、威联通、Unraid 或 Linux 居家服务器上跑 Clash / Mihomo，你是不是一直被这些问题折磨：

- 裸跑 Mihomo 只有第三方展示面板，**每次改规则/DNS/TUN 都要 SSH 改 `config.yaml`**，机场订阅一自动更新还把你手改的全冲没了；
- 改错一行 YAML 容器就崩、直接断网；Mihomo 深夜 OOM 退出后容器依然显示 `healthy`，全家静默断网；
- 想把多个机场 + 自建节点合在一起，或者手里只有几条 `vless://` / `hy2://` 链接，不得不把隐私订阅交给来路不明的在线转换网站；
- 用普通 `url-test` 只测延迟，动不动切到高风控机房 IP，导致 **ChatGPT / Claude / Gemini 降智、弹人机验证甚至封号**；
- 想装 OpenClash 却强绑定 OpenWrt，为了代理还得在 NAS 里专门虚拟一套软路由；而在 OpenWrt 上又嫌传统插件表单冗杂、缺少现代可视化与风控选路。

**`glash` 用纯 Go 控制平面（`glashd`）+ 自研高颜值嵌入式 Web 控制台 + 官方/Smart Mihomo 双内核变体，一次性终结上述全部痛点。**

### 与主流方案对比

| 对比维度 | 裸跑 Mihomo + 外部面板 | OpenClash | ShellCrash | 传统 Clash Docker | **glash** |
| --- | :---: | :---: | :---: | :---: | :---: |
| **零环境变量开箱** | 需手写完整配置 | 仅限 OpenWrt | 纯 CLI 菜单 | 堆叠大量 env | **浏览器 30s 向导开箱** |
| **订阅更新不丢覆写** | ✗ | ✓（项繁杂） | ✓（CLI） | 依赖外部脚本 | **声明式编译 + 单订阅隔离覆写** |
| **绝不改错断网** | ✗ | 部分校验 | CLI 校验 | ✗ | **`mihomo -t` 预检 + 10 份快照自动回滚** |
| **延迟 + IP 风控智能选路** | ✗ | ✗ | ✗ | ✗ | **隔离通道无感探测 + 防抖冷却 + 熔断** |
| **多机场融合 & 链接直导** | 依赖第三方转换 | 需额外插件 | 有限支持 | ✗ | **本地多源融合 + 全协议分享链接解析** |
| **NAS 旁路由与设备分流** | 仅实时连接 | 偏路由器 | 无可视化 | 仅端口 | **宿主机体检 + 历史统计 + 单设备分流 + PAC** |
| **7×24 自愈与告警推送** | ✗ | ✗ | ✗ | 假健康检查 | **指数退避自愈 + 真实 `/healthz` + 5 通道告警** |
| **部署形态** | 容器/二进制 | 仅 OpenWrt | Linux | 仅 Docker | **Docker + Linux systemd + OpenWrt 插件** |

---

## 核心能力全景

- **零配置向导 & 同源极简体验**：空目录启动即在线，浏览器打开 `:9090` 30 秒完成引导；同源反代免填后端地址与 Secret，支持反代 HTTPS 无 Mixed Content，内置会话密钥持久化（容器升级不掉登录态）与 IP 登录防爆破限流。
- **独家「延迟 + 出口 IP 风控」智能选路**：通过隔离探测通道（`__glash_probe__`）在零干扰业务组的前提下，对 Top-K 低延迟节点结合内置 IP 纯净度 / `ping0.cc` 综合评分（支持同落地 IP 去重、滞回阈值、冷却时间、高风控熔断与重启自动恢复），专治 AI 账号降智与风控拦截。
- **Official + Smart（LightGBM）双内核变体**：同时发布官方 `MetaCubeX/mihomo` 与 `vernesong/mihomo` Smart 镜像（预置 `Model.bin`、默认 `amd64-compatible` 兼容无 AVX2 老 CPU），控制台支持内核在线升级、Smart 策略参数注入与 `Model.bin` 一键刷新。
- **多机场融合 + 本地分享链接解析 + 覆写隔离**：
  - 支持将多个订阅与本地节点源**一键聚合为融合配置**（节点防重名、自动生成分源策略组）；
  - 直接导入 Base64 订阅或单条/批量 `vless://`、`vmess://`、`trojan://`、`ss://`、`hy2://`、`tuic://`、`socks5://` 分享链接，**本地离线转 Clash YAML 零泄露**；
  - 原生兼容 Sub-Store 纯节点列表（`proxies:`-only）自动补齐脚手架；
  - 支持 **全局 / 独立隔离 / 全局+独立叠加** 三种覆写模式，多机场切换不冲突；高级 YAML 覆写支持 `+<key>` 前置与 `<key>+` 后置列表增量合并。
- **NAS 透明网关 & 局域网设备管理**：
  - 自动体检容器网络模式（`host`/`bridge`）、`ip_forward`、`nftables`/`iptables`、53 端口占用并给出中文排查建议；
  - 可视化配置 **TUN（含防回环排除网段/接口）**、**Sniffer 域名嗅探**、`redir-port` / `tproxy-port` 及 **内置 `/proxy.pac`**；
  - **持久化历史流量统计**：按小时/天落盘累计流量及局域网源 IP、出口节点、规则 Top 排行，支持给 Apple TV / PS5 / 手机等设备起别名并一键绑定专属 `SRC-IP-CIDR` 分流规则。
- **原生 OpenWrt 22.03+ 插件（`glash` + `luci-app-glash`）**：
  - 同时发布 `.ipk`（`opkg`）与 OpenWrt 25.12+ `.apk`（APKv3）双格式安装包，覆盖 `x86_64` / `aarch64` / `armv7` 软路由与中高端 ARM 路由器；
  - 采用 **薄 LuCI2 壳 + 原生 `glash` 内嵌控制台** 架构：LuCI 负责 `procd` 守护、`fw4` nftables（TUN 与 TProxy 双模式）透明代理、非破坏式 `dnsmasq` 上游转发、绕过网段/设备/QUIC 与低内存防 OOM；
  - 透明代理与 `dnsmasq` 转发通过 `glashd` 生命周期钩子联动——仅在 Mihomo 实际就绪时接管，停服、崩溃熔断或断电自动撤回规则，绝不导致全屋断网。
- **排障实验室 & 开源规则库**：
  - 内置 **实时 DNS 查询实验室**（直观标识 Fake-IP）与 **规则命中模拟器**（穿透检测本地及缓存 `RULE-SET`）；
  - 集成 MetaCubeX（2,300+ `.mrs`）、blackmatrix7（660+）、Loyalsoldier 规则库，支持在线预览、跨全量规则集（含二进制 `.mrs`）穿透搜索与一键 PT 直连模板。
- **7×24 生产级守护 & 多通道告警**：
  - Mihomo 异常退出自动指数退避拉起（带熔断防风暴与 `stderr` 现场留存）；真实 `/healthz` 健康探针；
  - 内置 **Webhook / Telegram / Bark / 企业微信 / 飞书** 5 通道告警引擎，覆盖内核崩溃、订阅更新失败、自动切换、订阅到期提前提醒与流量阈值预警；
  - 完整 v2 可迁移备份（含全部设置、本地/缓存配置 YAML、隔离覆写、自定义图标与设备别名）；支持配置 GitHub 加速镜像，解决国内无代理冷启动更新难题。

---

## 界面预览

<table>
  <tr>
    <td width="50%" align="center">
      <img src="./docs/assets/screenshots/overview-dark.png" alt="深色模式 3D 全球路由雷达与运行概览" /><br/>
      <sub><b>深色模式 · 3D 像素地球路由雷达、实时吞吐波形与双栈出口纯净度</b></sub>
    </td>
    <td width="50%" align="center">
      <img src="./docs/assets/screenshots/overview-radar-2d.png" alt="深色模式 2D 世界地图路由雷达" /><br/>
      <sub><b>2D 世界地图实时路由雷达与跨国活跃流量链路追踪</b></sub>
    </td>
  </tr>
  <tr>
    <td width="50%" align="center">
      <img src="./docs/assets/screenshots/proxies-autoswitch.png" alt="延迟与IP风控智能选路" /><br/>
      <sub><b>独家「延迟 + IP 风控」隔离探测智能选路评分榜</b></sub>
    </td>
    <td width="50%" align="center">
      <img src="./docs/assets/screenshots/proxies-groups.png" alt="代理策略组与节点视图" /><br/>
      <sub><b>策略组视图（含 Smart 智能组）、国旗徽章与在线编辑</b></sub>
    </td>
  </tr>
  <tr>
    <td width="50%" align="center">
      <img src="./docs/assets/screenshots/devices-telemetry.png" alt="局域网设备与历史流量统计" /><br/>
      <sub><b>持久化历史流量统计、局域网设备别名与单设备一键分流</b></sub>
    </td>
    <td width="50%" align="center">
      <img src="./docs/assets/screenshots/rules-lab.png" alt="规则命中模拟与实时DNS查询实验室" /><br/>
      <sub><b>排障实验室：规则命中模拟（穿透 RULE-SET）与实时 DNS / Fake-IP 查询</b></sub>
    </td>
  </tr>
  <tr>
    <td width="50%" align="center">
      <img src="./docs/assets/screenshots/settings-tun.png" alt="TUN透明代理与防回环配置" /><br/>
      <sub><b>TUN 旁路由与防回环排除网段/接口（配合 Sniffer 与 5 通道告警）</b></sub>
    </td>
    <td width="50%" align="center">
      <img src="./docs/assets/screenshots/settings-maintenance.png" alt="免 docker.sock 面板内在线热更新与内核升级" /><br/>
      <sub><b>系统维护：免 docker.sock 面板内原地热更新、定时更新与 Smart 内核管理</b></sub>
    </td>
  </tr>
</table>

---

## 30 秒极速上手

### 镜像标签选择（Docker Hub & GHCR 双源同步）

| 镜像标签（Docker Hub / GHCR） | 内核变体 | 说明 |
| --- | --- | --- |
| `gangz1o/glash:latest` / `ghcr.io/gangz1o/glash:latest` | 官方 `MetaCubeX/mihomo` | 稳定首选；支持 `linux/amd64`（compatible）、`arm64`、`armv7` |
| `gangz1o/glash:smart` / `ghcr.io/gangz1o/glash:smart` | `vernesong/mihomo` Smart + `Model.bin` | 支持 `type: smart` 与 LightGBM 权重选路；同上三架构 |

### 方式一：Docker Compose（推荐 · 全平台 100% 零报错首启）

```yaml
services:
  glash:
    image: gangz1o/glash:latest
    # 国内拉取更稳可用：image: ghcr.io/gangz1o/glash:latest
    # Smart 内核请改用：image: gangz1o/glash:smart
    container_name: glash
    restart: unless-stopped
    stop_grace_period: 15s
    ports:
      - '7890:7890' # HTTP 代理
      - '7891:7891' # SOCKS5 代理
      - '7892:7892' # Mixed 混合代理 (HTTP + SOCKS5)
      - '9090:9090' # glash Web 控制台 & Mihomo 兼容 API
    volumes:
      - ./config:/root/.config/mihomo
    environment:
      - TZ=Asia/Shanghai
    logging:
      driver: 'json-file'
      options:
        max-size: '10m'
        max-file: '3'
```

```bash
docker compose up -d
```

打开浏览器访问 **`http://<宿主机或 NAS IP>:9090`**（兼容 `/ui/`），按向导粘贴订阅或分享链接即可启动！

### 方式二：NAS / Linux 透明旁路由网关（TUN + `host` 网络）

仓库已内置开箱即用的 [`docker-compose.gateway.yml`](./docker-compose.gateway.yml)（预设 `network_mode: host`、`NET_ADMIN`、`NET_RAW`、`/dev/net/tun` 与 `stop_grace_period: 15s`）：

```bash
# 1. 开启宿主机内核转发（持久化请写入 /etc/sysctl.d/99-glash-gateway.conf）
sudo sysctl -w net.ipv4.ip_forward=1
sudo sysctl -w net.ipv6.conf.all.forwarding=1

# 2. 启动旁路由网关容器
docker compose -f docker-compose.gateway.yml up -d
```

随后在控制台「设置 → TUN 旁路由」一键开启 TUN，推荐同步开启「设置 → 嗅探与 Smart」中的 **Sniffer 域名嗅探**。

### 方式三：原生 Linux 裸机一键部署（Systemd，无需 Docker）

适用于 Debian / Ubuntu / Alpine / 软路由等纯 Linux 服务器，`glashd` 为静态零依赖单二进制：

```bash
git clone https://github.com/gangz1o/clash4docker.git && cd clash4docker
# 官方内核安装（国内可附加 --mirror https://ghfast.top 加速下载）
sudo bash scripts/install-linux.sh --variant official

# 或安装 Smart 内核变体
sudo bash scripts/install-linux.sh --variant smart

# 卸载（自动保留 /etc/glash 配置目录）
sudo bash scripts/install-linux.sh --uninstall
```

安装脚本会自动部署 `/usr/local/bin/glashd`、`/usr/local/bin/mihomo`、GeoData 与带 `CAP_NET_ADMIN` 能力的 [`glashd.service`](./packaging/systemd/glashd.service)。

### 方式四：OpenWrt 22.03+ 插件（`glash` + `luci-app-glash`）

提供面向 OpenWrt 22.03 / 23.05 / 24.10 / 25.12+（`fw4` nftables + LuCI2）的双包插件与**官方签名软件源**（同时支持 `opkg` `.ipk` 与 OpenWrt 25.12+ `apk` `.apk`），建议路由器内存 ≥ 256MB、可用存储 ≥ 100MB：

```sh
# 推荐：一键添加官方签名软件源（之后可在 LuCI「系统 → 软件包」搜索 luci-app-glash 安装与升级）
curl -fsSL https://gangz1o.github.io/clash4docker/feed.sh | sh
opkg install luci-app-glash   # OpenWrt 22.03-24.10
# apk add luci-app-glash      # OpenWrt 25.12+（完整签名，无需 --allow-untrusted）

# 或使用国内 GitHub 镜像单次脚本安装：
GITHUB_MIRROR=https://ghfast.top sh -c "$(curl -fsSL https://ghfast.top/https://raw.githubusercontent.com/gangz1o/clash4docker/master/packaging/openwrt/install-openwrt.sh)"
```

安装后进入 LuCI **「服务 → Glash」** 即可使用：默认 `proxy.mode=off` 零断网首启，完成订阅导入后再一键切换 **TUN** 或 **TProxy** 透明代理与 **`dnsmasq` 上游转发**。

完整配置指引、官方软件源页（[gangz1o.github.io/clash4docker](https://gangz1o.github.io/clash4docker/)）、本地构建与源码编入固件说明见 [`packaging/openwrt/README.md`](./packaging/openwrt/README.md)。

### 方式五：Docker Run / 本地只读单文件模式（`:ro`）

<details>
<summary>展开查看 Docker Run 命令与只读单文件（:ro）Compose 模板</summary>

**Docker Run：**

```bash
docker run -d \
  --name glash \
  --restart unless-stopped \
  --stop-timeout 15 \
  -p 7890:7890 -p 7891:7891 -p 7892:7892 -p 9090:9090 \
  -v /path/to/config:/root/.config/mihomo \
  -e TZ=Asia/Shanghai \
  gangz1o/glash:latest
```

**只读单文件模式（完全由你本地维护 `config.yaml`，容器只读不落盘）：**

```yaml
services:
  glash:
    image: gangz1o/glash:latest
    container_name: glash
    restart: unless-stopped
    ports:
      - '7890:7890'
      - '7891:7891'
      - '7892:7892'
      - '9090:9090'
    volumes:
      - ./config.yaml:/root/.config/mihomo/config.yaml:ro
    environment:
      - TZ=Asia/Shanghai
```

</details>

---

## 常见 NAS 部署指引

<details>
<summary><b>飞牛OS（fnOS） / 群晖 DSM / 威联通 QNAP / Unraid / PVE LXC 抄作业要点</b></summary>

- **飞牛OS（fnOS）**：Docker 应用中新建 Compose 项目，直接粘贴「方式一」或「方式二（旁路由）」YAML 启动即可；若要做全家透明网关，在 SSH 执行 `sudo sysctl -w net.ipv4.ip_forward=1` 后将路由器/终端网关指向飞牛 IP。
- **群晖 DSM**：默认 `docker-compose.yml` 不强绑 `/dev/net/tun`，可 100% 零报错首启使用 HTTP/SOCKS5/Mixed 代理；若需 TUN 旁路由且缺少 `/dev/net/tun`，在计划任务添加开机触发脚本：
  ```bash
  insmod /lib/modules/tun.ko && mkdir -p /dev/net && mknod /dev/net/tun c 10 200
  ```
  老内核若报 `auto-redirect` 错误，直接在 Web 控制台「设置 → TUN 旁路由」关闭 `auto-redirect` 即可，无需重建容器。
- **Unraid / 威联通**：按「方式一」映射 `/root/.config/mihomo` 与 4 个端口即可；旁路由请切 `Host` 网络，若宿主机 9090 被占用，加环境变量 `GLASH_LISTEN=:19090`（内置健康探针自动跟随）。
- **PVE 无特权 LXC**：在宿主机 `/etc/pve/lxc/<CTID>.conf` 中追加 `lxc.cgroup2.devices.allow: c 10:200 rwm` 与 `lxc.mount.entry: /dev/net/tun dev/net/tun none bind,create=file` 后重启容器即可开启 TUN。

</details>

---

## 接入代理与旁路由

在控制台 **「概览」** 页的「网关规格」与「宿主机网络体检」卡片中，可直接一键复制所有客户端接入方式：

- **常规客户端 / 手机 / 电脑**：
  - HTTP：`http://<宿主机IP>:7890` · SOCKS5：`socks5://<宿主机IP>:7891` · Mixed：`<宿主机IP>:7892`
  - **PAC 自动代理（局域网免装客户端）**：在 macOS / iOS / Windows 系统代理中直接填写 `http://<宿主机IP>:9090/proxy.pac`（自动绕过局域网私有段）
- **终端 / Docker 容器**：
  ```bash
  export http_proxy=http://<宿主机IP>:7892 https_proxy=http://<宿主机IP>:7892
  # 同 Docker 网络下的其他容器请直接使用容器名：http://glash:7892
  ```
- **局域网设备独立分流**：在 **「连接与日志 → 局域网设备与统计」** 中点击任意局域网 IP，即可设置设备别名（如 `Apple TV`、`PS5`、`NAS-qB`）并一键绑定直连（`DIRECT`）或指定策略组（自动写入置顶 `SRC-IP-CIDR` 规则）。
- **代理端口认证**：在 **「设置 → 基础与端口」** 可视化增删 `用户名:密码` 多账号认证，实时热加载生效。

---

## 环境变量

绝大多数业务配置均已持久化到 Web 控制台，**常规部署仅需 `TZ`**；以下为可选基础设施级变量：

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `TZ` | `Asia/Shanghai` | 容器时区，控制 Cron 定时任务、历史流量分桶与审计日志时间 |
| `GLASH_LISTEN` | `:9090` | 控制面与 Web UI 监听地址（默认 IPv4/IPv6 双栈）；修改后内置健康检查与更新脚本自动跟随 |
| `GLASH_START_TIMEOUT` | `25s` | Mihomo 启动探活就绪超时，低功耗 ARM/机械盘 NAS 加载大规则集时可适当调大 |
| `GLASH_SETUP_TOKEN` | 空 | 首次零配置引导的一次性保护口令（公网或不可信局域网部署推荐设置） |
| `SAFE_PATHS` | 空 | 传给 Mihomo 的额外安全路径（冒号分隔），仅配置引用外部挂载文件时需要 |
| `CONFIG_DIR` / `MIHOMO_CONFIG_DIR` | `/root/.config/mihomo` | 运行配置与 `glash/` 控制面状态目录 |
| `GLASH_INTERNAL_CTL` | `127.0.0.1:19090` | 内部隔离的 Mihomo Controller 地址，通常无需修改 |
| `HOOK_DIR` | `/app/hooks.d` | 兼容 v2 的订阅后自定义可执行 Hook 目录 |

> **从 v2 平滑升级**：老用户直接 `docker compose pull && docker compose up -d --force-recreate` 即可，旧版 `SUB_URL`、`SUB_CRON`、`SECRET`、`MODE`、`TUN_ENABLED`、`DNS_OVERRIDE` 等环境变量会在首次启动时自动导入持久化存储，随后可放心从 Compose 中清理。

---

## 持久化目录与常用运维

```text
/root/.config/mihomo/
├── config.yaml                  # 最终编译并校验通过的运行配置
├── geoip.metadb / geosite.dat / country.mmdb / Model.bin
└── glash/                       # 控制面状态目录（纯 YAML/JSON，兼容 NFS/SMB 卷）
    ├── .session-key             # 持久化会话签名密钥（升级容器不掉登录）
    ├── settings.yaml            # 全局持久化设置（基础/端口/DNS/TUN/Sniffer/Smart/通知/镜像）
    ├── profiles.yaml            # 多订阅、本地配置与多源融合元信息
    ├── overrides.yaml           # 全局覆写（节点/策略组/开源规则集/自定义规则/YAML Merge）
    ├── autoswitch.yaml          # 延迟 + IP 风控智能选路策略与历史评分
    ├── devices.yaml             # 局域网设备别名与独立分流映射
    ├── telemetry.json           # 历史小时/日流量及设备/节点/规则累计统计
    ├── proxy-icons.yaml         # 自定义节点与策略组图标
    ├── profiles/                # 原始配置 YAML 及单配置隔离覆写（<id>.overrides.yaml）
    ├── snapshots/               # 最近 10 份自动历史快照
    ├── bin/glashd               # 在线自更新的持久化 glash 控制面与前端（含崩溃自动回滚）
    ├── bin/mihomo               # 在线升级的持久化 Mihomo 内核
    └── logs/events.jsonl        # 控制面与订阅审计日志
```

### 面板内在线自更新与定时自动更新

进入 **「设置 → 系统维护」** 即可一站式管理 `glash` 控制面（含内嵌前端 UI）与 Mihomo 内核更新：

- **免 `docker.sock` 原地热更新（默认推荐）**：一键或按 Cron（默认 `0 4 * * *`）自动拉取 GitHub Release 对应架构的 `glashd` 安装包，执行 SHA256 校验与 `--version` 探活后落盘至持久化目录并平滑切换进程；若新版本连续启动异常则自动回滚至上一个可用版本。日后手动拉取更新的 Docker 镜像时，自动优先使用镜像内更高版本。
- **可选 Watchtower 完整镜像重建**：若需连同 Alpine 基础镜像层一并重建，可在宿主机部署启用 HTTP API（`WATCHTOWER_HTTP_API_UPDATE=true`）的 Watchtower 并在 Compose 中为 `glash` 添加 `com.centurylinklabs.watchtower.enable=true` 标签，再在面板填入 Watchtower 地址与 Token 即可实现面板一键/自动触发完整镜像更新，且 `glash` 自身依然无需挂载 `docker.sock`。

```bash
# 查看容器与真实健康状态（/healthz）
docker ps --filter name=glash
docker logs --tail=200 glash

# 手动触发当前订阅更新（兼容 v2 命令）
docker exec glash /app/update_sub.sh

# 忘记 Web 登录密码（Secret）？直接修改 ./config/glash/settings.yaml 中 secret: "" 后重启
docker restart glash
```

---

## 常见问题与故障排查（Q&A）

<details>
<summary><b>1. 订阅更新或切换机场后，自定义规则、节点与设置会丢失或报错吗？</b></summary>

不会。所有设置与覆写均与原始订阅解耦存储，每次订阅更新都会重新走编译管线并执行 `mihomo -t` 校验；校验失败会保留原可用配置并可触发告警通知。若不同机场策略组名差异较大，可在编辑配置源时将「覆写规则作用域」设为 **独立隔离（isolated）** 或 **全局+独立叠加（merged）**。

</details>

<details>
<summary><b>2. 高级 YAML 覆写只想给数组追加几条（比如 fake-ip-filter），需要整段复制吗？</b></summary>

不需要。YAML 覆写支持列表增量合并语法：键名前加 `+` 表示前置追加（去重），键名后加 `+` 表示后置追加，例如：
```yaml
dns:
  fake-ip-filter+:
    - "+.my-nas.internal"
```

</details>

<details>
<summary><b>3. 为什么在线更新 GeoData / 内核 / 规则集有时在无代理冷启动下较慢？</b></summary>

拉取策略会自动按 **本机运行中代理 → 直连 → GitHub 加速镜像** 回退。若处于国内环境且尚未拉起代理，可在 **「设置 → 系统维护 → GitHub 加速镜像前缀」** 中填写常用镜像（如 `https://ghfast.top`）。

</details>

<details>
<summary><b>4. qBittorrent / Transmission 等 PT/BT 流量怎么快速直连？</b></summary>

有两种零代码方式：
1. 在 **「规则与覆写 → 自定义置顶规则」** 点击 **「一键加入 PT 直连模板」**；
2. 在 **「连接与日志 → 局域网设备与统计」** 中选中下载机/容器 IP，直接绑定 `DIRECT`。

</details>

<details>
<summary><b>5. Nginx / Caddy 套 HTTPS 反代后实时吞吐图和日志不动？</b></summary>

请确认反向代理开启了 WebSocket 升级头转发：
```nginx
location / {
    proxy_pass http://127.0.0.1:9090;
    proxy_http_version 1.1;
    proxy_set_header Upgrade $http_upgrade;
    proxy_set_header Connection "upgrade";
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-Proto $scheme;
}
```

</details>

---

## 项目架构与本地开发

```text
cmd/glashd/                 # Go 控制面入口（内置 --healthcheck 探针）
internal/
├── api/                    # Go 1.24 ServeMux 路由、持久化会话鉴权/限流、共享连接池反代、静态 embed
├── app/                    # 领域拆解应用层（runtime / profiles / maintenance / core_update / tools / inventory）
├── autoswitch/             # 延迟 + IP 风控 Top-K 剪枝与同 IP 去重智能切换引擎
├── compiler/               # yaml.v3 AST 编译、列表增量合并、多源融合、规则命中模拟、Sniffer/TUN/Smart
├── config/                 # Write-Through 内存缓存存储、隔离覆写、设备别名与 v2 迁移
├── diagnostics/            # 宿主机网络模式、IP 转发、nftables、53 端口与权限深度体检
├── mihomo/                 # 自愈守护进程（指数退避 + 熔断 + stderr 环缓冲）、Controller 客户端、升级器
├── netprobe/               # 双栈出口 IP、IPv6 泄露评估、IP 纯净度与多站连通性并发探测
├── netutil/                # 共享 HTTP 连接池与 Proxy -> Direct -> Mirror 回退拉取器
├── notify/                 # 5 通道告警推送与防刷屏冷却引擎
├── rulesets/               # 开源规则库索引、预览与本地/MRS 二进制穿透检索
├── scheduler/              # 内置 5 段 Cron 定时调度器
├── subparser/              # 全协议分享链接与 Base64 订阅本地解析器
├── subscription/           # 订阅抓取与 Subscription-Userinfo 流量/到期解析
└── telemetry/              # 增量式历史小时/日流量与局域网设备排行持久化引擎
packaging/
├── openwrt/                # OpenWrt 22.03+ 双包插件（glash + luci-app-glash，含 .ipk/.apk 打包与一键安装脚本）
└── systemd/                # 原生 Linux systemd 服务单元
scripts/install-linux.sh    # 原生 Linux 一键安装/卸载脚本
web/                        # React 19 + TypeScript + Vite + Tailwind v4 自研控制台（Hash 路由 + 按页分包）
```

```bash
# Go 控制面静态检查与竞态单元测试
go vet ./...
go test -race -v ./...

# 前端类型检查、260 行/Design Token 结构守卫与生产构建
pnpm --dir web install
pnpm --dir web check

# 构建 Docker 镜像并执行容器冒烟测试
docker build -t clash4docker-local .
bash tests/test_container.sh clash4docker-local

# 构建 OpenWrt .ipk 与 .apk 插件包（输出至 dist-openwrt/）
bash packaging/openwrt/build-packages.sh --format all
```

## 社区与 Star History

欢迎在 [Issues](https://github.com/gangz1o/clash4docker/issues) 反馈 NAS 机型适配与功能建议，或在 [linux.do](https://linux.do/) 交流探讨。

[![Star History Chart](https://star-history.dera.page/svg?repos=gangz1o/clash4docker&type=date&legend=top-left)](https://star-history.dera.page/#gangz1o/clash4docker&type=date&legend=top-left)

## 赞赏支持

如果 **glash** 帮你在 NAS 或 Linux 服务器上省下了折腾时间，欢迎请作者喝杯咖啡支持持续维护（也可以直接点仓库右上角的 **Sponsor**）：

<p align="center">
  <img src="./docs/assets/wechat-sponsor.jpg" alt="微信赞赏码" width="220" />
</p>

## 致谢与协议

感谢 [Mihomo](https://github.com/MetaCubeX/mihomo)、[vernesong/mihomo](https://github.com/vernesong/mihomo)、[MetaCubeX/meta-rules-dat](https://github.com/MetaCubeX/meta-rules-dat)、[blackmatrix7/ios_rule_script](https://github.com/blackmatrix7/ios_rule_script) 与 [Loyalsoldier/clash-rules](https://github.com/Loyalsoldier/clash-rules)。

本项目基于 **MIT License** 开源。
