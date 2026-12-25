<div align="center">
  <img src="./web/public/icon-512.png" alt="glash Logo" width="96" height="96" />
  <h1>Clash for Docker（glash v3）</h1>
  <p>面向 Docker / NAS / 居家服务器的 <b>Mihomo 一体化代理控制中心</b><br/>内置 Go 控制面（<code>glashd</code>）· 全新自研极简 Web 控制台 · 官方 <a href="https://github.com/MetaCubeX/mihomo">Mihomo</a> 内核</p>
  <p>
    <a href="https://github.com/gangz1o/clash4docker/stargazers"><img src="https://img.shields.io/github/stars/gangz1o/clash4docker?style=for-the-badge" alt="GitHub Stars" /></a>
    <a href="https://github.com/gangz1o/clash4docker/forks"><img src="https://img.shields.io/github/forks/gangz1o/clash4docker?style=for-the-badge" alt="GitHub Forks" /></a>
    <a href="https://github.com/gangz1o/clash4docker/issues"><img src="https://img.shields.io/github/issues/gangz1o/clash4docker?style=for-the-badge" alt="GitHub Issues" /></a>
    <a href="https://hub.docker.com/r/gangz1o/glash"><img src="https://img.shields.io/docker/pulls/gangz1o/glash?style=for-the-badge" alt="Docker Pulls" /></a>
  </p>
</div>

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

`glash v3` 将原来的 Shell 启动包装彻底升级为 **Go 控制面（`glashd`）+ 全新自研专属 UI（`glash Console`）+ 官方 Mihomo 内核** 的一体化架构：无需再在 `docker-compose.yml` 中堆叠十几个环境变量，也不再需要外置面板和手动填写后端地址；几乎所有配置都能在 Web 控制台里可视化持久化修改，并在每次变更前自动执行 `mihomo -t` 原生校验、生成历史快照、热加载生效及失败自动回滚。

快速导航：[核心功能](#核心功能) · [极速开始](#极速开始零环境变量) · [使用代理](#使用代理) · [环境变量](#环境变量) · [TUN 模式](#tun-模式与网络边界) · [从 v2 升级](#从-v2-平滑升级) · [运维命令](#常用运维命令) · [常见问题（Q&A）](#常见问题与故障排查qa) · [开发与构建](#本地开发与验证)

---

## 核心功能

| 模块 | 能力一览 |
| --- | --- |
| **零环境变量开箱** | 空目录启动不报错、不重启循环；打开 `:9090` 自动进入初始化向导，同源反代免填后端地址与 Secret，彻底消除 HTTPS 下的 Mixed Content 问题。 |
| **运行概览与网络诊断** | 实时上下行吞吐曲线、流量构成占比、多站连通性并发测试、**代理/直连双栈出口 IP 对比与 IPv6 泄露评估**、**出口 IP 纯净度/机房风险按需检测**、DNS 诊断、快捷代理地址复制与容器权限自检。 |
| **实时控制与内核升级** | 左侧悬浮栏（支持 `Cmd/Ctrl + B` 展开收起）集成 **代理总开关**（关代理不断控制台）、**TUN 快捷开关**、**Mihomo 内核在线检测与一键升级**（下载校验 + `mihomo -t` 试跑 + 失败自动回滚）、模式切换与浅/深色主题。 |
| **代理、编排与智能选路** | 支持策略组视图（含 Smart 组）、全部节点视图与 **延迟 + IP 风控智能选路**（均衡/风控优先/延迟优先/自定义权重，支持内置 IP 纯净度与可选 `ping0.cc`，通过独立隔离通道探测零干扰业务组，带滞回阈值、冷却防抖、高风控熔断与重启恢复）；**页面内直接增删改任意节点与策略组**，覆写层持久化落盘、订阅更新不丢失。 |
| **多订阅与智能补全** | 管理多个远程订阅与本地 YAML 自由切换，自动解析 `Subscription-Userinfo` 流量与到期时间；**原生兼容 Sub-Store 纯节点列表（`proxies:`-only）**，自动补全端口、策略组与国内/局域网基础分流；独立配置 5 段 Cron、下载通道和 User-Agent；自动留存最近 **10 份配置快照** 一键回滚。 |
| **开源规则库与规则检索** | 内置 **MetaCubeX 官方 `.mrs`（2,300+）**、**blackmatrix7 全量应用库（660+）**、**Loyalsoldier 经典集** 与自定义 URL 引入，支持同步 GitHub 全量索引、引入前在线预览（`.mrs` 自动拉同名 `.list`）、一键绑定策略组；支持**跨全部本地规则集穿透检索**（含二进制 `.mrs` 自动解码）；支持可视化置顶规则（内置 PT 直连模板）与 YAML Merge 深度覆写。 |
| **Smart 内核镜像变体** | 除标准官方镜像（`:latest`）外，原生提供 **Smart 内核镜像（`:smart` / `:<version>-smart`）**：集成 `vernesong/mihomo` Smart 内核 + 预打包 `LightGBM Model.bin`，默认采用 `amd64-compatible`（兼容 Ivy Bridge 等无 AVX2 CPU）+ `arm64` + `armv7`，支持 `type: smart` 与 Smart 频道在线更新。 |
| **连接、日志与运维** | WebSocket 实时连接表（搜索、暂停、单条/全部断开、详情抽屉）；双视角日志（Mihomo 内核实时日志 + `glashd` 控制面审计日志）；持久化设置中心（基础/端口/多账号认证/DNS/TUN/密钥/远端 Mihomo 后端）；GeoData 一键/定时更新、控制面配置 JSON 备份与迁移。 |
| **平滑兼容 v2** | 继续沿用 `/root/.config/mihomo` 挂载路径、支持 `:ro` 只读单文件挂载、首次升级自动导入旧版环境变量、保留 `/app/hooks.d` 与 `/app/update_sub.sh` 兼容入口；支持 `linux/amd64`、`linux/arm64`、`linux/arm/v7`。 |

---

## 开始之前：选择部署模式

| 使用场景 | 推荐模式 | 卷挂载方式 | 是否需要 `host` 网络 |
| --- | --- | --- | --- |
| 绝大多数用户（机场订阅 / Sub-Store / Web 可视化管理） | **v3 托管模式（默认）** | 可写目录 `./config:/root/.config/mihomo` | 否 |
| 自己全权维护完整 `config.yaml`，不希望容器写任何文件 | **只读单文件模式** | `./config.yaml:/root/.config/mihomo/config.yaml:ro` | 否 |
| 其他容器或局域网设备手动填写 HTTP / SOCKS5 代理 | 以上任一模式 | 均可 | 否 |
| 希望作为 NAS / Linux 宿主机或局域网透明代理网关（旁路由） | **TUN + host 网络** | 可写目录 | 是（需 `network_mode: host` + 系统路由/转发） |

---

## 极速开始（零环境变量）

### 镜像标签选择（官方内核 / Smart 内核 · Docker Hub & GHCR 双源同步）

| 镜像标签（Docker Hub / GHCR） | 内核来源 | 架构与特性 |
| --- | --- | --- |
| `gangz1o/glash:latest` / `ghcr.io/gangz1o/glash:latest` | 官方 `MetaCubeX/mihomo` | `linux/amd64`（`amd64-compatible`）、`linux/arm64`、`linux/arm/v7` |
| `gangz1o/glash:smart` / `ghcr.io/gangz1o/glash:smart` | `vernesong/mihomo` Smart 内核 + 预置 `Model.bin` | 同上三架构，默认 `amd64-compatible` 兼容无 AVX2 老 CPU；启动自动部署 LightGBM `Model.bin`，支持 `type: smart` 与 Smart 频道在线更新 |

> 如需使用 Smart 内核，只需将 compose 中的 `image:` 改为 `gangz1o/glash:smart`（或国内拉取更稳的 `ghcr.io/gangz1o/glash:smart`）即可；如需自行构建 `v1`/`v2`/`v3` 指令集镜像，可在构建时指定 `--build-arg MIHOMO_VARIANT=smart --build-arg MIHOMO_AMD64_LEVEL=v3`。

### 方式一：Docker Compose（推荐 · 全平台零报错首启）

创建 `docker-compose.yml`（仓库内已提供同款 [`docker-compose.yml`](./docker-compose.yml)）：

```yaml
services:
  glash:
    image: gangz1o/glash:latest
    # 国内可切换为：image: ghcr.io/gangz1o/glash:latest
    container_name: glash
    restart: unless-stopped
    stop_grace_period: 15s
    ports:
      - '7890:7890' # HTTP 代理
      - '7891:7891' # SOCKS5 代理
      - '7892:7892' # Mixed 混合代理 (HTTP + SOCKS5)
      - '9090:9090' # glash Console 控制台 & Mihomo 兼容 API
    volumes:
      - ./config:/root/.config/mihomo
    environment:
      - TZ=Asia/Shanghai
    # 默认不强绑 /dev/net/tun，确保群晖 DSM / QNAP / 无特权 LXC 零报错开箱启动。
    # 如需作为 NAS / Linux 旁路由透明网关（TUN + host 网络），请直接使用 docker-compose.gateway.yml。
    logging:
      driver: 'json-file'
      options:
        max-size: '10m'
        max-file: '3'
```

启动服务：

```bash
docker compose up -d
docker logs -f glash
```

### 方式二：Docker Run

```bash
docker run -d \
  --name glash \
  --restart unless-stopped \
  --stop-timeout 15 \
  --log-opt max-size=10m \
  --log-opt max-file=3 \
  -p 7890:7890 \
  -p 7891:7891 \
  -p 7892:7892 \
  -p 9090:9090 \
  -v /path/to/config:/root/.config/mihomo \
  -e TZ=Asia/Shanghai \
  gangz1o/glash:latest
```

> 如需在 `docker run` 下启用 TUN，附加 `--cap-add NET_ADMIN --cap-add NET_RAW --device /dev/net/tun:/dev/net/tun`（旁路由透明网关还需改用 `--network host` 并移除 `-p`）。

### 方式三：透明网关 / 旁路由模板（NAS / Linux / OpenWrt）

仓库已内置开箱即用的 [`docker-compose.gateway.yml`](./docker-compose.gateway.yml)（已预设 `network_mode: host`、`cap_add: [NET_ADMIN, NET_RAW]`、`/dev/net/tun` 与 `stop_grace_period: 15s`）：

```bash
# 1. 在宿主机开启内核 IP 转发（持久化请写入 /etc/sysctl.d/99-glash-gateway.conf）
sudo sysctl -w net.ipv4.ip_forward=1
sudo sysctl -w net.ipv6.conf.all.forwarding=1

# 2. 启动旁路由透明网关容器
docker compose -f docker-compose.gateway.yml up -d
```

> 若宿主机 53 端口已被 `systemd-resolved` / `dnsmasq` / `AdGuardHome` 占用，请保持 Mihomo DNS 监听在默认 `:1053` 并配合 TUN `dns-hijack`；Web 控制台「概览」页也会自动检测网络模式、IP 转发、nftables、53 端口双栈占用（自动排除 Mihomo 自身）并给出排查提示。

### 打开 Web 控制台完成初始化

在浏览器访问：

```text
http://<宿主机或 NAS IP>:9090
```

> 兼容旧版入口 `http://<宿主机或 NAS IP>:9090/ui/`；同源访问**无需手动输入后端地址**。

首次进入将自动显示 **初始化向导**：
1. 选择 **远程订阅链接**（完整 Mihomo 订阅或 Sub-Store 纯节点列表均可）或 **粘贴本地 YAML**；
2. 可选设置自动更新周期、访问密钥（Secret）及默认代理端口；
3. 点击 **「校验配置并启动服务」**，系统自动校验并拉起 Mihomo，直接进入主控制台。

---

## 本地只读配置模式

如果你习惯自己编辑完整的 `config.yaml` 并禁止容器修改该文件，只需单文件只读挂载（完整结构可参考 [`config.example.yaml`](./config.example.yaml)）：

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

`glashd` 会自动探测到只读挂载：
- 绝不尝试修改只读文件，自动通过 Mihomo 的 `-ext-ctl` 内部隔离启动内核；
- 自动读取 `config.yaml` 中的 `secret` 用作控制台登录和 API 鉴权；
- Web 控制台切换为 **只读观测模式**：节点切换、测速、出口检测、规则检索、实时连接和日志均可正常使用，落盘写操作自动隐藏。

---

## 使用代理

在「概览」页可以直接一键复制当前宿主机对应的代理地址和终端导出命令。

### 宿主机或局域网设备

在「设置 → 基础与端口」确认 `允许局域网连接 (allow-lan)` 已开启，然后填宿主机 / NAS IP：

```text
HTTP:   http://<宿主机IP>:7890
SOCKS5: socks5://<宿主机IP>:7891
Mixed:  <宿主机IP>:7892
```

使用 `curl` 快速验证：

```bash
curl -x http://192.168.1.10:7892 https://www.gstatic.com/generate_204
curl --proxy socks5h://192.168.1.10:7891 https://www.gstatic.com/generate_204
```

### 其他 Docker 容器

将两个容器加入同一个自定义 Docker 网络后，直接通过容器服务名访问（不要填 `127.0.0.1`）：

```yaml
environment:
  HTTP_PROXY: http://glash:7890
  HTTPS_PROXY: http://glash:7890
  ALL_PROXY: socks5h://glash:7891
```

### 代理端口认证

在 Web 控制台 **「设置 → 基础与端口 → 代理端口认证」** 中可直接可视化添加多组 `用户名:密码` 并立即热加载生效。

```bash
curl -x http://alice:password@192.168.1.10:7892 https://www.gstatic.com/generate_204
```

> 认证不等于传输加密，请勿将代理端口直接暴露到公网。

---

## 环境变量

### v3 常规运行环境变量

v3 中几乎所有业务选项均已迁入 Web 控制台持久化保存，日常部署通常**只需配置 `TZ`**；以下为可选的容器基础设施级变量：

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `TZ` | `Asia/Shanghai` | 容器时区，决定控制台定时任务（Cron）与日志时间 |
| `GLASH_LISTEN` | `:9090` | `glashd` 控制面与 Web UI 监听地址（默认 IPv4/IPv6 双栈）；`host` 模式下如需避开 9090 端口冲突可修改此值，内置 `HEALTHCHECK` 与 `update_sub.sh` 自动跟随 |
| `GLASH_START_TIMEOUT` | `25s` | Mihomo 启动探活就绪超时（支持 `30s` 或纯秒数 `30`），低功耗 ARM/机械盘 NAS 加载大规则集时可适当调大 |
| `GLASH_SETUP_TOKEN` | 空 | 可选的首次零配置初始化一次性保护口令（公网或不可信局域网部署推荐开启） |
| `SAFE_PATHS` | 空 | 追加传给 Mihomo 的安全路径（多个容器内路径用冒号 `:` 分隔），仅在配置引用了额外挂载目录时需要 |
| `CONFIG_DIR` / `MIHOMO_CONFIG_DIR` | `/root/.config/mihomo` | 配置文件与 `glash/` 控制面状态目录 |
| `GLASH_INTERNAL_CTL` | `127.0.0.1:19090` | 内部 Mihomo Controller 隔离监听地址，通常无需修改 |
| `HOOK_DIR` | `/app/hooks.d` | 兼容 v2 的订阅后自定义脚本目录 |

### v2 兼容与首次自动导入环境变量（已移至 Web 控制台）

以下旧版环境变量在 **从 v2 首次升级到 v3（尚未生成 `glash/settings.yaml`）** 时仍会被自动识别并导入持久化状态，导入完成后即可改由 Web 控制台接管，不再需要留在 `docker-compose.yml` 中：

| 旧版环境变量 | v3 Web 控制台对应位置 |
| --- | --- |
| `SUB_URL` / `SUB_CRON` / `SUB_USER_AGENT` / `DOWNLOAD_PROXY` | **订阅与配置源**（支持多订阅、独立 Cron、下载通道与流量到期展示） |
| `SECRET` | **设置 → 安全与远端**（控制台登录密码与 Bearer API 密钥） |
| `MODE` / `ALLOW_LAN` / `IPV6_ENABLED` / `FORCE_UNIFIED_DELAY_AND_TCP_CONCURRENT` | **设置 → 基础与端口** |
| `HTTP_PORT` / `SOCKS_PORT` / `MIXED_PORT` / `AUTHENTICATION` | **设置 → 基础与端口** |
| `DNS_OVERRIDE` | **设置 → DNS**（支持可视化编辑完整 DNS 策略） |
| `TUN_ENABLED` / `TUN_AUTO_REDIRECT` | **设置 → TUN 模式** & 侧边栏 TUN 快捷开关 |

---

## TUN 模式与网络边界

默认 [`docker-compose.yml`](./docker-compose.yml) 为了兼容群晖 DSM / QNAP / 无特权 LXC 做到 100% 零报错首启，默认注释了 `devices: /dev/net/tun`；如需启用 TUN 透明代理或旁路由网关，推荐使用 [`docker-compose.gateway.yml`](./docker-compose.gateway.yml)（或在原 compose 中取消 `cap_add`/`devices` 注释），打开 Web 控制台后即可：
- 在左侧悬浮栏一键开关 **TUN**；
- 在 **「设置 → TUN 模式」** 持久化配置 `stack`（`mixed` / `system` / `gvisor`）、`auto-route`、`auto-redirect`、`auto-detect-interface`、`strict-route` 和 `mtu`；
- 在 **「设置 → 基础与端口」** 中也可按需配置透明代理 `redir-port` / `tproxy-port`（常用 `7893` / `7894`）。

控制台会自动探测 `/dev/net/tun` 设备、`CAP_NET_ADMIN` / `CAP_NET_RAW` 能力、网络模式、宿主机 IPv4/IPv6 转发、nftables 及 53 端口双栈占用并给出针对性建议。

### Docker 网络边界说明

- **默认 `bridge` + `ports` 模式**：开启 TUN 只接管 `glash` 容器自身网络命名空间（例如其他容器通过 `--network container:glash` 共享其网络），不会自动接管宿主机或整个局域网。
- **`network_mode: host` 模式**：如需让 NAS / Linux 服务器充当局域网旁路由透明网关，请改用 `network_mode: host` 并删除 `ports`，同时按宿主机系统文档开启内核 IP 转发与相应路由/防火墙策略。
- **宿主机缺少 `/dev/net/tun`**：部分群晖旧版内核或无特权 LXC 容器未暴露 `/dev/net/tun`，启动时如遇设备不存在报错，直接注释 `docker-compose.yml` 中的 `devices` 段即可正常使用 HTTP/SOCKS5/Mixed 代理。
- **NAS 报 `auto redirect` / `netlink` 错误**：无需重建容器，直接在控制台 **「设置 → TUN 模式」** 关闭 `自动重定向 (auto-redirect)` 保存即可。

---

## 从 v2 平滑升级

老用户直接拉取新镜像重建容器即可，挂载卷路径与端口完全一致：

```bash
docker compose pull
docker compose up -d --force-recreate
```

1. **自动迁移**：首次启动检测到现有配置或旧版环境变量时，`glashd` 会自动将其导入到 `/root/.config/mihomo/glash/` 目录，并在原有配置基础上平稳启动。
2. **精简 Compose**：进入 `http://<宿主机IP>:9090` 确认设置、订阅与节点无误后，可以放心把 `docker-compose.yml` 里原来堆叠的 `SUB_URL`、`MODE`、`DNS_OVERRIDE` 等旧环境变量清理干净，只保留 `TZ`。
3. **脚本与 Hook 兼容**：原有 `/app/hooks.d` 可执行脚本与 `docker exec glash /app/update_sub.sh` 手动更新命令均保持兼容。

---

## 常用运维命令

```bash
# 查看容器运行与健康检查状态
docker ps --filter name=glash
docker inspect glash --format '{{.State.Status}} health={{if .State.Health}}{{.State.Health.Status}}{{end}} restart={{.RestartCount}} oom={{.State.OOMKilled}}'

# 查看主日志（含 glashd 控制面与 Mihomo 内核输出）
docker logs --tail=200 glash

# 手动触发当前激活订阅更新（也可直接在 Web 控制台点击「更新订阅」）
docker exec glash /app/update_sub.sh

# 查看控制面持久化文件（纯 YAML/JSON，可直接备份）
ls -la ./config/glash/

# 使用当前生效的 Mihomo 内核原生校验配置（优先使用在线升级后的 glash/bin/mihomo，回退内置 /app/mihomo）
docker exec glash sh -c 'BIN=/root/.config/mihomo/glash/bin/mihomo; [ -x "$BIN" ] || BIN=/app/mihomo; "$BIN" -t -d /root/.config/mihomo -f /root/.config/mihomo/config.yaml'

# 兼容接口探活（若设置了访问密钥，请附加 Authorization 请求头）
curl http://127.0.0.1:9090/version
curl -H 'Authorization: Bearer your-secret' http://127.0.0.1:9090/version
```

### 持久化目录结构（`/root/.config/mihomo`）

```text
/root/.config/mihomo/
├── config.yaml                  # 最终编译产物（供 Mihomo 加载）
├── geoip.metadb / geosite.dat / country.mmdb
├── Model.bin                    # Smart 镜像变体自动部署的 LightGBM 模型文件
└── glash/                       # v3 控制面专属数据（纯文件，兼容 NFS/SMB 挂载）
    ├── .session-key             # 持久化的控制台会话签名密钥（容器重启不掉登录态）
    ├── settings.yaml            # 持久化设置（基础、端口含 redir/tproxy、认证、DNS、TUN、Sniffer、通知、密钥、远端后端）
    ├── profiles.yaml            # 多订阅、复合配置与本地配置元信息
    ├── overrides.yaml           # 全局节点/策略组覆写、开源规则集绑定、自定义规则、YAML Merge
    ├── profile-overrides/       # 按单个配置隔离/合并的独立覆写层
    ├── autoswitch.yaml          # 延迟 + IP 风控智能选路策略、评分记录与已选节点持久化
    ├── proxy-icons.yaml         # 节点/策略组自定义图标映射
    ├── devices.yaml             # 局域网设备别名与独立分流绑定
    ├── profiles/                # 各订阅/本地配置原始 YAML
    ├── snapshots/               # 最近 10 份历史配置快照
    ├── bin/
    │   ├── mihomo               # 在线升级后的持久化 Mihomo 内核（优先于内置旧版本）
    │   └── meta.json            # 在线升级内核版本、变体与安装时间元信息
    └── logs/events.jsonl        # 控制面与订阅更新审计日志
```

---

## 常见问题与故障排查（Q&A）

### 1. 忘记控制台登录密码（`Secret`）怎么办？

无需删库重来。直接在宿主机挂载目录中编辑 `./config/glash/settings.yaml`，找到 `secret:` 这一行改为空字符串 `secret: ""`（或改成新密码），保存后重启容器即可：

```bash
docker restart glash
```

若是 `:ro` 只读单文件模式，直接修改挂载的 `config.yaml` 中的 `secret` 字段并重启容器。

### 2. 启动容器报错 `error gathering device information while adding custom device "/dev/net/tun"`

说明宿主机内核未加载 TUN 模块或容器环境（如部分群晖 DSM / 无特权 LXC）没有 `/dev/net/tun` 设备。若只需要常规 HTTP / SOCKS5 / Mixed 代理，删掉 `docker-compose.yml` 中的 `devices:`（以及可选的 `cap_add:`）后重建容器即可。

### 3. 在 Web 控制台修改了 HTTP / SOCKS5 / Mixed 端口，但外部连不上？

1. **Docker `bridge` 端口映射规则**：`ports` 右侧容器端口必须与 Mihomo 实际监听端口一致。例如把 Mixed 端口改成了 `17892`，就需要同步把 `ports` 改为 `'7892:17892'`（或 `'17892:17892'`）并重建容器；`network_mode: host` 模式下修改端口无需改映射。
2. 检查 **「设置 → 基础与端口」** 中是否已开启 `允许局域网连接 (allow-lan)`。
3. 检查宿主机防火墙是否放行对应端口。

### 4. 只填了一个 Sub-Store 纯节点列表订阅（不含策略组和规则），为什么也能直接用？

`glash v3` 内置了纯节点列表自动补全能力（`scaffold`）：当检测到订阅仅包含 `proxies:` 而缺少端口、`proxy-groups` 或 `rules` 时，会自动补齐代理端口、4 个基础策略组（`🚀 节点选择` / `♻️ 自动选择` / `🎯 全球直连` / `🐟 漏网之鱼`）以及国内/局域网基础分流规则。如果订阅本身已包含完整策略组和规则，则完全保留原配置不干涉。

### 5. 在页面里修改的节点、策略组或引入的开源规则集，订阅自动更新后会被覆盖吗？

**不会。** 所有在页面里做的节点/策略组增删改、开源规则集绑定、自定义置顶规则以及基础/DNS/TUN 设置都独立保存在 `glash/overrides.yaml` 与 `glash/settings.yaml` 中。每次定时更新订阅时，`glashd` 会先拉取最新原始订阅，再按管线重新叠加你的全部持久化修改、校验通过后热重载。

如果某条节点或策略组想退回订阅原值，打开对应的编辑抽屉点击 **「恢复默认」** 即可。

### 6. 在「开源规则库」同步 GitHub 索引，或在线升级 Mihomo 内核失败怎么办？

同步 GitHub 规则索引与在线下载 Mihomo Release 时，`glashd` 会**优先走当前运行中的本机 Mihomo 代理**，再回退直连。若拉取超时或失败：
1. 在「概览」页确认本机 Mihomo 正在运行，且代理节点能正常连通 GitHub（可点「刷新探测」查看连通性）；
2. 若当前节点所在出口 IP 触发了 GitHub API 匿名限流（`HTTP 403`），在「代理」页换一个其他地区的出口节点后重试即可；
3. 若持久化挂载卷启用了 `noexec` 选项，在线升级内核会自动回退处理并记录在「连接与日志 → 控制面与订阅日志」中。

### 7. qBittorrent / Transmission 等 PT/BT 流量怎么设置直连？

不需要再像 v2 一样手写 `awk` Hook 脚本：
1. 进入 **「规则与覆写 → 自定义置顶规则」**，可直接点 **「一键加入 PT 直连模板」**（自动置顶 6881 / 51413 端口直连），或直接按源 IP 添加一条 `SRC-IP-CIDR,<qB容器或设备IP>/32,DIRECT` 规则，保存即热重载生效；
2. 也可以在 **「开源规则库」** 中搜索 `PrivateTracker` 或 `applications` 一键引入并绑定 `DIRECT`。
3. 注意：PT 入站连接仍依赖路由器与宿主机端口映射，代理分流规则不能代替入站端口转发。

### 8. 点击侧边栏「关闭代理」后，为什么 9090 页面还能访问？

这是 v3 的核心设计优势：`glashd` 控制面与 Mihomo 数据面进程完全解耦。关闭代理会停止 Mihomo 进程（释放 `7890/7891/7892` 端口与 TUN 网卡），但控制面保持在线，你可以安心调整配置、查看日志与快照，随时再一键开启代理。

### 9. 使用 Nginx / Caddy 给控制台套 HTTPS 反向代理时，流量图或实时日志不动？

v3 采用同源架构，套 HTTPS 不会再出现 Mixed Content 报错，但「概览吞吐曲线」「实时连接」「内核日志」依赖 WebSocket，请确保反向代理放行了 WebSocket 升级头（Nginx 示例）：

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

### 10. 订阅下载失败、校验不通过会破坏正在运行的代理吗？

不会。所有配置变更与订阅更新都在临时候选文件中完成编译与 `mihomo -t` 原生校验；任意一步失败都会中止本次更新，当前可用配置与运行态不受影响；即便热加载阶段意外失败，也会自动恢复旧配置并执行补偿加载。你也可以随时在「订阅 → 历史快照」中手动一键回滚到最近 10 次任意版本。

### 11. 内存持续增长或容器被 OOM 杀掉如何排查？

先在控制台 **「连接与日志 → 实时连接」** 检查活跃连接数（常见诱因包括 BT/PT 连接泛滥或 TUN 路由回环），并执行以下宿主机命令收集信息：

```bash
docker stats --no-stream glash
docker inspect glash --format 'oom={{.State.OOMKilled}} exit={{.State.ExitCode}} restart={{.RestartCount}}'
docker logs --tail=300 glash
```

---

## 项目结构

```text
cmd/glashd/                 # Go 控制面进程入口
internal/
├── api/                    # HTTP/WS 控制面接口、鉴权、本机/远端 Mihomo 反代、静态资源 embed
├── app/                    # 启动引导、v2 自动迁移、内核在线升级、事务编排与快照回滚
├── audit/                  # 结构化控制面与订阅审计日志
├── autoswitch/             # 延迟 + 出口 IP 风控综合评分与防抖智能切换引擎
├── compiler/               # yaml.v3 AST 编译、纯节点自动补全、隔离探测通道、节点/策略组/规则集覆写、hooks.d 与 mihomo -t 校验
├── config/                 # 原子化 YAML 持久化存储与 v2 环境变量兼容解析
├── diagnostics/            # 容器权限、TUN、只读卷与 GeoData 自检
├── mihomo/                 # Mihomo 子进程托管器、内部 Controller 客户端与官方 Release 升级器
├── netprobe/               # 双栈出口 IP、IPv6 泄露评估、IP 纯净度与多站连通性探测
├── rulesets/               # 开源规则库索引、在线预览与本地/MRS 规则集穿透检索
├── scheduler/              # 内置 Cron 定时调度器
└── subscription/           # 订阅拉取与 Subscription-Userinfo 流量解析
web/                        # 全新自研工程化前端（React 19 + TypeScript + Vite + Tailwind CSS v4）
docs/assets/logo.svg        # glash 品牌 Logo
scripts/update_sub.sh       # 兼容 v2 的手动订阅更新触发脚本
tests/test_container.sh     # 多场景容器冒烟测试
```

---

## 本地开发与验证

```bash
# Go 控制面静态检查与单元测试
go vet ./...
go test -v ./...

# 前端类型检查、工程结构守卫（单文件行数与零跨模块耦合）及生产构建
pnpm --dir web install
pnpm --dir web check

# 构建 Docker 镜像并运行三场景容器冒烟测试
docker build -t clash4docker-local .
bash tests/test_container.sh clash4docker-local
```

多架构镜像支持 `linux/amd64`、`linux/arm64`、`linux/arm/v7`（前端与 Go 控制面在 `$BUILDPLATFORM` 原生交叉编译）。CI 门禁细节见 [`docs/ci.md`](./docs/ci.md)。

## 社区与贡献

欢迎提交 [Issue](https://github.com/gangz1o/clash4docker/issues) 或 Pull Request：
- 论坛：[linux.do](https://linux.do/)
- Mihomo 配置文档：[wiki.metacubex.one](https://wiki.metacubex.one/)

## Star History

[![Star History Chart](https://star-history.dera.page/svg?repos=gangz1o/clash4docker&type=date&legend=top-left)](https://star-history.dera.page/#gangz1o/clash4docker&type=date&legend=top-left)

## 致谢

- [Mihomo](https://github.com/MetaCubeX/mihomo)
- [MetaCubeX/meta-rules-dat](https://github.com/MetaCubeX/meta-rules-dat)
- [blackmatrix7/ios_rule_script](https://github.com/blackmatrix7/ios_rule_script)
- [Loyalsoldier/clash-rules](https://github.com/Loyalsoldier/clash-rules)

## License

MIT
