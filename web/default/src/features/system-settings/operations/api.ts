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

export type ConcurrencySettingsData = {
  enabled: boolean
  free_default: number
  paid_default: number
}

export type TimeDynamicRatioRule = {
  id: string
  name: string
  enabled: boolean
  priority: number
  start_time: string
  end_time: string
  weekdays: number[]
  groups: string[]
  models: string[]
  multiplier: number
}

export type TimeDynamicRatioSettingsData = {
  enabled: boolean
  rules: TimeDynamicRatioRule[]
}

export type RegionBlockSettingsData = {
  enabled: boolean
  countries: string
  whitelist: string
  scope: 'page' | 'all'
  allow_admin_pass: boolean
}

export async function getConcurrencySettings() {
  const res = await api.get<{ success: boolean; message: string; data: ConcurrencySettingsData }>('/api/concurrency/setting')
  return res.data
}

export async function updateConcurrencySettings(data: ConcurrencySettingsData) {
  const res = await api.put<{ success: boolean; message: string }>('/api/concurrency/setting', data)
  return res.data
}

export async function getTimeDynamicRatioSettings() {
  const res = await api.get<{ success: boolean; message: string; data: TimeDynamicRatioSettingsData }>('/api/time-dynamic-ratio/')
  return res.data
}

export async function updateTimeDynamicRatioSettings(data: TimeDynamicRatioSettingsData) {
  const res = await api.put<{ success: boolean; message: string }>('/api/time-dynamic-ratio/', data)
  return res.data
}

export async function getRegionBlockSettings() {
  const res = await api.get<{ success: boolean; message: string; data: RegionBlockSettingsData }>('/api/region-block/')
  return res.data
}

export async function updateRegionBlockSettings(data: RegionBlockSettingsData) {
  const res = await api.put<{ success: boolean; message: string }>('/api/region-block/', data)
  return res.data
}
