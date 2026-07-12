/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { SystemBehaviorSection } from '../general/system-behavior-section'
import { ChannelReliabilitySettingsSection } from '../integrations/channel-reliability-settings-section'
import { EmailSettingsSection } from '../integrations/email-settings-section'
import { MonitoringSettingsSection } from '../integrations/monitoring-settings-section'
import { WorkerSettingsSection } from '../integrations/worker-settings-section'
import { LogSettingsSection } from '../maintenance/log-settings-section'
import { PerformanceSection } from '../maintenance/performance-section'
import { UpdateCheckerSection } from '../maintenance/update-checker-section'
import type { OperationsSettings } from '../types'
import { createSectionRegistry } from '../utils/section-registry'
import { ConcurrencySection } from './concurrency-section'
import { DEFAULT_MONITOR_ALERT_VALUES } from './monitor-alert-defaults'
import { MonitorAlertSection } from './monitor-alert-section'
import { RegionBlockSection } from './region-block-section'
import { SurpriseDaySection } from './surprise-day-section'
import { TimeDynamicRatioSection } from './time-dynamic-ratio-section'
import { TrajectorySection } from './trajectory-section'

const OPERATIONS_SECTIONS = [
  {
    id: 'behavior',
    titleKey: 'System Behavior',
    build: (settings: OperationsSettings) => (
      <SystemBehaviorSection
        defaultValues={{
          DefaultCollapseSidebar: settings.DefaultCollapseSidebar,
          DemoSiteEnabled: settings.DemoSiteEnabled,
          SelfUseModeEnabled: settings.SelfUseModeEnabled,
        }}
      />
    ),
  },
  {
    id: 'alerts',
    titleKey: 'Monitoring & Alerts',
    build: (settings: OperationsSettings) => (
      <MonitoringSettingsSection
        defaultValues={{
          QuotaRemindThreshold: settings.QuotaRemindThreshold,
          'perf_metrics_setting.enabled':
            settings['perf_metrics_setting.enabled'] ?? true,
          'perf_metrics_setting.flush_interval':
            settings['perf_metrics_setting.flush_interval'] ?? 5,
          'perf_metrics_setting.bucket_time':
            settings['perf_metrics_setting.bucket_time'] ?? 'hour',
          'perf_metrics_setting.retention_days':
            settings['perf_metrics_setting.retention_days'] ?? 0,
        }}
      />
    ),
  },
  {
    id: 'monitor-alert',
    titleKey: 'Monitor alerts',
    build: (settings: OperationsSettings) => (
      <MonitorAlertSection
        defaultValues={
          Object.fromEntries(
            Object.entries(DEFAULT_MONITOR_ALERT_VALUES).map(
              ([key, fallback]) => [
                key,
                settings[key as keyof OperationsSettings] ?? fallback,
              ]
            )
          ) as typeof DEFAULT_MONITOR_ALERT_VALUES
        }
      />
    ),
  },
  {
    id: 'concurrency',
    titleKey: 'User concurrency limits',
    build: () => <ConcurrencySection />,
  },
  {
    id: 'time-dynamic-ratio',
    titleKey: 'Time dynamic ratio',
    build: () => <TimeDynamicRatioSection />,
  },
  {
    id: 'region-block',
    titleKey: 'Region access restriction',
    build: () => <RegionBlockSection />,
  },
  {
    id: 'channel-health-cooldown',
    titleKey: 'Channel health & cooldown',
    build: (settings: OperationsSettings) => (
      <ChannelReliabilitySettingsSection
        defaultValues={{
          HealthConfig: settings.HealthConfig,
          CooldownConfig: settings.CooldownConfig,
        }}
      />
    ),
  },
  {
    id: 'surprise-day',
    titleKey: 'Surprise day',
    build: (settings: OperationsSettings) => (
      <SurpriseDaySection
        defaultValues={{
          'surprise_day_setting.enabled':
            settings['surprise_day_setting.enabled'],
          'surprise_day_setting.visibility':
            settings['surprise_day_setting.visibility'],
          'surprise_day_setting.top1_refund_percent':
            settings['surprise_day_setting.top1_refund_percent'],
          'surprise_day_setting.top2_refund_percent':
            settings['surprise_day_setting.top2_refund_percent'],
          'surprise_day_setting.top3_refund_percent':
            settings['surprise_day_setting.top3_refund_percent'],
          'surprise_day_setting.lucky_draw_count':
            settings['surprise_day_setting.lucky_draw_count'],
          'surprise_day_setting.lucky_draw_quota':
            settings['surprise_day_setting.lucky_draw_quota'],
          'surprise_day_setting.settlement_hour':
            settings['surprise_day_setting.settlement_hour'],
          'surprise_day_setting.settlement_minute':
            settings['surprise_day_setting.settlement_minute'],
          'surprise_day_setting.timezone':
            settings['surprise_day_setting.timezone'],
          'surprise_day_setting.exclude_user_ids':
            settings['surprise_day_setting.exclude_user_ids'],
        }}
      />
    ),
  },
  {
    id: 'trajectory',
    titleKey: 'Trajectory Collection',
    build: (settings: OperationsSettings) => (
      <TrajectorySection
        defaultValues={{
          trajectory_collection_enabled: settings.trajectory_collection_enabled,
          trajectory_admin_only: settings.trajectory_admin_only,
          trajectory_collect_all_models: settings.trajectory_collect_all_models,
          trajectory_allowed_models: settings.trajectory_allowed_models,
          trajectory_allowed_efforts: settings.trajectory_allowed_efforts,
          trajectory_auto_pack_enabled: settings.trajectory_auto_pack_enabled,
          trajectory_inject_enabled: settings.trajectory_inject_enabled,
        }}
      />
    ),
  },
  {
    id: 'email',
    titleKey: 'SMTP Email',
    build: (settings: OperationsSettings) => (
      <EmailSettingsSection
        defaultValues={{
          SMTPServer: settings.SMTPServer,
          SMTPPort: settings.SMTPPort,
          SMTPAccount: settings.SMTPAccount,
          SMTPFrom: settings.SMTPFrom,
          SMTPToken: settings.SMTPToken,
          SMTPSSLEnabled: settings.SMTPSSLEnabled,
          SMTPStartTLSEnabled: settings.SMTPStartTLSEnabled,
          SMTPInsecureSkipVerify: settings.SMTPInsecureSkipVerify,
          SMTPForceAuthLogin: settings.SMTPForceAuthLogin,
        }}
      />
    ),
  },
  {
    id: 'worker',
    titleKey: 'Worker Proxy',
    build: (settings: OperationsSettings) => (
      <WorkerSettingsSection
        defaultValues={{
          WorkerUrl: settings.WorkerUrl,
          WorkerValidKey: settings.WorkerValidKey,
          WorkerAllowHttpImageRequestEnabled:
            settings.WorkerAllowHttpImageRequestEnabled,
        }}
      />
    ),
  },
  {
    id: 'logs',
    titleKey: 'Log Maintenance',
    build: (settings: OperationsSettings) => (
      <LogSettingsSection
        defaultEnabled={Boolean(settings.LogConsumeEnabled)}
      />
    ),
  },
  {
    id: 'performance',
    titleKey: 'Performance',
    build: (settings: OperationsSettings) => (
      <PerformanceSection
        defaultValues={{
          'performance_setting.disk_cache_enabled':
            settings['performance_setting.disk_cache_enabled'] ?? false,
          'performance_setting.disk_cache_threshold_mb':
            settings['performance_setting.disk_cache_threshold_mb'] ?? 10,
          'performance_setting.disk_cache_max_size_mb':
            settings['performance_setting.disk_cache_max_size_mb'] ?? 1024,
          'performance_setting.disk_cache_path':
            settings['performance_setting.disk_cache_path'] ?? '',
          'performance_setting.monitor_enabled':
            settings['performance_setting.monitor_enabled'] ?? false,
          'performance_setting.monitor_cpu_threshold':
            settings['performance_setting.monitor_cpu_threshold'] ?? 90,
          'performance_setting.monitor_memory_threshold':
            settings['performance_setting.monitor_memory_threshold'] ?? 90,
          'performance_setting.monitor_disk_threshold':
            settings['performance_setting.monitor_disk_threshold'] ?? 95,
        }}
      />
    ),
  },
  {
    id: 'update-checker',
    titleKey: 'System maintenance',
    build: (
      _settings: OperationsSettings,
      currentVersion?: string | null,
      startTime?: number | null
    ) => (
      <UpdateCheckerSection
        currentVersion={currentVersion}
        startTime={startTime}
      />
    ),
  },
] as const

export type OperationsSectionId = (typeof OPERATIONS_SECTIONS)[number]['id']

const operationsRegistry = createSectionRegistry<
  OperationsSectionId,
  OperationsSettings,
  [string | null | undefined, number | null | undefined]
>({
  sections: OPERATIONS_SECTIONS,
  defaultSection: 'behavior',
  basePath: '/system-settings/operations',
  urlStyle: 'path',
})

export const OPERATIONS_SECTION_IDS = operationsRegistry.sectionIds
export const OPERATIONS_DEFAULT_SECTION = operationsRegistry.defaultSection
export const getOperationsSectionNavItems =
  operationsRegistry.getSectionNavItems
export const getOperationsSectionContent = operationsRegistry.getSectionContent
export const getOperationsSectionMeta = operationsRegistry.getSectionMeta
