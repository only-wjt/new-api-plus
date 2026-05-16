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
/* eslint-disable react-refresh/only-export-components */
import React, {
  createContext,
  useCallback,
  useContext,
  useMemo,
  useState,
} from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useMediaQuery } from '@/hooks'
import {
  type ChannelCooldownEntry,
  type ChannelHealthScore,
  type ChannelHealthScoreMap,
  clearChannelCooldown,
  getChannelCooldowns,
  getChannelHealthStats,
} from '../api'
import { useChannelUpstreamUpdates } from '../hooks/use-channel-upstream-updates'
import { channelsQueryKeys } from '../lib'
import type { Channel } from '../types'

// ============================================================================
// Types
// ============================================================================

type DialogType =
  | 'create-channel'
  | 'update-channel'
  | 'test-channel'
  | 'balance-query'
  | 'fetch-models'
  | 'ollama-models'
  | 'multi-key-manage'
  | 'tag-batch-edit'
  | 'edit-tag'
  | 'copy-channel'
  | null

type UpstreamUpdateState = ReturnType<typeof useChannelUpstreamUpdates>

type ChannelsContextType = {
  open: DialogType
  setOpen: (open: DialogType) => void
  currentRow: Channel | null
  setCurrentRow: (row: Channel | null) => void
  currentTag: string | null
  setCurrentTag: (tag: string | null) => void
  enableTagMode: boolean
  setEnableTagMode: (enabled: boolean) => void
  idSort: boolean
  setIdSort: (enabled: boolean) => void
  upstream: UpstreamUpdateState
  /** All currently-cooling-down entries (raw response). */
  cooldowns: ChannelCooldownEntry[]
  /** Lookup helper: returns the cooldown entries for a given channel id, or undefined. */
  getChannelCooldowns: (channelId: number) => ChannelCooldownEntry[] | undefined
  /** Lookup helper: returns the health score for a given channel id, or undefined. */
  getChannelHealthScore: (channelId: number) => ChannelHealthScore | undefined
  /** True when the viewport is at or below the small-screen breakpoint. */
  isMobile: boolean
  clearCooldown: (cooldownKey: string) => Promise<void>
  refreshCooldownsAndHealth: () => Promise<void>
}

// ============================================================================
// Context
// ============================================================================

const ChannelsContext = createContext<ChannelsContextType | undefined>(
  undefined
)

// ============================================================================
// Provider
// ============================================================================

const COOLDOWN_QUERY_KEY = ['channels', 'cooldown'] as const
const HEALTH_QUERY_KEY = ['channels', 'health'] as const
const COOLDOWN_REFRESH_INTERVAL_MS = 30_000

// Stable empty fallbacks so that downstream hooks (useMemo / useCallback) keep
// referential stability when the query has not yielded data yet.
const EMPTY_COOLDOWNS: readonly ChannelCooldownEntry[] = Object.freeze([])
const EMPTY_HEALTH_SCORES: ChannelHealthScoreMap = Object.freeze(
  {}
) as ChannelHealthScoreMap

export function ChannelsProvider({ children }: { children: React.ReactNode }) {
  const [open, setOpen] = useState<DialogType>(null)
  const [currentRow, setCurrentRow] = useState<Channel | null>(null)
  const [currentTag, setCurrentTag] = useState<string | null>(null)
  const [enableTagMode, setEnableTagMode] = useState(() => {
    return localStorage.getItem('enable-tag-mode') === 'true'
  })
  const [idSort, setIdSort] = useState(() => {
    return localStorage.getItem('channels-id-sort') === 'true'
  })

  const queryClient = useQueryClient()
  const refreshChannels = useCallback(async () => {
    await queryClient.invalidateQueries({ queryKey: channelsQueryKeys.all })
  }, [queryClient])
  const upstream = useChannelUpstreamUpdates(refreshChannels)

  const cooldownQuery = useQuery({
    queryKey: COOLDOWN_QUERY_KEY,
    queryFn: async () => {
      const res = await getChannelCooldowns()
      return res.data ?? []
    },
    refetchInterval: COOLDOWN_REFRESH_INTERVAL_MS,
    refetchOnWindowFocus: false,
    placeholderData: (previousData) => previousData,
  })

  const healthQuery = useQuery({
    queryKey: HEALTH_QUERY_KEY,
    queryFn: async () => {
      const res = await getChannelHealthStats()
      return res.data ?? {}
    },
    refetchInterval: COOLDOWN_REFRESH_INTERVAL_MS,
    refetchOnWindowFocus: false,
    placeholderData: (previousData) => previousData,
  })

  const refreshCooldownsAndHealth = useCallback(async () => {
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: COOLDOWN_QUERY_KEY }),
      queryClient.invalidateQueries({ queryKey: HEALTH_QUERY_KEY }),
    ])
  }, [queryClient])

  const clearCooldown = useCallback(
    async (cooldownKey: string) => {
      await clearChannelCooldown(cooldownKey)
      await refreshCooldownsAndHealth()
    },
    [refreshCooldownsAndHealth]
  )

  const cooldowns = (cooldownQuery.data ??
    EMPTY_COOLDOWNS) as ChannelCooldownEntry[]
  const healthScores: ChannelHealthScoreMap =
    healthQuery.data ?? EMPTY_HEALTH_SCORES
  const isMobile = useMediaQuery('(max-width: 640px)')

  // Index cooldowns by channel_id once per response so cell renders are O(1).
  // A single channel can have multiple entries when multi-key is in use
  // (cooldown_key like "ch:123:2"), so we group entries into arrays.
  const cooldownsByChannelId = useMemo(() => {
    const map = new Map<number, ChannelCooldownEntry[]>()
    for (const entry of cooldowns) {
      const list = map.get(entry.channel_id)
      if (list) {
        list.push(entry)
      } else {
        map.set(entry.channel_id, [entry])
      }
    }
    return map
  }, [cooldowns])

  const getChannelCooldownsById = useCallback(
    (channelId: number) => cooldownsByChannelId.get(channelId),
    [cooldownsByChannelId]
  )

  const getChannelHealthScore = useCallback(
    (channelId: number) =>
      healthScores[String(channelId)] ?? healthScores[channelId as unknown as string],
    [healthScores]
  )

  return (
    <ChannelsContext.Provider
      value={{
        open,
        setOpen,
        currentRow,
        setCurrentRow,
        currentTag,
        setCurrentTag,
        enableTagMode,
        setEnableTagMode,
        idSort,
        setIdSort,
        upstream,
        cooldowns,
        getChannelCooldowns: getChannelCooldownsById,
        getChannelHealthScore,
        isMobile,
        clearCooldown,
        refreshCooldownsAndHealth,
      }}
    >
      {children}
    </ChannelsContext.Provider>
  )
}

// ============================================================================
// Hook
// ============================================================================

export function useChannels() {
  const context = useContext(ChannelsContext)
  if (!context) {
    throw new Error('useChannels must be used within ChannelsProvider')
  }
  return context
}
