<template>
  <div class="space-y-4" aria-hidden="true" data-testid="metrics-skeleton">
    <div v-for="(columns, group) in TILE_GROUPS" :key="group" class="grid grid-cols-1 gap-4" :class="columns">
      <Card v-for="tile in group === 0 ? 3 : 2" :key="tile" data-tile>
        <CardContent>
          <div class="flex flex-col gap-1">
            <div class="flex h-[1.3265rem] items-center"><Skeleton class="h-3 w-28" /></div>
            <Skeleton class="h-9 w-20" />
          </div>
        </CardContent>
      </Card>
    </div>
    <Card v-for="(list, index) in LISTS" :key="index" data-list>
      <CardHeader><Skeleton class="h-[1.125rem] w-40" /></CardHeader>
      <CardContent>
        <div :class="list.twoLines ? 'space-y-3' : 'space-y-2'">
          <div
            v-for="row in list.rows"
            :key="row"
            class="flex items-center justify-between gap-4"
            :class="list.twoLines ? 'h-[3.076rem]' : 'h-[1.5357rem] max-sm:h-[5.32rem]'"
          >
            <Skeleton class="h-5 w-56 max-w-[60%]" />
            <Skeleton class="h-4 w-24" />
          </div>
        </div>
      </CardContent>
    </Card>
  </div>
</template>

<script lang="ts" setup>
import { Card, CardContent, CardHeader } from '~/components/ui/card';
import { Skeleton } from '~/components/ui/skeleton';

const TILE_GROUPS = ['md:grid-cols-2 lg:grid-cols-3', 'md:grid-cols-2'];
const LISTS = [
  { rows: 1, twoLines: false },
  { rows: 10, twoLines: true },
  { rows: 4, twoLines: true },
];
</script>
