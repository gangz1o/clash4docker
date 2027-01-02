# 游戏与主机联机分流加速

零网络权限纯编译插件，解决 **游戏下载浪费机场流量** 与 **联机延迟高 / NAT 异常** 的矛盾。

## 核心特性
- **下载直连优先级置顶**：`GameDownloadCN`、`steam@cn` 与 `category-games@cn` 规则集始终排在各平台代理规则之前，默认走 `DIRECT` 直连满速下载。
- **8 大平台 `.mrs` 规则集**：按需勾选 Steam、Epic、PlayStation、Xbox、Nintendo、EA、Ubisoft、Blizzard。
- **主机整机加速**：填写 PS5 / Xbox / Switch 局域网 IP（建议先在路由器绑定静态 DHCP），整机流量自动路由至游戏组。
- **低延迟优化**：批量开启节点 UDP、自动生成「⚡ 游戏自动低延迟」`url-test` 子组，并支持可选拦截 `UDP/443 (QUIC)`。

## 使用提示
- 如同时启用 `region-auto-routing`，请将本插件排在其**下方**。
- 零网络与存储权限，编译期纯离线执行。
