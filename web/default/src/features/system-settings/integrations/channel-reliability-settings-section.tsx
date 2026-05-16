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
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { SettingsSection } from '../components/settings-section'
import { useUpdateOption } from '../hooks/use-update-option'

// ============================================================================
// Defaults (mirror backend service/channel_health.go and channel_cooldown_config.go)
// ============================================================================

const DEFAULT_HEALTH_CONFIG = {
  enabled: false,
  window_minutes: 30,
  min_confidence_sample: 20,
}

const DEFAULT_COOLDOWN_CONFIG = {
  enabled: true,
  fail_threshold: 3,
  slow_request_threshold_sec: 0,
  auth_cooldown_sec: 120,
  server_cooldown_sec: 60,
  timeout_cooldown_sec: 30,
  rate_limit_cooldown_sec: 60,
  soft_error_cooldown_sec: 60,
  slow_cooldown_sec: 30,
  max_cooldown_sec: 1800,
  min_cooldown_sec: 10,
  auto_ban_after_cooldowns: 0,
}

// ============================================================================
// Health card
// ============================================================================

const healthSchema = z.object({
  enabled: z.boolean(),
  window_minutes: z.coerce.number().int().min(1, 'Must be at least 1 minute'),
  min_confidence_sample: z.coerce
    .number()
    .int()
    .min(1, 'Must be at least 1 sample'),
})

type HealthFormValues = z.output<typeof healthSchema>
type HealthFormInput = z.input<typeof healthSchema>

function parseHealthConfig(raw: string | undefined | null): HealthFormValues {
  if (!raw) return { ...DEFAULT_HEALTH_CONFIG }
  try {
    const parsed = JSON.parse(raw)
    if (parsed && typeof parsed === 'object') {
      return {
        enabled: Boolean(parsed.enabled),
        window_minutes:
          typeof parsed.window_minutes === 'number' &&
          parsed.window_minutes > 0
            ? parsed.window_minutes
            : DEFAULT_HEALTH_CONFIG.window_minutes,
        min_confidence_sample:
          typeof parsed.min_confidence_sample === 'number' &&
          parsed.min_confidence_sample > 0
            ? parsed.min_confidence_sample
            : DEFAULT_HEALTH_CONFIG.min_confidence_sample,
      }
    }
  } catch {
    /* fall through */
  }
  return { ...DEFAULT_HEALTH_CONFIG }
}

function ChannelHealthSettingsCard({ rawValue }: { rawValue: string }) {
  const { t } = useTranslation()
  const updateOption = useUpdateOption()

  // The parent re-mounts this card whenever rawValue changes (via React key),
  // so parseHealthConfig only runs at mount and the form is always reset
  // through native React lifecycle instead of a manual effect.
  const form = useForm<HealthFormInput, unknown, HealthFormValues>({
    resolver: zodResolver(healthSchema),
    defaultValues: parseHealthConfig(rawValue) as HealthFormInput,
  })

  const onSubmit = async (values: HealthFormValues) => {
    if (!form.formState.isDirty) {
      toast.info(t('No changes to save'))
      return
    }
    await updateOption.mutateAsync({
      key: 'HealthConfig',
      value: JSON.stringify(values),
    })
    // Treat the submitted values as the new baseline so subsequent submits
    // without further edits are correctly reported as a no-op.
    form.reset(values as HealthFormInput)
  }

  return (
    <SettingsSection
      title={t('Channel health scoring')}
      description={t(
        'Track each channel rolling success rate and surface a health badge in the channel list'
      )}
    >
      <Form {...form}>
        <form onSubmit={form.handleSubmit(onSubmit)} className='space-y-6'>
          <FormField
            control={form.control}
            name='enabled'
            render={({ field }) => (
              <FormItem className='flex flex-row items-center justify-between rounded-lg border p-4'>
                <div className='space-y-0.5'>
                  <FormLabel className='text-base'>
                    {t('Enable health scoring')}
                  </FormLabel>
                  <FormDescription>
                    {t(
                      'Aggregate request outcomes inside a sliding window to compute per-channel health'
                    )}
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

          <div className='grid gap-6 md:grid-cols-2'>
            <FormField
              control={form.control}
              name='window_minutes'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Sliding window (minutes)')}</FormLabel>
                  <FormControl>
                    <Input
                      type='number'
                      min={1}
                      step={1}
                      value={
                        typeof field.value === 'number' &&
                        Number.isFinite(field.value)
                          ? field.value
                          : ''
                      }
                      onChange={(e) => field.onChange(e.target.valueAsNumber)}
                      name={field.name}
                      onBlur={field.onBlur}
                      ref={field.ref}
                    />
                  </FormControl>
                  <FormDescription>
                    {t(
                      'Only requests inside this window count toward the health score'
                    )}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />

            <FormField
              control={form.control}
              name='min_confidence_sample'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Min samples for confidence')}</FormLabel>
                  <FormControl>
                    <Input
                      type='number'
                      min={1}
                      step={1}
                      value={
                        typeof field.value === 'number' &&
                        Number.isFinite(field.value)
                          ? field.value
                          : ''
                      }
                      onChange={(e) => field.onChange(e.target.valueAsNumber)}
                      name={field.name}
                      onBlur={field.onBlur}
                      ref={field.ref}
                    />
                  </FormControl>
                  <FormDescription>
                    {t(
                      'Below this many samples the score keeps an optimistic value to avoid noise'
                    )}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
          </div>

          <Button type='submit' disabled={updateOption.isPending}>
            {updateOption.isPending
              ? t('Saving...')
              : t('Save health settings')}
          </Button>
        </form>
      </Form>
    </SettingsSection>
  )
}

// ============================================================================
// Cooldown card
// ============================================================================

const cooldownSchema = z.object({
  enabled: z.boolean(),
  fail_threshold: z.coerce.number().int().min(1, 'Must be at least 1'),
  slow_request_threshold_sec: z.coerce.number().int().min(0, 'Must be >= 0'),
  auth_cooldown_sec: z.coerce.number().int().min(1, 'Must be at least 1'),
  server_cooldown_sec: z.coerce.number().int().min(1, 'Must be at least 1'),
  timeout_cooldown_sec: z.coerce.number().int().min(1, 'Must be at least 1'),
  rate_limit_cooldown_sec: z.coerce.number().int().min(1, 'Must be at least 1'),
  soft_error_cooldown_sec: z.coerce.number().int().min(1, 'Must be at least 1'),
  slow_cooldown_sec: z.coerce.number().int().min(1, 'Must be at least 1'),
  max_cooldown_sec: z.coerce.number().int().min(1, 'Must be at least 1'),
  min_cooldown_sec: z.coerce.number().int().min(1, 'Must be at least 1'),
  auto_ban_after_cooldowns: z.coerce.number().int().min(0, 'Must be >= 0'),
})

type CooldownFormValues = z.output<typeof cooldownSchema>
type CooldownFormInput = z.input<typeof cooldownSchema>

function parseCooldownConfig(
  raw: string | undefined | null
): CooldownFormValues {
  if (!raw) return { ...DEFAULT_COOLDOWN_CONFIG }
  try {
    const parsed = JSON.parse(raw)
    if (parsed && typeof parsed === 'object') {
      const pickInt = (
        key: keyof typeof DEFAULT_COOLDOWN_CONFIG,
        allowZero = false
      ): number => {
        const raw = (parsed as Record<string, unknown>)[key]
        if (typeof raw === 'number' && (allowZero ? raw >= 0 : raw > 0)) {
          return Math.floor(raw)
        }
        return DEFAULT_COOLDOWN_CONFIG[key] as number
      }
      return {
        enabled:
          typeof parsed.enabled === 'boolean'
            ? parsed.enabled
            : DEFAULT_COOLDOWN_CONFIG.enabled,
        fail_threshold: pickInt('fail_threshold'),
        slow_request_threshold_sec: pickInt('slow_request_threshold_sec', true),
        auth_cooldown_sec: pickInt('auth_cooldown_sec'),
        server_cooldown_sec: pickInt('server_cooldown_sec'),
        timeout_cooldown_sec: pickInt('timeout_cooldown_sec'),
        rate_limit_cooldown_sec: pickInt('rate_limit_cooldown_sec'),
        soft_error_cooldown_sec: pickInt('soft_error_cooldown_sec'),
        slow_cooldown_sec: pickInt('slow_cooldown_sec'),
        max_cooldown_sec: pickInt('max_cooldown_sec'),
        min_cooldown_sec: pickInt('min_cooldown_sec'),
        auto_ban_after_cooldowns: pickInt('auto_ban_after_cooldowns', true),
      }
    }
  } catch {
    /* fall through */
  }
  return { ...DEFAULT_COOLDOWN_CONFIG }
}

const COOLDOWN_NUMBER_FIELDS: Array<{
  name: keyof Omit<CooldownFormValues, 'enabled'>
  labelKey: string
  descriptionKey: string
  min: number
}> = [
  {
    name: 'fail_threshold',
    labelKey: 'Failure threshold',
    descriptionKey:
      'Number of consecutive failures before a channel enters cooldown',
    min: 1,
  },
  {
    name: 'slow_request_threshold_sec',
    labelKey: 'Slow request threshold (seconds)',
    descriptionKey: 'Treat requests slower than this as slow (0 to disable)',
    min: 0,
  },
  {
    name: 'auth_cooldown_sec',
    labelKey: 'Auth error cooldown (seconds)',
    descriptionKey: 'Cooldown duration for auth errors like 401, 403',
    min: 1,
  },
  {
    name: 'server_cooldown_sec',
    labelKey: 'Server error cooldown (seconds)',
    descriptionKey: 'Cooldown duration for 5xx server errors',
    min: 1,
  },
  {
    name: 'timeout_cooldown_sec',
    labelKey: 'Timeout cooldown (seconds)',
    descriptionKey: 'Cooldown duration when upstream times out',
    min: 1,
  },
  {
    name: 'rate_limit_cooldown_sec',
    labelKey: 'Rate limit cooldown (seconds)',
    descriptionKey: 'Cooldown duration when upstream returns 429',
    min: 1,
  },
  {
    name: 'soft_error_cooldown_sec',
    labelKey: 'Soft error cooldown (seconds)',
    descriptionKey: 'Cooldown duration for transient soft errors',
    min: 1,
  },
  {
    name: 'slow_cooldown_sec',
    labelKey: 'Slow request cooldown (seconds)',
    descriptionKey: 'Cooldown duration when a request exceeds the slow threshold',
    min: 1,
  },
  {
    name: 'min_cooldown_sec',
    labelKey: 'Min cooldown (seconds)',
    descriptionKey: 'Lower bound for the cooldown duration',
    min: 1,
  },
  {
    name: 'max_cooldown_sec',
    labelKey: 'Max cooldown (seconds)',
    descriptionKey: 'Upper bound for the cooldown duration',
    min: 1,
  },
  {
    name: 'auto_ban_after_cooldowns',
    labelKey: 'Auto-ban after N cooldowns',
    descriptionKey:
      'Automatically disable a channel after this many consecutive cooldowns (0 disables)',
    min: 0,
  },
]

function ChannelCooldownSettingsCard({ rawValue }: { rawValue: string }) {
  const { t } = useTranslation()
  const updateOption = useUpdateOption()

  const form = useForm<CooldownFormInput, unknown, CooldownFormValues>({
    resolver: zodResolver(cooldownSchema),
    defaultValues: parseCooldownConfig(rawValue) as CooldownFormInput,
  })

  const onSubmit = async (values: CooldownFormValues) => {
    if (!form.formState.isDirty) {
      toast.info(t('No changes to save'))
      return
    }
    await updateOption.mutateAsync({
      key: 'CooldownConfig',
      value: JSON.stringify(values),
    })
    form.reset(values as CooldownFormInput)
  }

  return (
    <SettingsSection
      title={t('Channel cooldown system')}
      description={t(
        'Temporarily remove failing channels from routing and gradually back off'
      )}
    >
      <Form {...form}>
        <form onSubmit={form.handleSubmit(onSubmit)} className='space-y-6'>
          <FormField
            control={form.control}
            name='enabled'
            render={({ field }) => (
              <FormItem className='flex flex-row items-center justify-between rounded-lg border p-4'>
                <div className='space-y-0.5'>
                  <FormLabel className='text-base'>
                    {t('Enable cooldown system')}
                  </FormLabel>
                  <FormDescription>
                    {t(
                      'Skip channels in cooldown when picking an upstream provider'
                    )}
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

          <div className='grid gap-6 md:grid-cols-2'>
            {COOLDOWN_NUMBER_FIELDS.map((cfg) => (
              <FormField
                key={cfg.name}
                control={form.control}
                name={cfg.name}
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t(cfg.labelKey)}</FormLabel>
                    <FormControl>
                      <Input
                        type='number'
                        min={cfg.min}
                        step={1}
                        value={
                          typeof field.value === 'number' &&
                          Number.isFinite(field.value)
                            ? field.value
                            : ''
                        }
                        onChange={(e) =>
                          field.onChange(e.target.valueAsNumber)
                        }
                        name={field.name}
                        onBlur={field.onBlur}
                        ref={field.ref}
                      />
                    </FormControl>
                    <FormDescription>{t(cfg.descriptionKey)}</FormDescription>
                    <FormMessage />
                  </FormItem>
                )}
              />
            ))}
          </div>

          <Button type='submit' disabled={updateOption.isPending}>
            {updateOption.isPending
              ? t('Saving...')
              : t('Save cooldown settings')}
          </Button>
        </form>
      </Form>
    </SettingsSection>
  )
}

// ============================================================================
// Combined section
// ============================================================================

export function ChannelReliabilitySettingsSection({
  defaultValues,
}: {
  defaultValues: { HealthConfig: string; CooldownConfig: string }
}) {
  return (
    <div className='space-y-8'>
      <ChannelHealthSettingsCard
        key={defaultValues.HealthConfig}
        rawValue={defaultValues.HealthConfig}
      />
      <ChannelCooldownSettingsCard
        key={defaultValues.CooldownConfig}
        rawValue={defaultValues.CooldownConfig}
      />
    </div>
  )
}
