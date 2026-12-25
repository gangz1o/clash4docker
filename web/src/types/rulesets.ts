export interface RuleSetBinding {
  id: string;
  name: string;
  source: string;
  behavior: string;
  format: string;
  url: string;
  target: string;
  noResolve?: boolean;
  interval: number;
  enabled: boolean;
  comment?: string;
}

export interface RuleSetSource {
  id: string;
  name: string;
  repo: string;
  branch: string;
  description: string;
}

export interface RuleSetCatalogEntry {
  id: string;
  source: string;
  name: string;
  title: string;
  category: string;
  behavior: string;
  format: string;
  url: string;
  previewUrl?: string;
  description?: string;
  suggestedTarget?: string;
}

export interface RuleSetBrowseResult {
  source: string;
  synced: boolean;
  fetchedAt?: string;
  total: number;
  items: RuleSetCatalogEntry[];
}

export interface RuleProviderEntryItem {
  line: number;
  value: string;
}

export interface RuleProviderInspectResult {
  name: string;
  type: string;
  behavior: string;
  format: string;
  url?: string;
  path?: string;
  source: 'inline' | 'file' | 'cache' | 'remote' | string;
  total: number;
  matched: number;
  offset: number;
  limit: number;
  items: RuleProviderEntryItem[];
}

export interface RuleProviderSearchHit {
  name: string;
  behavior: string;
  format: string;
  total: number;
  matched: number;
  samples: string[];
}

export interface RuleProviderSearchResult {
  query: string;
  scanned: number;
  skipped: number;
  totalMatches: number;
  results: RuleProviderSearchHit[];
}
