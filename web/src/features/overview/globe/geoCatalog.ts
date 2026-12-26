import { AIRPORT_CODE_MAP, ISO_CODE_RE, REGION_RULES } from '@/lib/flagRules';

export interface GeoCoord {
  lat: number;
  lon: number;
  label: string;
  code?: string;
}

export const COUNTRY_GEO: Record<string, GeoCoord> = {
  CN: { lat: 35.86, lon: 104.19, label: '中国', code: 'cn' },
  HK: { lat: 22.32, lon: 114.17, label: '香港', code: 'hk' },
  TW: { lat: 25.03, lon: 121.56, label: '台湾', code: 'tw' },
  MO: { lat: 22.2, lon: 113.54, label: '澳门', code: 'mo' },
  JP: { lat: 35.68, lon: 139.69, label: '东京', code: 'jp' },
  KR: { lat: 37.57, lon: 126.98, label: '首尔', code: 'kr' },
  SG: { lat: 1.35, lon: 103.82, label: '新加坡', code: 'sg' },
  US: { lat: 37.39, lon: -122.08, label: '美国硅谷', code: 'us' },
  CA: { lat: 43.65, lon: -79.38, label: '多伦多', code: 'ca' },
  GB: { lat: 51.51, lon: -0.13, label: '伦敦', code: 'gb' },
  DE: { lat: 50.11, lon: 8.68, label: '法兰克福', code: 'de' },
  FR: { lat: 48.86, lon: 2.35, label: '巴黎', code: 'fr' },
  NL: { lat: 52.37, lon: 4.9, label: '阿姆斯特丹', code: 'nl' },
  EU: { lat: 50.11, lon: 8.68, label: '欧洲', code: 'eu' },
  AU: { lat: -33.87, lon: 151.21, label: '悉尼', code: 'au' },
  NZ: { lat: -36.85, lon: 174.76, label: '奥克兰', code: 'nz' },
  IN: { lat: 19.08, lon: 72.88, label: '孟买', code: 'in' },
  RU: { lat: 55.76, lon: 37.62, label: '莫斯科', code: 'ru' },
  BR: { lat: -23.55, lon: -46.63, label: '圣保罗', code: 'br' },
  AR: { lat: -34.6, lon: -58.38, label: '布宜诺斯艾利斯', code: 'ar' },
  MY: { lat: 3.14, lon: 101.69, label: '吉隆坡', code: 'my' },
  TH: { lat: 13.76, lon: 100.5, label: '曼谷', code: 'th' },
  VN: { lat: 10.82, lon: 106.63, label: '胡志明市', code: 'vn' },
  PH: { lat: 14.6, lon: 120.98, label: '马尼拉', code: 'ph' },
  ID: { lat: -6.21, lon: 106.85, label: '雅加达', code: 'id' },
  AE: { lat: 25.2, lon: 55.27, label: '迪拜', code: 'ae' },
  TR: { lat: 41.01, lon: 28.98, label: '伊斯坦布尔', code: 'tr' },
  CH: { lat: 47.37, lon: 8.54, label: '苏黎世', code: 'ch' },
  SE: { lat: 59.33, lon: 18.07, label: '斯德哥尔摩', code: 'se' },
  NO: { lat: 59.91, lon: 10.75, label: '奥斯陆', code: 'no' },
  FI: { lat: 60.17, lon: 24.94, label: '赫尔辛基', code: 'fi' },
  IE: { lat: 53.35, lon: -6.26, label: '都柏林', code: 'ie' },
  IT: { lat: 45.46, lon: 9.19, label: '米兰', code: 'it' },
  ES: { lat: 40.42, lon: -3.7, label: '马德里', code: 'es' },
  PL: { lat: 52.23, lon: 21.01, label: '华沙', code: 'pl' },
  UA: { lat: 50.45, lon: 30.52, label: '基辅', code: 'ua' },
  IL: { lat: 32.09, lon: 34.78, label: '特拉维夫', code: 'il' },
  ZA: { lat: -26.2, lon: 28.05, label: '约翰内斯堡', code: 'za' },
  MX: { lat: 19.43, lon: -99.13, label: '墨西哥城', code: 'mx' },
  CL: { lat: -33.45, lon: -70.67, label: '圣地亚哥', code: 'cl' },
  IS: { lat: 64.15, lon: -21.94, label: '雷克雅未克', code: 'is' },
};

const CITY_PATTERNS: [RegExp, GeoCoord][] = [
  [/洛杉矶|\blax\b|los\s*angeles/i, { lat: 34.05, lon: -118.24, label: '洛杉矶', code: 'us' }],
  [/圣何塞|硅谷|\bsjc\b|san\s*jose|silicon/i, { lat: 37.34, lon: -121.89, label: '圣何塞', code: 'us' }],
  [/旧金山|\bsfo\b|san\s*francisco/i, { lat: 37.77, lon: -122.42, label: '旧金山', code: 'us' }],
  [/西雅图|\bsea\b|seattle/i, { lat: 47.61, lon: -122.33, label: '西雅图', code: 'us' }],
  [/纽约|美东|\bnyc\b|\bewr\b|new\s*york/i, { lat: 40.71, lon: -74.01, label: '纽约', code: 'us' }],
  [/阿什本|华盛顿|ashburn|virginia/i, { lat: 39.04, lon: -77.49, label: '阿什本', code: 'us' }],
  [/达拉斯|dallas|\bdfw\b/i, { lat: 32.78, lon: -96.8, label: '达拉斯', code: 'us' }],
  [/芝加哥|chicago|\bord\b/i, { lat: 41.88, lon: -87.63, label: '芝加哥', code: 'us' }],
  [/迈阿密|miami|\bmia\b/i, { lat: 25.76, lon: -80.19, label: '迈阿密', code: 'us' }],
  [/大阪|\bkix\b|osaka/i, { lat: 34.69, lon: 135.5, label: '大阪', code: 'jp' }],
  [/东京|東京|\btyo\b|\bnrt\b|tokyo/i, { lat: 35.68, lon: 139.69, label: '东京', code: 'jp' }],
  [/首尔|首爾|\bicn\b|seoul/i, { lat: 37.57, lon: 126.98, label: '首尔', code: 'kr' }],
  [/台北|臺北|\btpe\b|taipei/i, { lat: 25.03, lon: 121.56, label: '台北', code: 'tw' }],
  [/香港|\bhkg\b|hong\s*kong/i, { lat: 22.32, lon: 114.17, label: '香港', code: 'hk' }],
  [/新加坡|狮城|\bsin\b|\bsgp\b|singapore/i, { lat: 1.35, lon: 103.82, label: '新加坡', code: 'sg' }],
  [/法兰克福|\bfra\b|frankfurt/i, { lat: 50.11, lon: 8.68, label: '法兰克福', code: 'de' }],
  [/伦敦|\blhr\b|london/i, { lat: 51.51, lon: -0.13, label: '伦敦', code: 'gb' }],
  [/阿姆斯特丹|\bams\b|amsterdam/i, { lat: 52.37, lon: 4.9, label: '阿姆斯特丹', code: 'nl' }],
  [/巴黎|\bcdg\b|paris/i, { lat: 48.86, lon: 2.35, label: '巴黎', code: 'fr' }],
  [/悉尼|\bsyd\b|sydney/i, { lat: -33.87, lon: 151.21, label: '悉尼', code: 'au' }],
  [/温哥华|vancouver/i, { lat: 49.28, lon: -123.12, label: '温哥华', code: 'ca' }],
  [/多伦多|toronto/i, { lat: 43.65, lon: -79.38, label: '多伦多', code: 'ca' }],
  [/北京|beijing/i, { lat: 39.9, lon: 116.41, label: '北京', code: 'cn' }],
  [/上海|shanghai/i, { lat: 31.23, lon: 121.47, label: '上海', code: 'cn' }],
  [/广州|guangzhou/i, { lat: 23.13, lon: 113.26, label: '广州', code: 'cn' }],
  [/深圳|shenzhen/i, { lat: 22.54, lon: 114.06, label: '深圳', code: 'cn' }],
  [/杭州|hangzhou/i, { lat: 30.27, lon: 120.16, label: '杭州', code: 'cn' }],
  [/成都|chengdu/i, { lat: 30.57, lon: 104.07, label: '成都', code: 'cn' }],
  [/南京|nanjing/i, { lat: 32.06, lon: 118.8, label: '南京', code: 'cn' }],
  [/武汉|wuhan/i, { lat: 30.59, lon: 114.31, label: '武汉', code: 'cn' }],
  [/西安|xi'?an/i, { lat: 34.34, lon: 108.94, label: '西安', code: 'cn' }],
  [/重庆|chongqing/i, { lat: 29.56, lon: 106.55, label: '重庆', code: 'cn' }],
];

const HOST_GEO_RULES: [RegExp, GeoCoord][] = [
  [/(^|\.)(openai|chatgpt|oaistatic|oaiusercontent)\.com$/i, { lat: 37.77, lon: -122.42, label: '旧金山 · OpenAI', code: 'us' }],
  [/(^|\.)(anthropic|claude)\.(com|ai)$/i, { lat: 37.77, lon: -122.42, label: '旧金山 · Claude', code: 'us' }],
  [/(^|\.)(github|githubusercontent|githubassets)\.com$/i, { lat: 39.04, lon: -77.49, label: '美东 · GitHub', code: 'us' }],
  [/(^|\.)(google|googleapis|gstatic|googlevideo|youtube|ytimg|ggpht|gmail|gemini)\.(com|co|dev)$/i, { lat: 37.42, lon: -122.08, label: '山景城 · Google', code: 'us' }],
  [/(^|\.)(cloudflare|cloudflareinsights|workers|pages)\.(com|dev|net)$/i, { lat: 37.77, lon: -122.42, label: '边缘 · Cloudflare', code: 'us' }],
  [/(^|\.)(apple|icloud|cdn-apple|mzstatic)\.com$/i, { lat: 37.33, lon: -122.03, label: '库比蒂诺 · Apple', code: 'us' }],
  [/(^|\.)(microsoft|live|office|bing|msedge|azure|windows|xbox)\.(com|net)$/i, { lat: 47.64, lon: -122.13, label: '西雅图 · Microsoft', code: 'us' }],
  [/(^|\.)(amazonaws|aws|cloudfront|twitch)\.com$/i, { lat: 39.04, lon: -77.49, label: '美东 · AWS', code: 'us' }],
  [/(^|\.)(telegram|t\.me|telegra\.ph|tdesktop)\.(org|me|ph)$/i, { lat: 52.37, lon: 4.9, label: '阿姆斯特丹 · Telegram', code: 'nl' }],
  [/(^|\.)(x\.com|twitter\.com|twimg\.com|t\.co)$/i, { lat: 32.78, lon: -96.8, label: '达拉斯 · X', code: 'us' }],
  [/(^|\.)(discord|discordapp)\.(com|gg|net)$/i, { lat: 37.77, lon: -122.42, label: '旧金山 · Discord', code: 'us' }],
  [/(^|\.)(netflix|nflxvideo|nflxso|nflximg)\.(com|net)$/i, { lat: 37.26, lon: -121.96, label: '美西 · Netflix', code: 'us' }],
  [/(^|\.)(spotify|scdn)\.(com|co)$/i, { lat: 59.33, lon: 18.07, label: '斯德哥尔摩 · Spotify', code: 'se' }],
  [/(^|\.)(docker|npmjs|vercel|supabase|stripe|cursor|linear)\.(com|io|org|app|sh)$/i, { lat: 37.77, lon: -122.42, label: '美西 · 云服务', code: 'us' }],
  [/(^|\.)(facebook|instagram|whatsapp|fbcdn|meta)\.(com|net)$/i, { lat: 37.48, lon: -122.15, label: '门洛帕克 · Meta', code: 'us' }],
  [/(^|\.)(reddit|redd\.it|redditstatic|redditmedia)\.(com|it)$/i, { lat: 37.77, lon: -122.42, label: '旧金山 · Reddit', code: 'us' }],
  [/(^|\.)(bilibili|bilivideo|hdslb|biliapi)\.(com|net|tv)$/i, { lat: 31.23, lon: 121.47, label: '上海 · Bilibili', code: 'cn' }],
  [/(^|\.)(baidu|bdstatic|bcebos)\.com$/i, { lat: 39.9, lon: 116.41, label: '北京 · 百度', code: 'cn' }],
  [/(^|\.)(qq|weixin|wechat|tencent|gtimg|qcloud|myqcloud)\.com$/i, { lat: 22.54, lon: 114.06, label: '深圳 · 腾讯', code: 'cn' }],
  [/(^|\.)(aliyun|alicdn|alibaba|taobao|tmall|alipay|dingtalk|163|netease)\.(com|cn)$/i, { lat: 30.27, lon: 120.16, label: '杭州 · 华东云', code: 'cn' }],
  [/(^|\.)(bytedance|douyin|toutiao|feishu|volces|jd|zhihu|weibo|xiaomi|mi\.com)\.(com|cn)$/i, { lat: 39.9, lon: 116.41, label: '北京 · 国内服务', code: 'cn' }],
  [/(^|\.)(pixiv|nicovideo|dmm|rakuten|yahoo\.co\.jp|line\.me)\.(net|jp|me|com)$/i, { lat: 35.68, lon: 139.69, label: '东京 · 日本服务', code: 'jp' }],
];

export const ORIGIN_PRESETS: GeoCoord[] = [
  { lat: 31.23, lon: 121.47, label: '上海', code: 'cn' },
  { lat: 39.9, lon: 116.41, label: '北京', code: 'cn' },
  { lat: 22.54, lon: 114.06, label: '深圳', code: 'cn' },
  { lat: 30.27, lon: 120.16, label: '杭州', code: 'cn' },
  { lat: 23.13, lon: 113.26, label: '广州', code: 'cn' },
  { lat: 30.57, lon: 104.07, label: '成都', code: 'cn' },
  { lat: 22.32, lon: 114.17, label: '香港', code: 'hk' },
  { lat: 25.03, lon: 121.56, label: '台北', code: 'tw' },
  { lat: 35.68, lon: 139.69, label: '东京', code: 'jp' },
  { lat: 1.35, lon: 103.82, label: '新加坡', code: 'sg' },
  { lat: 37.39, lon: -122.08, label: '硅谷', code: 'us' },
  { lat: 51.51, lon: -0.13, label: '伦敦', code: 'gb' },
];

export function resolveCountryCoord(code?: string): GeoCoord | null {
  if (!code) return null;
  const up = code.trim().toUpperCase();
  const mapped = up === 'UK' ? 'GB' : up;
  return COUNTRY_GEO[mapped] ?? null;
}

export function resolveNodeNameCoord(name: string): GeoCoord | null {
  if (!name) return null;
  for (const [re, coord] of CITY_PATTERNS) {
    if (re.test(name)) return coord;
  }
  for (const [code, re] of REGION_RULES) {
    if (re.test(name)) {
      const c = resolveCountryCoord(code);
      if (c) return c;
    }
  }
  const isoMatch = name.match(ISO_CODE_RE);
  if (isoMatch) {
    const token = isoMatch[1].toUpperCase();
    const mapped = AIRPORT_CODE_MAP[token] ?? token;
    const c = resolveCountryCoord(mapped);
    if (c) return c;
  }
  return null;
}

export function resolveHostCoord(host?: string, rule?: string, rulePayload?: string): GeoCoord | null {
  const clean = (host || '').trim().toLowerCase().replace(/\.$/, '');
  if (clean) {
    for (const [re, coord] of HOST_GEO_RULES) {
      if (re.test(clean)) return coord;
    }
    const tld = clean.split('.').pop() || '';
    if (tld.length === 2 && tld !== 'io' && tld !== 'ai' && tld !== 'co' && tld !== 'me' && tld !== 'tv' && tld !== 'gg') {
      const c = resolveCountryCoord(tld);
      if (c) return { ...c, label: `${c.label} · ${clean}` };
    }
  }
  if (rule && /geoip/i.test(rule) && rulePayload) {
    const c = resolveCountryCoord(rulePayload);
    if (c) return c;
  }
  return null;
}

export function inferBrowserOrigin(): GeoCoord {
  try {
    const tz = Intl.DateTimeFormat().resolvedOptions().timeZone || '';
    const map: Record<string, GeoCoord> = {
      'Asia/Shanghai': ORIGIN_PRESETS[0],
      'Asia/Chongqing': { lat: 29.56, lon: 106.55, label: '重庆', code: 'cn' },
      'Asia/Hong_Kong': ORIGIN_PRESETS[6],
      'Asia/Taipei': ORIGIN_PRESETS[7],
      'Asia/Tokyo': ORIGIN_PRESETS[8],
      'Asia/Singapore': ORIGIN_PRESETS[9],
      'Asia/Seoul': COUNTRY_GEO.KR,
      'America/Los_Angeles': { lat: 34.05, lon: -118.24, label: '洛杉矶', code: 'us' },
      'America/New_York': { lat: 40.71, lon: -74.01, label: '纽约', code: 'us' },
      'Europe/London': ORIGIN_PRESETS[11],
      'Europe/Berlin': COUNTRY_GEO.DE,
    };
    if (map[tz]) return map[tz];
  } catch {
    // ignore
  }
  return ORIGIN_PRESETS[0];
}
