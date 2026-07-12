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
import { useEffect, useMemo, useRef, useState, type ElementType } from 'react'
import { useQuery } from '@tanstack/react-query'
import { VChart } from '@visactor/react-vchart'
import {
  Activity,
  AlertTriangle,
  Cpu,
  HardDrive,
  Layers,
  MemoryStick,
  RefreshCw,
  Server,
  Settings,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { api } from '@/lib/api'
import { VCHART_OPTION } from '@/lib/vchart'
import { useTheme } from '@/context/theme-provider'
import { SectionPageLayout } from '@/components/layout'
import { StatusBadge, type StatusVariant } from '@/components/status-badge'
import { Button } from '@/components/design-system/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/design-system/dialog'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/design-system/select'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/design-system/table'
import {
  Tabs,
  TabsContent,
  TabsList,
  TabsTrigger,
} from '@/components/design-system/tabs'
import { Card, CardContent } from '@/components/ui/card'
import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyTitle,
} from '@/components/ui/empty'
import { Progress } from '@/components/ui/progress'
import { Skeleton } from '@/components/ui/skeleton'
import {
  getOptionValue,
  useSystemOptions,
} from '@/features/system-settings/hooks/use-system-options'
import { MonitorAlertSection } from '@/features/system-settings/operations/monitor-alert-section'

const PERIOD_OPTIONS = [
  { value: '1h', labelKey: 'Last 1 hour' },
  { value: 'today', labelKey: 'Today' },
  { value: '7d', labelKey: 'Last 7 days' },
] as const

type Period = (typeof PERIOD_OPTIONS)[number]['value']

type MonitorOverviewRequestTrendPoint = {
  time: number
  hour: string
  total: number
  errors: number
  error_rate: number
}

type MonitorOverviewSystemTrendPoint = {
  time: number
  cpu: number
  memory: number
  disk: number
}

type MonitorOverviewTopModel = {
  model_name: string
  count: number
}

type MonitorOverviewBusiness = {
  requests_today?: number
  total_quota?: number
  avg_latency?: number
  success_rate?: number
  alerts_today?: number
  abnormal_channels?: number
  total_channels?: number
}

type MonitorOverviewData = {
  system?: {
    cpu?: number
    memory?: number
    disk?: number
  }
  business?: MonitorOverviewBusiness
  request_trend?: MonitorOverviewRequestTrendPoint[]
  system_trend?: MonitorOverviewSystemTrendPoint[]
  top_models?: MonitorOverviewTopModel[]
}

type AlertStatsTrendPoint = {
  date: string
  count: number
}

type AlertTypeDistItem = {
  type: string
  count: number
}

type AlertStatsData = {
  trend?: AlertStatsTrendPoint[]
  type_distribution?: AlertTypeDistItem[]
}

type ChannelStabilityItem = {
  id: number
  name: string
  status: number
  group: string
  total_requests: number
  success_rate: number
  avg_response_time: number
  p99_response_time: number
  error_count: number
  health_score: number
}

type ErrorTypeDistribution = {
  type: string
  count: number
}

type ChannelRecentErrorLog = {
  id: number
  created_at: number
  model_name?: string
  content?: string
}

type ChannelDetailData = {
  channel: ChannelStabilityItem
  error_distribution?: ErrorTypeDistribution[]
  recent_errors?: ChannelRecentErrorLog[]
}

type GroupStabilityItem = {
  group_name: string
  channel_count?: number
  total_requests: number
  success_count: number
  error_count: number
  success_rate: number
  avg_response_time: number
  health_score: number
}

type AlertHistoryItem = {
  id: number
  created_at: string
  type: string
  title: string
  status: string
  content: string
  error_msg?: string
}

type ApiResponse<T> = {
  success: boolean
  message?: string
  data: T
  total?: number
}

const defaultMonitorAlertSettings = {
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
}

async function getOverview(): Promise<MonitorOverviewData> {
  const res = await api.get<ApiResponse<MonitorOverviewData>>(
    '/api/monitor_alert/overview'
  )
  return res.data.data || {}
}

async function getChannelStability(period: Period) {
  const res = await api.get<ApiResponse<ChannelStabilityItem[]>>(
    '/api/monitor_alert/channel_stability',
    { params: { period } }
  )
  return res.data.data || []
}

async function getChannelDetail(channelId: number, period: Period) {
  const res = await api.get<ApiResponse<ChannelDetailData>>(
    `/api/monitor_alert/channel/${channelId}`,
    { params: { period } }
  )
  if (!res.data.success) {
    throw new Error(res.data.message || 'Request failed')
  }
  return res.data.data
}

async function getGroupStability(period: Period, dimension: string) {
  const res = await api.get<ApiResponse<GroupStabilityItem[]>>(
    '/api/monitor_alert/group_stability',
    { params: { period, dimension } }
  )
  return res.data.data || []
}

async function getAlertHistory(alertType: string) {
  const res = await api.get<ApiResponse<AlertHistoryItem[]>>(
    '/api/monitor_alert/alert_history',
    {
      params: {
        p: 0,
        page_size: 50,
        ...(alertType ? { type: alertType } : {}),
      },
    }
  )
  return res.data.data || []
}

async function getAlertStats(period: string): Promise<AlertStatsData> {
  const res = await api.get<ApiResponse<AlertStatsData>>(
    '/api/monitor_alert/alert_stats',
    { params: { period } }
  )
  return res.data.data || {}
}

function formatNumber(value: number | undefined): string {
  return Number(value || 0).toLocaleString()
}

function formatPercent(value: number | undefined): string {
  return `${Number(value || 0).toFixed(1)}%`
}

function healthVariant(score: number): StatusVariant {
  if (score >= 90) return 'success'
  if (score >= 70) return 'warning'
  return 'destructive'
}

function channelStatusVariant(status: number): StatusVariant {
  if (status === 1) return 'success'
  if (status === 2) return 'warning'
  return 'destructive'
}

function statusLabel(status: number): string {
  if (status === 1) return 'Enabled'
  if (status === 2) return 'Manually disabled'
  if (status === 3) return 'Auto disabled'
  return String(status)
}

function useAlertTypeLabels(): Record<string, string> {
  const { t } = useTranslation()
  return useMemo(
    () => ({
      test: t('Test alert'),
      cpu_high: t('CPU high'),
      memory_high: t('Memory high'),
      disk_high: t('Disk low'),
      channel_mass_fail: t('Channel mass failure'),
      all_channel_down: t('All channels down'),
      error_rate: t('Error rate'),
      slow_request: t('Slow request'),
      daily_report: t('Daily report'),
      low_balance: t('Low balance'),
      quota_exhausted: t('Quota exhausted'),
    }),
    [t]
  )
}

function alertStatusLabel(status: string): string {
  if (status === 'sent') return 'Sent'
  if (status === 'failed') return 'Send failed'
  return status
}

function EmptyState(props: { title: string; description?: string }) {
  return (
    <Empty>
      <EmptyHeader>
        <EmptyTitle>{props.title}</EmptyTitle>
        {props.description ? (
          <EmptyDescription>{props.description}</EmptyDescription>
        ) : null}
      </EmptyHeader>
    </Empty>
  )
}

function MetricCard(props: {
  title: string
  value: string
  description?: string
  icon: ElementType
}) {
  const Icon = props.icon
  return (
    <Card>
      <CardContent className='flex items-center gap-3 p-4'>
        <div className='bg-primary/10 text-primary rounded-md p-2'>
          <Icon className='size-5' />
        </div>
        <div className='min-w-0'>
          <p className='text-muted-foreground text-sm'>{props.title}</p>
          <p className='text-xl font-semibold'>{props.value}</p>
          {props.description ? (
            <p className='text-muted-foreground text-xs'>{props.description}</p>
          ) : null}
        </div>
      </CardContent>
    </Card>
  )
}

function useVChartTheme() {
  const { resolvedTheme } = useTheme()
  const [themeReady, setThemeReady] = useState(false)
  const managerRef = useRef<
    (typeof import('@visactor/vchart'))['ThemeManager'] | null
  >(null)

  useEffect(() => {
    let cancelled = false
    const updateTheme = async () => {
      setThemeReady(false)
      if (!managerRef.current) {
        const mod = await import('@visactor/vchart')
        managerRef.current = mod.ThemeManager
      }
      if (cancelled) return
      managerRef.current.setCurrentTheme(
        resolvedTheme === 'dark' ? 'dark' : 'light'
      )
      setThemeReady(true)
    }
    void updateTheme()
    return () => {
      cancelled = true
    }
  }, [resolvedTheme])

  return { resolvedTheme, themeReady }
}

function ChartCard(props: { title: string; children: React.ReactNode }) {
  return (
    <div className='overflow-hidden rounded-lg border'>
      <div className='flex items-center gap-2 border-b px-3 py-2 text-sm font-semibold sm:px-5 sm:py-3'>
        {props.title}
      </div>
      <div className='h-[260px] p-1.5 sm:h-72 sm:p-2'>{props.children}</div>
    </div>
  )
}

function ChartRenderer(props: {
  spec: Record<string, unknown> | null
  isLoading?: boolean
  isEmpty?: boolean
  emptyText: string
  chartKey: string
}) {
  const { resolvedTheme, themeReady } = useVChartTheme()

  if (props.isLoading) {
    return <Skeleton className='h-full w-full' />
  }
  if (props.isEmpty || !props.spec) {
    return (
      <div className='flex h-full items-center justify-center'>
        <EmptyState title={props.emptyText} />
      </div>
    )
  }
  if (!themeReady) {
    return <Skeleton className='h-full w-full' />
  }
  return (
    <VChart
      key={`${props.chartKey}-${resolvedTheme}`}
      spec={{
        ...props.spec,
        theme: resolvedTheme === 'dark' ? 'dark' : 'light',
        background: 'transparent',
      }}
      option={VCHART_OPTION}
    />
  )
}

function OverviewTab() {
  const { t } = useTranslation()
  const overviewQuery = useQuery({
    queryKey: ['monitor-alert', 'overview'],
    queryFn: getOverview,
    refetchInterval: 5 * 60 * 1000,
  })
  const alertStatsQuery = useQuery({
    queryKey: ['monitor-alert', 'alert-stats', '7d'],
    queryFn: () => getAlertStats('7d'),
    refetchInterval: 5 * 60 * 1000,
  })
  const data = overviewQuery.data || {}
  const alertStats = alertStatsQuery.data || {}

  const business = data.business || {}
  const requestTrend = useMemo(() => data.request_trend || [], [data.request_trend])
  const systemTrend = useMemo(() => data.system_trend || [], [data.system_trend])
  const topModels = useMemo(() => data.top_models || [], [data.top_models])

  const errorRate = useMemo(() => {
    const total = Number(business.requests_today || 0)
    if (total <= 0) return 0
    const success = Number(business.success_rate || 0)
    return Number((100 - success).toFixed(1))
  }, [business.requests_today, business.success_rate])

  const requestTrendBarSpec = useMemo(() => {
    if (!requestTrend.length) return null
    return {
      type: 'bar',
      data: [
        {
          id: 'request-trend',
          values: requestTrend.map((item) => ({
            hour: item.hour,
            total: Number(item.total || 0),
          })),
        },
      ],
      xField: 'hour',
      yField: 'total',
      axes: [
        { orient: 'left', title: { visible: false } },
        { orient: 'bottom', title: { visible: false } },
      ],
      bar: { style: { cornerRadius: 4 } },
      tooltip: { visible: true },
    }
  }, [requestTrend])

  const errorRateLineSpec = useMemo(() => {
    if (!requestTrend.length) return null
    return {
      type: 'line',
      data: [
        {
          id: 'error-rate',
          values: requestTrend.map((item) => ({
            hour: item.hour,
            error_rate: Number(item.error_rate || 0),
          })),
        },
      ],
      xField: 'hour',
      yField: 'error_rate',
      axes: [
        {
          orient: 'left',
          title: { visible: false },
          label: {
            formatMethod: (value: number | string) =>
              `${Number(value).toFixed(1)}%`,
          },
        },
        { orient: 'bottom', title: { visible: false } },
      ],
      point: { visible: true },
      area: { visible: true, style: { fillOpacity: 0.1 } },
      tooltip: { visible: true },
    }
  }, [requestTrend])

  const systemTrendLineSpec = useMemo(() => {
    if (!systemTrend.length) return null
    const rows: Array<{ time: string; metric: string; value: number }> = []
    const metrics: Array<{ key: keyof MonitorOverviewSystemTrendPoint; label: string }> = [
      { key: 'cpu', label: t('CPU') },
      { key: 'memory', label: t('Memory') },
      { key: 'disk', label: t('Disk') },
    ]
    systemTrend.forEach((item) => {
      const ts = Number(item.time || 0)
      const d = new Date(ts * 1000)
      const label = `${String(d.getHours()).padStart(2, '0')}:${String(
        d.getMinutes()
      ).padStart(2, '0')}`
      metrics.forEach((m) => {
        rows.push({
          time: label,
          metric: m.label,
          value: Number(item[m.key] || 0),
        })
      })
    })
    return {
      type: 'line',
      data: [{ id: 'system-trend', values: rows }],
      xField: 'time',
      yField: 'value',
      seriesField: 'metric',
      axes: [
        {
          orient: 'left',
          title: { visible: false },
          max: 100,
          label: {
            formatMethod: (value: number | string) => `${Number(value)}%`,
          },
        },
        { orient: 'bottom', title: { visible: false } },
      ],
      legends: { visible: true },
      tooltip: { visible: true },
    }
  }, [systemTrend, t])

  const topModelsBarSpec = useMemo(() => {
    if (!topModels.length) return null
    const rows = [...topModels]
      .sort((a, b) => Number(b.count || 0) - Number(a.count || 0))
      .map((item) => ({
        model: item.model_name || t('Unknown model'),
        count: Number(item.count || 0),
      }))
    return {
      type: 'bar',
      direction: 'horizontal',
      data: [{ id: 'top-models', values: rows }],
      xField: 'count',
      yField: 'model',
      axes: [
        { orient: 'bottom', title: { visible: false } },
        { orient: 'left', title: { visible: false } },
      ],
      bar: { style: { cornerRadius: 4 } },
      tooltip: { visible: true },
    }
  }, [topModels, t])

  const alertTrendBarSpec = useMemo(() => {
    const trend = alertStats.trend || []
    if (!trend.length) return null
    return {
      type: 'bar',
      data: [
        {
          id: 'alert-trend',
          values: trend.map((item) => ({
            date: item.date,
            count: Number(item.count || 0),
          })),
        },
      ],
      xField: 'date',
      yField: 'count',
      axes: [
        { orient: 'left', title: { visible: false } },
        { orient: 'bottom', title: { visible: false } },
      ],
      bar: { style: { cornerRadius: 4 } },
      tooltip: { visible: true },
    }
  }, [alertStats.trend])

  const alertTypeLabels = useAlertTypeLabels()

  const alertTypePieSpec = useMemo(() => {
    const dist = alertStats.type_distribution || []
    if (!dist.length) return null
    return {
      type: 'pie',
      data: [
        {
          id: 'alert-type',
          values: dist.map((item) => ({
            type: alertTypeLabels[item.type] || item.type,
            value: Number(item.count || 0),
          })),
        },
      ],
      outerRadius: 0.8,
      innerRadius: 0.5,
      padAngle: 0.6,
      valueField: 'value',
      categoryField: 'type',
      legends: { visible: true, orient: 'bottom' },
      label: { visible: true },
      tooltip: { visible: true },
    }
  }, [alertStats.type_distribution, alertTypeLabels])

  const isRefreshing = overviewQuery.isFetching || alertStatsQuery.isFetching

  return (
    <div className='space-y-4'>
      <div className='flex justify-end'>
        <Button
          type='button'
          variant='outline'
          disabled={isRefreshing}
          onClick={() => {
            void overviewQuery.refetch()
            void alertStatsQuery.refetch()
          }}
        >
          <RefreshCw className='me-2 size-4' />
          {t('Refresh')}
        </Button>
      </div>
      <div className='grid gap-3 md:grid-cols-3'>
        <MetricCard
          title={t('CPU usage')}
          value={formatPercent(data.system?.cpu)}
          icon={Cpu}
        />
        <MetricCard
          title={t('Memory usage')}
          value={formatPercent(data.system?.memory)}
          icon={MemoryStick}
        />
        <MetricCard
          title={t('Disk usage')}
          value={formatPercent(data.system?.disk)}
          icon={HardDrive}
        />
      </div>
      <div className='grid gap-3 md:grid-cols-2 xl:grid-cols-4'>
        <MetricCard
          title={t('Today requests')}
          value={formatNumber(business.requests_today)}
          icon={Server}
        />
        <MetricCard
          title={t('Today quota')}
          value={formatNumber(business.total_quota)}
          icon={Activity}
        />
        <MetricCard
          title={t('Average latency')}
          value={`${Number(business.avg_latency || 0).toFixed(1)}s`}
          icon={RefreshCw}
        />
        <MetricCard
          title={t('Error rate')}
          value={formatPercent(errorRate)}
          icon={AlertTriangle}
        />
      </div>
      <div className='grid gap-3 lg:grid-cols-2'>
        <ChartCard title={t('Today request trend')}>
          <ChartRenderer
            chartKey='request-trend'
            spec={requestTrendBarSpec}
            isLoading={overviewQuery.isLoading}
            isEmpty={!requestTrend.length}
            emptyText={t('No data')}
          />
        </ChartCard>
        <ChartCard title={t('Today error rate trend')}>
          <ChartRenderer
            chartKey='error-rate'
            spec={errorRateLineSpec}
            isLoading={overviewQuery.isLoading}
            isEmpty={!requestTrend.length}
            emptyText={t('No data')}
          />
        </ChartCard>
        <ChartCard title={t('System resource trend (last 24h)')}>
          <ChartRenderer
            chartKey='system-trend'
            spec={systemTrendLineSpec}
            isLoading={overviewQuery.isLoading}
            isEmpty={!systemTrend.length}
            emptyText={t('No data')}
          />
        </ChartCard>
        <ChartCard title={t('Top 5 active models')}>
          <ChartRenderer
            chartKey='top-models'
            spec={topModelsBarSpec}
            isLoading={overviewQuery.isLoading}
            isEmpty={!topModels.length}
            emptyText={t('No data')}
          />
        </ChartCard>
        <ChartCard title={t('Alert trend (last 7 days)')}>
          <ChartRenderer
            chartKey='alert-trend'
            spec={alertTrendBarSpec}
            isLoading={alertStatsQuery.isLoading}
            isEmpty={!(alertStats.trend && alertStats.trend.length)}
            emptyText={t('No alert data')}
          />
        </ChartCard>
        <ChartCard title={t('Alert type distribution')}>
          <ChartRenderer
            chartKey='alert-type'
            spec={alertTypePieSpec}
            isLoading={alertStatsQuery.isLoading}
            isEmpty={
              !(alertStats.type_distribution && alertStats.type_distribution.length)
            }
            emptyText={t('No alert data')}
          />
        </ChartCard>
      </div>
    </div>
  )
}

function ChannelTab() {
  const { t } = useTranslation()
  const [period, setPeriod] = useState<Period>('today')
  const [detailChannelId, setDetailChannelId] = useState<number | null>(null)
  const [detailOpen, setDetailOpen] = useState(false)
  const query = useQuery({
    queryKey: ['monitor-alert', 'channel-stability', period],
    queryFn: () => getChannelStability(period),
  })

  const openDetail = (id: number) => {
    setDetailChannelId(id)
    setDetailOpen(true)
  }

  return (
    <div className='space-y-3'>
      <Toolbar period={period} onPeriodChange={setPeriod} onRefresh={() => void query.refetch()} />
      <Card>
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{t('Channel')}</TableHead>
              <TableHead>{t('Status')}</TableHead>
              <TableHead>{t('Group')}</TableHead>
              <TableHead>{t('Requests')}</TableHead>
              <TableHead>{t('Success rate')}</TableHead>
              <TableHead>{t('Avg latency')}</TableHead>
              <TableHead>P99</TableHead>
              <TableHead>{t('Errors')}</TableHead>
              <TableHead>{t('Health')}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {(query.data || []).map((item) => (
              <TableRow key={item.id}>
                <TableCell className='font-medium'>
                  <Button
                    type='button'
                    variant='link'
                    className='h-auto p-0 text-left font-medium'
                    onClick={() => openDetail(item.id)}
                  >
                    {item.name}
                  </Button>
                </TableCell>
                <TableCell>
                  <StatusBadge variant={channelStatusVariant(item.status)}>
                    {t(statusLabel(item.status))}
                  </StatusBadge>
                </TableCell>
                <TableCell>{item.group}</TableCell>
                <TableCell>{formatNumber(item.total_requests)}</TableCell>
                <TableCell>{formatPercent(item.success_rate)}</TableCell>
                <TableCell>{Number(item.avg_response_time || 0).toFixed(1)}s</TableCell>
                <TableCell>{Number(item.p99_response_time || 0).toFixed(1)}s</TableCell>
                <TableCell>{formatNumber(item.error_count)}</TableCell>
                <TableCell>
                  <div className='flex min-w-28 items-center gap-2'>
                    <Progress value={item.health_score} className='w-16' />
                    <StatusBadge variant={healthVariant(item.health_score)}>
                      {item.health_score}
                    </StatusBadge>
                  </div>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
        {!query.isLoading && (query.data || []).length === 0 ? (
          <div className='p-6'><EmptyState title={t('No data')} /></div>
        ) : null}
      </Card>
      <ChannelDetailDialog
        open={detailOpen}
        onOpenChange={setDetailOpen}
        channelId={detailChannelId}
        period={period}
      />
    </div>
  )
}

function ChannelDetailDialog(props: {
  open: boolean
  onOpenChange: (open: boolean) => void
  channelId: number | null
  period: Period
}) {
  const { t } = useTranslation()
  const query = useQuery({
    queryKey: ['monitor-alert', 'channel-detail', props.channelId, props.period],
    queryFn: () => getChannelDetail(props.channelId as number, props.period),
    enabled: props.open && props.channelId !== null,
  })
  const detail = query.data
  let dialogBody: React.ReactNode

  if (query.isLoading) {
    dialogBody = (
      <div className='text-muted-foreground py-8 text-center text-sm' role='status'>
        {t('Loading...')}
      </div>
    )
  } else if (query.isError) {
    dialogBody = (
      <div className='text-destructive py-8 text-center text-sm' role='alert'>
        {t('Failed to load data. Please try again.')}
      </div>
    )
  } else if (!detail) {
    dialogBody = <EmptyState title={t('No data')} />
  } else {
    dialogBody = (
      <div className='max-h-[calc(85vh-8rem)] space-y-4 overflow-y-auto pr-1'>
        <div className='flex flex-wrap gap-2'>
          <StatusBadge variant={healthVariant(detail.channel.health_score)}>
            {t('Health')}: {detail.channel.health_score}
          </StatusBadge>
          <StatusBadge variant='neutral'>
            {t('Requests')}: {formatNumber(detail.channel.total_requests)}
          </StatusBadge>
          <StatusBadge variant='neutral'>
            {t('Success rate')}: {formatPercent(detail.channel.success_rate)}
          </StatusBadge>
          <StatusBadge variant='destructive'>
            {t('Errors')}: {formatNumber(detail.channel.error_count)}
          </StatusBadge>
        </div>
        {detail.error_distribution && detail.error_distribution.length > 0 ? (
          <div className='space-y-2'>
            <div className='text-sm font-medium'>{t('Error type distribution')}</div>
            <div className='flex flex-wrap gap-2'>
              {detail.error_distribution.map((error) => {
                const text = error.type || ''
                const short = text.length > 80 ? `${text.slice(0, 80)}...` : text
                return (
                  <StatusBadge
                    key={`${error.type}-${error.count}`}
                    variant='destructive'
                    title={text}
                    className='max-w-full whitespace-normal break-all'
                  >
                    {short}: {error.count}
                  </StatusBadge>
                )
              })}
            </div>
          </div>
        ) : null}
        {detail.recent_errors && detail.recent_errors.length > 0 ? (
          <div className='space-y-2'>
            <div className='text-sm font-medium'>{t('Recent error logs')}</div>
            <div className='max-h-[55vh] overflow-auto rounded-md border'>
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead className='min-w-44'>{t('Time')}</TableHead>
                    <TableHead className='min-w-48'>{t('Model')}</TableHead>
                    <TableHead className='min-w-[520px]'>{t('Content')}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {detail.recent_errors.map((log) => (
                    <TableRow key={log.id}>
                      <TableCell className='whitespace-nowrap'>
                        {log.created_at
                          ? new Date(log.created_at * 1000).toLocaleString()
                          : '-'}
                      </TableCell>
                      <TableCell className='whitespace-nowrap'>
                        {log.model_name || '-'}
                      </TableCell>
                      <TableCell className='text-destructive whitespace-pre-wrap break-words'>
                        {log.content || '-'}
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>
          </div>
        ) : null}
        {(!detail.error_distribution || detail.error_distribution.length === 0) &&
        (!detail.recent_errors || detail.recent_errors.length === 0) ? (
          <EmptyState title={t('No error records')} />
        ) : null}
      </div>
    )
  }

  return (
    <Dialog open={props.open} onOpenChange={props.onOpenChange}>
      <DialogContent className='max-h-[85vh] w-[min(96vw,1200px)] max-w-none overflow-hidden sm:max-w-none'>
        <DialogHeader>
          <DialogTitle>
            {detail?.channel?.name || t('Channel details')}
          </DialogTitle>
          <DialogDescription>
            {t('View recent error distribution and error logs for the channel.')}
          </DialogDescription>
        </DialogHeader>
        {dialogBody}
      </DialogContent>
    </Dialog>
  )
}

function GroupTab() {
  const { t } = useTranslation()
  const [period, setPeriod] = useState<Period>('today')
  const [dimension, setDimension] = useState('group')
  const query = useQuery({
    queryKey: ['monitor-alert', 'group-stability', period, dimension],
    queryFn: () => getGroupStability(period, dimension),
  })
  const firstColumn = useMemo(() => {
    if (dimension === 'model') return t('Model')
    if (dimension === 'channel_type') return t('Channel type')
    return t('Group')
  }, [dimension, t])

  return (
    <div className='space-y-3'>
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <Select value={dimension} onValueChange={(value) => { if (value !== null) setDimension(value) }}>
          <SelectTrigger className='w-40'><SelectValue /></SelectTrigger>
          <SelectContent>
            <SelectItem value='group'>{t('By group')}</SelectItem>
            <SelectItem value='model'>{t('By model')}</SelectItem>
            <SelectItem value='channel_type'>{t('By channel type')}</SelectItem>
          </SelectContent>
        </Select>
        <Toolbar period={period} onPeriodChange={setPeriod} onRefresh={() => void query.refetch()} />
      </div>
      <Card>
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{firstColumn}</TableHead>
              {dimension !== 'model' ? <TableHead>{t('Channels')}</TableHead> : null}
              <TableHead>{t('Requests')}</TableHead>
              <TableHead>{t('Success')}</TableHead>
              <TableHead>{t('Errors')}</TableHead>
              <TableHead>{t('Success rate')}</TableHead>
              <TableHead>{t('Avg latency')}</TableHead>
              <TableHead>{t('Health')}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {(query.data || []).map((item) => (
              <TableRow key={item.group_name}>
                <TableCell className='font-medium'>{item.group_name}</TableCell>
                {dimension !== 'model' ? <TableCell>{item.channel_count || 0}</TableCell> : null}
                <TableCell>{formatNumber(item.total_requests)}</TableCell>
                <TableCell>{formatNumber(item.success_count)}</TableCell>
                <TableCell>{formatNumber(item.error_count)}</TableCell>
                <TableCell>{formatPercent(item.success_rate)}</TableCell>
                <TableCell>{Number(item.avg_response_time || 0).toFixed(1)}s</TableCell>
                <TableCell><StatusBadge variant={healthVariant(item.health_score)}>{item.health_score}</StatusBadge></TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
        {!query.isLoading && (query.data || []).length === 0 ? (
          <div className='p-6'><EmptyState title={t('No data')} /></div>
        ) : null}
      </Card>
    </div>
  )
}

function HistoryTab() {
  const { t } = useTranslation()
  const [alertType, setAlertType] = useState('')
  const alertTypeLabels = useAlertTypeLabels()
  const query = useQuery({
    queryKey: ['monitor-alert', 'alert-history', alertType],
    queryFn: () => getAlertHistory(alertType),
  })

  return (
    <div className='space-y-3'>
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <Select value={alertType || 'all'} onValueChange={(value) => setAlertType(value === 'all' || value === null ? '' : value)}>
          <SelectTrigger className='w-48'><SelectValue /></SelectTrigger>
          <SelectContent>
            <SelectItem value='all'>{t('All alert types')}</SelectItem>
            {Object.entries(alertTypeLabels).map(([value, label]) => (
              <SelectItem key={value} value={value}>
                {label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <Button variant='outline' onClick={() => void query.refetch()}>
          <RefreshCw className='me-2 size-4' />
          {t('Refresh')}
        </Button>
      </div>
      <Card>
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{t('Time')}</TableHead>
              <TableHead>{t('Type')}</TableHead>
              <TableHead>{t('Title')}</TableHead>
              <TableHead>{t('Status')}</TableHead>
              <TableHead>{t('Error')}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {(query.data || []).map((item) => (
              <TableRow key={item.id}>
                <TableCell>{item.created_at ? new Date(item.created_at).toLocaleString() : '-'}</TableCell>
                <TableCell>
                  <StatusBadge variant='neutral'>
                    {alertTypeLabels[item.type] || item.type}
                  </StatusBadge>
                </TableCell>
                <TableCell className='max-w-96 whitespace-normal'>{item.title}</TableCell>
                <TableCell>
                  <StatusBadge variant={item.status === 'sent' ? 'success' : 'destructive'}>
                    {t(alertStatusLabel(item.status))}
                  </StatusBadge>
                </TableCell>
                <TableCell className='max-w-64 whitespace-normal text-destructive'>{item.error_msg || '-'}</TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
        {!query.isLoading && (query.data || []).length === 0 ? (
          <div className='p-6'><EmptyState title={t('No alert records')} /></div>
        ) : null}
      </Card>
    </div>
  )
}

function Toolbar(props: {
  period: Period
  onPeriodChange: (period: Period) => void
  onRefresh: () => void
}) {
  const { t } = useTranslation()
  return (
    <div className='flex flex-wrap items-center gap-2'>
      <Select value={props.period} onValueChange={(value) => { if (value !== null) props.onPeriodChange(value as Period) }}>
        <SelectTrigger className='w-36'><SelectValue /></SelectTrigger>
        <SelectContent>
          {PERIOD_OPTIONS.map((item) => (
            <SelectItem key={item.value} value={item.value}>{t(item.labelKey)}</SelectItem>
          ))}
        </SelectContent>
      </Select>
      <Button type='button' variant='outline' onClick={props.onRefresh}>
        <RefreshCw className='me-2 size-4' />
        {t('Refresh')}
      </Button>
    </div>
  )
}

export function MonitorAlertDashboard() {
  const { t } = useTranslation()
  const { data, isLoading } = useSystemOptions()

  if (isLoading) {
    return (
      <div className='text-muted-foreground py-8 text-center'>
        {t('Loading settings...')}
      </div>
    )
  }

  const settings = getOptionValue(data?.data, defaultMonitorAlertSettings)

  return (
    <Tabs defaultValue='overview' className='space-y-4'>
      <TabsList className='h-auto max-w-full flex-wrap justify-start'>
        <TabsTrigger value='overview'>
          <Activity className='me-2 size-4' />
          {t('Overview')}
        </TabsTrigger>
        <TabsTrigger value='channel'>
          <Server className='me-2 size-4' />
          {t('Channel stability')}
        </TabsTrigger>
        <TabsTrigger value='group'>
          <Layers className='me-2 size-4' />
          {t('Group stability')}
        </TabsTrigger>
        <TabsTrigger value='history'>
          <AlertTriangle className='me-2 size-4' />
          {t('Alert history')}
        </TabsTrigger>
        <TabsTrigger value='config'>
          <Settings className='me-2 size-4' />
          {t('Configuration')}
        </TabsTrigger>
      </TabsList>
      <TabsContent value='overview'><OverviewTab /></TabsContent>
      <TabsContent value='channel'><ChannelTab /></TabsContent>
      <TabsContent value='group'><GroupTab /></TabsContent>
      <TabsContent value='history'><HistoryTab /></TabsContent>
      <TabsContent value='config'>
        <MonitorAlertSection defaultValues={settings} />
      </TabsContent>
    </Tabs>
  )
}

export function MonitorAlertPage() {
  const { t } = useTranslation()

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>{t('Monitor alerts')}</SectionPageLayout.Title>
      <SectionPageLayout.Content>
        <MonitorAlertDashboard />
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
