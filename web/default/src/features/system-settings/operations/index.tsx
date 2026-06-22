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
import { useMemo } from 'react'
import { useParams } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'
import { useStatus } from '@/hooks/use-status'
import { api } from '@/lib/api'
import { getOptionValue, useSystemOptions } from '../hooks/use-system-options'
import type { OperationsSettings } from '../types'
import {
  OPERATIONS_DEFAULT_SECTION,
  getOperationsSectionContent,
} from './section-registry.tsx'

export type ConcurrencySettingsData = {
  enabled: boolean
  free_default: number
  paid_default: number
}

export type TimeDynamicRatioRule = {
  id: string
  name: string
  enabled: boolean
  priority: number
  start_time: string
  end_time: string
  weekdays: number[]
  groups: string[]
  models: string[]
  multiplier: number
}

export type TimeDynamicRatioSettingsData = {
  enabled: boolean
  rules: TimeDynamicRatioRule[]
}

export async function getConcurrencySettings() {
  const res = await api.get<{
    success: boolean
    message: string
    data: ConcurrencySettingsData
  }>('/api/concurrency/setting')
  return res.data
}

export async function updateConcurrencySettings(data: ConcurrencySettingsData) {
  const res = await api.put<{ success: boolean; message: string }>(
    '/api/concurrency/setting',
    data
  )
  return res.data
}

export async function getTimeDynamicRatioSettings() {
  const res = await api.get<{
    success: boolean
    message: string
    data: TimeDynamicRatioSettingsData
  }>('/api/time-dynamic-ratio/')
  return res.data
}

export async function updateTimeDynamicRatioSettings(
  data: TimeDynamicRatioSettingsData
) {
  const res = await api.put<{ success: boolean; message: string }>(
    '/api/time-dynamic-ratio/',
    data
  )
  return res.data
}

export async function testMonitorAlert() {
  const res = await api.post<{ success: boolean; message: string }>(
    '/api/monitor_alert/test'
  )
  return res.data
}

export type RegionBlockSettingsData = {
  enabled: boolean
  countries: string
  whitelist: string
  scope: string
  allow_admin_pass: boolean
}

export async function getRegionBlockSettings() {
  const res = await api.get<{
    success: boolean
    message: string
    data: RegionBlockSettingsData
  }>('/api/region-block/')
  return res.data
}

export async function updateRegionBlockSettings(data: RegionBlockSettingsData) {
  const res = await api.put<{ success: boolean; message: string }>(
    '/api/region-block/',
    data
  )
  return res.data
}

const defaultOperationsSettings: OperationsSettings = {
  RetryTimes: 0,
  DefaultCollapseSidebar: false,
  DemoSiteEnabled: false,
  SelfUseModeEnabled: false,
  ChannelDisableThreshold: '',
  QuotaRemindThreshold: '',
  AutomaticDisableChannelEnabled: false,
  AutomaticEnableChannelEnabled: false,
  AutomaticDisableKeywords: '',
  AutomaticDisableStatusCodes: '401',
  AutomaticRetryStatusCodes:
    '100-199,300-399,401-407,409-499,500-503,505-523,525-599',
  'monitor_setting.auto_test_channel_enabled': false,
  'monitor_setting.auto_test_channel_minutes': 10,
  SMTPServer: '',
  SMTPPort: '',
  SMTPAccount: '',
  SMTPFrom: '',
  SMTPToken: '',
  SMTPSSLEnabled: false,
  SMTPForceAuthLogin: false,
  WorkerUrl: '',
  WorkerValidKey: '',
  WorkerAllowHttpImageRequestEnabled: false,
  LogConsumeEnabled: false,
  'performance_setting.disk_cache_enabled': false,
  'performance_setting.disk_cache_threshold_mb': 10,
  'performance_setting.disk_cache_max_size_mb': 1024,
  'performance_setting.disk_cache_path': '',
  'performance_setting.monitor_enabled': false,
  'performance_setting.monitor_cpu_threshold': 90,
  'performance_setting.monitor_memory_threshold': 90,
  'performance_setting.monitor_disk_threshold': 95,
  'perf_metrics_setting.enabled': true,
  'perf_metrics_setting.flush_interval': 5,
  'perf_metrics_setting.bucket_time': 'hour',
  'perf_metrics_setting.retention_days': 0,
  HealthConfig: '',
  CooldownConfig: '',
  'surprise_day_setting.enabled': false,
  'surprise_day_setting.visibility': 'all',
  'surprise_day_setting.top1_refund_percent': 50,
  'surprise_day_setting.top2_refund_percent': 35,
  'surprise_day_setting.top3_refund_percent': 20,
  'surprise_day_setting.lucky_draw_count': 3,
  'surprise_day_setting.lucky_draw_quota': 2500000,
  'surprise_day_setting.settlement_hour': 21,
  'surprise_day_setting.settlement_minute': 0,
  'surprise_day_setting.timezone': 'Asia/Shanghai',
  'surprise_day_setting.exclude_user_ids': '',
  trajectory_collection_enabled: false,
  trajectory_admin_only: true,
  trajectory_collect_all_models: false,
  trajectory_allowed_models: '',
  trajectory_allowed_efforts: '',
  trajectory_auto_pack_enabled: false,
  trajectory_inject_enabled: false,
}

export function OperationsSettings() {
  const { t } = useTranslation()
  const { data, isLoading } = useSystemOptions()
  const { status } = useStatus()
  const params = useParams({
    from: '/_authenticated/system-settings/operations/$section',
  })

  const settings = useMemo(
    () => getOptionValue(data?.data, defaultOperationsSettings),
    [data?.data]
  )

  if (isLoading) {
    return (
      <div className='text-muted-foreground flex h-full w-full flex-1 items-center justify-center'>
        {t('Loading maintenance settings...')}
      </div>
    )
  }

  const activeSection = (params?.section ?? OPERATIONS_DEFAULT_SECTION) as
    | 'behavior'
    | 'monitoring'
    | 'email'
    | 'worker'
    | 'logs'
    | 'performance'
    | 'update-checker'
    | 'concurrency'
    | 'time-dynamic-ratio'
    | 'surprise-day'
    | 'trajectory'
    | 'region-block'
  const sectionContent = getOperationsSectionContent(
    activeSection,
    settings,
    status?.version as string | undefined,
    status?.start_time as number | null | undefined
  )

  return (
    <div className='flex h-full w-full flex-1 flex-col'>
      <div className='faded-bottom h-full w-full overflow-y-auto scroll-smooth pe-4 pb-12'>
        <div className='space-y-4'>{sectionContent}</div>
      </div>
    </div>
  )
}
