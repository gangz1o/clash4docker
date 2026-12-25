package rulesets

type SourceMeta struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Repo        string `json:"repo"`
	Branch      string `json:"branch"`
	Description string `json:"description"`
}

type Entry struct {
	ID          string `json:"id"`
	Source      string `json:"source"`
	Name        string `json:"name"`
	Title       string `json:"title"`
	Category    string `json:"category"`
	Behavior    string `json:"behavior"` // domain | ipcidr | classical
	Format      string `json:"format"`   // mrs | yaml | text
	URL         string `json:"url"`
	PreviewURL  string `json:"previewUrl,omitempty"`
	Description string `json:"description,omitempty"`
	Suggested   string `json:"suggestedTarget,omitempty"`
}

func Sources() []SourceMeta {
	return []SourceMeta{
		{
			ID:          "curated",
			Name:        "精选推荐",
			Repo:        "MetaCubeX / blackmatrix7 / Loyalsoldier",
			Branch:      "curated",
			Description: "高频常用服务精选，内置离线秒开，支持直接预览与一键引入",
		},
		{
			ID:          "metacubex",
			Name:        "MetaCubeX 官方 (.mrs)",
			Repo:        "MetaCubeX/meta-rules-dat",
			Branch:      "meta",
			Description: "Mihomo 官方二进制 MRS 规则集（GeoSite + GeoIP），加载极快、内存极省",
		},
		{
			ID:          "blackmatrix7",
			Name:        "blackmatrix7 应用库",
			Repo:        "blackmatrix7/ios_rule_script",
			Branch:      "master",
			Description: "社区最全 Classical 应用与流媒体分流库，覆盖数百个常见 App 与网站",
		},
		{
			ID:          "loyalsoldier",
			Name:        "Loyalsoldier 经典集",
			Repo:        "Loyalsoldier/clash-rules",
			Branch:      "release",
			Description: "经典精简高准确度分流规则集（直连、代理、去广告、苹果、谷歌、GFW 等）",
		},
	}
}

func metaSite(slug, title, category, desc, target string) Entry {
	base := "https://raw.githubusercontent.com/MetaCubeX/meta-rules-dat/meta/geo/geosite/" + slug
	return Entry{
		ID:          "metacubex-site-" + slug,
		Source:      "metacubex",
		Name:        "mcx_" + slug,
		Title:       title,
		Category:    category,
		Behavior:    "domain",
		Format:      "mrs",
		URL:         base + ".mrs",
		PreviewURL:  base + ".list",
		Description: desc,
		Suggested:   target,
	}
}

func metaIP(slug, title, category, desc, target string) Entry {
	base := "https://raw.githubusercontent.com/MetaCubeX/meta-rules-dat/meta/geo/geoip/" + slug
	return Entry{
		ID:          "metacubex-ip-" + slug,
		Source:      "metacubex",
		Name:        "mcx_ip_" + slug,
		Title:       title,
		Category:    category,
		Behavior:    "ipcidr",
		Format:      "mrs",
		URL:         base + ".mrs",
		PreviewURL:  base + ".list",
		Description: desc,
		Suggested:   target,
	}
}

func bm7(dir, title, category, desc, target string) Entry {
	u := "https://raw.githubusercontent.com/blackmatrix7/ios_rule_script/master/rule/Clash/" + dir + "/" + dir + ".yaml"
	return Entry{
		ID:          "bm7-" + dir,
		Source:      "blackmatrix7",
		Name:        "bm7_" + dir,
		Title:       title,
		Category:    category,
		Behavior:    "classical",
		Format:      "yaml",
		URL:         u,
		PreviewURL:  u,
		Description: desc,
		Suggested:   target,
	}
}

func loyal(slug, title, category, behavior, desc, target string) Entry {
	u := "https://raw.githubusercontent.com/Loyalsoldier/clash-rules/release/" + slug + ".txt"
	return Entry{
		ID:          "loyal-" + slug,
		Source:      "loyalsoldier",
		Name:        "ls_" + slug,
		Title:       title,
		Category:    category,
		Behavior:    behavior,
		Format:      "yaml",
		URL:         u,
		PreviewURL:  u,
		Description: desc,
		Suggested:   target,
	}
}

// CuratedCatalog returns the built-in instant catalog of high-value rule sets.
func CuratedCatalog() []Entry {
	return []Entry{
		// AI 服务
		metaSite("openai", "OpenAI / ChatGPT", "AI 服务", "ChatGPT、OpenAI API 及相关静态资源域名", "代理"),
		metaSite("anthropic", "Claude / Anthropic", "AI 服务", "Claude 网页版与 Anthropic API 域名", "代理"),
		metaSite("google-gemini", "Google Gemini", "AI 服务", "Gemini、AI Studio 与相关服务域名", "代理"),
		metaSite("category-ai-!cn", "海外 AI 集合 (!cn)", "AI 服务", "MetaCubeX 汇总的海外主流 AI 平台集合", "代理"),
		bm7("OpenAI", "OpenAI (blackmatrix7)", "AI 服务", "Classical 综合规则（含域名与部分 IP）", "代理"),
		bm7("Claude", "Claude (blackmatrix7)", "AI 服务", "Anthropic Claude 综合分流规则", "代理"),

		// 开发与科技
		metaSite("github", "GitHub", "开发与科技", "GitHub 仓库、Pages、Raw 与 Releases", "代理"),
		metaSite("docker", "Docker Hub", "开发与科技", "Docker 镜像仓库与 Registry 域名", "代理"),
		metaSite("google", "Google 全家桶", "开发与科技", "Google 搜索、Cloud、Fonts、Gstatic", "代理"),
		metaSite("microsoft", "Microsoft", "开发与科技", "微软服务、Azure、VSCode 更新等", "代理"),
		metaSite("apple-cn", "Apple 中国直连", "开发与科技", "苹果 App Store / CDN 国内直连优化", "DIRECT"),

		// 流媒体与娱乐
		metaSite("youtube", "YouTube", "流媒体", "YouTube 视频播放与 GoogleVideo", "代理"),
		metaSite("netflix", "Netflix", "流媒体", "Netflix 流媒体与测速节点", "代理"),
		metaSite("disney", "Disney+", "流媒体", "Disney+ 流媒体服务域名", "代理"),
		metaSite("spotify", "Spotify", "流媒体", "Spotify 音乐流媒体服务", "代理"),
		metaSite("tiktok", "TikTok", "流媒体", "国际版 TikTok 域名集合", "代理"),
		bm7("BiliBili", "哔哩哔哩 (Bilibili)", "流媒体", "B站主站、直播与国内 CDN", "DIRECT"),
		bm7("Emby", "Emby 常见服", "流媒体", "常见海外 Emby 媒体服务器规则", "代理"),

		// 通讯社交
		metaSite("telegram", "Telegram 域名", "通讯社交", "Telegram 官网与短链域名", "代理"),
		metaIP("telegram", "Telegram IP 段", "通讯社交", "Telegram DC 服务器 IP CIDR（推荐 no-resolve）", "代理"),
		metaSite("discord", "Discord", "通讯社交", "Discord 语音、文字与媒体域名", "代理"),
		metaSite("twitter", "X / Twitter", "通讯社交", "X (Twitter) 及 t.co 短链域名", "代理"),

		// 游戏与下载
		bm7("Steam", "Steam 商店与社区", "游戏", "Steam 商店、社区与创意工坊", "代理"),
		bm7("SteamCN", "Steam 中国下载直连", "游戏", "Steam 游戏本体下载 CDN 直连", "DIRECT"),
		bm7("GameDownloadCN", "主流游戏下载直连", "游戏", "Steam/Epic/育碧/暴雪等国内下载直连", "DIRECT"),
		bm7("PrivateTracker", "PT 站点与 Tracker", "下载与 PT", "常见 PT 站点分流规则", "DIRECT"),

		// 广告与隐私
		metaSite("category-ads-all", "全量广告拦截 (MRS)", "广告拦截", "MetaCubeX 聚合广告追踪域名库", "REJECT"),
		bm7("AdvertisingLite", "精简广告拦截 (bm7)", "广告拦截", "误杀率较低的精简去广告规则", "REJECT"),
		loyal("reject", "Loyalsoldier 广告拦截", "广告拦截", "domain", "经典高维护频率广告/恶意域名黑名单", "REJECT"),

		// 基础直连与代理
		metaSite("private", "局域网私有域名", "基础分流", "局域网设备、mDNS、本地路由器域名", "DIRECT"),
		metaSite("cn", "中国大陆域名 (MRS)", "基础分流", "MetaCubeX 官方国内直连域名全集", "DIRECT"),
		metaIP("cn", "中国大陆 IP (MRS)", "基础分流", "国内 IPv4/IPv6 网段直连（推荐 no-resolve）", "DIRECT"),
		metaSite("gfw", "GFW 代理名单 (MRS)", "基础分流", "常见海外被屏蔽网站域名集合", "代理"),
		loyal("direct", "Loyalsoldier 直连域名", "基础分流", "domain", "中国大陆常用直连域名列表", "DIRECT"),
		loyal("proxy", "Loyalsoldier 代理域名", "基础分流", "domain", "常见海外代理域名列表", "代理"),
		loyal("gfw", "Loyalsoldier GFW 列表", "基础分流", "domain", "经典 GFWList 转换的域名集合", "代理"),
		loyal("cncidr", "Loyalsoldier 国内 IP", "基础分流", "ipcidr", "中国大陆 IP 网段列表", "DIRECT"),
		loyal("lancidr", "Loyalsoldier 局域网 IP", "基础分流", "ipcidr", "局域网与保留 IP 网段列表", "DIRECT"),
		loyal("applications", "常见直连软件进程", "基础分流", "classical", "迅雷、qBittorrent 等下载工具直连规则", "DIRECT"),
	}
}
