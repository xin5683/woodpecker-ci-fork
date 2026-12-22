<template>
  <component
    :is="isFullscreen ? 'div' : 'div'"
    v-if="pipeline"
    ref="componentRef"
    tabindex="-1"
    role="region"
    data-log-pane
    :aria-label="$t('repo.pipeline.log_pane')"
    class="outline-none"
    :class="isFullscreen ? 'fixed inset-0 z-50 bg-background' : 'flex flex-col flex-1 min-h-0'"
  >
    <Card
      class="flex flex-col flex-1 min-h-0 overflow-hidden p-0 relative"
      :class="[logThemeClass, isFullscreen ? 'rounded-none border-0' : '']"
      :style="logThemeStyle"
    >
      <CardHeader
        data-log-header
        class="@container/log flex shrink-0 flex-row flex-wrap items-center gap-x-1 gap-y-0 space-y-0 border-b px-2 py-0 mb-0 md:gap-x-3 md:gap-y-1 md:px-3 md:py-1.5"
      >
        <TooltipProvider v-if="!hideStepNavigation">
          <div
            role="group"
            :aria-label="$t('repo.pipeline.step_navigation')"
            class="flex shrink-0 items-center gap-1 pointer-coarse:-my-px"
          >
            <Tooltip>
              <TooltipTrigger as-child>
                <Button
                  variant="ghost"
                  size="icon-sm"
                  class="size-10 md:size-8 pointer-coarse:size-[44px]"
                  data-testid="log-previous-step"
                  :disabled="!previousStepId"
                  :aria-label="$t('repo.pipeline.previous_step')"
                  @click="emit('update:step-id', previousStepId!)"
                >
                  <Icon name="chevron-left" />
                </Button>
              </TooltipTrigger>
              <TooltipContent>{{ $t('repo.pipeline.previous_step') }}</TooltipContent>
            </Tooltip>
            <Tooltip>
              <TooltipTrigger as-child>
                <Button
                  variant="ghost"
                  size="icon-sm"
                  class="size-10 md:size-8 pointer-coarse:size-[44px]"
                  data-testid="log-next-step"
                  :disabled="!nextStepId"
                  :aria-label="$t('repo.pipeline.next_step')"
                  @click="emit('update:step-id', nextStepId!)"
                >
                  <Icon name="chevron-right" />
                </Button>
              </TooltipTrigger>
              <TooltipContent>{{ $t('repo.pipeline.next_step') }}</TooltipContent>
            </Tooltip>
          </div>
        </TooltipProvider>

        <div class="flex min-w-0 flex-1 basis-24 items-center gap-2 pointer-coarse:-my-px">
          <slot name="step-identity">
            <PipelineStatusIcon v-if="step && !hideStepNavigation" :status="step.state" class="shrink-0" size="1rem" />
            <span class="text-sm font-semibold text-foreground truncate min-w-0"
              >{{ step?.name }}<span class="font-normal text-muted-foreground">{{ stepNameSuffix }}</span></span
            >
          </slot>
          <span
            v-if="isStepCompleted && step?.state !== 'skipped' && step?.exit_code !== undefined"
            class="hidden shrink-0 text-xs text-muted-foreground md:inline"
          >
            {{ $t('repo.pipeline.exit_code', { exitCode: step.exit_code }) }}
          </span>
          <AttemptSwitcher
            v-if="hasMultipleAttempts && currentWorkflow && !hideStepNavigation"
            :current="currentWorkflow.attempt"
            :attempts="workflowAttempts"
            @select="switchToAttempt($event)"
          />
        </div>

        <LogIssueBar
          v-if="log"
          ref="issueBarRef"
          :lines="issueLines"
          :active-line="activeIssueLine"
          :list-hidden="searchOpen"
          @jump="jumpToIssue"
        />

        <div class="order-2 flex shrink-0 items-center gap-1 pointer-coarse:-my-px @2xl/log:order-none">
          <TooltipProvider>
            <Tooltip>
              <TooltipTrigger as-child>
                <Button
                  variant="ghost"
                  size="icon-sm"
                  class="size-10 md:size-8 pointer-coarse:size-[44px]"
                  data-testid="log-search"
                  :disabled="!canSearch"
                  :aria-label="$t('repo.pipeline.search.title')"
                  aria-keyshortcuts="Control+F"
                  @click="openSearch"
                >
                  <Icon name="ph:magnifying-glass" class="w-4 h-4" />
                </Button>
              </TooltipTrigger>
              <TooltipContent>{{ $t('repo.pipeline.search.title') }}</TooltipContent>
            </Tooltip>
          </TooltipProvider>
          <Popover v-model:open="settingsPopoverOpen">
            <PopoverAnchor class="flex">
              <DropdownMenu>
                <DropdownMenuTrigger as-child>
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    class="size-10 md:size-8 pointer-coarse:size-[44px]"
                    data-testid="log-more-actions"
                    :aria-label="$t('repo.pipeline.actions.log_more_actions')"
                    :title="$t('repo.pipeline.actions.log_more_actions')"
                  >
                    <Icon name="dots" class="w-4 h-4" />
                  </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end" @close-auto-focus="handleMenuClosed">
                  <DropdownMenuItem
                    v-if="hasPushPermission && currentWorkflow && step && isStepCompleted"
                    class="gap-2"
                    data-testid="log-rerun-step"
                    :disabled="isRerunningCurrentStep"
                    @select="rerunStep(currentWorkflow!.id, step!.id)"
                  >
                    <Icon v-if="isRerunningCurrentStep" name="spinner" class="h-4 w-4 animate-spin" />
                    <Icon v-else name="solar:restart-bold" class="h-4 w-4" />
                    {{ $t('repo.pipeline.actions.rerun_step') }}
                  </DropdownMenuItem>
                  <slot name="menu-items" />
                  <template v-if="isPhone && isScrollable">
                    <DropdownMenuItem
                      class="gap-2"
                      data-testid="log-menu-scroll-top"
                      :disabled="atTop"
                      @select="scrollToTop"
                    >
                      <Icon name="auto-scroll" class="h-4 w-4 rotate-180" />
                      {{ $t('repo.pipeline.actions.log_scroll_to_top') }}
                    </DropdownMenuItem>
                    <DropdownMenuItem
                      class="gap-2"
                      data-testid="log-menu-scroll-bottom"
                      :disabled="atBottom"
                      @select="scrollToBottom"
                    >
                      <Icon name="auto-scroll" class="h-4 w-4" />
                      {{ $t('repo.pipeline.actions.log_scroll_to_bottom') }}
                    </DropdownMenuItem>
                  </template>
                  <DropdownMenuItem as-child data-testid="log-show-in-graph">
                    <router-link :to="showInGraphTo" class="flex items-center gap-2">
                      <Icon name="tasks" class="h-4 w-4" />
                      {{ $t('repo.pipeline.actions.show_in_graph') }}
                    </router-link>
                  </DropdownMenuItem>
                  <DropdownMenuItem class="gap-2" data-testid="log-fullscreen" @select="isFullscreen = !isFullscreen">
                    <Icon :name="isFullscreen ? 'ph:corners-in' : 'ph:corners-out'" class="h-4 w-4" />
                    {{
                      isFullscreen
                        ? $t('repo.pipeline.actions.log_exit_fullscreen')
                        : $t('repo.pipeline.actions.log_fullscreen')
                    }}
                  </DropdownMenuItem>
                  <DropdownMenuItem
                    v-if="step?.finished === undefined"
                    class="gap-2"
                    @select.prevent="autoScroll = !autoScroll"
                  >
                    <Icon :name="autoScroll ? 'auto-scroll' : 'auto-scroll-off'" class="h-4 w-4" />
                    {{
                      autoScroll
                        ? $t('repo.pipeline.actions.log_auto_scroll_off')
                        : $t('repo.pipeline.actions.log_auto_scroll')
                    }}
                  </DropdownMenuItem>
                  <DropdownMenuItem
                    v-if="foldCommands && hasSections"
                    class="gap-2"
                    @select.prevent="toggleAllSections"
                  >
                    <Icon
                      :name="allSectionsCollapsed ? 'ph:arrows-out-line-vertical' : 'ph:arrows-in-line-vertical'"
                      class="h-4 w-4"
                    />
                    {{
                      allSectionsCollapsed
                        ? $t('repo.pipeline.actions.expand_all_commands')
                        : $t('repo.pipeline.actions.collapse_all_commands')
                    }}
                  </DropdownMenuItem>
                  <DropdownMenuSeparator />
                  <DropdownMenuItem
                    v-if="issueBarRef?.canCopyIssues"
                    class="gap-2"
                    data-testid="log-copy-issues"
                    @select.prevent="issueBarRef?.copyIssues()"
                  >
                    <Icon :name="issueBarRef?.issuesCopied ? 'ph:check' : 'ph:copy'" class="h-4 w-4" />
                    {{ issueBarRef?.issuesCopied ? $t('copied') : $t('repo.pipeline.issues.copy') }}
                  </DropdownMenuItem>
                  <DropdownMenuItem v-if="hasLogs" class="gap-2" :disabled="copyInProgress" @select.prevent="copyLogs">
                    <Icon v-if="copyInProgress" name="spinner" class="h-4 w-4 animate-spin" />
                    <Icon v-else :name="logsCopied ? 'ph:check' : 'ph:copy'" class="h-4 w-4" />
                    {{ logsCopied ? $t('copied') : $t('repo.pipeline.actions.log_copy') }}
                  </DropdownMenuItem>
                  <DropdownMenuItem
                    v-if="step?.finished !== undefined && hasLogs"
                    class="gap-2"
                    data-testid="log-download"
                    :disabled="downloadInProgress"
                    @select.prevent="download"
                  >
                    <Icon v-if="downloadInProgress" name="spinner" class="h-4 w-4 animate-spin" />
                    <Icon v-else name="download" class="h-4 w-4" />
                    {{ $t('repo.pipeline.actions.log_download') }}
                  </DropdownMenuItem>
                  <DropdownMenuCheckboxItem v-model="wrapLines" data-testid="log-wrap-lines" @select.prevent>
                    {{ $t('repo.pipeline.actions.wrap_lines') }}
                  </DropdownMenuCheckboxItem>
                  <DropdownMenuItem class="gap-2" data-testid="log-settings" @select="requestSettings">
                    <Icon name="settings" class="h-4 w-4" />
                    {{ $t('repo.pipeline.actions.log_settings') }}
                  </DropdownMenuItem>
                  <template v-if="step?.finished !== undefined && hasLogs && hasPushPermission">
                    <DropdownMenuSeparator />
                    <DropdownMenuItem class="gap-2" @select="showDeleteLogsDialog = true">
                      <Icon name="trash" class="h-4 w-4" />
                      {{ $t('repo.pipeline.actions.log_delete') }}
                    </DropdownMenuItem>
                  </template>
                </DropdownMenuContent>
              </DropdownMenu>
            </PopoverAnchor>
            <PopoverContent align="end" class="w-80">
              <div class="space-y-5 p-1">
                <div>
                  <h4 class="text-sm font-semibold">{{ $t('repo.pipeline.actions.log_settings') }}</h4>
                </div>

                <div class="space-y-2.5">
                  <label class="text-sm font-medium block">{{ $t('user.settings.general.log_theme') }}</label>
                  <Select v-model="logTheme">
                    <SelectTrigger>
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem v-for="option in logThemeOptions" :key="option.value" :value="option.value">
                        {{ option.text }}
                      </SelectItem>
                    </SelectContent>
                  </Select>
                </div>

                <div class="flex items-center justify-between">
                  <label class="text-sm font-medium text-foreground">{{
                    $t('repo.pipeline.actions.log_text_size')
                  }}</label>
                  <LogFontSizeControl />
                </div>

                <div class="space-y-2.5">
                  <label class="text-sm font-medium block">{{
                    $t('user.settings.general.pipeline_steps_width')
                  }}</label>
                  <div class="flex items-center gap-3">
                    <NumberField v-model="pipelineSplitRatioTemp" :min="20" :max="50" class="max-w-[8rem]">
                      <NumberFieldContent>
                        <NumberFieldDecrement />
                        <NumberFieldInput />
                        <NumberFieldIncrement />
                      </NumberFieldContent>
                    </NumberField>
                    <span class="text-sm text-muted-foreground">
                      {{ $t('user.settings.general.split_ratio_range') }}
                    </span>
                  </div>
                </div>

                <div class="space-y-2.5">
                  <label class="text-sm font-medium block">
                    {{ $t('repo.pipeline.actions.log_line_limit') }}
                  </label>
                  <div class="flex items-center gap-3">
                    <NumberField v-model="logLineLimitTemp" :min="1000" :max="50000" :step="1000" class="max-w-[8rem]">
                      <NumberFieldContent>
                        <NumberFieldDecrement />
                        <NumberFieldInput />
                        <NumberFieldIncrement />
                      </NumberFieldContent>
                    </NumberField>
                    <span class="text-sm text-muted-foreground">
                      {{ $t('repo.pipeline.actions.log_line_limit_range') }}
                    </span>
                  </div>
                  <p class="text-xs text-muted-foreground">
                    {{ $t('repo.pipeline.actions.log_line_limit_desc') }}
                  </p>
                </div>

                <div class="flex items-center justify-between">
                  <div class="space-y-0.5">
                    <label class="text-sm font-medium text-foreground">{{
                      $t('repo.pipeline.actions.fold_commands')
                    }}</label>
                    <p class="text-xs text-muted-foreground">
                      {{ $t('repo.pipeline.actions.fold_commands_desc') }}
                    </p>
                  </div>
                  <Switch v-model="foldCommands" />
                </div>

                <div class="flex items-center justify-between">
                  <div class="space-y-0.5">
                    <label class="text-sm font-medium text-foreground">{{
                      $t('repo.pipeline.actions.auto_follow')
                    }}</label>
                    <p class="text-xs text-muted-foreground">
                      {{ $t('repo.pipeline.actions.auto_follow_desc') }}
                    </p>
                  </div>
                  <Switch
                    :model-value="autoFollowEnabled"
                    @update:model-value="(value) => emit('update:auto-follow-enabled', value)"
                  />
                </div>
              </div>
            </PopoverContent>
          </Popover>
        </div>

        <slot name="header-details" />
      </CardHeader>

      <!-- Mobile Settings Sheet -->
      <Sheet v-model:open="mobileSettingsOpen">
        <SheetContent side="bottom" class="h-auto max-h-[80dvh]">
          <SheetHeader>
            <SheetTitle>{{ $t('repo.pipeline.actions.log_settings') }}</SheetTitle>
          </SheetHeader>
          <div class="space-y-6 px-4 py-4">
            <!-- Log Theme -->
            <div class="space-y-2">
              <label class="text-sm font-medium block">{{ $t('user.settings.general.log_theme') }}</label>
              <Select v-model="logTheme">
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem v-for="option in logThemeOptions" :key="option.value" :value="option.value">
                    {{ option.text }}
                  </SelectItem>
                </SelectContent>
              </Select>
            </div>

            <!-- Log Text Size -->
            <div class="flex items-center justify-between">
              <label class="text-sm font-medium text-foreground">{{ $t('repo.pipeline.actions.log_text_size') }}</label>
              <LogFontSizeControl />
            </div>

            <!-- Log Line Limit -->
            <div class="space-y-2">
              <label class="text-sm font-medium block">{{ $t('repo.pipeline.actions.log_line_limit') }}</label>
              <NumberField v-model="logLineLimit" :min="1000" :max="50000" :step="1000" class="w-full">
                <NumberFieldContent>
                  <NumberFieldDecrement />
                  <NumberFieldInput />
                  <NumberFieldIncrement />
                </NumberFieldContent>
              </NumberField>
              <p class="text-xs text-muted-foreground">{{ $t('repo.pipeline.actions.log_line_limit_desc') }}</p>
            </div>

            <!-- Fold command sections -->
            <div class="flex items-center justify-between">
              <div class="space-y-0.5">
                <label class="text-sm font-medium text-foreground">{{
                  $t('repo.pipeline.actions.fold_commands')
                }}</label>
                <p class="text-xs text-muted-foreground">{{ $t('repo.pipeline.actions.fold_commands_desc') }}</p>
              </div>
              <Switch v-model="foldCommands" />
            </div>

            <!-- Auto Follow -->
            <div class="flex items-center justify-between">
              <div class="space-y-0.5">
                <label class="text-sm font-medium text-foreground">{{ $t('repo.pipeline.actions.auto_follow') }}</label>
                <p class="text-xs text-muted-foreground">{{ $t('repo.pipeline.actions.auto_follow_desc') }}</p>
              </div>
              <Switch
                :model-value="autoFollowEnabled"
                @update:model-value="(value) => emit('update:auto-follow-enabled', value)"
              />
            </div>
          </div>
        </SheetContent>
      </Sheet>

      <!-- Log area with floating scroll buttons wrapper -->
      <CardContent
        v-show="hasLogs && loadedLogs && (log?.length || 0) > 0"
        class="relative flex-1 min-h-0 md:pt-4 md:pb-4 flex flex-col dark:bg-background"
      >
        <!-- Floating search bar -->
        <Transition
          enter-active-class="transition-all duration-200 ease-out"
          enter-from-class="opacity-0 -translate-y-2"
          enter-to-class="opacity-100 translate-y-0"
          leave-active-class="transition-all duration-150 ease-in"
          leave-from-class="opacity-100 translate-y-0"
          leave-to-class="opacity-0 -translate-y-2"
        >
          <div
            v-if="searchOpen"
            class="absolute top-2 left-2 right-2 z-30 flex items-center gap-2 rounded-lg border bg-background/95 backdrop-blur-sm px-3 py-2 shadow-lg"
          >
            <Icon name="ph:magnifying-glass" class="h-4 w-4 text-muted-foreground shrink-0" />
            <Input
              ref="searchInputRef"
              v-model="searchTerm"
              type="text"
              data-testid="log-search-input"
              :placeholder="$t('repo.pipeline.search.placeholder')"
              :aria-label="$t('repo.pipeline.search.placeholder')"
              class="h-8 flex-1 border-0 bg-transparent focus-visible:ring-0 focus-visible:ring-offset-0"
              @keydown.stop="handleSearchKeydown"
            />
            <span v-if="searchTerm" class="text-xs text-muted-foreground whitespace-nowrap" aria-live="polite">
              <template v-if="searchMatches.length > 0">
                {{
                  $t('repo.pipeline.search.match_count', {
                    current: currentMatchIndex + 1,
                    total: searchMatches.length,
                  })
                }}
              </template>
              <template v-else>
                {{ $t('repo.pipeline.search.no_results') }}
              </template>
            </span>
            <div v-if="searchTerm && searchMatches.length > 0" class="flex items-center gap-1">
              <TooltipProvider>
                <Tooltip>
                  <TooltipTrigger as-child>
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      class="pointer-coarse:size-[44px]"
                      :aria-label="$t('repo.pipeline.search.previous')"
                      @click="goToPreviousMatch"
                    >
                      <Icon name="chevron-up" class="h-4 w-4" />
                    </Button>
                  </TooltipTrigger>
                  <TooltipContent>{{ $t('repo.pipeline.search.previous') }}</TooltipContent>
                </Tooltip>
              </TooltipProvider>
              <TooltipProvider>
                <Tooltip>
                  <TooltipTrigger as-child>
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      class="pointer-coarse:size-[44px]"
                      :aria-label="$t('repo.pipeline.search.next')"
                      @click="goToNextMatch"
                    >
                      <Icon name="chevron-down" class="h-4 w-4" />
                    </Button>
                  </TooltipTrigger>
                  <TooltipContent>{{ $t('repo.pipeline.search.next') }}</TooltipContent>
                </Tooltip>
              </TooltipProvider>
            </div>
            <TooltipProvider>
              <Tooltip>
                <TooltipTrigger as-child>
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    class="pointer-coarse:size-[44px]"
                    :aria-label="$t('close')"
                    @click="closeSearch"
                  >
                    <Icon name="close" class="h-4 w-4" />
                  </Button>
                </TooltipTrigger>
                <TooltipContent>{{ $t('close') }} {{ $t('repo.pipeline.search.close_hint') }}</TooltipContent>
              </Tooltip>
            </TooltipProvider>
          </div>
        </Transition>

        <!-- Floating scroll buttons, in the gutter wide layouts keep for them -->
        <div class="absolute bottom-4 right-4 z-20 hidden flex-col gap-2 md:flex">
          <TooltipProvider v-if="!atTop">
            <Tooltip>
              <TooltipTrigger as-child>
                <Button
                  variant="outline"
                  size="icon-sm"
                  class="size-8 rounded-pill shadow-lg bg-background dark:bg-background pointer-coarse:size-[44px]"
                  :aria-label="$t('repo.pipeline.actions.log_scroll_to_top')"
                  @click="scrollToTop"
                >
                  <Icon name="ph:arrow-up" />
                </Button>
              </TooltipTrigger>
              <TooltipContent>
                {{ $t('repo.pipeline.actions.log_scroll_to_top') }}
              </TooltipContent>
            </Tooltip>
          </TooltipProvider>
          <TooltipProvider v-if="!atBottom">
            <Tooltip>
              <TooltipTrigger as-child>
                <Button
                  variant="outline"
                  size="icon-sm"
                  class="size-8 rounded-pill shadow-lg bg-background dark:bg-background pointer-coarse:size-[44px]"
                  :aria-label="$t('repo.pipeline.actions.log_scroll_to_bottom')"
                  @click="scrollToBottom"
                >
                  <Icon name="ph:arrow-down" />
                </Button>
              </TooltipTrigger>
              <TooltipContent>
                {{ $t('repo.pipeline.actions.log_scroll_to_bottom') }}
              </TooltipContent>
            </Tooltip>
          </TooltipProvider>
        </div>

        <!-- Log Truncation Warning Banner -->
        <Transition
          enter-active-class="transition-all duration-200 ease-out"
          enter-from-class="opacity-0 -translate-y-2"
          enter-to-class="opacity-100 translate-y-0"
          leave-active-class="transition-all duration-150 ease-in"
          leave-from-class="opacity-100 translate-y-0"
          leave-to-class="opacity-0 -translate-y-2"
        >
          <Alert
            v-if="isTruncated"
            variant="default"
            class="mx-3 mt-2 max-w-[calc(100%-1.5rem)] border-yellow-500 bg-yellow-50 dark:bg-yellow-950/30"
          >
            <Icon name="alert" class="text-warning shrink-0" />
            <AlertTitle class="text-yellow-800 dark:text-yellow-400">
              {{ $t('repo.pipeline.log_truncated_title') }}
            </AlertTitle>
            <AlertDescription class="text-warning wrap-break-word">
              {{ $t('repo.pipeline.log_truncated_desc', { limit: logLineLimit.toLocaleString() }) }}
            </AlertDescription>
          </Alert>
        </Transition>

        <div v-if="logLoadError" class="mx-1 mt-2 md:mx-3">
          <ErrorState compact :error="logLoadError" :title="$t('repo.pipeline.log_load_failed')" @retry="retryLogs" />
        </div>

        <!-- The line the failure most likely comes from, quoted in full above the log so it never sits under other text. -->
        <div
          v-if="rootCauseLine !== null && rootCauseText"
          class="flex flex-col gap-1 border-b border-border bg-tint-failure px-3 py-2 md:px-4"
          data-testid="log-root-cause"
        >
          <div class="flex items-center gap-2 text-sm font-medium text-status-failure">
            <Icon name="alert" class="size-4 shrink-0" />
            <span>{{ $t('repo.pipeline.issues.likely_cause_line', { line: rootCauseLine }) }}</span>
            <Button
              variant="outline"
              size="sm"
              class="ml-auto h-7 shrink-0"
              data-testid="log-root-cause-jump"
              @click="jumpToIssue(rootCauseLine)"
            >
              {{ $t('repo.pipeline.issues.jump_to_line') }}
            </Button>
          </div>
          <p class="font-mono text-sm whitespace-pre-wrap wrap-anywhere text-foreground">{{ rootCauseText }}</p>
        </div>

        <!-- Scrollable log container -->
        <div
          ref="logContainerRef"
          tabindex="0"
          class="flex-1 min-h-0 w-full overflow-auto focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring"
          data-testid="log-scroll"
          @keydown="handleLineKeydown"
        >
          <div
            class="grid w-full auto-rows-min px-1 md:pl-3 md:pr-14 pt-2 pb-4"
            :style="logTextStyle"
            :class="[
              hideTimestamps
                ? 'grid-cols-[3rem_minmax(0,1fr)] md:grid-cols-[4rem_minmax(0,1fr)]'
                : 'grid-cols-[3rem_min-content_minmax(0,1fr)] md:grid-cols-[4rem_min-content_minmax(0,1fr)]',
            ]"
          >
            <template v-for="row in logRows" :key="row.kind === 'header' ? `s${row.id}` : row.line.index">
              <!--
                A header stands in for the `+ <command>` line it replaced, so it
                shares the line rows' subgrid: its own number in the gutter, its
                command where the output text starts, its duration in the time
                column. The gutter therefore never skips a number.
              -->
              <div
                v-if="row.kind === 'header'"
                data-log-row
                class="grid grid-cols-subgrid font-mono has-[[data-log-line]:focus-visible]:bg-accent"
                :class="hideTimestamps ? 'col-span-2' : 'col-span-3'"
              >
                <a
                  :id="`L${row.number}`"
                  :href="`#L${row.number}`"
                  tabindex="-1"
                  data-log-line
                  class="block min-h-0! min-w-0! select-none whitespace-nowrap py-0.5 pr-6 text-right text-muted-foreground outline-none md:pl-2 pointer-coarse:flex pointer-coarse:items-center pointer-coarse:justify-end"
                >
                  {{ row.number }}
                </a>
                <span
                  v-if="!hideTimestamps"
                  class="select-none whitespace-nowrap py-0.5 pr-3 text-right text-muted-foreground"
                  >{{ row.duration !== undefined ? formatTime(row.duration) : '' }}</span
                >
                <component
                  :is="row.foldable ? 'button' : 'div'"
                  :type="row.foldable ? 'button' : undefined"
                  data-log-section
                  class="min-w-0 flex items-start gap-2 py-0.5 text-left pointer-coarse:items-center"
                  :class="{ 'rounded-sm hover:bg-accent': row.foldable }"
                  :aria-expanded="row.foldable ? !collapsedSections.has(row.id) : undefined"
                  @click="row.foldable && toggleSection(row.id)"
                >
                  <Icon
                    v-if="row.foldable"
                    name="chevron-down"
                    class="mt-0.5 -ml-[1.375rem] h-3.5 w-3.5 shrink-0 text-muted-foreground transition-transform pointer-coarse:mt-0"
                    :class="{ '-rotate-90': collapsedSections.has(row.id) }"
                  />
                  <span class="min-w-0 flex-1 whitespace-pre-wrap wrap-anywhere text-foreground">{{
                    row.command
                  }}</span>
                  <span v-if="row.foldable && collapsedSections.has(row.id)" class="shrink-0 text-muted-foreground">
                    {{ $t('repo.pipeline.folded_lines', { count: row.lineCount }) }}
                  </span>
                </component>
              </div>
              <div
                v-else
                data-log-row
                class="grid grid-cols-subgrid font-mono has-[[data-log-line]:focus-visible]:bg-accent"
                :class="hideTimestamps ? 'col-span-2' : 'col-span-3'"
                :data-active-issue="row.line.number === activeIssueLine ? true : undefined"
              >
                <a
                  :id="`L${row.line.number}`"
                  :href="`#L${row.line.number}`"
                  tabindex="-1"
                  data-log-line
                  class="block min-h-0! min-w-0! select-none whitespace-nowrap pr-6 text-right text-muted-foreground outline-none md:pl-2"
                  :class="[
                    lineSeverityClass(row.line),
                    lineGutterClass(row.line),
                    { 'bg-blue-600/30': isSelected(row.line), underline: isSelected(row.line) },
                  ]"
                >
                  {{ row.line.number }}
                </a>
                <span
                  v-if="!hideTimestamps"
                  class="select-none whitespace-nowrap pr-3 text-right text-muted-foreground"
                  :class="[lineSeverityClass(row.line), { 'bg-blue-600/30': isSelected(row.line) }]"
                  :title="formatAbsoluteTime(row.line.time)"
                >
                  {{ formatTime(row.line.time) }}
                </span>
                <span
                  class="min-w-0 align-top"
                  :class="[
                    wrapsLine(row.line) ? 'whitespace-pre-wrap wrap-anywhere' : 'whitespace-pre',
                    lineSeverityClass(row.line),
                    {
                      'bg-blue-600/30': isSelected(row.line),
                      'ring-2 ring-yellow-500 ring-offset-1': isCurrentSearchMatch(row.line),
                    },
                  ]"
                  :data-log-root-cause="row.line.number === rootCauseLine ? true : undefined"
                >
                  <!-- eslint-disable vue/no-v-html -->
                  <span v-html="highlightSearchTerm(row.line.text || '')" />
                  <!-- eslint-enable vue/no-v-html -->
                </span>
              </div>
            </template>
          </div>
        </div>
      </CardContent>

      <div v-if="logLoadError && !hasLogLines" class="min-h-0 flex-1 overflow-auto p-3 md:p-4">
        <ErrorState :error="logLoadError" :title="$t('repo.pipeline.log_load_failed')" @retry="retryLogs" />
      </div>
      <div v-else-if="isLoadingLogs" class="min-h-0 flex-1 overflow-hidden" role="status" aria-busy="true">
        <span class="sr-only">{{ $t('repo.pipeline.loading') }}</span>
        <LogSkeleton :lines="16" />
      </div>
      <CardContent v-else class="m-auto text-xl text-muted-foreground">
        <div v-if="currentWorkflow?.state === 'declined'" class="flex flex-col items-center gap-4 p-4">
          <Icon name="status-declined" size="1.5rem" class="h-16 w-16 text-destructive" />
          <p>{{ $t('repo.pipeline.protected.declined') }}</p>
        </div>
        <div v-else-if="step?.state === 'skipped'" class="flex flex-col items-center gap-2 p-4 text-center">
          <PipelineStatusIcon status="skipped" size="2rem" />
          <p data-testid="log-skip-reason">{{ skipReason || $t('repo.pipeline.status.skipped') }}</p>
        </div>
        <AgentProvisioningStatus
          v-else-if="!step?.started && currentWorkflow?.autoscaler_provisioning && repo"
          :workflow="currentWorkflow"
          :repo-id="repo.id"
          :pipeline-number="pipeline.number"
        />
        <span v-else-if="!step?.started && !isStepCompleted">{{ $t('repo.pipeline.step_not_started') }}</span>
        <div v-else-if="logsDeleted">{{ $t('repo.pipeline.logs_deleted') }}</div>
        <div v-else-if="log?.length === 0 && isStepLive" class="flex items-center gap-3">
          <Icon name="spinner" class="w-6 h-6 animate-spin text-primary" />
          <span>{{ $t('repo.pipeline.waiting_for_logs') }}</span>
        </div>
        <EmptyState
          v-else-if="log?.length === 0"
          data-testid="log-empty"
          class="mx-3"
          icon="file"
          :title="$t('repo.pipeline.no_logs')"
          :description="exitCodeLabel"
        >
          <Button
            v-if="hasPushPermission && currentWorkflow && step"
            size="sm"
            data-testid="log-empty-rerun"
            :disabled="isRerunningCurrentStep"
            :aria-busy="isRerunningCurrentStep"
            @click="rerunStep(currentWorkflow!.id, step!.id)"
          >
            <Icon
              :name="isRerunningCurrentStep ? 'spinner' : 'solar:restart-bold'"
              :class="{ 'animate-spin': isRerunningCurrentStep }"
            />
            {{ $t('repo.pipeline.actions.rerun_step') }}
          </Button>
          <Button variant="outline" size="sm" class="text-foreground" @click="loadLogs(true)">
            {{ $t('repo.pipeline.reload_logs') }}
          </Button>
        </EmptyState>
      </CardContent>

      <div v-if="step?.error" class="text-xs flex w-full items-center gap-2 border-t px-3 py-1.5 text-foreground">
        <span class="border border-destructive rounded-pill px-2 py-0.5">{{ step.error }}</span>
      </div>
    </Card>

    <AlertDialog v-model:open="showDeleteLogsDialog">
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{{ $t('repo.pipeline.actions.log_delete') }}</AlertDialogTitle>
          <AlertDialogDescription>{{ $t('repo.pipeline.log_delete_confirm') }}</AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{{ $t('cancel') }}</AlertDialogCancel>
          <AlertDialogAction
            class="bg-destructive text-destructive-foreground hover:bg-destructive/90"
            :action="confirmDeleteLogs"
          >
            {{ $t('repo.pipeline.actions.log_delete') }}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  </component>
</template>

<script lang="ts" setup>
import AttemptSwitcher from '~/components/repo/pipeline/AttemptSwitcher.vue';
import '~/style/console.css';
import { useMediaQuery, useStorage } from '@vueuse/core';
import Icon from '~/components/atomic/Icon.vue';
import EmptyState from '~/components/layout/EmptyState.vue';
import ErrorState from '~/components/layout/ErrorState.vue';
import LogFontSizeControl from '~/components/log/LogFontSizeControl.vue';
import LogSkeleton from '~/components/log/LogSkeleton.vue';
import { useLogFontSize } from '~/components/log/useLogFontSize';
import AgentProvisioningStatus from '~/components/repo/pipeline/AgentProvisioningStatus.vue';
import LogIssueBar from '~/components/repo/pipeline/LogIssueBar.vue';
import { classifyStepLogLine, locateFailure } from '~/components/repo/pipeline/log-severity';
import PipelineStatusIcon from '~/components/repo/pipeline/PipelineStatusIcon.vue';
import { useGraphStepText } from '~/components/repo/pipeline/graph/useGraphStepText';
import { readStepLogs } from '~/components/repo/pipeline/useFailureLine';
import { usePipelineReruns } from '~/components/repo/pipeline/usePipelineReruns';
import { Alert, AlertDescription, AlertTitle } from '~/components/ui/alert';
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '~/components/ui/alert-dialog';
import { Button } from '~/components/ui/button';
import { Card, CardContent, CardHeader } from '~/components/ui/card';
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '~/components/ui/dropdown-menu';
import { Input } from '~/components/ui/input';
import {
  NumberField,
  NumberFieldContent,
  NumberFieldDecrement,
  NumberFieldIncrement,
  NumberFieldInput,
} from '~/components/ui/number-field';
import { Popover, PopoverAnchor, PopoverContent } from '~/components/ui/popover';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '~/components/ui/select';
import { Sheet, SheetContent, SheetHeader, SheetTitle } from '~/components/ui/sheet';
import { Switch } from '~/components/ui/switch';
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '~/components/ui/tooltip';
import { useActionFeedback } from '~/compositions/useActionFeedback';
import useApiClient from '~/compositions/useApiClient';
import { useDate } from '~/compositions/useDate';
import { requiredInject } from '~/compositions/useInjectProvide';
import useNotifications from '~/compositions/useNotifications';
import { useTheme } from '~/compositions/useTheme';
import { usePipelineStore } from '~/store/pipelines';
import type { Pipeline, PipelineStep, PipelineWorkflow } from '~/lib/api/types';
import { commandTrace, findSectionId, groupLogLines } from '~/lib/log-folding';
import type { LogIssueSeverity } from '~/lib/log-issues';
import { COPY_LINE_LINK_KEY, LINE_KEYS, NEXT_ISSUE_KEY, PREVIOUS_ISSUE_KEY } from '~/lib/log-issues';
import { duplicateStepNameIndexes, getWorkflowAttempts, stepForAttemptSwitch } from '~/lib/pipeline-utils';
import { stepSkipReasons } from '~/lib/step-skip-reason';
import { AnsiUp } from 'ansi_up';
import DOMPurify from 'dompurify';
import type { Config as DOMPurifyConfig } from 'dompurify';
import { decode } from 'js-base64';
import { debounce, unescape } from 'lodash';
import { computed, nextTick, onBeforeUnmount, onMounted, ref, toRef, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRoute } from 'vue-router';

const props = withDefaults(
  defineProps<{
    pipeline: Pipeline;
    stepId: number;
    previousStepId?: number | null;
    nextStepId?: number | null;
    autoFollowEnabled?: boolean;
    hideTimestamps?: boolean;
    /** The step list is on screen, so the log header needs no way between steps of its own. */
    hideStepNavigation?: boolean;
    class?: string;
  }>(),
  {
    autoFollowEnabled: false,
    hideTimestamps: false,
    hideStepNavigation: false,
    class: '',
  },
);
const emit = defineEmits<{
  (event: 'update:step-id', stepId: number | null): true;
  (event: 'update:auto-follow-enabled', value: boolean): true;
}>();
const HTML_TAG_REGEX = /<[^>]*>/g;
const URL_REGEX = /https?:\/\/\S+/g;
const SPECIAL_REGEX_CHARS = /[.*+?^${}()|[\]\\]/g;
const FOCUS_OWNERS_SELECTOR = 'input, textarea, select, [contenteditable="true"], [role="dialog"], [role="menu"]';
// A gutter mark flags every issue, so the one band in the log is the issue being looked at.
const ACTIVE_ERROR_LINE_CLASS =
  'bg-red-500/15 dark:bg-red-500/25 text-foreground [&_.ansi-bright-red-fg]:text-foreground! [&_.ansi-red-fg]:text-foreground!';
const ACTIVE_WARNING_LINE_CLASS = 'bg-amber-500/20';
// Lines of output kept above an error a step opens on, roughly three of them.
const ARRIVAL_CONTEXT_PX = 56;

interface LogLine {
  index: number;
  number: number;
  text?: string;
  time?: number;
  type: LogIssueSeverity | null;
  command?: string;
  progress?: boolean;
}

const notifications = useNotifications();
const i18n = useI18n();
const pipeline = toRef(props, 'pipeline');
const stepId = toRef(props, 'stepId');
const repo = requiredInject('repo');
const repoPermissions = requiredInject('repo-permissions');
const pipelineStore = usePipelineStore();
const apiClient = useApiClient();
const route = useRoute();
const { rerunningSteps, rerunStep } = usePipelineReruns(pipeline);
const { prettyDuration, toLocaleString } = useDate();

const loadedStepSlug = ref<string>();
const stepSlug = computed(() => `${repo?.value.owner} - ${repo?.value.name} - ${pipeline.value.id} - ${stepId.value}`);
const step = computed(() => pipeline.value && findStep(pipeline.value.workflows || [], stepId.value));
const showInGraphTo = computed(() => ({
  name: 'repo-pipeline-graph',
  query: step.value ? { step: String(step.value.pid) } : {},
}));
const currentWorkflow = computed(() => {
  if (!pipeline.value?.workflows) return null;
  return pipeline.value.workflows.find((wf) => wf.children?.some((s) => s.pid === stepId.value)) ?? null;
});
const isStepCompleted = computed(() => {
  const s = step.value;
  return s != null && s.state !== 'pending' && s.state !== 'preparing' && s.state !== 'running';
});
const exitCodeLabel = computed(() =>
  step.value?.exit_code === undefined
    ? undefined
    : i18n.t('repo.pipeline.exit_code', { exitCode: step.value.exit_code }),
);
const workflowAttempts = computed(() => {
  const wf = currentWorkflow.value;
  if (wf == null || pipeline.value?.workflows == null) return [];
  return getWorkflowAttempts(pipeline.value.workflows, wf);
});
const hasMultipleAttempts = computed(() => workflowAttempts.value.length > 1);
const isRerunningCurrentStep = computed(() => step.value !== undefined && !!rerunningSteps.value[step.value.id]);
const { skipReasonLabel } = useGraphStepText();
const skipReason = computed(() => {
  const workflow = currentWorkflow.value;
  const pid = step.value?.pid;
  if (!workflow || pid === undefined) return '';
  return skipReasonLabel(stepSkipReasons(workflow, pipeline.value.status).get(pid));
});

const stepNameSuffix = computed(() => {
  const wf = currentWorkflow.value;
  const s = step.value;
  if (wf == null || s == null) return '';
  const index = duplicateStepNameIndexes(wf.children).get(s.pid);
  return index ? ` (${index})` : '';
});

function switchToAttempt(attempt: PipelineWorkflow) {
  // Stay on the same step in the selected attempt, falling back to its first step
  const target = stepForAttemptSwitch(attempt, step.value?.name);
  if (target) {
    emit('update:step-id', target.pid);
  }
}

const stream = ref<EventSource>();
const log = ref<LogLine[]>();
const { logTextStyle } = useLogFontSize();
// Set when a failed step is opened and spent on its first batch of lines, so a
// reload of the same step does not move the reader.
let shouldOpenAtFailure = false;
// Guards the debounced flushLogs from touching detached refs after the
// component has been torn down (the timer can fire up to 500ms post-unmount).
let isUnmounted = false;
const logContainerRef = ref<HTMLElement | null>(null);
const componentRef = ref<HTMLElement | null>(null);
const logsDeleted = computed(() => pipeline.value.logs_deleted);

const loadedLogs = computed(() => !!log.value);
const hasLogLines = computed(() => (log.value?.length ?? 0) > 0);
const logLoadError = ref<unknown>();
const hasLogs = computed(
  () =>
    // we do not have logs for skipped steps
    repo?.value &&
    pipeline.value &&
    step.value &&
    step.value.state !== 'skipped' &&
    currentWorkflow.value?.state !== 'declined',
);
// A live step keeps producing output, so an empty log view is expected rather
// than a sign that there is nothing to show.
const isStepLive = computed(
  () => step.value?.state === 'preparing' || step.value?.state === 'running' || step.value?.state === 'pending',
);
// Backoff used to re-read the store while logs are still being persisted: a
// step can be reported as finished a moment before its last batch lands.
const LOG_RETRY_DELAYS_MS = [1000, 2000, 4000, 8000];
// EventSource gives up on an error status, so a live log has to reopen its own stream.
const LOG_STREAM_REOPEN_MS = 5000;
let logRetryTimer: ReturnType<typeof setTimeout> | undefined;
const isLoadingLogs = computed(() => !loadedLogs.value && !!step.value?.started && !!hasLogs.value);
const autoScroll = useStorage('crow:log-auto-scroll', false);
const downloadInProgress = ref(false);
const copyInProgress = ref(false);
const { isActive: isLogsCopied, copy, copyText } = useActionFeedback();
const logsCopied = computed(() => isLogsCopied());
const ansiUp = ref(new AnsiUp());
ansiUp.value.use_classes = true;
const logBuffer = ref<LogLine[]>([]);

// Configurable log line limit - user can adjust in settings
const logLineLimit = useStorage('crow:log-line-limit', 10000);
const logLineLimitTemp = ref(logLineLimit.value);
const hasPushPermission = computed(() => repoPermissions?.value?.push);

// Track if logs have been truncated (for warning banner)
const isTruncated = ref(false);

// Fold the output of each traced command into a collapsible section.
const foldCommands = useStorage('crow:log-fold-commands', true);
const mutedSeverities = useStorage<LogIssueSeverity[]>('crow:log-issue-severities', []);
const collapsedSections = ref(new Set<number>());
const logRows = computed(() => {
  const lines = log.value ?? [];
  if (!foldCommands.value) {
    return lines.map((line) => ({ kind: 'line' as const, line, sectionId: null }));
  }
  return groupLogLines(lines, collapsedSections.value);
});
const sectionIds = computed(() =>
  logRows.value.flatMap((row) => (row.kind === 'header' && row.foldable ? [row.id] : [])),
);
const hasSections = computed(() => sectionIds.value.length > 0);
const allSectionsCollapsed = computed(
  () => hasSections.value && sectionIds.value.every((id) => collapsedSections.value.has(id)),
);

function toggleSection(id: number) {
  const next = new Set(collapsedSections.value);
  if (!next.delete(id)) {
    next.add(id);
  }
  collapsedSections.value = next;
}

function toggleAllSections() {
  collapsedSections.value = allSectionsCollapsed.value ? new Set() : new Set(sectionIds.value);
}

/** Reveals a line that a jump target (search hit, `#L` anchor) points at. */
function revealLine(lineNumber: number) {
  if (!Number.isFinite(lineNumber) || !foldCommands.value || collapsedSections.value.size === 0) return;
  const id = findSectionId(log.value ?? [], lineNumber - 1);
  if (id === null || !collapsedSections.value.has(id)) return;
  const next = new Set(collapsedSections.value);
  next.delete(id);
  collapsedSections.value = next;
}

/**
 * Looks a line up in this log rather than in the document: the desktop and mobile
 * layouts each mount a log, so the ids exist twice and one copy is always hidden.
 */
function findLineElement(lineNumber: number): Element | null | undefined {
  return logContainerRef.value?.querySelector(`[id="L${lineNumber}"]`);
}

/** Scrolls a line into view, unfolding whatever section hides it. */
function jumpToLine(lineNumber: number, behavior: 'auto' | 'smooth' = 'smooth') {
  revealLine(lineNumber);
  nextTick(() => {
    findLineElement(lineNumber)?.scrollIntoView({ behavior, block: 'center' });
  });
}

const issueBarRef = ref<InstanceType<typeof LogIssueBar> | null>(null);
const activeIssueLine = ref<number | null>(null);

/** The line the page header quotes for this failure, so both blame the same one. */
const rootCauseLine = computed(() => {
  const state = step.value?.state;
  if (!log.value || (state !== 'failure' && state !== 'error')) return null;
  const located = locateFailure(
    log.value.filter((line) => !line.progress),
    (line) => line.type === 'error',
    (line) => unescape((line.text ?? '').replace(HTML_TAG_REGEX, '')),
  );
  return located?.cause.number ?? null;
});

const issueLines = computed(() =>
  (log.value ?? []).map((line) => (line.number === rootCauseLine.value ? { ...line, rootCause: true } : line)),
);

/**
 * Opens a failed step where the failure is: with its first error line selected near
 * the top of the view, or at the end of the log when no line was recognised, since
 * that is where a step stops.
 */
function openAtFailure() {
  const cause = rootCauseLine.value;
  if (cause !== null) {
    activeIssueLine.value = cause;
    revealLine(cause);
    nextTick(() => {
      const element = logContainerRef.value;
      const line = findLineElement(cause);
      if (element && line) {
        const offset = line.getBoundingClientRect().top - element.getBoundingClientRect().top;
        element.scrollTop += offset - ARRIVAL_CONTEXT_PX;
      }
    });
    return;
  }
  nextTick(() => {
    const element = logContainerRef.value;
    if (element) {
      element.scrollTop = element.scrollHeight;
    }
  });
}

function jumpToIssue(lineNumber: number) {
  activeIssueLine.value = lineNumber;
  jumpToLine(lineNumber);
}

const isPhone = useMediaQuery('(max-width: 47.99rem)');
// Phones default to sideways scrolling, since a wrapped log line there breaks into several rows.
// Issue lines wrap either way, so the failure stays readable without scrolling.
const wrapLines = useStorage('crow-log-wrap-lines', !isPhone.value);
// The cause's block runs to the last error close below it, so an assertion's expected and actual values wrap with it.
const CAUSE_BLOCK_REACH = 15;
const causeBlockEnd = computed(() => {
  const cause = rootCauseLine.value;
  if (cause === null) return null;
  let end = cause;
  for (const line of log.value ?? []) {
    if (line.number > cause + CAUSE_BLOCK_REACH) break;
    if (line.number > end && line.type === 'error') end = line.number;
  }
  return end;
});
function wrapsLine(line: LogLine): boolean {
  if (wrapLines.value || line.type === 'error' || line.type === 'warning') return true;
  const cause = rootCauseLine.value;
  return cause !== null && causeBlockEnd.value !== null && line.number >= cause && line.number <= causeBlockEnd.value;
}
const rootCauseText = computed(() => {
  const cause = rootCauseLine.value;
  if (cause === null) return '';
  const line = (log.value ?? []).find((entry) => entry.number === cause);
  return unescape((line?.text ?? '').replace(HTML_TAG_REGEX, '')).trim();
});
const mobileSettingsOpen = ref(false);
const settingsPopoverOpen = ref(false);
// The settings open from the overflow menu, and only once it has closed: a menu hands
// focus back to its trigger on the way out, which would dismiss them straight away.
let settingsRequested = false;

function requestSettings() {
  settingsRequested = true;
}

function handleMenuClosed(event: Event) {
  if (!settingsRequested) return;
  settingsRequested = false;
  event.preventDefault();
  if (isPhone.value) {
    mobileSettingsOpen.value = true;
  } else {
    settingsPopoverOpen.value = true;
  }
}

const atTop = ref(true);
const atBottom = ref(false);
const isScrollable = ref(false);
const isFullscreen = ref(false);

// Search state
const searchOpen = ref(false);
const searchTerm = ref('');
const currentMatchIndex = ref(0);
const searchInputRef = ref<InstanceType<typeof Input> | null>(null);
const canSearch = computed(() => hasLogLines.value);

// Search: find all matching line indices
const searchMatches = computed(() => {
  if (!searchTerm.value || searchTerm.value.length === 0) {
    return [];
  }

  const term = searchTerm.value.toLowerCase();
  const matches: { index: number; lineNumber: number }[] = [];

  // Search main logs
  if (log.value) {
    log.value.forEach((line, idx) => {
      // Strip HTML tags and check for match
      const plainText = (line.text?.replace(HTML_TAG_REGEX, '') || '').toLowerCase();
      if (plainText.includes(term)) {
        matches.push({ index: idx, lineNumber: line.number });
      }
    });
  }

  return matches;
});

// Current match for display
const currentMatch = computed(() => {
  if (searchMatches.value.length === 0) return null;
  const idx = Math.max(0, Math.min(currentMatchIndex.value, searchMatches.value.length - 1));
  return searchMatches.value[idx];
});

// Allowlist for the log HTML we render via v-html. ansi_to_html output plus our
// URL-linking step is safe by construction, but we sanitize as insurance.
const LOG_SANITIZE_CONFIG: DOMPurifyConfig = {
  ALLOWED_TAGS: ['span', 'a', 'mark'],
  ALLOWED_ATTR: ['href', 'class', 'target', 'rel', 'style'],
};

/**
 * Wrap search-term matches in <mark> elements, operating on text nodes only so
 * we never inject markup inside tags or attribute values (e.g. searching for
 * "href" or a class name). The result is sanitized before being handed to
 * v-html as defense-in-depth.
 */
function highlightSearchTerm(text: string): string {
  if (!searchTerm.value || searchTerm.value.length === 0) {
    return DOMPurify.sanitize(text, LOG_SANITIZE_CONFIG);
  }

  const template = document.createElement('template');
  template.innerHTML = text;

  const regex = new RegExp(escapeRegExp(searchTerm.value), 'gi');
  const walker = document.createTreeWalker(template.content, NodeFilter.SHOW_TEXT);
  const textNodes: Text[] = [];
  let node = walker.nextNode();
  while (node) {
    textNodes.push(node as Text);
    node = walker.nextNode();
  }

  textNodes.forEach((textNode) => {
    const value = textNode.nodeValue ?? '';
    regex.lastIndex = 0;
    if (!regex.test(value)) {
      return;
    }

    const fragment = document.createDocumentFragment();
    let lastIndex = 0;
    regex.lastIndex = 0;
    let match = regex.exec(value);
    while (match) {
      if (match.index > lastIndex) {
        fragment.appendChild(document.createTextNode(value.slice(lastIndex, match.index)));
      }
      const mark = document.createElement('mark');
      mark.className = 'bg-yellow-300 dark:bg-yellow-700 text-inherit';
      mark.textContent = match[0];
      fragment.appendChild(mark);
      lastIndex = match.index + match[0].length;
      // Guard against zero-length matches to avoid an infinite loop.
      if (match[0].length === 0) {
        regex.lastIndex += 1;
      }
      match = regex.exec(value);
    }
    if (lastIndex < value.length) {
      fragment.appendChild(document.createTextNode(value.slice(lastIndex)));
    }
    textNode.parentNode?.replaceChild(fragment, textNode);
  });

  return DOMPurify.sanitize(template.innerHTML, LOG_SANITIZE_CONFIG);
}

// Helper to escape special regex characters
function escapeRegExp(string: string): string {
  return string.replace(SPECIAL_REGEX_CHARS, '\\$&');
}

// Check if a log line is the current search match
function isCurrentSearchMatch(line: LogLine): boolean {
  return currentMatch.value?.lineNumber === line.number;
}

const logTheme = useStorage('crow:log-theme', 'auto');
const { themeVariablesFor } = useTheme();
const logThemeClass = computed(() => {
  const theme = logTheme.value;
  if (theme === 'light') {
    return 'log-theme-light';
  }
  if (theme === 'dark') {
    return 'log-theme-dark';
  }
  // 'auto' - no additional class, follows the app's color mode
  return '';
});
// The log card carries the palette of the theme chosen for its mode, so it can differ from the page around it
const logThemeStyle = computed(() => {
  const theme = logTheme.value;
  if (theme === 'light' || theme === 'dark') {
    return themeVariablesFor(theme);
  }
  return undefined;
});

const logThemeOptions = computed(() => [
  { value: 'auto', text: i18n.t('user.settings.general.log_theme_system') },
  { value: 'light', text: i18n.t('user.settings.general.log_theme_light') },
  { value: 'dark', text: i18n.t('user.settings.general.log_theme_dark') },
]);

const pipelineSplitRatio = useStorage('crow:pipeline-sidebar-size', 30);
const pipelineSplitRatioTemp = ref(pipelineSplitRatio.value);
// Watch for popover opening to sync temp values
watch(settingsPopoverOpen, (isOpen) => {
  if (isOpen) {
    // When opening, sync temp values from storage
    pipelineSplitRatioTemp.value = pipelineSplitRatio.value;
    logLineLimitTemp.value = logLineLimit.value;
  } else {
    // When closing, save temp values to storage
    pipelineSplitRatio.value = pipelineSplitRatioTemp.value;
    logLineLimit.value = logLineLimitTemp.value;
  }
});

function isSelected(line: LogLine): boolean {
  return route.hash === `#L${line.number}`;
}

function isHighlighted(line: LogLine, severity: LogIssueSeverity): boolean {
  const type = line.number === rootCauseLine.value ? 'error' : line.type;
  return type === severity && !mutedSeverities.value.includes(severity);
}

function lineSeverityClass(line: LogLine): string {
  if (line.number !== activeIssueLine.value) return '';
  if (isHighlighted(line, 'error')) return ACTIVE_ERROR_LINE_CLASS;
  if (isHighlighted(line, 'warning')) return ACTIVE_WARNING_LINE_CLASS;
  return '';
}

function lineGutterClass(line: LogLine): string {
  if (isHighlighted(line, 'error')) return 'border-l-2 border-status-failure text-foreground!';
  if (isHighlighted(line, 'warning')) return 'border-l-2 border-status-warning text-foreground!';
  return '';
}

function formatTime(time?: number): string {
  return time === undefined ? '' : prettyDuration(time * 1000);
}

function formatAbsoluteTime(time?: number): string {
  const started = step.value?.started;
  if (time === undefined || started === undefined) return '';
  return toLocaleString(new Date((started + time) * 1000));
}

function processText(text: string): string {
  let txt = ansiUp.value.ansi_to_html(`${text}\n`);
  txt = txt.replace(
    URL_REGEX,
    (url) => `<a href="${url}" target="_blank" rel="noopener noreferrer" class="underline">${url}</a>`,
  );
  return txt;
}

function writeLog(line: Partial<LogLine> & { logType?: number }) {
  // Map backend LogEntryType to frontend type
  // 0 = stdout (null), 1 = stderr, 2 = exit code, 3 = metadata, 4 = progress
  const isStderr = line.logType === 1;
  const isProgress = line.logType === 4;
  // The API delivers each line base64 encoded, so anything that inspects the
  // text — classification, command tracing, ANSI conversion — needs it decoded.
  const text = decode(line.text ?? '');

  // Use content-based classification instead of just stderr detection. Preparation
  // milestones come from the agent rather than the step's command, so the content
  // heuristics must not apply to them: an image reference like `acme/error-parser`
  // would otherwise light the milestone up as a step error.
  const type = isProgress ? null : classifyStepLogLine(text, isStderr);

  logBuffer.value.push({
    index: line.index ?? 0,
    number: (line.index ?? 0) + 1,
    text: processText(text),
    time: line.time ?? 0,
    type,
    command: commandTrace(text, isStderr),
    progress: isProgress,
  });
}

function getScrollableElement(): HTMLElement | null {
  const element = logContainerRef.value;
  if (!element) return null;

  // Check if log container is scrollable (has overflow)
  if (element.scrollHeight > element.clientHeight) {
    return element;
  }

  // On mobile, the scroll might be on a parent ScrollArea viewport
  // Find the closest scrollable parent
  let parent = element.parentElement;
  while (parent) {
    const style = getComputedStyle(parent);
    const overflowY = style.overflowY;
    if ((overflowY === 'auto' || overflowY === 'scroll') && parent.scrollHeight > parent.clientHeight) {
      return parent;
    }
    // Check for data-radix-scroll-area-viewport (ScrollArea's viewport)
    if (parent.hasAttribute('data-radix-scroll-area-viewport')) {
      return parent;
    }
    parent = parent.parentElement;
  }

  // Fallback to document scrolling element
  return (document.scrollingElement as HTMLElement) || document.documentElement;
}

function scrollToBottom() {
  nextTick(() => {
    const element = getScrollableElement();
    if (element) {
      element.scrollTo({ top: element.scrollHeight, behavior: 'smooth' });
    }
  });
}

/**
 * Keeps a following reader at the end of the log as lines arrive. This jumps
 * instead of animating: a smooth scroll still in flight when the next batch
 * lands leaves WebKit painting the old last row on top of the new one.
 */
function followToBottom() {
  nextTick(() => {
    const element = getScrollableElement();
    if (element) {
      element.scrollTop = element.scrollHeight;
    }
  });
}

function scrollToTop() {
  nextTick(() => {
    const element = getScrollableElement();
    if (element) {
      element.scrollTo({ top: 0, behavior: 'smooth' });
    }
  });
}

const flushLogs = debounce((scroll: boolean) => {
  // A pending debounce can still fire after unmount; bail out so we don't
  // mutate detached refs or touch a torn-down DOM.
  if (isUnmounted) {
    return;
  }
  const limit = logLineLimit.value;

  // Track pre-truncation total for accurate detection
  const preTruncationTotal = logBuffer.value.length + (log.value?.length ?? 0);

  let buffer = logBuffer.value.slice(-limit);
  logBuffer.value = [];

  if (buffer.length === 0) {
    if (!log.value) {
      log.value = [];
    }
    return;
  }

  // append old logs lines
  if (buffer.length < limit && log.value) {
    buffer = [...log.value.slice(-(limit - buffer.length)), ...buffer];
  }

  // deduplicate lines by index: an SSE reconnect can replay already-seen
  // lines, and duplicate keys make Vue mis-patch a row's grid cells, shifting
  // the whole log layout. Keep the last occurrence of each index.
  const seenIndex = new Map<number, number>();
  buffer.forEach((line, i) => seenIndex.set(line.index, i));
  buffer = buffer.filter((line, i) => seenIndex.get(line.index) === i);

  // deduplicate repeating times
  buffer = buffer.reduce(
    (acc, line) => ({
      lastTime: line.time ?? 0,
      lines: [
        ...acc.lines,
        {
          ...line,
          time: acc.lastTime === line.time ? undefined : line.time,
        },
      ],
    }),
    { lastTime: -1, lines: [] as LogLine[] },
  ).lines;

  // Set truncation flag if we had more lines than the limit allows
  // This means some lines were discarded during truncation
  if (preTruncationTotal > limit) {
    isTruncated.value = true;
  }

  log.value = buffer;

  const openingAtFailure = shouldOpenAtFailure;
  shouldOpenAtFailure = false;

  if (route.hash.length > 0) {
    const lineNumber = Number(route.hash.substring(2));
    revealLine(lineNumber);
    nextTick(() => findLineElement(lineNumber)?.scrollIntoView());
  } else if (scroll && autoScroll.value) {
    followToBottom();
  } else if (openingAtFailure) {
    openAtFailure();
  }
}, 500);

async function download() {
  if (!repo?.value || !pipeline.value || !step.value) {
    throw new Error('The repository, pipeline or step was undefined');
  }
  let logs;
  try {
    downloadInProgress.value = true;
    logs = await apiClient.getLogs(repo.value.id, pipeline.value.number, step.value.id, { silent: true });
  } catch {
    notifications.notify({
      title: i18n.t('notify_title_error'),
      text: i18n.t('repo.pipeline.log_download_error'),
      type: 'error',
    });
    return;
  } finally {
    downloadInProgress.value = false;
  }
  const fileURL = window.URL.createObjectURL(
    new Blob([logs.map((line) => decode(line.data ?? '')).join('\n')], {
      type: 'text/plain',
    }),
  );
  const fileLink = document.createElement('a');

  fileLink.href = fileURL;
  fileLink.setAttribute(
    'download',
    `${repo.value.owner}-${repo.value.name}-${pipeline.value.number}-${step.value.name}.log`,
  );
  document.body.appendChild(fileLink);

  fileLink.click();
  document.body.removeChild(fileLink);
  window.URL.revokeObjectURL(fileURL);
}

async function copyLogs() {
  if (!repo?.value || !pipeline.value || !step.value) {
    throw new Error('The repository, pipeline or step was undefined');
  }

  try {
    copyInProgress.value = true;
    const logs = await apiClient.getLogs(repo.value.id, pipeline.value.number, step.value.id, { silent: true });
    await copy(logs.map((line) => decode(line.data ?? '')).join('\n'));
  } catch {
    notifications.notify({
      title: i18n.t('notify_title_error'),
      text: i18n.t('repo.pipeline.log_copy_error'),
      type: 'error',
    });
  } finally {
    copyInProgress.value = false;
  }
}

function clearLogRetry() {
  if (logRetryTimer) {
    clearTimeout(logRetryTimer);
    logRetryTimer = undefined;
  }
}

/** True once at least one line is known, either rendered or still buffered. */
function hasReceivedLines(): boolean {
  return (log.value?.length ?? 0) > 0 || logBuffer.value.length > 0;
}

/** Read the persisted logs of the current step and return how many lines were found. */
async function fetchPersistedLogs(): Promise<number> {
  if (!repo?.value || !pipeline.value || !step.value) {
    return 0;
  }
  const logs = await readStepLogs(apiClient, repo.value.id, pipeline.value.number, step.value.id);
  logs?.forEach((line) => writeLog({ index: line.line, text: line.data, time: line.time, logType: line.type }));
  flushLogs(false);
  return logs?.length ?? 0;
}

/**
 * Re-read the store while the view is still empty. Logs are persisted
 * asynchronously, so opening a step right after it started (or right after it
 * finished) can hit a window where the store is still empty and the in-memory
 * stream has nothing to replay yet. Instead of claiming there are no logs we
 * retry with a backoff, so logs that land late replace the empty state.
 */
function scheduleLogRetry(slug: string, attempt = 0, lastError?: unknown) {
  const delay = LOG_RETRY_DELAYS_MS[attempt];
  if (delay === undefined) {
    logLoadError.value = lastError;
    return;
  }

  logRetryTimer = setTimeout(async () => {
    logRetryTimer = undefined;
    // Bail out if we were torn down, switched steps, or logs arrived meanwhile.
    if (isUnmounted || loadedStepSlug.value !== slug || hasReceivedLines()) {
      return;
    }

    let failure: unknown;
    try {
      if (await fetchPersistedLogs()) {
        return;
      }
    } catch (error) {
      // Keep retrying, the store may still be catching up with a live step.
      failure = error;
    }

    scheduleLogRetry(slug, attempt + 1, failure);
  }, delay);
}

// The server ends the stream with an "eof" error event once the step's log is
// complete. The step state on the page may still read as running when its
// last update was missed, so read the pipeline again: the step watch then
// loads the stored log. A step that still runs gets its stream back.
function refreshOnStreamEnd(source: EventSource, slug: string) {
  source.addEventListener('error', (event) => {
    if (!(event instanceof MessageEvent) || event.data !== 'eof' || stream.value !== source) return;
    source.close();
    clearLogRetry();
    const pipelineNumber = pipeline.value.number;
    void pipelineStore
      .loadPipeline(repo.value.id, pipelineNumber, { silent: true })
      .catch(() => undefined)
      .finally(() => {
        if (isUnmounted || loadedStepSlug.value !== slug || stream.value !== source || !isStepLive.value) return;
        logRetryTimer = setTimeout(() => {
          logRetryTimer = undefined;
          if (!isUnmounted && loadedStepSlug.value === slug && stream.value === source && isStepLive.value) {
            void loadLogs(true);
          }
        }, LOG_STREAM_REOPEN_MS);
      });
  });
}

function reopenStreamWhenClosed(source: EventSource, slug: string) {
  source.addEventListener('error', () => {
    if (source.readyState !== EventSource.CLOSED || stream.value !== source) return;
    clearLogRetry();
    logRetryTimer = setTimeout(() => {
      logRetryTimer = undefined;
      if (!isUnmounted && loadedStepSlug.value === slug && stream.value === source && isStepLive.value) {
        void loadLogs(true);
      }
    }, LOG_STREAM_REOPEN_MS);
  });
}

async function loadLogs(force = false) {
  const isSameStep = loadedStepSlug.value === stepSlug.value;
  if (isSameStep && !force) {
    return;
  }

  clearLogRetry();
  logLoadError.value = undefined;
  // Keep what we already have when reloading the same step (e.g. after it
  // finished) so the view does not flash back to a loading state.
  if (!isSameStep) {
    log.value = undefined;
    collapsedSections.value = new Set();
    activeIssueLine.value = null;
    shouldOpenAtFailure = step.value?.state === 'failure' || step.value?.state === 'error';
  }
  logBuffer.value = [];
  isTruncated.value = false; // Reset truncation state for new logs
  ansiUp.value = new AnsiUp();
  ansiUp.value.use_classes = true;

  stream.value?.close();
  stream.value = undefined;

  if (!hasLogs.value || !step.value) {
    loadedStepSlug.value = undefined;
    return;
  }

  loadedStepSlug.value = stepSlug.value;
  const slug = stepSlug.value;

  if (step.value.state !== 'preparing' && step.value.state !== 'running' && step.value.state !== 'pending') {
    let lines = 0;
    try {
      lines = await fetchPersistedLogs();
    } catch (error) {
      if (loadedStepSlug.value === slug) {
        logLoadError.value = error;
      }
      return;
    }
    if (lines === 0 && !hasReceivedLines()) {
      scheduleLogRetry(slug);
    }
  } else {
    stream.value = apiClient.streamLogs(repo.value.id, pipeline.value.number, step.value.id, (line) => {
      clearLogRetry();
      writeLog({ index: line.line, text: line.data, time: line.time, logType: line.type });
      flushLogs(true);
    });
    reopenStreamWhenClosed(stream.value, slug);
    refreshOnStreamEnd(stream.value, slug);
    // The stream only replays what the server still holds in memory, which is
    // empty after a server restart. Fall back to the store if it stays quiet.
    if (step.value.started) {
      scheduleLogRetry(slug);
    }
  }
}

function retryLogs() {
  return loadLogs(true);
}

const showDeleteLogsDialog = ref(false);

async function confirmDeleteLogs() {
  if (!repo?.value || !pipeline.value || !step.value) {
    throw new Error('The repository, pipeline or step was undefined');
  }

  try {
    await apiClient.deleteLogs(repo.value.id, pipeline.value.number, step.value.id);
    log.value = [];
  } catch {
    notifications.notify({
      title: i18n.t('notify_title_error'),
      text: i18n.t('repo.pipeline.log_delete_error'),
      type: 'error',
    });
  } finally {
    showDeleteLogsDialog.value = false;
  }
}

function findStep(workflows: PipelineWorkflow[], pid: number): PipelineStep | undefined {
  return workflows.reduce(
    (prev, workflow) => {
      const result = workflow.children.reduce(
        (prevChild, step) => {
          if (step.pid === pid) {
            return step;
          }

          return prevChild;
        },
        undefined as PipelineStep | undefined,
      );
      if (result) {
        return result;
      }

      return prev;
    },
    undefined as PipelineStep | undefined,
  );
}

function updateScrollState() {
  const el = logContainerRef.value;
  if (!el) {
    return;
  }
  isScrollable.value = el.scrollHeight > el.clientHeight;
  atTop.value = el.scrollTop === 0;
  atBottom.value = el.scrollTop + el.clientHeight >= el.scrollHeight - 5; // more forgiving for rounding
}

// Debounced scroll handler for better performance
const debouncedUpdateScrollState = debounce(updateScrollState, 50);

onMounted(() => {
  nextTick(() => {
    const el = logContainerRef.value;
    if (el) {
      // Use passive listener to improve scroll performance
      el.addEventListener('scroll', debouncedUpdateScrollState, { passive: true });
      updateScrollState();
    }
  });
});

watch(log, () => {
  nextTick(() => {
    updateScrollState();
    setTimeout(updateScrollState, 50); // ensure update after rendering
  });
});

onBeforeUnmount(() => {
  const el = logContainerRef.value;
  if (el) {
    el.removeEventListener('scroll', debouncedUpdateScrollState);
  }
});

// The desktop and mobile layouts each mount a log, and only one of them has a box.
function isOnScreen(): boolean {
  return (componentRef.value?.getClientRects().length ?? 0) > 0;
}

/** Keys meant for a field or an open dialog must not drive the log behind it. */
function isElsewhereFocused(event: KeyboardEvent): boolean {
  return event.target instanceof Element && event.target.closest(FOCUS_OWNERS_SELECTOR) !== null;
}

function isInDialog(event: KeyboardEvent): boolean {
  return event.target instanceof Element && event.target.closest('[role="dialog"]') !== null;
}

function hasCommandModifier(event: KeyboardEvent): boolean {
  if (event.getModifierState?.('AltGraph')) return false;
  return event.metaKey || event.ctrlKey || event.altKey;
}

// Handle keyboard shortcuts
function handleKeydown(event: KeyboardEvent) {
  if (!isOnScreen()) return;

  // Ctrl/Cmd+F searches the log whenever it is on screen and has lines to search.
  if ((event.metaKey || event.ctrlKey) && event.key === 'f') {
    if (!canSearch.value || isInDialog(event)) return;
    event.preventDefault();
    openSearch();
    return;
  }

  // ESC to close search or exit fullscreen
  if (event.key === 'Escape') {
    if (searchOpen.value) {
      closeSearch();
      return;
    }
    if (isFullscreen.value) {
      isFullscreen.value = false;
      return;
    }
  }

  if ((event.key === NEXT_ISSUE_KEY || event.key === PREVIOUS_ISSUE_KEY) && !hasCommandModifier(event)) {
    if (isElsewhereFocused(event)) return;
    event.preventDefault();
    if (event.key === NEXT_ISSUE_KEY) {
      issueBarRef.value?.goToNextIssue();
    } else {
      issueBarRef.value?.goToPreviousIssue();
    }
  }
}

function firstVisibleRow(): Element | undefined {
  const element = logContainerRef.value;
  const top = element?.getBoundingClientRect().top ?? 0;
  const rows = [...(element?.querySelectorAll('[data-log-row]') ?? [])];
  return rows.find((row) => row.getBoundingClientRect().bottom > top) ?? rows[0];
}

let rovingLine: HTMLElement | null = null;

// Set directly: a reactive tabindex would render every row of the log for each key press.
function focusLine(row: Element | null | undefined) {
  const line = row?.querySelector<HTMLElement>('[data-log-line]');
  if (!line) return;
  rovingLine?.setAttribute('tabindex', '-1');
  line.setAttribute('tabindex', '0');
  rovingLine = line;
  line.focus({ preventScroll: true });
  line.scrollIntoView({ block: 'nearest' });
}

async function copyLineLink(line: HTMLAnchorElement) {
  if (await copyText(line.href)) {
    notifications.notify({
      title: i18n.t('repo.pipeline.line_link_copied', { line: line.id.slice(1) }),
      type: 'success',
    });
  }
}

function handleLineKeydown(event: KeyboardEvent) {
  if (hasCommandModifier(event)) return;
  const focused = event.target instanceof HTMLElement ? event.target : null;
  const line = focused?.closest<HTMLAnchorElement>('[data-log-line]');
  const direction = LINE_KEYS[event.key];

  if (event.key === COPY_LINE_LINK_KEY && line) {
    event.preventDefault();
    void copyLineLink(line);
  } else if (direction && (line || !event.key.startsWith('Arrow'))) {
    event.preventDefault();
    const row = focused?.closest('[data-log-row]');
    if (!row) focusLine(firstVisibleRow());
    else focusLine(direction === 1 ? row.nextElementSibling : row.previousElementSibling);
  }
}

function handleSearchKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape') {
    closeSearch();
  } else if (event.key === 'Enter') {
    event.preventDefault();
    if (event.shiftKey) {
      goToPreviousMatch();
    } else {
      goToNextMatch();
    }
  }
}

// Search functions
function openSearch() {
  searchOpen.value = true;
  nextTick(() => {
    const input = searchInputRef.value?.$el as HTMLInputElement | undefined;
    input?.focus();
    input?.select();
  });
}

function closeSearch() {
  searchOpen.value = false;
  searchTerm.value = '';
  currentMatchIndex.value = 0;
  componentRef.value?.focus();
}

function goToNextMatch() {
  if (searchMatches.value.length === 0) return;
  currentMatchIndex.value = (currentMatchIndex.value + 1) % searchMatches.value.length;
  scrollToCurrentMatch();
}

function goToPreviousMatch() {
  if (searchMatches.value.length === 0) return;
  currentMatchIndex.value = (currentMatchIndex.value - 1 + searchMatches.value.length) % searchMatches.value.length;
  scrollToCurrentMatch();
}

function scrollToCurrentMatch() {
  const match = currentMatch.value;
  if (!match) return;

  jumpToLine(match.lineNumber);
}

onMounted(async () => {
  await loadLogs();
  window.addEventListener('keydown', handleKeydown);
});

onBeforeUnmount(() => {
  isUnmounted = true;
  // Cancel pending debounced work so it can't fire against detached refs.
  flushLogs.cancel();
  debouncedUpdateScrollState.cancel();
  clearLogRetry();
  stream.value?.close();
  window.removeEventListener('keydown', handleKeydown);
});

watch(stepSlug, async () => {
  await loadLogs();
});

watch(step, async (newStep, oldStep) => {
  if (oldStep?.name === newStep?.name) {
    if (oldStep?.finished !== newStep?.finished && autoScroll.value) {
      followToBottom();
    }

    if (oldStep?.state !== newStep?.state) {
      // Force a reload: the step slug does not change with the state, and a
      // step that just finished needs its logs read back from the store since
      // the stream is closed at that point.
      await loadLogs(true);
    }
  }
});

defineExpose({ logContainer: logContainerRef });
</script>
