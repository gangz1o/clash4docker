export type ProxyCategory =
  | 'direct'
  | 'reject'
  | 'auto'
  | 'fallback'
  | 'balance'
  | 'ai'
  | 'apple'
  | 'microsoft'
  | 'google'
  | 'youtube'
  | 'media'
  | 'telegram'
  | 'social'
  | 'game'
  | 'dev'
  | 'final'
  | 'select'
  | 'server';

export const FLAG_CODE_ALIASES: Record<string, string> = {
  uk: 'gb',
  ct: 'cn',
};

export const ISO_CODE_RE =
  /(?:^|[\s\-_|·/[\]()（）【】])(HK|HKG|TW|TPE|MO|JP|TYO|NRT|KIX|SG|SGP|SIN|US|USA|LAX|SJC|SFO|SEA|NYC|UK|GB|LHR|KR|ICN|DE|FRA|FR|NL|AMS|EU|CA|AU|RU|IN|TR|AR|BR|MY|TH|VN|PH|ID|AE|UAE|CH|SE|NO|FI|DK|IE|IT|ES|PT|PL|AT|BE|CZ|LU|UA|IL|SA|ZA|EG|NG|NZ|MX|CL|CO|PK|KZ|GR|HU|RO|BG|IS|CN)(?=$|[\s\-_|·/[\]()（）【】0-9])/i;

export const AIRPORT_CODE_MAP: Record<string, string> = {
  HKG: 'hk',
  TPE: 'tw',
  TYO: 'jp',
  NRT: 'jp',
  KIX: 'jp',
  SGP: 'sg',
  SIN: 'sg',
  USA: 'us',
  LAX: 'us',
  SJC: 'us',
  SFO: 'us',
  SEA: 'us',
  NYC: 'us',
  UK: 'gb',
  LHR: 'gb',
  ICN: 'kr',
  FRA: 'de',
  AMS: 'nl',
  UAE: 'ae',
};

export const REGION_RULES: [string, RegExp][] = [
  ['hk', /香港|港线|港直|港节点|hong\s*kong|\bhkg\b|hkbn|\bhkt\b|pccw/i],
  ['tw', /台湾|台灣|台北|台中|高雄|彰化|新北|taiwan|taipei|hinet/i],
  ['mo', /澳门|澳門|macau|macao/i],
  ['jp', /日本|东京|東京|大阪|名古屋|埼玉|冲绳|japan|tokyo|osaka|softbank|\biij\b/i],
  ['sg', /新加坡|狮城|獅城|坡县|singapore/i],
  [
    'us',
    /美国|美國|美西|美东|洛杉矶|圣何塞|硅谷|西雅图|纽约|芝加哥|达拉斯|凤凰城|迈阿密|拉斯维加斯|华盛顿|丹佛|亚特兰大|波特兰|阿什本|united\s*states|america|los\s*angeles|san\s*jose|silicon\s*valley|seattle|new\s*york|dallas|chicago|phoenix|miami|ashburn|megabox/i,
  ],
  ['kr', /韩国|韓國|首尔|首爾|釜山|春川|korea|seoul/i],
  ['gb', /英国|英國|伦敦|倫敦|曼彻斯特|britain|england|london|united\s*kingdom/i],
  ['de', /德国|德國|法兰克福|法蘭克福|纽伦堡|紐倫堡|柏林|慕尼黑|germany|frankfurt|nuremberg|berlin|munich/i],
  ['fr', /法国|法國|巴黎|马赛|france|paris/i],
  ['nl', /荷兰|荷蘭|阿姆斯特丹|netherlands|amsterdam/i],
  ['eu', /欧洲|歐洲|欧盟|歐盟|europe/i],
  ['ca', /加拿大|多伦多|温哥华|蒙特利尔|canada|toronto|vancouver|montreal/i],
  ['au', /澳大利亚|澳洲|悉尼|墨尔本|布里斯班|australia|sydney|melbourne/i],
  ['ru', /俄罗斯|俄羅斯|莫斯科|圣彼得堡|伯力|新西伯利亚|russia|moscow/i],
  ['in', /印度|孟买|班加罗尔|新德里|india|mumbai|bangalore/i],
  ['tr', /土耳其|伊斯坦布尔|turkey|türkiye|istanbul/i],
  ['ar', /阿根廷|布宜诺斯艾利斯|argentina/i],
  ['br', /巴西|圣保罗|brazil|sao\s*paulo/i],
  ['my', /马来西亚|馬來西亞|吉隆坡|malaysia|kuala\s*lumpur/i],
  ['th', /泰国|泰國|曼谷|thailand|bangkok/i],
  ['vn', /越南|胡志明|河内|vietnam/i],
  ['ph', /菲律宾|菲律賓|马尼拉|philippines|manila/i],
  ['id', /印尼|印度尼西亚|雅加达|indonesia|jakarta/i],
  ['ae', /阿联酋|迪拜|阿布扎比|dubai|emirates/i],
  ['ch', /瑞士|苏黎世|日内瓦|switzerland|zurich/i],
  ['se', /瑞典|斯德哥尔摩|sweden|stockholm/i],
  ['no', /挪威|奥斯陆|norway|oslo/i],
  ['fi', /芬兰|赫尔辛基|finland|helsinki/i],
  ['dk', /丹麦|哥本哈根|denmark|copenhagen/i],
  ['ie', /爱尔兰|都柏林|ireland|dublin/i],
  ['it', /意大利|米兰|罗马|italy|milan|rome/i],
  ['es', /西班牙|马德里|巴塞罗那|spain|madrid|barcelona/i],
  ['pt', /葡萄牙|里斯本|portugal|lisbon/i],
  ['pl', /波兰|华沙|poland|warsaw/i],
  ['at', /奥地利|维也纳|austria|vienna/i],
  ['be', /比利时|布鲁塞尔|belgium|brussels/i],
  ['cz', /捷克|布拉格|czech|prague/i],
  ['lu', /卢森堡|luxembourg/i],
  ['ua', /乌克兰|基辅|ukraine|kyiv/i],
  ['il', /以色列|特拉维夫|israel/i],
  ['sa', /沙特|利雅得|saudi/i],
  ['za', /南非|约翰内斯堡|south\s*africa/i],
  ['eg', /埃及|开罗|egypt/i],
  ['ng', /尼日利亚|nigeria/i],
  ['nz', /新西兰|奥克兰|new\s*zealand|auckland/i],
  ['mx', /墨西哥|mexico/i],
  ['cl', /智利|chile/i],
  ['co', /哥伦比亚|colombia/i],
  ['pk', /巴基斯坦|pakistan/i],
  ['kz', /哈萨克斯坦|kazakhstan/i],
  ['gr', /希腊|雅典|greece|athens/i],
  ['hu', /匈牙利|布达佩斯|hungary|budapest/i],
  ['ro', /罗马尼亚|romania/i],
  ['bg', /保加利亚|bulgaria/i],
  ['is', /冰岛|雷克雅未克|iceland/i],
  ['cn', /中国|中國|回国|大陸|大陆|内地|china/i],
];

export const CATEGORY_RULES: [ProxyCategory, RegExp][] = [
  ['reject', /\breject\b|拒绝|广告|廣告|拦截|攔截|adblock|adguard|hijacking|privacy/i],
  ['direct', /\bdirect\b|全球直连|国内|國內|直连|直連|domestic/i],
  ['auto', /自动|自動|优选|優選|测速|測速|最快|\bauto\b|urltest|fastest|⚡/i],
  ['fallback', /故障|转移|轉移|容灾|容災|\bfallback\b/i],
  ['balance', /均衡|负载|負載|loadbalance/i],
  ['ai', /openai|chatgpt|claude|anthropic|gemini|copilot|perplexity|grok|deepseek|\bai\b|人工智能/i],
  ['youtube', /youtube|油管/i],
  ['apple', /apple|苹果|蘋果|icloud|app\s*store|🍎/i],
  ['microsoft', /microsoft|微软|微軟|onedrive|bing|office|xbox/i],
  ['google', /google|谷歌|\bfcm\b/i],
  ['media', /netflix|disney|spotify|tiktok|bilibili|b站|流媒体|流媒體|影音|影视|影視|hbo|prime|twitch|emby|媒体|媒體|巴哈/i],
  ['telegram', /telegram|电报|電報|\btg\b/i],
  ['social', /twitter|\bx\b|discord|instagram|facebook|whatsapp|reddit|社交/i],
  ['game', /game|游戏|遊戲|steam|playstation|nintendo|epic|blizzard|暴雪/i],
  ['dev', /github|docker|开发|開發|cloudflare|\baws\b|\bdev\b/i],
  ['final', /漏网之鱼|漏網之魚|兜底|\bfinal\b|\bmatch\b|其他|其它|other/i],
  ['select', /手动|手動|节点选择|節點選擇|选择|選擇|代理|proxy|manual/i],
];
