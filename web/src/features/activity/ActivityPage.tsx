import { useState } from 'react';
import { PageHeader } from '@/components/ui/PageHeader';
import { SegmentedControl } from '@/components/ui/SegmentedControl';
import { ConnectionsTable } from '@/features/activity/ConnectionsTable';
import { LanDevicesPanel } from '@/features/activity/LanDevicesPanel';
import { LogsViewer } from '@/features/activity/LogsViewer';

type ActivityTab = 'connections' | 'devices' | 'logs';

const OPTIONS: { value: ActivityTab; label: string }[] = [
  { value: 'connections', label: '实时连接' },
  { value: 'devices', label: '局域网设备与统计' },
  { value: 'logs', label: '运行日志' },
];

export function ActivityPage() {
  const [tab, setTab] = useState<ActivityTab>('connections');

  return (
    <div className="space-y-4">
      <PageHeader
        title="连接与日志"
        subtitle="实时观测活跃流量链路、按局域网终端统计与分流、以及内核日志审计"
        actions={<SegmentedControl options={OPTIONS} value={tab} onChange={setTab} />}
      />

      {tab === 'connections' ? <ConnectionsTable /> : null}
      {tab === 'devices' ? <LanDevicesPanel /> : null}
      {tab === 'logs' ? <LogsViewer /> : null}
    </div>
  );
}
