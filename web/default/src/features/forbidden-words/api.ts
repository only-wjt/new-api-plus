import { api } from '@/lib/api'

export type ForbiddenWordMatchType = 'keyword' | 'regex'
export type ForbiddenWordSeverity = 'normal' | 'severe' | 'exempt'
export type ForbiddenWordHitAction = 'blocked' | 'logged' | 'downgraded'

export interface ApiResponse<T = unknown> {
  success: boolean
  message: string
  data: T
}

export interface PageResponse<T> {
  items: T[]
  total: number
  page: number
  page_size: number
}

export interface ForbiddenWordRule {
  id: number
  name: string
  pattern: string
  match_type: ForbiddenWordMatchType
  severity: ForbiddenWordSeverity
  enabled: boolean
  scope: string
  remark: string
  non_exemptable: boolean
  created_at: number
  updated_at: number
}

export interface ForbiddenWordRuleExport {
  name: string
  pattern: string
  match_type: ForbiddenWordMatchType
  severity: ForbiddenWordSeverity
  enabled: boolean
  scope: string
  remark: string
  non_exemptable?: boolean
}

export interface ForbiddenWordRulesExportPayload {
  version: number
  exported_at: number
  rules: ForbiddenWordRuleExport[]
}

export interface ForbiddenWordRulesImportRequest {
  mode: 'append' | 'replace'
  rules: ForbiddenWordRuleExport[]
}

export interface ForbiddenWordRulesImportResult {
  created: number
  skipped: number
  errors: string[]
}

export interface ForbiddenWordRuleForm extends ForbiddenWordRuleExport {}

export interface ForbiddenWordRulesParams {
  p?: number
  page_size?: number
  keyword?: string
  severity?: string
  match_type?: string
  enabled?: string
}

export interface ForbiddenWordHit {
  rule_id: number
  rule_name: string
  match_type: ForbiddenWordMatchType
  severity: ForbiddenWordSeverity
  matched_text: string
  original_severity?: ForbiddenWordSeverity
  exempt_rule_id?: number
  exempt_rule_name?: string
  exempt_matched_text?: string
  hit_action?: ForbiddenWordHitAction
}

export async function getForbiddenWordRules(params: ForbiddenWordRulesParams) {
  const search = new URLSearchParams()
  search.set('p', String(params.p || 1))
  search.set('page_size', String(params.page_size || 10))
  if (params.keyword) search.set('keyword', params.keyword)
  if (params.severity) search.set('severity', params.severity)
  if (params.match_type) search.set('match_type', params.match_type)
  if (params.enabled) search.set('enabled', params.enabled)
  const res = await api.get<ApiResponse<PageResponse<ForbiddenWordRule>>>(
    `/api/forbidden_words/?${search.toString()}`
  )
  return res.data
}

export async function createForbiddenWordRule(data: ForbiddenWordRuleForm) {
  const res = await api.post<ApiResponse<ForbiddenWordRule>>(
    '/api/forbidden_words/',
    data
  )
  return res.data
}

export async function updateForbiddenWordRule(
  id: number,
  data: ForbiddenWordRuleForm
) {
  const res = await api.put<ApiResponse<ForbiddenWordRule>>(
    `/api/forbidden_words/${id}`,
    data
  )
  return res.data
}

export async function deleteForbiddenWordRule(id: number) {
  const res = await api.delete<ApiResponse>(`/api/forbidden_words/${id}`)
  return res.data
}

export async function setForbiddenWordRuleEnabled(
  id: number,
  enabled: boolean
) {
  const res = await api.put<ApiResponse>(
    `/api/forbidden_words/${id}/${enabled ? 'enable' : 'disable'}`
  )
  return res.data
}

export async function testForbiddenWords(text: string) {
  const res = await api.post<
    ApiResponse<{ matched: boolean; hit?: ForbiddenWordHit }>
  >('/api/forbidden_words/test', { text })
  return res.data
}

export async function exportForbiddenWordRules() {
  const res = await api.get<ApiResponse<ForbiddenWordRulesExportPayload>>(
    '/api/forbidden_words/export'
  )
  return res.data
}

export async function importForbiddenWordRules(
  data: ForbiddenWordRulesImportRequest
) {
  const res = await api.post<ApiResponse<ForbiddenWordRulesImportResult>>(
    '/api/forbidden_words/import',
    data
  )
  return res.data
}

export interface ForbiddenWordBulkResult {
  affected: number
}

export async function bulkDeleteForbiddenWordRules(ids: number[]) {
  const res = await api.post<ApiResponse<ForbiddenWordBulkResult>>(
    '/api/forbidden_words/bulk_delete',
    { ids }
  )
  return res.data
}

export async function bulkSetForbiddenWordRulesEnabled(
  ids: number[],
  enabled: boolean
) {
  const path = enabled
    ? '/api/forbidden_words/bulk_enable'
    : '/api/forbidden_words/bulk_disable'
  const res = await api.post<ApiResponse<ForbiddenWordBulkResult>>(path, { ids })
  return res.data
}
