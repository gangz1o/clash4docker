# glash v3.2 首发全渠道宣发稿包

> 使用说明：以下按不同社区的受众习惯与审核风格拆分为 6 份可直接复制发布的版本。发布前建议准备 **3~4 张高清截图**（① 浅/深色概览仪表盘 + 宿主机网络体检；② 延迟+IP风控自动选路评分表；③ 排障实验室 DNS+规则模拟；④ 局域网设备流量排行与一键分流），转化率会翻倍。

---

## 一、Linux.do 首发主帖（核心转化阵地 · 主打 AI 防风控 + 飞牛/群晖零门槛 + 高颜值）

### 备选标题（任选其一）
1. **【开源自荐】给 NAS / Linux 做了个一体化 Mihomo 客户端 glash：零 YAML 开箱、自动按「延迟+IP风控」选节点防 AI 降智、多机场融合、局域网设备分流**
2. **告别手搓 config.yaml 和在线订阅转换！开源自研 NAS / Linux 终极 Mihomo 控制中心 glash v3.2 发布（Docker + 原生 Linux 双形态）**

### 正文模板

大家好！折腾 NAS（飞牛 / 群晖 / Unraid）和 Linux 居家服务器这么久，我一直有个执念：**为什么桌面端有很好用的 Clash 客户端，OpenWrt 有 OpenClash，而 Docker / NAS / 无头 Linux 上大家却还在手改 `config.yaml` + 套第三方在线订阅转换 + 祈祷半夜别断网？**

于是我用 **Go 单二进制控制面（`glashd`）+ 自研高颜值 Web 控制台 + Mihomo 内核** 从零重做了 **`glash`**（开源项目 `gangz1o/clash4docker`），刚刚完成了架构级重磅更新，把能想到的 NAS/Linux 痛点一次性全部打穿，分享给大家试用和拍砖！

> GitHub 仓库：`https://github.com/gangz1o/clash4docker`  
> Docker Hub：`gangz1o/glash:latest`（官方内核） / `gangz1o/glash:smart`（Smart LightGBM 内核）  
> GHCR（国内拉取更稳）：`ghcr.io/gangz1o/glash:latest` / `ghcr.io/gangz1o/glash:smart`

（此处放 2~3 张控制台实拍截图）

### 几个我觉得真正能解决痛点的核心特性

1. **零业务环境变量，30 秒浏览器向导开箱**
   - `docker-compose.yml` 里除了 `TZ=Asia/Shanghai` 什么业务变量都不用配，打开 `:9090` 粘贴订阅或链接直接跑。
   - **所有设置与规则持久化落盘**：在页面里改节点、策略组、DNS、TUN、Sniffer、开源规则集，**机场定时更新订阅时会自动重新编译叠加，永远不会被覆盖**。每次变更前都自动跑 `mihomo -t` 预校验 + 自动留存 10 份历史快照，热加载失败秒级自动回滚，绝不改炸断网。

2. **专治 AI 降智/封号：独家「延迟 + 出口 IP 风控纯净度」自动选路**
   - 普通 `url-test` 只看延迟，经常切到万人骑的高风控机房 IP，Claude / ChatGPT / Gemini 动不动弹验证或降智。
   - `glash` 内置了**完全隔离的探测通道（`__glash_probe__`）**，在不影响业务连接的前提下，对 Top-K 低延迟节点做「延迟 + IP 纯净度/风控值（支持内置纯净度与 `ping0.cc`，自动按同落地 IP 去重防限流）」综合打分，带滞回防抖、冷却时间、高风控熔断和重启自动恢复。
   - 同时直接提供 **Smart 内核镜像（`:smart`）**，预置 `Model.bin`，支持面板内一键调优与更新模型。

3. **多机场融合 + 本地离线分享链接解析（零第三方隐私泄露）**
   - 手里好几个机场 + 自建落地节点？直接新建一个 **「多源融合配置」**，勾选上游订阅即可自动去重节点名、生成分源策略组。
   - 支持直接粘贴 `vless://`、`vmess://`、`trojan://`、`ss://`、`hy2://`、`tuic://` 或 Base64 订阅，**纯本地解析转 Clash YAML**，再也不用把订阅链接发给来路不明的在线 Subconverter。
   - 支持 **Profile 级覆写隔离**，不同机场策略组名不同，切换时不再冲突报错。

4. **把 NAS / Linux 旁路由做成一等公民**
   - **宿主机深度体检**：自动识别 `host`/`bridge`、`ip_forward`、`nftables`、53 端口冲突并给出中文修复建议；内置开箱即用的旁路由模板 `docker-compose.gateway.yml`。
   - **TUN 防回环 + Sniffer 域名嗅探 + `/proxy.pac`**：可视化配置排除网段/接口防 Docker/Tailscale 回环；手机电脑不想装客户端直接填 `http://<NAS_IP>:9090/proxy.pac`。
   - **局域网设备流量排行 & 单设备分流**：持久化记录小时/日历史流量，一眼看到家里 Apple TV / PS5 / 手机 / PT 下载机用了多少流量，点一下就能备注名称并一键绑定直连或指定策略组（自动生成置顶 `SRC-IP-CIDR`）。

5. **7×24 无人值守：崩溃自愈 + 排障实验室 + 5 通道告警**
   - Mihomo 意外 OOM 崩溃会自动指数退避拉起（带熔断与 `stderr` 现场捕获），容器 `/healthz` 真实反映内核状态。
   - 内置 **DNS 查询实验室**（直观标出 Fake-IP）和 **规则命中模拟器**（穿透检测本地及缓存 `RULE-SET`），3 秒查清“为什么走慢了/命中哪条规则”。
   - 内置 **Telegram / Bark / 飞书 / 企业微信 / Webhook** 通知中心，内核崩溃、订阅拉取失败、流量超阈值、即将到期自动推消息。

### 30 秒体验（Docker Compose / 原生 Linux 皆可）

```yaml
services:
  glash:
    image: ghcr.io/gangz1o/glash:latest # Smart 内核换 :smart
    container_name: glash
    restart: unless-stopped
    stop_grace_period: 15s
    ports:
      - '7890:7890'
      - '7891:7891'
      - '7892:7892'
      - '9090:9090'
    volumes:
      - ./config:/root/.config/mihomo
    environment:
      - TZ=Asia/Shanghai
```

不想用 Docker 的纯 Linux 机器也准备了原生 systemd 一键安装脚本：`sudo bash scripts/install-linux.sh --variant official`（支持 `--mirror` 国内加速）。

项目完全 MIT 开源，支持 `amd64` / `arm64` / `armv7`。欢迎佬友们部署体验，任何 NAS 机型适配问题或新需求都欢迎直接回帖或提 Issue，觉得好用的话求颗 Star 支持一下！

---

## 二、V2EX（`/go/create`）工程与架构向首发帖

### 标题
`开源了一个面向 NAS / Linux 的一体化 Mihomo 控制面 glash：纯 Go 单二进制 + 声明式编译回滚 + 自愈守护 + IP 风控智能选路`

### 正文模板

在 HomeLab / NAS 上跑 Mihomo 时，传统方案要么是裸跑内核加外部静态面板（缺控制面，配置与订阅强耦合），要么是 Bash 脚本拼环境变量。为了做成真正省心的 7×24 基础设施，我写并重构了 **`glash`**（`https://github.com/gangz1o/clash4docker`）。

### 核心架构设计
1. **声明式配置编译管线**：`Profile（远程订阅 / 本地 YAML / 多源融合） + Settings + Scoped Overrides → yaml.v3 AST Compiler（支持 +key / key+ 列表增量合并） → mihomo -t 预检 → 快照留存 → 原子落盘 → 热重载失败自动回滚`。订阅周期刷新永远不会覆盖用户改过的端口、DNS、TUN、Sniffer 与自定义规则。
2. **进程隔离与自愈守护**：Mihomo Controller 仅绑定 `127.0.0.1:19090` 并使用随机内部密钥，由 `glashd` 统一同源反代与鉴权（持久化 HMAC 会话密钥 + IP 登录防爆破限流）。`Supervisor` 内置指数退避自动拉起、滑动窗口熔断、最近 80 行 `stderr` 环形缓冲捕获，以及真实的 `/healthz` 探活。
3. **细粒度并发与低功耗优化**：所有远程下载（订阅/GeoData/内核升级）均在无锁阶段配合单飞防重完成，仅在毫秒级落盘重载阶段持短锁；`Store` 落地 Write-Through 内存缓存与共享 `http.Transport` 连接池，压低 ARM NAS 磁盘与 CPU 开销。
4. **面向真实场景的实用能力**：
   - 隔离探测通道（`__glash_probe__`）的 **延迟 + IP 风控 Top-K 智能选路**（带同出口 IP 去重与重启恢复）；
   - **内置多源订阅融合** 与 **离线分享链接解析**（vless/vmess/trojan/ss/hy2/tuic/Base64）；
   - **宿主机透明网关深度体检**（网络模式 / ip_forward / nftables / 53 端口冲突）+ TUN 防回环 + Sniffer + `/proxy.pac`；
   - **增量历史流量与局域网设备管理**（单设备一键绑定 `SRC-IP-CIDR`）+ **DNS 查询与规则命中模拟器** + **5 通道告警推送**（Webhook/TG/Bark/飞书/企微）。

### 交付形态
- Docker 多架构镜像（`amd64` / `arm64` / `armv7`，提供 Official 与 Smart LightGBM 双变体，默认 `docker-compose.yml` 零环境变量开箱，旁路由另有 `docker-compose.gateway.yml`）；
- 原生 Linux `systemd` 一键安装脚本（`scripts/install-linux.sh`）。

全部代码 MIT 开源，前端 React 19 + TypeScript + Tailwind v4（单二进制 `embed`，按页分包，内置结构/Token 守卫），后端全量开启 `go test -race` CI 门禁。欢迎大家提架构意见和 PR！

---

## 三、NAS 玩家社区保姆级安利帖（飞牛OS 论坛 / 什么值得买 / 恩山 / Chiphell）

### 标题
`飞牛OS / 群晖 / Unraid 零折腾装 Clash 终极方案：一个容器搞定透明旁路由、多机场融合、Apple TV 独立分流和微信/飞书告警！`

### 正文结构（接地气、抄作业导向）

还在 NAS 里为了代理专门开个虚拟机装 OpenWrt？或者每次改个规则都要 SSH 进后台找 `config.yaml`，一不小心改错缩进全家断网？

今天安利一个专门给 **NAS / Linux** 打造的开源一体化 Mihomo 代理工具——**`glash`**，界面像 Apple 风格一样清爽，关键是**彻底告别折腾**：

1. **拷贝 15 行代码就能跑，不用配一堆环境变量**：群晖/飞牛默认零报错首启，浏览器打开 `http://你的NAS_IP:9090`，填上机场订阅链接（或者直接粘贴 `vless://`、`hy2://` 节点链接）30 秒直接通网。
2. **手机电脑免装客户端**：自带 `/proxy.pac` 自动代理地址，或者直接用仓库自带的 `docker-compose.gateway.yml` 一键变身全家旁路由（带宿主机网络一键体检，少什么配置直接用中文告诉你怎么修）。
3. **家里每台设备单独管**：新增「局域网设备与统计」，哪个电视、游戏机、下载机跑了多少流量清清楚楚。点一下 **qBittorrent / NAS 下载机 IP → 绑定 DIRECT**，PT 流量秒走直连；点一下 **Apple TV → 绑定流媒体策略组**，零代码搞定。
4. **AI 玩家福音**：后台自动帮你按「延迟 + IP 纯净度」选最优节点，不再动不动被 GPT/Claude 弹验证。
5. **出事主动发微信/飞书提醒你**：配置了企业微信/飞书/Bark/Telegram 通知后，订阅快到期、流量用超 85%、拉取失败都会第一时间推到你手机上；半夜内核万一崩了它自己也会自动拉起。

（附上「方式一标准 Compose」+「方式二旁路由 Compose」+「开启 `ip_forward` 一行命令」+ GitHub 开源地址 `https://github.com/gangz1o/clash4docker`）

---

## 四、B站 / 小红书 / 抖音 2.5 分钟短视频分镜脚本

### 爆款封面标题备选
- 《飞牛OS/群晖最强代理方案！30 秒零配置装完，连 AI 节点风控都帮你自动筛了》
- 《别再在 NAS 里装 OpenWrt 当旁路由了！这个开源神器颜值和功能直接封神》
- 《NAS 上最好用的开源 Clash 客户端！多机场融合 + 设备独立分流 + 自动防断网》

### 逐段分镜与口播（总时长 ~2 分 30 秒）

| 时间段 | 画面内容 | 口播核心台词 |
| --- | --- | --- |
| **0:00 - 0:18** | 对比画面：左边黑底白字 SSH 改 YAML 报错崩溃，右边切到 `glash` 丝滑浅/深色仪表盘 | “在群晖、飞牛或者 Linux 上装 Clash，你是不是还在 SSH 手改 YAML、担心订阅一更新规则全白改？或者每天因为机房 IP 风控被 Claude、ChatGPT 疯狂拦截？今天这个开源项目，直接把 NAS 上的代理体验拉到了天花板。” |
| **0:18 - 0:45** | 录屏：`docker-compose.yml` 仅留 `TZ` → `docker compose up -d` → 浏览器打开 `:9090` 向导粘贴链接启动 | “它叫 `glash`，一个 Go 单二进制容器，零业务环境变量就能启动。打开浏览器直接填订阅，甚至直接粘贴 `vless`、`hy2` 分享链接本地自动转换，根本不用找第三方在线转换网站，30 秒直接跑通。” |
| **0:45 - 1:15** | 录屏演示：**智能选路** 评分表（延迟 + 风险分 + 住宅/机房标签）+ **Smart 内核** | “最绝的是它内置了「延迟 + IP 风控纯净度」自动选路，走独立隔离通道探测，完全不影响你正在刷的视频和对话，后台自动把高风控节点筛掉，稳稳守住 AI 账号。还原生提供了 Smart 内核镜像，一键在线升级内核。” |
| **1:15 - 1:48** | 录屏演示：**概览宿主机体检** → **TUN 防回环 & Sniffer** → **局域网设备排行** 一键绑定 Apple TV / qB | “针对 NAS 旁路由，它能直接给你做宿主机体检，自带 `/proxy.pac` 自动代理、TUN 防回环和 Sniffer 域名嗅探。更爽的是局域网设备视图：家里哪台设备跑了多少流量一目了然，点一下就能让下载机走直连、Apple TV 走专线。” |
| **1:48 - 2:15** | 录屏演示：**排障实验室（DNS 查询 + 规则模拟）** → **多源融合配置** → **通知告警设置（飞书/Bark 测试发送）** | “平时排障直接用内置的 DNS 和规则命中模拟器，3 秒看清走哪条规则；多个机场还能一键融合，不同订阅覆写完全隔离；再加上崩溃自动拉起、10 份快照随时回滚，流量快用完还能推飞书、企微和 Bark 提醒你。” |
| **2:15 - 2:30** | GitHub 仓库页 + Docker & Linux 一键安装命令叠字 | “项目完全开源免费，ARM 和 x86 全架构支持，Docker 和纯 Linux systemd 都能装。仓库地址和一键模板我都放简介/评论区了，觉得好用的话点个赞和 Star 支持一下！” |

---

## 五、海外社区英文宣发稿（Reddit `r/selfhosted` / `r/homelab` & Hacker News `Show HN`）

### Title
`Show HN / Selfhosted: glash – An all-in-one Mihomo (Clash.Meta) control plane & transparent gateway for NAS and Linux (single Go binary, zero-env boot, self-healing)`

### Body

Hi everyone,

Running Mihomo (Clash.Meta) on a headless Linux box or NAS usually means maintaining raw `config.yaml` files over SSH, wiring up external cron scripts for subscriptions, losing manual overrides on every refresh, and hoping the process doesn't silently OOM overnight.

I built **glash** (`https://github.com/gangz1o/clash4docker`) — a self-contained Go control plane (`glashd`) with an embedded React console that turns Mihomo into a resilient, zero-env appliance for Docker and native Linux.

**Key highlights:**
- **Zero-env bootstrap & declarative compile pipeline:** Start with an empty directory and finish setup in the browser (`:9090`). All settings, DNS, TUN, Sniffer, custom rules, and rule-sets compile cleanly over upstream profiles with `mihomo -t` pre-validation, 10 rolling snapshots, and automatic rollback on reload failure.
- **Self-healing supervision:** Exponential-backoff auto-restart with crash-loop circuit breaking, recent `stderr` ring-buffer capture, and a real `/healthz` probe.
- **Transparent gateway & LAN client visibility:** Host network diagnostics (`host`/`bridge`, `ip_forward`, `nftables`, port 53 checks), TUN route/interface exclusions, built-in `/proxy.pac`, persistent hourly/daily traffic telemetry, and per-LAN-IP aliases with one-click `SRC-IP-CIDR` routing.
- **Multi-source fusion & local URI parser:** Merge multiple subscriptions into one profile with collision-free naming, isolate overrides per profile, and convert `vless/vmess/trojan/ss/hy2/tuic` links or Base64 lists locally without third-party converters.
- **Latency + Egress IP Risk Auto-Switch:** Isolated loopback probe channel scores Top-K low-latency nodes by both RTT and egress IP risk/purity with hysteresis and cooldown.
- **Built-in Diagnostics Lab & 5-channel Alerting:** Live `/dns/query` inspector, rule-match simulator (including cached `RULE-SET`s), and alerts via Webhook / Telegram / Bark / WeCom / Feishu.

Available as multi-arch Docker images (`amd64` / `arm64` / `armv7`, Official & Smart LightGBM variants) and a native Linux `systemd` installer (`scripts/install-linux.sh`).

MIT licensed — feedback, NAS edge-case reports, and PRs are very welcome!

---

## 六、GitHub Release Notes 模板（发布 `v3.2.0` 直接使用）

```markdown
## 🚀 glash v3.2.0 — NAS / Linux 全能透明网关与自愈底座重磅升级

### 🛡️ 架构与稳定性加固
- **Mihomo 崩溃自愈守护**：新增指数退避自动拉起、5 分钟 5 次崩溃熔断保护与最近 80 行 `stderr` 环形缓冲现场留存，重启/重载后自动恢复智能选路节点。
- **真实健康检查 `/healthz`**：内置 `glashd --healthcheck`（自动跟随 `GLASH_LISTEN`），容器健康状态真实反映核心可用性。
- **应用层拆解与无锁 I/O**：拆解控制面服务并彻底分离远程下载与配置重载临界区，消除大文件下载阻塞面板交互。
- **高性能与安全增强**：存储层落地 Write-Through 内存缓存，反代复用共享 HTTP 连接池；持久化会话签名密钥（升级容器不掉登录）、新增 IP 登录防爆破限流（429）与可选 `GLASH_SETUP_TOKEN` 首次引导口令。
- **完整 v2 可迁移备份**：备份导出自动包含本地/缓存 Profile YAML、隔离覆写、自定义图标与设备别名，向下兼容旧版导入。

### 🌐 NAS 透明代理、排障与无人值守运维
- **宿主机网络深度体检**：自动识别 `host`/`bridge`、`ip_forward`、`nftables`、53 端口占用并给出修复建议；新增开箱旁路由模板 `docker-compose.gateway.yml`。
- **TUN 防回环 + Sniffer 嗅探 + Smart 调优**：支持 `route-exclude-address`、`exclude-interface`、`device`、`redir-port`/`tproxy-port`、可视化 `sniffer` 配置、Smart 策略组参数注入与 `Model.bin` 独立更新。
- **局域网设备管理 & 历史流量统计**：按连接增量采样并持久化小时/日流量及源 IP/节点/规则 Top 排行；支持设备别名与一键绑定 `SRC-IP-CIDR` 分流；内置 `/proxy.pac` 自动代理服务。
- **排障实验室**：规则页新增 **实时 DNS 查询**（标出 Fake-IP）与 **规则命中模拟器**（穿透检测 `RULE-SET`）。
- **5 通道通知告警中心**：支持 Webhook / Telegram / Bark / 企业微信 / 飞书，覆盖内核崩溃、订阅失败、自动切换、到期预警与流量阈值提醒。

### 🧩 多源融合、本地解析与全形态交付
- **多订阅融合编排**：支持新建多源融合配置，自动防重名聚合节点并生成分源策略组。
- **内置全协议分享链接解析**：直接导入 Base64 订阅及 `vless`/`vmess`/`trojan`/`ss`/`hy2`/`tuic` 链接，本地转 Clash YAML。
- **Profile 级覆写隔离 & 增量合并**：支持 `global` / `isolated` / `merged` 覆写模式，高级 YAML 覆写支持 `+<key>` / `<key>+` 列表增量合并。
- **智能选路优化**：风控探测升级为 Top-K 低延迟剪枝 + 同出口 IP 去重缓存，大机场评分提速数倍。
- **原生 Linux Systemd 支持**：新增 `scripts/install-linux.sh` 与 `packaging/systemd/glashd.service`，支持无 Docker 纯 Linux 裸机部署。
```
