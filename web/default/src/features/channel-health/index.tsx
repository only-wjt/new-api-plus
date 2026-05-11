import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { RefreshCw, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { api } from '@/lib/api'
import { SectionPageLayout } from '@/components/layout'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import {
  Empty,
  EmptyHeader,
  EmptyTitle,
} from '@/components/ui/empty'
import { Progress } from '@/components/ui/progress'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'

function EmptyState(props: { title: string }) {
  return (
    <Empty>
      <EmptyHeader>
        <EmptyTitle>{props.title}</EmptyTitle>
      </EmptyHeader>
    </Empty>
  )
}

type ApiResponse<T> = {
  success: boolean
  message?: string
  data: T
}

type CooldownEntry = {
  key?: string
  channel_id?: number
  channel_name?: string
  reason?: string
  error_type?: string
  cooldown_until?: number
  expires_at?: number
  remaining_seconds?: number
  count?: number
}

type HealthScore = {
  score?: number
  success_count?: number
  failure_count?: number
  avg_latency?: number
  last_error?: string
  updated_at?: number
}

type HealthRecord = [string, HealthScore]

async function getCooldowns() {
  const res = await api.get<ApiResponse<CooldownEntry[]>>('/api/channel/cooldown')
  return res.data.data || []
}

async function getHealthStats(): Promise<HealthRecord[]> {
  const res = await api.get<ApiResponse<Record<string, HealthScore>>>(
    '/api/channel/health'
  )
  return Object.entries(res.data.data || {})
}

async function clearCooldown(key?: string) {
  const url = key
    ? `/api/channel/cooldown/${encodeURIComponent(key)}`
    : '/api/channel/cooldown'
  const res = await api.delete<ApiResponse<null>>(url)
  return res.data
}

function formatTime(value?: number): string {
  if (!value) return '-'
  return new Date(value * 1000).toLocaleString()
}

function formatScore(score?: number): number {
  const raw = Number(score || 0)
  return raw <= 1 ? Math.round(raw * 100) : Math.round(raw)
}

function scoreVariant(score: number): 'default' | 'secondary' | 'destructive' {
  if (score >= 90) return 'default'
  if (score >= 70) return 'secondary'
  return 'destructive'
}

export function ChannelHealthPage() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const cooldownQuery = useQuery({
    queryKey: ['channel-health', 'cooldown'],
    queryFn: getCooldowns,
  })
  const healthQuery = useQuery({
    queryKey: ['channel-health', 'health'],
    queryFn: getHealthStats,
  })
  const clearMutation = useMutation({
    mutationFn: clearCooldown,
    onSuccess: (res) => {
      if (res.success) toast.success(res.message || t('Operation succeeded'))
      void queryClient.invalidateQueries({ queryKey: ['channel-health', 'cooldown'] })
    },
  })

  const refreshAll = () => {
    void cooldownQuery.refetch()
    void healthQuery.refetch()
  }

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>{t('Cooldown and health')}</SectionPageLayout.Title>
      <SectionPageLayout.Description>
        {t('Manage channel cooldown entries and inspect channel health scores.')}
      </SectionPageLayout.Description>
      <SectionPageLayout.Actions>
        <Button type='button' variant='outline' onClick={refreshAll}>
          <RefreshCw className='me-2 size-4' />
          {t('Refresh')}
        </Button>
      </SectionPageLayout.Actions>
      <SectionPageLayout.Content>
        <div className='space-y-4'>
          <Card className='p-4'>
            <div className='mb-3 flex items-center justify-between gap-2'>
              <div>
                <h3 className='font-semibold'>{t('Channel cooldowns')}</h3>
                <p className='text-muted-foreground text-sm'>
                  {t('Channels temporarily skipped by cooldown strategy.')}
                </p>
              </div>
              <Button
                type='button'
                variant='destructive'
                size='sm'
                disabled={clearMutation.isPending}
                onClick={() => clearMutation.mutate(undefined)}
              >
                <Trash2 className='me-2 size-4' />
                {t('Clear all')}
              </Button>
            </div>
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t('Key')}</TableHead>
                  <TableHead>{t('Channel')}</TableHead>
                  <TableHead>{t('Reason')}</TableHead>
                  <TableHead>{t('Expires at')}</TableHead>
                  <TableHead>{t('Count')}</TableHead>
                  <TableHead>{t('Actions')}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {(cooldownQuery.data || []).map((item, index) => {
                  const key = item.key || String(item.channel_id || index)
                  return (
                    <TableRow key={key}>
                      <TableCell>{key}</TableCell>
                      <TableCell>{item.channel_name || item.channel_id || '-'}</TableCell>
                      <TableCell>{item.reason || item.error_type || '-'}</TableCell>
                      <TableCell>{formatTime(item.cooldown_until || item.expires_at)}</TableCell>
                      <TableCell>{item.count || '-'}</TableCell>
                      <TableCell>
                        <Button
                          type='button'
                          variant='outline'
                          size='sm'
                          disabled={clearMutation.isPending}
                          onClick={() => clearMutation.mutate(key)}
                        >
                          {t('Clear')}
                        </Button>
                      </TableCell>
                    </TableRow>
                  )
                })}
              </TableBody>
            </Table>
            {!cooldownQuery.isLoading && (cooldownQuery.data || []).length === 0 ? (
              <div className='p-6'><EmptyState title={t('No cooldown entries')} /></div>
            ) : null}
          </Card>

          <Card className='p-4'>
            <div className='mb-3'>
              <h3 className='font-semibold'>{t('Channel health scores')}</h3>
              <p className='text-muted-foreground text-sm'>
                {t('Health scorer state for channel routing and cooldown decisions.')}
              </p>
            </div>
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t('Channel key')}</TableHead>
                  <TableHead>{t('Health')}</TableHead>
                  <TableHead>{t('Success')}</TableHead>
                  <TableHead>{t('Failures')}</TableHead>
                  <TableHead>{t('Avg latency')}</TableHead>
                  <TableHead>{t('Last error')}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {(healthQuery.data || []).map(([key, score]) => {
                  const health = formatScore(score.score)
                  return (
                    <TableRow key={key}>
                      <TableCell>{key}</TableCell>
                      <TableCell>
                        <div className='flex min-w-32 items-center gap-2'>
                          <Progress value={health} className='w-20' />
                          <Badge variant={scoreVariant(health)}>{health}</Badge>
                        </div>
                      </TableCell>
                      <TableCell>{score.success_count || 0}</TableCell>
                      <TableCell>{score.failure_count || 0}</TableCell>
                      <TableCell>{Number(score.avg_latency || 0).toFixed(1)}s</TableCell>
                      <TableCell className='max-w-96 whitespace-normal text-destructive'>
                        {score.last_error || '-'}
                      </TableCell>
                    </TableRow>
                  )
                })}
              </TableBody>
            </Table>
            {!healthQuery.isLoading && (healthQuery.data || []).length === 0 ? (
              <div className='p-6'><EmptyState title={t('No health records')} /></div>
            ) : null}
          </Card>
        </div>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
