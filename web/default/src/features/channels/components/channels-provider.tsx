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
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useMediaQuery } from "@/hooks";
import React, {
  createContext,
  useContext,
  useState,
  useCallback,
  useMemo,
} from "react";

import {
  type ChannelCooldownEntry,
  type ChannelHealthScore,
  type ChannelHealthScoreMap,
  clearChannelCooldown,
  getChannelCooldowns,
  getChannelHealthStats,
} from "../api";
import { useChannelUpstreamUpdates } from "../hooks/use-channel-upstream-updates";
import { channelsQueryKeys } from "../lib";
import type { Channel } from "../types";

// ============================================================================
// Types
// ============================================================================

type DialogType =
  | "create-channel"
  | "update-channel"
  | "test-channel"
  | "balance-query"
  | "fetch-models"
  | "ollama-models"
  | "multi-key-manage"
  | "tag-batch-edit"
  | "edit-tag"
  | "copy-channel"
  | null;

type UpstreamUpdateState = ReturnType<typeof useChannelUpstreamUpdates>;

type ChannelsContextType = {
  open: DialogType;
  setOpen: (open: DialogType) => void;
  currentRow: Channel | null;
  setCurrentRow: (row: Channel | null) => void;
  currentTag: string | null;
  setCurrentTag: (tag: string | null) => void;
  enableTagMode: boolean;
  setEnableTagMode: (enabled: boolean) => void;
  idSort: boolean;
  setIdSort: (enabled: boolean) => void;
  batchMode: boolean;
  setBatchMode: (enabled: boolean) => void;
  sensitiveVisible: boolean;
  setSensitiveVisible: (visible: boolean) => void;
  upstream: UpstreamUpdateState;
  cooldowns: ChannelCooldownEntry[];
  getChannelCooldowns: (
    channelId: number,
  ) => ChannelCooldownEntry[] | undefined;
  getChannelHealthScore: (channelId: number) => ChannelHealthScore | undefined;
  isMobile: boolean;
  clearCooldown: (cooldownKey: string) => Promise<void>;
  refreshCooldownsAndHealth: () => Promise<void>;
};

// ============================================================================
// Context
// ============================================================================

const ChannelsContext = createContext<ChannelsContextType | undefined>(
  undefined,
);

// ============================================================================
// Provider
// ============================================================================

const COOLDOWN_QUERY_KEY = ["channels", "cooldown"] as const;
const HEALTH_QUERY_KEY = ["channels", "health"] as const;

export function ChannelsProvider({ children }: { children: React.ReactNode }) {
  const [open, setOpen] = useState<DialogType>(null);
  const [currentRow, setCurrentRow] = useState<Channel | null>(null);
  const [currentTag, setCurrentTag] = useState<string | null>(null);
  const [enableTagMode, setEnableTagMode] = useState(() => {
    return localStorage.getItem("enable-tag-mode") === "true";
  });
  const [idSort, setIdSort] = useState(() => {
    return localStorage.getItem("channels-id-sort") === "true";
  });
  const [batchMode, setBatchMode] = useState(false);
  const [sensitiveVisible, setSensitiveVisible] = useState(true);

  const queryClient = useQueryClient();
  const refreshChannels = useCallback(async () => {
    await queryClient.invalidateQueries({ queryKey: channelsQueryKeys.all });
  }, [queryClient]);
  const upstream = useChannelUpstreamUpdates(refreshChannels);

  const cooldownQuery = useQuery({
    queryKey: COOLDOWN_QUERY_KEY,
    queryFn: async () => (await getChannelCooldowns()).data ?? [],
    refetchInterval: 30_000,
    refetchOnWindowFocus: false,
  });
  const healthQuery = useQuery({
    queryKey: HEALTH_QUERY_KEY,
    queryFn: async () => (await getChannelHealthStats()).data ?? {},
    refetchInterval: 30_000,
    refetchOnWindowFocus: false,
  });
  const refreshCooldownsAndHealth = useCallback(async () => {
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: COOLDOWN_QUERY_KEY }),
      queryClient.invalidateQueries({ queryKey: HEALTH_QUERY_KEY }),
    ]);
  }, [queryClient]);
  const clearCooldown = useCallback(
    async (key: string) => {
      await clearChannelCooldown(key);
      await refreshCooldownsAndHealth();
    },
    [refreshCooldownsAndHealth],
  );
  const cooldowns = cooldownQuery.data ?? [];
  const healthScores: ChannelHealthScoreMap = healthQuery.data ?? {};
  const isMobile = useMediaQuery("(max-width: 640px)");
  const cooldownsByChannelId = useMemo(() => {
    const map = new Map<number, ChannelCooldownEntry[]>();
    for (const entry of cooldowns) {
      const list = map.get(entry.channel_id);
      if (list) list.push(entry);
      else map.set(entry.channel_id, [entry]);
    }
    return map;
  }, [cooldowns]);
  const getChannelCooldownsById = useCallback(
    (id: number) => cooldownsByChannelId.get(id),
    [cooldownsByChannelId],
  );
  const getChannelHealthScore = useCallback(
    (id: number) => healthScores[String(id)],
    [healthScores],
  );

  // useState setters are stable, so the context value only needs to change when
  // an actual state value changes. Memoizing avoids handing every consumer
  // (including all channel cards/cells) a brand-new object on each render.
  const value = useMemo<ChannelsContextType>(
    () => ({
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
      batchMode,
      setBatchMode,
      sensitiveVisible,
      setSensitiveVisible,
      upstream,
      cooldowns,
      getChannelCooldowns: getChannelCooldownsById,
      getChannelHealthScore,
      isMobile,
      clearCooldown,
      refreshCooldownsAndHealth,
    }),
    [
      open,
      currentRow,
      currentTag,
      enableTagMode,
      idSort,
      batchMode,
      sensitiveVisible,
      upstream,
      cooldowns,
      getChannelCooldownsById,
      getChannelHealthScore,
      isMobile,
      clearCooldown,
      refreshCooldownsAndHealth,
    ],
  );

  return (
    <ChannelsContext.Provider value={value}>
      {children}
    </ChannelsContext.Provider>
  );
}

// ============================================================================
// Hook
// ============================================================================

export function useChannels() {
  const context = useContext(ChannelsContext);
  if (!context) {
    throw new Error("useChannels must be used within ChannelsProvider");
  }
  return context;
}
