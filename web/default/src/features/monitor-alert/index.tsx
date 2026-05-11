import { useMemo, useState, type ElementType } from 'react'
import { useQuery } from '@tanstack/react-query'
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
import { SectionPageLayout } from '@/components/layout'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyTitle,
} from '@/components/ui/empty'
import { Progress } from '@/components/ui/progress'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { getOptionValue, useSystemOptions } from '@/features/system-settings/hooks/use-system-options'
import { MonitorAlertSection } from '@/features/system-settings/operation/monitor-alert-section'

const PERIOD_OPTIONS = [
  { value: '1h', labelKey: 'Last 1 hour' },
  { value: 'today', labelKey: 'Today' },
  { value: '7d', labelKey: 'Last 7 days' },
] as const

type Period = (typeof PERIOD_OPTIONS)[number]['value']

type MonitorOverviewData = {
  system?: {
    cpu?: number
    memory?: number
    disk?: number
  }
  business?: {
    requests_today?: number
    total_quota?: number
    avg_latency?: number
    error_rate?: number
    active_channels?: number
    disabled_channels?: number
  }
  request_trend?: Array<Record<string, number | string>>
  system_trend?: Array<Record<string, number | string>>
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

function formatNumber(value: number | undefined): string {
  return Number(value || 0).toLocaleString()
}

function formatPercent(value: number | undefined): string {
  return `${Number(value || 0).toFixed(1)}%`
}

function healthVariant(score: number): 'default' | 'secondary' | 'destructive' {
  if (score >= 90) return 'default'
  if (score >= 70) return 'secondary'
  return 'destructive'
}

function statusLabel(status: number): string {
  if (status === 1) return 'Enabled'
  if (status === 2) return 'Manually disabled'
  if (status === 3) return 'Auto disabled'
  return String(status)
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

function OverviewTab() {
  const { t } = useTranslation()
  const query = useQuery({
    queryKey: ['monitor-alert', 'overview'],
    queryFn: getOverview,
    refetchInterval: 5 * 60 * 1000,
  })
  const data = query.data || {}

  return (
    <div className='space-y-4'>
      <div className='flex justify-end'>
        <Button
          type='button'
          variant='outline'
          size='sm'
          disabled={query.isFetching}
          onClick={() => void query.refetch()}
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
          value={formatNumber(data.business?.requests_today)}
          icon={Server}
        />
        <MetricCard
          title={t('Today quota')}
          value={formatNumber(data.business?.total_quota)}
          icon={Activity}
        />
        <MetricCard
          title={t('Average latency')}
          value={`${Number(data.business?.avg_latency || 0).toFixed(1)}s`}
          icon={RefreshCw}
        />
        <MetricCard
          title={t('Error rate')}
          value={formatPercent(data.business?.error_rate)}
          icon={AlertTriangle}
        />
      </div>
      {!query.isLoading && !data.system && <EmptyState title={t('No data')} />}
    </div>
  )
}

function ChannelTab() {
  const { t } = useTranslation()
  const [period, setPeriod] = useState<Period>('today')
  const query = useQuery({
    queryKey: ['monitor-alert', 'channel-stability', period],
    queryFn: () => getChannelStability(period),
  })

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
                <TableCell className='font-medium'>{item.name}</TableCell>
                <TableCell>{t(statusLabel(item.status))}</TableCell>
                <TableCell>{item.group}</TableCell>
                <TableCell>{formatNumber(item.total_requests)}</TableCell>
                <TableCell>{formatPercent(item.success_rate)}</TableCell>
                <TableCell>{Number(item.avg_response_time || 0).toFixed(1)}s</TableCell>
                <TableCell>{Number(item.p99_response_time || 0).toFixed(1)}s</TableCell>
                <TableCell>{formatNumber(item.error_count)}</TableCell>
                <TableCell>
                  <div className='flex min-w-28 items-center gap-2'>
                    <Progress value={item.health_score} className='w-16' />
                    <Badge variant={healthVariant(item.health_score)}>
                      {item.health_score}
                    </Badge>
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
    </div>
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
        <Select value={dimension} onValueChange={setDimension}>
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
                <TableCell><Badge variant={healthVariant(item.health_score)}>{item.health_score}</Badge></TableCell>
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
  const query = useQuery({
    queryKey: ['monitor-alert', 'alert-history', alertType],
    queryFn: () => getAlertHistory(alertType),
  })

  return (
    <div className='space-y-3'>
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <Select value={alertType || 'all'} onValueChange={(value) => setAlertType(value === 'all' ? '' : value)}>
          <SelectTrigger className='w-48'><SelectValue /></SelectTrigger>
          <SelectContent>
            <SelectItem value='all'>{t('All alert types')}</SelectItem>
            <SelectItem value='test'>{t('Test alert')}</SelectItem>
            <SelectItem value='cpu_high'>{t('CPU high')}</SelectItem>
            <SelectItem value='memory_high'>{t('Memory high')}</SelectItem>
            <SelectItem value='disk_high'>{t('Disk low')}</SelectItem>
            <SelectItem value='channel_mass_fail'>{t('Channel mass failure')}</SelectItem>
            <SelectItem value='all_channel_down'>{t('All channels down')}</SelectItem>
            <SelectItem value='error_rate'>{t('Error rate')}</SelectItem>
            <SelectItem value='slow_request'>{t('Slow request')}</SelectItem>
          </SelectContent>
        </Select>
        <Button variant='outline' size='sm' onClick={() => void query.refetch()}>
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
                <TableCell><Badge variant='secondary'>{item.type}</Badge></TableCell>
                <TableCell className='max-w-96 whitespace-normal'>{item.title}</TableCell>
                <TableCell>{item.status}</TableCell>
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
      <Select value={props.period} onValueChange={(value) => props.onPeriodChange(value as Period)}>
        <SelectTrigger className='w-36'><SelectValue /></SelectTrigger>
        <SelectContent>
          {PERIOD_OPTIONS.map((item) => (
            <SelectItem key={item.value} value={item.value}>{t(item.labelKey)}</SelectItem>
          ))}
        </SelectContent>
      </Select>
      <Button type='button' variant='outline' size='sm' onClick={props.onRefresh}>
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
      <SectionPageLayout.Description>
        {t('View system resources, channel stability and alert history.')}
      </SectionPageLayout.Description>
      <SectionPageLayout.Content>
        <MonitorAlertDashboard />
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
