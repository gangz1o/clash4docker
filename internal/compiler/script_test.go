package compiler

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/gangz1o/clash4docker/internal/config"
	"gopkg.in/yaml.v3"
)

const sampleScriptBaseYAML = `
mixed-port: 7892
proxies:
  - name: "香港 01"
    type: vless
    server: hk1.example.com
    port: 443
    uuid: 00000000-0000-0000-0000-000000000001
  - name: "日本 东京 01"
    type: trojan
    server: jp1.example.com
    port: 443
    password: secret
  - name: "美国 洛杉矶 01"
    type: ss
    server: us1.example.com
    port: 8388
    cipher: aes-256-gcm
    password: secret
  - name: "剩余流量：120 GB"
    type: ss
    server: info.example.com
    port: 80
    cipher: aes-256-gcm
    password: info
proxy-groups:
  - name: OldGroup
    type: select
    proxies:
      - "香港 01"
rules:
  - MATCH,OldGroup
`

func TestScriptRegionGroupingAndProfileName(t *testing.T) {
	script := `
const regionFilters = {
  "🇭🇰 香港": /香港|HK/i,
  "🇯🇵 日本": /日本|东京|JP/i,
  "🇹🇷 土耳其": /土耳其|TR/i,
  "🇺🇸 美国": /美国|洛杉矶|US/i,
};

function main(config, profileName) {
  console.log("compiling profile:", profileName);
  const validProxies = (config.proxies || []).filter((p) => !/剩余流量|到期|官网/.test(p.name));
  for (const p of validProxies) {
    p.udp = true;
  }
  config.proxies = validProxies;

  const regionGroups = [];
  for (const [name, re] of Object.entries(regionFilters)) {
    const matched = validProxies.filter((p) => re.test(p.name)).map((p) => p.name);
    if (matched.length === 0) continue;
    regionGroups.push({
      name,
      type: "url-test",
      url: "https://www.gstatic.com/generate_204",
      interval: 300,
      proxies: matched,
    });
  }

  const regionNames = regionGroups.map((g) => g.name);
  config["proxy-groups"] = [
    { name: "🚀 节点选择", type: "select", proxies: [...regionNames, "DIRECT"] },
    ...regionGroups,
  ];
  config.rules = [
    "GEOSITE,cn,DIRECT",
    "GEOIP,CN,DIRECT,no-resolve",
    "MATCH,🚀 节点选择",
  ];
  console.info("regions created:", regionNames.length, { profile: profileName });
  return config;
}
`
	ov := config.DefaultOverrides()
	ov.ScriptEnabled = true
	ov.Script = script

	c := New()
	res, err := c.CompileDetailed(context.Background(), []byte(sampleScriptBaseYAML), config.DefaultSettings(), ov, Options{
		EnsureDefaults: true,
		SkipMihomoTest: true,
		ProfileName:    "我的测试机场",
	})
	if err != nil {
		t.Fatalf("CompileDetailed failed: %v", err)
	}
	out := res.YAML

	if len(res.ScriptLogs) != 2 {
		t.Fatalf("expected 2 console logs, got %d: %+v", len(res.ScriptLogs), res.ScriptLogs)
	}
	if !strings.Contains(res.ScriptLogs[0], "我的测试机场") {
		t.Fatalf("expected profileName in log, got %q", res.ScriptLogs[0])
	}

	var parsed struct {
		Proxies     []map[string]any `yaml:"proxies"`
		ProxyGroups []struct {
			Name     string   `yaml:"name"`
			Type     string   `yaml:"type"`
			Interval int      `yaml:"interval"`
			Proxies  []string `yaml:"proxies"`
		} `yaml:"proxy-groups"`
		Rules []string `yaml:"rules"`
	}
	if err := yaml.Unmarshal(out, &parsed); err != nil {
		t.Fatalf("unmarshal compiled YAML failed: %v\n%s", err, string(out))
	}
	if len(parsed.Proxies) != 3 {
		t.Fatalf("expected info node filtered out (3 proxies left), got %d", len(parsed.Proxies))
	}
	for _, p := range parsed.Proxies {
		if udp, ok := p["udp"].(bool); !ok || !udp {
			t.Fatalf("expected udp=true on proxy %v", p["name"])
		}
		if port, ok := p["port"].(int); !ok || port <= 0 {
			t.Fatalf("expected integer port preserved, got %T (%v)", p["port"], p["port"])
		}
	}

	groupNames := map[string]bool{}
	for _, g := range parsed.ProxyGroups {
		groupNames[g.Name] = true
		if g.Name == "🇭🇰 香港" && g.Interval != 300 {
			t.Fatalf("expected integer interval 300, got %d", g.Interval)
		}
	}
	if !groupNames["🚀 节点选择"] || !groupNames["🇭🇰 香港"] || !groupNames["🇯🇵 日本"] || !groupNames["🇺🇸 美国"] {
		t.Fatalf("missing expected region groups: %+v", groupNames)
	}
	if groupNames["🇹🇷 土耳其"] {
		t.Fatalf("empty region group should not have been created: %+v", groupNames)
	}
	if len(parsed.Rules) != 3 || parsed.Rules[2] != "MATCH,🚀 节点选择" {
		t.Fatalf("unexpected rules: %+v", parsed.Rules)
	}
}

func TestScriptArrowMainPolyfillsAndChainedExtraScripts(t *testing.T) {
	globalScript := `
const main = (config, profileName) => {
  const renamed = (config.proxies ?? []).map((p) => ({
    ...p,
    name: p.name.replaceAll(" ", "_"),
  }));
  const last = renamed.at(-1);
  if (last && Object.hasOwn(last, "name")) {
    const copy = structuredClone(last);
    console.log("last:", copy.name);
  }
  config.proxies = renamed;
  config.rules = ["DOMAIN,global.test,DIRECT", ...(config.rules || [])];
  return config;
};
`
	profileScript := `
function main(config) {
  console.warn("profile hook running");
  config.rules.unshift("DOMAIN,profile.test,DIRECT");
  return config;
}
`
	ov := config.DefaultOverrides()
	ov.ScriptEnabled = true
	ov.Script = globalScript
	ov.ExtraScripts = []string{profileScript}

	c := New()
	res, err := c.CompileDetailed(context.Background(), []byte(sampleScriptBaseYAML), config.DefaultSettings(), ov, Options{
		EnsureDefaults: true,
		SkipMihomoTest: true,
		ProfileName:    "merged-sub",
	})
	if err != nil {
		t.Fatalf("chained scripts failed: %v", err)
	}
	text := string(res.YAML)
	if !strings.Contains(text, "香港_01") {
		t.Fatalf("expected replaceAll rename in YAML:\n%s", text)
	}
	idxProf := strings.Index(text, "DOMAIN,profile.test,DIRECT")
	idxGlob := strings.Index(text, "DOMAIN,global.test,DIRECT")
	if idxProf < 0 || idxGlob < 0 || idxProf > idxGlob {
		t.Fatalf("expected profile script to run after global script and prepend first:\n%s", text)
	}
	if len(res.ScriptLogs) != 2 || !strings.HasPrefix(res.ScriptLogs[0], "[脚本#1]") || !strings.HasPrefix(res.ScriptLogs[1], "[脚本#2]") {
		t.Fatalf("expected prefixed multi-script logs, got %+v", res.ScriptLogs)
	}
}

func TestScriptManagedSettingsWritebackAndUnmanagedDNSPreservation(t *testing.T) {
	script := `
function main(config) {
  // Desktop scripts often overwrite ports, allow-lan, controller, and DNS:
  config["mixed-port"] = 7897;
  config["allow-lan"] = false;
  config["external-controller"] = "0.0.0.0:9999";
  config.dns = {
    enable: true,
    "enhanced-mode": "fake-ip",
    nameserver: ["https://custom-from-script.example/dns-query"],
  };
  return config;
}
`
	settings := config.DefaultSettings()
	settings.Ports.MixedPort = 7892
	settings.General.AllowLAN = config.BoolPtr(true)
	settings.DNS.Override = false // Unmanaged DNS -> script's dns must be preserved

	ov := config.DefaultOverrides()
	ov.ScriptEnabled = true
	ov.Script = script

	c := New()
	out, err := c.Compile(context.Background(), []byte(sampleScriptBaseYAML), settings, ov, Options{
		EnsureDefaults: true,
		SkipMihomoTest: true,
		InternalCtl:    "127.0.0.1:19090",
		InternalSecret: "sec-123",
		RoutingMark:    255,
	})
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}
	text := string(out)
	for _, want := range []string{
		"mixed-port: 7892",
		"allow-lan: true",
		"external-controller: 127.0.0.1:19090",
		"secret: sec-123",
		"routing-mark: 255",
		"custom-from-script.example",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("expected %q in output:\n%s", want, text)
		}
	}

	// Now enable DNS.Override -> managed DNS must win over script's dns.
	settings.DNS.Override = true
	settings.DNS.Nameserver = []string{"https://managed-dns.example/dns-query"}
	out2, err := c.Compile(context.Background(), []byte(sampleScriptBaseYAML), settings, ov, Options{
		EnsureDefaults: true,
		SkipMihomoTest: true,
	})
	if err != nil {
		t.Fatalf("Compile with managed DNS failed: %v", err)
	}
	text2 := string(out2)
	if strings.Contains(text2, "custom-from-script.example") || !strings.Contains(text2, "managed-dns.example") {
		t.Fatalf("expected managed DNS write-back to override script dns:\n%s", text2)
	}
}

func TestScriptErrorsAndTimeout(t *testing.T) {
	c := New()

	t.Run("disabled script is ignored even if invalid", func(t *testing.T) {
		ov := config.DefaultOverrides()
		ov.ScriptEnabled = false
		ov.Script = "this is not valid js {{{{"
		if _, err := c.Compile(context.Background(), []byte(sampleScriptBaseYAML), config.DefaultSettings(), ov, Options{
			EnsureDefaults: true,
			SkipMihomoTest: true,
		}); err != nil {
			t.Fatalf("disabled script should not execute: %v", err)
		}
	})

	t.Run("missing main function", func(t *testing.T) {
		ov := config.DefaultOverrides()
		ov.ScriptEnabled = true
		ov.Script = "const x = 1;"
		_, err := c.Compile(context.Background(), []byte(sampleScriptBaseYAML), config.DefaultSettings(), ov, Options{
			EnsureDefaults: true,
			SkipMihomoTest: true,
		})
		if err == nil || !strings.Contains(err.Error(), "未定义 main") {
			t.Fatalf("expected missing main error, got %v", err)
		}
	})

	t.Run("forgot return config", func(t *testing.T) {
		ov := config.DefaultOverrides()
		ov.ScriptEnabled = true
		ov.Script = "function main(config) { config.mode = 'rule'; }"
		_, err := c.Compile(context.Background(), []byte(sampleScriptBaseYAML), config.DefaultSettings(), ov, Options{
			EnsureDefaults: true,
			SkipMihomoTest: true,
		})
		if err == nil || !strings.Contains(err.Error(), "必须返回配置对象") {
			t.Fatalf("expected missing return error, got %v", err)
		}
	})

	t.Run("non-object return", func(t *testing.T) {
		ov := config.DefaultOverrides()
		ov.ScriptEnabled = true
		ov.Script = "function main() { return [1, 2, 3]; }"
		_, err := c.Compile(context.Background(), []byte(sampleScriptBaseYAML), config.DefaultSettings(), ov, Options{
			EnsureDefaults: true,
			SkipMihomoTest: true,
		})
		if err == nil || !strings.Contains(err.Error(), "普通配置对象") {
			t.Fatalf("expected non-object return error, got %v", err)
		}
	})

	t.Run("infinite loop timeout", func(t *testing.T) {
		ov := config.DefaultOverrides()
		ov.ScriptEnabled = true
		ov.Script = "function main(config) { while (true) {} return config; }"
		start := time.Now()
		_, err := c.Compile(context.Background(), []byte(sampleScriptBaseYAML), config.DefaultSettings(), ov, Options{
			EnsureDefaults: true,
			SkipMihomoTest: true,
			ScriptTimeout:  120 * time.Millisecond,
		})
		if err == nil || !strings.Contains(err.Error(), "执行超时") {
			t.Fatalf("expected timeout error, got %v", err)
		}
		if time.Since(start) > 2*time.Second {
			t.Fatalf("timeout took too long: %s", time.Since(start))
		}
	})
}

func TestBuiltinYAMLRegionGroupsAndCleanNodesScript(t *testing.T) {
	c := New()

	// 1. Verify Mihomo native include-all + filter YAML override compiles cleanly.
	yamlOv := config.DefaultOverrides()
	yamlOv.YAMLOverride = `
proxy-groups:
  - name: "🚀 节点选择"
    type: select
    proxies:
      - "♻️ 自动选择"
      - "🇭🇰 香港"
      - DIRECT
  - name: "♻️ 自动选择"
    type: url-test
    include-all: true
    exclude-filter: "(?i)剩余|到期|官网|流量"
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
+rules:
  - "GEOSITE,openai,🚀 节点选择"
  - "GEOSITE,cn,DIRECT"
`
	outYAML, err := c.Compile(context.Background(), []byte(sampleScriptBaseYAML), config.DefaultSettings(), yamlOv, Options{
		EnsureDefaults: true,
		SkipMihomoTest: true,
	})
	if err != nil {
		t.Fatalf("YAML include-all override compile failed: %v", err)
	}
	var parsedYAML struct {
		ProxyGroups []struct {
			Name          string `yaml:"name"`
			IncludeAll    bool   `yaml:"include-all"`
			ExcludeFilter string `yaml:"exclude-filter"`
		} `yaml:"proxy-groups"`
		Rules []string `yaml:"rules"`
	}
	if err := yaml.Unmarshal(outYAML, &parsedYAML); err != nil {
		t.Fatalf("unmarshal compiled YAML failed: %v", err)
	}
	if len(parsedYAML.ProxyGroups) != 3 || !parsedYAML.ProxyGroups[1].IncludeAll || parsedYAML.ProxyGroups[1].ExcludeFilter == "" {
		t.Fatalf("unexpected include-all proxy-groups: %+v", parsedYAML.ProxyGroups)
	}
	if len(parsedYAML.Rules) < 2 || parsedYAML.Rules[0] != "GEOSITE,openai,🚀 节点选择" {
		t.Fatalf("unexpected prepended rules: %+v", parsedYAML.Rules)
	}

	// 2. Verify node-cleaning script removes info + high-multiplier nodes and repairs dangling group refs.
	cleanScript := `
const EXCLUDE_RE = /剩余|到期|官网|流量|重置|过期|套餐|频道|([3-9]|\d{2,})\s*[xX倍]/i;
function main(config, profileName) {
  const rawProxies = Array.isArray(config.proxies) ? config.proxies : [];
  const removed = new Set();
  const kept = [];
  for (const p of rawProxies) {
    if (!p || !p.name) continue;
    if (EXCLUDE_RE.test(p.name)) {
      removed.add(p.name);
      continue;
    }
    p.udp = true;
    kept.push(p);
  }
  if (kept.length > 0) {
    config.proxies = kept;
    if (Array.isArray(config["proxy-groups"])) {
      for (const g of config["proxy-groups"]) {
        if (!Array.isArray(g.proxies)) continue;
        g.proxies = g.proxies.filter((name) => !removed.has(name));
        if (g.proxies.length === 0 && (!Array.isArray(g.use) || g.use.length === 0) && !g["include-all"]) {
          g.proxies = ["DIRECT"];
        }
      }
    }
  }
  console.log("[" + (profileName || "profile") + "] kept=" + kept.length + " removed=" + removed.size);
  return config;
}
`
	ov := config.DefaultOverrides()
	ov.ScriptEnabled = true
	ov.Script = cleanScript
	baseWithHighMult := strings.Replace(sampleScriptBaseYAML, "proxy-groups:", `  - name: "香港 IPLC 5x"
    type: ss
    server: hk5x.example.com
    port: 443
    cipher: aes-256-gcm
    password: secret
proxy-groups:`, 1)
	res, err := c.CompileDetailed(context.Background(), []byte(baseWithHighMult), config.DefaultSettings(), ov, Options{
		EnsureDefaults: true,
		SkipMihomoTest: true,
		ProfileName:    "airport-1",
	})
	if err != nil {
		t.Fatalf("clean-nodes script failed: %v", err)
	}
	if strings.Contains(string(res.YAML), "香港 IPLC 5x") || strings.Contains(string(res.YAML), "剩余流量") {
		t.Fatalf("expected high-multiplier and info nodes to be stripped:\n%s", string(res.YAML))
	}
	if len(res.ScriptLogs) != 1 || !strings.Contains(res.ScriptLogs[0], "removed=2") {
		t.Fatalf("unexpected clean-nodes script log: %+v", res.ScriptLogs)
	}
}
