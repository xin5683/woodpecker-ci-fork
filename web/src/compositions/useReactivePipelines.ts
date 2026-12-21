import type { Pipeline } from '~/lib/api/types';
import { usePipelineStore } from '~/store/pipelines';
import type { ComputedRef, Ref } from 'vue';
import { computed, ref, watch } from 'vue';

export interface UseReactivePipelinesOptions {
  repoId: Ref<number>;
  pageSize?: number;
  filters?: {
    status?: Ref<string> | null;
    search?: Ref<string | null> | Ref<string> | null;
    events?: Ref<string[] | null> | Ref<string[]> | null;
    branch?: Ref<string | null> | Ref<string> | null;
    dateFrom?: Ref<string | null> | Ref<string> | null;
    dateTo?: Ref<string | null> | Ref<string> | null;
    workflow?: Ref<string[] | null> | Ref<string[]> | null;
    cron?: Ref<string[] | null> | Ref<string[]> | null;
  };
}

export interface UseReactivePipelinesReturn {
  /** Reactive computed pipelines from store (automatically updates on SSE events) */
  pipelines: ComputedRef<Pipeline[]>;
  /** Whether data is currently being loaded */
  loading: Ref<boolean>;
  /** The failure of the latest load, kept until the next load starts */
  error: Ref<unknown>;
  /** Whether there are more pages to load */
  hasMore: ComputedRef<boolean>;
  /** Load the next page of pipelines */
  loadMore: () => Promise<void>;
  /** Reset pagination and reload from page 1 (e.g., when filters change) */
  reset: () => Promise<void>;
}

/**
 * Composable for reactive pipeline data with infinite scroll support.
 *
 * This composable bridges the pipeline store (which receives SSE updates)
 * with component views, providing:
 * - Reactive pipelines that update automatically when SSE events arrive
 * - Infinite scroll pagination
 * - Server-side filtering
 *
 * @example
 * ```ts
 * const { pipelines, loading, hasMore, loadMore } = useReactivePipelines({
 *   repoId: computed(() => props.repo.id),
 *   filters: {
 *     search: searchQuery,
 *     events: selectedEvents,
 *   },
 * });
 * ```
 */
export default function useReactivePipelines(options: UseReactivePipelinesOptions): UseReactivePipelinesReturn {
  const { repoId, pageSize = 25, filters } = options;
  const pipelineStore = usePipelineStore();

  const loading = ref(false);
  const error = ref<unknown>();
  const localHasMore = ref(true);

  // Monotonic serial for reset() calls. Rapid filter changes can fire several
  // resets concurrently; only the latest one is allowed to apply its result so
  // a slow earlier response can't clobber a faster later one.
  let resetSerial = 0;

  const filterKey = computed(() =>
    JSON.stringify(
      [
        filters?.search,
        filters?.status,
        filters?.events,
        filters?.branch,
        filters?.dateFrom,
        filters?.dateTo,
        filters?.workflow,
        filters?.cron,
      ].map((filter) => filter?.value ?? ''),
    ),
  );

  // Get all pipelines for this repo from store (reactive to SSE updates)
  const allRepoPipelines = pipelineStore.getRepoPipelines(repoId);

  // Get pagination state from store
  const paginationState = computed(() => pipelineStore.getPaginationState(repoId.value));

  /**
   * Reactive pipelines computed from the store.
   *
   * This filters the store's pipelines to only include those that have been
   * fetched via pagination OR arrived via SSE. This ensures:
   * 1. SSE updates appear immediately (new pipelines at top, status updates)
   * 2. Pagination still works (only shows fetched + SSE pipelines)
   * 3. No duplicates (store merges by pipeline number)
   */
  const pipelines = computed(() => {
    const state = paginationState.value;
    if (!state) {
      // No pagination state yet - return all from store
      return allRepoPipelines.value.filter(
        (p) => (filters?.status?.value ?? '') === '' || p.status === filters?.status?.value,
      );
    }

    // Include pipelines that were fetched via API OR arrived via SSE
    return allRepoPipelines.value.filter(
      (p) =>
        ((filters?.status?.value ?? '') === '' || p.status === filters?.status?.value) &&
        (state.fetchedPipelineNumbers.has(p.number) || state.ssePipelineNumbers.has(p.number)),
    );
  });

  const hasMore = computed(() => {
    const state = paginationState.value;
    return state?.hasMore ?? localHasMore.value;
  });

  /**
   * Load the next page of pipelines.
   */
  /** Build API options from the current filter values for the given page. */
  function buildOpts(page: number): NonNullable<Parameters<typeof pipelineStore.loadRepoPipelines>[1]> {
    const searchValue = filters?.search?.value;
    const eventsValue = filters?.events?.value;
    const dateFromValue = filters?.dateFrom?.value;
    const dateToValue = filters?.dateTo?.value;
    const branchValue = filters?.branch?.value;
    const workflowValue = filters?.workflow?.value;
    const cronValue = filters?.cron?.value;

    const opts: NonNullable<Parameters<typeof pipelineStore.loadRepoPipelines>[1]> & { status?: string } = {
      page,
      perPage: pageSize,
      status: filters?.status?.value === '' ? undefined : filters?.status?.value,
      search: searchValue !== null && searchValue !== undefined && searchValue !== '' ? searchValue : undefined,
      event:
        eventsValue !== null && eventsValue !== undefined && eventsValue.length > 0 ? eventsValue.join(',') : undefined,
      after:
        dateFromValue !== null && dateFromValue !== undefined && dateFromValue !== ''
          ? new Date(dateFromValue).toISOString()
          : undefined,
      before:
        dateToValue !== null && dateToValue !== undefined && dateToValue !== ''
          ? new Date(`${dateToValue}T23:59:59`).toISOString()
          : undefined,
    };

    // Handle branch/ref filter
    if (branchValue !== null && branchValue !== undefined && branchValue !== '') {
      if (branchValue.startsWith('refs/')) {
        opts.ref = branchValue;
      } else {
        opts.branch = branchValue;
      }
    }

    if (workflowValue !== null && workflowValue !== undefined && workflowValue.length > 0) {
      opts.workflow = workflowValue.join(',');
    }

    if (cronValue !== null && cronValue !== undefined && cronValue.length > 0) {
      opts.cron = cronValue.join(',');
    }

    return opts;
  }

  async function loadMore(): Promise<void> {
    if (loading.value || !hasMore.value) return;

    const serial = resetSerial;
    const id = repoId.value;
    const key = filterKey.value;
    loading.value = true;
    error.value = undefined;
    try {
      const state = pipelineStore.initPagination(id);
      const fetchedPipelines = await pipelineStore.loadRepoPipelines(
        id,
        buildOpts(state.page + 1),
        () => serial === resetSerial,
      );
      if (serial !== resetSerial) return;
      localHasMore.value = fetchedPipelines.length >= pageSize;
      pipelineStore.updatePagination(id, { filterKey: key });
    } catch (loadError) {
      if (serial !== resetSerial) return;
      error.value = loadError;
      console.error('Error loading pipelines:', loadError);
    } finally {
      if (serial === resetSerial) loading.value = false;
    }
  }

  /**
   * Reset pagination and reload from page 1.
   * Called automatically when filters change.
   */
  async function reset(): Promise<void> {
    // Claim a serial for this call. If another reset starts while this one is
    // in flight, `serial` will no longer equal `resetSerial` and this (now
    // stale) response must not touch the visible window, letting the latest
    // request win regardless of resolve order.
    resetSerial += 1;
    const serial = resetSerial;
    const id = repoId.value;
    const key = filterKey.value;

    loading.value = true;
    error.value = undefined;
    try {
      // Fetch the new first page, then atomically swap it in. The previous
      // results stay on screen until the new ones arrive, avoiding the empty
      // list / skeleton flash that a clear-then-fetch would produce.
      const fetchedPipelines = await pipelineStore.reloadRepoPipelines(id, buildOpts(1), () => serial === resetSerial);
      if (serial !== resetSerial) {
        // A newer reset superseded this one; discard the stale result.
        return;
      }
      localHasMore.value = fetchedPipelines.length >= pageSize;
      pipelineStore.updatePagination(id, { filterKey: key });
    } catch (loadError) {
      if (serial !== resetSerial) {
        return;
      }
      error.value = loadError;
      console.error('Error loading pipelines:', loadError);
    } finally {
      // Only the latest request clears the loading flag, so a stale response
      // resolving early can't hide the spinner while a newer fetch is pending.
      if (serial === resetSerial) {
        loading.value = false;
      }
    }
  }

  // The store's window outlives this list. Filters can change while no list is
  // mounted, for example when a link back from a pipeline drops the query, so a
  // window fetched for other filters is replaced instead of continued.
  if (repoId.value) {
    const state = pipelineStore.getPaginationState(repoId.value);
    void (state && state.page > 0 && state.filterKey !== filterKey.value ? reset() : loadMore());
  }

  watch(filterKey, () => void reset());

  watch(
    () => pipelineStore.sseConnectionId,
    () => void reset(),
  );

  // Watch for repoId changes (e.g., navigating to different repo)
  watch(repoId, (newValue, oldValue) => {
    // Only reset if repo actually changed (not on initial mount)
    if (oldValue !== undefined && newValue !== oldValue) {
      void reset();
    }
  });

  return {
    pipelines,
    loading,
    error,
    hasMore,
    loadMore,
    reset,
  };
}
