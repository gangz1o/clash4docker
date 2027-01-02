package subparser

import (
	"encoding/base64"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestParseShareLinksAndBase64(t *testing.T) {
	vmessJSON := `{"v":"2","ps":"HK-VMess","add":"hk.example.com","port":"443","id":"11111111-1111-1111-1111-111111111111","aid":"0","net":"ws","host":"cdn.example.com","path":"/ws","tls":"tls"}`
	vmessURI := "vmess://" + base64.StdEncoding.EncodeToString([]byte(vmessJSON))
	ssUser := base64.RawURLEncoding.EncodeToString([]byte("aes-256-gcm:secret-pass"))
	ssURI := "ss://" + ssUser + "@ss.example.com:8388#JP-SS"
	vlessURI := "vless://22222222-2222-2222-2222-222222222222@us.example.com:443?security=reality&sni=www.apple.com&pbk=PUBKEY123&sid=abcd&flow=xtls-rprx-vision#US-Reality"
	hy2URI := "hy2://mypass@sg.example.com:8443?sni=sg.example.com&obfs=salamander&obfs-password=opass#SG-Hy2"
	trojanURI := "trojan://tpass@tw.example.com:443?sni=tw.example.com&type=grpc&serviceName=grpc0#TW-Trojan"
	dupSS := "ss://" + ssUser + "@ss2.example.com:8388#JP-SS"

	rawLines := strings.Join([]string{vmessURI, ssURI, vlessURI, hy2URI, trojanURI, dupSS}, "\n")
	b64Payload := base64.StdEncoding.EncodeToString([]byte(rawLines))

	out, converted, count, err := ParseToClashYAML([]byte(b64Payload))
	if err != nil {
		t.Fatalf("ParseToClashYAML failed: %v", err)
	}
	if !converted || count != 6 {
		t.Fatalf("expected converted=true count=6, got converted=%v count=%d", converted, count)
	}

	var parsed struct {
		Proxies []map[string]any `yaml:"proxies"`
	}
	if err := yaml.Unmarshal(out, &parsed); err != nil {
		t.Fatalf("unmarshal generated YAML failed: %v", err)
	}
	if len(parsed.Proxies) != 6 {
		t.Fatalf("expected 6 proxies, got %d", len(parsed.Proxies))
	}
	// Verify duplicate naming disambiguation.
	if parsed.Proxies[1]["name"] != "JP-SS" || parsed.Proxies[5]["name"] != "JP-SS #2" {
		t.Fatalf("unexpected dedup names: %v / %v", parsed.Proxies[1]["name"], parsed.Proxies[5]["name"])
	}
	// Verify VLESS reality options.
	ropts, ok := parsed.Proxies[2]["reality-opts"].(map[string]any)
	if !ok || ropts["public-key"] != "PUBKEY123" {
		t.Fatalf("expected reality-opts public-key, got %#v", parsed.Proxies[2])
	}
}

func TestParseToClashYAMLPassthrough(t *testing.T) {
	input := []byte("mixed-port: 7892\nproxies:\n  - name: p1\n    type: socks5\n    server: 1.1.1.1\n    port: 1080\n")
	out, converted, count, err := ParseToClashYAML(input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if converted || count != 0 || string(out) != string(input) {
		t.Fatalf("expected passthrough without conversion")
	}
}

func TestParseSSPluginPlusNameVLESSHy2SingboxAndBase64YAML(t *testing.T) {
	// 1. SS with plugin + `#name` containing `+` (must NOT become space).
	ssUser := base64.RawURLEncoding.EncodeToString([]byte("aes-128-gcm:pass123"))
	ssURI := "ss://" + ssUser + "@ss.example.com:8388/?plugin=" +
		"obfs-local%3Bobfs%3Dhttp%3Bobfs-host%3Dcdn.example.com#HK+IEPL%2001"
	pSS, err := ParseURI(ssURI)
	if err != nil {
		t.Fatalf("ParseURI ss failed: %v", err)
	}
	if pSS["name"] != "HK+IEPL 01" {
		t.Fatalf("expected '+' preserved in SS name, got %q", pSS["name"])
	}
	if pSS["plugin"] != "obfs" {
		t.Fatalf("expected plugin=obfs, got %#v", pSS)
	}
	pOpts, ok := pSS["plugin-opts"].(map[string]any)
	if !ok || pOpts["mode"] != "http" || pOpts["host"] != "cdn.example.com" {
		t.Fatalf("unexpected SS plugin-opts: %#v", pSS["plugin-opts"])
	}

	// 2. VLESS with xhttp, alpn, httpupgrade + early-data.
	vlessX := "vless://11111111-1111-1111-1111-111111111111@v.example.com:443?security=tls&sni=v.example.com&alpn=h2,http/1.1&type=xhttp&path=/xh&host=v.example.com&mode=auto#VLESS-XHTTP"
	pVX, err := ParseURI(vlessX)
	if err != nil {
		t.Fatalf("ParseURI vless xhttp failed: %v", err)
	}
	if pVX["network"] != "xhttp" {
		t.Fatalf("expected network=xhttp, got %#v", pVX)
	}
	alpn, ok := pVX["alpn"].([]string)
	if !ok || len(alpn) != 2 || alpn[0] != "h2" {
		t.Fatalf("expected alpn=[h2 http/1.1], got %#v", pVX["alpn"])
	}

	vlessHU := "vless://11111111-1111-1111-1111-111111111111@v.example.com:443?security=tls&type=httpupgrade&path=/ws%3Fed%3D2048&host=cdn.test#VLESS-HU"
	pVHU, err := ParseURI(vlessHU)
	if err != nil {
		t.Fatalf("ParseURI vless httpupgrade failed: %v", err)
	}
	wsOpts, ok := pVHU["ws-opts"].(map[string]any)
	if !ok || wsOpts["v2ray-http-upgrade"] != true || wsOpts["max-early-data"] != 2048 || wsOpts["path"] != "/ws" {
		t.Fatalf("unexpected httpupgrade ws-opts: %#v", pVHU)
	}

	// 3. Hysteria2 with mport, alpn, pinSHA256.
	hy2URI := "hy2://pass@hy.example.com:443?sni=hy.example.com&mport=20000-30000&alpn=h3&pinSHA256=abcdef1234#Hy2-Hop"
	pHy2, err := ParseURI(hy2URI)
	if err != nil {
		t.Fatalf("ParseURI hy2 failed: %v", err)
	}
	if pHy2["ports"] != "20000-30000" || pHy2["fingerprint"] != "abcdef1234" {
		t.Fatalf("expected hy2 mport & pinSHA256, got %#v", pHy2)
	}

	// 4. Sing-box JSON outbounds.
	singbox := `{"outbounds":[{"type":"vless","tag":"SB-VLESS","server":"sb.example.com","server_port":443,"uuid":"33333333-3333-3333-3333-333333333333","tls":{"enabled":true,"server_name":"sb.example.com","utls":{"fingerprint":"chrome"}}},{"type":"direct","tag":"direct"}]}`
	sbOut, sbConv, sbCount, err := ParseToClashYAML([]byte(singbox))
	if err != nil || !sbConv || sbCount != 1 || !strings.Contains(string(sbOut), "SB-VLESS") {
		t.Fatalf("sing-box conversion failed: conv=%v count=%d err=%v out=%s", sbConv, sbCount, err, string(sbOut))
	}

	// 5. Base64-encoded Clash YAML.
	clashYAML := "proxies:\n  - name: B64-Node\n    type: socks5\n    server: 1.2.3.4\n    port: 1080\n"
	b64YAML := base64.StdEncoding.EncodeToString([]byte(clashYAML))
	yOut, yConv, _, err := ParseToClashYAML([]byte(b64YAML))
	if err != nil || !yConv || !strings.Contains(string(yOut), "B64-Node") {
		t.Fatalf("base64 Clash YAML failed: conv=%v err=%v out=%s", yConv, err, string(yOut))
	}
}

func TestParseWireGuardHTTPAndResidentialShorthand(t *testing.T) {
	mixed := strings.Join([]string{
		"# WARP-US-31",
		"[Interface]",
		"PrivateKey = cHJpdmF0ZWtleQ==",
		"Address = 172.16.0.2/32, 2606:4700:110:8a36::2/128",
		"DNS = 1.1.1.1, 8.8.8.8",
		"MTU = 1280",
		"[Peer]",
		"PublicKey = cHVibGlja2V5==",
		"PresharedKey = cHNr",
		"Endpoint = engage.cloudflareclient.com:2408",
		"Reserved = [12, 34, 56]",
		"",
		"http://alice:secret@198.51.100.10:8080#US-HTTP-Home",
		"https://bob:pass@proxy.example.com:8443#US-HTTPS",
		"https://airport.example.com/api/v1/client/subscribe?token=abc",
		"203.0.113.55:1080:resuser:respass#UK-Res-Socks5",
		"http:203.0.113.56:8080:huser:hpass#JP-Res-HTTP",
		"wg://privkey123@wg.example.com:51820?publickey=pubkey456&address=10.0.0.2/32&reserved=1,2,3#WG-URI",
	}, "\n")

	res, err := ParseDetailed([]byte(mixed))
	if err != nil {
		t.Fatalf("ParseDetailed failed: %v", err)
	}
	if !res.Converted || res.Count != 6 || len(res.Nodes) != 6 {
		t.Fatalf("expected 6 parsed nodes (ignoring subscription URL), got count=%d nodes=%+v warnings=%v", res.Count, res.Nodes, res.Warnings)
	}

	var parsed struct {
		Proxies []map[string]any `yaml:"proxies"`
	}
	if err := yaml.Unmarshal(res.YAML, &parsed); err != nil {
		t.Fatalf("unmarshal YAML failed: %v", err)
	}

	wg := parsed.Proxies[0]
	if wg["name"] != "WARP-US-31" || wg["type"] != "wireguard" || wg["server"] != "engage.cloudflareclient.com" || wg["port"] != 2408 {
		t.Fatalf("unexpected wg node: %#v", wg)
	}
	if wg["ip"] != "172.16.0.2/32" || wg["ipv6"] != "2606:4700:110:8a36::2/128" || wg["mtu"] != 1280 || wg["pre-shared-key"] != "cHNr" {
		t.Fatalf("unexpected wg fields: %#v", wg)
	}
	if resList, ok := wg["reserved"].([]any); !ok || len(resList) != 3 || resList[0] != 12 {
		t.Fatalf("expected wg reserved=[12 34 56], got %#v", wg["reserved"])
	}

	httpNode := parsed.Proxies[1]
	if httpNode["name"] != "US-HTTP-Home" || httpNode["type"] != "http" || httpNode["username"] != "alice" {
		t.Fatalf("unexpected http node: %#v", httpNode)
	}
	httpsNode := parsed.Proxies[2]
	if httpsNode["type"] != "http" || httpsNode["tls"] != true {
		t.Fatalf("expected https proxy to set tls=true, got %#v", httpsNode)
	}
	resSocks := parsed.Proxies[3]
	if resSocks["name"] != "UK-Res-Socks5" || resSocks["type"] != "socks5" || resSocks["udp"] != true {
		t.Fatalf("unexpected residential socks5 node: %#v", resSocks)
	}
	resHTTP := parsed.Proxies[4]
	if resHTTP["name"] != "JP-Res-HTTP" || resHTTP["type"] != "http" || resHTTP["port"] != 8080 {
		t.Fatalf("unexpected residential http node: %#v", resHTTP)
	}
	wgURI := parsed.Proxies[5]
	if wgURI["name"] != "WG-URI" || wgURI["type"] != "wireguard" || wgURI["ip"] != "10.0.0.2/32" {
		t.Fatalf("unexpected wg URI node: %#v", wgURI)
	}

	// Verify ParseSingleNode for WireGuard INI and residential shorthand.
	singleWG, err := ParseSingleNode("[Interface]\nPrivateKey = k1\nAddress = 10.7.0.2/32\n[Peer]\nPublicKey = k2\nEndpoint = 1.2.3.4:51820\n")
	if err != nil || singleWG["type"] != "wireguard" || singleWG["port"] != 51820 {
		t.Fatalf("ParseSingleNode WG failed: %v %#v", err, singleWG)
	}
	singleRes, err := ParseSingleNode("198.51.100.9:1080:u:p#Home")
	if err != nil || singleRes["type"] != "socks5" || singleRes["name"] != "Home" {
		t.Fatalf("ParseSingleNode residential failed: %v %#v", err, singleRes)
	}
}

func TestExtractProxySummariesSkipsLargeRulesSection(t *testing.T) {
	var b strings.Builder
	b.WriteString("mixed-port: 7892\nproxies:\n  - name: Fast-Node\n    type: socks5\n    server: 1.1.1.1\n    port: 1080\nrules:\n")
	for i := 0; i < 15000; i++ {
		b.WriteString("  - DOMAIN-SUFFIX,example.com,DIRECT\n")
	}
	raw := []byte(b.String())
	if !looksLikeClashYAML(raw) {
		t.Fatalf("expected looksLikeClashYAML=true on large YAML")
	}
	nodes := ExtractProxySummaries(raw)
	if len(nodes) != 1 || nodes[0].Name != "Fast-Node" || nodes[0].Port != 1080 {
		t.Fatalf("unexpected summaries: %+v", nodes)
	}
}

func TestParseInsecureAndSkipCertVerifyVariants(t *testing.T) {
	vmessJSON := `{"v":"2","ps":"VMess-Insecure","add":"vm.example.com","port":"443","id":"11111111-1111-1111-1111-111111111111","aid":"0","net":"ws","host":"vm.example.com","path":"/ws","tls":"tls","skip-cert-verify":true}`
	vmessURI := "vmess://" + base64.StdEncoding.EncodeToString([]byte(vmessJSON))

	lines := strings.Join([]string{
		"hysteria2://secret@[2607:9d00:2000:254::7d00:b64]:8443?sni=www.bing.com&insecure=1#US-HY2-IPv6-8443",
		"hy2://secret@hy2.example.com:443?sni=hy2.example.com&allowInsecure=true#HY2-Alias",
		"vless://22222222-2222-2222-2222-222222222222@vless.example.com:443?security=tls&sni=vless.example.com&insecure=1#VLESS-Insecure",
		"trojan://pass@tr.example.com:443?sni=tr.example.com&allow_insecure=1#Trojan-Insecure",
		"tuic://33333333-3333-3333-3333-333333333333:pass@tuic.example.com:443?sni=tuic.example.com&insecure=true#TUIC-Insecure",
		vmessURI,
		"https://u:p@proxy.example.com:8443?skip-cert-verify=1#HTTPS-Insecure",
	}, "\n")

	res, err := ParseDetailed([]byte(lines))
	if err != nil {
		t.Fatalf("ParseDetailed failed: %v", err)
	}
	if !res.Converted || res.Count != 7 || len(res.Nodes) != 7 {
		t.Fatalf("expected 7 parsed nodes, got count=%d nodes=%+v warnings=%v", res.Count, res.Nodes, res.Warnings)
	}

	var parsed struct {
		Proxies []map[string]any `yaml:"proxies"`
	}
	if err := yaml.Unmarshal(res.YAML, &parsed); err != nil {
		t.Fatalf("unmarshal YAML failed: %v", err)
	}
	if len(parsed.Proxies) != 7 {
		t.Fatalf("expected 7 proxies in YAML, got %d", len(parsed.Proxies))
	}
	for i, p := range parsed.Proxies {
		if p["skip-cert-verify"] != true {
			t.Fatalf("proxy[%d] (%v) missing skip-cert-verify: true -> %#v", i, p["name"], p)
		}
		if !res.Nodes[i].SkipCertVerify {
			t.Fatalf("summary[%d] (%s) expected SkipCertVerify=true", i, res.Nodes[i].Name)
		}
	}
	if parsed.Proxies[0]["server"] != "2607:9d00:2000:254::7d00:b64" || parsed.Proxies[0]["port"] != 8443 {
		t.Fatalf("unexpected IPv6 hy2 server/port: %#v", parsed.Proxies[0])
	}

	// ExtractProxySummaries on existing Clash YAML also extracts skip-cert-verify.
	summaries := ExtractProxySummaries(res.YAML)
	if len(summaries) != 7 || !summaries[0].SkipCertVerify {
		t.Fatalf("expected ExtractProxySummaries to preserve SkipCertVerify, got %+v", summaries)
	}
}
