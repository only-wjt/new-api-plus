import { createFileRoute } from '@tanstack/react-router'
import { MonitorAlertPage } from '@/features/monitor-alert'

export const Route = createFileRoute('/_authenticated/monitor-alert/')({
  component: MonitorAlertPage,
})
