import { Field, Input, PasswordInput, Select } from '@/components/ui/Field';
import { Switch } from '@/components/ui/Switch';
import type { HomeEndpoint, HomeProtocol } from '@/types/home';

const SS_CIPHERS = [
  { value: 'aes-256-gcm', label: 'aes-256-gcm（通用兼容）' },
  { value: 'chacha20-ietf-poly1305', label: 'chacha20-ietf-poly1305（低功耗路由推荐）' },
  { value: '2022-blake3-aes-128-gcm', label: '2022-blake3-aes-128-gcm（SS-2022）' },
  { value: '2022-blake3-aes-256-gcm', label: '2022-blake3-aes-256-gcm（SS-2022）' },
];

interface HomeProtocolFieldsProps {
  protocol: HomeProtocol;
  draft: Partial<HomeEndpoint>;
  onPatch: (patch: Partial<HomeEndpoint>) => void;
}

export function HomeProtocolFields({ protocol, draft, onPatch }: HomeProtocolFieldsProps) {
  if (protocol === 'snell') {
    return (
      <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
        <Field label="预共享密钥 (PSK)" hint="留空自动生成强随机密钥">
          <PasswordInput
            value={draft.psk ?? ''}
            onChange={(e) => onPatch({ psk: e.target.value })}
            placeholder="自动生成"
          />
        </Field>
        <Field label="Snell 版本">
          <Select
            value={String(draft.snellVersion ?? 4)}
            onChange={(e) => onPatch({ snellVersion: Number(e.target.value) })}
            options={[
              { value: '4', label: 'v4（Surge 通用推荐）' },
              { value: '5', label: 'v5' },
              { value: '3', label: 'v3' },
            ]}
          />
        </Field>
      </div>
    );
  }

  if (protocol === 'shadowsocks') {
    return (
      <div className="space-y-3">
        <Field label="加密方式">
          <Select
            value={draft.cipher || 'aes-256-gcm'}
            onChange={(e) => onPatch({ cipher: e.target.value, password: '' })}
            options={SS_CIPHERS}
          />
        </Field>
        <Field label="连接密码" hint="SS-2022 需严格 16/32 字节 Base64，建议留空自动生成">
          <PasswordInput
            value={draft.password ?? ''}
            onChange={(e) => onPatch({ password: e.target.value })}
            placeholder="自动生成"
          />
        </Field>
      </div>
    );
  }

  if (protocol === 'vless') {
    return (
      <div className="space-y-3">
        <Field label="UUID（留空自动生成）">
          <Input
            value={draft.uuid ?? ''}
            onChange={(e) => onPatch({ uuid: e.target.value })}
            placeholder="自动生成 UUIDv4"
            className="mono text-xs"
          />
        </Field>
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <Field label="REALITY 回落目标">
            <Input
              value={draft.realityDest ?? ''}
              onChange={(e) => onPatch({ realityDest: e.target.value })}
              placeholder="www.apple.com:443"
            />
          </Field>
          <Field label="REALITY SNI">
            <Input
              value={draft.realitySni ?? ''}
              onChange={(e) => onPatch({ realitySni: e.target.value })}
              placeholder="www.apple.com"
            />
          </Field>
        </div>
        <Field label="X25519 私钥（留空自动生成密钥对与 ShortID）">
          <PasswordInput
            value={draft.realityPrivateKey ?? ''}
            onChange={(e) => onPatch({ realityPrivateKey: e.target.value })}
            placeholder="自动生成 X25519 密钥对"
          />
        </Field>
      </div>
    );
  }

  return (
    <div className="space-y-3">
      <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
        <Field label="认证密码（留空自动生成）">
          <PasswordInput
            value={draft.hy2Password ?? ''}
            onChange={(e) => onPatch({ hy2Password: e.target.value })}
            placeholder="自动生成"
          />
        </Field>
        <Field label="伪装 SNI（自签名证书域名）">
          <Input
            value={draft.hy2Sni ?? ''}
            onChange={(e) => onPatch({ hy2Sni: e.target.value })}
            placeholder="home.glash.local"
          />
        </Field>
      </div>
      <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
        <Field label="上行限速 Mbps（0 为不限）">
          <Input
            type="number"
            min={0}
            value={draft.hy2UpMbps ?? 0}
            onChange={(e) => onPatch({ hy2UpMbps: Number(e.target.value) || 0 })}
          />
        </Field>
        <Field label="下行限速 Mbps（0 为不限）">
          <Input
            type="number"
            min={0}
            value={draft.hy2DownMbps ?? 0}
            onChange={(e) => onPatch({ hy2DownMbps: Number(e.target.value) || 0 })}
          />
        </Field>
      </div>
      <Switch
        checked={draft.hy2Obfs === 'salamander'}
        onChange={(on) => onPatch({ hy2Obfs: on ? 'salamander' : '' })}
        label="开启 Salamander UDP 混淆（对抗运营商 UDP QoS）"
        className="rounded-card bg-well px-3.5 py-2.5"
      />
    </div>
  );
}
