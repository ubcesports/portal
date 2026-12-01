"use client";

import { Loader2, Search, UserRound } from "lucide-react";
import { useState, type FormEvent } from "react";
import { toast } from "sonner";
import { ActionButton } from "@/components/action-button";
import { SurfacePanel } from "@/components/surface-panel";
import {
  useCheckInLoungeSession,
  useLoungeMemberLookup,
  useLoungeStations,
} from "@/lib/lounge/lounge.hook";
import type { LoungeMemberLookupFilter, LoungeMemberLookupResult } from "@/lib/types/lounge.types";

const FIELD_CLASS_NAME =
  "h-11 w-full border border-brand-border bg-brand-surface px-3 text-sm text-brand-text outline-none transition focus:border-brand-primary focus:ring-2 focus:ring-brand-primary/30 disabled:cursor-not-allowed disabled:opacity-60";

const SEARCH_FIELDS = [
  { value: "full_name", label: "Full name" },
  { value: "student_id", label: "Student ID" },
  { value: "email", label: "Email" },
] as const;

const GAMES = [
  "CS2",
  "Fighting Games",
  "League of Legends",
  "Overwatch",
  "Deadlock",
  "Rhythm Games",
  "Rocket League",
  "Super Smash Bros Ultimate",
  "Super Smash Bros Melee",
  "Splatoon",
  "Tetris",
  "Valorant",
  "Teamfight Tactics",
];

type SearchField = (typeof SEARCH_FIELDS)[number]["value"];

function createLookupFilter(field: SearchField, value: string): LoungeMemberLookupFilter {
  switch (field) {
    case "full_name":
      return { full_name: value };
    case "student_id":
      return { student_id: value };
    case "email":
      return { email: value };
  }
}

type LoungeCheckInSectionProps = {
  selectedStationId: string | null;
  onSelectStation: (stationId: string | null) => void;
};

export function LoungeCheckInSection({
  selectedStationId,
  onSelectStation,
}: LoungeCheckInSectionProps) {
  const [searchField, setSearchField] = useState<SearchField>("full_name");
  const [searchTerm, setSearchTerm] = useState("");
  const [lookupFilter, setLookupFilter] = useState<LoungeMemberLookupFilter | null>(null);
  const [selectedMember, setSelectedMember] = useState<LoungeMemberLookupResult | null>(null);
  const [game, setGame] = useState("");

  const {
    data: matchingMembers = [],
    isFetching: isSearching,
    isError: lookupFailed,
    refetch: refetchLookup,
  } = useLoungeMemberLookup(lookupFilter);
  const {
    data: stations = [],
    isPending: isLoadingStations,
    isError: stationsFailed,
  } = useLoungeStations();
  const { mutate: checkIn, isPending: isCheckingIn } = useCheckInLoungeSession();

  const availableStations = stations.filter((station) => station.station_type !== "check_in");
  const selectedStation = stations.find((station) => station.id === selectedStationId);
  const selectedStationIsAvailable =
    selectedStation !== undefined &&
    selectedStation.station_type !== "check_in" &&
    !selectedStation.closed &&
    !selectedStation.in_use;

  const handleLookup = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const value = searchTerm.trim();
    if (!value) {
      setLookupFilter(null);
      setSelectedMember(null);
      return;
    }

    setSelectedMember(null);
    setLookupFilter(createLookupFilter(searchField, value));
  };

  const handleCheckIn = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (!selectedMember?.student_id || !selectedStationIsAvailable || !selectedStation) {
      return;
    }

    checkIn(
      {
        student_id: selectedMember.student_id,
        station_id: selectedStation.id,
        game: game || null,
      },
      {
        onSuccess: () => {
          toast.success(`${selectedMember.full_name} checked in`, {
            description: selectedStation.label,
          });
          setSearchTerm("");
          setLookupFilter(null);
          setSelectedMember(null);
          setGame("");
          onSelectStation(null);
        },
      },
    );
  };

  return (
    <SurfacePanel className="overflow-hidden">
      <div className="border-b border-brand-border bg-brand-primary/10 px-5 py-4 sm:px-6">
        <h2 className="text-lg font-semibold text-brand-text">Check in a member</h2>
        <p className="mt-1 text-sm text-brand-text-subtle">
          Find a member, choose an available table, and start their lounge session.
        </p>
      </div>

      <div className="flex flex-col gap-6 p-5 sm:p-6">
        <form onSubmit={handleLookup} className="flex flex-col gap-3">
          <div className="grid gap-3 sm:grid-cols-[minmax(10rem,0.35fr)_minmax(0,1fr)_auto] sm:items-end">
            <label className="flex flex-col gap-1.5 text-sm text-brand-text-subtle">
              <span>Search by</span>
              <select
                value={searchField}
                onChange={(event) => {
                  setSearchField(event.target.value as SearchField);
                  setLookupFilter(null);
                  setSelectedMember(null);
                }}
                disabled={isCheckingIn}
                className={FIELD_CLASS_NAME}
              >
                {SEARCH_FIELDS.map((field) => (
                  <option key={field.value} value={field.value}>
                    {field.label}
                  </option>
                ))}
              </select>
            </label>

            <label className="flex flex-col gap-1.5 text-sm text-brand-text-subtle">
              <span>Member</span>
              <input
                type="search"
                value={searchTerm}
                onChange={(event) => {
                  setSearchTerm(event.target.value);
                  setLookupFilter(null);
                  setSelectedMember(null);
                }}
                placeholder="Search by name, student ID, or email"
                disabled={isCheckingIn}
                className={FIELD_CLASS_NAME}
              />
            </label>

            <ActionButton
              type="submit"
              disabled={!searchTerm.trim() || isCheckingIn}
              loading={isSearching}
              icon={<Search aria-hidden="true" className="size-4" />}
              loadingIcon={<Loader2 aria-hidden="true" className="size-4 animate-spin" />}
              className="h-11 border-brand-primary bg-brand-primary px-5 hover:border-brand-primary-hover hover:bg-brand-primary-hover"
            >
              Search
            </ActionButton>
          </div>

          {lookupFilter ? (
            <div className="flex flex-col gap-2" aria-live="polite">
              {lookupFailed ? (
                <div className="flex flex-wrap items-center justify-between gap-3">
                  <p role="alert" className="text-sm text-red-200">
                    Member lookup failed. Check your search and try again.
                  </p>
                  <ActionButton
                    onClick={() => void refetchLookup()}
                    loading={isSearching}
                    className="h-9 px-3"
                  >
                    Try again
                  </ActionButton>
                </div>
              ) : isSearching ? (
                <p className="flex items-center gap-2 text-sm text-brand-text-muted">
                  <Loader2 aria-hidden="true" className="size-4 animate-spin" />
                  Searching members
                </p>
              ) : matchingMembers.length === 0 ? (
                <p className="text-sm text-brand-text-muted">No matching members found.</p>
              ) : selectedMember ? (
                <div className="flex flex-wrap items-center justify-between gap-3 border border-brand-primary/50 bg-brand-primary/10 px-4 py-3">
                  <div className="flex items-center gap-3">
                    <UserRound aria-hidden="true" className="size-5 text-brand-primary" />
                    <div>
                      <p className="text-sm font-medium text-brand-text">
                        {selectedMember.full_name}
                      </p>
                      <p className="text-xs text-brand-text-subtle">
                        {selectedMember.student_id
                          ? `Student ID: ${selectedMember.student_id}`
                          : "No student ID on file"}
                      </p>
                    </div>
                  </div>
                  <button
                    type="button"
                    onClick={() => setSelectedMember(null)}
                    className="text-sm text-brand-text-subtle underline-offset-4 hover:text-brand-text hover:underline"
                  >
                    Change member
                  </button>
                </div>
              ) : (
                <ul className="flex flex-col border border-brand-border">
                  {matchingMembers.map((member) => (
                    <li key={member.email}>
                      <button
                        type="button"
                        disabled={!member.student_id}
                        onClick={() => setSelectedMember(member)}
                        className="flex w-full items-center justify-between gap-4 border-b border-brand-border px-4 py-3 text-left last:border-b-0 hover:bg-white/5 disabled:cursor-not-allowed disabled:opacity-60"
                      >
                        <span className="min-w-0">
                          <span className="block truncate text-sm font-medium text-brand-text">
                            {member.full_name}
                          </span>
                          <span className="block truncate text-xs text-brand-text-subtle">
                            {member.email}
                            {member.student_id ? ` · ${member.student_id}` : " · No student ID"}
                          </span>
                        </span>
                        <span className="shrink-0 text-xs text-brand-primary">
                          {member.student_id ? "Select" : "Cannot check in"}
                        </span>
                      </button>
                    </li>
                  ))}
                </ul>
              )}
            </div>
          ) : null}
        </form>

        <form
          onSubmit={handleCheckIn}
          className="flex flex-col gap-4 border-t border-brand-border pt-5"
        >
          <div className="grid gap-4 sm:grid-cols-2">
            <label className="flex flex-col gap-1.5 text-sm text-brand-text-subtle">
              <span>Table / station</span>
              <select
                value={selectedStationId ?? ""}
                onChange={(event) => onSelectStation(event.target.value || null)}
                disabled={isLoadingStations || stationsFailed || isCheckingIn}
                className={FIELD_CLASS_NAME}
              >
                <option value="">
                  {isLoadingStations
                    ? "Loading stations…"
                    : stationsFailed
                      ? "Unable to load stations"
                      : availableStations.length === 0
                        ? "No tables available"
                        : "Select a table"}
                </option>
                {availableStations.map((station) => (
                  <option
                    key={station.id}
                    value={station.id}
                    disabled={station.closed || station.in_use}
                  >
                    {station.label}
                    {station.closed ? " — Closed" : station.in_use ? " — In use" : ""}
                  </option>
                ))}
              </select>
            </label>

            <label className="flex flex-col gap-1.5 text-sm text-brand-text-subtle">
              <span>Game</span>
              <select
                value={game}
                onChange={(event) => setGame(event.target.value)}
                disabled={isCheckingIn}
                className={FIELD_CLASS_NAME}
              >
                <option value="">No game selected</option>
                {GAMES.map((gameOption) => (
                  <option key={gameOption} value={gameOption}>
                    {gameOption}
                  </option>
                ))}
              </select>
            </label>
          </div>

          <div className="flex justify-end">
            <ActionButton
              type="submit"
              disabled={
                !selectedMember?.student_id ||
                !selectedStationIsAvailable ||
                isLoadingStations ||
                stationsFailed
              }
              loading={isCheckingIn}
              icon={<UserRound aria-hidden="true" className="size-4" />}
              loadingIcon={<Loader2 aria-hidden="true" className="size-4 animate-spin" />}
              className="border-brand-primary bg-brand-primary px-5 hover:border-brand-primary-hover hover:bg-brand-primary-hover"
            >
              Check in member
            </ActionButton>
          </div>
        </form>
      </div>
    </SurfacePanel>
  );
}
