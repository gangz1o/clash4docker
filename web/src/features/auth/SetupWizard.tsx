import { useState } from 'react';
import { glashApi } from '@/api/glash';
import { ApiError } from '@/api/http';
import { CommunityLinks } from '@/components/shell/CommunityLinks';
import { Card } from '@/components/ui/Card';
import { Field, PasswordInput } from '@/components/ui/Field';
import { useAppSession } from '@/context/AppSessionContext';
import { markJustInitialized } from '@/lib/platformRelease';
import { AuthPixelMapBackdrop } from '@/features/auth/AuthPixelMapBackdrop';
import { SetupFinishStep } from '@/features/auth/SetupFinishStep';
import { SetupHeader } from '@/features/auth/SetupHeader';
import { SetupSourceFields } from '@/features/auth/SetupSourceFields';
import { SetupWebDAVForm } from '@/features/auth/SetupWebDAVForm';
import { SetupWelcomeStep } from '@/features/auth/SetupWelcomeStep';
import {
  MAX_SETUP_FILE_BYTES, parseBackupFile, validateOptionalPorts, validateSubUrl,
  type ParsedBackup, type SetupSourceMode, type SetupStep,
} from '@/features/auth/setupHelpers';

export function SetupWizard() {
  const { auth, refreshAll } = useAppSession();
  const [step, setStep] = useState<SetupStep>('welcome');
  const [sourceMode, setSourceMode] = useState<SetupSourceMode>('subscription');
  const [profileName, setProfileName] = useState('默认订阅');
  const [nameTouched, setNameTouched] = useState(false);
  const [subUrl, setSubUrl] = useState('');
  const [subCron, setSubCron] = useState('0 */6 * * *');
  const [userAgent, setUserAgent] = useState('clash.meta');
  const [externalProxy, setExternalProxy] = useState('');
  const [rawYaml, setRawYaml] = useState('');
  const [backup, setBackup] = useState<ParsedBackup | null>(null);
  const [secret, setSecret] = useState('');
  const [setupToken, setSetupToken] = useState('');
  const [tokenPromptOpen, setTokenPromptOpen] = useState(false);
  const [allowLan, setAllowLan] = useState(true);
  const [httpPort, setHttpPort] = useState('7890');
  const [socksPort, setSocksPort] = useState('7891');
  const [mixedPort, setMixedPort] = useState('7892');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  const tokenRequired = Boolean(auth?.setupTokenRequired);
  const totalSteps = (sourceMode === 'backup' || sourceMode === 'webdav') && step !== 'welcome' ? 2 : 3;
  const activeStepIdx = step === 'welcome' ? 0 : step === 'source' ? 1 : 2;

  const ensureToken = (): boolean => {
    if (!tokenRequired || setupToken.trim()) return true;
    setTokenPromptOpen(true);
    setError('请先输入初始化口令（GLASH_SETUP_TOKEN）');
    return false;
  };

  const handleSelectSource = (mode: SetupSourceMode) => {
    setError('');
    if (!ensureToken()) return;
    setSourceMode(mode);
    if (!nameTouched && mode !== 'backup') {
      setProfileName(mode === 'subscription' ? '默认订阅' : '本地配置');
    }
    setStep('source');
  };

  const handleLoadYamlFile = async (file: File) => {
    if (file.size > MAX_SETUP_FILE_BYTES) return setError('配置文件过大，请上传不超过 16 MB 的文件');
    try {
      const content = await file.text();
      setRawYaml(content);
      if (!nameTouched) {
        const base = file.name.replace(/\.(ya?ml|txt)$/i, '').trim();
        if (base) setProfileName(base);
      }
      setError('');
    } catch {
      setError('读取文件失败');
    }
  };

  const handleLoadBackupFile = async (file: File) => {
    if (file.size > MAX_SETUP_FILE_BYTES) return setError('备份文件过大，请上传不超过 16 MB 的文件');
    try { setBackup(await parseBackupFile(file)); setError(''); }
    catch (err) { setError(err instanceof Error ? err.message : '读取备份文件失败'); }
  };

  const handleSourceNext = () => {
    setError('');
    if (sourceMode === 'subscription') {
      const res = validateSubUrl(subUrl);
      if (res.error) return setError(res.error);
      setSubUrl(res.url);
    } else if (sourceMode === 'local' && !rawYaml.trim()) {
      return setError('请粘贴配置内容或上传配置文件');
    }
    setStep('finish');
  };

  const handleApiError = (err: unknown, fallback: string) => {
    if (err instanceof ApiError && err.status === 401 && tokenRequired) setTokenPromptOpen(true);
    setError(err instanceof Error ? err.message : fallback);
  };

  const handleSkip = async () => {
    setError('');
    if (!ensureToken()) return;
    setBusy(true);
    try {
      await glashApi.completeSetup({ skip: true, setupToken: setupToken.trim() || undefined, secret: secret.trim() || undefined });
      markJustInitialized();
      await refreshAll();
    } catch (err) { handleApiError(err, '跳过引导失败'); }
    finally { setBusy(false); }
  };

  const handleRestoreBackup = async () => {
    setError('');
    if (!ensureToken()) return;
    if (!backup) return setError('请先选择备份文件');
    setBusy(true);
    try {
      await glashApi.restoreSetupBackup(backup.bundle, setupToken);
      markJustInitialized();
      await refreshAll();
    } catch (err) { handleApiError(err, '备份恢复失败'); }
    finally { setBusy(false); }
  };

  const handleFinish = async () => {
    setError('');
    if (!ensureToken()) return;
    const ports = validateOptionalPorts(httpPort, socksPort, mixedPort);
    if (ports.error) return setError(ports.error);
    setBusy(true);
    try {
      const isSub = sourceMode === 'subscription';
      await glashApi.completeSetup({
        secret: secret.trim(),
        setupToken: setupToken.trim() || undefined,
        profileName: profileName.trim() || (isSub ? '默认订阅' : '本地配置'),
        profileType: isSub ? 'subscription' : 'local',
        subUrl: isSub ? subUrl.trim() : '',
        subCron: isSub ? subCron : '',
        userAgent: isSub ? userAgent.trim() : '',
        externalProxy: isSub ? externalProxy.trim() : '',
        rawYaml: isSub ? '' : rawYaml,
        allowLan,
        httpPort: ports.httpPort,
        socksPort: ports.socksPort,
        mixedPort: ports.mixedPort,
      });
      markJustInitialized();
      await refreshAll();
    } catch (err) {
      handleApiError(err, '初始化失败，请检查配置');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="relative min-h-dvh bg-shell py-8 sm:py-12 px-4 flex items-center justify-center overflow-hidden">
      <AuthPixelMapBackdrop />
      <div className="relative z-10 w-full max-w-lg flex flex-col items-center gap-4">
        <Card className="w-full p-5 sm:p-7 space-y-6 bg-card/96 shadow-dialog border-0">
        <SetupHeader version={auth?.version} activeStepIdx={activeStepIdx} totalSteps={totalSteps} showSkip={step !== 'welcome'} busy={busy} onSkip={() => void handleSkip()} />

        {tokenRequired && step !== 'welcome' && tokenPromptOpen ? (
          <Field label="初始化口令（GLASH_SETUP_TOKEN）">
            <PasswordInput
              disabled={busy}
              value={setupToken}
              onChange={(e) => setSetupToken(e.target.value)}
              placeholder="输入环境变量 GLASH_SETUP_TOKEN"
              autoComplete="off"
            />
          </Field>
        ) : null}

        {step === 'welcome' ? (
          <SetupWelcomeStep
            setupTokenRequired={tokenRequired}
            setupToken={setupToken}
            busy={busy}
            onSetupTokenChange={(v) => { setSetupToken(v); setError(''); }}
            onSelectSource={handleSelectSource}
            onSkip={() => void handleSkip()}
          />
        ) : null}

        {step === 'source' && sourceMode === 'webdav' ? (
          <SetupWebDAVForm
            setupToken={setupToken}
            busy={busy}
            onBusyChange={setBusy}
            onError={handleApiError}
            onClearError={() => setError('')}
            onBack={() => { setError(''); setStep('welcome'); }}
            onRestored={() => { markJustInitialized(); return refreshAll(); }}
          />
        ) : null}

        {step === 'source' && sourceMode !== 'webdav' ? (
          <SetupSourceFields
            sourceMode={sourceMode}
            profileName={profileName}
            subUrl={subUrl}
            subCron={subCron}
            userAgent={userAgent}
            externalProxy={externalProxy}
            rawYaml={rawYaml}
            backup={backup}
            busy={busy}
            onProfileNameChange={(v) => { setNameTouched(true); setProfileName(v); }}
            onSubUrlChange={(v) => { setSubUrl(v); setError(''); }}
            onSubCronChange={setSubCron}
            onUserAgentChange={setUserAgent}
            onExternalProxyChange={setExternalProxy}
            onRawYamlChange={(v) => { setRawYaml(v); setError(''); }}
            onLoadYamlFile={(f) => void handleLoadYamlFile(f)}
            onLoadBackupFile={(f) => void handleLoadBackupFile(f)}
            onBack={() => { setError(''); setStep('welcome'); }}
            onNext={handleSourceNext}
            onRestoreBackup={() => void handleRestoreBackup()}
          />
        ) : null}

        {step === 'finish' ? (
          <SetupFinishStep
            sourceMode={sourceMode}
            profileName={profileName}
            secret={secret}
            allowLan={allowLan}
            httpPort={httpPort}
            socksPort={socksPort}
            mixedPort={mixedPort}
            busy={busy}
            onSecretChange={setSecret}
            onAllowLanChange={setAllowLan}
            onHttpPortChange={setHttpPort}
            onSocksPortChange={setSocksPort}
            onMixedPortChange={setMixedPort}
            onBack={() => { setError(''); setStep('source'); }}
            onSubmit={() => void handleFinish()}
          />
        ) : null}

        {error ? (
          <div className="text-xs px-3 py-2 rounded-card bg-st-err-bg text-st-err-tx break-words">
            {error}
          </div>
        ) : null}
        </Card>
        <CommunityLinks variant="auth" />
      </div>
    </div>
  );
}
