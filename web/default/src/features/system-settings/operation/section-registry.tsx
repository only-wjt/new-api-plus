import type { OperationSettings } from '../types'
import { createSectionRegistry } from '../utils/section-registry'
import { ConcurrencySection } from './concurrency-section'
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
