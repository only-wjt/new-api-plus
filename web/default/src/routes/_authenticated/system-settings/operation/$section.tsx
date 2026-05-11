import { createFileRoute, redirect } from '@tanstack/react-router'
import { OperationSettings } from '@/features/system-settings/operation'
import {
  OPERATION_DEFAULT_SECTION,
  OPERATION_SECTION_IDS,
} from '@/features/system-settings/operation/section-registry.tsx'

export const Route = createFileRoute(
  '/_authenticated/system-settings/operation/$section'
)({
  beforeLoad: ({ params }) => {
    const validSections = OPERATION_SECTION_IDS as unknown as string[]
    if (!validSections.includes(params.section)) {
      throw redirect({
        to: '/system-settings/operation/$section',
        params: { section: OPERATION_DEFAULT_SECTION },
      })
    }
  },
  component: OperationSettings,
})
