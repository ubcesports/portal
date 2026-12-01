import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  checkInLoungeSession,
  checkOutLoungeSession,
  fetchLoungeMemberLookup,
  fetchLoungeSession,
  fetchLoungeStations,
} from "./lounge.api";
import type {
  CheckInLoungeSessionRequest,
  LoungeMemberLookupFilter,
} from "@/lib/types/lounge.types";

const STATIONS_REFETCH_INTERVAL_MS = 30_000;

/**
 * Query keys shared by every lounge feature. Anything that starts or ends a
 * session (e.g. check-in) should invalidate `loungeQueryKeys.stations` so the
 * map picks up the change.
 */
export const loungeQueryKeys = {
  all: ["lounge"] as const,
  stations: ["lounge", "stations"] as const,
  session: (sessionId: string) => ["lounge", "session", sessionId] as const,
  memberLookup: (filter: LoungeMemberLookupFilter | null) =>
    ["lounge", "member-lookup", filter] as const,
};

export function useLoungeStations(options?: { enabled?: boolean }) {
  return useQuery({
    queryKey: loungeQueryKeys.stations,
    queryFn: ({ signal }) => fetchLoungeStations(signal),
    enabled: options?.enabled ?? true,
    // Keep the map current when another desk checks someone in or out.
    refetchInterval: STATIONS_REFETCH_INTERVAL_MS,
  });
}

export function useLoungeSession(sessionId: string | null, options?: { enabled?: boolean }) {
  return useQuery({
    queryKey: loungeQueryKeys.session(sessionId ?? ""),
    queryFn: ({ signal }) => fetchLoungeSession(sessionId!, signal),
    enabled: options?.enabled !== false && !!sessionId,
  });
}

export function useLoungeMemberLookup(
  filter: LoungeMemberLookupFilter | null,
  options?: { enabled?: boolean },
) {
  const hasSearchTerm =
    filter !== null &&
    Object.values(filter).some((value) => typeof value === "string" && value.trim().length > 0);

  return useQuery({
    queryKey: loungeQueryKeys.memberLookup(filter),
    queryFn: ({ signal }) => {
      if (!filter) {
        throw new Error("A lounge member lookup filter is required.");
      }
      return fetchLoungeMemberLookup(filter, signal);
    },
    enabled: (options?.enabled ?? true) && hasSearchTerm,
  });
}

export function useCheckOutLoungeSession() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (sessionId: string) => checkOutLoungeSession(sessionId),
    // Refresh on failure too: a 409 means someone else already checked them out.
    onSettled: (_data, _error, sessionId) =>
      Promise.all([
        queryClient.invalidateQueries({ queryKey: loungeQueryKeys.stations }),
        queryClient.invalidateQueries({ queryKey: loungeQueryKeys.session(sessionId) }),
      ]),
  });
}

export function useCheckInLoungeSession() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (request: CheckInLoungeSessionRequest) => checkInLoungeSession(request),
    onSettled: () => queryClient.invalidateQueries({ queryKey: loungeQueryKeys.stations }),
  });
}
