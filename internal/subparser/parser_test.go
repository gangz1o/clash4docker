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
