import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { CalendarDays, Eye, RotateCcw, Sparkles, Trash2 } from 'lucide-react'
import { useState } from 'react'
import type { FieldPath, Resolver, UseFormReturn } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import * as z from 'zod'

import { Button } from '@/components/design-system/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/design-system/dialog'
import { Input } from '@/components/design-system/input'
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
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyTitle,
} from '@/components/ui/empty'
import {
  Form,
  FormControl,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Switch } from '@/components/ui/switch'
import { api } from '@/lib/api'

import { SettingsSection } from '../components/settings-section'
import { useSettingsForm } from '../hooks/use-settings-form'
import { useUpdateOption } from '../hooks/use-update-option'

const surpriseDaySchema = z.object({
  surprise_day_setting: z.object({
    enabled: z.boolean(),
    visibility: z.enum(['all', 'admin']),
    top1_refund_percent: z.number().min(0).max(100),
    top2_refund_percent: z.number().min(0).max(100),
    top3_refund_percent: z.number().min(0).max(100),
    lucky_draw_count: z.number().int().min(0),
    lucky_draw_quota: z.number().min(0),
    settlement_hour: z.number().int().min(0).max(23),
    settlement_minute: z.number().int().min(0).max(59),
    timezone: z.string().min(1),
    exclude_user_ids: z.string().optional(),
  }),
})

type SurpriseDayFormValues = z.infer<typeof surpriseDaySchema>

type FlatSurpriseDayValues = {
  'surprise_day_setting.enabled': boolean
  'surprise_day_setting.visibility': 'all' | 'admin'
  'surprise_day_setting.top1_refund_percent': number
  'surprise_day_setting.top2_refund_percent': number
  'surprise_day_setting.top3_refund_percent': number
  'surprise_day_setting.lucky_draw_count': number
  'surprise_day_setting.lucky_draw_quota': number
  'surprise_day_setting.settlement_hour': number
  'surprise_day_setting.settlement_minute': number
  'surprise_day_setting.timezone': string
  'surprise_day_setting.exclude_user_ids': string
}

type ApiResponse<T> = {
  success: boolean
  message?: string
  data: T
}

type SurpriseDayEvent = {
  id: number
  event_date: string
  status: number
  created_at?: number
  settled_at?: number
}

type SurpriseDayWinner = {
  id?: number
  user_id?: number
  username?: string
  rank?: number
  reward_quota?: number
  refund_quota?: number
  quota?: number
  reason?: string
}

type SurpriseDayEventItem = {
  event?: SurpriseDayEvent
  winners?: SurpriseDayWinner[]
}

type EventsResponse = {
  items?: SurpriseDayEventItem[]
}

type SurpriseDaySectionProps = {
  defaultValues: FlatSurpriseDayValues
}

async function getSurpriseDayEvents() {
  const res = await api.get<ApiResponse<EventsResponse>>(
    '/api/surprise_day/admin/events',
    { params: { page_size: 50 } }
  )
  return res.data.data.items || []
}

async function createSurpriseDayEvent(eventDate: string) {
  const res = await api.post<ApiResponse<null>>(
    '/api/surprise_day/admin/event',
    {
      event_date: eventDate,
    }
  )
  return res.data
}

async function settleSurpriseDayEvent(id: number) {
  const res = await api.post<ApiResponse<null>>(
    `/api/surprise_day/admin/settle/${id}`
  )
  return res.data
}

async function cancelSurpriseDayEvent(id: number) {
  const res = await api.delete<ApiResponse<null>>(
    `/api/surprise_day/admin/event/${id}`
  )
  return res.data
}

async function resetSurpriseDayEvent(id: number) {
  const res = await api.post<ApiResponse<null>>(
    `/api/surprise_day/admin/reset/${id}`
  )
  return res.data
}

function serializeValue(value: unknown): string {
  if (typeof value === 'boolean') return String(value)
  if (typeof value === 'number') {
    return Number.isFinite(value) ? String(value) : '0'
  }
  if (typeof value === 'string') return value
  return String(value ?? '')
}

function formatTime(value?: number): string {
  if (!value) return '-'
  return new Date(value * 1000).toLocaleString()
}

function statusText(status?: number): string {
  if (status === 0) return 'Pending settlement'
  if (status === 1) return 'Settled'
  if (status === 2) return 'Cancelled'
  return String(status ?? '-')
}

function NumberField(props: {
  form: UseFormReturn<SurpriseDayFormValues>
  name: FieldPath<SurpriseDayFormValues>
  label: string
  min?: number
  max?: number
  disabled?: boolean
}) {
  return (
    <FormField
      control={props.form.control}
      name={props.name}
      render={({ field }) => (
        <FormItem>
          <FormLabel>{props.label}</FormLabel>
          <FormControl>
            <Input
              type='number'
              min={props.min}
              max={props.max}
              disabled={props.disabled}
              value={field.value as number | string}
              onChange={(event) =>
                field.onChange(Number(event.target.value || 0))
              }
            />
          </FormControl>
          <FormMessage />
        </FormItem>
      )}
    />
  )
}

function TextField(props: {
  form: UseFormReturn<SurpriseDayFormValues>
  name: FieldPath<SurpriseDayFormValues>
  label: string
  placeholder?: string
  disabled?: boolean
}) {
  return (
    <FormField
      control={props.form.control}
      name={props.name}
      render={({ field }) => (
        <FormItem>
          <FormLabel>{props.label}</FormLabel>
          <FormControl>
            <Input
              disabled={props.disabled}
              placeholder={props.placeholder}
              value={(field.value as string | undefined) || ''}
              onChange={field.onChange}
            />
          </FormControl>
          <FormMessage />
        </FormItem>
      )}
    />
  )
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

export function SurpriseDaySection(props: SurpriseDaySectionProps) {
  const { t } = useTranslation()
  const updateOption = useUpdateOption()
  const queryClient = useQueryClient()
  const [createDate, setCreateDate] = useState('')
  const [winners, setWinners] = useState<SurpriseDayWinner[]>([])
  const [winnersOpen, setWinnersOpen] = useState(false)

  const { form, handleSubmit, handleReset, isDirty, isSubmitting } =
    useSettingsForm<SurpriseDayFormValues>({
      resolver: zodResolver(
        surpriseDaySchema
      ) as Resolver<SurpriseDayFormValues>,
      defaultValues: props.defaultValues as unknown as SurpriseDayFormValues,
      onSubmit: async (_data, changedFields) => {
        for (const [key, value] of Object.entries(changedFields)) {
          await updateOption.mutateAsync({ key, value: serializeValue(value) })
        }
      },
    })

  const enabled = form.watch('surprise_day_setting.enabled')
  const eventsQuery = useQuery({
    queryKey: ['surprise-day', 'events'],
    queryFn: getSurpriseDayEvents,
  })

  const refreshEvents = () => {
    void queryClient.invalidateQueries({ queryKey: ['surprise-day', 'events'] })
  }

  const createMutation = useMutation({
    mutationFn: createSurpriseDayEvent,
    onSuccess: (res) => {
      if (res.success) {
        toast.success(res.message || t('Event created'))
        setCreateDate('')
        refreshEvents()
      }
    },
  })
  const settleMutation = useMutation({
    mutationFn: settleSurpriseDayEvent,
    onSuccess: (res) => {
      if (res.success) toast.success(res.message || t('Settlement completed'))
      refreshEvents()
    },
  })
  const cancelMutation = useMutation({
    mutationFn: cancelSurpriseDayEvent,
    onSuccess: (res) => {
      if (res.success) toast.success(res.message || t('Event cancelled'))
      refreshEvents()
    },
  })
  const resetMutation = useMutation({
    mutationFn: resetSurpriseDayEvent,
    onSuccess: (res) => {
      if (res.success) toast.success(res.message || t('Event reset'))
      refreshEvents()
    },
  })

  const confirmAction = (message: string, action: () => void) => {
    if (window.confirm(message)) action()
  }

  return (
    <SettingsSection
      title={t('Surprise day')}
      description={t(
        'Configure surprise day rewards and manage activity settlement.'
      )}
    >
      <div className='space-y-6'>
        <Form {...form}>
          <form onSubmit={handleSubmit} className='space-y-6'>
            <Card>
              <CardHeader>
                <CardTitle>{t('Activity settings')}</CardTitle>
                <CardDescription>
                  {t(
                    'Random weekly surprise day rewards users by consumption ranking and lucky draw.'
                  )}
                </CardDescription>
              </CardHeader>
              <CardContent className='space-y-4'>
                <FormField
                  control={form.control}
                  name='surprise_day_setting.enabled'
                  render={({ field }) => (
                    <FormItem className='flex flex-row items-center justify-between rounded-lg border p-4'>
                      <div className='space-y-0.5'>
                        <FormLabel className='text-base'>
                          {t('Enable surprise day')}
                        </FormLabel>
                      </div>
                      <FormControl>
                        <Switch
                          checked={field.value}
                          onCheckedChange={field.onChange}
                        />
                      </FormControl>
                    </FormItem>
                  )}
                />
                <div className='grid gap-4 md:grid-cols-3'>
                  <FormField
                    control={form.control}
                    name='surprise_day_setting.visibility'
                    render={({ field }) => (
                      <FormItem>
                        <FormLabel>{t('Board visibility')}</FormLabel>
                        <Select
                          value={field.value}
                          disabled={!enabled}
                          onValueChange={field.onChange}
                        >
                          <FormControl>
                            <SelectTrigger className='w-full'>
                              <SelectValue />
                            </SelectTrigger>
                          </FormControl>
                          <SelectContent>
                            <SelectItem value='all'>
                              {t('Visible to all users')}
                            </SelectItem>
                            <SelectItem value='admin'>
                              {t('Admins only')}
                            </SelectItem>
                          </SelectContent>
                        </Select>
                        <FormMessage />
                      </FormItem>
                    )}
                  />
                  <TextField
                    form={form}
                    name='surprise_day_setting.timezone'
                    label={t('Timezone')}
                    placeholder='Asia/Shanghai'
                    disabled={!enabled}
                  />
                  <TextField
                    form={form}
                    name='surprise_day_setting.exclude_user_ids'
                    label={t('Excluded user IDs')}
                    placeholder='1,2,3'
                    disabled={!enabled}
                  />
                </div>
              </CardContent>
            </Card>

            <Card>
              <CardHeader>
                <CardTitle>{t('Reward rules')}</CardTitle>
                <CardDescription>
                  {t('Configure ranking refund ratios and lucky draw rewards.')}
                </CardDescription>
              </CardHeader>
              <CardContent className='grid gap-4 md:grid-cols-3'>
                <NumberField
                  form={form}
                  name='surprise_day_setting.top1_refund_percent'
                  label={t('Top 1 refund percent')}
                  min={0}
                  max={100}
                  disabled={!enabled}
                />
                <NumberField
                  form={form}
                  name='surprise_day_setting.top2_refund_percent'
                  label={t('Top 2 refund percent')}
                  min={0}
                  max={100}
                  disabled={!enabled}
                />
                <NumberField
                  form={form}
                  name='surprise_day_setting.top3_refund_percent'
                  label={t('Top 3 refund percent')}
                  min={0}
                  max={100}
                  disabled={!enabled}
                />
                <NumberField
                  form={form}
                  name='surprise_day_setting.lucky_draw_count'
                  label={t('Lucky draw count')}
                  min={0}
                  disabled={!enabled}
                />
                <NumberField
                  form={form}
                  name='surprise_day_setting.lucky_draw_quota'
                  label={t('Lucky draw quota')}
                  min={0}
                  disabled={!enabled}
                />
                <NumberField
                  form={form}
                  name='surprise_day_setting.settlement_hour'
                  label={t('Settlement hour')}
                  min={0}
                  max={23}
                  disabled={!enabled}
                />
                <NumberField
                  form={form}
                  name='surprise_day_setting.settlement_minute'
                  label={t('Settlement minute')}
                  min={0}
                  max={59}
                  disabled={!enabled}
                />
              </CardContent>
            </Card>

            <div className='flex justify-end gap-2'>
              <Button
                type='button'
                variant='outline'
                onClick={handleReset}
                disabled={!isDirty}
              >
                {t('Reset')}
              </Button>
              <Button type='submit' disabled={!isDirty || isSubmitting}>
                {t('Save changes')}
              </Button>
            </div>
          </form>
        </Form>

        <Card>
          <CardHeader>
            <CardTitle>{t('Event management')}</CardTitle>
            <CardDescription>
              {t('Create, settle, cancel and reset surprise day events.')}
            </CardDescription>
          </CardHeader>
          <CardContent className='space-y-4'>
            <div className='flex flex-wrap items-center gap-2'>
              <Input
                type='date'
                value={createDate}
                onChange={(event) => setCreateDate(event.target.value)}
                className='w-auto'
              />
              <Button
                type='button'
                disabled={!createDate || createMutation.isPending}
                onClick={() => createMutation.mutate(createDate)}
              >
                <CalendarDays className='me-2 size-4' />
                {t('Create event')}
              </Button>
            </div>

            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>ID</TableHead>
                  <TableHead>{t('Date')}</TableHead>
                  <TableHead>{t('Status')}</TableHead>
                  <TableHead>{t('Created at')}</TableHead>
                  <TableHead>{t('Winners')}</TableHead>
                  <TableHead>{t('Actions')}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {(eventsQuery.data || []).map((item) => {
                  const event = item.event
                  if (!event) return null
                  return (
                    <TableRow key={event.id}>
                      <TableCell>{event.id}</TableCell>
                      <TableCell>{event.event_date}</TableCell>
                      <TableCell>{t(statusText(event.status))}</TableCell>
                      <TableCell>{formatTime(event.created_at)}</TableCell>
                      <TableCell>{item.winners?.length || 0}</TableCell>
                      <TableCell>
                        <div className='flex flex-wrap gap-2'>
                          {event.status === 0 ? (
                            <>
                              <Button
                                type='button'
                                size='sm'
                                disabled={settleMutation.isPending}
                                onClick={() =>
                                  confirmAction(
                                    t('Confirm settlement for this event?'),
                                    () => settleMutation.mutate(event.id)
                                  )
                                }
                              >
                                <Sparkles className='me-2 size-4' />
                                {t('Settle')}
                              </Button>
                              <Button
                                type='button'
                                variant='destructive'
                                size='sm'
                                disabled={cancelMutation.isPending}
                                onClick={() =>
                                  confirmAction(
                                    t('Confirm cancel this event?'),
                                    () => cancelMutation.mutate(event.id)
                                  )
                                }
                              >
                                <Trash2 className='me-2 size-4' />
                                {t('Cancel')}
                              </Button>
                            </>
                          ) : null}
                          {event.status === 1 ? (
                            <>
                              <Button
                                type='button'
                                variant='outline'
                                size='sm'
                                onClick={() => {
                                  setWinners(item.winners || [])
                                  setWinnersOpen(true)
                                }}
                              >
                                <Eye className='me-2 size-4' />
                                {t('View winners')}
                              </Button>
                              <Button
                                type='button'
                                variant='outline'
                                size='sm'
                                disabled={resetMutation.isPending}
                                onClick={() =>
                                  confirmAction(
                                    t('Confirm reset this event?'),
                                    () => resetMutation.mutate(event.id)
                                  )
                                }
                              >
                                <RotateCcw className='me-2 size-4' />
                                {t('Reset')}
                              </Button>
                            </>
                          ) : null}
                        </div>
                      </TableCell>
                    </TableRow>
                  )
                })}
              </TableBody>
            </Table>
            {!eventsQuery.isLoading && (eventsQuery.data || []).length === 0 ? (
              <EmptyState
                title={t('No events')}
                description={t(
                  'Create an event to start surprise day settlement.'
                )}
              />
            ) : null}
          </CardContent>
        </Card>
      </div>

      <Dialog open={winnersOpen} onOpenChange={setWinnersOpen}>
        <DialogContent className='max-w-3xl'>
          <DialogHeader>
            <DialogTitle>{t('Winners')}</DialogTitle>
            <DialogDescription>
              {t('Reward details for the selected event.')}
            </DialogDescription>
          </DialogHeader>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t('User')}</TableHead>
                <TableHead>{t('Rank')}</TableHead>
                <TableHead>{t('Reward quota')}</TableHead>
                <TableHead>{t('Reason')}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {winners.map((winner) => (
                <TableRow
                  key={
                    winner.id ??
                    `${winner.user_id ?? 'user'}-${winner.rank ?? 'unranked'}-${winner.reason ?? ''}`
                  }
                >
                  <TableCell>
                    {winner.username || winner.user_id || '-'}
                  </TableCell>
                  <TableCell>{winner.rank || '-'}</TableCell>
                  <TableCell>
                    {winner.reward_quota ||
                      winner.refund_quota ||
                      winner.quota ||
                      0}
                  </TableCell>
                  <TableCell>{winner.reason || '-'}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
          {winners.length === 0 ? <EmptyState title={t('No winners')} /> : null}
        </DialogContent>
      </Dialog>
    </SettingsSection>
  )
}
