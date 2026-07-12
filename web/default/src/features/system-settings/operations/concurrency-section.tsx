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
import { useEffect } from 'react'
import * as z from 'zod'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useForm, type Resolver } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Button } from '@/components/design-system/button'
import { Input } from '@/components/design-system/input'
import { Alert, AlertDescription } from '@/components/ui/alert'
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
import { getConcurrencySettings, updateConcurrencySettings } from './api'

const concurrencySchema = z.object({
  enabled: z.boolean(),
  free_default: z.number().int().min(1).max(100),
  paid_default: z.number().int().min(1).max(100),
})

type ConcurrencyFormValues = z.infer<typeof concurrencySchema>

const fallbackValues: ConcurrencyFormValues = {
  enabled: false,
  free_default: 1,
  paid_default: 10,
}

export function ConcurrencySection() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const { data, isLoading } = useQuery({
    queryKey: ['operation-concurrency-settings'],
    queryFn: getConcurrencySettings,
  })

  const form = useForm<ConcurrencyFormValues>({
    resolver: zodResolver(concurrencySchema) as Resolver<ConcurrencyFormValues>,
    defaultValues: fallbackValues,
  })

  useEffect(() => {
    if (data?.data) {
      form.reset({
        enabled: Boolean(data.data.enabled),
        free_default: Number(data.data.free_default || 1),
        paid_default: Number(data.data.paid_default || 10),
      })
    }
  }, [data?.data, form])

  const updateMutation = useMutation({
    mutationFn: updateConcurrencySettings,
    onSuccess: (res) => {
      if (res.success) {
        toast.success(t('Setting updated successfully'))
        queryClient.invalidateQueries({
          queryKey: ['operation-concurrency-settings'],
        })
      } else {
        toast.error(res.message || t('Failed to update setting'))
      }
    },
  })

  const onSubmit = async (values: ConcurrencyFormValues) => {
    await updateMutation.mutateAsync(values)
  }

  if (isLoading) {
    return <div className='text-muted-foreground'>{t('Loading settings...')}</div>
  }

  return (
    <SettingsSection
      title={t('User concurrency limits')}
      description={t(
        'Limit how many API requests a single user can run at the same time.'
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
                    {t('Enable concurrency limits')}
                  </FormLabel>
                  <FormDescription>
                    {t(
                      'When disabled, all users can run unlimited concurrent requests.'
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

          {!form.watch('enabled') && (
            <Alert>
              <AlertDescription>
                {t('Concurrency limits are currently disabled.')}
              </AlertDescription>
            </Alert>
          )}

          <div className='grid gap-4 md:grid-cols-2'>
            <FormField
              control={form.control}
              name='free_default'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Default concurrency for free users')}</FormLabel>
                  <FormControl>
                    <Input
                      type='number'
                      min={1}
                      max={100}
                      step={1}
                      value={field.value}
                      onChange={(event) =>
                        field.onChange(Number(event.target.value || 1))
                      }
                    />
                  </FormControl>
                  <FormDescription>
                    {t('Used when a user has no custom concurrency limit.')}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />

            <FormField
              control={form.control}
              name='paid_default'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Default concurrency for paid users')}</FormLabel>
                  <FormControl>
                    <Input
                      type='number'
                      min={1}
                      max={100}
                      step={1}
                      value={field.value}
                      onChange={(event) =>
                        field.onChange(Number(event.target.value || 1))
                      }
                    />
                  </FormControl>
                  <FormDescription>
                    {t('Paid users are detected from successful payments.')}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
          </div>

          <Alert>
            <AlertDescription>
              {t(
                'Per-user limits should be configured from user management after this global policy is enabled.'
              )}
            </AlertDescription>
          </Alert>

          <div className='flex justify-end'>
            <Button type='submit' disabled={updateMutation.isPending}>
              {updateMutation.isPending ? t('Saving...') : t('Save changes')}
            </Button>
          </div>
        </form>
      </Form>
    </SettingsSection>
  )
}
