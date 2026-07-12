import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation } from '@tanstack/react-query'
import { Send } from 'lucide-react'
import type { Resolver } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import * as z from 'zod'

import { Button } from '@/components/design-system/button'
import { Input } from '@/components/design-system/input'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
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
import { api } from '@/lib/api'

import { SettingsSection } from '../components/settings-section'
import { useSettingsForm } from '../hooks/use-settings-form'
import { useUpdateOption } from '../hooks/use-update-option'
import type { FlatMonitorAlertValues } from './monitor-alert-defaults'

const monitorAlertSchema = z.object({
  monitor_alert_setting: z.object({
    enabled: z.boolean(),
    serverchan_send_key: z.string().optional(),
    site_name: z.string().optional(),
    check_interval_minutes: z.number().int().min(1),
    alert_cooldown_minutes: z.number().int().min(1),
    timezone: z.string().min(1),
    cpu_alert_enabled: z.boolean(),
    cpu_alert_threshold: z.number().min(1).max(100),
    memory_alert_enabled: z.boolean(),
    memory_alert_threshold: z.number().min(1).max(100),
    disk_alert_enabled: z.boolean(),
    disk_alert_threshold: z.number().min(1).max(100),
    channel_mass_fail_enabled: z.boolean(),
    channel_mass_fail_count: z.number().int().min(1),
    all_channel_down_enabled: z.boolean(),
    error_rate_alert_enabled: z.boolean(),
    error_rate_threshold: z.number().min(1).max(100),
    error_rate_min_samples: z.number().int().min(1),
    slow_request_alert_enabled: z.boolean(),
    slow_request_threshold_sec: z.number().int().min(1),
    slow_stream_ttfb_threshold_sec: z.number().int().min(1),
    slow_request_min_count: z.number().int().min(1),
    daily_report_enabled: z.boolean(),
    daily_report_hour: z.number().int().min(0).max(23),
    balance_alert_enabled: z.boolean(),
    low_balance_threshold: z.number().min(0),
    quota_exhausted_alert_enabled: z.boolean(),
  }),
})

type MonitorAlertFormValues = z.infer<typeof monitorAlertSchema>

type MonitorAlertSectionProps = {
  defaultValues: FlatMonitorAlertValues
}

const presets = {
  light: {
    check_interval_minutes: 10,
    alert_cooldown_minutes: 60,
    cpu_alert_threshold: 95,
    memory_alert_threshold: 90,
    disk_alert_threshold: 95,
    error_rate_threshold: 50,
    slow_request_threshold_sec: 120,
  },
  medium: {
    check_interval_minutes: 5,
    alert_cooldown_minutes: 30,
    cpu_alert_threshold: 90,
    memory_alert_threshold: 85,
    disk_alert_threshold: 90,
    error_rate_threshold: 30,
    slow_request_threshold_sec: 60,
  },
  heavy: {
    check_interval_minutes: 3,
    alert_cooldown_minutes: 15,
    cpu_alert_threshold: 85,
    memory_alert_threshold: 80,
    disk_alert_threshold: 85,
    error_rate_threshold: 20,
    slow_request_threshold_sec: 30,
  },
} as const

async function testMonitorAlert() {
  const res = await api.post<{ success: boolean; message: string }>(
    '/api/monitor_alert/test'
  )
  return res.data
}

function serializeValue(value: unknown): string | boolean | number {
  if (typeof value === 'boolean') return String(value)
  if (typeof value === 'number') {
    return Number.isFinite(value) ? String(value) : '0'
  }
  if (typeof value === 'string') return value
  return String(value ?? '')
}

export function MonitorAlertSection({
  defaultValues,
}: MonitorAlertSectionProps) {
  const { t } = useTranslation()
  const updateOption = useUpdateOption()

  const { form, handleSubmit, handleReset, isDirty, isSubmitting } =
    useSettingsForm<MonitorAlertFormValues>({
      resolver: zodResolver(
        monitorAlertSchema
      ) as Resolver<MonitorAlertFormValues>,
      defaultValues: defaultValues as unknown as MonitorAlertFormValues,
      onSubmit: async (_data, changedFields) => {
        for (const [key, value] of Object.entries(changedFields)) {
          await updateOption.mutateAsync({ key, value: serializeValue(value) })
        }
      },
    })

  const testMutation = useMutation({
    mutationFn: testMonitorAlert,
    onSuccess: (res) => {
      if (res.success) {
        toast.success(t('Test alert sent. Please check WeChat.'))
      } else {
        toast.error(res.message || t('Test failed'))
      }
    },
  })

  const applyPreset = (name: keyof typeof presets) => {
    const preset = presets[name]
    Object.entries(preset).forEach(([key, value]) => {
      form.setValue(
        `monitor_alert_setting.${key}` as keyof MonitorAlertFormValues,
        value as never,
        { shouldDirty: true }
      )
    })
    toast.success(t('Preset applied'))
  }

  return (
    <SettingsSection
      title={t('Monitor alerts')}
      description={t(
        'Send ServerChan notifications for system and channel anomalies.'
      )}
    >
      <Form {...form}>
        <form onSubmit={handleSubmit} className='space-y-6'>
          <div className='flex flex-wrap justify-end gap-2'>
            <Button
              type='button'
              variant='outline'
              onClick={() => applyPreset('light')}
            >
              {t('Light monitoring')}
            </Button>
            <Button
              type='button'
              variant='outline'
              onClick={() => applyPreset('medium')}
            >
              {t('Recommended monitoring')}
            </Button>
            <Button
              type='button'
              variant='outline'
              onClick={() => applyPreset('heavy')}
            >
              {t('Strict monitoring')}
            </Button>
            <Button
              type='button'
              variant='secondary'
              disabled={testMutation.isPending}
              onClick={() => testMutation.mutate()}
            >
              <Send className='me-2 size-4' />
              {t('Send test alert')}
            </Button>
          </div>

          <Card>
            <CardHeader>
              <CardTitle>{t('Basic settings')}</CardTitle>
              <CardDescription>
                {t('Configure notification channel and schedule.')}
              </CardDescription>
            </CardHeader>
            <CardContent className='space-y-4'>
              <FormField
                control={form.control}
                name='monitor_alert_setting.enabled'
                render={({ field }) => (
                  <FormItem className='flex flex-row items-center justify-between rounded-lg border p-4'>
                    <div className='space-y-0.5'>
                      <FormLabel className='text-base'>
                        {t('Enable monitor alerts')}
                      </FormLabel>
                      <FormDescription>
                        {t('Start periodic checks and alert notifications.')}
                      </FormDescription>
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

              <div className='grid gap-4 md:grid-cols-2'>
                <TextField
                  form={form}
                  name='monitor_alert_setting.serverchan_send_key'
                  label={t('ServerChan SendKey')}
                  type='password'
                />
                <TextField
                  form={form}
                  name='monitor_alert_setting.site_name'
                  label={t('Site name')}
                />
                <NumberField
                  form={form}
                  name='monitor_alert_setting.check_interval_minutes'
                  label={t('Check interval')}
                  suffix={t('minutes')}
                  min={1}
                />
                <NumberField
                  form={form}
                  name='monitor_alert_setting.alert_cooldown_minutes'
                  label={t('Alert cooldown')}
                  suffix={t('minutes')}
                  min={1}
                />
                <TextField
                  form={form}
                  name='monitor_alert_setting.timezone'
                  label={t('Timezone')}
                  placeholder='Asia/Shanghai'
                />
                <NumberField
                  form={form}
                  name='monitor_alert_setting.daily_report_hour'
                  label={t('Daily report hour')}
                  min={0}
                  max={23}
                />
              </div>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle>{t('System resource alerts')}</CardTitle>
              <CardDescription>
                {t('Alert when CPU, memory or disk usage exceeds thresholds.')}
              </CardDescription>
            </CardHeader>
            <CardContent className='grid gap-4 md:grid-cols-3'>
              <SwitchField
                form={form}
                name='monitor_alert_setting.cpu_alert_enabled'
                label={t('CPU alert')}
              />
              <NumberField
                form={form}
                name='monitor_alert_setting.cpu_alert_threshold'
                label={t('CPU threshold')}
                suffix='%'
                min={1}
                max={100}
              />
              <SwitchField
                form={form}
                name='monitor_alert_setting.memory_alert_enabled'
                label={t('Memory alert')}
              />
              <NumberField
                form={form}
                name='monitor_alert_setting.memory_alert_threshold'
                label={t('Memory threshold')}
                suffix='%'
                min={1}
                max={100}
              />
              <SwitchField
                form={form}
                name='monitor_alert_setting.disk_alert_enabled'
                label={t('Disk alert')}
              />
              <NumberField
                form={form}
                name='monitor_alert_setting.disk_alert_threshold'
                label={t('Disk threshold')}
                suffix='%'
                min={1}
                max={100}
              />
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle>{t('Channel and request alerts')}</CardTitle>
              <CardDescription>
                {t(
                  'Alert on channel failures, high error rates and slow requests.'
                )}
              </CardDescription>
            </CardHeader>
            <CardContent className='grid gap-4 md:grid-cols-2'>
              <SwitchField
                form={form}
                name='monitor_alert_setting.channel_mass_fail_enabled'
                label={t('Channel mass failure alert')}
              />
              <NumberField
                form={form}
                name='monitor_alert_setting.channel_mass_fail_count'
                label={t('Mass failure channel count')}
                min={1}
              />
              <SwitchField
                form={form}
                name='monitor_alert_setting.all_channel_down_enabled'
                label={t('All channels down alert')}
              />
              <SwitchField
                form={form}
                name='monitor_alert_setting.error_rate_alert_enabled'
                label={t('Error rate alert')}
              />
              <NumberField
                form={form}
                name='monitor_alert_setting.error_rate_threshold'
                label={t('Error rate threshold')}
                suffix='%'
                min={1}
                max={100}
              />
              <NumberField
                form={form}
                name='monitor_alert_setting.error_rate_min_samples'
                label={t('Error rate minimum samples')}
                min={1}
              />
              <SwitchField
                form={form}
                name='monitor_alert_setting.slow_request_alert_enabled'
                label={t('Slow request alert')}
              />
              <NumberField
                form={form}
                name='monitor_alert_setting.slow_request_threshold_sec'
                label={t('Slow request threshold')}
                suffix={t('seconds')}
                min={1}
              />
              <NumberField
                form={form}
                name='monitor_alert_setting.slow_stream_ttfb_threshold_sec'
                label={t('Slow stream TTFB threshold')}
                suffix={t('seconds')}
                min={1}
              />
              <NumberField
                form={form}
                name='monitor_alert_setting.slow_request_min_count'
                label={t('Slow request minimum count')}
                min={1}
              />
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle>{t('Quota and balance alerts')}</CardTitle>
              <CardDescription>
                {t('Alert when upstream balance or user quota is exhausted.')}
              </CardDescription>
            </CardHeader>
            <CardContent className='grid gap-4 md:grid-cols-2'>
              <SwitchField
                form={form}
                name='monitor_alert_setting.daily_report_enabled'
                label={t('Daily report')}
              />
              <SwitchField
                form={form}
                name='monitor_alert_setting.balance_alert_enabled'
                label={t('Low balance alert')}
              />
              <NumberField
                form={form}
                name='monitor_alert_setting.low_balance_threshold'
                label={t('Low balance threshold')}
                min={0}
                step='0.01'
              />
              <SwitchField
                form={form}
                name='monitor_alert_setting.quota_exhausted_alert_enabled'
                label={t('Quota exhausted alert')}
              />
            </CardContent>
          </Card>

          <div className='flex justify-end gap-2'>
            <Button
              type='button'
              variant='outline'
              disabled={!isDirty || isSubmitting}
              onClick={handleReset}
            >
              {t('Reset')}
            </Button>
            <Button type='submit' disabled={!isDirty || isSubmitting}>
              {isSubmitting ? t('Saving...') : t('Save changes')}
            </Button>
          </div>
        </form>
      </Form>
    </SettingsSection>
  )
}

type FieldProps = {
  form: ReturnType<typeof useSettingsForm<MonitorAlertFormValues>>['form']
  name: keyof MonitorAlertFormValues | `monitor_alert_setting.${string}`
  label: string
  type?: string
  placeholder?: string
  min?: number
  max?: number
  step?: string
  suffix?: string
}

function TextField({
  form,
  name,
  label,
  type = 'text',
  placeholder,
}: FieldProps) {
  return (
    <FormField
      control={form.control}
      name={name as never}
      render={({ field }) => (
        <FormItem>
          <FormLabel>{label}</FormLabel>
          <FormControl>
            <Input
              type={type}
              placeholder={placeholder}
              {...field}
              value={(field.value as string) ?? ''}
            />
          </FormControl>
          <FormMessage />
        </FormItem>
      )}
    />
  )
}

function NumberField({
  form,
  name,
  label,
  min,
  max,
  step = '1',
  suffix,
}: FieldProps) {
  return (
    <FormField
      control={form.control}
      name={name as never}
      render={({ field }) => (
        <FormItem>
          <FormLabel>{label}</FormLabel>
          <FormControl>
            <div className='flex items-center gap-2'>
              <Input
                type='number'
                min={min}
                max={max}
                step={step}
                value={(field.value as number) ?? 0}
                onChange={(event) =>
                  field.onChange(Number(event.target.value || 0))
                }
              />
              {suffix && (
                <span className='text-muted-foreground text-sm'>{suffix}</span>
              )}
            </div>
          </FormControl>
          <FormMessage />
        </FormItem>
      )}
    />
  )
}

function SwitchField({ form, name, label }: FieldProps) {
  return (
    <FormField
      control={form.control}
      name={name as never}
      render={({ field }) => (
        <FormItem className='flex flex-row items-center justify-between rounded-lg border p-4'>
          <FormLabel>{label}</FormLabel>
          <FormControl>
            <Switch
              checked={Boolean(field.value)}
              onCheckedChange={field.onChange}
            />
          </FormControl>
        </FormItem>
      )}
    />
  )
}
