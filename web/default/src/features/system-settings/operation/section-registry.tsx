import type { OperationSettings } from '../types'
import { createSectionRegistry } from '../utils/section-registry'
import { ConcurrencySection } from './concurrency-section'
import { MonitorAlertSection } from './monitor-alert-section'
import { SurpriseDaySection } from './surprise-day-section'
import { TimeDynamicRatioSection } from './time-dynamic-ratio-section'

const OPERATION_SECTIONS = [
  {
    id: 'concurrency',
    titleKey: 'User concurrency limits',
    descriptionKey: 'Configure per-user concurrent request limits',
    build: () => <ConcurrencySection />,
  },
  {
    id: 'time-dynamic-ratio',
    titleKey: 'Time dynamic ratio',
    descriptionKey: 'Configure time-based billing multipliers',
    build: () => <TimeDynamicRatioSection />,
  },
  {
    id: 'surprise-day',
    titleKey: 'Surprise day',
    descriptionKey: 'Configure surprise day rewards and event settlement',
    build: (settings: OperationSettings) => (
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
    id: 'monitor-alert',
    titleKey: 'Monitor alerts',
    descriptionKey: 'Configure system and channel alert notifications',
    build: (settings: OperationSettings) => (
      <MonitorAlertSection
        defaultValues={{
          'monitor_alert_setting.enabled': settings['monitor_alert_setting.enabled'],
          'monitor_alert_setting.serverchan_send_key':
            settings['monitor_alert_setting.serverchan_send_key'],
          'monitor_alert_setting.site_name':
            settings['monitor_alert_setting.site_name'],
          'monitor_alert_setting.check_interval_minutes':
            settings['monitor_alert_setting.check_interval_minutes'],
          'monitor_alert_setting.alert_cooldown_minutes':
            settings['monitor_alert_setting.alert_cooldown_minutes'],
          'monitor_alert_setting.timezone': settings['monitor_alert_setting.timezone'],
          'monitor_alert_setting.cpu_alert_enabled':
            settings['monitor_alert_setting.cpu_alert_enabled'],
          'monitor_alert_setting.cpu_alert_threshold':
            settings['monitor_alert_setting.cpu_alert_threshold'],
          'monitor_alert_setting.memory_alert_enabled':
            settings['monitor_alert_setting.memory_alert_enabled'],
          'monitor_alert_setting.memory_alert_threshold':
            settings['monitor_alert_setting.memory_alert_threshold'],
          'monitor_alert_setting.disk_alert_enabled':
            settings['monitor_alert_setting.disk_alert_enabled'],
          'monitor_alert_setting.disk_alert_threshold':
            settings['monitor_alert_setting.disk_alert_threshold'],
          'monitor_alert_setting.channel_mass_fail_enabled':
            settings['monitor_alert_setting.channel_mass_fail_enabled'],
          'monitor_alert_setting.channel_mass_fail_count':
            settings['monitor_alert_setting.channel_mass_fail_count'],
          'monitor_alert_setting.all_channel_down_enabled':
            settings['monitor_alert_setting.all_channel_down_enabled'],
          'monitor_alert_setting.error_rate_alert_enabled':
            settings['monitor_alert_setting.error_rate_alert_enabled'],
          'monitor_alert_setting.error_rate_threshold':
            settings['monitor_alert_setting.error_rate_threshold'],
          'monitor_alert_setting.error_rate_min_samples':
            settings['monitor_alert_setting.error_rate_min_samples'],
          'monitor_alert_setting.slow_request_alert_enabled':
            settings['monitor_alert_setting.slow_request_alert_enabled'],
          'monitor_alert_setting.slow_request_threshold_sec':
            settings['monitor_alert_setting.slow_request_threshold_sec'],
          'monitor_alert_setting.slow_stream_ttfb_threshold_sec':
            settings['monitor_alert_setting.slow_stream_ttfb_threshold_sec'],
          'monitor_alert_setting.slow_request_min_count':
            settings['monitor_alert_setting.slow_request_min_count'],
          'monitor_alert_setting.daily_report_enabled':
            settings['monitor_alert_setting.daily_report_enabled'],
          'monitor_alert_setting.daily_report_hour':
            settings['monitor_alert_setting.daily_report_hour'],
          'monitor_alert_setting.balance_alert_enabled':
            settings['monitor_alert_setting.balance_alert_enabled'],
          'monitor_alert_setting.low_balance_threshold':
            settings['monitor_alert_setting.low_balance_threshold'],
          'monitor_alert_setting.quota_exhausted_alert_enabled':
            settings['monitor_alert_setting.quota_exhausted_alert_enabled'],
        }}
      />
    ),
  },
] as const

export type OperationSectionId = (typeof OPERATION_SECTIONS)[number]['id']

const operationRegistry = createSectionRegistry<
  OperationSectionId,
  OperationSettings
>({
  sections: OPERATION_SECTIONS,
  defaultSection: 'concurrency',
  basePath: '/system-settings/operation',
  urlStyle: 'path',
})

export const OPERATION_SECTION_IDS = operationRegistry.sectionIds
export const OPERATION_DEFAULT_SECTION = operationRegistry.defaultSection
export const getOperationSectionNavItems = operationRegistry.getSectionNavItems
export const getOperationSectionContent = operationRegistry.getSectionContent
