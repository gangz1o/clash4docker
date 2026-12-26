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
	"github.com/gangz1o/clash4docker/internal/memguard"
	"github.com/gangz1o/clash4docker/internal/mihomo"
	"github.com/gangz1o/clash4docker/internal/netutil"
)

const (
	sampleInterval         = 5 * time.Second
	tightSampleInterval    = 10 * time.Second
	idleSampleInterval     = 30 * time.Second
	idleQuietThreshold     = 15 * time.Second
	flushInterval          = 60 * time.Second
	maxHourlySlots         = 48
	maxDailySlots          = 30
	maxTrackedKeys         = 200
	pruneHysteresis        = 16
	streamBatchSize        = 64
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
	gen      uint64
}

type connProvider interface {
	IsRunning() bool
	StreamConnectionsSlim(ctx context.Context, visit func(item *mihomo.SlimConnectionItem)) error
	TrafficEndpoint() (baseURL, secret string)
}

type supervisorAdapter struct {
	sup *mihomo.Supervisor
}

func (a supervisorAdapter) IsRunning() bool {
	return a.sup != nil && a.sup.Status().Running
}

func (a supervisorAdapter) StreamConnectionsSlim(ctx context.Context, visit func(item *mihomo.SlimConnectionItem)) error {
	return a.sup.Client().StreamConnectionsSlim(ctx, visit)
}

func (a supervisorAdapter) TrafficEndpoint() (string, string) {
	if a.sup == nil || a.sup.Client() == nil {
		return "", ""
	}
	c := a.sup.Client()
	return c.BaseURL(), c.Secret()
}

// Tracker combines Mihomo's 1s /traffic stream (for accurate total & hourly/daily volume
// including short-lived <5s connections) with adaptive /connections sampling (5s active,
// 30s idle backoff) for per-client, per-proxy, and per-rule rankings.
type Tracker struct {
	filePath string
	provider connProvider

	mu              sync.Mutex
	data            persistedData
	seenConns       map[string]connWatermark
	seenConnsPeak   int
	connGen         uint64
	cachedHourSlot  int64
	cachedHourKey   string
	cachedDayKey    string
	dirty           bool
	lastFlush       time.Time
	lastSampleAt    time.Time
	nowFunc         func() time.Time
	trafficStreamUp atomic.Bool
	lastTrafficNano atomic.Int64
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

	interval := sampleInterval
	if memguard.IsTightMemory() {
		interval = tightSampleInterval
	}
	sampleTicker := time.NewTicker(interval)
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
			if t.shouldSkipIdleSample() {
				continue
			}
			ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
			t.SampleOnce(ctx)
			cancel()
		case <-flushTicker.C:
			t.Flush()
		}
	}
}

func (t *Tracker) shouldSkipIdleSample() bool {
	// Only throttle when the 1s /traffic stream is healthy and confirms zero traffic recently.
	if !t.trafficStreamUp.Load() {
		return false
	}
	now := t.nowFunc()
	lastTraffic := t.lastTrafficNano.Load()
	if lastTraffic > 0 && now.Sub(time.Unix(0, lastTraffic)) < idleQuietThreshold {
		return false
	}
	t.mu.Lock()
	activeCount := len(t.seenConns)
	lastSample := t.lastSampleAt
	t.mu.Unlock()
	if activeCount > 0 || lastSample.IsZero() {
		return false
	}
	return now.Sub(lastSample) < idleSampleInterval
}

// runTrafficStream subscribes to Mihomo's GET /traffic NDJSON stream (1 sample/sec)
// so short-lived connections (<5s) are never lost from total/hourly/daily traffic accounting.
func (t *Tracker) runTrafficStream(ctx context.Context) {
	defer t.trafficStreamUp.Store(false)
	if t.provider == nil {
		return
	}
	client := &http.Client{Transport: netutil.LoopbackTransport()}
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
			scanner.Buffer(make([]byte, 0, 4*1024), 64*1024)
			for scanner.Scan() {
				line := scanner.Bytes()
				up, down, ok := parseTrafficLine(line)
				if !ok {
					var tick struct {
						Up   int64 `json:"up"`
						Down int64 `json:"down"`
					}
					if err := json.Unmarshal(line, &tick); err == nil {
						up, down, ok = tick.Up, tick.Down, true
					}
				}
				if ok && (up > 0 || down > 0) {
					t.RecordTrafficDelta(up, down)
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

// parseTrafficLine is a zero-allocation fast parser for Mihomo's 1Hz `{"up":N,"down":M}` frames.
func parseTrafficLine(line []byte) (up, down int64, ok bool) {
	upVal, okUp := extractJSONIntField(line, `"up"`)
	downVal, okDown := extractJSONIntField(line, `"down"`)
	if !okUp || !okDown {
		return 0, 0, false
	}
	return upVal, downVal, true
}

func extractJSONIntField(b []byte, quotedKey string) (int64, bool) {
	kLen := len(quotedKey)
	for i := 0; i+kLen < len(b); i++ {
		if b[i] != quotedKey[0] {
			continue
		}
		match := true
		for j := 1; j < kLen; j++ {
			if b[i+j] != quotedKey[j] {
				match = false
				break
			}
		}
		if !match {
			continue
		}
		p := i + kLen
		for p < len(b) && (b[p] == ' ' || b[p] == '\t') {
			p++
		}
		if p >= len(b) || b[p] != ':' {
			continue
		}
		p++
		for p < len(b) && (b[p] == ' ' || b[p] == '\t') {
			p++
		}
		if p >= len(b) || b[p] < '0' || b[p] > '9' {
			return 0, false
		}
		var n int64
		for p < len(b) && b[p] >= '0' && b[p] <= '9' {
			n = n*10 + int64(b[p]-'0')
			p++
		}
		return n, true
	}
	return 0, false
}

// hourDayKeysLocked caches YYYY-MM-DDTHH and YYYY-MM-DD strings across the current hour
// to avoid allocating two formatted strings every second on the /traffic hot path.
func (t *Tracker) hourDayKeysLocked(now time.Time) (string, string) {
	// Include local zone offset in the slot key so timezone changes never return stale keys.
	_, offset := now.Zone()
	slot := (now.Unix() + int64(offset)) / 3600
	if t.cachedHourKey != "" && t.cachedHourSlot == slot {
		return t.cachedHourKey, t.cachedDayKey
	}
	t.cachedHourSlot = slot
	t.cachedHourKey = now.Format("2006-01-02T15")
	t.cachedDayKey = now.Format("2006-01-02")
	return t.cachedHourKey, t.cachedDayKey
}

// RecordTrafficDelta accumulates per-second bytes reported by Mihomo's /traffic stream.
func (t *Tracker) RecordTrafficDelta(up, down int64) {
	if up <= 0 && down <= 0 {
		return
	}
	now := t.nowFunc()
	t.lastTrafficNano.Store(now.UnixNano())

	t.mu.Lock()
	defer t.mu.Unlock()
	hourKey, dayKey := t.hourDayKeysLocked(now)
	t.data.TotalUpload += up
	t.data.TotalDownload += down
	addedH := addBucket(t.data.Hourly, hourKey, up, down)
	addedD := addBucket(t.data.Daily, dayKey, up, down)
	t.data.UpdatedAt = now.UTC()
	if addedH {
		pruneBuckets(t.data.Hourly, maxHourlySlots)
	}
	if addedD {
		pruneBuckets(t.data.Daily, maxDailySlots)
	}
	t.dirty = true
}

// SampleOnce streams active connections in bounded 64-item batches and accumulates positive byte deltas
// without allocating a full connection slice or per-sample activeIDs map.
func (t *Tracker) SampleOnce(ctx context.Context) {
	if t.provider == nil || !t.provider.IsRunning() {
		return
	}
	now := t.nowFunc()

	t.mu.Lock()
	t.connGen++
	gen := t.connGen
	t.mu.Unlock()

	var (
		batch          [streamBatchSize]mihomo.SlimConnectionItem
		batchLen       int
		deltaUpTotal   int64
		deltaDownTotal int64
		touched        bool
	)

	flushBatch := func() {
		if batchLen == 0 {
			return
		}
		t.mu.Lock()
		dUp, dDown := t.ingestBatchLocked(batch[:batchLen], gen, now)
		t.mu.Unlock()
		deltaUpTotal += dUp
		deltaDownTotal += dDown
		if dUp > 0 || dDown > 0 {
			touched = true
		}
		batchLen = 0
	}

	err := t.provider.StreamConnectionsSlim(ctx, func(item *mihomo.SlimConnectionItem) {
		dst := &batch[batchLen]
		dst.ID = item.ID
		dst.Metadata.SourceIP = item.Metadata.SourceIP
		dst.Upload = item.Upload
		dst.Download = item.Download
		dst.Rule = item.Rule
		dst.RulePayload = item.RulePayload
		// Keep only Chains[0] (final outbound proxy) to avoid cloning entire chain slices.
		if len(item.Chains) > 0 {
			dst.Chains = append(dst.Chains[:0], item.Chains[0])
		} else {
			dst.Chains = dst.Chains[:0]
		}
		batchLen++
		if batchLen == streamBatchSize {
			flushBatch()
		}
	})
	if err != nil {
		return
	}
	flushBatch()

	t.mu.Lock()
	t.finishSampleLocked(gen, deltaUpTotal, deltaDownTotal, touched, now)
	t.mu.Unlock()
}

// RecordConnections ingests a full connection list snapshot, computing incremental byte deltas safely.
func (t *Tracker) RecordConnections(conns []mihomo.ConnectionItem) {
	slim := make([]mihomo.SlimConnectionItem, len(conns))
	for i, c := range conns {
		slim[i] = mihomo.SlimConnectionItem{
			ID:          c.ID,
			Metadata:    mihomo.SlimConnectionMetadata{SourceIP: c.Metadata.SourceIP},
			Upload:      c.Upload,
			Download:    c.Download,
			Chains:      c.Chains,
			Rule:        c.Rule,
			RulePayload: c.RulePayload,
		}
	}
	t.RecordSlimConnections(slim)
}

// RecordSlimConnections ingests a slim connection list snapshot, computing incremental byte deltas safely
// using a generation counter (zero activeIDs map allocation) and shrinking seenConns after bursts.
func (t *Tracker) RecordSlimConnections(conns []mihomo.SlimConnectionItem) {
	now := t.nowFunc()

	t.mu.Lock()
	defer t.mu.Unlock()
	t.connGen++
	gen := t.connGen
	dUp, dDown := t.ingestBatchLocked(conns, gen, now)
	t.finishSampleLocked(gen, dUp, dDown, dUp > 0 || dDown > 0, now)
}

func (t *Tracker) ingestBatchLocked(conns []mihomo.SlimConnectionItem, gen uint64, now time.Time) (deltaUpTotal, deltaDownTotal int64) {
	for i := range conns {
		c := &conns[i]
		if c.ID == "" {
			continue
		}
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
		t.seenConns[c.ID] = connWatermark{upload: c.Upload, download: c.Download, gen: gen}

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
	return deltaUpTotal, deltaDownTotal
}

func (t *Tracker) finishSampleLocked(gen uint64, deltaUpTotal, deltaDownTotal int64, touched bool, now time.Time) {
	t.lastSampleAt = now
	if len(t.seenConns) > t.seenConnsPeak {
		t.seenConnsPeak = len(t.seenConns)
	}

	// Evict closed connections using generation watermark (zero activeIDs map allocation).
	for id, wm := range t.seenConns {
		if wm.gen != gen {
			delete(t.seenConns, id)
		}
	}

	// Reclaim Go map bucket memory after traffic/connection bursts subside.
	if (len(t.seenConns) == 0 && t.seenConnsPeak > 64) ||
		(t.seenConnsPeak > 256 && len(t.seenConns) < t.seenConnsPeak/4) {
		shrunk := make(map[string]connWatermark, len(t.seenConns))
		for k, v := range t.seenConns {
			shrunk[k] = v
		}
		t.seenConns = shrunk
		t.seenConnsPeak = len(shrunk)
	}

	if deltaUpTotal > 0 || deltaDownTotal > 0 {
		t.lastTrafficNano.Store(now.UnixNano())
	}

	// When the live /traffic stream is active, totals/hourly/daily are accounted authoritatively there
	// to avoid double-counting while still capturing short-lived connections.
	if !t.trafficStreamUp.Load() && (deltaUpTotal > 0 || deltaDownTotal > 0) {
		hourKey, dayKey := t.hourDayKeysLocked(now)
		t.data.TotalUpload += deltaUpTotal
		t.data.TotalDownload += deltaDownTotal
		addBucket(t.data.Hourly, hourKey, deltaUpTotal, deltaDownTotal)
		addBucket(t.data.Daily, dayKey, deltaUpTotal, deltaDownTotal)
		t.data.UpdatedAt = now.UTC()
		t.pruneLocked()
		t.dirty = true
	} else if touched || deltaUpTotal > 0 || deltaDownTotal > 0 {
		t.data.UpdatedAt = now.UTC()
		t.pruneEntitiesLocked()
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
	t.seenConnsPeak = 0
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
	t.pruneEntitiesLocked()
}

func (t *Tracker) pruneEntitiesLocked() {
	pruneEntities(t.data.Clients, maxTrackedKeys)
	pruneEntities(t.data.Proxies, maxTrackedKeys)
	pruneEntities(t.data.Rules, maxTrackedKeys)
}

func addBucket(m map[string]*TrafficBucket, key string, up, down int64) bool {
	b, ok := m[key]
	if !ok {
		b = &TrafficBucket{Key: key}
		m[key] = b
	}
	b.Upload += up
	b.Download += down
	return !ok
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
	if len(m) <= limit+pruneHysteresis {
		return
	}
	all := topEntities(m, len(m))
	for _, stale := range all[limit:] {
		delete(m, stale.Key)
	}
}
