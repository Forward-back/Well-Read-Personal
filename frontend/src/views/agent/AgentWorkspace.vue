<template>
  <div
    class="agent-page"
    :class="{
      'is-single-pane': editorCollapsed || chatCollapsed,
      'is-editor-collapsed': editorCollapsed,
      'is-chat-collapsed': chatCollapsed,
      'is-resizing': resizing,
    }"
  >
    <PageTopbar :title="$t('agentWorkspace.title')">
      <template #title>
        <MagicBlurFade :text="$t('agentWorkspace.title')" :duration="0.25" :offset="6" />
      </template>
      <template #actions>
        <t-tooltip :content="editorCollapsed ? $t('agentWorkspace.expandEditor') : $t('agentWorkspace.collapseEditor')" placement="bottom">
          <button
            type="button"
            class="agent-bar-btn"
            :class="{ 'is-on': !editorCollapsed }"
            :aria-pressed="!editorCollapsed"
            :aria-label="$t('agentWorkspace.editorToggle')"
            @click="editorCollapsed = !editorCollapsed"
          >
            <LayoutIcon />
          </button>
        </t-tooltip>
        <t-tooltip :content="chatCollapsed ? $t('agentWorkspace.expand') : $t('agentWorkspace.collapse')" placement="bottom">
          <button
            type="button"
            class="agent-bar-btn"
            :class="{ 'is-on': !chatCollapsed }"
            :aria-pressed="!chatCollapsed"
            :aria-label="$t('agentWorkspace.chatToggle')"
            @click="chatCollapsed = !chatCollapsed"
          >
            <ChatIcon />
          </button>
        </t-tooltip>
      </template>
    </PageTopbar>

    <div ref="workbenchRef" class="agent-workbench" :style="workbenchStyle">
      <aside ref="treeRef" class="agent-pane agent-tree" :aria-label="$t('agentWorkspace.treeAria')">
        <div class="agent-tree__docs">
        <div class="agent-tree__head">
          <input
            v-model="docSearch"
            type="search"
            class="agent-tree__search"
            :placeholder="$t('agentWorkspace.searchDocs')"
            :aria-label="$t('agentWorkspace.searchDocs')"
          />
        </div>

        <template v-for="row in treeRows" :key="row.key">
            <button
              v-if="row.kind !== 'doc'"
              type="button"
              class="agent-tree__row"
              :class="{ 'is-folder': row.kind === 'folder', 'is-kb': row.kind === 'kb' }"
              :style="{ paddingLeft: `${8 + row.depth * 14}px` }"
              @click="row.kind === 'kb' && row.hasChildren ? toggleKb(row.key) : row.kind === 'folder' && row.hasChildren ? toggleFolder(row.key) : undefined"
            >
              <span class="agent-tree__caret" aria-hidden="true">
                <ChevronDownIcon v-if="row.expanded" />
                <ChevronRightIcon v-else-if="row.hasChildren" />
              </span>
              <FolderIcon class="agent-tree__icon" />
              <span>{{ row.label }}</span>
              <em v-if="row.count !== undefined">{{ row.count }}</em>
            </button>
            <button
              v-else
              type="button"
              class="agent-tree__row is-child"
              :class="{ 'is-active': row.doc?.id === currentDocId }"
              :style="{ paddingLeft: `${24 + row.depth * 14}px` }"
              @click="row.doc && selectDoc(row.doc.id)"
            >
              <span class="agent-tree__caret" />
              <FileIcon class="agent-tree__icon" />
              <span>{{ row.label }}</span>
              <i
                v-if="row.doc?.syncStatus === 'pending'"
                class="agent-tree__dot"
                :title="$t('agentWorkspace.syncPending')"
              />
            </button>
        </template>
        <div v-if="!treeRows.length" class="agent-tree__empty">
          <p>{{ $t('agentWorkspace.documentsEmpty') }}</p>
          <button v-if="!knowledgeBases.length" type="button" class="agent-btn is-primary" @click="openWorkspaceDialog()">
            {{ $t('agentWorkspace.newWorkspace') }}
          </button>
        </div>
        </div>

        <div
          class="agent-tree__split"
          role="separator"
          aria-orientation="horizontal"
          :aria-label="$t('agentWorkspace.resizeTreeSplit')"
          tabindex="0"
          @pointerdown="startWorkspaceResize"
          @keydown="onWorkspaceResizeKeydown"
        />

        <section class="agent-workspaces" :aria-label="$t('agentWorkspace.workspaces')">
          <div class="agent-workspaces__head">
            <span>{{ $t('agentWorkspace.workspaces') }}</span>
            <button type="button" class="agent-icon-btn" :aria-label="$t('agentWorkspace.newWorkspace')" @click="openWorkspaceDialog()">
              <AddIcon />
            </button>
          </div>
          <div v-if="!workspaces.length" class="agent-workspaces__empty">
            <p class="agent-hint">{{ $t('agentWorkspace.noWorkspaces') }}</p>
            <button type="button" class="agent-btn is-primary" @click="openWorkspaceDialog()">
              {{ $t('agentWorkspace.newWorkspace') }}
            </button>
          </div>
          <div v-for="ws in workspaces" :key="ws.id" class="agent-workspace">
            <div class="agent-workspace__row" :class="{ 'is-active': ws.id === highlightedWorkspaceId }">
              <button type="button" class="agent-workspace__main" @click="toggleWorkspace(ws.id)">
                <ChevronDownIcon v-if="expandedWorkspaces.includes(ws.id)" class="agent-tree__caret" />
                <ChevronRightIcon v-else class="agent-tree__caret" />
                <span class="agent-workspace__title">{{ ws.title }}</span>
                <em>{{ ws.session_count }}</em>
              </button>
              <button type="button" class="agent-icon-btn" :aria-label="$t('agentWorkspace.editWorkspace')" @click.stop="openWorkspaceDialog(ws)">
                <EditIcon />
              </button>
              <button type="button" class="agent-icon-btn is-danger" :aria-label="$t('agentWorkspace.deleteWorkspace')" @click.stop="removeWorkspace(ws)">
                <DeleteIcon />
              </button>
            </div>
            <template v-if="expandedWorkspaces.includes(ws.id)">
              <div
                v-for="session in workspaceSessions[ws.id] || []"
                :key="session.id"
                class="agent-session-item"
                :class="{ 'is-active': session.id === activeSession?.id, 'is-pinned': session.is_pinned }"
                @contextmenu.prevent="openSessionMenu($event, session)"
              >
                <button type="button" class="agent-session-item__main" @click="requestSelectSession(session)">
                  <span class="agent-session-item__title">{{ session.title || $t('agentWorkspace.untitledSession') }}</span>
                </button>
                <PinIcon v-if="session.is_pinned" class="agent-session-item__pin" />
                <button
                  type="button"
                  class="agent-icon-btn agent-session-item__more"
                  :aria-label="$t('agentWorkspace.moreActions')"
                  :title="$t('agentWorkspace.moreActions')"
                  @click.stop="openSessionMenu($event, session)"
                >
                  <t-icon name="ellipsis" size="15px" />
                </button>
              </div>
            </template>
          </div>
        </section>
      </aside>

      <div
        v-if="!editorCollapsed || !chatCollapsed"
        class="agent-divider agent-divider--tree"
        role="separator"
        aria-orientation="vertical"
        :aria-label="$t('agentWorkspace.resizeTreeDivider')"
        :aria-valuemin="MIN_TREE_WIDTH"
        :aria-valuemax="Math.round(maxTreeWidth)"
        :aria-valuenow="Math.round(treeWidth)"
        tabindex="0"
        @pointerdown="startTreeDrag"
        @keydown="onTreeDividerKeydown"
        @dblclick="resetTreeWidth"
      />

      <section v-show="!editorCollapsed" class="agent-pane agent-editor" :aria-label="$t('agentWorkspace.editorAria')">
        <div class="agent-tabs">
          <div ref="tabsScrollRef" class="agent-tabs__scroll" @wheel="onTabsWheel">
            <div
              v-for="tab in docTabs"
              :key="tab.id"
              class="agent-tab"
              :class="{ 'is-active': tab.id === currentDocId }"
              role="tab"
              :aria-selected="tab.id === currentDocId"
              tabindex="0"
              :title="tab.title"
              @click="activateTab(tab.id)"
              @keydown.enter.prevent="activateTab(tab.id)"
            >
              <FileIcon />
              <span class="agent-tab__label">{{ tab.title }}</span>
              <i v-if="tab.dirty || (tab.id === currentDocId && syncStatus === 'pending')" class="agent-tab__dirty" />
              <button
                type="button"
                class="agent-tab__close"
                :aria-label="$t('common.close')"
                @click.stop="closeTab(tab.id)"
              >✕</button>
            </div>
            <div
              v-if="activePlan"
              class="agent-tab is-plan"
              :class="{ 'is-active': planTabActive }"
              role="tab"
              :aria-selected="planTabActive"
              tabindex="0"
              :title="activePlan.title"
              @click="openPlanTab()"
              @keydown.enter.prevent="openPlanTab()"
            >
              <GitBranchIcon />
              <span class="agent-tab__label">{{ $t('agentWorkspace.planTab') }}</span>
              <button
                type="button"
                class="agent-tab__close"
                :aria-label="$t('common.close')"
                @click.stop="planTabActive = false"
              >✕</button>
            </div>
          </div>
          <span class="agent-tabs__spacer" />
          <button
            v-if="currentDocId"
            type="button"
            class="agent-text-btn agent-submit-btn"
            :disabled="!hasDraftChanges || draftSaveState === 'saving'"
            @click="submitDraft"
          >
            {{ $t('agentWorkspace.submitDraft') }}
          </button>
          <t-tooltip :content="$t('agentWorkspace.versions')" placement="bottom">
            <button type="button" class="agent-icon-btn" :aria-label="$t('agentWorkspace.versions')" @click="openVersionsDialog">
              <GitBranchIcon />
            </button>
          </t-tooltip>
        </div>
        <div v-if="(draftLocked || draftConflict) && !mergeMode" class="agent-draft-banner">
          <span>{{ $t('agentWorkspace.draftLockedBanner', { version: draftLatestLabel || currentDoc?.version?.version_label || '' }) }}</span>
          <button type="button" class="agent-text-btn" @click="activateDraftMerge">{{ $t('agentWorkspace.draftViewDiff') }}</button>
          <button type="button" class="agent-text-btn is-danger" @click="discardDraftConflict">{{ $t('agentWorkspace.draftDiscard') }}</button>
        </div>
        <div v-if="previewDiff" class="agent-diff-pane">
          <div class="agent-diff-pane__head">
            <strong>{{ $t('agentWorkspace.diffPreviewTitle') }}</strong>
            <span class="agent-diff-pane__title">{{ previewDiff.title }}</span>
            <span
              class="agent-diff-pane__close"
              role="button"
              :aria-label="$t('common.close')"
              @click="previewDiff = null"
            >✕</span>
          </div>
          <LineDiffView :lines="previewDiff.lines" class="agent-diff-pane__body" :show-stats="true" />
        </div>
        <div v-if="mergeMode" class="agent-merge-pane">
          <div class="agent-merge-pane__head">
            <strong>{{ $t('agentWorkspace.draftMergeTitle') }}</strong>
            <span class="agent-hint">{{ $t('agentWorkspace.draftMergeHint') }}</span>
            <div class="agent-merge-pane__actions">
              <button type="button" class="agent-text-btn" :disabled="mergeSaving" @click="submitMergedDraft">
                {{ $t('agentWorkspace.draftMergeSubmit') }}
              </button>
              <button type="button" class="agent-text-btn" :disabled="mergeSaving || streaming || !activeSession" @click="askGazeMerge">
                {{ $t('agentWorkspace.draftMergeGaze') }}
              </button>
              <button type="button" class="agent-text-btn is-danger" :disabled="mergeSaving" @click="discardDraftConflict">
                {{ $t('agentWorkspace.draftDiscard') }}
              </button>
              <button type="button" class="agent-text-btn" @click="mergeMode = false">{{ $t('agentWorkspace.draftLater') }}</button>
            </div>
          </div>
          <div class="agent-merge-pane__body">
            <div class="agent-merge-pane__left">
              <div class="agent-merge-pane__col-title">{{ $t('agentWorkspace.draftColumn') }}</div>
              <LineDiffView :lines="draftConflictDiff" class="agent-merge-pane__diff" :show-stats="true" />
            </div>
            <div class="agent-merge-pane__right">
              <div class="agent-merge-pane__col-title">{{ $t('agentWorkspace.latestColumn') }}</div>
              <MarkdownEditorAsync
                class="agent-merge-pane__editor"
                :model-value="editorContent"
                :knowledge-base-id="currentDoc?.knowledge_id === currentDocId ? currentDoc?.knowledge_base_id : undefined"
                allow-images
                default-mode="edit"
                :show-outline="false"
                :save-state="draftSaveState"
                @update:model-value="onEditorChange"
              />
            </div>
          </div>
        </div>
        <div v-else-if="planTabActive && activePlan" class="agent-plan-pane">
          <div class="agent-plan-pane__head">
            <div class="agent-plan-pane__title">
              <strong>{{ activePlan.title }}</strong>
              <span class="agent-state" :class="{ 'is-done': activePlan.status === 'executed', 'is-warn': ['rejected', 'failed'].includes(activePlan.status) }">
                {{ planStatusLabel(activePlan.status) }}
              </span>
              <span class="agent-plan-pane__rev">v{{ activePlan.revision }}</span>
              <span class="agent-plan-pane__progress">{{ planDoneCount }}/{{ activePlan.steps.length }}</span>
            </div>
            <div class="agent-plan-pane__actions">
              <template v-if="activePlan.status === 'draft'">
                <button type="button" class="agent-text-btn" :disabled="planSaving" @click="savePlanVersion">
                  {{ $t('agentWorkspace.planSaveVersion') }}
                </button>
                <button type="button" class="agent-text-btn" @click="requestPlanRevision">
                  {{ $t('agentWorkspace.planRequestRevision') }}
                </button>
                <button type="button" class="agent-btn is-primary" :disabled="planSaving" @click="requestPlanApproval">
                  {{ $t('agentWorkspace.planApprove') }}
                </button>
                <button type="button" class="agent-text-btn is-danger" @click="rejectPlan">
                  {{ $t('agentWorkspace.planReject') }}
                </button>
              </template>
              <button
                v-else-if="['approved', 'paused', 'executing'].includes(activePlan.status)"
                type="button"
                class="agent-btn is-primary"
                :disabled="streaming"
                @click="continuePlan"
              >
                {{ activePlan.status === 'paused' ? $t('agentWorkspace.planContinue') : $t('agentWorkspace.planExecute') }}
              </button>
            </div>
          </div>
          <div v-if="activePlan.stale_documents?.length" class="agent-plan-pane__stale">
            {{ $t('agentWorkspace.planStale', { count: activePlan.stale_documents.length }) }}
          </div>
          <details v-if="activePlan.steps.length" class="agent-plan-steps" open>
            <summary class="agent-plan-steps__summary">
              <span>{{ $t('agentWorkspace.planStepsTitle') }}</span>
              <span class="agent-plan-steps__progress">{{ planDoneCount }}/{{ activePlan.steps.length }}</span>
            </summary>
            <div class="agent-plan-steps__list">
              <div
                v-for="step in activePlan.steps"
                :key="step.index"
                class="agent-plan-step"
                :class="[`is-${step.status}`, { 'is-current': planCurrentStepIndex === step.index }]"
              >
                <span class="agent-plan-step__mark">{{ planStepMark(step) }}</span>
                <span class="agent-plan-step__title">{{ cleanPlanStepTitle(step.title) }}</span>
                <span v-if="planStepHint(step)" class="agent-plan-step__hint">{{ planStepHint(step) }}</span>
              </div>
            </div>
          </details>
          <MarkdownEditorAsync
            class="agent-plan-pane__editor"
            :model-value="planContent"
            default-mode="edit"
            :readonly="planReadOnly"
            :show-outline="false"
            @update:model-value="onPlanContentChange"
          />
        </div>
        <div v-else-if="!currentDocId" class="agent-editor__empty">
          <FileIcon class="agent-editor__empty-icon" />
          <p>{{ $t('agentWorkspace.selectDoc') }}</p>
          <span>{{ $t('agentWorkspace.selectDocHint') }}</span>
        </div>
        <MarkdownEditorAsync
          v-else
          :key="currentDocId"
          class="agent-editor__md"
          :model-value="editorContent"
          :knowledge-base-id="currentDoc?.knowledge_id === currentDocId ? currentDoc?.knowledge_base_id : undefined"
          allow-images
          default-mode="edit"
          :show-outline="false"
          :save-state="draftSaveState"
          :readonly="draftLocked && !mergeMode"
          show-ask-gaze
          @update:model-value="onEditorChange"
          @ask-gaze="handleAskGaze"
        />
      </section>

      <div
        v-if="!editorCollapsed && !chatCollapsed"
        class="agent-divider"
        role="separator"
        aria-orientation="vertical"
        :aria-label="$t('agentWorkspace.resizeDivider')"
        :aria-valuemin="MIN_CHAT_WIDTH"
        :aria-valuemax="Math.round(maxChatWidth)"
        :aria-valuenow="Math.round(chatWidth)"
        tabindex="0"
        @pointerdown="startDrag"
        @keydown="onDividerKeydown"
        @dblclick="resetChatWidth"
      />

      <aside v-show="!chatCollapsed" class="agent-pane agent-chat" :aria-label="$t('agentWorkspace.chatAria')">
        <header class="agent-chat__head">
          <TraceSourceIcon class="agent-chat__icon" name="robot" :size="26" />
          <div class="agent-chat__identity">
            <strong>{{ agentName }}</strong>
            <span v-if="activeSession" class="agent-chat__session">
              {{ activeSession.title || $t('agentWorkspace.untitledSession') }}
            </span>
          </div>
          <div class="agent-chat__actions">
            <t-tooltip :content="$t('agentWorkspace.newSession')" placement="bottom">
              <span class="magic-beam-target agent-new-session-beam">
                <button type="button" class="agent-icon-btn" :aria-label="$t('agentWorkspace.newSession')" @click="openNewSessionFromTopbar">
                  <AddIcon />
                </button>
                <MagicBorderBeam
                  :size="24"
                  :duration="5"
                  :border-width="1"
                  color-from="var(--ag-accent)"
                  color-to="var(--ag-accent-emphasis)"
                />
              </span>
            </t-tooltip>
            <t-tooltip :content="$t('agentWorkspace.history')" placement="bottom">
              <button type="button" class="agent-icon-btn" :aria-label="$t('agentWorkspace.history')" @click="historyDialogVisible = true">
                <HistoryIcon />
              </button>
            </t-tooltip>
          </div>
        </header>

        <div class="agent-chat__stage">
        <div ref="chatBodyRef" class="agent-chat__body">
          <div v-if="!activeSession" class="agent-chat__empty">
            <span class="agent-chat__empty-icon"><ChatIcon /></span>
            <strong>{{ $t('agentWorkspace.emptyTitle') }}</strong>
            <p>{{ $t('agentWorkspace.chatEmpty', { name: agentName }) }}</p>
          </div>
          <div v-else class="agent-timeline">
            <template v-for="message in visibleHistoryMessages" :key="message.id">
              <section v-if="message.role === 'user'" class="agent-turn is-user" :data-message-id="message.id">
                <span class="agent-node is-user" aria-hidden="true" />
                <div class="agent-turn__content">
                  <div class="agent-turn__meta">{{ $t('agentWorkspace.you') }} · {{ formatTime(message.created_at) }}</div>
                  <div class="agent-user-box">{{ message.content }}</div>
                </div>
              </section>
              <section v-else-if="message.role === 'system'" class="agent-system-line">
                <span class="agent-node is-agent" aria-hidden="true" />
                <span>{{ humanizeSystemLine(message.content) }}</span>
              </section>
              <template v-else>
                <section v-if="assistantEvents(message).length || message.content" class="agent-turn">
                  <span class="agent-node is-agent" aria-hidden="true" />
                  <div class="agent-turn__content">
                    <div v-if="!assistantEvents(message).length && message.content" class="agent-turn__meta">{{ agentName }}</div>
                    <details v-if="showFoldedActivity(message)" class="agent-activity">
                      <summary class="agent-activity__summary">{{ activitySummary(message) }}</summary>
                      <div class="agent-activity__body">
                        <AgentActivityList :items="displayEvents(message)" :id-prefix="message.id" />
                      </div>
                    </details>
                    <AgentActivityList v-else :items="displayEvents(message)" :id-prefix="message.id" />
                    <div v-if="message.content" class="agent-answer" v-html="assistantHtml(message)" />
                    <template v-for="pending in pendingCardsFor(message)" :key="pending.id">
                      <article class="agent-pending-box" :class="{ 'is-confirmed': pending.status === 'applied' }">
                        <header>
                          <strong>{{ toolLabel(pending.tool_name) }}</strong>
                          <span class="agent-risk-badge" :class="`is-${pending.risk_level.toLowerCase()}`" :title="pending.risk_level">{{ riskLabel(pending.risk_level) }}</span>
                          <span class="agent-state" :class="pendingStateClass(pending.status)">
                            {{ pendingStatusLabel(pending.status) }}
                          </span>
                        </header>
                        <p class="agent-pending__diff">{{ pending.diff }}</p>
                        <div class="agent-pending__meta">
                          <p>{{ pendingExpiresLabel(pending.expires_at) }}</p>
                        </div>
                        <p v-if="pending.error" class="agent-tool-error">{{ humanizeToolError(pending.error) }}</p>
                        <div v-if="pending.status === 'pending'" class="agent-pending__actions">
                          <button
                            v-if="pending.diffLines?.length"
                            type="button"
                            class="agent-btn"
                            @click="showPendingDiff(pending)"
                          >
                            {{ $t('agentWorkspace.viewDiff') }}
                          </button>
                          <button
                            type="button"
                            class="agent-btn"
                            :class="pending.risk_level === 'L3' ? 'is-danger' : 'is-primary'"
                            @click="confirmPending(pending)"
                          >
                            {{ $t('agentWorkspace.confirmExecute') }}
                          </button>
                          <button type="button" class="agent-btn" @click="rejectPending(pending)">
                            {{ $t('agentWorkspace.reject') }}
                          </button>
                        </div>
                      </article>
                    </template>
                    <article
                      v-if="activePlan && activePlan.message_id === message.id"
                      class="agent-plan-card"
                    >
                      <header>
                        <strong>{{ activePlan.title }}</strong>
                        <span class="agent-state" :class="{ 'is-done': activePlan.status === 'executed', 'is-warn': ['rejected', 'failed'].includes(activePlan.status) }">
                          {{ planStatusLabel(activePlan.status) }}
                        </span>
                        <span class="agent-plan-card__progress"><MagicNumberTicker :value="planDoneCount" color="var(--ag-muted)" />/{{ activePlan.steps.length }}</span>
                      </header>
                      <div
                        v-if="planCurrentStep"
                        class="agent-plan-step agent-plan-card__current"
                        :class="[`is-${planCurrentStep.status}`, { 'is-current': true }]"
                      >
                        <span class="agent-plan-step__mark">{{ planStepMark(planCurrentStep) }}</span>
                        <span class="agent-plan-step__title">{{ cleanPlanStepTitle(planCurrentStep.title) }}</span>
                        <span v-if="planStepHint(planCurrentStep)" class="agent-plan-step__hint">{{ planStepHint(planCurrentStep) }}</span>
                      </div>
                      <p class="agent-plan-card__hint">{{ $t('agentWorkspace.planCardHint') }}</p>
                      <button type="button" class="agent-btn" @click="openPlanTab()">
                        {{ $t('agentWorkspace.planOpen') }}
                      </button>
                    </article>
                  </div>
                </section>
                <section v-if="assistantEdits(message).length" class="agent-turn">
                  <span class="agent-node is-write" aria-hidden="true" />
                  <div class="agent-turn__content">
                    <div class="agent-edit-strip">
                      <div
                        v-for="(edit, index) in assistantEdits(message)"
                        :key="`${message.id}-edit-${index}`"
                        class="agent-edit-row"
                      >
                        <EditIcon />
                        <span class="agent-edit-row__label">
                          {{ edit.toolName === 'create_document' ? $t('agentWorkspace.createdTag') : $t('agentWorkspace.editedTag') }}
                          · {{ edit.title }} · {{ edit.versionLabel }}
                        </span>
                        <span class="agent-foot-sync">{{ syncStatusLabel(edit.engineSyncStatus) }}</span>
                        <button
                          v-if="edit.previousVersionId"
                          type="button"
                          class="agent-text-btn"
                          @click="undoEdit(edit.documentId, edit.previousVersionId)"
                        >
                          {{ $t('agentWorkspace.undoEdit') }}
                        </button>
                      </div>
                    </div>
                  </div>
                </section>
              </template>
            </template>
            <section v-if="liveTurn" class="agent-turn">
              <span class="agent-node is-agent" aria-hidden="true" />
              <div class="agent-turn__content">
                <div class="agent-turn__meta">{{ $t('agentWorkspace.streaming') }}</div>
                <details v-if="liveThinking" class="agent-thinking" open>
                  <summary>{{ $t('agentWorkspace.thinking') }}</summary>
                  <pre>{{ liveThinking }}</pre>
                </details>
                <AgentActivityList :items="liveDisplayEvents" id-prefix="live" />
                <article
                  v-for="pending in livePendingCards"
                  :key="pending.id"
                  class="agent-pending-box"
                  :class="{ 'is-confirmed': pending.status === 'applied' }"
                >
                  <header>
                    <strong>{{ toolLabel(pending.tool_name) }}</strong>
                    <span class="agent-risk-badge" :class="`is-${pending.risk_level.toLowerCase()}`" :title="pending.risk_level">{{ riskLabel(pending.risk_level) }}</span>
                    <span class="agent-state" :class="pendingStateClass(pending.status)">
                      {{ pendingStatusLabel(pending.status) }}
                    </span>
                  </header>
                  <p class="agent-pending__diff">{{ pending.diff }}</p>
                  <div class="agent-pending__meta">
                    <p>{{ pendingExpiresLabel(pending.expires_at) }}</p>
                  </div>
                  <p v-if="pending.error" class="agent-tool-error">{{ humanizeToolError(pending.error) }}</p>
                  <div v-if="pending.status === 'pending'" class="agent-pending__actions">
                    <button
                      v-if="pending.diffLines?.length"
                      type="button"
                      class="agent-btn"
                      @click="showPendingDiff(pending)"
                    >
                      {{ $t('agentWorkspace.viewDiff') }}
                    </button>
                    <button
                      type="button"
                      class="agent-btn"
                      :class="pending.risk_level === 'L3' ? 'is-danger' : 'is-primary'"
                      @click="confirmPending(pending)"
                    >
                      {{ $t('agentWorkspace.confirmExecute') }}
                    </button>
                    <button type="button" class="agent-btn" @click="rejectPending(pending)">
                      {{ $t('agentWorkspace.reject') }}
                    </button>
                  </div>
                </article>
                <article
                  v-if="activePlan && activePlan.message_id === liveAssistantMessageId"
                  class="agent-plan-card"
                >
                  <header>
                    <strong>{{ activePlan.title }}</strong>
                    <span class="agent-state" :class="{ 'is-done': activePlan.status === 'executed', 'is-warn': ['rejected', 'failed'].includes(activePlan.status) }">
                      {{ planStatusLabel(activePlan.status) }}
                    </span>
                    <span class="agent-plan-card__progress"><MagicNumberTicker :value="planDoneCount" color="var(--ag-muted)" />/{{ activePlan.steps.length }}</span>
                  </header>
                  <div
                    v-if="planCurrentStep"
                    class="agent-plan-step agent-plan-card__current"
                    :class="[`is-${planCurrentStep.status}`, { 'is-current': true }]"
                  >
                    <span class="agent-plan-step__mark">{{ planStepMark(planCurrentStep) }}</span>
                    <span class="agent-plan-step__title">{{ cleanPlanStepTitle(planCurrentStep.title) }}</span>
                    <span v-if="planStepHint(planCurrentStep)" class="agent-plan-step__hint">{{ planStepHint(planCurrentStep) }}</span>
                  </div>
                  <p class="agent-plan-card__hint">{{ $t('agentWorkspace.planCardHint') }}</p>
                  <button type="button" class="agent-btn" @click="openPlanTab()">
                    {{ $t('agentWorkspace.planOpen') }}
                  </button>
                </article>
                <div v-if="liveTurn.content" class="agent-answer" v-html="liveAnswerHtml" />
              </div>
            </section>
          </div>
        </div>
          <ChatQuestionMinimap
            :scroll-container="chatBodyRef"
            :messages="visibleHistoryMessages"
            placement="inside"
            @jump="jumpToAgentPrompt"
          />
        </div>

        <div class="agent-composer">
          <div class="agent-composer__box">
            <SkillCommandMenu
              v-if="skillMenuOpen"
              class="agent-skill-menu"
              :current-id="activeSession?.skill_id || ''"
              @select="chooseSkillMenu"
              @dismiss="closeSkillMenu(true)"
            />
            <textarea
              ref="composerInputRef"
              v-model="draft"
              :placeholder="composerPlaceholder"
              :aria-label="composerPlaceholder"
              :disabled="!activeSession"
              @focus="closeSkillMenu()"
              @keydown="onComposerKeydown"
            />
            <div class="agent-composer__bar">
              <button
                type="button"
                class="agent-composer__skill"
                :class="{ 'is-on': skillMenuOpen, 'has-skill': !!activeSession?.skill_id }"
                :disabled="!activeSession"
                :aria-label="skillButtonLabel"
                :title="skillButtonLabel"
                @click="toggleSkillMenu"
              >
                <StarIcon />
              </button>
              <span class="agent-composer__spacer" />
              <div class="agent-foot-model">
                <ModelSelector
                  model-type="KnowledgeQA"
                  :selected-model-id="activeSession?.model_id || ''"
                  :all-models="models"
                  :allow-add="false"
                  show-raw-name
                  :show-context-window="false"
                  popup-class-name="agent-model-popup"
                  @update:selected-model-id="changeSessionModel"
                />
              </div>
              <div ref="modeMenuRef" class="agent-foot-mode">
                <button
                  type="button"
                  class="agent-mode-trigger"
                  :disabled="streaming || !activeSession"
                  aria-haspopup="menu"
                  :aria-expanded="modeMenuOpen"
                  @click="toggleModeMenu"
                >
                  <component :is="currentModeOption.icon" class="agent-mode-trigger__icon" />
                  <span>{{ currentModeOption.title }}</span>
                  <ChevronDownIcon class="agent-mode-trigger__caret" />
                </button>
                <div v-if="modeMenuOpen" class="agent-mode-popover" role="menu" :aria-label="$t('agentWorkspace.modeMenuTitle')">
                  <header class="agent-mode-popover__head">
                    <span>{{ $t('agentWorkspace.modeMenuTitle') }}</span>
                  </header>
                  <button
                    v-for="option in writeModeOptions"
                    :key="option.value"
                    type="button"
                    class="agent-mode-item"
                    role="menuitemradio"
                    :aria-checked="option.value === effectiveWriteMode"
                    :class="{ 'is-active': option.value === effectiveWriteMode }"
                    @click="selectWriteMode(option.value)"
                  >
                    <span class="agent-mode-item__icon"><component :is="option.icon" /></span>
                    <span class="agent-mode-item__body">
                      <strong>{{ option.title }}</strong>
                      <small>{{ option.description }}</small>
                    </span>
                    <CheckIcon v-if="option.value === effectiveWriteMode" class="agent-mode-item__check" />
                  </button>
                </div>
              </div>
              <button
                v-if="streaming && liveAssistantMessageId"
                type="button"
                class="agent-send is-stop"
                :aria-label="$t('agentWorkspace.stop')"
                @click="stopTurn"
              >
                <StopIcon />
              </button>
              <button
                v-else
                type="button"
                class="agent-send"
                :disabled="!canSend"
                :aria-label="$t('agentWorkspace.send')"
                @click="send()"
              >
                <ArrowUpIcon />
              </button>
            </div>
          </div>
        </div>
      </aside>

      <div v-if="editorCollapsed && chatCollapsed" class="agent-restore">
        <strong>{{ $t('agentWorkspace.restoreTitle') }}</strong>
        <p>{{ $t('agentWorkspace.restoreHint') }}</p>
        <div class="agent-restore__actions">
          <button type="button" class="agent-btn is-primary" @click="editorCollapsed = false">
            <LayoutIcon />
            {{ $t('agentWorkspace.expandEditor') }}
          </button>
          <button type="button" class="agent-btn" @click="chatCollapsed = false">
            <ChatIcon />
            {{ $t('agentWorkspace.expand') }}
          </button>
        </div>
      </div>
    </div>

    <t-dialog
      v-model:visible="workspaceDialogVisible"
      :header="workspaceForm.id ? $t('agentWorkspace.editWorkspace') : $t('agentWorkspace.newWorkspace')"
      width="520px"
      :footer="false"
    >
      <div class="agent-dialog">
        <label class="agent-field">
          <span>{{ $t('agentWorkspace.workspaceTitleLabel') }}</span>
          <input v-model="workspaceForm.title" type="text" :placeholder="$t('agentWorkspace.sessionTitlePlaceholder')" />
        </label>
        <div class="agent-field">
          <span>{{ $t('agentWorkspace.workspaceKbLabel') }}</span>
          <div class="agent-kb-options">
            <button
              v-for="kb in knowledgeBases"
              :key="kb.id"
              type="button"
              class="agent-kb-option"
              :class="{ 'is-selected': workspaceForm.kbIds.includes(kb.id) }"
              @click="toggleWorkspaceKb(kb.id)"
            >
              {{ kb.name }}
            </button>
          </div>
        </div>
        <div class="agent-dialog__actions">
          <button type="button" class="agent-btn" @click="workspaceDialogVisible = false">{{ $t('common.cancel') }}</button>
          <button type="button" class="agent-btn is-primary" :disabled="workspaceSaving" @click="submitWorkspace">
            {{ workspaceForm.id ? $t('common.save') : $t('agentWorkspace.createWorkspace') }}
          </button>
        </div>
      </div>
    </t-dialog>

    <t-dialog
      v-model:visible="newSessionDialogVisible"
      :header="$t('agentWorkspace.newSession')"
      width="520px"
      :footer="false"
    >
      <div class="agent-dialog">
        <p class="agent-hint">{{ workspaceForNewSession?.title }}</p>
        <label class="agent-field">
          <span>{{ $t('agentWorkspace.sessionTitleLabel') }}</span>
          <input v-model="newSessionForm.title" type="text" :placeholder="$t('agentWorkspace.sessionTitlePlaceholder')" />
        </label>
        <label class="agent-field">
          <span>{{ $t('agentWorkspace.sessionModelLabel') }}</span>
          <ModelSelector
            v-model:selected-model-id="newSessionForm.modelId"
            model-type="KnowledgeQA"
            :all-models="models"
            :allow-add="false"
            popup-class-name="agent-model-popup"
          />
        </label>
        <div class="agent-dialog__actions">
          <button type="button" class="agent-btn" @click="newSessionDialogVisible = false">{{ $t('common.cancel') }}</button>
          <button type="button" class="agent-btn is-primary" :disabled="newSessionSaving" @click="submitNewSession">
            {{ $t('agentWorkspace.createSession') }}
          </button>
        </div>
      </div>
    </t-dialog>

    <t-dialog
      v-model:visible="renameSessionDialogVisible"
      :header="$t('agentWorkspace.renameSession')"
      width="420px"
      :footer="false"
    >
      <div class="agent-dialog">
        <label class="agent-field">
          <span>{{ $t('agentWorkspace.sessionTitleLabel') }}</span>
          <input v-model="renameSessionTitle" type="text" @keydown.enter.prevent="submitRenameSession" />
        </label>
        <div class="agent-dialog__actions">
          <button type="button" class="agent-btn" @click="renameSessionDialogVisible = false">{{ $t('common.cancel') }}</button>
          <button type="button" class="agent-btn is-primary" :disabled="renameSessionSaving" @click="submitRenameSession">
            {{ $t('agentWorkspace.rename') }}
          </button>
        </div>
      </div>
    </t-dialog>

    <t-dialog
      v-model:visible="historyDialogVisible"
      :header="$t('agentWorkspace.workspaceHistory')"
      width="560px"
      :footer="false"
    >
      <div class="agent-dialog">
        <p v-if="sessionsLoading" class="agent-hint">{{ $t('agentWorkspace.loading') }}</p>
        <p v-else-if="!historySessions.length" class="agent-hint">{{ $t('agentWorkspace.workspaceHistoryEmpty') }}</p>
        <div v-else class="agent-session-list">
          <div
            v-for="session in historySessions"
            :key="session.id"
            class="agent-session-row"
            :class="{ 'is-active': session.id === activeSession?.id }"
          >
            <button type="button" class="agent-session-row__main" @click="openSessionFromHistory(session)">
              <strong>{{ session.title }}</strong>
              <span>{{ session.knowledge_base_ids.map((id) => knowledgeBaseName[id] || id).join('、') }} · {{ formatTime(session.updated_at) }}</span>
            </button>
            <button type="button" class="agent-text-btn is-danger" @click="removeSession(session)">
              {{ $t('common.delete') }}
            </button>
          </div>
        </div>

      </div>
    </t-dialog>

    <t-dialog
      v-model:visible="versionsDialogVisible"
      width="980px"
      :footer="false"
      placement="center"
      dialog-class-name="agent-versions-dialog-host"
    >
      <template #header>
        <div class="agent-versions-head">
          <h3 v-if="versionsView === 'list'" class="agent-versions-title">{{ $t('agentWorkspace.versionHistory') }}</h3>
          <button
            v-else
            type="button"
            class="agent-version-back"
            :aria-label="$t('agentWorkspace.compareBack')"
            @click="versionsView = 'list'"
          >&lt;</button>
        </div>
      </template>
      <div class="agent-dialog agent-versions-dialog">
        <template v-if="versionsView === 'list'">
          <p v-if="versionsLoading" class="agent-hint">{{ $t('agentWorkspace.loading') }}</p>
          <p v-else-if="!currentVersions.length" class="agent-hint">{{ $t('agentWorkspace.noVersions') }}</p>
          <template v-else>
            <div class="agent-version-list is-scroll">
              <div
                v-for="version in currentVersions"
                :key="version.id"
                class="agent-version-row"
                :class="{ 'is-selected': compareSelection.includes(version.id) }"
                @click="toggleCompareSelection(version.id)"
              >
                <span class="agent-version-check" :class="{ 'is-on': compareSelection.includes(version.id) }" aria-hidden="true" />
                <div class="agent-version-row__main">
                  <strong>{{ version.version_label }}</strong>
                  <span>{{ versionSourceLabel(version) }} · {{ formatTime(version.created_at) }}</span>
                  <small>{{ version.title || version.description || '—' }}</small>
                </div>
                <span v-if="version.is_current" class="agent-version-action is-current">{{ $t('agentWorkspace.versionCurrent') }}</span>
                <button
                  v-else
                  type="button"
                  class="agent-version-action"
                  @click.stop="rollbackToVersion(version)"
                >
                  {{ $t('agentWorkspace.versionRollback') }}
                </button>
              </div>
            </div>
            <div class="agent-version-actions">
              <button
                type="button"
                class="agent-btn is-primary"
                :disabled="compareSelection.length !== 2 || comparing"
                @click="openCompareView"
              >
                {{ $t('agentWorkspace.compare') }}
              </button>
            </div>
          </template>
        </template>
        <template v-else>
          <p v-if="comparing" class="agent-hint">{{ $t('agentWorkspace.loading') }}</p>
          <p v-else-if="!compareData" class="agent-hint">{{ $t('agentWorkspace.noVersions') }}</p>
          <template v-else>
            <div class="agent-version-compare__grid">
              <div class="agent-version-compare__head">
                <div class="agent-version-compare__head-cell">
                  <label class="agent-version-select">
                    <select v-model="compareFrom" @change="runCompare">
                      <option v-for="version in currentVersions" :key="version.id" :value="version.id">{{ version.version_label }}</option>
                    </select>
                  </label>
                </div>
                <div class="agent-version-compare__head-cell">
                  <label class="agent-version-select">
                    <select v-model="compareTo" @change="runCompare">
                      <option v-for="version in currentVersions" :key="version.id" :value="version.id">{{ version.version_label }}</option>
                    </select>
                  </label>
                </div>
              </div>
              <div class="agent-version-compare__panes">
                <div ref="comparePaneLeft" class="agent-version-compare__pane" @scroll="onCompareScroll('left')">
                  <div class="agent-version-compare__lines">
                    <div
                      v-for="(row, index) in sideBySideRows"
                      :key="`cmp-l-${index}`"
                      class="agent-version-compare__line"
                      :class="row.left ? `is-${row.left.type}` : 'is-empty'"
                    >
                      <span class="agent-version-compare__no">{{ row.left ? row.left.no : '' }}</span>
                      <span class="agent-version-compare__text">{{ row.left ? row.left.text : '' }}</span>
                    </div>
                  </div>
                </div>
                <div ref="comparePaneRight" class="agent-version-compare__pane" @scroll="onCompareScroll('right')">
                  <div class="agent-version-compare__lines">
                    <div
                      v-for="(row, index) in sideBySideRows"
                      :key="`cmp-r-${index}`"
                      class="agent-version-compare__line"
                      :class="row.right ? `is-${row.right.type}` : 'is-empty'"
                    >
                      <span class="agent-version-compare__no">{{ row.right ? row.right.no : '' }}</span>
                      <span class="agent-version-compare__text">{{ row.right ? row.right.text : '' }}</span>
                    </div>
                  </div>
                </div>
              </div>
            </div>
          </template>
        </template>
      </div>
    </t-dialog>

    <t-dialog
      v-model:visible="planApproveVisible"
      :header="$t('agentWorkspace.planApproveTitle')"
      width="480px"
      :footer="false"
    >
      <div class="agent-dialog">
        <p class="agent-hint">{{ $t('agentWorkspace.planApproveHint') }}</p>
        <div v-if="activePlan?.stale_documents?.length" class="agent-plan-pane__stale">
          {{ $t('agentWorkspace.planStale', { count: activePlan.stale_documents.length }) }}
        </div>
        <t-radio-group v-model="planExecutionMode">
          <t-radio value="approve">{{ $t('agentWorkspace.writeModeApprove') }}</t-radio>
          <t-radio value="full">{{ $t('agentWorkspace.writeModeFull') }}</t-radio>
        </t-radio-group>
        <div class="agent-dialog__actions">
          <button type="button" class="agent-btn" @click="planApproveVisible = false">{{ $t('common.cancel') }}</button>
          <button type="button" class="agent-btn is-primary" :disabled="planSaving" @click="approvePlan">
            {{ $t('agentWorkspace.planApproveStart') }}
          </button>
        </div>
      </div>
    </t-dialog>

    <Teleport to="body">
      <div
        v-if="sessionMenu.visible"
        class="agent-session-menu"
        :style="{ left: `${sessionMenu.x}px`, top: `${sessionMenu.y}px` }"
        @pointerdown.stop
      >
        <button type="button" @click="toggleSessionPinFromMenu">
          <PinIcon />
          {{ sessionMenu.session?.is_pinned ? $t('agentWorkspace.unpinSession') : $t('agentWorkspace.pinSession') }}
        </button>
        <button type="button" @click="renameSessionFromMenu">
          <EditIcon />
          {{ $t('agentWorkspace.renameSession') }}
        </button>
        <button type="button" class="is-danger" @click="deleteSessionFromMenu">
          <DeleteIcon />
          {{ $t('agentWorkspace.deleteSession') }}
        </button>
      </div>
    </Teleport>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { DialogPlugin, MessagePlugin } from 'tdesign-vue-next'
import {
  AddIcon,
  ArrowUpIcon,
  ChatIcon,
  CheckIcon,
  ChevronDownIcon,
  ChevronRightIcon,
  CodeIcon,
  DeleteIcon,
  EditIcon,
  FileIcon,
  FolderIcon,
  GesturePressIcon,
  GitBranchIcon,
  HistoryIcon,
  LayoutIcon,
  PinIcon,
  StarIcon,
  StopIcon,
  TaskIcon,
} from 'tdesign-icons-vue-next'
import PageTopbar from '@/components/layout/PageTopbar.vue'
import MagicBlurFade from '@/components/magicui/MagicBlurFade.vue'
import MagicBorderBeam from '@/components/magicui/MagicBorderBeam.vue'
import MagicNumberTicker from '@/components/magicui/MagicNumberTicker.vue'
import AgentActivityList from '@/views/agent/AgentActivityList.vue'
import ChatQuestionMinimap from '@/components/chat/ChatQuestionMinimap.vue'
import { useAgentIdentityStore } from '@/stores/agentIdentity'
import MarkdownEditorAsync from '@/components/markdown/MarkdownEditorAsync'
import TraceSourceIcon from '@/views/chat/components/TraceSourceIcon.vue'
import ModelSelector from '@/components/ModelSelector.vue'
import LineDiffView, { type LineDiffRow } from '@/components/LineDiffView.vue'
import { diffGazeLines } from '@/utils/gazeLineDiff'
import SkillCommandMenu from '@/components/SkillCommandMenu.vue'
import { loadPreference, savePreference } from '@/composables/preferenceStorage'
import { renderDocumentPreviewMarkdown } from '@/utils/documentPreviewMarkdown'
import { renderMermaidInContainer } from '@/utils/mermaidShared'
import { AGENT_TOOL_LABEL_KEYS, humanizeToolError } from '@/utils/agentActivityDisplay'
import {
  createAgentWorkspace,
  createAgentWorkspaceSessionInWorkspace,
  deleteAgentWorkspace,
  deleteAgentWorkspaceSession,
  getAgentWorkspaceSession,
  listAgentWorkspaceSessions,
  listAgentWorkspaces,
  updateAgentWorkspace,
  loadAgentWorkspaceMessages,
  streamAgentWorkspaceMessage,
  updateAgentWorkspaceSession,
  getAgentPending,
  listAgentSessionPending,
  streamAgentSessionPendingEvents,
  confirmAgentPending,
  rejectAgentPending,
  resumeAgentWorkspaceStream,
  approveAgentPlan,
  getAgentPlan,
  listAgentPlans,
  rejectAgentPlan,
  saveAgentPlanRevision,
  updateAgentPlan,
  type AgentPendingView,
  type AgentPlan,
  type AgentPlanStep,
  type AgentWorkspace,
  type AgentWorkspaceMessage,
  type AgentWorkspaceSession,
  type AgentWorkspaceStreamEvent,
} from '@/api/agent-workspace'
import { stopSession } from '@/api/chat'
import { listModels, type ModelConfig } from '@/api/model'
import { listKnowledgeBases, listKnowledgeFiles, listKnowledgeFolders, type KnowledgeFolderNode, type KnowledgeFolderTree } from '@/api/knowledge-base'
import {
  compareDocVersions,
  getKnowledgeContent,
  listDocVersions,
  rollbackDocVersion,
  type DocVersion,
  type DocVersionCompare,
  type DocumentContentView,
} from '@/api/knowledge-base/versions'
import {
  activateDocDraftConflict,
  commitDocDraft,
  deleteDocDraft,
  getDocDraft,
  saveDocDraft,
  type DocDraft,
} from '@/api/knowledge-base/drafts'
import {
  applyWorkspaceStreamEvent,
  createWorkspaceTurn,
  editResultsFromEvents,
  eventsFromAgentSteps,
  groupWorkspaceEvents,
  type WorkspaceDisplayItem,
  type WorkspaceStreamItem,
  type WorkspaceToolGroup,
  type WorkspaceTurnState,
} from '@/utils/agentWorkspaceStream'

type DocRow = {
  id: string
  title: string
  fileName: string
  folderPath: string
  folderId: string
  knowledgeBaseId: string
  parseStatus: string
  syncStatus: string
}
type KnowledgeBaseOption = { id: string; name: string; type: string }
type DocTab = { id: string; title: string; dirty: boolean }
type TreeRow = {
  key: string
  kind: 'kb' | 'folder' | 'doc'
  depth: number
  label: string
  count?: number
  hasChildren?: boolean
  expanded?: boolean
  doc?: DocRow
}

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const agentIdentity = useAgentIdentityStore()
const agentName = computed(() => agentIdentity.agentName)
const effectiveWriteMode = computed<'plan' | 'approve' | 'full'>(() => {
  const sessionMode = activeSession.value?.write_mode
  if (sessionMode === 'plan' || sessionMode === 'approve' || sessionMode === 'full') return sessionMode
  const fallback = agentIdentity.settings?.write_mode
  return fallback === 'plan' || fallback === 'full' ? fallback : 'approve'
})
const chatCollapsed = ref(false)
const editorCollapsed = ref(true)
const draft = ref('')
const activePlan = ref<AgentPlan | null>(null)
const planContent = ref('')
const planTabActive = ref(false)
const planSaving = ref(false)
const planApproveVisible = ref(false)
const planExecutionMode = ref<'approve' | 'full'>('approve')
let planSaveTimer: ReturnType<typeof setTimeout> | null = null
const draftLocked = ref(false)
const draftConflict = ref<DocDraft['conflict'] | null>(null)
const draftLatestLabel = ref('')
const mergeMode = ref(false)
const mergeSaving = ref(false)
const draftConflictDiff = ref<LineDiffRow[]>([])
const writeModeKey = ref(0)
const liveAssistantMessageId = ref('')
const previewDiff = ref<{ pendingId: string; title: string; lines: LineDiffRow[] } | null>(null)

const composerInputRef = ref<HTMLTextAreaElement | null>(null)
const skillMenuOpen = ref(false)

const workbenchRef = ref<HTMLElement | null>(null)
const treeRef = ref<HTMLElement | null>(null)
const chatBodyRef = ref<HTMLElement | null>(null)
const resizing = ref(false)
const MIN_CHAT_WIDTH = 280
const DEFAULT_CHAT_WIDTH = 392
const MIN_TREE_WIDTH = 200
const DEFAULT_TREE_WIDTH = 250
const DIVIDER_WIDTH = 1

const workbenchWidth = ref(0)
const initialChatPreference = Number(loadPreference('agent_chat_width'))
const chatWidth = ref(loadChatWidth())
const chatWidthInitialized = ref(Number.isFinite(initialChatPreference) && initialChatPreference >= MIN_CHAT_WIDTH)
const treeWidth = ref(loadTreeWidth())
const workspacePaneHeight = ref(loadWorkspacePaneHeight())
const maxChatWidth = computed(() => {
  return Math.max(MIN_CHAT_WIDTH, Math.round(workbenchWidth.value / 2) - DIVIDER_WIDTH)
})
const maxTreeWidth = computed(() => {
  return Math.max(MIN_TREE_WIDTH, Math.round(workbenchWidth.value / 2))
})
const workbenchStyle = computed(() => ({
  '--agent-chat-width': `${Math.round(chatWidth.value)}px`,
  '--agent-tree-width': `${Math.round(treeWidth.value)}px`,
  '--agent-workspace-height': `${Math.round(workspacePaneHeight.value)}px`,
}))

// ---- agent workspace data -------------------------------------------------
const workspaces = ref<AgentWorkspace[]>([])
const workspaceSessions = ref<Record<string, AgentWorkspaceSession[]>>({})
const expandedWorkspaces = ref<string[]>([])
const selectedWorkspaceId = ref('')
const activeSession = ref<AgentWorkspaceSession | null>(null)
const composerPlaceholder = computed(() =>
  activeSession.value
    ? t('agentWorkspace.composerPlaceholder')
    : t('agentWorkspace.composerPlaceholderInactive'),
)
const skillButtonLabel = computed(() => {
  const name = activeSession.value?.skill_name?.trim()
  return name ? `${t('agentWorkspace.skills')}：${name}` : t('agentWorkspace.skills')
})
const knowledgeBases = ref<KnowledgeBaseOption[]>([])
const documents = ref<DocRow[]>([])
const currentDocId = ref('')
const docTabs = ref<DocTab[]>([])
const tabsScrollRef = ref<HTMLElement | null>(null)
const currentDoc = ref<DocumentContentView | null>(null)
const currentVersions = ref<DocVersion[]>([])
const editorContent = ref('')
const draftBaseVersionId = ref('')
const draftSaveState = ref<'saved' | 'saving' | 'error'>('saved')
const hasDraftChanges = ref(false)
let draftSaveTimer: ReturnType<typeof setTimeout> | null = null
let draftSaveSeq = 0
const historyMessages = ref<AgentWorkspaceMessage[]>([])
const messageEvents = ref<Map<string, WorkspaceStreamItem[]>>(new Map())
const liveTurn = ref<WorkspaceTurnState | null>(null)
const streaming = ref(false)
const models = ref<ModelConfig[]>([])
const folderTrees = ref<Record<string, KnowledgeFolderTree | null>>({})
const expandedFolders = ref<string[]>([])
const expandedKbs = ref<string[]>([])
let streamHandle: { close: () => void } | null = null
let documentChangedInTurn = false

const newSessionDialogVisible = ref(false)
const newSessionSaving = ref(false)
const workspaceForNewSession = ref<AgentWorkspace | null>(null)
const newSessionForm = reactive({ title: '', modelId: '' })
const workspaceDialogVisible = ref(false)
const workspaceSaving = ref(false)
const workspaceForm = reactive({ id: '', title: '', kbIds: [] as string[] })
const renameSessionDialogVisible = ref(false)
const renameSessionSaving = ref(false)
const renameSessionTitle = ref('')
const renameSessionTarget = ref<AgentWorkspaceSession | null>(null)
const historyDialogVisible = ref(false)
const sessionsLoading = ref(false)
const versionsDialogVisible = ref(false)
const versionsLoading = ref(false)
const versionsView = ref<'list' | 'compare'>('list')
const compareSelection = ref<string[]>([])
const compareFrom = ref('')
const compareTo = ref('')
const compareData = ref<DocVersionCompare | null>(null)
const comparing = ref(false)
const pendingMap = ref<Record<string, AgentPendingView>>({})
let pendingEventsHandle: { close: () => void } | null = null
const sessionMenu = reactive({
  visible: false,
  x: 0,
  y: 0,
  session: null as AgentWorkspaceSession | null,
})

const knowledgeBaseName = computed(() => {
  const map: Record<string, string> = {}
  for (const kb of knowledgeBases.value) map[kb.id] = kb.name
  return map
})
const docSearch = ref('')
const scopeKbIds = computed(() => {
  if (activeSession.value?.knowledge_base_ids.length) return activeSession.value.knowledge_base_ids
  return knowledgeBases.value.map((kb) => kb.id)
})
const activeWorkspaceId = computed(
  () => selectedWorkspaceId.value || activeSession.value?.workspace_id,
)
const highlightedWorkspaceId = computed(() =>
  activeSession.value ? '' : selectedWorkspaceId.value,
)
const historySessions = computed(() =>
  activeWorkspaceId.value ? workspaceSessions.value[activeWorkspaceId.value] || [] : [],
)
const syncStatus = computed(() => currentDoc.value?.engine_sync_status || '')
const liveThinking = computed(() => {
  const events = liveTurn.value?.events || []
  for (let index = events.length - 1; index >= 0; index -= 1) {
    const event = events[index]
    if (event.type === 'thinking' && event.content) return event.content
  }
  return ''
})
const liveDisplayEvents = computed<WorkspaceToolGroup[]>(() =>
  groupWorkspaceEvents(liveTurn.value?.events || []).filter(
    (item): item is WorkspaceToolGroup => item.type === 'tool_group',
  ),
)
const visibleHistoryMessages = computed(() =>
  liveTurn.value && liveAssistantMessageId.value
    ? historyMessages.value.filter((message) => message.id !== liveAssistantMessageId.value)
    : historyMessages.value,
)

const liveRenderedContent = ref('')
const liveAnswerHtml = computed(() => renderDocumentPreviewMarkdown(liveRenderedContent.value))
const changedDocTitlesInTurn = new Map<string, string>()
// Reveal streamed answers from a backlog at a steady pace instead of painting
// every provider burst: the model can emit whole sentences at once, which made
// the typewriter jump and stutter.
const LIVE_REVEAL_TICK_MS = 50
let liveAnswerTimer: number | null = null
let liveAnswerTarget = ''
let liveAnswerDrainWaiters: Array<() => void> = []
function liveRevealStep(backlog: number): number {
  return Math.min(16, Math.max(2, Math.ceil(backlog / 12)))
}
function resolveLiveAnswerDrainWaiters() {
  const waiters = liveAnswerDrainWaiters
  liveAnswerDrainWaiters = []
  for (const resolve of waiters) resolve()
}
function waitLiveAnswerDrained(timeout = 1500): Promise<void> {
  if (liveRenderedContent.value.length >= liveAnswerTarget.length) return Promise.resolve()
  return new Promise((resolve) => {
    const timer = window.setTimeout(() => {
      liveAnswerDrainWaiters = liveAnswerDrainWaiters.filter((waiter) => waiter !== done)
      resolve()
    }, timeout)
    const done = () => {
      window.clearTimeout(timer)
      resolve()
    }
    liveAnswerDrainWaiters.push(done)
  })
}
function liveAnswerPump() {
  liveAnswerTimer = null
  const target = liveAnswerTarget
  const current = liveRenderedContent.value
  if (target.length <= current.length) {
    if (target !== current) liveRenderedContent.value = target
    resolveLiveAnswerDrainWaiters()
    return
  }
  const step = liveRevealStep(target.length - current.length)
  liveRenderedContent.value = target.slice(0, current.length + step)
  if (liveRenderedContent.value.length >= target.length) {
    resolveLiveAnswerDrainWaiters()
    return
  }
  liveAnswerTimer = window.setTimeout(liveAnswerPump, LIVE_REVEAL_TICK_MS)
}
watch(
  () => liveTurn.value?.content,
  (value) => {
    liveAnswerTarget = value || ''
    if (liveAnswerTarget.length < liveRenderedContent.value.length) {
      // A new turn replaced the stream; jump instead of replaying the diff.
      liveRenderedContent.value = liveAnswerTarget
    }
    if (!liveAnswerTimer && liveAnswerTarget.length > liveRenderedContent.value.length) {
      liveAnswerPump()
    }
  },
)
function syncStatusLabel(status: string): string {
  if (status === 'pending') return t('agentWorkspace.syncPending')
  if (status === 'failed') return t('agentWorkspace.syncFailed')
  if (status === 'synced') return t('agentWorkspace.syncSynced')
  return ''
}
const multiKb = computed(() => scopeKbIds.value.length > 1)
const treeRows = computed<TreeRow[]>(() => {
  const rows: TreeRow[] = []
  const kbIds = scopeKbIds.value
  const baseDepth = multiKb.value ? 1 : 0
  const query = docSearch.value.trim().toLowerCase()
  for (const kbId of kbIds) {
    const allKbDocs = documents.value.filter((doc) => doc.knowledgeBaseId === kbId)
    const kbDocs = query
      ? allKbDocs.filter((doc) => doc.title.toLowerCase().includes(query))
      : allKbDocs
    if (query && !kbDocs.length) continue
    const kbKey = `kb:${kbId}`
    const kbExpanded = query ? true : expandedKbs.value.includes(kbKey)
    if (multiKb.value) {
      rows.push({
        key: kbKey,
        kind: 'kb',
        depth: 0,
        label: knowledgeBaseName.value[kbId] || kbId,
        count: kbDocs.length,
        hasChildren: kbDocs.length > 0,
        expanded: kbExpanded,
      })
      if (!kbExpanded) continue
    }
    const placed = new Set<string>()
    const folderDocIds = new Set<string>()
    const placeDoc = (doc: DocRow, depth: number) => {
      placed.add(doc.id)
      rows.push({ key: `doc:${doc.id}`, kind: 'doc', depth, label: doc.title, doc })
    }
    const tree = folderTrees.value[kbId]
    if (tree?.folders?.length) {
      const collectDocs = (nodes: KnowledgeFolderNode[]) => {
        for (const node of nodes) {
          for (const doc of kbDocs) {
            if ((node.id && doc.folderId === node.id) || doc.folderPath === node.path) {
              folderDocIds.add(doc.id)
            }
          }
          collectDocs(node.children || [])
        }
      }
      collectDocs(tree.folders)
      const nodeDirect = (node: KnowledgeFolderNode) =>
        kbDocs.filter(
          (doc) => (node.id && doc.folderId === node.id) || doc.folderPath === node.path,
        )
      const nodeHasMatch = (node: KnowledgeFolderNode): boolean =>
        nodeDirect(node).length > 0 ||
        (node.children || []).some((child) => nodeHasMatch(child))
      const walk = (nodes: KnowledgeFolderNode[], depth: number) => {
        for (const node of nodes) {
          if (query && !nodeHasMatch(node)) continue
          const key = `${kbId}:${node.path}`
          const direct = nodeDirect(node)
          const children = node.children || []
          const hasChildren = children.length > 0 || direct.length > 0
          const expanded = query ? true : expandedFolders.value.includes(key)
          rows.push({
            key,
            kind: 'folder',
            depth,
            label: node.name || node.path,
            count: node.total_count ?? node.document_count ?? direct.length,
            hasChildren,
            expanded,
          })
          if (!expanded) continue
          walk(children, depth + 1)
          const sortedDocs = direct
            .slice()
            .sort((a, b) => a.title.localeCompare(b.title, 'zh-Hans-CN', { numeric: true }))
          for (const doc of sortedDocs) if (!placed.has(doc.id)) placeDoc(doc, depth + 1)
        }
      }
      walk(tree.folders, baseDepth)
    } else {
      const groups = new Map<string, DocRow[]>()
      for (const doc of kbDocs) {
        const key = doc.folderPath || ''
        const list = groups.get(key) || []
        list.push(doc)
        groups.set(key, list)
      }
      const sorted = [...groups.entries()].sort(([a], [b]) => a.localeCompare(b))
      for (const [path, docs] of sorted) {
        if (!path) continue
        for (const doc of docs) folderDocIds.add(doc.id)
        const key = `${kbId}:path:${path}`
        const expanded = query ? true : expandedFolders.value.includes(key)
        rows.push({
          key,
          kind: 'folder',
          depth: baseDepth,
          label: path,
          count: docs.length,
          hasChildren: true,
          expanded,
        })
        if (expanded) {
          for (const doc of docs
            .slice()
            .sort((a, b) => a.title.localeCompare(b.title, 'zh-Hans-CN', { numeric: true }))) {
            if (!placed.has(doc.id)) placeDoc(doc, baseDepth + 1)
          }
        }
      }
    }
    const remaining = kbDocs
      .filter((doc) => !placed.has(doc.id) && !folderDocIds.has(doc.id))
      .sort((a, b) => a.title.localeCompare(b.title, 'zh-Hans-CN', { numeric: true }))
    for (const doc of remaining) placeDoc(doc, baseDepth)
  }
  return rows
})
const canSend = computed(() => Boolean(activeSession.value) && !streaming.value)

// ---- loading --------------------------------------------------------------
async function loadModels() {
  try {
    const all = await listModels('KnowledgeQA')
    models.value = Array.isArray(all) ? all : []
    if (!newSessionForm.modelId && models.value.length) {
      newSessionForm.modelId = String(models.value[0].id || '')
    }
  } catch {
    models.value = []
  }
}

async function loadKnowledgeBases() {
  try {
    const response = await listKnowledgeBases({ page: 1, page_size: 200 } as never)
    const body = response as unknown as { data?: KnowledgeBaseOption[] | { data?: KnowledgeBaseOption[] } }
    const raw = body?.data
    const list = (Array.isArray(raw) ? raw : raw?.data) || []
    knowledgeBases.value = list.filter((kb) => kb.type !== 'faq')
  } catch {
    knowledgeBases.value = []
  }
}

function mergeSession(list: AgentWorkspaceSession[], session: AgentWorkspaceSession) {
  const index = list.findIndex((item) => item.id === session.id)
  if (index >= 0) list[index] = session
  else list.push(session)
}

async function loadWorkspaces() {
  sessionsLoading.value = true
  try {
    const response = await listAgentWorkspaces()
    workspaces.value = response.data || []
    const entries = await Promise.all(
      workspaces.value.map(async (workspace) => {
        const result = await listAgentWorkspaceSessions({
          workspace_id: workspace.id,
          page: 1,
          page_size: 100,
        })
        return [workspace.id, result.data || []] as const
      }),
    )
    const map: Record<string, AgentWorkspaceSession[]> = {}
    for (const [workspaceID, list] of entries) map[workspaceID] = list
    workspaceSessions.value = map
    const ids = workspaces.value.map((workspace) => workspace.id)
    expandedWorkspaces.value = expandedWorkspaces.value.filter((id) => ids.includes(id))
    if (!expandedWorkspaces.value.length && ids.length) {
      expandedWorkspaces.value = [ids[0]]
    }
    if (selectedWorkspaceId.value && !ids.includes(selectedWorkspaceId.value)) {
      selectedWorkspaceId.value = ''
    }
  } catch (error: unknown) {
    MessagePlugin.error(error instanceof Error ? error.message : t('agentWorkspace.sessionLoadFailed'))
  } finally {
    sessionsLoading.value = false
  }
}

async function loadDocuments() {
  const kbIds = scopeKbIds.value
  if (!kbIds.length) {
    documents.value = []
    folderTrees.value = {}
    return
  }
  const loads = await Promise.all(
    kbIds.map(async (kbId) => {
      const [filesResult, foldersResult] = await Promise.allSettled([
        listKnowledgeFiles(kbId, { page: 1, page_size: 200 }),
        listKnowledgeFolders(kbId),
      ])
      const docs: DocRow[] = []
      if (filesResult.status === 'fulfilled') {
        const list =
          (filesResult.value as unknown as { data?: Array<Record<string, unknown>> }).data || []
        for (const doc of list) {
          docs.push({
            id: String(doc.id || ''),
            title: String(doc.title || doc.file_name || doc.id || ''),
            fileName: String(doc.file_name || ''),
            folderPath: String(doc.folder_path || ''),
            folderId: String(doc.folder_id || ''),
            knowledgeBaseId: kbId,
            parseStatus: String(doc.parse_status || ''),
            syncStatus: String(doc.engine_sync_status || ''),
          })
        }
      }
      const tree =
        foldersResult.status === 'fulfilled'
          ? ((foldersResult.value as unknown as { data?: KnowledgeFolderTree }).data || null)
          : null
      return { kbId, docs, tree }
    }),
  )
  const rows: DocRow[] = []
  const trees: Record<string, KnowledgeFolderTree | null> = {}
  for (const load of loads) {
    rows.push(...load.docs)
    trees[load.kbId] = load.tree
  }
  folderTrees.value = trees
  documents.value = rows.filter((row) => row.id)
  for (const tab of docTabs.value) {
    const row = documents.value.find((doc) => doc.id === tab.id)
    if (row) tab.title = row.title || row.fileName
  }
}

let lastFocusRefresh = 0
async function onWindowFocus() {
  if (Date.now() - lastFocusRefresh < 2000) return
  lastFocusRefresh = Date.now()
  if (!activeSession.value || streaming.value) return
  try {
    await loadDocuments()
    const editorBusy = hasDraftChanges.value || draftSaveState.value === 'saving'
    if (currentDocId.value && !editorBusy) await loadDocContent()
  } catch {
    // focus refresh is best-effort
  }
}

async function loadDocContent() {
  if (!currentDocId.value) {
    currentDoc.value = null
    currentVersions.value = []
    return
  }
  const docID = currentDocId.value
  try {
    const response = await getKnowledgeContent(docID)
    if (currentDocId.value !== docID) return
    currentDoc.value = response.data
    editorContent.value = response.data.markdown || ''
    draftBaseVersionId.value = response.data.version?.id || ''
    draftSaveState.value = 'saved'
    hasDraftChanges.value = false
    await Promise.all([loadVersions(), loadDocDraft(docID)])
    const tab = docTabs.value.find((item) => item.id === docID)
    if (tab) tab.dirty = hasDraftChanges.value
  } catch (error: unknown) {
    currentDoc.value = null
    MessagePlugin.error(error instanceof Error ? error.message : t('agentWorkspace.loadDocFailed'))
  }
}

async function loadDocDraft(docID: string) {
  try {
    const response = await getDocDraft(docID)
    if (currentDocId.value !== docID) return
    if (response.data?.content) {
      editorContent.value = response.data.content
      draftBaseVersionId.value =
        response.data.base_version_id || currentDoc.value?.version?.id || ''
      hasDraftChanges.value = response.data.content !== (currentDoc.value?.markdown || '')
      draftSaveState.value = 'saved'
      draftLocked.value = response.data.locked === true
      draftConflict.value = response.data.conflict || null
      draftLatestLabel.value =
        response.data.latest_version_label || currentDoc.value?.version?.version_label || ''
    } else {
      resetMergeState()
    }
  } catch (error: unknown) {
    const status = (error as { status?: number; $httpStatus?: number })?.status ??
      (error as { $httpStatus?: number })?.$httpStatus
    if (status !== 404) {
      MessagePlugin.warning(
        error instanceof Error ? error.message : t('agentWorkspace.draftLoadFailed'),
      )
    }
  }
}

function onEditorChange(value: string) {
  if (value === editorContent.value) return
  editorContent.value = value
  if (!currentDocId.value) return
  hasDraftChanges.value = true
  const tab = docTabs.value.find((item) => item.id === currentDocId.value)
  if (tab) tab.dirty = true
  scheduleDraftSave()
}

function scheduleDraftSave() {
  if (draftSaveTimer) clearTimeout(draftSaveTimer)
  draftSaveTimer = setTimeout(() => {
    void saveDraftNow()
  }, 1200)
}

async function saveDraftNow(): Promise<boolean> {
  const docID = currentDocId.value
  if (!docID || !hasDraftChanges.value) return true
  if (draftSaveTimer) {
    clearTimeout(draftSaveTimer)
    draftSaveTimer = null
  }
  const seq = ++draftSaveSeq
  draftSaveState.value = 'saving'
  try {
    await saveDocDraft(docID, {
      content: editorContent.value,
      base_version_id: draftBaseVersionId.value,
    })
    if (seq === draftSaveSeq && currentDocId.value === docID) {
      draftSaveState.value = 'saved'
    }
    return true
  } catch (error: unknown) {
    if (seq === draftSaveSeq) draftSaveState.value = 'error'
    MessagePlugin.error(
      error instanceof Error ? error.message : t('agentWorkspace.draftSaveFailed'),
    )
    return false
  }
}

async function flushDraft() {
  if (draftSaveTimer) {
    clearTimeout(draftSaveTimer)
    draftSaveTimer = null
  }
  if (hasDraftChanges.value) await saveDraftNow()
}

async function submitDraft() {
  const docID = currentDocId.value
  if (!docID || !hasDraftChanges.value || draftSaveState.value === 'saving') return
  const saved = await saveDraftNow()
  if (!saved) return
  try {
    await commitDocDraft(docID, {
      content: editorContent.value,
      base_version_id: draftBaseVersionId.value,
      message: t('agentWorkspace.manualEditMessage'),
    })
    hasDraftChanges.value = false
    draftSaveState.value = 'saved'
    await loadDocContent()
    MessagePlugin.success(t('agentWorkspace.submitDraftSuccess'))
  } catch (error: unknown) {
    const status = (error as { status?: number; $httpStatus?: number })?.status ??
      (error as { $httpStatus?: number })?.$httpStatus
    if (status === 409) {
      showDraftConflict(error instanceof Error ? error.message : t('agentWorkspace.draftConflict'))
      return
    }
    MessagePlugin.error(
      error instanceof Error ? error.message : t('agentWorkspace.submitDraftFailed'),
    )
  }
}

function resetMergeState() {
  mergeMode.value = false
  mergeSaving.value = false
  draftLocked.value = false
  draftConflict.value = null
  draftLatestLabel.value = ''
  draftConflictDiff.value = []
}

async function activateDraftMerge() {
  const docID = currentDocId.value
  if (!docID) return
  try {
    mergeSaving.value = true
    const response = await activateDocDraftConflict(docID)
    editorContent.value = response.data.draft.content
    draftBaseVersionId.value = response.data.draft.base_version_id
    draftConflict.value = response.data.conflict || response.data.draft.conflict || null
    draftLatestLabel.value =
      response.data.latest_version?.version_label || response.data.draft.latest_version_label || ''
    draftConflictDiff.value = draftConflict.value
      ? diffGazeLines(draftConflict.value.content, response.data.latest_content ?? editorContent.value)
      : []
    draftLocked.value = false
    mergeMode.value = Boolean(draftConflict.value)
    hasDraftChanges.value = false
    draftSaveState.value = 'saved'
  } catch (error: unknown) {
    MessagePlugin.error(error instanceof Error ? error.message : t('agentWorkspace.draftMergeFailed'))
  } finally {
    mergeSaving.value = false
  }
}

async function submitMergedDraft() {
  const docID = currentDocId.value
  if (!docID) return
  try {
    mergeSaving.value = true
    if (hasDraftChanges.value) {
      const saved = await saveDraftNow()
      if (!saved) return
      await commitDocDraft(docID, {
        content: editorContent.value,
        base_version_id: draftBaseVersionId.value,
        message: t('agentWorkspace.manualEditMessage'),
      })
    } else {
      await deleteDocDraft(docID)
    }
    resetMergeState()
    await loadDocContent()
    MessagePlugin.success(t('agentWorkspace.submitDraftSuccess'))
  } catch (error: unknown) {
    MessagePlugin.error(error instanceof Error ? error.message : t('agentWorkspace.submitDraftFailed'))
  } finally {
    mergeSaving.value = false
  }
}

function discardDraftConflict() {
  const docID = currentDocId.value
  if (!docID) return
  const dialog = DialogPlugin.confirm({
    header: t('agentWorkspace.draftDiscardConfirmTitle'),
    body: t('agentWorkspace.draftDiscardConfirmBody'),
    theme: 'warning',
    confirmBtn: t('agentWorkspace.draftDiscard'),
    cancelBtn: t('common.cancel'),
    onConfirm: async () => {
      dialog.hide()
      try {
        await deleteDocDraft(docID)
      } catch (error: unknown) {
        MessagePlugin.error(
          error instanceof Error ? error.message : t('agentWorkspace.draftDiscardFailed'),
        )
        return
      }
      resetMergeState()
      await loadDocContent()
    },
  })
}

async function askGazeMerge() {
  const docID = currentDocId.value
  if (!docID) return
  if (effectiveWriteMode.value === 'plan') {
    planExecutionMode.value = 'approve'
    const confirmed = await new Promise<boolean>((resolve) => {
      const dialog = DialogPlugin.confirm({
        header: t('agentWorkspace.planModeMergeTitle'),
        body: t('agentWorkspace.planModeMergeBody'),
        theme: 'warning',
        confirmBtn: t('common.confirm'),
        cancelBtn: t('common.cancel'),
        onConfirm: () => { dialog.hide(); resolve(true) },
        onCancel: () => { dialog.hide(); resolve(false) },
        onClose: () => resolve(false),
      })
    })
    if (!confirmed) return
    await changeSessionWriteMode('approve')
  }
  if (!(await saveDraftNow())) return
  mergeMode.value = false
  await send(t('agentWorkspace.gazeMergeQuery'), undefined, docID)
}

function showDraftConflict(message: string) {
  const dialog = DialogPlugin.confirm({
    header: t('agentWorkspace.draftConflict'),
    body: message,
    theme: 'warning',
    confirmBtn: t('agentWorkspace.loadLatestVersion'),
    cancelBtn: t('common.cancel'),
    onConfirm: async () => {
      dialog.hide()
      const docID = currentDocId.value
      if (docID) await deleteDocDraft(docID).catch(() => undefined)
      await loadDocContent()
    },
  })
}

function handleAskGaze(payload: { text: string }) {
  if (!activeSession.value) {
    MessagePlugin.warning(t('agentWorkspace.selectSessionFirst'))
    return
  }
  const text = payload.text.trim()
  if (!text) return
  draft.value = draft.value ? `${draft.value}

${text}` : text
}

async function loadVersions() {
  if (!currentDocId.value) {
    currentVersions.value = []
    return
  }
  try {
    const response = await listDocVersions(currentDocId.value)
    currentVersions.value = response.data?.versions || []
  } catch {
    currentVersions.value = []
  }
}

async function loadMessages() {
  const session = activeSession.value
  if (!session) {
    historyMessages.value = []
    messageEvents.value = new Map()
    return
  }
  try {
    const response = await loadAgentWorkspaceMessages(session.id, { page: 1, page_size: 200 })
    const messages = response.data?.messages || []
    historyMessages.value = messages
    const map = new Map<string, WorkspaceStreamItem[]>()
    for (const message of messages) {
      if (message.role === 'assistant') {
        map.set(message.id, eventsFromAgentSteps(message.agent_steps))
      }
    }
    messageEvents.value = map
    await nextTick()
    scrollChatToBottom(true)
    maybeResumeTurn()
  } catch (error: unknown) {
    MessagePlugin.error(error instanceof Error ? error.message : t('agentWorkspace.sessionLoadFailed'))
  }
}

async function selectSession(session: AgentWorkspaceSession) {
  if (currentDocId.value && hasDraftChanges.value) await flushDraft()
  cancelStream()
  activeSession.value = session
  selectedWorkspaceId.value = session.workspace_id
  if (!expandedWorkspaces.value.includes(session.workspace_id)) {
    expandedWorkspaces.value = [...expandedWorkspaces.value, session.workspace_id]
  }
  currentDocId.value = ''
  currentDoc.value = null
  currentVersions.value = []
  docTabs.value = []
  liveTurn.value = null
  resetMergeState()
  editorContent.value = ''
  draftBaseVersionId.value = ''
  draftSaveState.value = 'saved'
  hasDraftChanges.value = false
  previewDiff.value = null
  await Promise.all([loadDocuments(), loadMessages()])
}

async function openSessionFromHistory(session: AgentWorkspaceSession) {
  historyDialogVisible.value = false
  await requestSelectSession(session)
}

async function requestSelectSession(session: AgentWorkspaceSession) {
  if (activeSession.value?.id === session.id) return
  if (!streaming.value) {
    await selectSession(session)
    return
  }
  const dialog = DialogPlugin.confirm({
    header: t('agentWorkspace.switchWhileStreamingTitle'),
    body: t('agentWorkspace.switchWhileStreamingBody'),
    theme: 'warning',
    confirmBtn: t('agentWorkspace.switchWhileStreamingConfirm'),
    cancelBtn: t('common.cancel'),
    onConfirm: async () => {
      dialog.hide()
      await selectSession(session)
    },
  })
}

async function selectDoc(docId: string) {
  if (!docId) return
  editorCollapsed.value = false
  if (!docTabs.value.some((tab) => tab.id === docId)) {
    const row = documents.value.find((doc) => doc.id === docId)
    docTabs.value.push({ id: docId, title: row?.title || row?.fileName || docId, dirty: false })
  }
  await activateTab(docId)
}

// ---- multi-document editor tabs ------------------------------------------
async function activateTab(docId: string) {
  if (!docId) return
  editorCollapsed.value = false
  planTabActive.value = false
  if (docId === currentDocId.value) {
    void scrollActiveTabIntoView()
    return
  }
  if (currentDocId.value && hasDraftChanges.value) await flushDraft()
  resetMergeState()
  editorContent.value = ''
  draftBaseVersionId.value = ''
  draftSaveState.value = 'saved'
  hasDraftChanges.value = false
  currentDocId.value = docId
  await loadDocContent()
  void scrollActiveTabIntoView()
}

async function closeTab(docId: string) {
  const index = docTabs.value.findIndex((tab) => tab.id === docId)
  if (index < 0) return
  const wasActive = docId === currentDocId.value
  if (wasActive && hasDraftChanges.value) await flushDraft()
  docTabs.value.splice(index, 1)
  if (!wasActive) return
  const next = docTabs.value[Math.min(index, docTabs.value.length - 1)]
  if (next) {
    currentDocId.value = next.id
    await loadDocContent()
    void scrollActiveTabIntoView()
    return
  }
  currentDocId.value = ''
  currentDoc.value = null
  currentVersions.value = []
  editorContent.value = ''
  draftBaseVersionId.value = ''
  draftSaveState.value = 'saved'
  hasDraftChanges.value = false
  resetMergeState()
}

function onTabsWheel(event: WheelEvent) {
  const container = tabsScrollRef.value
  if (!container || container.scrollWidth <= container.clientWidth) return
  const delta = Math.abs(event.deltaY) > Math.abs(event.deltaX) ? event.deltaY : event.deltaX
  container.scrollLeft += delta
  event.preventDefault()
}

async function scrollActiveTabIntoView() {
  await nextTick()
  const container = tabsScrollRef.value
  if (!container) return
  const active = container.querySelector('.agent-tab.is-active') as HTMLElement | null
  if (!active) return
  const left = active.offsetLeft
  const right = left + active.offsetWidth
  if (left < container.scrollLeft) container.scrollLeft = left
  else if (right > container.scrollLeft + container.clientWidth) container.scrollLeft = right - container.clientWidth
}

// ---- workspace / session dialogs -----------------------------------------
function toggleWorkspace(workspaceID: string) {
  expandedWorkspaces.value = expandedWorkspaces.value.includes(workspaceID)
    ? expandedWorkspaces.value.filter((item) => item !== workspaceID)
    : [...expandedWorkspaces.value, workspaceID]
  if (!activeSession.value) selectedWorkspaceId.value = workspaceID
}

function openWorkspaceDialog(workspace?: AgentWorkspace) {
  if (!knowledgeBases.value.length) void loadKnowledgeBases()
  workspaceForm.id = workspace?.id || ''
  workspaceForm.title = workspace?.title || ''
  workspaceForm.kbIds = workspace ? [...workspace.knowledge_base_ids] : []
  workspaceDialogVisible.value = true
}

function toggleWorkspaceKb(id: string) {
  workspaceForm.kbIds = workspaceForm.kbIds.includes(id)
    ? workspaceForm.kbIds.filter((item) => item !== id)
    : [...workspaceForm.kbIds, id]
}

async function submitWorkspace() {
  if (!workspaceForm.kbIds.length) {
    MessagePlugin.warning(t('agentWorkspace.workspaceKbRequired'))
    return
  }
  workspaceSaving.value = true
  try {
    const payload = {
      title: workspaceForm.title.trim() || undefined,
      knowledge_base_ids: workspaceForm.kbIds,
    }
    if (workspaceForm.id) {
      const response = await updateAgentWorkspace(workspaceForm.id, payload)
      workspaceDialogVisible.value = false
      await loadWorkspaces()
      if (activeSession.value && activeSession.value.workspace_id === response.data.id) {
        const refreshed = workspaceSessions.value[response.data.id]?.find(
          (item) => item.id === activeSession.value?.id,
        )
        if (refreshed) activeSession.value = refreshed
        await loadDocuments()
      }
    } else {
      const response = await createAgentWorkspace(payload)
      workspaceDialogVisible.value = false
      activeSession.value = null
      historyMessages.value = []
      messageEvents.value = new Map()
      currentDocId.value = ''
      currentDoc.value = null
      selectedWorkspaceId.value = response.data.id
      await loadWorkspaces()
      if (!expandedWorkspaces.value.includes(response.data.id)) {
        expandedWorkspaces.value = [...expandedWorkspaces.value, response.data.id]
      }
      await loadDocuments()
    }
  } catch (error: unknown) {
    MessagePlugin.error(
      error instanceof Error ? error.message : t('agentWorkspace.workspaceCreateFailed'),
    )
  } finally {
    workspaceSaving.value = false
  }
}

function removeWorkspace(workspace: AgentWorkspace) {
  const dialog = DialogPlugin.confirm({
    header: t('agentWorkspace.deleteWorkspace'),
    body: t('agentWorkspace.deleteWorkspaceConfirm', { name: workspace.title }),
    theme: 'warning',
    confirmBtn: t('common.delete'),
    cancelBtn: t('common.cancel'),
    onConfirm: async () => {
      dialog.hide()
      try {
        await deleteAgentWorkspace(workspace.id)
        if (activeSession.value?.workspace_id === workspace.id) {
          activeSession.value = null
          historyMessages.value = []
          messageEvents.value = new Map()
          currentDocId.value = ''
          currentDoc.value = null
        }
        await loadWorkspaces()
        await loadDocuments()
      } catch (error: unknown) {
        MessagePlugin.error(error instanceof Error ? error.message : t('agentWorkspace.deleteFailed'))
      }
    },
  })
}

function openNewSessionFromTopbar() {
  const workspace =
    workspaces.value.find((item) => item.id === activeWorkspaceId.value) || workspaces.value[0]
  if (!workspace) {
    openWorkspaceDialog()
    return
  }
  selectedWorkspaceId.value = workspace.id
  if (!expandedWorkspaces.value.includes(workspace.id)) {
    expandedWorkspaces.value = [...expandedWorkspaces.value, workspace.id]
  }
  openNewSessionDialog(workspace)
}

function openNewSessionDialog(workspace: AgentWorkspace) {
  if (!models.value.length) void loadModels()
  workspaceForNewSession.value = workspace
  newSessionForm.title = ''
  if (!newSessionForm.modelId && models.value.length) {
    newSessionForm.modelId = String(models.value[0].id || '')
  }
  newSessionDialogVisible.value = true
}

async function submitNewSession() {
  const workspace = workspaceForNewSession.value
  if (!workspace) return
  newSessionSaving.value = true
  try {
    const response = await createAgentWorkspaceSessionInWorkspace(workspace.id, {
      title: newSessionForm.title.trim() || undefined,
      model_id: newSessionForm.modelId || undefined,
    })
    newSessionDialogVisible.value = false
    await loadWorkspaces()
    await requestSelectSession(response.data)
  } catch (error: unknown) {
    MessagePlugin.error(error instanceof Error ? error.message : t('agentWorkspace.createFailed'))
  } finally {
    newSessionSaving.value = false
  }
}

function removeSession(session: AgentWorkspaceSession) {
  const dialog = DialogPlugin.confirm({
    header: t('agentWorkspace.deleteSession'),
    body: t('agentWorkspace.deleteSessionConfirm'),
    theme: 'warning',
    confirmBtn: t('common.delete'),
    cancelBtn: t('common.cancel'),
    onConfirm: async () => {
      dialog.hide()
      try {
        await deleteAgentWorkspaceSession(session.id)
        if (activeSession.value?.id === session.id) {
          activeSession.value = null
          historyMessages.value = []
          messageEvents.value = new Map()
          currentDocId.value = ''
          currentDoc.value = null
        }
        await loadWorkspaces()
        await loadDocuments()
      } catch (error: unknown) {
        MessagePlugin.error(error instanceof Error ? error.message : t('agentWorkspace.deleteFailed'))
      }
    },
  })
}

function openSessionMenu(event: MouseEvent, session: AgentWorkspaceSession) {
  const width = 176
  const height = 132
  sessionMenu.x = Math.max(8, Math.min(event.clientX, window.innerWidth - width - 8))
  sessionMenu.y = Math.max(8, Math.min(event.clientY, window.innerHeight - height - 8))
  sessionMenu.session = session
  sessionMenu.visible = true
}

function closeSessionMenu() {
  sessionMenu.visible = false
  sessionMenu.session = null
}

function toggleSessionPinFromMenu() {
  const session = sessionMenu.session
  closeSessionMenu()
  if (session) void toggleSessionPin(session)
}

function renameSessionFromMenu() {
  const session = sessionMenu.session
  closeSessionMenu()
  if (session) openRenameSessionDialog(session)
}

function deleteSessionFromMenu() {
  const session = sessionMenu.session
  closeSessionMenu()
  if (session) removeSession(session)
}

function onSessionMenuPointerDown(event: PointerEvent) {
  if (!sessionMenu.visible) return
  const target = event.target as HTMLElement | null
  if (target?.closest('.agent-session-menu')) return
  closeSessionMenu()
}

function onSessionMenuKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape') closeSessionMenu()
}

function openRenameSessionDialog(session: AgentWorkspaceSession) {
  renameSessionTarget.value = session
  renameSessionTitle.value = session.title
  renameSessionDialogVisible.value = true
}

async function submitRenameSession() {
  const session = renameSessionTarget.value
  const title = renameSessionTitle.value.trim()
  if (!session || !title) return
  renameSessionSaving.value = true
  try {
    const response = await updateAgentWorkspaceSession(session.id, { title })
    renameSessionDialogVisible.value = false
    mergeSession(workspaceSessions.value[session.workspace_id] || [], response.data)
    if (activeSession.value?.id === session.id) activeSession.value = response.data
  } catch (error: unknown) {
    MessagePlugin.error(error instanceof Error ? error.message : t('agentWorkspace.createFailed'))
  } finally {
    renameSessionSaving.value = false
  }
}

async function toggleSessionPin(session: AgentWorkspaceSession) {
  try {
    const response = await updateAgentWorkspaceSession(session.id, { is_pinned: !session.is_pinned })
    mergeSession(workspaceSessions.value[session.workspace_id] || [], response.data)
    if (activeSession.value?.id === session.id) activeSession.value = response.data
    await loadWorkspaces()
  } catch (error: unknown) {
    MessagePlugin.error(error instanceof Error ? error.message : t('agentWorkspace.createFailed'))
  }
}

async function changeSessionModel(value: string) {
  const session = activeSession.value
  if (!session || !value || value === session.model_id) return
  try {
    const response = await updateAgentWorkspaceSession(session.id, { model_id: value })
    activeSession.value = response.data
    mergeSession(workspaceSessions.value[session.workspace_id] || [], response.data)
  } catch (error: unknown) {
    MessagePlugin.error(error instanceof Error ? error.message : t('agentWorkspace.createFailed'))
  }
}

async function changeSessionSkill(value: string) {
  const session = activeSession.value
  if (!session || value === (session.skill_id || '')) return
  try {
    const response = await updateAgentWorkspaceSession(session.id, { skill_id: value })
    activeSession.value = response.data
    mergeSession(workspaceSessions.value[session.workspace_id] || [], response.data)
  } catch (error: unknown) {
    MessagePlugin.error(error instanceof Error ? error.message : t('agentWorkspace.createFailed'))
  }
}

async function changeSessionWriteMode(value: string) {
  const session = activeSession.value
  if (!session || !['plan', 'approve', 'full'].includes(value) || value === (session.write_mode || '')) return
  try {
    const response = await updateAgentWorkspaceSession(session.id, { write_mode: value })
    activeSession.value = response.data
    mergeSession(workspaceSessions.value[session.workspace_id] || [], response.data)
  } catch (error: unknown) {
    writeModeKey.value++
    MessagePlugin.error(
      error instanceof Error ? error.message : t('agentWorkspace.writeModeChangeFailed'),
    )
  }
}

// ---- plan mode ------------------------------------------------------------
const planReadOnly = computed(() => {
  const status = activePlan.value?.status
  return status !== 'draft'
})
const planDoneCount = computed(
  () => activePlan.value?.steps.filter((step) => step.status === 'done').length || 0,
)
const planCurrentStepIndex = computed(() => {
  const steps = activePlan.value?.steps || []
  const active = steps.find((step) => step.status === 'in_progress')
  if (active) return active.index
  const next = steps.find((step) => step.status !== 'done')
  return next ? next.index : -1
})
const planCurrentStep = computed(
  () => activePlan.value?.steps.find((step) => step.index === planCurrentStepIndex.value) || null,
)
function planStepMark(step: AgentPlanStep): string {
  if (step.status === 'done') return '✓'
  if (step.status === 'blocked') return '!'
  if (step.status === 'waiting_confirm') return '…'
  return String(step.index + 1)
}
function planStepHint(step: AgentPlanStep): string {
  if (step.status === 'waiting_confirm') return t('agentWorkspace.planStepWaiting')
  if (step.status === 'blocked') return t('agentWorkspace.planStepBlocked')
  if (step.status === 'in_progress') return t('agentWorkspace.planStepInProgress')
  return ''
}

function applyPlan(view: AgentPlan | undefined | null) {
  if (!view) return
  activePlan.value = view
  planContent.value = view.content || ''
}

let planLoadSeq = 0

async function loadSessionPlan(sessionID: string) {
  const seq = ++planLoadSeq
  activePlan.value = null
  planContent.value = ''
  if (!sessionID) {
    planTabActive.value = false
    return
  }
  try {
    const response = await listAgentPlans(sessionID)
    if (seq !== planLoadSeq) return
    const first = response.data?.[0]
    if (!first) {
      planTabActive.value = false
      return
    }
    const detail = await getAgentPlan(first.id)
    if (seq !== planLoadSeq) return
    applyPlan(detail.data)
  } catch {
    // keep the cleared state; the plan tab is optional
  }
}

function onPlanContentChange(value: string) {
  if (planReadOnly.value) return
  planContent.value = value
  if (planSaveTimer) clearTimeout(planSaveTimer)
  planSaveTimer = setTimeout(() => {
    planSaveTimer = null
    void savePlanContent()
  }, 800)
}

async function savePlanContent(): Promise<boolean> {
  if (planSaveTimer) {
    clearTimeout(planSaveTimer)
    planSaveTimer = null
  }
  const plan = activePlan.value
  if (!plan || planReadOnly.value) return true
  const content = planContent.value
  try {
    planSaving.value = true
    const response = await updateAgentPlan(plan.id, content)
    if (activePlan.value?.id !== plan.id) return true
    if (planContent.value === content) {
      applyPlan(response.data)
    } else {
      // Newer keystrokes landed while the request was in flight; keep them.
      activePlan.value = { ...response.data, content: planContent.value }
    }
    return true
  } catch (error: unknown) {
    MessagePlugin.error(error instanceof Error ? error.message : t('agentWorkspace.planSaveFailed'))
    return false
  } finally {
    planSaving.value = false
  }
}

async function savePlanVersion() {
  const plan = activePlan.value
  if (!plan || planReadOnly.value) return
  if (!(await savePlanContent())) return
  try {
    planSaving.value = true
    const response = await saveAgentPlanRevision(plan.id)
    if (activePlan.value?.id !== plan.id) return
    applyPlan(response.data)
    MessagePlugin.success(t('agentWorkspace.planRevisionSaved'))
  } catch (error: unknown) {
    MessagePlugin.error(error instanceof Error ? error.message : t('agentWorkspace.planSaveFailed'))
  } finally {
    planSaving.value = false
  }
}

function requestPlanApproval() {
  if (!activePlan.value || activePlan.value.status !== 'draft') return
  planExecutionMode.value = 'approve'
  planApproveVisible.value = true
}

async function approvePlan() {
  const plan = activePlan.value
  if (!plan) return
  if (!(await savePlanContent())) return
  try {
    planSaving.value = true
    const response = await approveAgentPlan(plan.id, planExecutionMode.value)
    applyPlan(response.data)
    planApproveVisible.value = false
    openPlanTab()
    await changeSessionWriteMode(planExecutionMode.value)
    await send(t('agentWorkspace.planExecuteQuery'), plan.id)
  } catch (error: unknown) {
    MessagePlugin.error(error instanceof Error ? error.message : t('agentWorkspace.planApproveFailed'))
  } finally {
    planSaving.value = false
  }
}

async function continuePlan() {
  const plan = activePlan.value
  if (!plan) return
  openPlanTab()
  await send(t('agentWorkspace.planContinueQuery'), plan.id)
}

async function rejectPlan() {
  const plan = activePlan.value
  if (!plan) return
  try {
    const response = await rejectAgentPlan(plan.id)
    applyPlan(response.data)
  } catch (error: unknown) {
    MessagePlugin.error(error instanceof Error ? error.message : t('agentWorkspace.planRejectFailed'))
  }
}

function requestPlanRevision() {
  if (!activePlan.value) return
  draft.value = t('agentWorkspace.planRevisionPrompt', { title: activePlan.value.title })
  composerInputRef.value?.focus?.()
}

async function refreshActivePlan() {
  if (!activePlan.value) return
  try {
    const response = await getAgentPlan(activePlan.value.id)
    applyPlan(response.data)
  } catch {
    // keep the previous view
  }
}

watch(
  () => activeSession.value?.id,
  (sessionID) => {
    planTabActive.value = false
    void loadSessionPlan(sessionID || '')
    void connectSessionPending(sessionID || '')
  },
)

// ---- slash skill menu -----------------------------------------------------
const modeMenuRef = ref<HTMLElement | null>(null)
const modeMenuOpen = ref(false)
const writeModeOptions = computed(() => [
  {
    value: 'approve',
    title: 'Ask before edits',
    description: t('agentWorkspace.modeAskDesc'),
    icon: GesturePressIcon,
  },
  {
    value: 'full',
    title: 'Edit automatically',
    description: t('agentWorkspace.modeFullDesc'),
    icon: CodeIcon,
  },
  {
    value: 'plan',
    title: 'Plan mode',
    description: t('agentWorkspace.modePlanDesc'),
    icon: TaskIcon,
  },
])
const currentModeOption = computed(
  () => writeModeOptions.value.find((option) => option.value === effectiveWriteMode.value) || writeModeOptions.value[0],
)

function closeModeMenu() {
  modeMenuOpen.value = false
}

function toggleModeMenu() {
  if (streaming.value || !activeSession.value) return
  modeMenuOpen.value = !modeMenuOpen.value
}

async function selectWriteMode(value: string) {
  closeModeMenu()
  await changeSessionWriteMode(value)
}

function cycleWriteMode() {
  const order = writeModeOptions.value.map((option) => option.value)
  const index = order.indexOf(effectiveWriteMode.value)
  const next = order[(index + 1) % order.length]
  void changeSessionWriteMode(next)
}

function onModeMenuPointerDown(event: PointerEvent) {
  if (!modeMenuOpen.value) return
  if (modeMenuRef.value?.contains(event.target as Node)) return
  closeModeMenu()
}

function toggleSkillMenu() {
  if (!activeSession.value) return
  if (skillMenuOpen.value) {
    closeSkillMenu()
    return
  }
  closeModeMenu()
  openSkillMenu()
}

function onComposerKeydown(event: KeyboardEvent) {
  if (event.isComposing) return
  if (event.key === '/' && !draft.value) {
    if (activeSession.value) {
      event.preventDefault()
      openSkillMenu()
    }
    return
  }
  if (event.key === 'Escape' && skillMenuOpen.value) {
    event.preventDefault()
    closeSkillMenu(true)
    return
  }
  if (event.key === 'Escape' && modeMenuOpen.value) {
    event.preventDefault()
    closeModeMenu()
    return
  }
  if (event.key === 'Tab' && event.shiftKey && activeSession.value && !streaming.value) {
    event.preventDefault()
    closeModeMenu()
    cycleWriteMode()
    return
  }
  if (event.key === 'Enter' && !event.shiftKey && !event.ctrlKey && !event.metaKey && !event.altKey) {
    event.preventDefault()
    void send()
  }
}

function openSkillMenu() {
  if (!activeSession.value) return
  closeModeMenu()
  skillMenuOpen.value = true
}

function closeSkillMenu(refocusInput = false) {
  if (!skillMenuOpen.value) return
  skillMenuOpen.value = false
  if (refocusInput) void nextTick(() => composerInputRef.value?.focus())
}

async function chooseSkillMenu(skillId: string) {
  closeSkillMenu(true)
  if (!activeSession.value) return
  await changeSessionSkill(skillId)
}

// 中文输入法会把 "/" 作为合成文本提交，keydown 被 isComposing 跳过后由这里兜底
watch(draft, (value) => {
  if (value !== '/' || skillMenuOpen.value || !activeSession.value) return
  draft.value = ''
  openSkillMenu()
})

// ---- versions -------------------------------------------------------------
async function openVersionsDialog() {
  if (!currentDocId.value) {
    MessagePlugin.warning(t('agentWorkspace.selectDocFirst'))
    return
  }
  versionsDialogVisible.value = true
  versionsView.value = 'list'
  versionsLoading.value = true
  compareData.value = null
  try {
    await loadVersions()
    const list = currentVersions.value
    compareSelection.value = list.slice(0, 2).map((version) => version.id)
  } finally {
    versionsLoading.value = false
  }
}

const comparePaneLeft = ref<HTMLElement | null>(null)
const comparePaneRight = ref<HTMLElement | null>(null)
let compareScrollSyncing = false
// Both panes scroll vertically and horizontally together; scrollbars stay
// hidden so the split view reads like a single sheet.
function onCompareScroll(side: 'left' | 'right') {
  if (compareScrollSyncing) return
  const source = side === 'left' ? comparePaneLeft.value : comparePaneRight.value
  const target = side === 'left' ? comparePaneRight.value : comparePaneLeft.value
  if (!source || !target) return
  compareScrollSyncing = true
  target.scrollTop = source.scrollTop
  target.scrollLeft = source.scrollLeft
  window.requestAnimationFrame(() => {
    compareScrollSyncing = false
  })
}

function toggleCompareSelection(versionId: string) {
  const index = compareSelection.value.indexOf(versionId)
  if (index >= 0) {
    compareSelection.value.splice(index, 1)
    return
  }
  compareSelection.value.push(versionId)
  if (compareSelection.value.length > 2) compareSelection.value.shift()
}

async function openCompareView() {
  if (compareSelection.value.length !== 2) return
  const selected = compareSelection.value
    .map((id) => currentVersions.value.find((version) => version.id === id))
    .filter((version): version is DocVersion => !!version)
  if (selected.length !== 2) return
  const [older, newer] = [...selected].sort((a, b) => a.version_seq - b.version_seq)
  compareFrom.value = older.id
  compareTo.value = newer.id
  versionsView.value = 'compare'
  await runCompare()
}

async function runCompare() {
  if (!currentDocId.value || !compareFrom.value || !compareTo.value) return
  comparing.value = true
  try {
    const response = await compareDocVersions(currentDocId.value, compareFrom.value, compareTo.value)
    compareData.value = response.data
    await nextTick()
    if (comparePaneLeft.value) comparePaneLeft.value.scrollTo(0, 0)
    if (comparePaneRight.value) comparePaneRight.value.scrollTo(0, 0)
  } catch (error: unknown) {
    MessagePlugin.error(error instanceof Error ? error.message : t('agentWorkspace.compareFailed'))
  } finally {
    comparing.value = false
  }
}

function rollbackToVersion(version: DocVersion) {
  const dialog = DialogPlugin.confirm({
    header: t('agentWorkspace.versionRollback'),
    body: t('agentWorkspace.rollbackConfirmBody', { label: version.version_label }),
    theme: 'warning',
    confirmBtn: t('agentWorkspace.versionRollback'),
    cancelBtn: t('common.cancel'),
    onConfirm: async () => {
      dialog.hide()
      await doRollback(version.id)
    },
  })
}

async function doRollback(versionId: string) {
  if (!currentDocId.value || !versionId) return
  try {
    await rollbackDocVersion(currentDocId.value, versionId)
    MessagePlugin.success(t('agentWorkspace.rollbackDone'))
    await Promise.all([loadDocContent(), loadDocuments()])
    if (versionsDialogVisible.value) await loadVersions()
  } catch (error: unknown) {
    MessagePlugin.error(error instanceof Error ? error.message : t('agentWorkspace.rollbackFailed'))
  }
}

function undoEdit(documentId: string, previousVersionId: string) {
  if (!previousVersionId) {
    MessagePlugin.warning(t('agentWorkspace.noPreviousVersion'))
    return
  }
  const dialog = DialogPlugin.confirm({
    header: t('agentWorkspace.undoEdit'),
    body: t('agentWorkspace.undoEditConfirmBody'),
    theme: 'warning',
    confirmBtn: t('agentWorkspace.versionRollback'),
    cancelBtn: t('common.cancel'),
    onConfirm: async () => {
      dialog.hide()
      if (documentId !== currentDocId.value) {
        await selectDoc(documentId)
      }
      await doRollback(previousVersionId)
    },
  })
}

async function syncPendingStatuses(ids: string[]) {
  const unique = Array.from(new Set(ids.filter(Boolean)))
  if (!unique.length) return
  const results = await Promise.allSettled(unique.map((id) => getAgentPending(id)))
  const next = { ...pendingMap.value }
  results.forEach((result, index) => {
    if (result.status === 'fulfilled' && result.value.data) {
      next[unique[index]] = result.value.data
    }
  })
  pendingMap.value = next
}

function applyPendingView(view: AgentPendingView, live = false) {
  if (!view?.id) return
  const previous = pendingMap.value[view.id]
  if (previous && previous.status === view.status) return
  pendingMap.value = { ...pendingMap.value, [view.id]: view }
  if (!live) return
  const wasOpen = !previous || previous.status === 'pending'
  if (wasOpen && previewDiff.value?.pendingId === view.id) previewDiff.value = null
  if (!wasOpen) return
  if (view.status === 'applied') {
    void refreshAfterPendingChange()
  } else if (activePlan.value) {
    void refreshActivePlan()
  }
}

async function syncSessionPending(sessionID: string) {
  try {
    const response = await listAgentSessionPending(sessionID)
    if (activeSession.value?.id !== sessionID) return
    const next: Record<string, AgentPendingView> = {}
    for (const view of response.data?.pending || []) {
      if (view?.id) next[view.id] = view
    }
    pendingMap.value = next
  } catch (error) {
    console.warn('[AgentWorkspace] load session pending failed', error)
  }
}

function closePendingEvents() {
  pendingEventsHandle?.close()
  pendingEventsHandle = null
}

async function connectSessionPending(sessionID: string) {
  closePendingEvents()
  pendingMap.value = {}
  if (!sessionID) return
  await syncSessionPending(sessionID)
  if (activeSession.value?.id !== sessionID) return
  pendingEventsHandle = streamAgentSessionPendingEvents(sessionID, {
    onEvent: (event) => {
      if (activeSession.value?.id !== sessionID) return
      if (event.type === 'pending_snapshot') {
        const next: Record<string, AgentPendingView> = {}
        for (const view of event.pending || []) {
          if (view?.id) next[view.id] = view
        }
        pendingMap.value = next
        return
      }
      if (event.type === 'pending_terminal' && event.task) {
        applyPendingView(event.task, true)
      }
    },
    onError: (error) => {
      console.warn('[AgentWorkspace] pending stream error', error)
    },
  })
}

function pendingStatusLabel(status: string): string {
  const map: Record<string, string> = {
    pending: t('agentWorkspace.pendingStatusPending'),
    applied: t('agentWorkspace.pendingStatusApplied'),
    rejected: t('agentWorkspace.pendingStatusRejected'),
    expired: t('agentWorkspace.pendingStatusExpired'),
    failed: t('agentWorkspace.pendingStatusFailed'),
  }
  return map[status] || status
}

function riskLabel(level: string): string {
  const key = `agentWorkspace.risk${String(level || '').toUpperCase()}`
  const label = t(key)
  return label === key ? level : label
}

function pendingStateClass(status: string): string {
  if (status === 'applied') return 'is-done'
  if (status === 'failed') return 'is-danger'
  if (status === 'expired' || status === 'rejected') return 'is-warn'
  return ''
}

function pendingExpiresLabel(expiresAt: string): string {
  if (!expiresAt) return ''
  const expires = new Date(expiresAt)
  if (Number.isNaN(expires.getTime())) return ''
  const remaining = expires.getTime() - Date.now()
  if (remaining <= 0) return t('agentWorkspace.pendingExpired')
  const hours = Math.floor(remaining / 3600000)
  const minutes = Math.max(1, Math.floor((remaining % 3600000) / 60000))
  return hours > 0
    ? t('agentWorkspace.pendingExpiresHoursMinutes', { hours, minutes })
    : t('agentWorkspace.pendingExpiresMinutes', { minutes })
}

function showPendingDiff(pending: { id: string; tool_name: string; planTitle: string; diffLines: LineDiffRow[] | null }) {
  if (!pending.diffLines?.length) return
  editorCollapsed.value = false
  previewDiff.value = {
    pendingId: pending.id,
    title: pending.planTitle || toolLabel(pending.tool_name),
    lines: pending.diffLines,
  }
}

async function refreshAfterPendingChange() {
  documentChangedInTurn = true
  await loadDocuments()
  if (currentDocId.value) await loadDocContent()
  await loadVersions()
  if (activePlan.value) await refreshActivePlan()
}

function confirmPending(card: { id: string; tool_name: string; risk_level: string; diff: string }) {
  const dialog = DialogPlugin.confirm({
    header: t('agentWorkspace.confirmExecute'),
    body: t('agentWorkspace.confirmExecuteBody', { risk: riskLabel(card.risk_level), diff: card.diff }),
    theme: card.risk_level === 'L3' ? 'danger' : 'warning',
    confirmBtn: t('agentWorkspace.confirmExecute'),
    cancelBtn: t('common.cancel'),
    onConfirm: async () => {
      dialog.hide()
      try {
        await confirmAgentPending(card.id)
        if (previewDiff.value?.pendingId === card.id) previewDiff.value = null
        MessagePlugin.success(t('agentWorkspace.confirmDone'))
        await syncPendingStatuses([card.id])
        await refreshAfterPendingChange()
      } catch (error: unknown) {
        const message = error instanceof Error ? error.message : String(error)
        if (message.includes('已被修改') || message.includes('409')) {
          MessagePlugin.warning(t('agentWorkspace.pendingConflictHint'))
        } else {
          MessagePlugin.error(message)
        }
        await syncPendingStatuses([card.id])
      }
    },
  })
}

function rejectPending(card: { id: string }) {
  const dialog = DialogPlugin.confirm({
    header: t('agentWorkspace.reject'),
    body: t('agentWorkspace.rejectConfirmBody'),
    theme: 'default',
    confirmBtn: t('agentWorkspace.reject'),
    cancelBtn: t('common.cancel'),
    onConfirm: async () => {
      dialog.hide()
      try {
        await rejectAgentPending(card.id)
        if (previewDiff.value?.pendingId === card.id) previewDiff.value = null
        MessagePlugin.success(t('agentWorkspace.rejectDone'))
        await syncPendingStatuses([card.id])
        if (activePlan.value) await refreshActivePlan()
      } catch (error: unknown) {
        MessagePlugin.error(error instanceof Error ? error.message : String(error))
      }
    },
  })
}

// ---- chat turn ------------------------------------------------------------
function cancelStream() {
  streamHandle?.close()
  streamHandle = null
  streaming.value = false
  liveTurn.value = null
  liveRenderedContent.value = ''
  changedDocTitlesInTurn.clear()
  documentChangedInTurn = false
}

async function prepareMergeFromRoute() {
  const docID = String(route.query.mergeDraftDoc || '')
  if (!docID) return
  await router.replace({ path: route.path })
  try {
    const content = await getKnowledgeContent(docID)
    const kbID = content.data.knowledge_base_id
    const candidates = workspaces.value
      .filter((workspace) => workspace.knowledge_base_ids.includes(kbID))
      .sort((a, b) => String(b.updated_at).localeCompare(String(a.updated_at)))
    let workspace = candidates[0]
    if (!workspace) {
      const created = await createAgentWorkspace({
        title: t('agentWorkspace.draftMergeWorkspaceTitle'),
        knowledge_base_ids: [kbID],
      })
      workspace = created.data
      await loadWorkspaces()
    }
    const sessions = await listAgentWorkspaceSessions({ workspace_id: workspace.id, page_size: 1 })
    let session = sessions.data?.[0]
    if (!session) {
      const created = await createAgentWorkspaceSessionInWorkspace(workspace.id)
      session = created.data
      await loadWorkspaces()
    }
    await selectSession(session)
    await selectDoc(docID)
    await activateDraftMerge()
  } catch (error: unknown) {
    MessagePlugin.error(error instanceof Error ? error.message : t('agentWorkspace.draftMergeFailed'))
  }
}

/** 活动图谱 / 首页抽屉的 `?session=` 落点：定位到该会话并打开。 */
async function prepareSessionFromRoute() {
  const sessionID = String(route.query.session || '')
  if (!sessionID) return
  await router.replace({ path: route.path })
  let session: AgentWorkspaceSession | undefined
  for (const list of Object.values(workspaceSessions.value)) {
    session = list.find((item) => item.id === sessionID)
    if (session) break
  }
  if (!session) {
    try {
      session = (await getAgentWorkspaceSession(sessionID)).data
    } catch (error: unknown) {
      MessagePlugin.error(error instanceof Error ? error.message : t('agentWorkspace.sessionLoadFailed'))
      return
    }
  }
  await selectSession(session)
}

async function send(queryOverride?: string, planID?: string, draftKnowledgeID?: string) {
  const session = activeSession.value
  if (!session) {
    openNewSessionFromTopbar()
    return
  }
  if (streaming.value) return
  const query = (queryOverride ?? draft.value).trim()
  if (!query) return
  draft.value = ''
  documentChangedInTurn = false
  changedDocTitlesInTurn.clear()
  liveRenderedContent.value = ''
  historyMessages.value = [
    ...historyMessages.value,
    {
      id: `local-${Date.now()}`,
      session_id: session.id,
      role: 'user',
      content: query,
      created_at: new Date().toISOString(),
    },
  ]
  liveAssistantMessageId.value = ''
  const state = reactive(createWorkspaceTurn()) as WorkspaceTurnState
  liveTurn.value = state
  streaming.value = true
  await nextTick()
  scrollChatToBottom(true)
  streamHandle = streamAgentWorkspaceMessage(session.id, query, {
    onEvent: (event) => applyTurnEvent(state, event),
    onError(error: Error) {
      MessagePlugin.error(error.message || t('agentWorkspace.sendFailed'))
      finishTurn()
    },
    onClose() {
      finishTurn()
    },
  }, { planID, draftKnowledgeID })
}

/** Shared by the live POST stream and the resume continue-stream. */
function applyTurnEvent(state: WorkspaceTurnState, event: AgentWorkspaceStreamEvent) {
  const type = String(event.type || '')
  if (type === 'agent_query') {
    const payload = (event.data || {}) as Record<string, unknown>
    const messageID = String(payload.assistant_message_id || event.assistant_message_id || '')
    if (messageID) liveAssistantMessageId.value = messageID
    return
  }
  if (type === 'session_title') {
    const payload = (event.data || {}) as Record<string, unknown>
    applySessionTitle(String(payload.session_id || event.session_id || ''), String(payload.title || event.content || ''))
    return
  }
  if (type === 'stop') {
    // Give the backend goroutine a moment to persist the partial answer.
    MessagePlugin.info(t('agentWorkspace.turnStopped'))
    window.setTimeout(() => finishTurn(), 600)
    return
  }
  const effect = applyWorkspaceStreamEvent(state, event)
  if (type === 'tool_result') {
    const payload = (event.data || {}) as Record<string, unknown>
    const toolName = String(payload.tool_name || '')
    const toolData = (payload.data || payload) as Record<string, unknown>
    if (toolName === 'submit_plan' && payload.success !== false && toolData.plan_id) {
      void getAgentPlan(String(toolData.plan_id)).then((response) => {
        applyPlan(response.data)
        openPlanTab()
      }).catch(() => undefined)
    } else if (activePlan.value) {
      void refreshActivePlan()
    }
  }
  if (effect.documentChange) {
    documentChangedInTurn = true
    rememberChangedDocument(effect.documentChange.data)
    void loadDocuments()
    if (effect.documentChange.data.document_id === currentDocId.value) {
      void loadDocContent()
    }
  }
  scrollChatToBottom()
}

async function stopTurn() {
  const session = activeSession.value
  if (!session || !liveAssistantMessageId.value) return
  try {
    await stopSession(session.id, liveAssistantMessageId.value)
  } catch (error: unknown) {
    MessagePlugin.error(error instanceof Error ? error.message : String(error))
  }
}

function applySessionTitle(sessionID: string, title: string) {
  if (!sessionID || !title) return
  for (const list of Object.values(workspaceSessions.value)) {
    const target = list.find((item) => item.id === sessionID)
    if (target) target.title = title
  }
  if (activeSession.value?.id === sessionID) {
    activeSession.value = { ...activeSession.value, title }
  }
}

/** Re-attach to a turn that survived a reload (assistant message incomplete). */
function maybeResumeTurn() {
  if (streaming.value || !activeSession.value) return
  const lastAssistant = [...historyMessages.value].reverse().find((message) => message.role === 'assistant')
  if (!lastAssistant || lastAssistant.is_completed !== false) return
  liveAssistantMessageId.value = lastAssistant.id
  documentChangedInTurn = false
  changedDocTitlesInTurn.clear()
  liveRenderedContent.value = ''
  const state = reactive(createWorkspaceTurn()) as WorkspaceTurnState
  liveTurn.value = state
  streaming.value = true
  void nextTick(() => scrollChatToBottom(true))
  streamHandle = resumeAgentWorkspaceStream(activeSession.value.id, lastAssistant.id, {
    onEvent: (event) => applyTurnEvent(state, event),
    onError() {
      finishTurn()
    },
    onClose() {
      finishTurn()
    },
  })
}

let finishing = false
async function finishTurn() {
  if (finishing) return
  finishing = true
  streaming.value = false
  streamHandle = null
  liveAssistantMessageId.value = ''
  // Let the paced reveal catch up so the switch to persisted messages doesn't
  // pop the remaining tail in one frame.
  await waitLiveAnswerDrained()
  if (liveAnswerTimer) {
    window.clearTimeout(liveAnswerTimer)
    liveAnswerTimer = null
  }
  await loadMessages()
  liveTurn.value = null
  liveRenderedContent.value = ''
  if (documentChangedInTurn) {
    await loadDocuments()
    await loadDocContent()
    notifyChangedDocuments()
  }
  if (activePlan.value) await refreshActivePlan()
  finishing = false
}

function rememberChangedDocument(data: Record<string, unknown>) {
  const documentID = String(data.document_id || '')
  if (!documentID) return
  const title = String(data.title || documents.value.find((doc) => doc.id === documentID)?.title || '')
  changedDocTitlesInTurn.set(documentID, title)
}

function notifyChangedDocuments() {
  for (const [documentID, storedTitle] of changedDocTitlesInTurn) {
    if (documentID === currentDocId.value) continue
    const title = documents.value.find((doc) => doc.id === documentID)?.title || storedTitle
    if (title) MessagePlugin.info(t('agentWorkspace.documentChangedElsewhere', { title }))
  }
  changedDocTitlesInTurn.clear()
}

let scrollFrame: number | null = null
function scrollChatToBottom(force = false) {
  const el = chatBodyRef.value
  if (!el) return
  if (!force && el.scrollHeight - el.scrollTop - el.clientHeight > 160) return
  if (scrollFrame) return
  scrollFrame = window.requestAnimationFrame(() => {
    scrollFrame = null
    const body = chatBodyRef.value
    if (body) body.scrollTop = body.scrollHeight
  })
}

function jumpToAgentPrompt(messageId: string) {
  const root = chatBodyRef.value
  if (!root || !messageId) return
  const el = root.querySelector<HTMLElement>(`[data-message-id="${CSS.escape(messageId)}"]`)
  if (!el) return
  const offset = el.getBoundingClientRect().top - root.getBoundingClientRect().top + root.scrollTop
  root.scrollTo({ top: Math.max(0, offset - 12), behavior: 'smooth' })
}

function openPlanTab() {
  editorCollapsed.value = false
  mergeMode.value = false
  planTabActive.value = true
}

watch(
  () => historyMessages.value.length,
  () => {
    void nextTick(scrollChatToBottom)
  },
)

function assistantEvents(message: AgentWorkspaceMessage): WorkspaceStreamItem[] {
  return messageEvents.value.get(message.id) || []
}

type SideBySideLine = { no: number; type: 'same' | 'add' | 'del'; text: string }
type SideBySideRow = { left: SideBySideLine | null; right: SideBySideLine | null }

// Split-view rows: replacement blocks pair deleted/added lines row by row the
// way mainstream diff viewers do; unpaired lines leave the other side blank.
const sideBySideRows = computed<SideBySideRow[]>(() => {
  if (!compareData.value) return []
  const diff = diffGazeLines(compareData.value.from_markdown || '', compareData.value.to_markdown || '')
  const rows: SideBySideRow[] = []
  let leftNo = 1
  let rightNo = 1
  let index = 0
  while (index < diff.length) {
    const line = diff[index]
    if (line.type === 'same') {
      rows.push({
        left: { no: leftNo++, type: 'same', text: line.text },
        right: { no: rightNo++, type: 'same', text: line.text },
      })
      index += 1
      continue
    }
    const dels: string[] = []
    const adds: string[] = []
    while (index < diff.length && diff[index].type !== 'same') {
      if (diff[index].type === 'del') dels.push(diff[index].text)
      else adds.push(diff[index].text)
      index += 1
    }
    const block = Math.max(dels.length, adds.length)
    for (let offset = 0; offset < block; offset += 1) {
      rows.push({
        left: offset < dels.length ? { no: leftNo++, type: 'del', text: dels[offset] } : null,
        right: offset < adds.length ? { no: rightNo++, type: 'add', text: adds[offset] } : null,
      })
    }
  }
  return rows
})

type PendingCard = {
  id: string
  tool_name: string
  risk_level: string
  status: string
  diff: string
  diffLines: LineDiffRow[] | null
  planTitle: string
  expires_at: string
  error?: string
}

const pendingCardGroups = computed(() => {
  const byMessage = new Map<string, PendingCard[]>()
  const live: PendingCard[] = []
  const seen = new Set<string>()
  const pushFromEvents = (events: WorkspaceStreamItem[], messageID: string) => {
    for (const event of events) {
      if (event.type !== 'tool_call' || event.success === false) continue
      const data = event.tool_data || {}
      const pendingId = String(data.pending_task_id || '')
      if (!pendingId || seen.has(pendingId)) continue
      seen.add(pendingId)
      const liveView = pendingMap.value[pendingId]
      const card: PendingCard = {
        id: pendingId,
        tool_name: String(data.tool_name || event.tool_name || ''),
        risk_level: String(data.risk_level || liveView?.risk_level || 'L2'),
        status: liveView?.status || String(data.status || 'pending'),
        diff: String((liveView?.dry_run?.diff) || data.diff || event.output || ''),
        diffLines: ((liveView?.dry_run?.diff_lines || (data.dry_run as Record<string, unknown> | undefined)?.diff_lines) as LineDiffRow[] | undefined) || null,
        planTitle: String(((liveView?.dry_run?.plan || (data.dry_run as Record<string, unknown> | undefined)?.plan) as Record<string, unknown> | undefined)?.title || ''),
        expires_at: String(liveView?.expires_at || data.expires_at || ''),
        error: liveView?.error,
      }
      if (messageID) {
        const list = byMessage.get(messageID) || []
        list.push(card)
        byMessage.set(messageID, list)
      } else {
        live.push(card)
      }
    }
  }
  for (const message of historyMessages.value) pushFromEvents(assistantEvents(message), message.id)
  if (liveTurn.value) pushFromEvents(liveTurn.value.events, '')
  return { byMessage, live }
})

function pendingCardsFor(message: AgentWorkspaceMessage): PendingCard[] {
  return pendingCardGroups.value.byMessage.get(message.id) || []
}
const livePendingCards = computed(() => pendingCardGroups.value.live)

function displayEvents(message: AgentWorkspaceMessage): WorkspaceDisplayItem[] {
  return groupWorkspaceEvents(assistantEvents(message))
}

function messageHasUnfoldableActivity(message: AgentWorkspaceMessage): boolean {
  return assistantEvents(message).some(
    (event) => event.type === 'tool_call' && (event.pending || event.success === false),
  )
}

function showFoldedActivity(message: AgentWorkspaceMessage): boolean {
  if (!message.content || message.is_completed === false) return false
  if (!assistantEvents(message).length) return false
  if (messageHasUnfoldableActivity(message)) return false
  if (pendingCardsFor(message).length) return false
  return true
}

function formatDurationText(ms: number): string {
  const seconds = Math.max(1, Math.round(ms / 1000))
  if (seconds < 60) return t('agentWorkspace.durationSeconds', { count: seconds })
  return t('agentWorkspace.durationMinutes', {
    minutes: Math.floor(seconds / 60),
    seconds: seconds % 60,
  })
}

function activitySummary(message: AgentWorkspaceMessage): string {
  const events = assistantEvents(message)
  const toolCount = events.filter((event) => event.type === 'tool_call').length
  const parts: string[] = []
  const duration = Number(message.agent_duration_ms || 0)
  if (Number.isFinite(duration) && duration > 0) {
    parts.push(t('agentWorkspace.workedFor', { duration: formatDurationText(duration) }))
  }
  if (toolCount > 0) parts.push(t('agentWorkspace.toolSteps', { count: toolCount }))
  if (!parts.length) parts.push(t('agentWorkspace.activityProcess'))
  return parts.join(' · ')
}

function humanizeSystemLine(value: string): string {
  let text = humanizeToolError(value)
  for (const [name, key] of Object.entries(AGENT_TOOL_LABEL_KEYS)) {
    if (text.includes(name)) text = text.split(name).join(t(key))
  }
  return text
}

function assistantEdits(message: AgentWorkspaceMessage) {
  return editResultsFromEvents(assistantEvents(message))
}

function assistantHtml(message: AgentWorkspaceMessage): string {
  return renderDocumentPreviewMarkdown(String(message.content || ''))
}

// Answers are injected with v-html, so the mermaid pass that the editor and
// chat views run after render has to be triggered here too.
let agentMermaidTimer: number | null = null
function scheduleAgentMermaidRender() {
  if (agentMermaidTimer) return
  agentMermaidTimer = window.setTimeout(() => {
    agentMermaidTimer = null
    nextTick(() => {
      if (chatBodyRef.value) void renderMermaidInContainer(chatBodyRef.value)
    })
  }, 200)
}
watch(historyMessages, () => scheduleAgentMermaidRender())
watch(() => activeSession.value?.id, () => scheduleAgentMermaidRender())

function planStatusLabel(status: string): string {
  const key = `agentWorkspace.planStatus_${status}`
  const label = t(key)
  return label === key ? status : label
}

// The plan pane numbers steps itself; model-authored step text sometimes keeps
// its own numbering ("1."、"一、"、"P0"), which reads as a second numbering
// system. Strip it for display.
function cleanPlanStepTitle(title: string): string {
  const raw = String(title || '').trim()
  const cleaned = raw
    .replace(/^(?:[-*+]\s*)?(?:\[[ xX]\]\s*)?/, '')
    .replace(
      /^(?:(?:\d+(?:\.\d+)*)[.、)）:：]\s*|[（(]\d+[）)]\s*|[一二三四五六七八九十百]+[、.．)）:：]\s*|第[一二三四五六七八九十百0-9]+(?:步|章节|部分)[：:、.．]?\s*)+/,
      '',
    )
    .trim()
  return cleaned || raw
}

function toolLabel(name: string): string {
  const key = AGENT_TOOL_LABEL_KEYS[name]
  return key ? t(key) : name
}

function versionSourceLabel(version: DocVersion): string {
  const map: Record<string, string> = {
    upload: t('agentWorkspace.versionSourceUpload'),
    manual_edit: t('agentWorkspace.versionSourceManual'),
    rollback: t('agentWorkspace.versionSourceRollback'),
    reparse: t('agentWorkspace.versionSourceReparse'),
    agent_edit: t('agentWorkspace.versionSourceAgentEdit'),
    agent_create: t('agentWorkspace.versionSourceAgentCreate'),
    user_edit: t('agentWorkspace.versionSourceUserEdit'),
  }
  return map[version.source_type] || version.source_type
}

function formatTime(value?: string): string {
  if (!value) return '—'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  return date.toLocaleString()
}

function toggleFolder(path: string) {
  expandedFolders.value = expandedFolders.value.includes(path)
    ? expandedFolders.value.filter((item) => item !== path)
    : [...expandedFolders.value, path]
}

function toggleKb(kbID: string) {
  expandedKbs.value = expandedKbs.value.includes(kbID)
    ? expandedKbs.value.filter((item) => item !== kbID)
    : [...expandedKbs.value, kbID]
}

function loadTreeWidth(): number {
  const raw = Number(loadPreference('agent_tree_width'))
  return Number.isFinite(raw) && raw >= MIN_TREE_WIDTH ? raw : DEFAULT_TREE_WIDTH
}

function clampTreeWidth(value: number): number {
  return Math.round(Math.min(Math.max(value, MIN_TREE_WIDTH), maxTreeWidth.value))
}

function persistTreeWidth() {
  savePreference('agent_tree_width', String(Math.round(treeWidth.value)))
}

function loadWorkspacePaneHeight(): number {
  const raw = Number(loadPreference('agent_workspace_height'))
  return Number.isFinite(raw) && raw >= 120 ? raw : 260
}

function clampWorkspacePaneHeight(value: number): number {
  const available = treeRef.value?.clientHeight || 600
  return Math.round(Math.min(Math.max(value, 120), Math.max(160, available - 160)))
}

function persistWorkspacePaneHeight() {
  savePreference('agent_workspace_height', String(Math.round(workspacePaneHeight.value)))
}

function loadChatWidth(): number {
  const raw = Number(loadPreference('agent_chat_width'))
  return Number.isFinite(raw) && raw >= MIN_CHAT_WIDTH ? raw : DEFAULT_CHAT_WIDTH
}

function equalChatWidth(): number {
  return Math.max(
    MIN_CHAT_WIDTH,
    Math.round((workbenchWidth.value - treeWidth.value - DIVIDER_WIDTH * 2) / 2),
  )
}

function clampChatWidth(value: number): number {
  return Math.round(Math.min(Math.max(value, MIN_CHAT_WIDTH), maxChatWidth.value))
}

function persistChatWidth() {
  chatWidthInitialized.value = true
  savePreference('agent_chat_width', String(Math.round(chatWidth.value)))
}

let dragStartX = 0
let dragStartWidth = 0
let workbenchObserver: ResizeObserver | null = null

function startDrag(event: PointerEvent) {
  if (event.button !== 0) return
  event.preventDefault()
  resizing.value = true
  dragStartX = event.clientX
  dragStartWidth = chatWidth.value
  window.addEventListener('pointermove', onDragMove)
  window.addEventListener('pointerup', stopDrag, { once: true })
}

function onDragMove(event: PointerEvent) {
  chatWidth.value = clampChatWidth(dragStartWidth - (event.clientX - dragStartX))
}

function stopDrag() {
  resizing.value = false
  window.removeEventListener('pointermove', onDragMove)
  persistChatWidth()
}

function onDividerKeydown(event: KeyboardEvent) {
  let next = chatWidth.value
  if (event.key === 'ArrowLeft') next += 16
  else if (event.key === 'ArrowRight') next -= 16
  else if (event.key === 'Home') next = MIN_CHAT_WIDTH
  else if (event.key === 'End') next = maxChatWidth.value
  else return
  event.preventDefault()
  chatWidth.value = clampChatWidth(next)
  persistChatWidth()
}

function resetChatWidth() {
  chatWidth.value = clampChatWidth(equalChatWidth() || DEFAULT_CHAT_WIDTH)
  persistChatWidth()
}

let treeDragStartX = 0
let treeDragStartWidth = 0
let workspaceResizeStartY = 0
let workspaceResizeStartHeight = 0

function startTreeDrag(event: PointerEvent) {
  if (event.button !== 0) return
  event.preventDefault()
  resizing.value = true
  treeDragStartX = event.clientX
  treeDragStartWidth = treeWidth.value
  window.addEventListener('pointermove', onTreeDragMove)
  window.addEventListener('pointerup', stopTreeDrag, { once: true })
}

function onTreeDragMove(event: PointerEvent) {
  treeWidth.value = clampTreeWidth(treeDragStartWidth + (event.clientX - treeDragStartX))
}

function stopTreeDrag() {
  resizing.value = false
  window.removeEventListener('pointermove', onTreeDragMove)
  persistTreeWidth()
}

function onTreeDividerKeydown(event: KeyboardEvent) {
  let next = treeWidth.value
  if (event.key === 'ArrowLeft') next -= 16
  else if (event.key === 'ArrowRight') next += 16
  else if (event.key === 'Home') next = MIN_TREE_WIDTH
  else if (event.key === 'End') next = maxTreeWidth.value
  else return
  event.preventDefault()
  treeWidth.value = clampTreeWidth(next)
  persistTreeWidth()
}

function resetTreeWidth() {
  treeWidth.value = clampTreeWidth(DEFAULT_TREE_WIDTH)
  persistTreeWidth()
}

function startWorkspaceResize(event: PointerEvent) {
  if (event.button !== 0) return
  event.preventDefault()
  resizing.value = true
  workspaceResizeStartY = event.clientY
  workspaceResizeStartHeight = workspacePaneHeight.value
  window.addEventListener('pointermove', onWorkspaceResizeMove)
  window.addEventListener('pointerup', stopWorkspaceResize, { once: true })
}

function onWorkspaceResizeMove(event: PointerEvent) {
  workspacePaneHeight.value = clampWorkspacePaneHeight(
    workspaceResizeStartHeight - (event.clientY - workspaceResizeStartY),
  )
}

function stopWorkspaceResize() {
  resizing.value = false
  window.removeEventListener('pointermove', onWorkspaceResizeMove)
  persistWorkspacePaneHeight()
}

function onWorkspaceResizeKeydown(event: KeyboardEvent) {
  let next = workspacePaneHeight.value
  if (event.key === 'ArrowUp') next += 16
  else if (event.key === 'ArrowDown') next -= 16
  else return
  event.preventDefault()
  workspacePaneHeight.value = clampWorkspacePaneHeight(next)
  persistWorkspacePaneHeight()
}

function syncWorkbenchWidth() {
  workbenchWidth.value = workbenchRef.value?.clientWidth ?? 0
  if (!chatWidthInitialized.value && workbenchWidth.value) {
    chatWidth.value = clampChatWidth(equalChatWidth())
    chatWidthInitialized.value = true
  }
  chatWidth.value = clampChatWidth(chatWidth.value)
  treeWidth.value = clampTreeWidth(treeWidth.value)
  workspacePaneHeight.value = clampWorkspacePaneHeight(workspacePaneHeight.value)
}

onMounted(async () => {
  syncWorkbenchWidth()
  window.addEventListener('resize', syncWorkbenchWidth)
  if (workbenchRef.value && typeof ResizeObserver !== 'undefined') {
    workbenchObserver = new ResizeObserver(syncWorkbenchWidth)
    workbenchObserver.observe(workbenchRef.value)
  }
  window.addEventListener('pointerdown', onSessionMenuPointerDown)
  window.addEventListener('pointerdown', onModeMenuPointerDown)
  window.addEventListener('keydown', onSessionMenuKeydown)
  window.addEventListener('scroll', closeSessionMenu, true)
  window.addEventListener('focus', onWindowFocus)
  await Promise.all([loadKnowledgeBases(), loadModels(), loadWorkspaces()])
  void agentIdentity.load().catch(() => undefined)
  await loadDocuments()
  await prepareMergeFromRoute()
  await prepareSessionFromRoute()
})

onUnmounted(() => {
  if (agentMermaidTimer) {
    window.clearTimeout(agentMermaidTimer)
    agentMermaidTimer = null
  }
  if (draftSaveTimer) clearTimeout(draftSaveTimer)
  if (planSaveTimer) clearTimeout(planSaveTimer)
  planSaveTimer = null
  window.removeEventListener('focus', onWindowFocus)
  window.removeEventListener('pointermove', onDragMove)
  window.removeEventListener('pointerdown', onModeMenuPointerDown)
  window.removeEventListener('pointerdown', onSessionMenuPointerDown)
  window.removeEventListener('keydown', onSessionMenuKeydown)
  window.removeEventListener('scroll', closeSessionMenu, true)
  window.removeEventListener('resize', syncWorkbenchWidth)
  workbenchObserver?.disconnect()
  workbenchObserver = null
  closePendingEvents()
  streamHandle?.close()
})
</script>

<style lang="less" scoped>
.agent-page {
  --ag-paper: var(--w-agent-surface, #ffffff);
  --ag-raised: var(--w-agent-raised, #ffffff);
  --ag-ink: var(--w-detail-text-primary, #292929);
  --ag-body: var(--w-detail-text-secondary, #515151);
  --ag-muted: var(--w-detail-text-placeholder, #7f7f7f);
  --ag-accent: var(--w-page-accent, #0f4a85);
  --ag-accent-emphasis: var(--ag-accent);
  --ag-border: var(--w-agent-border, var(--ag-accent));
  --ag-border-soft: color-mix(in srgb, var(--ag-border) 34%, var(--ag-paper));
  --ag-accent-ink: var(--w-page-accent-ink, #ffffff);
  --ag-selection: color-mix(in srgb, var(--ag-accent) 10%, var(--ag-paper));
  --ag-hover: color-mix(in srgb, var(--ag-accent) 6%, var(--ag-paper));
  --ag-focus: #006bbd;
  --ag-warning: #895503;
  --ag-warning-soft: color-mix(in srgb, #895503 8%, var(--ag-paper));
  --ag-danger: #b5200d;
  --ag-danger-soft: color-mix(in srgb, #b5200d 8%, var(--ag-paper));
  --ag-add: #096d48;
  --ag-add-soft: color-mix(in srgb, #096d48 8%, var(--ag-paper));
  --ag-code-bg: #f2f2f2;
  --page-topbar-line: var(--ag-border);
  --page-topbar-title: var(--ag-ink);
  --page-topbar-meta: var(--ag-body);

  height: 100%;
  min-height: 0;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  background: var(--ag-paper);
  color: var(--ag-ink);
}

html[theme-mode="dark"] .agent-page {
  /* GitHub Primer dark-high-contrast: canvas #010409, muted #151b23,
     border #b7bdc8, fg #ffffff / #d1d7e0, accent #74b9ff / #194fb1. */
  --ag-paper: #010409;
  --ag-raised: #151b23;
  --ag-border: #b7bdc8;
  --ag-border-soft: color-mix(in srgb, #b7bdc8 55%, transparent);
  --ag-ink: #ffffff;
  --ag-body: #d1d7e0;
  --ag-muted: #b7bdc8;
  --ag-accent: #74b9ff;
  --ag-accent-emphasis: #194fb1;
  --ag-accent-ink: #ffffff;
  --ag-selection: #5cacff1a;
  --ag-hover: #212830;
  --ag-focus: #409eff;
  --ag-warning: #f0b72f;
  --ag-warning-soft: #edaa2726;
  --ag-danger: #ff9492;
  --ag-danger-soft: #ff80801a;
  --ag-add: #2bd853;
  --ag-add-soft: #0ac74026;
  --ag-code-bg: #151b23;

  :deep(.md-editor) {
    --md-ed-paper: var(--ag-paper);
    --md-ed-body: var(--ag-body);
    --md-ed-muted: var(--ag-muted);
    --md-ed-line: var(--ag-border);
    --md-ed-soft-line: var(--ag-border-soft);
    --md-ed-code-bg: var(--ag-raised);
  }
}

.agent-page.is-resizing {
  cursor: col-resize;
  user-select: none;
}

.agent-page :deep(.page-topbar) {
  margin-bottom: 0;
}

.agent-bar-btn {
  width: 30px;
  height: 30px;
  display: inline-grid;
  place-items: center;
  padding: 0;
  border: 1px solid transparent;
  border-radius: 4px;
  background: transparent;
  color: var(--ag-body);
  font-size: 16px;
  cursor: pointer;
}

@media (hover: hover) and (pointer: fine) {
  .agent-bar-btn:hover {
    background: var(--ag-selection);
    color: var(--ag-accent);
  }
}

.agent-bar-btn.is-on {
  border-color: var(--ag-border-soft);
  background: var(--ag-selection);
  color: var(--ag-accent);
}

.agent-bar-btn:focus-visible {
  outline: 2px solid var(--ag-focus);
  outline-offset: 1px;
}

.agent-bar-btn.is-primary {
  border-color: var(--ag-accent-emphasis);
  background: var(--ag-accent-emphasis);
  color: var(--ag-accent-ink);
}

@media (hover: hover) and (pointer: fine) {
  .agent-bar-btn.is-primary:hover {
    border-color: var(--ag-accent-emphasis);
    background: color-mix(in srgb, var(--ag-accent-emphasis) 88%, var(--ag-ink));
    color: var(--ag-accent-ink);
  }
}

.agent-bar-sep {
  width: 1px;
  height: 20px;
  margin: 0 2px;
  background: var(--ag-border-soft);
}

.agent-workbench {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template-columns:
    var(--agent-tree-width, 250px) 1px minmax(0, 1fr) 1px
    var(--agent-chat-width, 392px);
  overflow: hidden;
  background: var(--ag-paper);
}

.agent-page.is-chat-collapsed .agent-workbench {
  grid-template-columns: var(--agent-tree-width, 250px) 1px minmax(0, 1fr);
}

.agent-page.is-editor-collapsed .agent-workbench {
  grid-template-columns: var(--agent-tree-width, 250px) 1px minmax(0, 1fr);
}

.agent-page.is-editor-collapsed.is-chat-collapsed .agent-workbench {
  grid-template-columns: var(--agent-tree-width, 250px) minmax(0, 1fr);
}

.agent-pane {
  min-height: 0;
  overflow: hidden;
}

.agent-icon-btn {
  width: 26px;
  height: 26px;
  display: inline-grid;
  place-items: center;
  flex: none;
  padding: 0;
  border: 0;
  border-radius: 3px;
  background: transparent;
  color: var(--ag-body);
  font-size: 15px;
  cursor: pointer;
}

@media (hover: hover) and (pointer: fine) {
  .agent-icon-btn:hover {
    background: var(--ag-selection);
    color: var(--ag-accent);
  }
}

/* document tree */
.agent-tree {
  display: flex;
  flex-direction: column;
  overflow: hidden;
  background: var(--ag-raised);
}

.agent-tree__docs {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 14px 10px 8px;
}

.agent-tree__split {
  position: relative;
  flex: none;
  height: 7px;
  cursor: row-resize;
  background: transparent;
}

.agent-tree__split::after {
  content: "";
  position: absolute;
  left: 0;
  right: 0;
  top: 3px;
  height: 1px;
  background: var(--ag-border-soft);
}

.agent-tree__split:focus-visible::after {
  background: var(--ag-accent);
}

@media (hover: hover) and (pointer: fine) {
  .agent-tree__split:hover::after {
    background: var(--ag-accent);
  }
}

.agent-workspaces {
  flex: none;
  height: var(--agent-workspace-height, 260px);
  overflow-y: auto;
  padding: 8px 10px 10px;
  background: var(--ag-raised);
}

.agent-workspaces__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0 6px 6px;
  color: var(--ag-ink);
  font-size: 13px;
  font-weight: 600;
  letter-spacing: 0.03em;
}

.agent-workspace__row {
  display: flex;
  align-items: center;
  gap: 2px;
}

.agent-workspace__main {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 5px 6px;
  border: 0;
  background: transparent;
  color: var(--ag-ink);
  font-size: 13px;
  text-align: left;
  cursor: pointer;
}

.agent-workspace__row.is-active .agent-workspace__main {
  background: var(--ag-selection);
  box-shadow: inset 3px 0 0 var(--ag-accent);
  color: var(--ag-accent);
}

.agent-workspace__title {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.agent-workspace__main em {
  margin-left: auto;
  color: var(--ag-muted);
  font-size: 12px;
  font-style: normal;
}

.agent-workspace__row > .agent-icon-btn {
  opacity: 0;
}

.agent-workspace__row:focus-within > .agent-icon-btn {
  opacity: 1;
}

@media (hover: hover) and (pointer: fine) {
  .agent-workspace__row:hover > .agent-icon-btn {
    opacity: 1;
  }
}

.agent-session-item {
  display: flex;
  align-items: center;
  gap: 2px;
  padding-left: 16px;
}

.agent-session-item__main {
  flex: 1;
  min-width: 0;
  padding: 4px 6px;
  border: 0;
  background: transparent;
  color: var(--ag-body);
  font-size: 13px;
  text-align: left;
  cursor: pointer;
}

.agent-session-item.is-pinned .agent-session-item__main {
  color: var(--ag-ink);
}

.agent-session-item.is-pinned .agent-session-item__title {
  font-weight: 600;
}

.agent-session-item.is-active .agent-session-item__main {
  color: var(--ag-accent);
  background: color-mix(in srgb, var(--ag-accent) 16%, var(--ag-paper));
  box-shadow: inset 3px 0 0 var(--ag-accent);
}

.agent-session-item__more {
  width: 22px;
  height: 22px;
  margin-right: 2px;
  opacity: 0;
}

.agent-session-item:focus-within .agent-session-item__more {
  opacity: 1;
}

@media (hover: hover) and (pointer: fine) {
  .agent-session-item:hover .agent-session-item__more {
    opacity: 1;
  }
}

@media (hover: none) {
  .agent-session-item__more {
    opacity: 1;
  }
}

.agent-session-item__pin {
  flex: none;
  width: 14px;
  height: 14px;
  margin-right: 6px;
  color: var(--ag-accent);
}

.agent-session-item__title {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.agent-icon-btn.is-on {
  color: var(--ag-accent);
}

.agent-kb-options {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  padding-top: 4px;
}

.agent-kb-option {
  padding: 5px 10px;
  border: 1px solid var(--ag-border-soft);
  border-radius: 3px;
  background: var(--ag-paper);
  color: var(--ag-body);
  font-size: 13px;
  cursor: pointer;
}

@media (hover: hover) and (pointer: fine) {
  .agent-kb-option:hover {
    border-color: var(--ag-accent);
    color: var(--ag-accent);
  }
}

.agent-kb-option.is-selected {
  border-color: var(--ag-accent);
  background: var(--ag-selection);
  color: var(--ag-accent);
  font-weight: 600;
}

.agent-tree__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0 6px 8px;
  color: var(--ag-ink);
  font-size: 13px;
  font-weight: 600;
  letter-spacing: 0.03em;
}

.agent-tree__search {
  width: 100%;
  height: 30px;
  padding: 0 9px;
  border: 1px solid var(--ag-border-soft);
  border-radius: 3px;
  outline: 0;
  background: var(--ag-paper);
  color: var(--ag-ink);
  font-family: inherit;
  font-size: 13px;
}

.agent-tree__search:focus {
  border-color: var(--ag-accent);
}

.agent-tree__row {
  display: flex;
  align-items: center;
  gap: 7px;
  width: 100%;
  min-height: 32px;
  padding: 4px 8px;
  border: 0;
  border-radius: 0;
  background: transparent;
  color: var(--ag-body);
  font-size: 13.5px;
  text-align: left;
  cursor: pointer;
}

@media (hover: hover) and (pointer: fine) {
  .agent-tree__row:hover {
    background: var(--ag-hover);
    color: var(--ag-ink);
  }
}

.agent-tree__row.is-folder {
  color: var(--ag-ink);
  font-weight: 500;
}

.agent-tree__row.is-kb {
  color: var(--ag-ink);
  font-weight: 600;
}

.agent-tree__row.is-child {
  padding-left: 28px;
}

.agent-tree__row.is-active {
  background: var(--ag-selection);
  box-shadow: inset 3px 0 0 var(--ag-accent);
  color: var(--ag-accent);
  font-weight: 600;
}

.agent-tree__row.is-muted {
  color: var(--ag-body);
}

.agent-tree__caret {
  width: 14px;
  flex: none;
  color: var(--ag-body);
  font-size: 13px;
}

.agent-tree__icon {
  flex: none;
  color: var(--ag-body);
  font-size: 15px;
}

.agent-tree__row.is-active .agent-tree__icon,
.agent-tree__row.is-active .agent-tree__caret {
  color: var(--ag-accent);
}

.agent-tree__row > span:not(.agent-tree__caret) {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.agent-tree__row em {
  margin-left: auto;
  color: var(--ag-muted);
  font-size: 12px;
  font-style: normal;
}

.agent-tree__dot {
  width: 7px;
  height: 7px;
  margin-left: auto;
  border-radius: 50%;
  background: var(--ag-warning);
}

.agent-tree__divider {
  height: 1px;
  margin: 10px 6px;
  background: var(--ag-border-soft);
}

/* editor */
.agent-editor {
  display: flex;
  flex-direction: column;
  min-width: 0;
  background: var(--ag-paper);
}

.agent-tabs {
  flex: none;
  height: 40px;
  display: flex;
  align-items: stretch;
  box-sizing: border-box;
  border-bottom: 1px solid var(--ag-border-soft);
  background: var(--ag-paper);
}

.agent-tabs__scroll {
  flex: 0 1 auto;
  min-width: 0;
  max-width: 100%;
  display: flex;
  align-items: stretch;
  overflow-x: auto;
  overflow-y: hidden;
  scrollbar-width: none;
}

.agent-tabs__scroll::-webkit-scrollbar {
  height: 3px;
}

.agent-tabs__scroll::-webkit-scrollbar-track {
  background: transparent;
}

.agent-tabs__scroll::-webkit-scrollbar-thumb {
  border-radius: 2px;
  background: transparent;
}

/* Slider stays hidden until the pointer is over the tab strip. */
@media (hover: hover) and (pointer: fine) {
  .agent-tabs:hover .agent-tabs__scroll {
    scrollbar-width: thin;
    scrollbar-color: var(--ag-border-soft) transparent;
  }
}

@media (hover: hover) and (pointer: fine) {
  .agent-tabs:hover .agent-tabs__scroll::-webkit-scrollbar-thumb {
    background: var(--ag-border-soft);
  }
}

@media (hover: hover) and (pointer: fine) {
  .agent-tabs:hover .agent-tabs__scroll::-webkit-scrollbar-thumb:hover {
    background: var(--ag-accent);
  }
}

.agent-tab {
  max-width: 280px;
  flex: none;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  overflow: hidden;
  padding: 0 8px 0 12px;
  border: 0;
  border-right: 1px solid var(--ag-border-soft);
  background: transparent;
  color: var(--ag-body);
  font-family: inherit;
  font-size: 13px;
  text-overflow: ellipsis;
  white-space: nowrap;
  cursor: pointer;
  user-select: none;
}

.agent-tab:focus-visible {
  outline: 2px solid var(--ag-focus);
  outline-offset: -2px;
}

.agent-tab__label {
  overflow: hidden;
  text-overflow: ellipsis;
}

.agent-tab.is-active {
  background: var(--ag-paper);
  box-shadow: inset 0 2px 0 var(--ag-accent);
  color: var(--ag-ink);
}

.agent-tab.is-placeholder {
  padding-right: 12px;
  cursor: default;
  color: var(--ag-muted);
}

.agent-tab__close {
  width: 16px;
  height: 16px;
  flex: none;
  display: inline-grid;
  place-items: center;
  margin-left: 2px;
  padding: 0;
  border: 0;
  border-radius: 2px;
  background: transparent;
  color: var(--ag-muted);
  font-family: inherit;
  font-size: 12px;
  line-height: 1;
  cursor: pointer;
  opacity: 0;
  transition: opacity 0.1s ease, background 0.1s ease;
}

.agent-tab.is-active .agent-tab__close {
  opacity: 0.75;
}

@media (hover: hover) and (pointer: fine) {
  .agent-tab:hover .agent-tab__close {
    opacity: 0.75;
  }
}

@media (hover: hover) and (pointer: fine) {
  .agent-tab__close:hover {
    background: var(--ag-selection);
    color: var(--ag-ink);
    opacity: 1;
  }
}

.agent-tab__dirty {
  width: 7px;
  height: 7px;
  flex: none;
  border-radius: 50%;
  background: var(--ag-warning);
}

.agent-tabs__spacer {
  /* Invisible reserved gap: tabs never slide under 提交/版本, even when
     the tab strip overflows. */
  flex: 1 1 8px;
  min-width: 8px;
}

.agent-tabs .agent-icon-btn {
  align-self: center;
}

.agent-editor__md {
  flex: 1;
  min-height: 0;
}

.agent-submit-btn {
  flex: none;
  align-self: center;
  margin-right: 4px;
  padding: 4px 10px;
  border: 1px solid var(--ag-accent);
  border-radius: 3px;
  background: var(--ag-accent);
  color: var(--ag-accent-ink, #ffffff);
  font-size: 13px;
}

.agent-submit-btn:disabled {
  opacity: 0.45;
  cursor: default;
}

.agent-code {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 16px 0 40px;
  color: var(--ag-ink);
  font-family: var(--app-font-family-mono, monospace);
  font-size: 13px;
  line-height: 1.8;
}

.agent-line {
  display: flex;
  min-height: 24px;
}

.agent-line__no {
  width: 48px;
  flex: none;
  padding-right: 12px;
  color: var(--ag-muted);
  text-align: right;
  user-select: none;
}

.agent-line__text {
  flex: 1;
  min-width: 0;
  padding-right: 20px;
  overflow-wrap: anywhere;
  white-space: pre-wrap;
}

.agent-line.is-add {
  background: var(--ag-add-soft);
  box-shadow: inset 3px 0 0 var(--ag-add);
}

.agent-line.is-add .agent-line__text {
  color: var(--ag-add);
}

.agent-line.is-del {
  background: var(--ag-danger-soft);
  box-shadow: inset 3px 0 0 var(--ag-danger);
}

.agent-line.is-del .agent-line__text {
  color: var(--ag-danger);
  text-decoration: line-through;
}

.agent-line.is-h1 .agent-line__text {
  color: var(--ag-accent);
  font-size: 1.35em;
  font-weight: 700;
}

.agent-line.is-h2 .agent-line__text {
  color: var(--ag-accent);
  font-size: 1.12em;
  font-weight: 700;
}

.agent-line.is-quote {
  background: var(--ag-code-bg);
}

.agent-line.is-quote .agent-line__text {
  color: var(--ag-body);
}

.agent-inline-code {
  padding: 1px 4px;
  border: 1px solid var(--ag-border-soft);
  border-radius: 2px;
  background: var(--ag-code-bg);
  color: var(--ag-accent);
  font-size: 0.94em;
}

.agent-insert-tag {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  margin-right: 8px;
  padding: 1px 8px;
  border: 1px solid var(--ag-accent);
  border-radius: 2px;
  background: var(--ag-paper);
  color: var(--ag-accent);
  font-size: 12px;
  font-weight: 700;
}

.agent-divider {
  position: relative;
  width: 1px;
  min-height: 0;
  cursor: col-resize;
  background: transparent;
  outline: none;
  z-index: 4;
}

/* Invisible hit extender keeps the old 7px drag target on a 1px line. */
.agent-divider::before {
  content: "";
  position: absolute;
  top: 0;
  bottom: 0;
  left: -3px;
  right: -3px;
}

.agent-divider::after {
  content: "";
  position: absolute;
  top: 0;
  bottom: 0;
  left: 0;
  width: 1px;
  background: var(--ag-border-soft);
}

.agent-divider:focus-visible::after {
  left: -1px;
  width: 3px;
  background: var(--ag-accent);
}

@media (hover: hover) and (pointer: fine) {
  .agent-divider:hover::after {
    left: -1px;
    width: 3px;
    background: var(--ag-accent);
  }
}

/* agent chat */
.agent-chat {
  display: flex;
  flex-direction: column;
  background: var(--ag-raised);
}

.agent-chat__head {
  flex: none;
  height: 40px;
  box-sizing: border-box;
  display: flex;
  align-items: center;
  gap: 9px;
  padding: 0 14px;
  border-bottom: 1px solid var(--ag-border-soft);
}

.agent-chat__icon {
  flex: none;
}

.agent-chat__icon :deep(.trace-source-icon__dark) {
  fill: var(--ag-accent);
}

.agent-chat__icon :deep(.trace-source-icon__light) {
  fill: var(--ag-accent);
  opacity: 0.55;
}

.agent-chat__identity {
  min-width: 0;
  display: flex;
  flex-direction: column;
}

.agent-chat__identity strong {
  color: var(--ag-ink);
  font-size: 14px;
  line-height: 18px;
}

.agent-chat__session {
  overflow: hidden;
  max-width: 100%;
  color: var(--ag-muted);
  font-size: 12px;
  line-height: 15px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.agent-chat__actions {
  margin-left: auto;
  display: flex;
  gap: 2px;
}

.agent-chat__stage {
  position: relative;
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
}

.agent-chat__body {
  flex: 1;
  min-height: 0;
  overflow-x: hidden;
  overflow-y: auto;
  padding: 0;
}

.agent-timeline {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 19px;
  padding: 18px 36px 24px 42px;
}

.agent-timeline::before {
  content: "";
  position: absolute;
  left: 18px;
  top: 22px;
  bottom: 24px;
  width: 1px;
  background: var(--ag-border-soft);
}

.agent-timeline > * {
  flex: none;
}


.agent-turn {
  position: relative;
}

.agent-activity {
  margin: 0 0 4px;
}

.agent-activity__summary {
  color: var(--ag-muted);
  font-size: 13px;
  cursor: pointer;
}

.agent-activity__body {
  margin-top: 8px;
}

.agent-node {
  position: absolute;
  left: -29px;
  top: 5px;
  width: 9px;
  height: 9px;
  border-radius: 50%;
  background: var(--ag-body);
  box-shadow: 0 0 0 3px var(--ag-raised);
}

.agent-node.is-user,
.agent-node.is-write,
.agent-node.is-diff {
  background: var(--ag-accent);
}

.agent-node.is-success {
  background: var(--ag-add);
}

.agent-node.is-warning {
  background: var(--ag-warning);
}

.agent-node.is-agent {
  background: var(--ag-muted);
}

.agent-turn__content {
  min-width: 0;
}

.agent-turn.is-user .agent-turn__content {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  width: auto;
  max-width: 88%;
  margin-left: auto;
}

.agent-turn__meta {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-bottom: 5px;
  color: var(--ag-body);
  font-size: 13px;
}

.agent-turn.is-user .agent-turn__meta {
  justify-content: flex-end;
}

.agent-turn__text {
  margin: 0;
  color: var(--ag-ink);
  font-size: 14px;
  line-height: 1.7;
}

.agent-user-box {
  width: fit-content;
  max-width: 100%;
  padding: 10px 12px;
  border: 1px solid var(--ag-accent);
  border-radius: 3px;
  background: transparent;
  color: var(--ag-ink);
  font-size: 14px;
  line-height: 1.65;
  overflow-wrap: anywhere;
}

.agent-node__head {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  color: var(--ag-ink);
  font-size: 14px;
}

.agent-node__head > svg {
  flex: none;
  color: var(--ag-accent);
  font-size: 16px;
}

.agent-node__head strong {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.agent-node__stat {
  margin-left: auto;
  color: var(--ag-body);
  font-family: var(--app-font-family-mono, monospace);
  font-size: 13px;
  white-space: nowrap;
}

.agent-state {
  margin-left: auto;
  padding: 1px 7px;
  border: 1px solid currentColor;
  border-radius: 2px;
  font-size: 12px;
  line-height: 1.5;
  white-space: nowrap;
}

.agent-state.is-done {
  background: var(--ag-add-soft);
  color: var(--ag-add);
}

.agent-node__panel {
  margin-top: 8px;
  padding: 9px 11px;
  border: 1px solid var(--ag-border-soft);
  border-radius: 3px;
  background: var(--ag-code-bg);
  color: var(--ag-body);
  font-size: 13.5px;
  line-height: 1.65;
}

.agent-node__panel p {
  margin: 0;
}

.agent-node__panel p + p {
  margin-top: 3px;
}

.agent-node__foot {
  margin-top: 6px;
}

.agent-text-btn {
  padding: 0;
  border: 0;
  background: none;
  color: var(--ag-accent);
  font-size: 13px;
  cursor: pointer;
}

.agent-diff-box {
  margin-top: 8px;
  padding: 7px 0;
  overflow: hidden;
  border: 1px solid var(--ag-border-soft);
  border-radius: 3px;
  background: var(--ag-code-bg);
  font-family: var(--app-font-family-mono, monospace);
  font-size: 13px;
  line-height: 1.7;
}

.agent-diff__line {
  display: flex;
  gap: 8px;
  padding: 1px 11px;
  white-space: pre-wrap;
}

.agent-diff__line span {
  width: 10px;
  color: var(--ag-muted);
}

.agent-diff__line.is-add {
  background: var(--ag-add-soft);
  color: var(--ag-add);
}

.agent-diff__line.is-del {
  background: var(--ag-danger-soft);
  color: var(--ag-danger);
}

.agent-pending-box {
  margin-top: 10px;
  padding: 12px;
  border: 1px solid var(--ag-warning);
  border-radius: 3px;
  background: var(--ag-warning-soft);
  color: var(--ag-body);
  font-size: 13px;
  line-height: 1.7;
}

.agent-pending-box.is-confirmed {
  border-color: var(--ag-accent);
  background: var(--ag-selection);
}

.agent-pending-box header {
  display: flex;
  align-items: center;
  gap: 6px;
  color: var(--ag-warning);
  font-size: 13px;
  font-weight: 700;
}

.agent-pending-box.is-confirmed header {
  color: var(--ag-accent);
}

.agent-pending__meta {
  margin-top: 6px;
}

.agent-pending__meta p {
  margin: 0;
}

.agent-pending__meta p + p {
  margin-top: 4px;
}

.agent-pending-box code {
  color: var(--ag-ink);
  font-family: var(--app-font-family-mono, monospace);
  font-size: 12px;
}

.agent-pending__actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 10px;
}

.agent-btn {
  min-height: 28px;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 0 11px;
  border: 1px solid var(--ag-border);
  border-radius: 3px;
  background: var(--ag-paper);
  color: var(--ag-ink);
  font-size: 12px;
  cursor: pointer;
}

@media (hover: hover) and (pointer: fine) {
  .agent-btn:hover {
    background: var(--ag-selection);
  }
}

.agent-btn.is-primary {
  border-color: var(--ag-accent-emphasis);
  background: var(--ag-accent-emphasis);
  color: var(--ag-accent-ink);
  font-weight: 600;
}

@media (hover: hover) and (pointer: fine) {
  .agent-btn.is-primary:hover {
    background: color-mix(in srgb, var(--ag-accent-emphasis) 88%, var(--ag-ink));
  }
}

.agent-btn.is-danger {
  border-color: var(--ag-border-soft);
  color: var(--ag-danger);
}

@media (hover: hover) and (pointer: fine) {
  .agent-btn.is-danger:hover {
    border-color: var(--ag-danger);
    background: var(--ag-danger-soft);
  }
}

.agent-composer {
  flex: none;
  padding: 10px 10% 12px;
  background: var(--ag-raised);
}

.agent-composer__box {
  position: relative;
  border: 1px solid var(--ag-border);
  border-radius: 4px;
  background: var(--ag-paper);
  transition: border-color 120ms ease, box-shadow 120ms ease;
}

.agent-composer__box:focus-within {
  border-color: var(--ag-focus);
  box-shadow: 0 0 0 1px var(--ag-focus);
}

.agent-skill-menu {
  position: absolute;
  left: 0;
  right: 0;
  bottom: calc(100% + 6px);
  z-index: 40;
  --skill-command-bg: var(--ag-raised);
  --skill-command-ink: var(--ag-ink);
  --skill-command-body: var(--ag-body);
  --skill-command-muted: var(--ag-muted);
  --skill-command-border: var(--ag-border);
  --skill-command-accent: var(--ag-accent-emphasis);
  --skill-command-focus: var(--ag-focus);
  --skill-command-selection: var(--ag-selection);
  --skill-command-input-bg: var(--ag-paper);
  --skill-command-shadow: 0 14px 34px rgb(0 0 0 / 22%);
  --skill-command-radius: 3px;
}

.agent-composer textarea {
  width: 100%;
  height: 64px;
  padding: 10px 12px 4px;
  border: 0;
  border-radius: 4px 4px 0 0;
  outline: 0;
  resize: none;
  background: transparent;
  color: var(--ag-ink);
  font-family: inherit;
  font-size: 13.5px;
  line-height: 1.6;
}

.agent-composer textarea:focus {
  box-shadow: none;
}

.agent-foot-mode {
  position: relative;
}

.agent-composer__bar {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  margin: 0 8px;
  padding: 5px 0 6px;
  border-top: 1px solid var(--ag-border-soft);
}

.agent-composer__spacer {
  flex: 1;
}

.agent-composer__skill {
  position: relative;
  flex: none;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 26px;
  height: 26px;
  padding: 0;
  color: var(--ag-body);
  background: transparent;
  border: 0;
  border-radius: 4px;
  cursor: pointer;
}

@media (hover: hover) and (pointer: fine) {
  .agent-composer__skill:hover {
    color: var(--ag-ink);
    background: var(--ag-selection);
  }
}

.agent-composer__skill.is-on {
  color: var(--ag-accent-emphasis);
  background: var(--ag-selection);
}

.agent-composer__skill.has-skill::after {
  content: '';
  position: absolute;
  top: 3px;
  right: 3px;
  width: 5px;
  height: 5px;
  background: var(--ag-accent-emphasis);
  border-radius: 50%;
}

.agent-composer__skill:disabled {
  cursor: default;
  opacity: 0.5;
}

.agent-mode-trigger {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  height: 26px;
  padding: 0 6px;
  color: var(--ag-body);
  font-size: 12px;
  white-space: nowrap;
  background: transparent;
  border: 0;
  border-radius: 4px;
  cursor: pointer;
}

.agent-mode-trigger > span {
  overflow: hidden;
  min-width: 0;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.agent-foot-mode {
  flex: 0 1 auto;
  min-width: 0;
}

@media (hover: hover) and (pointer: fine) {
  .agent-mode-trigger:hover {
    color: var(--ag-ink);
    background: var(--ag-selection);
  }
}

.agent-mode-trigger:disabled {
  cursor: default;
  opacity: 0.5;
}

.agent-mode-trigger__icon {
  flex: 0 0 auto;
}

.agent-mode-trigger__caret {
  color: var(--ag-muted);
}

.agent-mode-popover {
  position: absolute;
  right: 0;
  bottom: calc(100% + 8px);
  z-index: 40;
  width: 320px;
  padding: 6px;
  background: var(--ag-raised);
  border: 1px solid var(--ag-border);
  border-radius: 4px;
  box-shadow: 0 14px 34px rgb(0 0 0 / 22%);
}

.agent-mode-popover__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 6px 8px 8px;
  color: var(--ag-muted);
  font-size: 12px;
}



.agent-mode-item {
  display: flex;
  gap: 10px;
  align-items: flex-start;
  width: 100%;
  padding: 8px;
  color: var(--ag-body);
  text-align: left;
  background: transparent;
  border: 0;
  border-radius: 4px;
  cursor: pointer;
}

.agent-mode-item.is-active {
  background: var(--ag-selection);
}

@media (hover: hover) and (pointer: fine) {
  .agent-mode-item:hover {
    background: var(--ag-selection);
  }
}

.agent-mode-item__icon {
  display: inline-flex;
  flex: 0 0 16px;
  margin-top: 2px;
  color: var(--ag-body);
}

.agent-mode-item__body {
  flex: 1;
  min-width: 0;
}

.agent-mode-item__body strong {
  display: block;
  color: var(--ag-ink);
  font-size: 13px;
  font-weight: 600;
}

.agent-mode-item__body small {
  display: block;
  margin-top: 2px;
  color: var(--ag-muted);
  font-size: 12px;
  line-height: 1.45;
}

.agent-mode-item__check {
  flex: 0 0 auto;
  align-self: center;
  color: var(--ag-accent-emphasis);
}

.agent-foot-model {
  flex: 1 1 0;
  min-width: 80px;
  max-width: 240px;
}

.agent-foot-model :deep(.selected-model__raw) {
  font-size: 12px;
}

.agent-foot-model :deep(.t-input) {
  height: 26px;
  border-color: var(--ag-border-soft);
  font-size: 12px;
}

.agent-foot-model :deep(.t-input.t-is-focused) {
  border-color: var(--ag-accent);
  box-shadow: none;
}

.agent-send {
  flex: none;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 30px;
  height: 28px;
  padding: 0;
  border: 1px solid var(--ag-accent-emphasis);
  border-radius: 3px;
  background: var(--ag-accent-emphasis);
  color: var(--ag-accent-ink);
  cursor: pointer;
}

.agent-pending__diff {
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.agent-system-line {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  padding: 4px 0;
  color: var(--ag-muted);
  font-size: 12px;
}

.agent-draft-banner {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 12px;
  border-bottom: 1px solid var(--ag-border-soft);
  background: var(--ag-raised, var(--ag-paper));
  color: var(--ag-warn);
  font-size: 13px;
}

.agent-draft-banner span:first-child {
  flex: 1;
  min-width: 0;
}

.agent-merge-pane {
  display: flex;
  flex-direction: column;
  min-height: 0;
  flex: 1;
}

.agent-merge-pane__head {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 12px;
  border-bottom: 1px solid var(--ag-border-soft);
}

.agent-merge-pane__actions {
  margin-left: auto;
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
}

.agent-merge-pane__body {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  min-height: 0;
  flex: 1;
}

.agent-merge-pane__left,
.agent-merge-pane__right {
  display: flex;
  flex-direction: column;
  min-height: 0;
  min-width: 0;
}

.agent-merge-pane__left {
  border-right: 1px solid var(--ag-border-soft);
}

.agent-merge-pane__col-title {
  padding: 6px 12px;
  color: var(--ag-muted);
  font-size: 12px;
  border-bottom: 1px solid var(--ag-border-soft);
}

.agent-merge-pane__diff,
.agent-merge-pane__editor {
  flex: 1;
  min-height: 0;
  overflow: auto;
}

.agent-plan-card {
  border: 1px solid var(--ag-border-soft);
  border-radius: 4px;
  padding: 10px 12px;
  display: flex;
  flex-direction: column;
  gap: 6px;
  max-width: 70%;
}

.agent-plan-card header {
  display: flex;
  align-items: center;
  gap: 8px;
}

.agent-plan-card__progress {
  margin-left: auto;
  color: var(--ag-muted);
  font-size: 12px;
}

.agent-plan-card__hint {
  color: var(--ag-muted);
  font-size: 12px;
  margin: 0;
}

.agent-plan-pane {
  display: flex;
  flex-direction: column;
  min-height: 0;
  flex: 1;
  background: var(--ag-paper);
}

.agent-plan-pane__head {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 8px 12px;
  border-bottom: 1px solid var(--ag-border-soft);
}

.agent-plan-pane__title {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.agent-plan-pane__title strong {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.agent-plan-pane__rev {
  color: var(--ag-muted);
  font-size: 12px;
}

.agent-plan-pane__progress {
  color: var(--ag-muted);
  font-size: 12px;
  font-variant-numeric: tabular-nums;
}

.agent-plan-pane__actions {
  flex: none;
  margin-left: auto;
  display: flex;
  align-items: center;
  gap: 8px;
}

.agent-plan-pane__actions .agent-btn {
  white-space: nowrap;
}

.agent-plan-pane__stale {
  padding: 8px 12px;
  color: var(--ag-warn);
  font-size: 12px;
}

.agent-plan-steps {
  padding: 6px 12px 8px;
  border-bottom: 1px solid var(--ag-border-soft);
}

.agent-plan-steps__summary {
  display: flex;
  align-items: center;
  gap: 8px;
  color: var(--ag-muted);
  font-size: 12px;
  cursor: pointer;
}

.agent-plan-steps__progress {
  margin-left: auto;
  font-variant-numeric: tabular-nums;
}

.agent-plan-steps__list {
  display: flex;
  flex-direction: column;
  gap: 2px;
  margin-top: 6px;
}

.agent-plan-step {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  padding: 2px 6px;
  border-radius: 3px;
  font-size: 13px;
  line-height: 1.5;
}

.agent-plan-step.is-current {
  background: var(--ag-selection);
  color: var(--ag-ink);
  font-weight: 600;
}

.agent-plan-step__mark {
  flex: none;
  width: 18px;
  height: 18px;
  margin-top: 1px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border: 1px solid var(--ag-border-soft);
  border-radius: 3px;
  font-size: 12px;
}

.agent-plan-step.is-done .agent-plan-step__mark {
  color: var(--ag-add);
  border-color: var(--ag-add);
}

.agent-plan-step.is-blocked .agent-plan-step__mark {
  color: var(--ag-danger);
  border-color: var(--ag-danger);
}

.agent-plan-step.is-waiting_confirm .agent-plan-step__mark {
  color: var(--ag-warning);
  border-color: var(--ag-warning);
}

.agent-plan-step.is-in_progress .agent-plan-step__mark {
  color: var(--ag-accent);
  border-color: var(--ag-accent);
}

.agent-plan-step__title {
  flex: 1;
  min-width: 0;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
  overflow-wrap: anywhere;
}

.agent-plan-step__hint {
  flex: none;
  color: var(--ag-muted);
  font-size: 12px;
  white-space: nowrap;
}

.agent-plan-card__current {
  margin: 0;
  padding-left: 0;
  padding-right: 0;
}

.agent-plan-pane__editor {
  flex: 1;
  min-height: 0;
}

.agent-tab.is-plan {
  border-style: dashed;
}

.agent-diff-pane {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 10px 12px 12px;
  background: var(--ag-paper);
}

.agent-diff-pane__head {
  flex: none;
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
  color: var(--ag-body);
}

.agent-diff-pane__head strong {
  color: var(--ag-ink);
}

.agent-diff-pane__title {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.agent-diff-pane__close {
  width: 20px;
  height: 20px;
  display: inline-grid;
  place-items: center;
  border-radius: 3px;
  color: var(--ag-muted);
  cursor: pointer;
}

@media (hover: hover) and (pointer: fine) {
  .agent-diff-pane__close:hover {
    background: var(--ag-selection);
    color: var(--ag-ink);
  }
}

.agent-diff-pane__body {
  flex: 1;
  min-height: 0;
}

.agent-diff-pane__body :deep(.line-diff) {
  height: 100%;
}

.agent-diff-pane__body :deep(.line-diff__body) {
  flex: 1;
  min-height: 0;
  max-height: none;
}

.agent-send.is-stop {
  margin-right: 6px;
  border-color: var(--ag-danger);
  background: var(--ag-paper);
  color: var(--ag-danger);
}

@media (hover: hover) and (pointer: fine) {
  .agent-send.is-stop:hover {
    background: var(--ag-danger-soft);
  }
}

@media (hover: hover) and (pointer: fine) {
  .agent-send:hover {
    background: color-mix(in srgb, var(--ag-accent-emphasis) 88%, var(--ag-ink));
  }
}

.agent-restore {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 24px;
  background: var(--ag-paper);
  color: var(--ag-body);
  text-align: center;
}

.agent-restore strong {
  color: var(--ag-ink);
  font-size: 15px;
}

.agent-restore p {
  margin: 0;
  font-size: 13px;
}

.agent-restore__actions {
  display: flex;
  gap: 10px;
  margin-top: 8px;
}

/* live data additions */
.agent-hint {
  margin: 8px 6px;
  color: var(--ag-muted);
  font-size: 13px;
}

.agent-tree__empty {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 10px;
  padding: 12px 6px;
  color: var(--ag-body);
  font-size: 13px;
}

.agent-tree__empty p {
  margin: 0;
}

.agent-editor__empty {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 24px;
  color: var(--ag-muted);
  font-size: 12px;
  text-align: center;
}

.agent-editor__empty-icon {
  color: var(--ag-muted);
}

.agent-editor__empty p {
  margin: 0;
  color: var(--ag-ink);
  font-size: 14px;
}

.agent-chat__empty {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  padding: 24px;
  color: var(--ag-muted);
  font-size: 13px;
  text-align: center;
}

.agent-chat__empty-icon {
  width: 40px;
  height: 40px;
  display: grid;
  place-items: center;
  border: 1px solid var(--ag-border-soft);
  border-radius: 4px;
  color: var(--ag-accent);
}

.agent-chat__empty strong {
  color: var(--ag-ink);
  font-size: 14px;
}

.agent-chat__empty p {
  max-width: 340px;
  margin: 0;
  line-height: 1.6;
}

.agent-workspaces__empty {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 8px;
  padding: 6px;
}

.agent-thinking {
  margin: 0 0 10px;
  color: var(--ag-body);
  font-size: 13px;
}

.agent-thinking summary {
  color: var(--ag-muted);
  cursor: pointer;
}

.agent-thinking pre {
  max-height: 200px;
  margin: 6px 0 0;
  padding: 0 0 0 10px;
  overflow: auto;
  color: inherit;
  font-family: inherit;
  font-size: 13px;
  line-height: 1.6;
  white-space: pre-wrap;
  background: transparent;
  border: 0;
  border-left: 2px solid currentColor;
  border-radius: 0;
}

.agent-tool-error {
  margin: 6px 0 0;
  color: var(--ag-danger);
  font-size: 13px;
  white-space: pre-wrap;
}

.agent-state.is-warn {
  background: var(--ag-warning-soft);
  color: var(--ag-warning);
}

.agent-state.is-danger {
  background: var(--ag-danger-soft);
  color: var(--ag-danger);
}

.agent-answer {
  margin-top: 6px;
  color: var(--ag-ink);
  font-size: 14px;
  line-height: 1.7;
  overflow-wrap: anywhere;
}

.agent-answer :deep(pre.md-mermaid) {
  margin: 10px 0;
  padding: 8px 0;
  overflow-x: auto;
  text-align: center;
  background: transparent;
  border: 0;
}

.agent-answer :deep(pre.md-mermaid code) {
  padding: 0;
  background: none;
}

.agent-answer :deep(pre.md-mermaid svg) {
  display: block;
  max-width: 100%;
  height: auto;
  margin: 0 auto;
}

.agent-answer :deep(h1),
.agent-answer :deep(h2),
.agent-answer :deep(h3) {
  margin: 10px 0 6px;
  color: var(--ag-accent);
  font-size: 1.05em;
}

.agent-answer :deep(p) {
  margin: 6px 0;
}

.agent-answer :deep(ul),
.agent-answer :deep(ol) {
  padding-left: 20px;
  margin: 6px 0;
}

.agent-answer :deep(code) {
  padding: 1px 4px;
  font-family: var(--app-font-family-mono, monospace);
  font-size: 0.92em;
  background: var(--ag-code-bg);
  border: 1px solid var(--ag-border-soft);
  border-radius: 2px;
}

.agent-answer :deep(table) {
  margin: 8px 0;
  font-size: 13px;
  border-collapse: collapse;
}

.agent-answer :deep(th),
.agent-answer :deep(td) {
  padding: 4px 8px;
  border: 1px solid var(--ag-border-soft);
}

.agent-edit-strip {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 8px 10px;
  background: var(--ag-add-soft);
  border: 1px solid var(--ag-add);
  border-radius: 3px;
}

.agent-edit-row {
  display: flex;
  align-items: center;
  gap: 8px;
  color: var(--ag-ink);
  font-size: 13px;
}

.agent-edit-row svg {
  flex: none;
  color: var(--ag-add);
}

.agent-edit-row__label {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.agent-foot-sync {
  color: var(--ag-muted);
  font-size: 12px;
  white-space: nowrap;
}

.agent-text-btn.is-danger {
  color: var(--ag-danger);
}

/* The model picker now lives inside the mode popover. */

:global(.agent-model-popup) {
  --td-brand-color: var(--w-accent-agent, #0f4a85);
  --td-brand-color-hover: color-mix(in srgb, var(--w-accent-agent, #0f4a85) 82%, white);
  --td-brand-color-active: color-mix(in srgb, var(--w-accent-agent, #0f4a85) 78%, black);
  --td-brand-color-focus: color-mix(in srgb, var(--w-accent-agent, #0f4a85) 24%, transparent);
  --td-brand-color-light: color-mix(in srgb, var(--w-accent-agent, #0f4a85) 12%, white);
}

:global(.t-select__dropdown.agent-model-popup) {
  background: transparent;
  border: 0;
}

:global(.t-select__dropdown.agent-model-popup .t-popup__content) {
  box-sizing: border-box;
  background: var(--w-agent-surface, #ffffff);
  border: 1px solid var(--w-agent-border, var(--w-accent-agent, #0f4a85));
}

@media (hover: hover) and (pointer: fine) {
  :global(.agent-model-popup .t-select-option:hover) {
    background: color-mix(in srgb, var(--w-accent-agent, #0f4a85) 7%, var(--w-agent-surface, #ffffff));
  }
}

:global(.agent-model-popup .t-select-option.t-is-selected) {
  color: var(--w-accent-agent, #0f4a85);
  background: color-mix(in srgb, var(--w-accent-agent, #0f4a85) 12%, var(--w-agent-surface, #ffffff));
}

:global(.agent-model-popup .t-select-option.t-is-selected .t-icon) {
  color: var(--w-accent-agent, #0f4a85);
}

:global(html[theme-mode="dark"] .agent-model-popup) {
  --td-brand-color: #74b9ff;
  --td-brand-color-hover: #8ec8ff;
  --td-brand-color-active: #194fb1;
  --td-brand-color-focus: rgba(116, 185, 255, 0.24);
  --td-brand-color-light: #194fb1;
}

:global(html[theme-mode="dark"] .t-select__dropdown.agent-model-popup .t-popup__content) {
  background: #151b23;
  border-color: #b7bdc8;
}

@media (hover: hover) and (pointer: fine) {
  :global(html[theme-mode="dark"] .agent-model-popup .t-select-option:hover) {
    background: #212830;
  }
}

:global(html[theme-mode="dark"] .agent-model-popup .t-select-option.t-is-selected) {
  color: #74b9ff;
  background: rgba(25, 79, 177, 0.32);
}

:global(html[theme-mode="dark"] .agent-model-popup .t-select-option.t-is-selected .t-icon) {
  color: #74b9ff;
}

.agent-send:disabled {
  cursor: not-allowed;
  opacity: 0.55;
}

.agent-dialog {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.agent-field {
  display: flex;
  flex-direction: column;
  gap: 6px;
  color: var(--ag-body);
  font-size: 13px;
}

.agent-field.is-inline {
  flex-direction: row;
  align-items: center;
  gap: 8px;
}

.agent-field input,
.agent-field select {
  height: 32px;
  padding: 0 10px;
  color: var(--ag-ink);
  font-size: 13px;
  background: var(--ag-paper);
  border: 1px solid var(--ag-border);
  border-radius: 3px;
  outline: 0;
}

.agent-field input:focus,
.agent-field select:focus {
  border-color: var(--ag-focus);
}

.agent-dialog__actions {
  display: flex;
  justify-content: flex-end;
  gap: 10px;
  margin-top: 4px;
}

.agent-session-list,
.agent-version-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
  max-height: 420px;
  overflow: auto;
}

.agent-session-row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 10px;
  border: 1px solid var(--ag-border-soft);
  border-radius: 3px;
}

.agent-session-row.is-active {
  background: var(--ag-selection);
  border-color: var(--ag-accent);
}

.agent-session-row__main {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 0;
  color: var(--ag-ink);
  font-size: 13px;
  text-align: left;
  cursor: pointer;
  background: none;
  border: 0;
}

.agent-session-row__main span {
  overflow: hidden;
  color: var(--ag-muted);
  font-size: 12px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.agent-version-row {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 8px 10px;
  border: 1px solid var(--ag-border-soft);
  border-radius: 3px;
}

.agent-version-row__main {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
  color: var(--ag-ink);
  font-size: 13px;
}

.agent-version-row__main span,
.agent-version-row__main small {
  color: var(--ag-muted);
  font-size: 12px;
}

.agent-versions-dialog {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 8px;
  height: min(68vh, 680px);
  min-height: 360px;
}

.agent-versions-dialog > .agent-hint {
  margin: 0;
}

.agent-versions-title {
  margin: 0;
  color: var(--ag-ink);
  font-size: 15px;
  font-weight: 600;
}

.agent-version-row {
  cursor: pointer;
}

.agent-version-row.is-selected {
  background: var(--ag-selection);
  border-color: var(--ag-accent);
}

.agent-version-list.is-scroll {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  scrollbar-width: none;
}

.agent-version-list.is-scroll::-webkit-scrollbar {
  display: none;
}

.agent-version-check {
  flex: 0 0 auto;
  width: 14px;
  height: 14px;
  border: 1px solid var(--ag-border-soft);
  border-radius: 3px;
  position: relative;
}

.agent-version-check.is-on {
  background: var(--ag-accent);
  border-color: var(--ag-accent);
}

.agent-version-check.is-on::after {
  content: '';
  position: absolute;
  left: 4px;
  top: 1px;
  width: 4px;
  height: 8px;
  border: solid var(--ag-paper);
  border-width: 0 2px 2px 0;
  transform: rotate(45deg);
}

.agent-version-action {
  flex: 0 0 auto;
  min-width: 54px;
  padding: 3px 10px;
  color: var(--ag-ink);
  font-size: 12px;
  text-align: center;
  background: transparent;
  border: 1px solid var(--ag-border);
  border-radius: 3px;
  cursor: pointer;
}

.agent-version-action.is-current {
  color: #fff;
  background: var(--ag-accent);
  border-color: var(--ag-accent);
  cursor: default;
}

.agent-version-actions {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 12px;
  margin-top: auto;
  padding-top: 10px;
  border-top: 1px solid var(--ag-border-soft);
}

.agent-version-select {
  display: flex;
  align-items: center;
  height: 30px;
  padding: 0 8px 0 10px;
  border: 1px solid var(--ag-border);
  border-radius: 3px;
}

.agent-version-select select {
  min-width: 84px;
  color: var(--ag-ink);
  font-size: 13px;
  background: transparent;
  border: 0;
  outline: none;
  cursor: pointer;
}

.agent-versions-head {
  display: flex;
  align-items: center;
  min-height: 24px;
}

.agent-version-back {
  padding: 0 4px;
  color: var(--ag-ink);
  font-family: var(--app-font-family-mono, monospace);
  font-size: 16px;
  line-height: 1;
  background: none;
  border: 0;
  cursor: pointer;
}

:global(.agent-versions-dialog-host .t-dialog__header) {
  padding: 16px 32px 10px;
}

:global(.agent-versions-dialog-host .t-dialog__close) {
  top: 16px;
  right: 24px;
}

/* Dialog host: strip TDesign body padding so the compare panes can run
   edge-to-edge; the list view re-adds its own padding. The rule has to be
   global because the teleported dialog body sits outside this component's
   style scope. */
:global(.agent-versions-dialog-host) {
  padding: 0;
}

:global(.agent-versions-dialog-host .t-dialog__body) {
  padding: 0;
}

.agent-versions-dialog {
  padding: 20px 32px;
}

.agent-version-compare__grid {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-height: 0;
  margin: 0 -32px;
  overflow: hidden;
  border-top: 1px solid var(--ag-border-soft);
}

.agent-version-compare__head {
  position: relative;
  display: grid;
  grid-template-columns: 1fr 1fr;
  background: var(--ag-code-bg);
  border-bottom: 1px solid var(--ag-border-soft);
  font-size: 12px;
  font-weight: 600;
}

.agent-version-compare__head-cell {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  padding: 6px 12px;
}

.agent-version-compare__head-cell + .agent-version-compare__head-cell {
  border-left: 1px solid var(--ag-border-soft);
}

.agent-version-compare__panes {
  display: grid;
  grid-template-columns: 1fr 1fr;
  flex: 1;
  min-height: 0;
}

.agent-version-compare__pane {
  min-width: 0;
  overflow: auto;
  font-family: var(--app-font-family-mono, monospace);
  font-size: 12px;
  line-height: 1.55;
  scrollbar-width: none;
}

.agent-version-compare__pane + .agent-version-compare__pane {
  border-left: 1px solid var(--ag-border-soft);
}

.agent-version-compare__pane::-webkit-scrollbar {
  display: none;
}

.agent-version-compare__lines {
  min-width: max-content;
}

.agent-version-compare__line {
  display: flex;
  align-items: stretch;
  min-height: 19px;
  white-space: pre;
}

.agent-version-compare__line.is-del {
  background: var(--ag-danger-soft);
}

.agent-version-compare__line.is-add {
  background: var(--ag-add-soft);
}

.agent-version-compare__no {
  flex: 0 0 34px;
  padding: 0 6px;
  color: var(--ag-muted);
  text-align: right;
  user-select: none;
}

.agent-version-compare__text {
  flex: 1;
  padding-right: 12px;
  white-space: pre;
}

@media (max-width: 1100px) {
  .agent-workbench {
    grid-template-columns:
      var(--agent-tree-width, 250px) 1px minmax(0, 1fr) 1px
      var(--agent-chat-width, 392px);
  }

  .agent-page.is-chat-collapsed .agent-workbench {
    grid-template-columns: var(--agent-tree-width, 250px) 1px minmax(0, 1fr);
  }

  .agent-page.is-editor-collapsed .agent-workbench {
    grid-template-columns: var(--agent-tree-width, 250px) 1px minmax(0, 1fr);
  }

  .agent-page.is-editor-collapsed.is-chat-collapsed .agent-workbench {
    grid-template-columns: var(--agent-tree-width, 250px) minmax(0, 1fr);
  }

  .agent-foot-context {
    display: none;
  }
}

@media (max-width: 900px) {
  .agent-tree {
    display: none;
  }

  .agent-divider--tree,
  .agent-tree__split {
    display: none;
  }

  .agent-workbench {
    grid-template-columns: minmax(0, 1fr) 1px var(--agent-chat-width, 392px);
  }

  .agent-page.is-chat-collapsed .agent-workbench,
  .agent-page.is-editor-collapsed .agent-workbench,
  .agent-page.is-editor-collapsed.is-chat-collapsed .agent-workbench {
    grid-template-columns: minmax(0, 1fr);
  }
}

.agent-session-menu {
  position: fixed;
  z-index: 4000;
  min-width: 176px;
  display: flex;
  flex-direction: column;
  padding: 4px;
  border: 1px solid var(--w-agent-border, var(--w-accent-agent, #0f4a85));
  border-radius: 3px;
  background: var(--w-agent-surface, #ffffff);
  box-shadow: 0 8px 24px rgba(0, 0, 0, 0.18);
}

.agent-session-menu button {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 7px 10px;
  border: 0;
  background: transparent;
  color: var(--w-detail-text-primary, #292929);
  font-family: inherit;
  font-size: 13px;
  text-align: left;
  cursor: pointer;
}

@media (hover: hover) and (pointer: fine) {
  .agent-session-menu button:hover {
    background: color-mix(in srgb, var(--w-accent-agent, #0f4a85) 10%, var(--w-agent-surface, #ffffff));
    color: var(--w-accent-agent, #0f4a85);
  }
}

@media (hover: hover) and (pointer: fine) {
  .agent-session-menu button.is-danger:hover {
    background: rgba(181, 32, 13, 0.08);
    color: #b5200d;
  }
}

:global(html[theme-mode="dark"] .agent-session-menu) {
  background: #151b23;
  border-color: #b7bdc8;
  color: #ffffff;
}

:global(html[theme-mode="dark"] .agent-session-menu button) {
  color: #ffffff;
}

@media (hover: hover) and (pointer: fine) {
  :global(html[theme-mode="dark"] .agent-session-menu button:hover) {
    background: rgba(116, 185, 255, 0.16);
    color: #74b9ff;
  }
}

.agent-btn,
.agent-icon-btn,
.agent-bar-btn,
.agent-send,
.agent-mode-trigger,
.agent-composer__skill {
  transition: background-color 0.15s ease, border-color 0.15s ease, color 0.15s ease, transform 0.12s ease;
}

.agent-btn:not(:disabled):active,
.agent-icon-btn:not(:disabled):active,
.agent-bar-btn:not(:disabled):active,
.agent-send:not(:disabled):active,
.agent-mode-trigger:not(:disabled):active,
.agent-composer__skill:not(:disabled):active {
  transform: scale(0.98);
}

.agent-new-session-beam {
  border-radius: 3px;
}

@media (prefers-reduced-motion: reduce) {
  .agent-btn,
  .agent-icon-btn,
  .agent-bar-btn,
  .agent-send,
  .agent-mode-trigger,
  .agent-composer__skill,
  .agent-tab__close,
  .agent-composer__box {
    transition: none;
  }

  .agent-btn:not(:disabled):active,
  .agent-icon-btn:not(:disabled):active,
  .agent-bar-btn:not(:disabled):active,
  .agent-send:not(:disabled):active,
  .agent-mode-trigger:not(:disabled):active,
  .agent-composer__skill:not(:disabled):active {
    transform: none;
  }
}
</style>
