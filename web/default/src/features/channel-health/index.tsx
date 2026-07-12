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
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { RefreshCw, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { SectionPageLayout } from '@/components/layout'
import { StatusBadge, type StatusVariant } from '@/components/status-badge'
import { Button } from '@/components/design-system/button'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/design-system/table'
import { Card } from '@/components/ui/card'
import {
  Empty,
  EmptyHeader,
  EmptyTitle,
} from '@/components/ui/empty'
import { Progress } from '@/components/ui/progress'
import {
  type ChannelCooldownEntry,
  type ChannelHealthScore,
  clearAllChannelCooldowns,
  clearChannelCooldown,
  getChannelCooldowns,
  getChannelHealthStats,
} from '@/features/channels/api'

function EmptyState(props: { title: string }) {
  return (
    <Empty>
      <EmptyHeader>
        <EmptyTitle>{props.title}</EmptyTitle>
      </EmptyHeader>
    </Empty>
  )
}

const COOLDOWN_QUERY_KEY = ['channel-health', 'cooldown'] as const
const HEALTH_QUERY_KEY = ['channel-health', 'health'] as const

function formatTime(value?: number): string {
  if (!value) return '-'
  return new Date(value * 1000).toLocaleString()
}

function formatScore(score?: number): number {
  const raw = Number(score || 0)
  return raw <= 1 ? Math.round(raw * 100) : Math.round(raw)
}

function scoreVariant(score: number): StatusVariant {
  if (score >= 90) return 'success'
  if (score >= 70) return 'warning'
  return 'destructive'
}

export function ChannelHealthPage() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()

  const cooldownQuery = useQuery({
    queryKey: COOLDOWN_QUERY_KEY,
    queryFn: async () => (await getChannelCooldowns()).data ?? [],
  })

  const healthQuery = useQuery({
    queryKey: HEALTH_QUERY_KEY,
    queryFn: async () => {
      const res = await getChannelHealthStats()
      return Object.entries(res.data ?? {}) as Array<
        [string, ChannelHealthScore]
      >
    },
  })

  const clearOneMutation = useMutation({
    mutationFn: (cooldownKey: string) => clearChannelCooldown(cooldownKey),
    onSuccess: (res) => {
      if (res.success) {
        toast.success(res.message || t('Operation succeeded'))
      } else if (res.message) {
        toast.error(res.message)
      }
      void queryClient.invalidateQueries({ queryKey: COOLDOWN_QUERY_KEY })
      void queryClient.invalidateQueries({ queryKey: ['channels', 'cooldown'] })
    },
  })

  const clearAllMutation = useMutation({
    mutationFn: () => clearAllChannelCooldowns(),
    onSuccess: (res) => {
      if (res.success) {
        toast.success(res.message || t('Operation succeeded'))
      } else if (res.message) {
        toast.error(res.message)
      }
      void queryClient.invalidateQueries({ queryKey: COOLDOWN_QUERY_KEY })
      void queryClient.invalidateQueries({ queryKey: ['channels', 'cooldown'] })
    },
  })

  const refreshAll = () => {
    void cooldownQuery.refetch()
    void healthQuery.refetch()
  }

  const cooldownItems: ChannelCooldownEntry[] = cooldownQuery.data ?? []
  const healthItems: Array<[string, ChannelHealthScore]> =
    healthQuery.data ?? []
  let cooldownState: React.ReactNode = null
  let healthState: React.ReactNode = null

  if (cooldownQuery.isError) {
    cooldownState = (
      <div className='text-destructive p-6 text-center text-sm' role='alert'>
        {t('Failed to load data. Please try again.')}
      </div>
    )
  } else if (cooldownQuery.isLoading) {
    cooldownState = (
      <div className='text-muted-foreground p-6 text-center text-sm' role='status'>
        {t('Loading...')}
      </div>
    )
  } else if (cooldownItems.length === 0) {
    cooldownState = (
      <div className='p-6'>
        <EmptyState title={t('No cooldown entries')} />
      </div>
    )
  }

  if (healthQuery.isError) {
    healthState = (
      <div className='text-destructive p-6 text-center text-sm' role='alert'>
        {t('Failed to load data. Please try again.')}
      </div>
    )
  } else if (healthQuery.isLoading) {
    healthState = (
      <div className='text-muted-foreground p-6 text-center text-sm' role='status'>
        {t('Loading...')}
      </div>
    )
  } else if (healthItems.length === 0) {
    healthState = (
      <div className='p-6'>
        <EmptyState title={t('No health records')} />
      </div>
    )
  }

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>
        {t('Cooldown and health')}
      </SectionPageLayout.Title>
      <SectionPageLayout.Actions>
        <Button
          type='button'
          variant='outline'
          disabled={cooldownQuery.isFetching || healthQuery.isFetching}
          onClick={refreshAll}
        >
          <RefreshCw aria-hidden='true' className='me-2 size-4' />
          {t('Refresh')}
        </Button>
      </SectionPageLayout.Actions>
      <SectionPageLayout.Content>
        <div className='space-y-4'>
          <Card className='p-4'>
            <div className='mb-3 flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between'>
              <div>
                <h2 className='text-base font-semibold'>{t('Channel cooldowns')}</h2>
                <p className='text-muted-foreground text-sm'>
                  {t('Channels temporarily skipped by cooldown strategy.')}
                </p>
              </div>
              <Button
                type='button'
                variant='destructive'
                size='sm'
                disabled={
                  clearAllMutation.isPending || cooldownItems.length === 0
                }
                onClick={() => clearAllMutation.mutate()}
              >
                <Trash2 aria-hidden='true' className='me-2 size-4' />
                {t('Clear all')}
              </Button>
            </div>
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t('Cooldown key')}</TableHead>
                  <TableHead>{t('Channel')}</TableHead>
                  <TableHead>{t('Error category')}</TableHead>
                  <TableHead>{t('Resumes at')}</TableHead>
                  <TableHead>{t('Cooldown count')}</TableHead>
                  <TableHead>{t('Actions')}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {cooldownItems.map((item) => (
                  <TableRow key={item.cooldown_key}>
                    <TableCell className='font-mono text-xs'>
                      {item.cooldown_key}
                    </TableCell>
                    <TableCell>{item.channel_id}</TableCell>
                    <TableCell>{item.error_category || '-'}</TableCell>
                    <TableCell>{formatTime(item.cooldown_until)}</TableCell>
                    <TableCell>{item.cooldown_count}</TableCell>
                    <TableCell>
                      <Button
                        type='button'
                        variant='outline'
                        size='sm'
                        disabled={clearOneMutation.isPending}
                        onClick={() =>
                          clearOneMutation.mutate(item.cooldown_key)
                        }
                      >
                        {t('Clear')}
                      </Button>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
            {cooldownState}
          </Card>

          <Card className='p-4'>
            <div className='mb-3'>
              <h2 className='text-base font-semibold'>{t('Channel health scores')}</h2>
              <p className='text-muted-foreground text-sm'>
                {t(
                  'Health scorer state for channel routing and cooldown decisions.'
                )}
              </p>
            </div>
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t('Channel ID')}</TableHead>
                  <TableHead>{t('Health')}</TableHead>
                  <TableHead>{t('Success')}</TableHead>
                  <TableHead>{t('Failures')}</TableHead>
                  <TableHead>{t('Slow requests')}</TableHead>
                  <TableHead>{t('Total samples')}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {healthItems.map(([key, score]) => {
                  const health = formatScore(score.score)
                  return (
                    <TableRow key={key}>
                      <TableCell>{score.channel_id ?? key}</TableCell>
                      <TableCell>
                        <div className='flex min-w-32 items-center gap-2'>
                          <Progress value={health} className='w-20' />
                          <StatusBadge variant={scoreVariant(health)}>
                            {health}
                          </StatusBadge>
                        </div>
                      </TableCell>
                      <TableCell>{score.success_count ?? 0}</TableCell>
                      <TableCell>{score.fail_count ?? 0}</TableCell>
                      <TableCell>{score.slow_count ?? 0}</TableCell>
                      <TableCell>{score.sample_count ?? 0}</TableCell>
                    </TableRow>
                  )
                })}
              </TableBody>
            </Table>
            {healthState}
          </Card>
        </div>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
