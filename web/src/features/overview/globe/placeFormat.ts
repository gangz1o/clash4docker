const PLACE_ZH_MAP: Record<string, string> = {
  'hong kong': '香港',
  'hong kong sar': '香港',
  macao: '澳门',
  macau: '澳门',
  taiwan: '台湾',
  taipei: '台北',
  taichung: '台中',
  kaohsiung: '高雄',
  china: '中国',
  beijing: '北京',
  shanghai: '上海',
  guangzhou: '广州',
  shenzhen: '深圳',
  hangzhou: '杭州',
  nanjing: '南京',
  suzhou: '苏州',
  yangzhou: '扬州',
  wuxi: '无锡',
  ningbo: '宁波',
  chengdu: '成都',
  chongqing: '重庆',
  wuhan: '武汉',
  "xi'an": '西安',
  xian: '西安',
  tianjin: '天津',
  changsha: '长沙',
  zhengzhou: '郑州',
  qingdao: '青岛',
  jinan: '济南',
  xiamen: '厦门',
  fuzhou: '福州',
  hefei: '合肥',
  shenyang: '沈阳',
  dalian: '大连',
  harbin: '哈尔滨',
  kunming: '昆明',
  tokyo: '东京',
  osaka: '大阪',
  japan: '日本',
  seoul: '首尔',
  'south korea': '韩国',
  singapore: '新加坡',
  'united states': '美国',
  'los angeles': '洛杉矶',
  'san jose': '圣何塞',
  'san francisco': '旧金山',
  'santa clara': '圣克拉拉',
  'mountain view': '山景城',
  'palo alto': '帕洛阿尔托',
  cupertino: '库比蒂诺',
  seattle: '西雅图',
  'new york': '纽约',
  ashburn: '阿什本',
  dallas: '达拉斯',
  chicago: '芝加哥',
  miami: '迈阿密',
  phoenix: '凤凰城',
  portland: '波特兰',
  boardman: '俄勒冈',
  virginia: '弗吉尼亚',
  california: '加州',
  london: '伦敦',
  'united kingdom': '英国',
  frankfurt: '法兰克福',
  germany: '德国',
  amsterdam: '阿姆斯特丹',
  netherlands: '荷兰',
  paris: '巴黎',
  france: '法国',
  zurich: '苏黎世',
  switzerland: '瑞士',
  stockholm: '斯德哥尔摩',
  dublin: '都柏林',
  milan: '米兰',
  madrid: '马德里',
  warsaw: '华沙',
  sydney: '悉尼',
  melbourne: '墨尔本',
  australia: '澳大利亚',
  toronto: '多伦多',
  vancouver: '温哥华',
  canada: '加拿大',
  moscow: '莫斯科',
  russia: '俄罗斯',
  mumbai: '孟买',
  india: '印度',
  dubai: '迪拜',
  bangkok: '曼谷',
  'kuala lumpur': '吉隆坡',
  jakarta: '雅加达',
  'ho chi minh city': '胡志明市',
  manila: '马尼拉',
  istanbul: '伊斯坦布尔',
  'sao paulo': '圣保罗',
  '美国硅谷': '硅谷',
};

const COUNTRY_ZH_FALLBACK: Record<string, string> = {
  CN: '中国', HK: '香港', TW: '台湾', MO: '澳门', JP: '日本', KR: '韩国',
  SG: '新加坡', US: '美国', CA: '加拿大', GB: '英国', DE: '德国', FR: '法国',
  NL: '荷兰', AU: '澳大利亚', NZ: '新西兰', IN: '印度', RU: '俄罗斯',
  BR: '巴西', MY: '马来西亚', TH: '泰国', VN: '越南', PH: '菲律宾', ID: '印尼',
  AE: '阿联酋', TR: '土耳其', CH: '瑞士', SE: '瑞典', IE: '爱尔兰', IT: '意大利',
  ES: '西班牙', PL: '波兰', EU: '欧洲',
};

export function localizePlaceName(raw?: string, countryCode?: string): string {
  const s = (raw || '').trim();
  if (!s) {
    const cc = (countryCode || '').trim().toUpperCase();
    return COUNTRY_ZH_FALLBACK[cc] || cc || '';
  }
  const lower = s.toLowerCase();
  if (PLACE_ZH_MAP[lower]) return PLACE_ZH_MAP[lower];
  if (PLACE_ZH_MAP[s]) return PLACE_ZH_MAP[s];
  // Normalize Chinese city names with trailing 市 (e.g. 扬州市 -> 扬州)
  if (/^[\u4e00-\u9fa5]{2,4}市$/.test(s)) return s.slice(0, -1);
  return s;
}

/**
 * Compact 2–5 character place name for tight map pills and header chips
 * (e.g. "阿姆斯特丹 · Telegram" -> "阿姆斯特丹", "美国硅谷" -> "硅谷").
 */
export function shortPlaceName(label: string, countryCode?: string): string {
  const head = (label || '').split(/\s*·\s*/)[0].trim().replace(/\s*出口$/, '');
  const norm = localizePlaceName(head, countryCode);
  return norm.length > 8 ? `${norm.slice(0, 7)}…` : norm;
}

/** Strip native OS regional-indicator flag emojis (e.g. 🇭🇰) from proxy node names. */
export function stripFlagEmojis(text: string): string {
  return text.replace(/[\u{1F1E6}-\u{1F1FF}]{2}\s*/gu, '').trim();
}
