# AdGuard 去广告与 DNS 净化

无需额外安装第三方容器，一键在 Mihomo 内核层启用 **AdGuard DNS Filter** 去广告能力，兼容 Docker、NAS、OpenWrt（256MB 低内存设备推荐精简档）与华硕梅林。

## 核心亮点
- **DNS 层 0ms 极速拦截（`rcode://success`）**：透明网关 / 开启 Mihomo DNS 模式下，命中广告域名时在 DNS 解析阶段即返回空记录（NOERROR + NODATA），无需建连、App 不超时卡顿、手机更省电。
- **零断网安全护栏**：
  - 仅在配置本身已启用 Mihomo DNS 且具备有效上游 `nameserver` 时才注入 DNS 策略，否则自动安全降级为仅连接层 `REJECT`；
  - 仅对 `domain` 行为规则集注入 DNS 策略，严格避免 `classical` 规则集触发 `mihomo -t` 报错；
  - **白名单双层穿透**：填写的白名单域名会同时放行 DNS 解析与分流连接，绝不误杀。

## 三档拦截强度说明
- **精简防误杀 (`lite`)**：仅挂载 MetaCubeX 编译的二进制 `adguard.mrs`（源自 AdGuard DNS Filter），内存极省、误杀率极低。
- **标准推荐 (`standard`)**：`adguard.mrs` + **秋风 AWAvenue** 规则，针对国产 App 开屏广告与信息流广告效果显著。
- **强力拦截 (`strict`)**：标准 + `category-ads-all.mrs` 全量广告库 + `Privacy`（隐私追踪）+ `Hijacking`（运营商劫持）。
