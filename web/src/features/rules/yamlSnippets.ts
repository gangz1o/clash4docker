export interface YamlSnippet {
  id: string;
  label: string;
  content: string;
}

export const YAML_SNIPPETS: YamlSnippet[] = [
  {
    id: 'region-groups',
    label: '+ 地区自动分组 (include-all)',
    content: `# Mihomo 原生声明式地区自动分组（若某地区无对应节点请删去该分组，或改用「扩展脚本」自动跳过空地区）
proxy-groups:
  - name: "🚀 节点选择"
    type: select
    proxies:
      - "♻️ 自动选择"
      - "🇭🇰 香港"
      - "🇹🇼 台湾"
      - "🇯🇵 日本"
      - "🇸🇬 新加坡"
      - "🇺🇸 美国"
      - DIRECT
  - name: "♻️ 自动选择"
    type: url-test
    include-all: true
    exclude-filter: "(?i)剩余|到期|官网|流量|重置|过期|套餐|频道"
    url: "https://www.gstatic.com/generate_204"
    interval: 300
    tolerance: 50
  - name: "🇭🇰 香港"
    type: url-test
    include-all: true
    filter: "(?i)港|HK|Hong Kong"
    url: "https://www.gstatic.com/generate_204"
    interval: 300
    tolerance: 50
  - name: "🇹🇼 台湾"
    type: url-test
    include-all: true
    filter: "(?i)台|TW|Taiwan"
    url: "https://www.gstatic.com/generate_204"
    interval: 300
    tolerance: 50
  - name: "🇯🇵 日本"
    type: url-test
    include-all: true
    filter: "(?i)日|东京|大阪|JP|Japan"
    url: "https://www.gstatic.com/generate_204"
    interval: 300
    tolerance: 50
  - name: "🇸🇬 新加坡"
    type: url-test
    include-all: true
    filter: "(?i)新|狮城|SG|Singapore"
    url: "https://www.gstatic.com/generate_204"
    interval: 300
    tolerance: 50
  - name: "🇺🇸 美国"
    type: url-test
    include-all: true
    filter: "(?i)美|US|United States|洛杉矶|硅谷|西雅图"
    url: "https://www.gstatic.com/generate_204"
    interval: 300
    tolerance: 50
rules:
  - "IP-CIDR,127.0.0.0/8,DIRECT,no-resolve"
  - "IP-CIDR,10.0.0.0/8,DIRECT,no-resolve"
  - "IP-CIDR,172.16.0.0/12,DIRECT,no-resolve"
  - "IP-CIDR,192.168.0.0/16,DIRECT,no-resolve"
  - "GEOIP,LAN,DIRECT,no-resolve"
  - "GEOSITE,cn,DIRECT"
  - "GEOIP,CN,DIRECT,no-resolve"
  - "MATCH,🚀 节点选择"`,
  },
  {
    id: 'prepend-rules',
    label: '+ 增量前置常用分流 (+rules)',
    content: `# 使用 +rules 前置追加到现有规则顶部（需与实际策略组名一致）
+rules:
  - "GEOSITE,openai,🚀 节点选择"
  - "GEOSITE,anthropic,🚀 节点选择"
  - "GEOSITE,google-gemini,🚀 节点选择"
  - "GEOSITE,netflix,🚀 节点选择"
  - "GEOSITE,youtube,🚀 节点选择"
  - "GEOSITE,telegram,🚀 节点选择"
  - "GEOIP,telegram,🚀 节点选择,no-resolve"
  - "GEOSITE,cn,DIRECT"
  - "GEOIP,CN,DIRECT,no-resolve"`,
  },
  {
    id: 'sniffer',
    label: '+ Sniffer 域名嗅探',
    content: `sniffer:
  enable: true
  parse-pure-ip: true
  sniff:
    HTTP:
      ports: [80, 8080-8880]
    TLS:
      ports: [443, 8443]`,
  },
  {
    id: 'dns',
    label: '+ 自定义 DNS 分流',
    content: `dns:
  nameserver-policy:
    "+.internal.lan": 192.168.1.1
    "geosite:cn": https://dns.alidns.com/dns-query`,
  },
  {
    id: 'hosts',
    label: '+ 内网 Hosts 映射',
    content: `hosts:
  nas.local: 192.168.1.10
  router.local: 192.168.1.1`,
  },
  {
    id: 'rule-provider',
    label: '+ Rule-Provider 示例',
    content: `rule-providers:
  custom_direct:
    type: http
    behavior: domain
    format: mrs
    url: "https://example.com/rules.mrs"
    interval: 86400`,
  },
];
