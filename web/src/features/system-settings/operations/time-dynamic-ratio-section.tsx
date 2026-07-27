import { useEffect, useMemo, useState } from 'react'
import { useMutation, useQuery } from '@tanstack/react-query'
import { ArrowDown, ArrowUp, Pencil, Plus, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { api } from '@/lib/api'
import { Button } from '@/components/design-system/button'
import { Input } from '@/components/design-system/input'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/design-system/table'
import { Alert, AlertDescription } from '@/components/ui/alert'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { SettingsSection } from '../components/settings-section'
import {
  getTimeDynamicRatioSettings,
  updateTimeDynamicRatioSettings,
  type TimeDynamicRatioRule,
} from './api'

const WEEKDAY_LABELS: Record<number, string> = {
  1: 'Mon',
  2: 'Tue',
  3: 'Wed',
  4: 'Thu',
  5: 'Fri',
  6: 'Sat',
  7: 'Sun',
}

type GroupResponse = {
  success: boolean
  message: string
  data: string[]
}

type RuleDraft = {
  id: string
  name: string
  start_time: string
  end_time: string
  weekdays: string
  groups: string
  models: string
  multiplier: number
}

const emptyDraft: RuleDraft = {
  id: '',
  name: '',
  start_time: '00:00',
  end_time: '23:59',
  weekdays: '',
  groups: '',
  models: '',
  multiplier: 1,
}

function createRuleId() {
  if (typeof crypto !== 'undefined' && 'randomUUID' in crypto) {
    return crypto.randomUUID()
  }
  return Math.random().toString(36).slice(2)
}

function parseCsv(value: string): string[] {
  return value
    .split(',')
    .map((item) => item.trim())
    .filter(Boolean)
}

function parseWeekdays(value: string): number[] {
  return parseCsv(value)
    .map((item) => Number(item))
    .filter((item) => Number.isInteger(item) && item >= 1 && item <= 7)
}

function formatList(items: string[] | number[]) {
  if (!items || items.length === 0) return 'All'
  return items.join(', ')
}

function formatWeekdays(weekdays: number[]) {
  if (!weekdays || weekdays.length === 0 || weekdays.length === 7) return 'Every day'
  return weekdays.map((day) => WEEKDAY_LABELS[day] ?? String(day)).join(', ')
}

function ruleToDraft(rule: TimeDynamicRatioRule): RuleDraft {
  return {
    id: rule.id,
    name: rule.name,
    start_time: rule.start_time,
    end_time: rule.end_time,
    weekdays: rule.weekdays.join(','),
    groups: rule.groups.join(','),
    models: rule.models.join(','),
    multiplier: rule.multiplier,
  }
}

function draftToRule(
  draft: RuleDraft,
  currentRules: TimeDynamicRatioRule[],
  editingId: string | null
): TimeDynamicRatioRule {
  const existing = editingId
    ? currentRules.find((rule) => rule.id === editingId)
    : undefined

  return {
    id: existing?.id ?? createRuleId(),
    name: draft.name.trim() || 'Untitled rule',
    enabled: existing?.enabled ?? true,
    priority: existing?.priority ?? currentRules.length + 1,
    start_time: draft.start_time || '00:00',
    end_time: draft.end_time || '23:59',
    weekdays: parseWeekdays(draft.weekdays),
    groups: parseCsv(draft.groups),
    models: parseCsv(draft.models),
    multiplier: Number.isFinite(draft.multiplier) ? draft.multiplier : 1,
  }
}

export function TimeDynamicRatioSection() {
  const { t } = useTranslation()
  const [enabled, setEnabled] = useState(false)
  const [rules, setRules] = useState<TimeDynamicRatioRule[]>([])
  const [editingId, setEditingId] = useState<string | null>(null)
  const [draft, setDraft] = useState<RuleDraft>(emptyDraft)

  const { data, isLoading } = useQuery({
    queryKey: ['operation-time-dynamic-ratio'],
    queryFn: getTimeDynamicRatioSettings,
  })

  const { data: groupData } = useQuery({
    queryKey: ['groups'],
    queryFn: async () => {
      const res = await api.get<GroupResponse>('/api/group/')
      return res.data
    },
  })

  useEffect(() => {
    if (data?.data) {
      setEnabled(Boolean(data.data.enabled))
      setRules(data.data.rules ?? [])
    }
  }, [data?.data])

  const saveMutation = useMutation({
    mutationFn: updateTimeDynamicRatioSettings,
    onSuccess: (res) => {
      if (res.success) {
        toast.success(t('Setting updated successfully'))
      } else {
        toast.error(res.message || t('Failed to update setting'))
      }
    },
  })

  const saveSettings = async (
    nextEnabled = enabled,
    nextRules = rules
  ) => {
    const normalizedRules = nextRules.map((rule, index) => ({
      ...rule,
      priority: index + 1,
    }))
    setEnabled(nextEnabled)
    setRules(normalizedRules)
    await saveMutation.mutateAsync({ enabled: nextEnabled, rules: normalizedRules })
  }

  const groupHint = useMemo(() => {
    const groups = groupData?.data ?? []
    if (groups.length === 0) return ''
    return groups.join(', ')
  }, [groupData?.data])

  const startEdit = (rule: TimeDynamicRatioRule) => {
    setEditingId(rule.id)
    setDraft(ruleToDraft(rule))
  }

  const resetDraft = () => {
    setEditingId(null)
    setDraft(emptyDraft)
  }

  const saveDraft = async () => {
    const nextRule = draftToRule(draft, rules, editingId)
    const nextRules = editingId
      ? rules.map((rule) => (rule.id === editingId ? nextRule : rule))
      : [...rules, nextRule]
    resetDraft()
    await saveSettings(enabled, nextRules)
  }

  const updateRule = async (nextRule: TimeDynamicRatioRule) => {
    await saveSettings(
      enabled,
      rules.map((rule) => (rule.id === nextRule.id ? nextRule : rule))
    )
  }

  const deleteRule = async (ruleId: string) => {
    await saveSettings(
      enabled,
      rules.filter((rule) => rule.id !== ruleId)
    )
  }

  const moveRule = async (index: number, offset: -1 | 1) => {
    const target = index + offset
    if (target < 0 || target >= rules.length) return
    const nextRules = [...rules]
    ;[nextRules[index], nextRules[target]] = [nextRules[target], nextRules[index]]
    await saveSettings(enabled, nextRules)
  }

  if (isLoading) {
    return <div className='text-muted-foreground'>{t('Loading settings...')}</div>
  }

  return (
    <SettingsSection
      title={t('Time dynamic ratio')}
      description={t('Apply billing multipliers based on time, group and model rules.')}
    >
      <div className='space-y-6'>
        <div className='flex flex-row items-center justify-between rounded-lg border p-4'>
          <div className='space-y-0.5'>
            <Label className='text-base'>{t('Enable time dynamic ratio')}</Label>
            <p className='text-muted-foreground text-sm'>
              {t('Rules are matched by priority from top to bottom.')}
            </p>
          </div>
          <Switch
            checked={enabled}
            disabled={saveMutation.isPending}
            onCheckedChange={(checked) => saveSettings(checked, rules)}
          />
        </div>

        {!enabled && (
          <Alert>
            <AlertDescription>
              {t('Time dynamic ratio is currently disabled.')}
            </AlertDescription>
          </Alert>
        )}

        <Card>
          <CardHeader>
            <CardTitle>{editingId ? t('Edit rule') : t('Add rule')}</CardTitle>
            <CardDescription>
              {t('Use comma separated values for weekdays, groups and models.')}
            </CardDescription>
          </CardHeader>
          <CardContent className='space-y-4'>
            <div className='grid gap-4 md:grid-cols-2'>
              <div className='space-y-2'>
                <Label>{t('Rule name')}</Label>
                <Input
                  value={draft.name}
                  onChange={(event) =>
                    setDraft((current) => ({ ...current, name: event.target.value }))
                  }
                />
              </div>
              <div className='space-y-2'>
                <Label>{t('Multiplier')}</Label>
                <Input
                  type='number'
                  min={0}
                  step='0.01'
                  value={draft.multiplier}
                  onChange={(event) =>
                    setDraft((current) => ({
                      ...current,
                      multiplier: Number(event.target.value || 1),
                    }))
                  }
                />
              </div>
              <div className='space-y-2'>
                <Label>{t('Start time')}</Label>
                <Input
                  type='time'
                  value={draft.start_time}
                  onChange={(event) =>
                    setDraft((current) => ({ ...current, start_time: event.target.value }))
                  }
                />
              </div>
              <div className='space-y-2'>
                <Label>{t('End time')}</Label>
                <Input
                  type='time'
                  value={draft.end_time}
                  onChange={(event) =>
                    setDraft((current) => ({ ...current, end_time: event.target.value }))
                  }
                />
              </div>
              <div className='space-y-2'>
                <Label>{t('Weekdays')}</Label>
                <Input
                  placeholder='1,2,3,4,5'
                  value={draft.weekdays}
                  onChange={(event) =>
                    setDraft((current) => ({ ...current, weekdays: event.target.value }))
                  }
                />
                <p className='text-muted-foreground text-xs'>
                  {t('1 = Monday, 7 = Sunday. Empty means every day.')}
                </p>
              </div>
              <div className='space-y-2'>
                <Label>{t('Groups')}</Label>
                <Input
                  placeholder={groupHint || t('Empty means all groups')}
                  value={draft.groups}
                  onChange={(event) =>
                    setDraft((current) => ({ ...current, groups: event.target.value }))
                  }
                />
              </div>
              <div className='space-y-2 md:col-span-2'>
                <Label>{t('Models')}</Label>
                <Input
                  placeholder={t('Empty means all models')}
                  value={draft.models}
                  onChange={(event) =>
                    setDraft((current) => ({ ...current, models: event.target.value }))
                  }
                />
              </div>
            </div>
            <div className='flex justify-end gap-2'>
              {editingId && (
                <Button type='button' variant='outline' onClick={resetDraft}>
                  {t('Cancel')}
                </Button>
              )}
              <Button type='button' onClick={saveDraft} disabled={saveMutation.isPending}>
                <Plus className='me-2 size-4' />
                {editingId ? t('Save rule') : t('Add rule')}
              </Button>
            </div>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>{t('Rules')}</CardTitle>
            <CardDescription>{t('Higher rules are matched first.')}</CardDescription>
          </CardHeader>
          <CardContent>
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t('Priority')}</TableHead>
                  <TableHead>{t('Name')}</TableHead>
                  <TableHead>{t('Time')}</TableHead>
                  <TableHead>{t('Weekdays')}</TableHead>
                  <TableHead>{t('Groups')}</TableHead>
                  <TableHead>{t('Models')}</TableHead>
                  <TableHead>{t('Multiplier')}</TableHead>
                  <TableHead>{t('Enabled')}</TableHead>
                  <TableHead className='text-end'>{t('Actions')}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {rules.map((rule, index) => (
                  <TableRow key={rule.id}>
                    <TableCell>
                      <div className='flex items-center gap-1'>
                        <span>{index + 1}</span>
                        <Button
                          type='button'
                          size='icon'
                          variant='ghost'
                          disabled={index === 0}
                          onClick={() => moveRule(index, -1)}
                        >
                          <ArrowUp className='size-4' />
                        </Button>
                        <Button
                          type='button'
                          size='icon'
                          variant='ghost'
                          disabled={index === rules.length - 1}
                          onClick={() => moveRule(index, 1)}
                        >
                          <ArrowDown className='size-4' />
                        </Button>
                      </div>
                    </TableCell>
                    <TableCell>{rule.name}</TableCell>
                    <TableCell>
                      {rule.start_time} - {rule.end_time}
                    </TableCell>
                    <TableCell>{t(formatWeekdays(rule.weekdays))}</TableCell>
                    <TableCell>{formatList(rule.groups)}</TableCell>
                    <TableCell>{formatList(rule.models)}</TableCell>
                    <TableCell>{rule.multiplier}</TableCell>
                    <TableCell>
                      <Switch
                        checked={rule.enabled}
                        onCheckedChange={(checked) =>
                          updateRule({ ...rule, enabled: checked })
                        }
                      />
                    </TableCell>
                    <TableCell>
                      <div className='flex justify-end gap-1'>
                        <Button
                          type='button'
                          size='icon'
                          variant='ghost'
                          onClick={() => startEdit(rule)}
                        >
                          <Pencil className='size-4' />
                        </Button>
                        <Button
                          type='button'
                          size='icon'
                          variant='ghost'
                          onClick={() => deleteRule(rule.id)}
                        >
                          <Trash2 className='size-4' />
                        </Button>
                      </div>
                    </TableCell>
                  </TableRow>
                ))}
                {rules.length === 0 && (
                  <TableRow>
                    <TableCell colSpan={9} className='text-muted-foreground text-center'>
                      {t('No rules configured')}
                    </TableCell>
                  </TableRow>
                )}
              </TableBody>
            </Table>
          </CardContent>
        </Card>
      </div>
    </SettingsSection>
  )
}
