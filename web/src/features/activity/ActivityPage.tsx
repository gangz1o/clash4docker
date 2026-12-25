import { useState } from 'react';
import { PageHeader } from '@/components/ui/PageHeader';
import { SegmentedControl } from '@/components/ui/SegmentedControl';
import { ConnectionsTable } from '@/features/activity/ConnectionsTable';
import { LogsViewer } from '@/features/activity/LogsViewer';

type ActivityTab = 'connections' | 'logs';

const OPTIONS: { value: ActivityTab; label: string }[] = [
  { value: 'connections', label: '实时连接' },
  { value: 'logs', label: '运行日志' },
];

export function ActivityPage() {
  const [tab, setTab] = useState<ActivityTab>('connections');

  return (
    <div className="space-y-4">
      <PageHeader
        title="连接与日志"
        subtitle="实时观测活跃流量链路、内核日志以及订阅更新审计记录"
        actions={<SegmentedControl options={OPTIONS} value={tab} onChange={setTab} />}
      />

      {tab === 'connections' ? <ConnectionsTable /> : <LogsViewer />}
    </div>
  );
}
