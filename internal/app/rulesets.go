package app

import (
	"context"

	"github.com/gangz1o/clash4docker/internal/rulesets"
)

func (s *Service) BrowseRuleSets(ctx context.Context, source, query string, forceRefresh bool, limit int) (rulesets.BrowseResult, error) {
	proxyURL := ""
	if s.supervisor.Status().Running {
		proxyURL = s.localHTTPProxyURL()
	}
	return s.ruleBrowser.Browse(ctx, source, query, forceRefresh, proxyURL, limit)
}

func (s *Service) PreviewRuleSet(ctx context.Context, rawURL string) (string, int, error) {
	proxyURL := ""
	if s.supervisor.Status().Running {
		proxyURL = s.localHTTPProxyURL()
	}
	return s.ruleBrowser.Preview(ctx, rawURL, proxyURL)
}

func (s *Service) InspectRuleProvider(ctx context.Context, name, query string, offset, limit int) (rulesets.ProviderInspectResult, error) {
	raw, err := s.store.ReadRuntimeConfig()
	if err != nil {
		return rulesets.ProviderInspectResult{}, err
	}
	proxyURL := ""
	if s.supervisor.Status().Running {
		proxyURL = s.localHTTPProxyURL()
	}
	return s.ruleInspector.Inspect(ctx, raw, name, query, offset, limit, proxyURL)
}

func (s *Service) SearchRuleProviders(ctx context.Context, query string, maxSamples int) (rulesets.ProviderSearchResult, error) {
	raw, err := s.store.ReadRuntimeConfig()
	if err != nil {
		return rulesets.ProviderSearchResult{}, err
	}
	return s.ruleInspector.SearchAll(ctx, raw, query, maxSamples)
}
