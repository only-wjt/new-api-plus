import { api } from '@/lib/api'
import { SettingsPage } from '../components/settings-page'
import type { OperationSettings } from '../types'
import {
  OPERATION_DEFAULT_SECTION,
  getOperationSectionContent,
} from './section-registry.tsx'

const defaultOperationSettings: OperationSettings = {
  'monitor_alert_setting.enabled': false,
  'monitor_alert_setting.serverchan_send_key': '',
  'monitor_alert_setting.site_name': '',
  'monitor_alert_setting.check_interval_minutes': 5,
  'monitor_alert_setting.alert_cooldown_minutes': 30,
  'monitor_alert_setting.timezone': 'Asia/Shanghai',
  'monitor_alert_setting.cpu_alert_enabled': true,
  'monitor_alert_setting.cpu_alert_threshold': 90,
  'monitor_alert_setting.memory_alert_enabled': true,
  'monitor_alert_setting.memory_alert_threshold': 85,
  'monitor_alert_setting.disk_alert_enabled': true,
  'monitor_alert_setting.disk_alert_threshold': 90,
  'monitor_alert_setting.channel_mass_fail_enabled': true,
  'monitor_alert_setting.channel_mass_fail_count': 3,
  'monitor_alert_setting.all_channel_down_enabled': true,
  'monitor_alert_setting.error_rate_alert_enabled': true,
  'monitor_alert_setting.error_rate_threshold': 30,
  'monitor_alert_setting.error_rate_min_samples': 10,
  'monitor_alert_setting.slow_request_alert_enabled': true,
  'monitor_alert_setting.slow_request_threshold_sec': 60,
  'monitor_alert_setting.slow_stream_ttfb_threshold_sec': 10,
  'monitor_alert_setting.slow_request_min_count': 5,
  'monitor_alert_setting.daily_report_enabled': false,
  'monitor_alert_setting.daily_report_hour': 8,
  'monitor_alert_setting.balance_alert_enabled': true,
  'monitor_alert_setting.low_balance_threshold': 5,
  'monitor_alert_setting.quota_exhausted_alert_enabled': true,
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
}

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

export function OperationSettings() {
  return (
    <SettingsPage
      routePath='/_authenticated/system-settings/operation/$section'
      defaultSettings={defaultOperationSettings}
      defaultSection={OPERATION_DEFAULT_SECTION}
      getSectionContent={getOperationSectionContent}
    />
  )
}
