package config

import "encoding/json"

type ChainHopMode string

const (
	ChainHopNone        ChainHopMode = "none"
	ChainHopExisting    ChainHopMode = "existing"
	ChainHopProfileNode ChainHopMode = "profile"
	ChainHopResidential ChainHopMode = "residential"
	ChainHopURI         ChainHopMode = "uri"
)

type ResidentialProxySpec struct {
	Protocol       string `yaml:"protocol" json:"protocol"` // "socks5" | "http"
	Server         string `yaml:"server" json:"server"`
	Port           int    `yaml:"port" json:"port"`
	Username       string `yaml:"username,omitempty" json:"username,omitempty"`
	Password       string `yaml:"password,omitempty" json:"password,omitempty"`
	TLS            bool   `yaml:"tls,omitempty" json:"tls,omitempty"`
	SkipCertVerify bool   `yaml:"skip_cert_verify,omitempty" json:"skipCertVerify,omitempty"`
	UDP            *bool  `yaml:"udp,omitempty" json:"udp,omitempty"`
}

type ChainHop struct {
	Mode        ChainHopMode          `yaml:"mode" json:"mode"`
	Target      string                `yaml:"target,omitempty" json:"target,omitempty"`
	ProfileID   string                `yaml:"profile_id,omitempty" json:"profileId,omitempty"`
	NodeName    string                `yaml:"node_name,omitempty" json:"nodeName,omitempty"`
	Residential *ResidentialProxySpec `yaml:"residential,omitempty" json:"residential,omitempty"`
	RawURI      string                `yaml:"raw_uri,omitempty" json:"rawUri,omitempty"`
	ParsedYAML  string                `yaml:"parsed_yaml,omitempty" json:"parsedYaml,omitempty"`
}

type ProxyChain struct {
	ID          string   `yaml:"id" json:"id"`
	Name        string   `yaml:"name" json:"name"`
	Enabled     bool     `yaml:"enabled" json:"enabled"`
	Entry       ChainHop `yaml:"entry" json:"entry"`
	Relay       ChainHop `yaml:"relay" json:"relay"`
	Exit        ChainHop `yaml:"exit" json:"exit"`
	AddToGroups []string `yaml:"add_to_groups,omitempty" json:"addToGroups"`
	Note        string   `yaml:"note,omitempty" json:"note,omitempty"`
}

func (c ProxyChain) MarshalJSON() ([]byte, error) {
	type alias ProxyChain
	out := alias(c)
	if out.AddToGroups == nil {
		out.AddToGroups = []string{}
	}
	return json.Marshal(out)
}

// ReferencesProfile reports whether any hop in this chain references a node from the given profileID.
func (c ProxyChain) ReferencesProfile(profileID string) bool {
	if profileID == "" {
		return false
	}
	for _, hop := range []ChainHop{c.Entry, c.Relay, c.Exit} {
		if hop.Mode == ChainHopProfileNode && hop.ProfileID == profileID {
			return true
		}
	}
	return false
}

func CloneChainHop(src ChainHop) ChainHop {
	out := src
	if src.Residential != nil {
		cp := *src.Residential
		if src.Residential.UDP != nil {
			u := *src.Residential.UDP
			cp.UDP = &u
		}
		out.Residential = &cp
	}
	return out
}

func CloneProxyChains(src []ProxyChain) []ProxyChain {
	if len(src) == 0 {
		return []ProxyChain{}
	}
	out := make([]ProxyChain, len(src))
	for i, ch := range src {
		cp := ch
		cp.Entry = CloneChainHop(ch.Entry)
		cp.Relay = CloneChainHop(ch.Relay)
		cp.Exit = CloneChainHop(ch.Exit)
		if len(ch.AddToGroups) > 0 {
			cp.AddToGroups = append([]string{}, ch.AddToGroups...)
		} else {
			cp.AddToGroups = []string{}
		}
		out[i] = cp
	}
	return out
}
