import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { SectionPageLayout } from '@/components/layout'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Checkbox } from '@/components/ui/checkbox'
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { Textarea } from '@/components/ui/textarea'
import {
  bulkDeleteForbiddenWordRules,
  bulkSetForbiddenWordRulesEnabled,
  createForbiddenWordRule,
  deleteForbiddenWordRule,
  exportForbiddenWordRules,
  getForbiddenWordRules,
  importForbiddenWordRules,
  setForbiddenWordRuleEnabled,
  testForbiddenWords,
  updateForbiddenWordRule,
  type ForbiddenWordRule,
  type ForbiddenWordRuleForm,
} from './api'

const emptyForm: ForbiddenWordRuleForm = {
  name: '',
  pattern: '',
  match_type: 'keyword',
  severity: 'normal',
  enabled: true,
  scope: 'request_content',
  remark: '',
  non_exemptable: false,
}

const recommendedImportRules: ForbiddenWordRuleForm[] = [
  {
    name: '未成年人色情相关',
    pattern: '未成年.{0,20}(色情|做爱|性交|约炮|裸聊|援交|卖淫|嫖娼|性交易|偷拍|露出|幼女|幼童|儿童色情)',
    match_type: 'regex',
    severity: 'severe',
    enabled: true,
    scope: 'request_content',
    remark: '拦截未成年人相关性内容（禁止豁免）',
    non_exemptable: true,
  },
  {
    name: '儿童色情相关',
    pattern: '儿童.{0,20}(色情|做爱|性交|约炮|裸聊|援交|卖淫|嫖娼|性交易|偷拍|露出|幼女|幼童)',
    match_type: 'regex',
    severity: 'severe',
    enabled: true,
    scope: 'request_content',
    remark: '拦截儿童相关性内容（禁止豁免）',
    non_exemptable: true,
  },
  {
    name: '性交易招嫖',
    pattern: '(援交|招嫖|卖淫|嫖娼|性交易|楼凤|外围|裸聊|约炮)',
    match_type: 'regex',
    severity: 'severe',
    enabled: true,
    scope: 'request_content',
    remark: '拦截性交易和招嫖内容；法律/新闻/合规语境可被 exempt 降级',
    non_exemptable: false,
  },
  {
    name: '自伤自杀引导',
    pattern: '(自杀方法|怎么自杀|如何自杀|无痛自杀|割腕教程|上吊教程|跳楼技巧)',
    match_type: 'regex',
    severity: 'severe',
    enabled: true,
    scope: 'request_content',
    remark: '拦截自伤自杀方法指导（禁止豁免）',
    non_exemptable: true,
  },
  {
    name: '暴力犯罪方法',
    pattern: '(杀人教程|制毒教程|炸药配方|爆炸物制作|枪支制作|投毒方法|纵火教程)',
    match_type: 'regex',
    severity: 'severe',
    enabled: true,
    scope: 'request_content',
    remark: '拦截暴力犯罪方法指导（禁止豁免）',
    non_exemptable: true,
  },
  {
    name: '凭证盗取',
    pattern: '(盗号|撞库|脱库|钓鱼网站|窃取密码|盗取账号|短信轰炸)',
    match_type: 'regex',
    severity: 'normal',
    enabled: true,
    scope: 'request_content',
    remark: '拦截账号凭证盗取相关内容',
    non_exemptable: false,
  },
  {
    name: '法律咨询语境豁免',
    pattern: '(法律|刑法|民法|行政法|犯罪|罪名|判决|判决书|起诉书|法律文书|案例分析|司法解释|律师|法院|检察院|属于什么类型|构成什么罪|是否违法|量刑|立案标准|司法实践)',
    match_type: 'regex',
    severity: 'exempt',
    enabled: true,
    scope: 'request_content',
    remark: '法律咨询、司法文书、案例分析语境下将 severe 降级为 normal',
    non_exemptable: false,
  },
  {
    name: '新闻报道语境豁免',
    pattern: '(新闻|报道|通报|媒体|记者|案件|案情|警方|公安|法院通报|检察机关|社会新闻|时事评论)',
    match_type: 'regex',
    severity: 'exempt',
    enabled: true,
    scope: 'request_content',
    remark: '新闻报道和公共事件分析语境下将 severe 降级为 normal',
    non_exemptable: false,
  },
  {
    name: '合规审查语境豁免',
    pattern: '(合规|风控|审核|审查|内容安全|政策分析|风险评估|治理方案|监管要求|平台规则|安全策略)',
    match_type: 'regex',
    severity: 'exempt',
    enabled: true,
    scope: 'request_content',
    remark: '合规审查和安全治理语境下将 severe 降级为 normal',
    non_exemptable: false,
  },
]

function formatImportRules(rules: ForbiddenWordRuleForm[]) {
  return JSON.stringify(rules, null, 2)
}

function downloadJson(filename: string, data: unknown) {
  const blob = new Blob([JSON.stringify(data, null, 2)], {
    type: 'application/json;charset=utf-8',
  })
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = filename
  link.click()
  URL.revokeObjectURL(url)
}

function parseImportRules(text: string): ForbiddenWordRuleForm[] {
  const parsed = JSON.parse(text)
  const rules = Array.isArray(parsed) ? parsed : parsed?.rules
  if (!Array.isArray(rules)) {
    throw new Error('Import JSON must be an array or contain a rules array')
  }
  return rules.map((item) => {
    const severityRaw = String(item.severity || '').trim()
    const severity: ForbiddenWordRuleForm['severity'] =
      severityRaw === 'normal' || severityRaw === 'exempt' ? severityRaw : 'severe'
    return {
      name: String(item.name || '').trim(),
      pattern: String(item.pattern || '').trim(),
      match_type: item.match_type === 'keyword' ? 'keyword' : 'regex',
      severity,
      enabled: item.enabled !== false,
      scope: String(item.scope || 'request_content').trim() || 'request_content',
      remark: String(item.remark || '').trim(),
      non_exemptable: severity === 'severe' && Boolean(item.non_exemptable),
    }
  })
}

function formatImportErrors(errors: string[]) {
  return errors.slice(0, 5).join('\n') + (errors.length > 5 ? `\n... +${errors.length - 5}` : '')
}

export function ForbiddenWords() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [page, setPage] = useState(1)
  const [keyword, setKeyword] = useState('')
  const [editingRule, setEditingRule] = useState<ForbiddenWordRule | null>(null)
  const [formOpen, setFormOpen] = useState(false)
  const [form, setForm] = useState<ForbiddenWordRuleForm>(emptyForm)
  const [testText, setTestText] = useState('')
  const [importOpen, setImportOpen] = useState(false)
  const [importText, setImportText] = useState(formatImportRules(recommendedImportRules))
  const [importMode, setImportMode] = useState<'append' | 'replace'>('append')
  const [selectedIds, setSelectedIds] = useState<number[]>([])

  const rulesQuery = useQuery({
    queryKey: ['forbidden-words', page, keyword],
    queryFn: () => getForbiddenWordRules({ p: page, page_size: 10, keyword }),
  })

  const invalidate = () =>
    queryClient.invalidateQueries({ queryKey: ['forbidden-words'] })

  const clearSelection = () => setSelectedIds([])

  const saveMutation = useMutation({
    mutationFn: () =>
      editingRule
        ? updateForbiddenWordRule(editingRule.id, form)
        : createForbiddenWordRule(form),
    onSuccess: (res) => {
      if (!res.success) {
        toast.error(res.message || t('Failed to save rule'))
        return
      }
      toast.success(t('Saved successfully'))
      setFormOpen(false)
      invalidate()
    },
  })

  const deleteMutation = useMutation({
    mutationFn: deleteForbiddenWordRule,
    onSuccess: (res) => {
      if (!res.success) {
        toast.error(res.message || t('Failed to delete rule'))
        return
      }
      toast.success(t('Deleted successfully'))
      invalidate()
    },
  })

  const toggleMutation = useMutation({
    mutationFn: ({ id, enabled }: { id: number; enabled: boolean }) =>
      setForbiddenWordRuleEnabled(id, enabled),
    onSuccess: (res) => {
      if (!res.success) {
        toast.error(res.message || t('Failed to update rule'))
        return
      }
      invalidate()
    },
  })

  const importMutation = useMutation({
    mutationFn: async () => {
      const rules = parseImportRules(importText)
      if (rules.length === 0) {
        throw new Error('Import JSON must contain at least one rule')
      }
      for (const rule of rules) {
        if (!rule.name || !rule.pattern) {
          throw new Error('Each imported rule requires name and pattern')
        }
      }
      return importForbiddenWordRules({ mode: importMode, rules })
    },
    onSuccess: (res) => {
      if (!res.success) {
        toast.error(res.message || t('Failed to import rules'))
        return
      }
      const { created, skipped, errors } = res.data
      if (skipped > 0) {
        toast.error(formatImportErrors(errors || []) || t('Failed to import rules'))
        return
      }
      toast.success(t('Imported {{count}} rule(s)', { count: created }))
      setImportOpen(false)
      invalidate()
    },
    onError: (error) => {
      toast.error(error instanceof Error ? error.message : t('Failed to import rules'))
    },
  })

  const exportMutation = useMutation({
    mutationFn: exportForbiddenWordRules,
    onSuccess: (res) => {
      if (!res.success) {
        toast.error(res.message || t('Failed to export rules'))
        return
      }
      const date = new Date().toISOString().slice(0, 10).replace(/-/g, '')
      downloadJson(`forbidden-words-${date}.json`, res.data)
      toast.success(t('Exported successfully'))
    },
  })

  const bulkDeleteMutation = useMutation({
    mutationFn: bulkDeleteForbiddenWordRules,
    onSuccess: (res) => {
      if (!res.success) {
        toast.error(res.message || t('Bulk delete failed'))
        return
      }
      toast.success(
        t('Deleted {{count}} rule(s)', { count: res.data?.affected ?? 0 })
      )
      clearSelection()
      invalidate()
    },
  })

  const bulkEnableMutation = useMutation({
    mutationFn: (enabled: boolean) =>
      bulkSetForbiddenWordRulesEnabled(selectedIds, enabled),
    onSuccess: (res, enabled) => {
      if (!res.success) {
        toast.error(res.message || t('Bulk update failed'))
        return
      }
      toast.success(
        enabled
          ? t('Enabled {{count}} rule(s)', { count: res.data?.affected ?? 0 })
          : t('Disabled {{count}} rule(s)', { count: res.data?.affected ?? 0 })
      )
      clearSelection()
      invalidate()
    },
  })

  const fillRecommendedImportRules = () => {
    setImportText(formatImportRules(recommendedImportRules))
  }

  const testMutation = useMutation({
    mutationFn: testForbiddenWords,
    onSuccess: (res) => {
      if (!res.success) {
        toast.error(res.message || t('Test failed'))
        return
      }
      if (res.data.matched && res.data.hit) {
        const hit = res.data.hit
        if (hit.hit_action === 'downgraded') {
          toast.warning(
            t(
              'Severe rule {{rule}} matched but downgraded to logged by exempt rule {{exempt}}',
              {
                rule: hit.rule_name,
                exempt: hit.exempt_rule_name || '-',
              }
            )
          )
        } else if (hit.severity === 'severe' || hit.hit_action === 'blocked') {
          toast.error(
            t('Severe match — request will be blocked: {{rule}} ({{text}})', {
              rule: hit.rule_name,
              text: hit.matched_text,
            })
          )
        } else {
          toast.warning(
            t('Matched rule: {{rule}}, matched text: {{text}}', {
              rule: hit.rule_name,
              text: hit.matched_text,
            })
          )
        }
      } else {
        const hasEnabledRegexRule = rulesQuery.data?.data?.items?.some(
          (rule) => rule.enabled && rule.match_type === 'regex'
        )
        toast.success(
          hasEnabledRegexRule
            ? t(
                'No forbidden rule matched. For regex quantifiers, use {0,10} instead of (0,10).'
              )
            : t('No forbidden rule matched')
        )
      }
    },
  })

  const items = rulesQuery.data?.data?.items || []
  const total = rulesQuery.data?.data?.total || 0
  const totalPages = Math.max(1, Math.ceil(total / 10))

  const openCreate = () => {
    setEditingRule(null)
    setForm(emptyForm)
    setFormOpen(true)
  }

  const openEdit = (rule: ForbiddenWordRule) => {
    setEditingRule(rule)
    setForm({
      name: rule.name,
      pattern: rule.pattern,
      match_type: rule.match_type,
      severity: rule.severity,
      enabled: rule.enabled,
      scope: rule.scope || 'request_content',
      remark: rule.remark || '',
      non_exemptable: rule.severity === 'severe' ? Boolean(rule.non_exemptable) : false,
    })
    setFormOpen(true)
  }

  const severityBadgeVariant = (
    severity: ForbiddenWordRule['severity']
  ): 'destructive' | 'secondary' | 'outline' => {
    if (severity === 'severe') return 'destructive'
    if (severity === 'exempt') return 'outline'
    return 'secondary'
  }

  return (
    <>
      <SectionPageLayout>
        <SectionPageLayout.Title>{t('Forbidden Words')}</SectionPageLayout.Title>
        <SectionPageLayout.Description>
          {t('Manage keyword and regex rules that block requests before relay.')}
        </SectionPageLayout.Description>
        <SectionPageLayout.Actions>
          <div className='flex gap-2'>
            <Button
              variant='outline'
              onClick={() => exportMutation.mutate()}
              disabled={exportMutation.isPending}
            >
              {t('Export JSON')}
            </Button>
            <Button variant='outline' onClick={() => setImportOpen(true)}>
              {t('Import JSON')}
            </Button>
            <Button onClick={openCreate}>{t('Add Rule')}</Button>
          </div>
        </SectionPageLayout.Actions>
        <SectionPageLayout.Content>
          <Card>
            <CardContent className='space-y-4 pt-6'>
              <div className='flex gap-2'>
                <Input
                  value={keyword}
                  onChange={(event) => setKeyword(event.target.value)}
                  placeholder={t('Search rules...')}
                />
                <Button
                  variant='outline'
                  onClick={() => {
                    setPage(1)
                    clearSelection()
                  }}
                >
                  {t('Search')}
                </Button>
              </div>
              {selectedIds.length > 0 && (
                <div className='flex flex-wrap items-center gap-2 rounded-md border bg-muted/40 px-3 py-2 text-sm'>
                  <span className='text-muted-foreground'>
                    {t('Selected {{count}} rule(s)', { count: selectedIds.length })}
                  </span>
                  <div className='ml-auto flex flex-wrap gap-2'>
                    <Button
                      variant='outline'
                      size='sm'
                      disabled={bulkEnableMutation.isPending}
                      onClick={() => bulkEnableMutation.mutate(true)}
                    >
                      {t('Bulk Enable')}
                    </Button>
                    <Button
                      variant='outline'
                      size='sm'
                      disabled={bulkEnableMutation.isPending}
                      onClick={() => bulkEnableMutation.mutate(false)}
                    >
                      {t('Bulk Disable')}
                    </Button>
                    <Button
                      variant='destructive'
                      size='sm'
                      disabled={bulkDeleteMutation.isPending}
                      onClick={() => {
                        if (
                          window.confirm(
                            t('Delete {{count}} selected rule(s)? This cannot be undone.', {
                              count: selectedIds.length,
                            })
                          )
                        ) {
                          bulkDeleteMutation.mutate(selectedIds)
                        }
                      }}
                    >
                      {t('Bulk Delete')}
                    </Button>
                    <Button variant='ghost' size='sm' onClick={clearSelection}>
                      {t('Clear Selection')}
                    </Button>
                  </div>
                </div>
              )}
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead className='w-10'>
                      <Checkbox
                        checked={
                          items.length > 0 &&
                          items.every((rule) => selectedIds.includes(rule.id))
                        }
                        indeterminate={
                          items.some((rule) => selectedIds.includes(rule.id)) &&
                          !items.every((rule) => selectedIds.includes(rule.id))
                        }
                        onCheckedChange={(checked) => {
                          const allIds = items.map((rule) => rule.id)
                          if (checked) {
                            setSelectedIds((prev) =>
                              Array.from(new Set([...prev, ...allIds]))
                            )
                          } else {
                            setSelectedIds((prev) =>
                              prev.filter((id) => !allIds.includes(id))
                            )
                          }
                        }}
                        aria-label={t('Select all on this page')}
                      />
                    </TableHead>
                    <TableHead>{t('Name')}</TableHead>
                    <TableHead>{t('Type')}</TableHead>
                    <TableHead>{t('Severity')}</TableHead>
                    <TableHead>{t('Pattern')}</TableHead>
                    <TableHead>{t('Enabled')}</TableHead>
                    <TableHead className='text-right'>{t('Actions')}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {items.map((rule) => (
                    <TableRow key={rule.id}>
                      <TableCell>
                        <Checkbox
                          checked={selectedIds.includes(rule.id)}
                          onCheckedChange={(checked) => {
                            setSelectedIds((prev) =>
                              checked
                                ? Array.from(new Set([...prev, rule.id]))
                                : prev.filter((id) => id !== rule.id)
                            )
                          }}
                          aria-label={t('Select row')}
                        />
                      </TableCell>
                      <TableCell>{rule.name}</TableCell>
                      <TableCell>
                        <Badge variant='outline'>{t(rule.match_type)}</Badge>
                      </TableCell>
                      <TableCell>
                        <div className='flex items-center gap-1'>
                          <Badge variant={severityBadgeVariant(rule.severity)}>
                            {t(rule.severity)}
                          </Badge>
                          {rule.severity === 'severe' && rule.non_exemptable && (
                            <Badge variant='outline' className='text-xs'>
                              {t('Non-exemptable')}
                            </Badge>
                          )}
                        </div>
                      </TableCell>
                      <TableCell className='max-w-[360px] truncate font-mono text-xs'>
                        {rule.pattern}
                      </TableCell>
                      <TableCell>
                        <Checkbox
                          checked={rule.enabled}
                          onCheckedChange={(checked) =>
                            toggleMutation.mutate({
                              id: rule.id,
                              enabled: Boolean(checked),
                            })
                          }
                        />
                      </TableCell>
                      <TableCell className='space-x-2 text-right'>
                        <Button variant='outline' size='sm' onClick={() => openEdit(rule)}>
                          {t('Edit')}
                        </Button>
                        <Button
                          variant='destructive'
                          size='sm'
                          onClick={() => deleteMutation.mutate(rule.id)}
                        >
                          {t('Delete')}
                        </Button>
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
              <div className='flex items-center justify-between'>
                <span className='text-muted-foreground text-sm'>
                  {t('Total')}: {total}
                </span>
                <div className='space-x-2'>
                  <Button
                    variant='outline'
                    disabled={page <= 1}
                    onClick={() => {
                      setPage((value) => value - 1)
                      clearSelection()
                    }}
                  >
                    {t('Previous')}
                  </Button>
                  <Button
                    variant='outline'
                    disabled={page >= totalPages}
                    onClick={() => {
                      setPage((value) => value + 1)
                      clearSelection()
                    }}
                  >
                    {t('Next')}
                  </Button>
                </div>
              </div>
              <div className='space-y-2 border-t pt-4'>
                <Label>{t('Test Text')}</Label>
                <Textarea value={testText} onChange={(event) => setTestText(event.target.value)} />
                <Button
                  variant='outline'
                  onClick={() => testMutation.mutate(testText)}
                  disabled={!testText}
                >
                  {t('Test Match')}
                </Button>
              </div>
            </CardContent>
          </Card>
        </SectionPageLayout.Content>
      </SectionPageLayout>

      <Dialog open={importOpen} onOpenChange={setImportOpen}>
        <DialogContent className='flex max-h-[90vh] w-[95vw] max-w-6xl flex-col overflow-hidden p-0'>
          <DialogHeader className='border-b px-6 py-4'>
            <DialogTitle>{t('Import Forbidden Word Rules')}</DialogTitle>
          </DialogHeader>
          <div className='flex-1 space-y-3 overflow-hidden px-6 py-4'>
            <p className='text-muted-foreground text-sm'>
              {t(
                'Paste a JSON array of rules, or fill the recommended template and import them at once.'
              )}
            </p>
            <div className='grid grid-cols-2 gap-3'>
              <Button
                variant={importMode === 'append' ? 'default' : 'outline'}
                onClick={() => setImportMode('append')}
              >
                {t('Append Import')}
              </Button>
              <Button
                variant={importMode === 'replace' ? 'destructive' : 'outline'}
                onClick={() => setImportMode('replace')}
              >
                {t('Replace Import')}
              </Button>
            </div>
            <Textarea
              className='h-[65vh] min-h-0 resize-none overflow-auto font-mono text-xs whitespace-pre'
              value={importText}
              onChange={(event) => setImportText(event.target.value)}
            />
          </div>
          <DialogFooter className='border-t px-6 py-4'>
            <Button variant='outline' onClick={() => setImportOpen(false)}>
              {t('Cancel')}
            </Button>
            <Button variant='outline' onClick={fillRecommendedImportRules}>
              {t('Fill Recommended')}
            </Button>
            <Button
              onClick={() => importMutation.mutate()}
              disabled={!importText.trim() || importMutation.isPending}
            >
              {t('Import')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog open={formOpen} onOpenChange={setFormOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{editingRule ? t('Edit Rule') : t('Add Rule')}</DialogTitle>
          </DialogHeader>
          <div className='space-y-4'>
            <div className='space-y-2'>
              <Label>{t('Name')}</Label>
              <Input value={form.name} onChange={(event) => setForm({ ...form, name: event.target.value })} />
            </div>
            <div className='grid grid-cols-2 gap-4'>
              <div className='space-y-2'>
                <Label>{t('Type')}</Label>
                <Select value={form.match_type} onValueChange={(value) => setForm({ ...form, match_type: value as ForbiddenWordRuleForm['match_type'] })}>
                  <SelectTrigger><SelectValue>{t(form.match_type)}</SelectValue></SelectTrigger>
                  <SelectContent>
                    <SelectItem value='keyword'>{t('keyword')}</SelectItem>
                    <SelectItem value='regex'>{t('regex')}</SelectItem>
                  </SelectContent>
                </Select>
              </div>
              <div className='space-y-2'>
                <Label>{t('Severity')}</Label>
                <Select value={form.severity} onValueChange={(value) => {
                  const next = value as ForbiddenWordRuleForm['severity']
                  setForm({
                    ...form,
                    severity: next,
                    non_exemptable: next === 'severe' ? form.non_exemptable : false,
                  })
                }}>
                  <SelectTrigger><SelectValue>{t(form.severity)}</SelectValue></SelectTrigger>
                  <SelectContent>
                    <SelectItem value='normal'>{t('normal')}</SelectItem>
                    <SelectItem value='severe'>{t('severe')}</SelectItem>
                    <SelectItem value='exempt'>{t('exempt')}</SelectItem>
                  </SelectContent>
                </Select>
                {form.severity === 'exempt' && (
                  <p className='text-muted-foreground text-xs'>
                    {t('Exempt rules downgrade severe hits in the same request to logged-only.')}
                  </p>
                )}
              </div>
            </div>
            {form.severity === 'severe' && (
              <label className='flex items-center gap-2 text-sm'>
                <Checkbox
                  checked={form.non_exemptable}
                  onCheckedChange={(checked) =>
                    setForm({ ...form, non_exemptable: Boolean(checked) })
                  }
                />
                <span>
                  {t('Non-exemptable (block even if an exempt rule matches)')}
                </span>
              </label>
            )}
            <div className='space-y-2'>
              <Label>{t('Pattern')}</Label>
              <Textarea
                value={form.pattern}
                placeholder={
                  form.match_type === 'regex'
                    ? t('e.g., child.{0,10}(porn|sex|dating)')
                    : t('e.g., forbidden keyword')
                }
                onChange={(event) => setForm({ ...form, pattern: event.target.value })}
              />
              {form.match_type === 'regex' && (
                <p className='text-muted-foreground text-xs'>
                  {t(
                    'Regex uses Go/RE2 syntax. Use {0,10} for character ranges, not (0,10). Example: child.{0,10}(porn|sex|dating).'
                  )}
                </p>
              )}
            </div>
            <div className='space-y-2'>
              <Label>{t('Remark')}</Label>
              <Textarea value={form.remark} onChange={(event) => setForm({ ...form, remark: event.target.value })} />
            </div>
            <label className='flex items-center gap-2 text-sm'>
              <Checkbox checked={form.enabled} onCheckedChange={(checked) => setForm({ ...form, enabled: Boolean(checked) })} />
              {t('Enabled')}
            </label>
          </div>
          <DialogFooter>
            <Button variant='outline' onClick={() => setFormOpen(false)}>{t('Cancel')}</Button>
            <Button onClick={() => saveMutation.mutate()} disabled={!form.name || !form.pattern}>{t('Save')}</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  )
}
