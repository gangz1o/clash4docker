package mihomo

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

func TestDecodeConnectionsSlimStream(t *testing.T) {
	// 1. Standard payload with extra fields and multiple connections.
	payload := `{"downloadTotal":999,"uploadTotal":111,"memory":4096,"connections":[` +
		`{"id":"c1","metadata":{"network":"tcp","sourceIP":"192.168.1.5","host":"example.com"},"upload":10,"download":20,"chains":["HK-01","PROXY"],"rule":"DOMAIN","rulePayload":"example.com"},` +
		`{"id":"c2","metadata":{"sourceIP":"192.168.1.6"},"upload":30,"download":40,"chains":["DIRECT"],"rule":"MATCH","rulePayload":""}` +
		`]}`
	var got []SlimConnectionItem
	err := decodeConnectionsSlimStream(strings.NewReader(payload), func(item *SlimConnectionItem) {
		cp := *item
		cp.Chains = append([]string(nil), item.Chains...)
		got = append(got, cp)
	})
	if err != nil {
		t.Fatalf("decodeConnectionsSlimStream failed: %v", err)
	}
	if len(got) != 2 || got[0].ID != "c1" || got[0].Metadata.SourceIP != "192.168.1.5" || got[0].Chains[0] != "HK-01" ||
		got[1].ID != "c2" || got[1].Upload != 30 || got[1].Rule != "MATCH" {
		t.Fatalf("unexpected decoded items: %+v", got)
	}

	// 2. Null connections array handled gracefully.
	if err := decodeConnectionsSlimStream(strings.NewReader(`{"downloadTotal":0,"connections":null}`), func(*SlimConnectionItem) {
		t.Fatal("should not visit on null connections")
	}); err != nil {
		t.Fatalf("null connections failed: %v", err)
	}
}

func BenchmarkDecodeConnectionsSlimStream500(b *testing.B) {
	var buf bytes.Buffer
	buf.WriteString(`{"downloadTotal":999999,"uploadTotal":111111,"connections":[`)
	for i := 0; i < 500; i++ {
		if i > 0 {
			buf.WriteByte(',')
		}
		fmt.Fprintf(&buf, `{"id":"conn-%04d","metadata":{"network":"tcp","type":"HTTP","sourceIP":"192.168.1.50","destinationIP":"1.1.1.1","host":"service-%d.example.com","process":"chrome"},"upload":1024,"download":8192,"start":"2026-12-26T00:00:00Z","chains":["JP-01","PROXY"],"rule":"DOMAIN-SUFFIX","rulePayload":"example.com"}`, i, i)
	}
	buf.WriteString(`]}`)
	raw := buf.Bytes()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		count := 0
		if err := decodeConnectionsSlimStream(bytes.NewReader(raw), func(item *SlimConnectionItem) {
			if item.ID != "" {
				count++
			}
		}); err != nil || count != 500 {
			b.Fatalf("decode failed: count=%d err=%v", count, err)
		}
	}
}
