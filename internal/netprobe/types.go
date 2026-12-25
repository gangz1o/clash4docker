package netprobe

import "time"

// IPProfile describes a detected public IP address and its GeoIP/ASN metadata.
type IPProfile struct {
	IP          string `json:"ip"`
	Version     string `json:"version"` // "v4" | "v6"
	Country     string `json:"country,omitempty"`
	CountryCode string `json:"countryCode,omitempty"`
	Region      string `json:"region,omitempty"`
	City        string `json:"city,omitempty"`
	ASN         string `json:"asn,omitempty"`
	Org         string `json:"org,omitempty"`
	Source      string `json:"source,omitempty"`
	LatencyMs   int64  `json:"latencyMs,omitempty"`
	Error       string `json:"error,omitempty"`
}

// DualStackResult holds IPv4 and IPv6 egress results for one channel.
type DualStackResult struct {
	IPv4 *IPProfile `json:"ipv4,omitempty"`
	IPv6 *IPProfile `json:"ipv6,omitempty"`
}

// DualStackAssessment summarizes split-routing and IPv6 leak posture.
type DualStackAssessment struct {
	Level   string `json:"level"` // "ok" | "warn" | "info"
	Code    string `json:"code"`
	Message string `json:"message"`
}

// EgressReport compares proxy exit vs container direct exit across IPv4 and IPv6.
type EgressReport struct {
	CheckedAt    time.Time           `json:"checkedAt"`
	ProxyRunning bool                `json:"proxyRunning"`
	Proxy        DualStackResult     `json:"proxy"`
	Direct       DualStackResult     `json:"direct"`
	Assessment   DualStackAssessment `json:"assessment"`
	Cached       bool                `json:"cached"`
}

// PurityReport represents on-demand IP risk / residential vs datacenter classification.
type PurityReport struct {
	CheckedAt    time.Time `json:"checkedAt"`
	IP           string    `json:"ip"`
	IPType       string    `json:"ipType"`    // residential | datacenter | business | education | government | unknown
	RiskLevel    string    `json:"riskLevel"` // low | medium | high | unknown
	RiskScore    string    `json:"riskScore,omitempty"`
	IsDatacenter bool      `json:"isDatacenter"`
	IsProxy      bool      `json:"isProxy"`
	IsVPN        bool      `json:"isVpn"`
	IsTor        bool      `json:"isTor"`
	IsAbuser     bool      `json:"isAbuser"`
	IsBogon      bool      `json:"isBogon"`
	ASN          string    `json:"asn,omitempty"`
	Company      string    `json:"company,omitempty"`
	CountryCode  string    `json:"countryCode,omitempty"`
	Country      string    `json:"country,omitempty"`
	Source       string    `json:"source"`
	Error        string    `json:"error,omitempty"`
	Cached       bool      `json:"cached"`
}

// ConnectivityTarget describes a single website availability & latency probe.
type ConnectivityTarget struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Group      string `json:"group"` // "direct" | "proxy"
	URL        string `json:"url"`
	Reachable  bool   `json:"reachable"`
	StatusCode int    `json:"statusCode,omitempty"`
	LatencyMs  int64  `json:"latencyMs,omitempty"`
	Error      string `json:"error,omitempty"`
}

// ConnectivityReport contains concurrent reachability results for key domestic/overseas targets.
type ConnectivityReport struct {
	CheckedAt    time.Time            `json:"checkedAt"`
	ProxyRunning bool                 `json:"proxyRunning"`
	Items        []ConnectivityTarget `json:"items"`
	Cached       bool                 `json:"cached"`
}
