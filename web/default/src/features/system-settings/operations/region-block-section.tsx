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
import { Input } from '@/components/design-system/input'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/design-system/select'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/design-system/button'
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
import { Textarea } from '@/components/ui/textarea'
import { SettingsSection } from '../components/settings-section'
import { getRegionBlockSettings, updateRegionBlockSettings } from './api'

const regionBlockSchema = z.object({
  enabled: z.boolean(),
  allow_admin_pass: z.boolean(),
  scope: z.enum(['page', 'all']),
  countries: z.string(),
  whitelist: z.string(),
})

type RegionBlockFormValues = z.infer<typeof regionBlockSchema>

const fallbackValues: RegionBlockFormValues = {
  enabled: false,
  allow_admin_pass: true,
  scope: 'page',
  countries: 'CN',
  whitelist: '',
}

export function RegionBlockSection() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const { data, isLoading } = useQuery({
    queryKey: ['operation-region-block-settings'],
    queryFn: getRegionBlockSettings,
  })

  const form = useForm<RegionBlockFormValues>({
    resolver: zodResolver(regionBlockSchema) as Resolver<RegionBlockFormValues>,
    defaultValues: fallbackValues,
  })

  useEffect(() => {
    if (data?.data) {
      form.reset({
        enabled: Boolean(data.data.enabled),
        allow_admin_pass: data.data.allow_admin_pass !== false,
        scope: data.data.scope === 'all' ? 'all' : 'page',
        countries: data.data.countries || 'CN',
        whitelist: data.data.whitelist || '',
      })
    }
  }, [data?.data, form])

  const updateMutation = useMutation({
    mutationFn: updateRegionBlockSettings,
    onSuccess: (res) => {
      if (res.success) {
        toast.success(t('Setting updated successfully'))
        queryClient.invalidateQueries({
          queryKey: ['operation-region-block-settings'],
        })
      } else {
        toast.error(res.message || t('Failed to update setting'))
      }
    },
  })

  const onSubmit = async (values: RegionBlockFormValues) => {
    await updateMutation.mutateAsync({
      enabled: values.enabled,
      allow_admin_pass: values.allow_admin_pass,
      scope: values.scope,
      countries: values.countries.trim() || 'CN',
      whitelist: values.whitelist.trim(),
    })
  }

  if (isLoading) {
    return (
      <div className='text-muted-foreground'>{t('Loading settings...')}</div>
    )
  }

  return (
    <SettingsSection
      title={t('Region access restriction')}
      description={t(
        'Block visitors from selected countries using the Cloudflare CF-IPCountry header. Only effective for traffic that passes through Cloudflare. Whitelisted IPs are always allowed, even from a blocked region.'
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
                    {t('Enable region restriction')}
                  </FormLabel>
                  <FormDescription>
                    {t(
                      'When disabled, no region is restricted (zero impact on traffic).'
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
                {t('Region restriction is currently disabled.')}
              </AlertDescription>
            </Alert>
          )}

          <FormField
            control={form.control}
            name='allow_admin_pass'
            render={({ field }) => (
              <FormItem className='flex flex-row items-center justify-between rounded-lg border p-4'>
                <div className='space-y-0.5'>
                  <FormLabel className='text-base'>
                    {t('Allow administrators')}
                  </FormLabel>
                  <FormDescription>
                    {t('Logged-in administrators are never restricted.')}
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

          <FormField
            control={form.control}
            name='scope'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Restriction scope')}</FormLabel>
                <Select
                  items={[
                    { value: 'page', label: t('Frontend pages only') },
                    { value: 'all', label: t('Frontend pages and API (/v1)') },
                  ]}
                  value={field.value}
                  onValueChange={(value) => value && field.onChange(value)}
                >
                  <FormControl>
                    <SelectTrigger>
                      <SelectValue placeholder={t('Select restriction scope')} />
                    </SelectTrigger>
                  </FormControl>
                  <SelectContent alignItemWithTrigger={false}>
                    <SelectItem value='page'>{t('Frontend pages only')}</SelectItem>
                    <SelectItem value='all'>
                      {t('Frontend pages and API (/v1)')}
                    </SelectItem>
                  </SelectContent>
                </Select>
                <FormDescription>
                  {t('Choose whether the restriction also applies to API forwarding.')}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />

          <div className='grid gap-4 md:grid-cols-2'>
            <FormField
              control={form.control}
              name='countries'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Blocked country codes')}</FormLabel>
                  <FormControl>
                    <Input placeholder='CN' {...field} />
                  </FormControl>
                  <FormDescription>
                    {t('Uppercase ISO codes, comma-separated, e.g. CN,HK.')}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />

            <FormField
              control={form.control}
              name='whitelist'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Whitelisted IPs / CIDRs')}</FormLabel>
                  <FormControl>
                    <Textarea
                      placeholder='1.2.3.4, 203.0.113.0/24'
                      rows={4}
                      {...field}
                    />
                  </FormControl>
                  <FormDescription>
                    {t(
                      'Comma-separated single IPs or CIDRs. Matching IPs are always allowed.'
                    )}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
          </div>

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
