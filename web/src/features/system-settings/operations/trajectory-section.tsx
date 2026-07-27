import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery } from '@tanstack/react-query'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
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
import * as z from 'zod'

import { Button } from '@/components/design-system/button'
import { Input } from '@/components/design-system/input'
import { Card, CardContent } from '@/components/ui/card'
import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Switch } from '@/components/ui/switch'

import { SettingsSection } from '../components/settings-section'
import { useResetForm } from '../hooks/use-reset-form'
import { useUpdateOption } from '../hooks/use-update-option'
import { exportTrajectory, getTrajectoryStats } from './trajectory-api'

const trajectorySchema = z.object({
  trajectory_collection_enabled: z.boolean(),
  trajectory_admin_only: z.boolean(),
  trajectory_collect_all_models: z.boolean(),
  trajectory_allowed_models: z.string(),
  trajectory_allowed_efforts: z.string(),
  trajectory_auto_pack_enabled: z.boolean(),
  trajectory_inject_enabled: z.boolean(),
})

type TrajectoryFormValues = z.infer<typeof trajectorySchema>

type TrajectorySectionProps = {
  defaultValues: TrajectoryFormValues
}

const SWITCH_FIELDS: Array<{
  name: keyof TrajectoryFormValues
  label: string
  desc: string
}> = [
  {
    name: 'trajectory_collection_enabled',
    label: 'Enable trajectory collection',
    desc: 'Master switch. When off, every request has zero overhead.',
  },
  {
    name: 'trajectory_admin_only',
    label: 'Collect admin requests only',
    desc: 'Only collect requests made by administrators.',
  },
  {
    name: 'trajectory_collect_all_models',
    label: 'Collect all models',
    desc: 'Collect every model. When off, only models in the allowed list are collected.',
  },
  {
    name: 'trajectory_auto_pack_enabled',
    label: 'Auto pack segments',
    desc: 'Immediately pack qualified opus-4-6 segments on each end_turn.',
  },
  {
    name: 'trajectory_inject_enabled',
    label: 'Enable request injection',
    desc: 'Rewrite outbound requests (lock thinking + append summary guidance). Off by default.',
  },
]

function formatStat(value: number | undefined) {
  return typeof value === 'number' ? value.toLocaleString() : '-'
}

export function TrajectorySection({ defaultValues }: TrajectorySectionProps) {
  const { t } = useTranslation()
  const updateOption = useUpdateOption()

  const form = useForm({
    resolver: zodResolver(trajectorySchema),
    defaultValues,
  })

  useResetForm(form, defaultValues)

  const statsQuery = useQuery({
    queryKey: ['trajectory-stats'],
    queryFn: getTrajectoryStats,
  })

  const exportMutation = useMutation({
    mutationFn: exportTrajectory,
    onSuccess: (res) => {
      if (!res.success || !res.data) {
        toast.error(res.message || t('Export failed'))
        return
      }
      toast.success(
        t('Exported {{exported}} session(s), rejected {{rejected}}', {
          exported: res.data.exported,
          rejected: res.data.rejected,
        })
      )
      statsQuery.refetch()
    },
    onError: () => {
      toast.error(t('Export failed'))
    },
  })

  const onSubmit = async (data: TrajectoryFormValues) => {
    const updates = Object.entries(data).filter(
      ([key, value]) =>
        value !== defaultValues[key as keyof TrajectoryFormValues]
    )
    for (const [key, value] of updates) {
      await updateOption.mutateAsync({ key, value })
    }
  }

  const stats = statsQuery.data?.data

  return (
    <SettingsSection
      title={t('Trajectory Collection')}
      description={t('Configure trajectory data collection and export')}
    >
      <Form {...form}>
        <form onSubmit={form.handleSubmit(onSubmit)} className='space-y-6'>
          {SWITCH_FIELDS.map((f) => (
            <FormField
              key={f.name}
              control={form.control}
              name={f.name}
              render={({ field }) => (
                <FormItem className='flex flex-row items-center justify-between rounded-lg border p-4'>
                  <div className='space-y-0.5'>
                    <FormLabel className='text-base'>{t(f.label)}</FormLabel>
                    <FormDescription>{t(f.desc)}</FormDescription>
                  </div>
                  <FormControl>
                    <Switch
                      checked={field.value as boolean}
                      onCheckedChange={field.onChange}
                    />
                  </FormControl>
                </FormItem>
              )}
            />
          ))}

          <FormField
            control={form.control}
            name='trajectory_allowed_models'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Allowed models')}</FormLabel>
                <FormControl>
                  <Input
                    placeholder='claude-opus-4-6,claude-opus-4-7'
                    value={field.value as string}
                    onChange={field.onChange}
                    name={field.name}
                    onBlur={field.onBlur}
                    ref={field.ref}
                  />
                </FormControl>
                <FormDescription>
                  {t(
                    'Comma-separated model list (used when "Collect all models" is off).'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />

          <FormField
            control={form.control}
            name='trajectory_allowed_efforts'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Allowed efforts')}</FormLabel>
                <FormControl>
                  <Input
                    placeholder='high,xhigh,max'
                    value={field.value as string}
                    onChange={field.onChange}
                    name={field.name}
                    onBlur={field.onBlur}
                    ref={field.ref}
                  />
                </FormControl>
                <FormDescription>
                  {t(
                    'Comma-separated thinking effort whitelist (used by client-1 packing only).'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />

          <Button type='submit' disabled={updateOption.isPending}>
            {updateOption.isPending ? t('Saving...') : t('Save Changes')}
          </Button>
        </form>
      </Form>

      <Card className='mt-8'>
        <CardContent className='space-y-4 pt-6'>
          <div className='flex items-center justify-between'>
            <h4 className='text-base font-medium'>{t('Collection stats')}</h4>
            <div className='flex gap-2'>
              <Button
                type='button'
                variant='outline'
                size='sm'
                onClick={() => statsQuery.refetch()}
                disabled={statsQuery.isFetching}
              >
                {t('Refresh')}
              </Button>
              <Button
                type='button'
                size='sm'
                onClick={() => exportMutation.mutate()}
                disabled={exportMutation.isPending}
              >
                {exportMutation.isPending
                  ? t('Exporting...')
                  : t('Export trajectory')}
              </Button>
            </div>
          </div>

          {stats ? (
            <div className='grid grid-cols-2 gap-3 text-sm md:grid-cols-3'>
              <StatItem label={t('Saved')} value={formatStat(stats.saved)} />
              <StatItem
                label={t('Matched')}
                value={formatStat(stats.matched)}
              />
              <StatItem
                label={t('Rejected')}
                value={formatStat(stats.rejected_total)}
              />
              <StatItem
                label={t('Disk sessions')}
                value={formatStat(stats.disk_session_count)}
              />
              <StatItem
                label={t('Disk calls')}
                value={formatStat(stats.disk_call_count)}
              />
              <StatItem
                label={t('Sellable zips')}
                value={formatStat(stats.sellable_count)}
              />
              <StatItem
                label={t('End-turn rate')}
                value={`${Math.round((stats.end_turn_rate ?? 0) * 100)}%`}
              />
              <StatItem
                label={t('Input tokens')}
                value={formatStat(stats.total_input_tokens)}
              />
              <StatItem
                label={t('Output tokens')}
                value={formatStat(stats.total_output_tokens)}
              />
            </div>
          ) : (
            <p className='text-muted-foreground text-sm'>
              {statsQuery.isLoading ? t('Loading...') : t('No stats available')}
            </p>
          )}
          {stats?.dir ? (
            <p className='text-muted-foreground text-xs'>
              {t('Output dir')}: <code>{stats.dir}</code>
            </p>
          ) : null}
        </CardContent>
      </Card>
    </SettingsSection>
  )
}

function StatItem({ label, value }: { label: string; value: string }) {
  return (
    <div className='rounded-lg border p-3'>
      <div className='text-muted-foreground text-xs'>{label}</div>
      <div className='text-lg font-semibold'>{value}</div>
    </div>
  )
}
