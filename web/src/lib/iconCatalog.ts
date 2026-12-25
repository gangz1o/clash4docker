export interface FlagOption {
  code: string;
  label: string;
  keywords: string;
}

export interface IconCategoryOption {
  id: string;
  label: string;
  keywords: string;
}

export type ParsedCustomIcon =
  | { kind: 'flag'; code: string }
  | { kind: 'cat'; id: string }
  | { kind: 'emoji'; value: string }
  | { kind: 'url'; url: string };

export const FLAG_OPTIONS: FlagOption[] = [
  { code: 'hk', label: '香港', keywords: 'hk hong kong xianggang' },
  { code: 'tw', label: '台湾', keywords: 'tw taiwan taipei' },
  { code: 'mo', label: '澳门', keywords: 'mo macau macao' },
  { code: 'jp', label: '日本', keywords: 'jp japan tokyo osaka riben' },
  { code: 'sg', label: '新加坡', keywords: 'sg sgp singapore xinjiapo' },
  { code: 'us', label: '美国', keywords: 'us usa united states america meiguo lax sjc sea' },
  { code: 'kr', label: '韩国', keywords: 'kr korea seoul hanguo' },
  { code: 'gb', label: '英国', keywords: 'gb uk britain england london yingguo' },
  { code: 'de', label: '德国', keywords: 'de germany frankfurt berlin deguo' },
  { code: 'fr', label: '法国', keywords: 'fr france paris faguo' },
  { code: 'nl', label: '荷兰', keywords: 'nl netherlands amsterdam helan' },
  { code: 'eu', label: '欧盟 / 欧洲', keywords: 'eu europe ouzhou' },
  { code: 'cn', label: '中国', keywords: 'cn china zhongguo huiguo' },
  { code: 'ca', label: '加拿大', keywords: 'ca canada toronto vancouver jianada' },
  { code: 'au', label: '澳大利亚', keywords: 'au australia sydney aozhou' },
  { code: 'ru', label: '俄罗斯', keywords: 'ru russia moscow eluosi' },
  { code: 'in', label: '印度', keywords: 'in india mumbai yindu' },
  { code: 'tr', label: '土耳其', keywords: 'tr turkey istanbul tuerqi' },
  { code: 'my', label: '马来西亚', keywords: 'my malaysia malaixiya' },
  { code: 'th', label: '泰国', keywords: 'th thailand bangkok taiguo' },
  { code: 'vn', label: '越南', keywords: 'vn vietnam yuenan' },
  { code: 'ph', label: '菲律宾', keywords: 'ph philippines feilvbin' },
  { code: 'id', label: '印尼', keywords: 'id indonesia yinni' },
  { code: 'ae', label: '阿联酋', keywords: 'ae uae dubai alianqiu dibai' },
  { code: 'ch', label: '瑞士', keywords: 'ch switzerland zurich ruishi' },
  { code: 'se', label: '瑞典', keywords: 'se sweden stockholm ruidian' },
  { code: 'no', label: '挪威', keywords: 'no norway oslo nuowei' },
  { code: 'fi', label: '芬兰', keywords: 'fi finland helsinki fenlan' },
  { code: 'dk', label: '丹麦', keywords: 'dk denmark danmai' },
  { code: 'ie', label: '爱尔兰', keywords: 'ie ireland dublin aierlan' },
  { code: 'it', label: '意大利', keywords: 'it italy milan rome yidali' },
  { code: 'es', label: '西班牙', keywords: 'es spain madrid xibanya' },
  { code: 'pt', label: '葡萄牙', keywords: 'pt portugal lisbon putaoya' },
  { code: 'pl', label: '波兰', keywords: 'pl poland warsaw bolan' },
  { code: 'at', label: '奥地利', keywords: 'at austria vienna aodili' },
  { code: 'be', label: '比利时', keywords: 'be belgium brussels bilishi' },
  { code: 'cz', label: '捷克', keywords: 'cz czech prague jieke' },
  { code: 'lu', label: '卢森堡', keywords: 'lu luxembourg lusenbao' },
  { code: 'ua', label: '乌克兰', keywords: 'ua ukraine kyiv wukelan' },
  { code: 'il', label: '以色列', keywords: 'il israel yiselie' },
  { code: 'sa', label: '沙特', keywords: 'sa saudi shate' },
  { code: 'ar', label: '阿根廷', keywords: 'ar argentina agenting' },
  { code: 'br', label: '巴西', keywords: 'br brazil baxi' },
  { code: 'mx', label: '墨西哥', keywords: 'mx mexico moxige' },
  { code: 'cl', label: '智利', keywords: 'cl chile zhili' },
  { code: 'co', label: '哥伦比亚', keywords: 'co colombia gelunbiya' },
  { code: 'nz', label: '新西兰', keywords: 'nz new zealand xinxilan' },
  { code: 'za', label: '南非', keywords: 'za south africa nanfei' },
  { code: 'eg', label: '埃及', keywords: 'eg egypt aiji' },
  { code: 'ng', label: '尼日利亚', keywords: 'ng nigeria niriliya' },
  { code: 'pk', label: '巴基斯坦', keywords: 'pk pakistan bajisitan' },
  { code: 'kz', label: '哈萨克斯坦', keywords: 'kz kazakhstan hasakesitan' },
  { code: 'gr', label: '希腊', keywords: 'gr greece xila' },
  { code: 'hu', label: '匈牙利', keywords: 'hu hungary xiongyali' },
  { code: 'ro', label: '罗马尼亚', keywords: 'ro romania luomaniya' },
  { code: 'bg', label: '保加利亚', keywords: 'bg bulgaria baojialiya' },
  { code: 'is', label: '冰岛', keywords: 'is iceland bingdao' },
  { code: 'cy', label: '塞浦路斯', keywords: 'cy cyprus saipulusi' },
  { code: 'ee', label: '爱沙尼亚', keywords: 'ee estonia aishaniya' },
  { code: 'lt', label: '立陶宛', keywords: 'lt lithuania litaowan' },
  { code: 'lv', label: '拉脱维亚', keywords: 'lv latvia latuoweiya' },
  { code: 'sk', label: '斯洛伐克', keywords: 'sk slovakia siluofake' },
  { code: 'si', label: '斯洛文尼亚', keywords: 'si slovenia siluowenniya' },
  { code: 'hr', label: '克罗地亚', keywords: 'hr croatia keluodiya' },
  { code: 'rs', label: '塞尔维亚', keywords: 'rs serbia saierweiya' },
];

export const ICON_CATEGORY_OPTIONS: IconCategoryOption[] = [
  { id: 'select', label: '节点选择', keywords: 'select proxy layers 手动 选择 分组' },
  { id: 'auto', label: '自动优选', keywords: 'auto urltest zap fast 自动 测速 闪电' },
  { id: 'fallback', label: '故障转移', keywords: 'fallback shield 主备 容灾 故障' },
  { id: 'balance', label: '负载均衡', keywords: 'balance scale 均衡 负载' },
  { id: 'direct', label: '全球直连', keywords: 'direct globe 国内 直连 地球' },
  { id: 'reject', label: '广告拦截', keywords: 'reject block ad 拦截 拒绝 广告' },
  { id: 'ai', label: 'AI 专线', keywords: 'ai sparkles chatgpt claude gemini openai 人工智能' },
  { id: 'home', label: '住宅家宽', keywords: 'home residential 家宽 住宅 家庭' },
  { id: 'rocket', label: '高速专线', keywords: 'rocket iplc iepl 专线 火箭 加速' },
  { id: 'server', label: '节点服务器', keywords: 'server vps node 服务器 节点' },
  { id: 'cloud', label: '云节点', keywords: 'cloud aws gcp azure 云' },
  { id: 'apple', label: 'Apple', keywords: 'apple icloud ios mac 苹果' },
  { id: 'microsoft', label: 'Microsoft', keywords: 'microsoft office windows 微软' },
  { id: 'google', label: 'Google', keywords: 'google search 谷歌' },
  { id: 'youtube', label: 'YouTube', keywords: 'youtube play video 油管 视频' },
  { id: 'media', label: '流媒体', keywords: 'media tv netflix disney spotify 影音 媒体' },
  { id: 'telegram', label: 'Telegram', keywords: 'telegram send tg 电报' },
  { id: 'social', label: '社交媒体', keywords: 'social chat discord twitter 社交' },
  { id: 'game', label: '游戏加速', keywords: 'game steam ps xbox 游戏' },
  { id: 'dev', label: '开发工具', keywords: 'dev github docker code 开发 代码' },
  { id: 'final', label: '兜底规则', keywords: 'final match compass 漏网之鱼 兜底' },
  { id: 'wifi', label: '无线网络', keywords: 'wifi network 网络 信号' },
  { id: 'lock', label: '安全加密', keywords: 'lock security vpn 安全 加密' },
  { id: 'star', label: '收藏精选', keywords: 'star favorite 精选 收藏 常用' },
];

export const EMOJI_OPTIONS = [
  '🚀', '⚡', '🐱', '🌸', '🔥', '💎', '🌏', '🛡️',
  '🎯', '🏠', '🤖', '🎬', '🎵', '🎮', '💻', '☁️',
  '🔒', '⭐', '🌈', '🦊', '🐼', '🐉', '🍀', '🍑',
];

export function parseCustomIcon(raw?: string): ParsedCustomIcon | null {
  if (!raw) return null;
  const trimmed = raw.trim();
  if (trimmed.startsWith('flag:')) {
    const code = trimmed.slice(5).toLowerCase();
    return /^[a-z]{2}$/.test(code) ? { kind: 'flag', code } : null;
  }
  if (trimmed.startsWith('cat:')) {
    const id = trimmed.slice(4).toLowerCase();
    return id ? { kind: 'cat', id } : null;
  }
  if (trimmed.startsWith('emoji:')) {
    const value = trimmed.slice(6).trim();
    return value ? { kind: 'emoji', value } : null;
  }
  if (trimmed.startsWith('url:')) {
    const url = trimmed.slice(4).trim();
    return /^https?:\/\/.+/.test(url) ? { kind: 'url', url } : null;
  }
  return null;
}
