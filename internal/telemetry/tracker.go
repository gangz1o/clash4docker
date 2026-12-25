package telemetry

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gangz1o/clash4docker/internal/config"
	"github.com/gangz1o/clash4docker/internal/mihomo"
	"github.com/gangz1o/clash4docker/internal/netutil"
)

const (
	sampleInterval = 5 * time.Second
	flushInterval  = 60 * time.Second
	maxHourlySlots = 48
	maxDailySlots  = 30
	maxTrackedKeys = 200
)

type TrafficBucket struct {
	Key      string `json:"key"` // YYYY-MM-DDTHH or YYYY-MM-DD
	Upload   int64  `json:"upload"`
	Download int64  `json:"download"`
}

type EntityUsage struct {
	Key         string    `json:"key"`
	Upload      int64     `json:"upload"`
	Download    int64     `json:"download"`
	Connections int64     `json:"connections"`
	LastSeen    time.Time `json:"lastSeen"`
}

type Snapshot struct {
	UpdatedAt     time.Time       `json:"updatedAt"`
	TotalUpload   int64           `json:"totalUpload"`
	TotalDownload int64           `json:"totalDownload"`
	Hourly        []TrafficBucket `json:"hourly"`
	Daily         []TrafficBucket `json:"daily"`
	TopClients    []EntityUsage   `json:"topClients"`
	TopProxies    []EntityUsage   `json:"topProxies"`
	TopRules      []EntityUsage   `json:"topRules"`
}

type persistedData struct {
	UpdatedAt     time.Time                 `json:"updatedAt"`
	TotalUpload   int64                     `json:"totalUpload"`
	TotalDownload int64                     `json:"totalDownload"`
	Hourly        map[string]*TrafficBucket `json:"hourly"`
	Daily         map[string]*TrafficBucket `json:"daily"`
	Clients       map[string]*EntityUsage   `json:"clients"`
	Proxies       map[string]*EntityUsage   `json:"proxies"`
	Rules         map[string]*EntityUsage   `json:"rules"`
}

type connWatermark struct {
	upload   int64
	download int64
}

type connProvider interface {
	IsRunning() bool
	GetConnections(ctx context.Context) (mihomo.ConnectionsSnapshot, error)
	TrafficEndpoint() (baseURL, secret string)
}

type supervisorAdapter struct {
	sup *mihomo.Supervisor
}

func (a supervisorAdapter) IsRunning() bool {
	return a.sup != nil && a.sup.Status().Running
}

func (a supervisorAdapter) GetConnections(ctx context.Context) (mihomo.ConnectionsSnapshot, error) {
	return a.sup.Client().GetConnections(ctx)
}

func (a supervisorAdapter) TrafficEndpoint() (string, string) {
	if a.sup == nil || a.sup.Client() == nil {
		return "", ""
	}
	c := a.sup.Client()
	return c.BaseURL(), c.Secret()
}

// Tracker combines Mihomo's 1s /traffic stream (for accurate total & hourly/daily volume
// including short-lived <5s connections) with 5s /connections sampling (for per-client,
// per-proxy, and per-rule rankings).
type Tracker struct {
	filePath string
	provider connProvider

	mu              sync.Mutex
	data            persistedData
	seenConns       map[string]connWatermark
	dirty           bool
	lastFlush       time.Time
	nowFunc         func() time.Time
	trafficStreamUp atomic.Bool
	loopMu          sync.Mutex
	started         bool
	stopCh          chan struct{}
	stoppedCh       chan struct{}
}

func NewTracker(stateDir string, sup *mihomo.Supervisor) *Tracker {
	return newTrackerWithProvider(stateDir, supervisorAdapter{sup: sup})
}

func newTrackerWithProvider(stateDir string, provider connProvider) *Tracker {
	t := &Tracker{
		provider:  provider,
		seenConns: map[string]connWatermark{},
		nowFunc:   func() time.Time { return time.Now() },
		data:      newEmptyData(),
	}
	if stateDir != "" {
		t.filePath = filepath.Join(stateDir, "telemetry.json")
		t.loadFromDisk()
	}
	return t
}

func newEmptyData() persistedData {
	return persistedData{
		Hourly:  map[string]*TrafficBucket{},
		Daily:   map[string]*TrafficBucket{},
		Clients: map[string]*EntityUsage{},
		Proxies: map[string]*EntityUsage{},
		Rules:   map[string]*EntityUsage{},
	}
}

func (t *Tracker) Start() {
	t.loopMu.Lock()
	defer t.loopMu.Unlock()
	if t.started {
		return
	}
	t.stopCh = make(chan struct{})
	t.stoppedCh = make(chan struct{})
	t.started = true
	go t.loop(t.stopCh, t.stoppedCh)
}

func (t *Tracker) Stop() {
	t.loopMu.Lock()
	if !t.started {
		t.loopMu.Unlock()
		return
	}
	stopCh := t.stopCh
	stoppedCh := t.stoppedCh
	t.started = false
	t.loopMu.Unlock()

	close(stopCh)
	<-stoppedCh
	t.Flush()
}

func (t *Tracker) loop(stopCh <-chan struct{}, stoppedCh chan<- struct{}) {
	defer close(stoppedCh)

	streamCtx, cancelStream := context.WithCancel(context.Background())
	var streamWG sync.WaitGroup
	streamWG.Add(1)
	go func() {
		defer streamWG.Done()
		t.runTrafficStream(streamCtx)
	}()

	sampleTicker := time.NewTicker(sampleInterval)
	flushTicker := time.NewTicker(flushInterval)
	defer func() {
		cancelStream()
		streamWG.Wait()
		sampleTicker.Stop()
		flushTicker.Stop()
	}()

	for {
		select {
		case <-stopCh:
			return
		case <-sampleTicker.C:
			ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
			t.SampleOnce(ctx)
			cancel()
		case <-flushTicker.C:
			t.Flush()
		}
	}
}

// runTrafficStream subscribes to Mihomo's GET /traffic NDJSON stream (1 sample/sec)
// so short-lived connections (<5s) are never lost from total/hourly/daily traffic accounting.
func (t *Tracker) runTrafficStream(ctx context.Context) {
	defer t.trafficStreamUp.Store(false)
	if t.provider == nil {
		return
	}
	client := &http.Client{Transport: netutil.DirectTransport()}
	for {
		if ctx.Err() != nil {
			return
		}
		if !t.provider.IsRunning() {
			t.trafficStreamUp.Store(false)
			select {
			case <-ctx.Done():
				return
			case <-time.After(3 * time.Second):
				continue
			}
		}
		baseURL, secret := t.provider.TrafficEndpoint()
		if baseURL == "" {
			return
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/traffic", nil)
		if err != nil {
			return
		}
		if secret != "" {
			req.Header.Set("Authorization", "Bearer "+secret)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.trafficStreamUp.Store(false)
			select {
			case <-ctx.Done():
				return
			case <-time.After(3 * time.Second):
				continue
			}
		}
		if resp.StatusCode == http.StatusOK {
			t.trafficStreamUp.Store(true)
			scanner := bufio.NewScanner(resp.Body)
			scanner.Buffer(make([]byte, 0, 16*1024), 64*1024)
			for scanner.Scan() {
				var tick struct {
					Up   int64 `json:"up"`
					Down int64 `json:"down"`
				}
				if err := json.Unmarshal(scanner.Bytes(), &tick); err == nil {
					if tick.Up > 0 || tick.Down > 0 {
						t.RecordTrafficDelta(tick.Up, tick.Down)
					}
				}
			}
		}
		_ = resp.Body.Close()
		t.trafficStreamUp.Store(false)
		select {
		case <-ctx.Done():
			return
		case <-time.After(3 * time.Second):
		}
	}
}

// RecordTrafficDelta accumulates per-second bytes reported by Mihomo's /traffic stream.
func (t *Tracker) RecordTrafficDelta(up, down int64) {
	if up <= 0 && down <= 0 {
		return
	}
	now := t.nowFunc()
	hourKey := now.Format("2006-01-02T15")
	dayKey := now.Format("2006-01-02")

	t.mu.Lock()
	defer t.mu.Unlock()
	t.data.TotalUpload += up
	t.data.TotalDownload += down
	addBucket(t.data.Hourly, hourKey, up, down)
	addBucket(t.data.Daily, dayKey, up, down)
	t.data.UpdatedAt = now.UTC()
	t.pruneLocked()
	t.dirty = true
}

// SampleOnce pulls current active connections and accumulates positive byte deltas per connection ID.
func (t *Tracker) SampleOnce(ctx context.Context) {
	if t.provider == nil || !t.provider.IsRunning() {
		return
	}
	snap, err := t.provider.GetConnections(ctx)
	if err != nil {
		return
	}
	t.RecordConnections(snap.Connections)
}

// RecordConnections ingests a connection list snapshot, computing incremental byte deltas safely.
func (t *Tracker) RecordConnections(conns []mihomo.ConnectionItem) {
	now := t.nowFunc()
	hourKey := now.Format("2006-01-02T15")
	dayKey := now.Format("2006-01-02")

	t.mu.Lock()
	defer t.mu.Unlock()

	activeIDs := make(map[string]struct{}, len(conns))
	var deltaUpTotal, deltaDownTotal int64

	for _, c := range conns {
		if c.ID == "" {
			continue
		}
		activeIDs[c.ID] = struct{}{}
		prev, seen := t.seenConns[c.ID]
		var dUp, dDown int64
		if seen {
			if c.Upload > prev.upload {
				dUp = c.Upload - prev.upload
			}
			if c.Download > prev.download {
				dDown = c.Download - prev.download
			}
		} else {
			dUp = c.Upload
			dDown = c.Download
		}
		t.seenConns[c.ID] = connWatermark{upload: c.Upload, download: c.Download}

		isNewConn := !seen
		if dUp == 0 && dDown == 0 && !isNewConn {
			continue
		}
		deltaUpTotal += dUp
		deltaDownTotal += dDown

		if srcIP := strings.TrimSpace(c.Metadata.SourceIP); srcIP != "" {
			addEntityUsage(t.data.Clients, srcIP, dUp, dDown, isNewConn, now)
		}
		if len(c.Chains) > 0 {
			// Chains[0] is the final outbound proxy node in Mihomo.
			proxyKey := strings.TrimSpace(c.Chains[0])
			if proxyKey != "" {
				addEntityUsage(t.data.Proxies, proxyKey, dUp, dDown, isNewConn, now)
			}
		}
		ruleKey := strings.TrimSpace(c.Rule)
		if c.RulePayload != "" {
			ruleKey = ruleKey + "(" + c.RulePayload + ")"
		}
		if ruleKey != "" {
			addEntityUsage(t.data.Rules, ruleKey, dUp, dDown, isNewConn, now)
		}
	}

	// Evict closed connections from watermark tracking map.
	for id := range t.seenConns {
		if _, ok := activeIDs[id]; !ok {
			delete(t.seenConns, id)
		}
	}

	// When the live /traffic stream is active, totals/hourly/daily are accounted authoritatively there
	// to avoid double-counting while still capturing short-lived connections.
	if !t.trafficStreamUp.Load() && (deltaUpTotal > 0 || deltaDownTotal > 0) {
		t.data.TotalUpload += deltaUpTotal
		t.data.TotalDownload += deltaDownTotal
		addBucket(t.data.Hourly, hourKey, deltaUpTotal, deltaDownTotal)
		addBucket(t.data.Daily, dayKey, deltaUpTotal, deltaDownTotal)
		t.data.UpdatedAt = now.UTC()
		t.pruneLocked()
		t.dirty = true
	} else if deltaUpTotal > 0 || deltaDownTotal > 0 {
		t.data.UpdatedAt = now.UTC()
		t.pruneLocked()
		t.dirty = true
	}
}

func (t *Tracker) Snapshot() Snapshot {
	t.mu.Lock()
	defer t.mu.Unlock()

	return Snapshot{
		UpdatedAt:     t.data.UpdatedAt,
		TotalUpload:   t.data.TotalUpload,
		TotalDownload: t.data.TotalDownload,
		Hourly:        sortedBuckets(t.data.Hourly, maxHourlySlots),
		Daily:         sortedBuckets(t.data.Daily, maxDailySlots),
		TopClients:    topEntities(t.data.Clients, 30),
		TopProxies:    topEntities(t.data.Proxies, 25),
		TopRules:      topEntities(t.data.Rules, 25),
	}
}

func (t *Tracker) Reset() {
	t.mu.Lock()
	t.data = newEmptyData()
	t.seenConns = map[string]connWatermark{}
	t.dirty = true
	t.mu.Unlock()
	t.Flush()
}

func (t *Tracker) Flush() {
	if t.filePath == "" {
		return
	}
	t.mu.Lock()
	if !t.dirty {
		t.mu.Unlock()
		return
	}
	payload, err := json.Marshal(t.data)
	if err != nil {
		t.mu.Unlock()
		return
	}
	t.dirty = false
	t.lastFlush = time.Now()
	t.mu.Unlock()

	_ = config.WriteFileAtomic(t.filePath, payload, 0o600)
}

func (t *Tracker) loadFromDisk() {
	raw, err := os.ReadFile(t.filePath)
	if err != nil {
		return
	}
	var loaded persistedData
	if err := json.Unmarshal(raw, &loaded); err != nil {
		return
	}
	if loaded.Hourly == nil {
		loaded.Hourly = map[string]*TrafficBucket{}
	}
	if loaded.Daily == nil {
		loaded.Daily = map[string]*TrafficBucket{}
	}
	if loaded.Clients == nil {
		loaded.Clients = map[string]*EntityUsage{}
	}
	if loaded.Proxies == nil {
		loaded.Proxies = map[string]*EntityUsage{}
	}
	if loaded.Rules == nil {
		loaded.Rules = map[string]*EntityUsage{}
	}
	t.data = loaded
}

func (t *Tracker) pruneLocked() {
	pruneBuckets(t.data.Hourly, maxHourlySlots)
	pruneBuckets(t.data.Daily, maxDailySlots)
	pruneEntities(t.data.Clients, maxTrackedKeys)
	pruneEntities(t.data.Proxies, maxTrackedKeys)
	pruneEntities(t.data.Rules, maxTrackedKeys)
}

func addBucket(m map[string]*TrafficBucket, key string, up, down int64) {
	b, ok := m[key]
	if !ok {
		b = &TrafficBucket{Key: key}
		m[key] = b
	}
	b.Upload += up
	b.Download += down
}

func addEntityUsage(m map[string]*EntityUsage, key string, up, down int64, isNew bool, now time.Time) {
	u, ok := m[key]
	if !ok {
		u = &EntityUsage{Key: key}
		m[key] = u
	}
	u.Upload += up
	u.Download += down
	if isNew {
		u.Connections++
	}
	u.LastSeen = now.UTC()
}

func sortedBuckets(m map[string]*TrafficBucket, limit int) []TrafficBucket {
	out := make([]TrafficBucket, 0, len(m))
	for _, b := range m {
		out = append(out, *b)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Key < out[j].Key
	})
	if len(out) > limit {
		out = out[len(out)-limit:]
	}
	return out
}

func topEntities(m map[string]*EntityUsage, limit int) []EntityUsage {
	out := make([]EntityUsage, 0, len(m))
	for _, e := range m {
		out = append(out, *e)
	}
	sort.Slice(out, func(i, j int) bool {
		ti := out[i].Upload + out[i].Download
		tj := out[j].Upload + out[j].Download
		if ti != tj {
			return ti > tj
		}
		return out[i].LastSeen.After(out[j].LastSeen)
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

func pruneBuckets(m map[string]*TrafficBucket, limit int) {
	if len(m) <= limit {
		return
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys[:len(keys)-limit] {
		delete(m, k)
	}
}

func pruneEntities(m map[string]*EntityUsage, limit int) {
	if len(m) <= limit {
		return
	}
	all := topEntities(m, len(m))
	for _, stale := range all[limit:] {
		delete(m, stale.Key)
	}
}
