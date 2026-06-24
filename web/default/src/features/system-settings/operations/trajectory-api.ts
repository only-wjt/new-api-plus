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
import { api } from '@/lib/api'

// 对应后端 service/trajectory/collector.go 的 TrajectoryStats。
export interface TrajectoryStats {
  enabled: boolean
  dir: string
  started_at: string
  uptime_sec: number
  evaluated: number
  matched: number
  submitted: number
  saved: number
  save_failed: number
  stream_saved: number
  non_stream_saved: number
  end_turn_saved: number
  tool_use_end_saved: number
  rejected_no_signature: number
  rejected_bad_stop_reason: number
  rejected_request_bad_thinking: number
  rejected_total: number
  reject_rate: number
  total_input_tokens: number
  total_output_tokens: number
  model_opus_4_6_saved: number
  model_opus_4_7_saved: number
  model_opus_4_8_saved: number
  match_rate: number
  save_rate: number
  end_turn_rate: number
  disk_session_count: number
  disk_call_count: number
  pack_enabled: boolean
  sellable_dir: string
  sellable_count: number
  unqualified_count: number
  pending_count: number
  last_pack_at: string
}

// 对应后端 service/trajectory/exporter.go 的 TrajectoryExportResult。
export interface TrajectoryExportResult {
  batch: string
  zip_path?: string
  output_dir: string
  session_total: number
  exported: number
  exported_sub_sessions: number
  rejected: number
  call_count: number
  reject_reasons: Record<string, number>
}

export async function getTrajectoryStats() {
  const res = await api.get<{ success: boolean; data: TrajectoryStats }>(
    '/api/trajectory/stats'
  )
  return res.data
}

export async function exportTrajectory() {
  const res = await api.post<{
    success: boolean
    message?: string
    data?: TrajectoryExportResult
  }>('/api/trajectory/export')
  return res.data
}
