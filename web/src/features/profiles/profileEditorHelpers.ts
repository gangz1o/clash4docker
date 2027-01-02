import { glashApi } from '@/api/glash';
import { opsApi } from '@/api/ops';
import {
  applySkipCertVerifyToYaml,
  mergeProxyYamlLists,
  parseProxyBlocksFromYaml,
} from '@/features/profiles/nodeProfileYaml';
import type { ProfileEditorKind } from '@/features/profiles/ProfileEditorFields';
import type { OverrideMode, Profile, ProfileType, ProxyStrategy } from '@/types/glash';

export const PROFILE_KIND_OPTIONS: { value: ProfileEditorKind; label: string }[] = [
  { value: 'subscription', label: '远程订阅' },
  { value: 'nodes', label: '自建节点' },
  { value: 'yaml', label: '本地 YAML' },
  { value: 'composite', label: '多源融合' },
];

export function kindOfProfile(p: Profile): ProfileEditorKind {
  if (p.type === 'subscription') return 'subscription';
  if (p.type === 'composite') return 'composite';
  return p.sourceFormat === 'nodes' ? 'nodes' : 'yaml';
}

export interface ProfileEditorDraft {
  kind: ProfileEditorKind;
  name: string;
  url: string;
  cron: string;
  userAgent: string;
  proxyStrategy: ProxyStrategy;
  externalProxy: string;
  sourceIds: string[];
  overrideMode: OverrideMode;
  rawYaml: string;
  initialYaml: string;
  pendingAppend: string;
  skipCertVerify: boolean;
  activate: boolean;
  refreshAfterSave: boolean;
}

export function createInitialProfileDraft(
  editing: Profile | null,
  initialKind: ProfileEditorKind,
  hasExistingProfiles: boolean,
): ProfileEditorDraft {
  if (editing) {
    return {
      kind: kindOfProfile(editing),
      name: editing.name,
      url: editing.url ?? '',
      cron: editing.cron ?? '',
      userAgent: editing.userAgent ?? 'clash.meta',
      proxyStrategy: editing.proxyStrategy ?? 'auto',
      externalProxy: editing.externalProxy ?? '',
      sourceIds: editing.sourceIds ?? [],
      overrideMode: editing.overrideMode ?? 'global',
      rawYaml: '',
      initialYaml: '',
      pendingAppend: '',
      skipCertVerify: false,
      activate: false,
      refreshAfterSave: false,
    };
  }
  return {
    kind: initialKind,
    name: '',
    url: '',
    cron: '0 */6 * * *',
    userAgent: 'clash.meta',
    proxyStrategy: 'auto',
    externalProxy: '',
    sourceIds: [],
    overrideMode: 'global',
    rawYaml: '',
    initialYaml: '',
    pendingAppend: '',
    skipCertVerify: false,
    activate: initialKind === 'nodes' ? !hasExistingProfiles : true,
    refreshAfterSave: false,
  };
}

export function isProfileDraftDirty(
  editing: Profile | null,
  draft: ProfileEditorDraft,
): boolean {
  if (!editing) {
    return Boolean(
      draft.name.trim() || draft.url.trim() || draft.rawYaml.trim() || draft.sourceIds.length > 0,
    );
  }
  return (
    draft.name !== editing.name ||
    draft.url !== (editing.url ?? '') ||
    draft.cron !== (editing.cron ?? '') ||
    draft.userAgent !== (editing.userAgent ?? 'clash.meta') ||
    draft.proxyStrategy !== (editing.proxyStrategy ?? 'auto') ||
    draft.externalProxy !== (editing.externalProxy ?? '') ||
    draft.overrideMode !== (editing.overrideMode ?? 'global') ||
    JSON.stringify(draft.sourceIds) !== JSON.stringify(editing.sourceIds ?? []) ||
    draft.rawYaml !== draft.initialYaml ||
    Boolean(draft.pendingAppend.trim())
  );
}

export function buildProfilePayload(
  draft: ProfileEditorDraft,
): { profileType: ProfileType; payload: Partial<Profile> } {
  const {
    kind, name, url, cron, userAgent, proxyStrategy, externalProxy, sourceIds, overrideMode,
  } = draft;
  const profileType: ProfileType = kind === 'nodes' || kind === 'yaml' ? 'local' : kind;
  const defaultName =
    kind === 'composite'
      ? '融合配置'
      : kind === 'subscription'
        ? '新订阅'
        : kind === 'nodes'
          ? '自建订阅'
          : '本地配置';
  const payload: Partial<Profile> = {
    name: name.trim() || defaultName,
    type: profileType,
    sourceFormat: profileType === 'local' ? (kind === 'nodes' ? 'nodes' : 'yaml') : '',
    url: profileType === 'subscription' ? url.trim() : '',
    cron: profileType === 'subscription' ? cron.trim() : '',
    userAgent: profileType === 'subscription' ? userAgent.trim() : '',
    proxyStrategy: profileType === 'subscription' ? proxyStrategy : undefined,
    externalProxy:
      profileType === 'subscription' && proxyStrategy === 'external' ? externalProxy.trim() : '',
    sourceIds: profileType === 'composite' ? sourceIds : undefined,
    overrideMode,
  };
  return { profileType, payload };
}

export function readUploadedTextFile(
  file: File,
  onSuccess: (content: string) => void,
  onError: () => void,
): void {
  const reader = new FileReader();
  reader.onload = () => onSuccess(typeof reader.result === 'string' ? reader.result : '');
  reader.onerror = onError;
  reader.readAsText(file);
}

export async function saveProfileEditorDraft(
  editing: Profile | null,
  draft: ProfileEditorDraft,
): Promise<{ message: string; mergedYaml?: string }> {
  let effectiveYaml = draft.rawYaml;
  let mergedYaml: string | undefined;
  if (draft.kind === 'nodes' && editing && draft.pendingAppend.trim()) {
    const parsed = await opsApi.parseShareLinks(draft.pendingAppend);
    const incomingYaml = draft.skipCertVerify
      ? applySkipCertVerifyToYaml(parsed.yaml, true)
      : parsed.yaml;
    effectiveYaml = mergeProxyYamlLists(draft.rawYaml, incomingYaml);
    mergedYaml = effectiveYaml;
  }
  if (draft.kind === 'nodes' && !editing && draft.skipCertVerify && effectiveYaml.trim()) {
    const existingBlocks = parseProxyBlocksFromYaml(effectiveYaml);
    // When the user already pasted Clash YAML, the switch mutates rawYaml live;
    // only convert & inject skip-cert-verify on save for raw share-link input.
    if (existingBlocks.blocks.length === 0) {
      const parsed = await opsApi.parseShareLinks(effectiveYaml);
      effectiveYaml = applySkipCertVerifyToYaml(parsed.yaml, true);
    }
  }
  if (draft.kind === 'nodes' && !effectiveYaml.trim()) {
    throw new Error('自建节点订阅至少需要包含 1 个有效节点');
  }
  const { profileType, payload } = buildProfilePayload(draft);
  if (editing) {
    await glashApi.updateProfile(editing.id, payload, effectiveYaml, draft.activate);
    if (profileType === 'subscription' && draft.refreshAfterSave) {
      await glashApi.refreshProfile(editing.id);
      return { message: '配置源已更新并完成订阅拉取', mergedYaml };
    }
    return { message: '配置源已更新', mergedYaml };
  }
  await glashApi.createProfile(payload, effectiveYaml, draft.activate);
  return {
    message: draft.kind === 'nodes' ? '自建节点订阅已创建' : '配置源已创建',
    mergedYaml,
  };
}
