import { createFileRoute, redirect } from '@tanstack/react-router'
import { OPERATION_DEFAULT_SECTION } from '@/features/system-settings/operation/section-registry.tsx'

export const Route = createFileRoute(
  '/_authenticated/system-settings/operation/'
)({
  beforeLoad: () => {
    throw redirect({
      to: '/system-settings/operation/$section',
      params: { section: OPERATION_DEFAULT_SECTION },
    })
  },
})
