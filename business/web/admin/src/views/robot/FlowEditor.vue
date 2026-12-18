<template>
  <div class="flow-editor-page">
    <n-alert v-if="loadError" type="error" :show-icon="true">{{ loadError }}</n-alert>

    <n-card v-if="loading" :bordered="false" class="loading-card">正在读取话术草稿…</n-card>

    <template v-else-if="graph && currentSubAgent">
      <n-card :bordered="false" class="command-card search-card" :content-style="{ padding: '12px 16px' }">
        <div class="editor-commandbar">
          <div class="editor-title-block">
            <n-button quaternary size="small" @click="backToList">← 返回列表</n-button>
            <div class="title-divider" />
            <div class="canvas-section-controls">
              <span class="toolbar-caption">流程分区</span>
              <n-select
                v-model:value="selectedSubAgentId"
                size="small"
                :options="subAgentOptions"
                class="subagent-select"
                aria-label="流程分区"
                @update:value="changeSubAgent"
              />
              <n-button
                v-if="graph.entrySubAgentId !== currentSubAgent.id"
                size="tiny"
                type="primary"
                ghost
                @click="setEntrySubAgent"
              >设为流程入口</n-button>
              <span v-else class="entry-section-mark">流程入口分区</span>
            </div>
            <div class="title-divider" />
            <div class="flow-name-text" :title="flowName">{{ flowName || '未命名话术' }}</div>
            <div class="title-meta">
              <span class="meta-text">版本：{{ flow?.currentVersion || '未发布' }}</span>
              <n-tag size="small" :type="flow?.status === 'PUBLISHED' ? 'success' : 'default'">
                {{ statusLabels[flow?.status || ''] || flow?.status || '草稿' }}
              </n-tag>
              <span v-if="dirty" class="dirty-mark">有未保存修改</span>
            </div>
          </div>
          <div class="toolbar-actions">
            <n-button size="small" type="primary" secondary @click="openPhonePreview">电话预览</n-button>
            <n-button size="small" @click="openVersions">版本记录</n-button>
            <n-button size="small" :loading="saving" @click="saveDraft">保存草稿</n-button>
            <n-button size="small" type="primary" :loading="publishing" @click="confirmPublish">发布版本</n-button>
          </div>
        </div>
      </n-card>

      <div class="flow-workspace">
        <section class="canvas-column">
          <div class="canvas-frame">
            <FlowCanvas
              ref="canvasRef"
              :sub-agent="currentSubAgent"
              :selected-node-id="selectedNodeId"
              :selected-edge-id="selectedEdgeId"
              @select-node="selectNode"
              @select-edge="selectEdge"
              @add-next="addNextNode"
              @add-target="addTargetForEdge"
              @add-existing-branch="addExistingBranch"
              @delete-node="confirmRemoveNodeById"
              @delete-edge="confirmRemoveEdgeById"
              @set-entry="setEntryNodeById"
              @change-node-kind="changeNodeKind"
              @change-edge-kind="changeEdgeKind"
              @clear-selection="clearSelection"
            />
          </div>

          <div class="canvas-statusbar">
            <span>{{ currentSubAgent.nodes.length }} 个节点 · {{ currentSubAgent.edges.length }} 条分支</span>
            <span>分区入口：{{ nodeName(currentSubAgent.entryNodeId) }}</span>
            <n-button
              size="tiny"
              text
              :type="globalHandoffEnabled ? 'primary' : 'default'"
              @click="openGlobalHandoffSettings"
            >{{ globalHandoffEnabled ? '全局转人工已开启' : '设置全局转人工' }}</n-button>
            <n-button size="tiny" text type="primary" @click="openCreateEdge()">连接已有节点</n-button>
          </div>
        </section>

        <n-card :bordered="false" class="flow-inspector" :content-style="{ padding: '0' }">
          <!-- 节点配置 -->
          <template v-if="selectedNode">
            <div class="inspector-heading">
              <div class="inspector-title-copy">
                <span class="inspector-kicker">节点配置</span>
                <h2>{{ selectedNode.name || selectedNode.id }}</h2>
                <p>{{ selectedNode.id }}</p>
              </div>
              <n-button size="tiny" quaternary @click="clearSelection">概览</n-button>
            </div>

            <div class="inspector-body">
              <n-form label-placement="top" size="small" :show-feedback="false">
                <div class="form-grid">
                  <n-form-item label="节点名称">
                    <n-input v-model:value="selectedNode.name" size="small" />
                  </n-form-item>
                  <n-form-item label="节点类型">
                    <n-select v-model:value="selectedNode.kind" size="small" :options="nodeKindOptions" />
                  </n-form-item>
                  <n-form-item label="内部说明" class="full">
                    <n-input
                      v-model:value="selectedNode.description"
                      size="small"
                      placeholder="可选，仅用于编辑备注"
                    />
                  </n-form-item>

                  <n-form-item v-if="selectedNode.kind === 'launch'" label="入口跳转节点" class="full">
                    <n-select v-model:value="selectedNode.targetNodeId" size="small" :options="nodeOptions" />
                  </n-form-item>

                  <n-form-item v-if="selectedNode.kind === 'transfer'" label="人工队列" class="full">
                    <n-select
                      :value="transferQueueId"
                      size="small"
                      clearable
                      :loading="transferOptionsLoading"
                      :options="transferQueueOptions"
                      placeholder="选择转人工进入的队列"
                      @update:value="updateTransferQueue"
                    />
                  </n-form-item>
                  <n-form-item
                    v-if="selectedNode.kind === 'transfer' && transferQueueId && showTransferSkillSelect"
                    label="技能组"
                    class="full"
                  >
                    <n-select
                      :value="transferSkillGroupId"
                      size="small"
                      clearable
                      :loading="queueSkillsLoading"
                      :options="transferSkillOptions"
                      placeholder="请选择该队列使用的技能组"
                      @update:value="updateTransferSkill"
                    />
                  </n-form-item>
                  <div v-if="selectedNode.kind === 'transfer'" class="field-tip full">
                    转人工后直接进入所选人工队列，由 ACD 分配就绪坐席；不会重新拨打接入号，也不会再次进入机器人。队列仅关联一个技能组时会自动带出。
                  </div>
                  <div v-if="selectedTransferQueue" class="field-tip full">
                    当前去向：{{ selectedTransferQueue.queue_name }}<template v-if="selectedTransferSkill"> / {{ selectedTransferSkill.skill_name }}</template>。
                  </div>
                  <div
                    v-if="selectedNode.kind === 'transfer' && unsupportedTransferTarget"
                    class="field-tip field-tip-error full"
                  >
                    当前接入号或直接拨号配置已不再支持，请重新选择人工队列。
                  </div>
                  <div v-if="transferOptionsError" class="field-tip field-tip-error full">
                    {{ transferOptionsError }}
                  </div>

                  <n-form-item v-if="selectedNode.kind === 'llm'" label="模型提示词" class="full">
                    <n-input
                      v-model:value="selectedNode.promptTemplate"
                      type="textarea"
                      :autosize="{ minRows: 4, maxRows: 10 }"
                      placeholder="输入该节点的系统提示词"
                    />
                  </n-form-item>

                  <n-form-item v-if="selectedNode.kind === 'expert_agent'" label="专家分区" class="full">
                    <n-select
                      v-model:value="selectedNode.targetSubAgentId"
                      size="small"
                      :options="targetSubAgentOptions"
                      placeholder="选择另一个 subAgent"
                    />
                  </n-form-item>
                </div>
              </n-form>

              <div v-if="['normal', 'transfer', 'end'].includes(selectedNode.kind)" class="sentence-editor">
                <div class="subsection-head">
                  <div>
                    <strong>播报语句</strong>
                    <small>维护该节点的 TTS 播报文本。</small>
                  </div>
                  <n-button size="tiny" @click="addSentence">添加一句</n-button>
                </div>
                <div v-if="!selectedNode.sentences?.length" class="empty-box">尚未配置播报语句。</div>
                <div v-for="(sentence, index) in selectedNode.sentences" :key="index" class="sentence-row">
                  <span class="sentence-index">{{ index + 1 }}</span>
                  <n-input
                    :value="sentence.text || ''"
                    type="textarea"
                    :autosize="{ minRows: 2, maxRows: 6 }"
                    :placeholder="`第 ${index + 1} 句播报文本`"
                    @update:value="sentence.text = $event"
                  />
                  <n-button size="tiny" type="error" quaternary @click="removeSentence(index)">移除</n-button>
                </div>
              </div>

              <div class="outgoing-editor">
                <div class="subsection-head">
                  <div>
                    <strong>出口分支</strong>
                    <small>点击分支可编辑关键词、事件和匹配顺序。</small>
                  </div>
                  <n-button size="tiny" type="primary" ghost @click="addNextNode(selectedNode.id)">＋ 下一节点</n-button>
                </div>
                <div v-if="!outgoingEdges.length" class="empty-box">
                  还没有出口分支。没有后续分支时，通话会在本节点播报结束后挂机；可点击“下一节点”直接续写。
                </div>
                <button
                  v-for="edge in outgoingEdges"
                  :key="edge.id"
                  type="button"
                  class="outgoing-edge-item"
                  @click="selectEdge(edge.id)"
                >
                  <span class="edge-type-dot" :data-kind="edge.kind" />
                  <span class="outgoing-edge-copy">
                    <strong>{{ edge.name || (edge.intents || []).join(' / ') || edgeKindLabels[edge.kind] || edge.kind }}</strong>
                    <small>前往 {{ nodeName(edge.to) }}</small>
                  </span>
                  <span class="edge-order">{{ edgeKindLabels[edge.kind] || edge.kind }}</span>
                </button>
              </div>

              <div class="danger-row">
                <n-button
                  v-if="selectedNode.id !== currentSubAgent.entryNodeId"
                  size="tiny"
                  @click="setEntryNode(selectedNode)"
                >设为分区入口</n-button>
                <span v-else class="entry-section-mark">当前分区入口</span>
                <n-button size="tiny" type="error" quaternary @click="confirmRemoveNode(selectedNode)">删除节点</n-button>
              </div>
            </div>
          </template>

          <!-- 分支配置 -->
          <template v-else-if="selectedEdge">
            <div class="inspector-heading">
              <div class="inspector-title-copy">
                <span class="inspector-kicker">分支配置</span>
                <h2>{{ selectedEdge.name || edgeKindLabels[selectedEdge.kind] || '对话分支' }}</h2>
                <p>{{ selectedEdge.id }}</p>
              </div>
              <n-button size="tiny" quaternary @click="clearSelection">概览</n-button>
            </div>

            <div class="inspector-body">
              <n-form label-placement="top" size="small" :show-feedback="false">
                <div class="form-grid">
                  <n-form-item label="分支名称" class="full">
                    <n-input v-model:value="selectedEdge.name" size="small" placeholder="可选，例如：需要人工帮助" />
                  </n-form-item>
                  <n-form-item label="事件类型" class="full">
                    <n-select
                      :value="selectedEdge.kind"
                      size="small"
                      :options="edgeKindOptions"
                      @update:value="updateSelectedEdgeKind"
                    />
                  </n-form-item>
                  <n-form-item label="起点节点">
                    <n-select v-model:value="selectedEdge.from" size="small" :options="nodeOptions" />
                  </n-form-item>
                  <n-form-item label="终点节点">
                    <n-select v-model:value="selectedEdge.to" size="small" :options="nodeOptions" />
                  </n-form-item>
                  <n-form-item v-if="selectedEdge.kind === 'match'" label="命中关键词" class="full">
                    <n-input
                      v-model:value="edgeKeywordsText"
                      type="textarea"
                      :autosize="{ minRows: 4, maxRows: 10 }"
                      placeholder="每行一个，也可以使用逗号分隔"
                    />
                  </n-form-item>
                </div>
              </n-form>

              <div v-if="selectedEdge.kind === 'match'" class="switch-field">
                <span>包含匹配（用户句子中包含关键词即可命中）</span>
                <n-switch v-model:value="selectedEdge.contains" />
              </div>

              <n-form-item v-if="selectedEdge.kind === 'rejected'" label="拒识阈值" class="threshold-field">
                <n-input-number v-model:value="selectedEdge.threshold" :min="0" :max="100" style="width: 100%" />
              </n-form-item>

              <div class="edge-order-editor">
                <div>
                  <strong>同源分支顺序 {{ selectedEdgeIndex + 1 }} / {{ selectedEdgeSiblings.length }}</strong>
                  <small>只调整从“{{ nodeName(selectedEdge.from) }}”出发的分支；兜底分支通常放在关键词之后。</small>
                </div>
                <div class="order-buttons">
                  <n-button size="tiny" :disabled="selectedEdgeIndex <= 0" @click="moveSelectedEdge(-1)">前移</n-button>
                  <n-button
                    size="tiny"
                    :disabled="selectedEdgeIndex < 0 || selectedEdgeIndex >= selectedEdgeSiblings.length - 1"
                    @click="moveSelectedEdge(1)"
                  >后移</n-button>
                </div>
              </div>

              <div class="danger-row">
                <span>修改同步到画布，保存草稿后生效。</span>
                <n-button size="tiny" type="error" quaternary @click="confirmRemoveEdge(selectedEdge)">删除分支</n-button>
              </div>
            </div>
          </template>

          <!-- 当前分区概览 -->
          <template v-else>
            <div class="inspector-heading">
              <div class="inspector-title-copy">
                <span class="inspector-kicker">当前分区</span>
                <h2>{{ currentSubAgent.name || currentSubAgent.id }}</h2>
                <p>{{ currentSubAgent.id }}</p>
              </div>
            </div>
            <div class="inspector-body flow-overview">
              <div class="overview-entry">
                <span>分区入口节点</span>
                <strong>{{ nodeName(currentSubAgent.entryNodeId) }}</strong>
                <small>流程进入该分区后从这里开始执行。</small>
              </div>

              <section class="global-handoff-panel" :class="{ enabled: globalHandoffEnabled }">
                <div class="subsection-head">
                  <div>
                    <strong>全局转人工</strong>
                    <small>在任意可交互节点播报或等待回复时，优先识别客户的转人工要求。</small>
                  </div>
                  <n-switch
                    size="small"
                    :value="globalHandoffEnabled"
                    @update:value="toggleGlobalHandoff"
                  />
                </div>
                <template v-if="globalHandoffEnabled && graph.globalHandoff">
                  <n-form label-placement="top" size="small">
                    <n-form-item label="全局关键词">
                      <n-input
                        v-model:value="globalHandoffKeywordsText"
                        type="textarea"
                        :autosize="{ minRows: 2, maxRows: 6 }"
                        placeholder="每行一个，也可以使用逗号分隔"
                      />
                    </n-form-item>
                    <n-form-item label="ASR 识别纠错词（整句匹配，可选）">
                      <n-input
                        v-model:value="globalHandoffAliasesText"
                        type="textarea"
                        :autosize="{ minRows: 1, maxRows: 4 }"
                        placeholder="每行一个，仅填写已确认的误识别整句"
                      />
                    </n-form-item>
                    <n-form-item label="转接节点（可跨流程分区）">
                      <n-select
                        :value="globalHandoffTargetValue"
                        :options="globalTransferNodeOptions"
                        placeholder="选择已配置人工队列的转人工节点"
                        @update:value="updateGlobalHandoffTarget"
                      />
                    </n-form-item>
                  </n-form>
                  <div class="field-tip">
                    关键词按包含匹配；纠错词按整句精确匹配，只建议填写已确认的误识别结果。命中后会停止当前机器人播报，并优先于当前节点的普通分支、兜底分支和模型匹配。目标节点的人工队列、技能组及转接播报仍在节点配置中维护。
                  </div>
                  <div v-if="!globalTransferNodeOptions.length" class="field-tip field-tip-error">
                    当前流程还没有转人工节点。请先把一个节点切换为“转人工”并选择人工队列，再选择该节点作为全局目标。
                  </div>
                </template>
                <div v-else class="global-handoff-off">
                  开启后，客户说“转人工”“人工客服”等关键词时，无需在每个节点重复配置分支。
                </div>
              </section>

              <div class="canvas-guide">
                <strong>画布操作</strong>
                <p>点击话术节点或蓝色条件卡，右侧直接显示配置。选中节点后点击“＋”，会同时创建下一段话术和默认条件；选中条件后点击“＋”可新建或替换目标节点，点击“×”只删除条件并保留下游节点。</p>
                <p>空白处拖动平移，Ctrl + 滚轮缩放，双击空白恢复 100%。节点右侧的“−/＋”用于折叠或展开下游，右键节点可切换类型、设为入口或连接已有节点。</p>
                <p>树布局根据对话关系自动排列；汇合、循环和跨分支跳转以引用卡提示，不会改成自由拖拽画布。</p>
              </div>
              <div class="overview-branches">
                <div class="subsection-head">
                  <div><strong>全部分支</strong><small>按当前匹配顺序排列。</small></div>
                  <n-button size="tiny" @click="openCreateEdge()">添加分支</n-button>
                </div>
                <div v-if="!currentSubAgent.edges.length" class="empty-box">当前分区还没有对话分支。</div>
                <button
                  v-for="(edge, index) in currentSubAgent.edges"
                  :key="edge.id"
                  type="button"
                  class="overview-edge-item"
                  @click="selectEdge(edge.id)"
                >
                  <span class="overview-index">{{ index + 1 }}</span>
                  <span class="overview-edge-copy">
                    <strong>{{ edge.name || (edge.intents || []).join(' / ') || edgeKindLabels[edge.kind] || edge.kind }}</strong>
                    <small>{{ nodeName(edge.from) }} → {{ nodeName(edge.to) }}</small>
                  </span>
                </button>
              </div>
            </div>
          </template>
        </n-card>
      </div>
    </template>

    <n-card v-else-if="!loading" :bordered="false" class="loading-card">
      <h3>流程内容无法显示</h3>
      <p>请检查该话术是否包含 subAgents 图结构，或返回话术列表后重新打开。</p>
      <n-button style="margin-top: 12px" @click="backToList">返回话术列表</n-button>
    </n-card>

    <!-- 添加/连接已有分支 -->
    <n-modal v-model:show="showEdgeEditor" preset="card" title="添加对话分支" style="width: 620px; max-width: calc(100vw - 32px)">
      <n-form label-placement="top" size="small">
        <div class="form-grid">
          <n-form-item label="起点节点">
            <n-select v-model:value="edgeForm.from" :options="nodeOptions" />
          </n-form-item>
          <n-form-item label="终点节点">
            <n-select v-model:value="edgeForm.to" :options="nodeOptions" />
          </n-form-item>
          <n-form-item label="事件类型">
            <n-select v-model:value="edgeForm.kind" :options="edgeKindOptions" />
          </n-form-item>
          <n-form-item label="分支名称">
            <n-input v-model:value="edgeForm.name" placeholder="可选，例如：需要人工帮助" />
          </n-form-item>
          <n-form-item v-if="edgeForm.kind === 'match'" label="命中关键词" class="full">
            <n-input
              v-model:value="edgeForm.intentsText"
              type="textarea"
              :autosize="{ minRows: 3, maxRows: 8 }"
              placeholder="每行一个，也可以使用逗号分隔"
            />
          </n-form-item>
        </div>
      </n-form>
      <div v-if="edgeForm.kind === 'match'" class="switch-field">
        <span>包含匹配（用户句子中包含关键词即可命中）</span>
        <n-switch v-model:value="edgeForm.contains" />
      </div>
      <n-form-item v-if="edgeForm.kind === 'rejected'" label="拒识阈值" style="margin-top: 12px">
        <n-input-number v-model:value="edgeForm.threshold" :min="0" :max="100" style="width: 100%" />
      </n-form-item>
      <template #footer>
        <n-button @click="showEdgeEditor = false">取消</n-button>
        <n-button type="primary" @click="submitEdge">确定</n-button>
      </template>
    </n-modal>

    <!-- 版本记录 -->
    <n-modal v-model:show="showVersions" preset="card" title="发布版本记录" style="width: min(1080px, calc(100vw - 32px))">
      <div class="version-layout">
        <div class="version-list">
          <div v-if="versionsLoading" class="loading-card">正在读取版本…</div>
          <div v-else-if="!versions.length" class="empty-box">还没有发布版本。</div>
          <template v-else>
            <button
              v-for="version in versions"
              :key="version.id"
              type="button"
              class="version-item"
              :class="{ active: version.id === selectedVersionId }"
              @click="viewVersion(version)"
            >
              <strong>{{ version.versionNo }}</strong>
              <span>{{ formatDateTime(version.publishedAt || version.createdAt) }}</span>
              <code>{{ version.md5.slice(0, 10) }}</code>
            </button>
          </template>
        </div>
        <div class="version-detail">
          <template v-if="selectedVersion">
            <div class="version-detail-head">
              <div>
                <strong>{{ selectedVersion.versionNo }} 快照</strong>
                <small>{{ selectedVersion.md5 }}</small>
              </div>
              <n-button size="small" @click="confirmLoadVersion">载入到草稿</n-button>
            </div>
            <div v-if="versionLoading" class="loading-card">正在读取快照…</div>
            <pre v-else-if="versionGraph" class="version-json">{{ JSON.stringify(versionGraph, null, 2) }}</pre>
          </template>
          <div v-else class="empty-box version-empty">选择左侧版本查看不可变图快照。</div>
        </div>
      </div>
    </n-modal>

    <!-- 真实电话预览：当前画布注册为临时流程，由 robotctl 发起呼叫 -->
    <n-modal
      v-model:show="showPreview"
      preset="card"
      title="电话预览"
      style="width: min(620px, calc(100vw - 32px))"
      @after-leave="stopPreviewPolling"
    >
      <div class="preview-notice">
        将使用编辑器当前画布发起真实呼叫，无需先保存或发布。呼叫会经过 robotctl、FreeSWITCH 和语音媒体链路；这里不是网页文字对话。
      </div>

      <n-form label-placement="top" size="small">
        <div class="form-grid">
          <n-form-item label="呼叫方式">
            <n-select
              v-model:value="previewForm.endpointType"
              :options="previewEndpointOptions"
              :disabled="previewStarting || previewActive"
            />
          </n-form-item>
          <n-form-item :label="previewForm.endpointType === 'extension' ? '软电话分机' : '被叫号码'">
            <n-input
              v-model:value="previewForm.callee"
              :disabled="previewStarting || previewActive"
              :placeholder="previewForm.endpointType === 'extension' ? '例如 6003' : '例如 13800138000'"
            />
          </n-form-item>
          <n-form-item v-if="previewForm.endpointType === 'gateway'" label="SIP 中继 Gateway">
            <n-input
              v-model:value="previewForm.gateway"
              :disabled="previewStarting || previewActive"
              placeholder="FreeSWITCH gateway 名称"
            />
          </n-form-item>
          <n-form-item label="主叫号码（可选）">
            <n-input
              v-model:value="previewForm.caller"
              :disabled="previewStarting || previewActive"
              placeholder="留空由 robotctl 使用默认值"
            />
          </n-form-item>
        </div>
      </n-form>

      <div class="preview-call-state" :class="previewState">
        <div class="preview-state-head">
          <span class="preview-state-dot" />
          <strong>{{ previewStateText }}</strong>
          <n-button
            v-if="previewCallId && !previewTerminal"
            size="tiny"
            quaternary
            :loading="previewPolling"
            @click="refreshPreviewStatus"
          >刷新状态</n-button>
        </div>
        <p>{{ previewHint }}</p>
        <code v-if="previewCallId" class="preview-call-id">callId: {{ previewCallId }}</code>
      </div>

      <div v-if="previewError" class="preview-error">{{ previewError }}</div>
      <div v-if="previewCleanupWarning" class="preview-warning">{{ previewCleanupWarning }}</div>

      <template #footer>
        <div class="preview-footer">
          <n-button size="small" @click="showPreview = false">关闭</n-button>
          <n-button
            v-if="previewCallId && previewActive"
            size="small"
            type="error"
            ghost
            :loading="previewHangingUp"
            :disabled="previewStarting"
            @click="hangupPreviewCall"
          >挂断并清理</n-button>
          <n-button
            v-else
            size="small"
            type="primary"
            :loading="previewStarting"
            :disabled="previewHangingUp"
            @click="startPhoneCall"
          >{{ previewTerminal ? '再次发起预览呼叫' : '发起预览呼叫' }}</n-button>
        </div>
      </template>
    </n-modal>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { dialog, message } from '@/utils/naive'
import { formatDateTime } from '@/utils/format'
import FlowCanvas from './components/FlowCanvas.vue'
import { getQueueAgents, getQueueAll } from '@/api/queue'
import { getSkillGroupAll } from '@/api/agent'
import type { QueueInfo } from '@/types/queue'
import type { SkillGroup } from '@/types/agent'
import {
  getRobotFlowDetail,
  getRobotFlowPhonePreview,
  getRobotFlowVersionDetail,
  getRobotFlowVersions,
  hangupRobotFlowPhonePreview,
  publishRobotFlow,
  saveRobotFlowDraft,
  startRobotFlowPhonePreview,
  type Flow,
  type FlowEdge,
  type FlowGraphDocument,
  type FlowNode,
  type FlowSubAgent,
  type FlowVersion,
} from '@/api/robotFlow'

const route = useRoute()
const router = useRouter()
const flowId = String(route.params.flowId || '')

const flow = ref<Flow | null>(null)
const graph = ref<FlowGraphDocument | null>(null)
const flowName = ref('')
const selectedSubAgentId = ref('')
const selectedNodeId = ref('')
const selectedEdgeId = ref('')
const canvasRef = ref<InstanceType<typeof FlowCanvas> | null>(null)
const loading = ref(true)
const loadError = ref('')
const saving = ref(false)
const publishing = ref(false)
const savedName = ref('')
const savedGraph = ref('')

const showEdgeEditor = ref(false)
const edgeForm = reactive({
  from: '',
  to: '',
  kind: 'match',
  name: '',
  intentsText: '',
  contains: true,
  threshold: 0,
})

const showVersions = ref(false)
const versionsLoading = ref(false)
const versions = ref<FlowVersion[]>([])
const selectedVersionId = ref<number | null>(null)
const versionLoading = ref(false)
const versionGraph = ref<FlowGraphDocument | null>(null)

const showPreview = ref(false)
const previewStarting = ref(false)
const previewHangingUp = ref(false)
const previewPolling = ref(false)
const previewCallId = ref('')
const previewFlowId = ref('')
const previewState = ref('idle')
const previewHangupCause = ref('')
const previewError = ref('')
const previewCleanupWarning = ref('')
let previewTimer: ReturnType<typeof setInterval> | null = null
const previewForm = reactive({
  endpointType: 'extension' as 'extension' | 'gateway',
  // 保留当前联调环境的常用分机，发起前可改成任意已注册分机或号码。
  callee: '6003',
  caller: '',
  gateway: '',
})
const previewEndpointOptions = [
  { label: '软电话分机', value: 'extension' },
  { label: 'SIP 中继 / 出局号码', value: 'gateway' },
]

const handoffPrefix = 'vocara_robot_handoff_'
const queueHandoffPattern = /^vocara_robot_handoff_t(\d+)_q(\d+)_s(\d+)$/
const defaultGlobalHandoffKeywords = ['转人工', '人工客服', '接人工', '找人工', '真人客服']
const defaultGlobalHandoffAliases = ['转为光', '白光', '白宫', '广一波']
const queues = ref<QueueInfo[]>([])
const skillGroups = ref<SkillGroup[]>([])
const queueSkillIdsCache = ref<Record<number, number[]>>({})
const transferOptionsLoading = ref(false)
const queueSkillsLoading = ref(false)
const transferOptionsError = ref('')

const previewActive = computed(() => ['init', 'dialing', 'answered'].includes(previewState.value))
const previewTerminal = computed(() => ['closed', 'failed'].includes(previewState.value))
const previewStateLabels: Record<string, string> = {
  idle: '尚未呼叫',
  init: '正在创建呼叫',
  dialing: '等待振铃或接听',
  answered: '已接听',
  closed: '通话已结束',
  failed: '呼叫失败',
}
const previewStateText = computed(() => previewStateLabels[previewState.value] || previewState.value)
const previewHint = computed(() => {
  const callee = previewForm.callee.trim() || '被叫号码'
  if (previewState.value === 'idle') {
    return '请确认 robot 四个语音核心、FreeSWITCH 和软电话已就绪。发起呼叫只表示 originate 请求被受理，不等于对方已振铃或接听。'
  }
  if (previewState.value === 'init' || previewState.value === 'dialing') {
    return `正在等待 FreeSWITCH 处理到 ${callee} 的呼叫。若分机未注册或路由失败，状态中会显示挂断原因。`
  }
  if (previewState.value === 'answered') {
    return '电话已接听。请直接对软电话说话并收听节点播报；ASR、TTS 和分支执行结果以通话及 robot 服务日志为准。'
  }
  if (previewState.value === 'closed') {
    return `通话已结束${previewHangupCause.value ? `，挂断原因：${previewHangupCause.value}` : ''}。临时预览图已清理或等待自动过期。`
  }
  if (previewState.value === 'failed') {
    const cause = (previewHangupCause.value || '').toUpperCase()
    if (cause.includes('USER_NOT_REGISTERED') || cause.includes('SUBSCRIBER_ABSENT') || cause.includes('NOT_REGISTERED')) {
      return 'FreeSWITCH 未找到该注册分机。请确认软电话注册在 robotctl 当前连接的 FreeSWITCH 上，或改用已配置的 SIP 中继。'
    }
    return `呼叫失败${previewHangupCause.value ? `：${previewHangupCause.value}` : ''}。请检查 robotctl 与 FreeSWITCH 的连接、被叫注册位置和路由，并查看 vocara/logs/robot/robotctl.log。`
  }
  return '可手动刷新呼叫状态；关闭弹窗不会自动挂断当前通话。'
})

const nodeKindOptions = [
  { label: '对话播报（normal）', value: 'normal' },
  { label: '大模型回复（llm）', value: 'llm' },
  { label: '专家分区（expert_agent）', value: 'expert_agent' },
  { label: '转人工（transfer）', value: 'transfer' },
  { label: '结束节点（end）', value: 'end' },
  { label: '旧版入口跳转（launch）', value: 'launch' },
]
const edgeKindOptions = [
  { label: '关键词命中（match）', value: 'match' },
  { label: '静默（silence）', value: 'silence' },
  { label: '非静默（non_silence）', value: 'non_silence' },
  { label: '拒识（rejected）', value: 'rejected' },
  { label: '未命中兜底（fallback）', value: 'fallback' },
  { label: '专家完成（expert_agent_complete）', value: 'expert_agent_complete' },
]
const nodeKindLabels: Record<string, string> = {
  launch: '入口跳转',
  normal: '对话播报',
  llm: '大模型',
  expert_agent: '专家分区',
  transfer: '转人工',
  end: '结束',
}
const edgeKindLabels: Record<string, string> = {
  match: '关键词',
  silence: '静默',
  non_silence: '非静默',
  rejected: '拒识',
  fallback: '兜底',
  expert_agent_complete: '专家完成',
}
const statusLabels: Record<string, string> = {
  DRAFT: '草稿',
  REVIEWING: '审核中',
  REJECTED: '未通过',
  PENDING: '待发布',
  PUBLISHED: '已发布',
}

const dirty = computed(() => (
  flowName.value !== savedName.value || JSON.stringify(graph.value) !== savedGraph.value
))
const subAgents = computed(() => graph.value?.subAgents || [])
const currentSubAgent = computed(() => (
  subAgents.value.find((item) => item.id === selectedSubAgentId.value) || subAgents.value[0] || null
))
const selectedNode = computed(() => (
  currentSubAgent.value?.nodes.find((item) => item.id === selectedNodeId.value) || null
))
const queueHandoffSelection = computed(() => parseQueueHandoffTarget(selectedNode.value?.transferTarget))
const unsupportedTransferTarget = computed(() => {
  const raw = (selectedNode.value?.transferTarget || '').trim()
  return !!raw && !queueHandoffSelection.value
})
const transferQueueId = computed(() => queueHandoffSelection.value?.queueId || null)
const transferSkillGroupId = computed(() => queueHandoffSelection.value?.skillGroupId || null)
const selectedTransferQueue = computed(() => (
  queues.value.find((item) => item.id === transferQueueId.value) || null
))
const selectedTransferSkill = computed(() => (
  skillGroups.value.find((item) => item.id === transferSkillGroupId.value) || null
))
const selectedQueueSkillIds = computed(() => {
  const queueId = selectedTransferQueue.value?.id
  if (!queueId) return []
  return queueSkillIdsCache.value[queueId] || parseQueueSkillIds(selectedTransferQueue.value?.skill_ids)
})
const showTransferSkillSelect = computed(() => selectedQueueSkillIds.value.length !== 1)
const transferQueueOptions = computed(() => queues.value.map((item) => ({
  label: `${item.queue_name || `队列 #${item.id}`}${item.status === 1 ? '' : '（已停用）'}`,
  value: item.id,
  disabled: item.status !== 1,
})))
const transferSkillOptions = computed(() => {
  const allowedIds = selectedQueueSkillIds.value
  const items = allowedIds.length
    ? skillGroups.value.filter((item) => allowedIds.includes(item.id))
    : skillGroups.value
  return items.map((item) => ({
    label: `${item.skill_name || `技能组 #${item.id}`}${item.status === 1 ? '' : '（已停用）'}`,
    value: item.id,
    disabled: item.status !== 1,
  }))
})

watch(() => selectedNode.value?.id, () => {
  void ensureSelectedQueueSkills()
})
const selectedEdge = computed(() => (
  currentSubAgent.value?.edges.find((item) => item.id === selectedEdgeId.value) || null
))
const outgoingEdges = computed(() => {
  if (!selectedNode.value || !currentSubAgent.value) return []
  return currentSubAgent.value.edges.filter((edge) => edge.from === selectedNode.value?.id)
})
const selectedEdgeSiblings = computed(() => {
  if (!selectedEdge.value || !currentSubAgent.value) return []
  return currentSubAgent.value.edges.filter((edge) => edge.from === selectedEdge.value?.from)
})
const selectedEdgeIndex = computed(() => (
  selectedEdgeSiblings.value.findIndex((edge) => edge.id === selectedEdgeId.value)
))
const edgeKeywordsText = computed({
  get: () => (selectedEdge.value?.intents || []).join('\n'),
  set: (value: string) => {
    if (selectedEdge.value) selectedEdge.value.intents = parseKeywords(value)
  },
})
const subAgentOptions = computed(() => subAgents.value.map((item) => ({
  label: item.name || item.id,
  value: item.id,
})))
const nodeOptions = computed(() => (currentSubAgent.value?.nodes || []).map((item) => ({
  label: `${item.name || item.id}（${nodeKindLabels[item.kind] || item.kind}）`,
  value: item.id,
})))
const targetSubAgentOptions = computed(() => subAgents.value
  .filter((item) => item.id !== currentSubAgent.value?.id)
  .map((item) => ({ label: item.name || item.id, value: item.id })))
const selectedVersion = computed(() => versions.value.find((item) => item.id === selectedVersionId.value) || null)
const globalHandoff = computed(() => graph.value?.globalHandoff || null)
const globalHandoffEnabled = computed(() => globalHandoff.value?.enabled === true)
const globalTransferNodes = computed(() => {
  const result: Array<{ subAgent: FlowSubAgent; node: FlowNode }> = []
  for (const subAgent of subAgents.value) {
    for (const node of subAgent.nodes || []) {
      if (node.kind === 'transfer') result.push({ subAgent, node })
    }
  }
  return result
})
const globalTransferNodeOptions = computed(() => globalTransferNodes.value.map(({ subAgent, node }) => ({
  label: `${subAgent.name || subAgent.id} / ${node.name || node.id}`,
  value: encodeGlobalHandoffTarget(subAgent.id, node.id),
})))
const globalHandoffTargetValue = computed(() => {
  const handoff = globalHandoff.value
  if (!handoff?.targetSubAgentId || !handoff.targetNodeId) return null
  return encodeGlobalHandoffTarget(handoff.targetSubAgentId, handoff.targetNodeId)
})
const globalHandoffKeywordsText = computed({
  get: () => (globalHandoff.value?.keywords || []).join('\n'),
  set: (value: string) => {
    if (graph.value?.globalHandoff) graph.value.globalHandoff.keywords = parseKeywords(value)
  },
})
const globalHandoffAliasesText = computed({
  get: () => (globalHandoff.value?.aliases || []).join('\n'),
  set: (value: string) => {
    if (graph.value?.globalHandoff) graph.value.globalHandoff.aliases = parseKeywords(value)
  },
})

function createFallbackGraph(id: string): FlowGraphDocument {
  const subAgent: FlowSubAgent = {
    id: 'main',
    name: '主流程',
    entryNodeId: 'node-greeting',
    nodes: [
      {
        id: 'node-greeting',
        name: '问候开场',
        kind: 'normal',
        sentences: [{ type: 0, text: '您好，请在这里填写开场播报内容。' }],
      },
    ],
    edges: [],
  }
  return {
    flowId: id,
    version: 'draft',
    entrySubAgentId: subAgent.id,
    subAgents: [subAgent],
  }
}

function normalizeGraph(raw: FlowGraphDocument | null | undefined, id: string): FlowGraphDocument {
  if (raw && Array.isArray(raw.subAgents)) {
    if (!raw.subAgents.length) {
      raw.subAgents.push({ id: 'main', name: '主流程', entryNodeId: '', nodes: [], edges: [] })
    }
    if (!raw.entrySubAgentId) raw.entrySubAgentId = raw.subAgents[0].id
    for (const sub of raw.subAgents) {
      if (!Array.isArray(sub.nodes)) sub.nodes = []
      if (!Array.isArray(sub.edges)) sub.edges = []
      if (!sub.entryNodeId) sub.entryNodeId = sub.nodes[0]?.id || ''
    }
    if (raw.globalHandoff) {
      raw.globalHandoff.enabled = raw.globalHandoff.enabled === true
      if (!Array.isArray(raw.globalHandoff.keywords)) raw.globalHandoff.keywords = []
      if (!Array.isArray(raw.globalHandoff.aliases)) {
        raw.globalHandoff.aliases = [...defaultGlobalHandoffAliases]
      }
    }
    return raw
  }
  return createFallbackGraph(id)
}

function rememberSaved() {
  savedName.value = flowName.value
  savedGraph.value = JSON.stringify(graph.value)
}

function ensureSelection() {
  const subs = subAgents.value
  if (!subs.length) {
    selectedSubAgentId.value = ''
    selectedNodeId.value = ''
    selectedEdgeId.value = ''
    return
  }
  let sub = subs.find((item) => item.id === selectedSubAgentId.value)
  if (!sub) sub = subs.find((item) => item.id === graph.value?.entrySubAgentId) || subs[0]
  selectedSubAgentId.value = sub.id
  if (!sub.nodes?.some((item) => item.id === selectedNodeId.value)) {
    selectedNodeId.value = sub.entryNodeId || sub.nodes?.[0]?.id || ''
  }
  if (selectedEdgeId.value && !sub.edges?.some((item) => item.id === selectedEdgeId.value)) {
    selectedEdgeId.value = ''
  }
}

function changeSubAgent(subAgentId: string) {
  selectedSubAgentId.value = subAgentId
  selectedNodeId.value = ''
  selectedEdgeId.value = ''
  ensureSelection()
  void nextTick(() => canvasRef.value?.fitView())
}

function selectNode(nodeId: string) {
  selectedNodeId.value = nodeId
  selectedEdgeId.value = ''
}

function selectEdge(edgeId: string) {
  selectedEdgeId.value = edgeId
  selectedNodeId.value = ''
}

function clearSelection() {
  selectedNodeId.value = ''
  selectedEdgeId.value = ''
}

function openGlobalHandoffSettings() {
  clearSelection()
  void nextTick(() => {
    document.querySelector<HTMLElement>('.flow-inspector')?.scrollTo({ top: 0 })
  })
}

function encodeGlobalHandoffTarget(subAgentId: string, nodeId: string): string {
  return `${subAgentId}::${nodeId}`
}

function decodeGlobalHandoffTarget(value: string): { subAgentId: string; nodeId: string } | null {
  const separator = value.indexOf('::')
  if (separator <= 0 || separator === value.length - 2) return null
  return {
    subAgentId: value.slice(0, separator),
    nodeId: value.slice(separator + 2),
  }
}

function toggleGlobalHandoff(enabled: boolean) {
  if (!graph.value) return
  if (!enabled) {
    if (graph.value.globalHandoff) graph.value.globalHandoff.enabled = false
    return
  }
  const targets = globalTransferNodes.value
  if (!targets.length) {
    message.warning('请先在画布中添加并配置转人工节点')
    return
  }
  const existing = graph.value.globalHandoff
  const existingTarget = targets.find(({ subAgent, node }) => (
    subAgent.id === existing?.targetSubAgentId && node.id === existing?.targetNodeId
  ))
  const target = existingTarget || targets[0]
  const keywords = (existing?.keywords || []).some((item) => item.trim())
    ? [...(existing?.keywords || [])]
    : [...defaultGlobalHandoffKeywords]
  const aliases = Array.isArray(existing?.aliases)
    ? [...(existing?.aliases || [])]
    : [...defaultGlobalHandoffAliases]
  graph.value.globalHandoff = {
    enabled: true,
    keywords,
    aliases,
    targetSubAgentId: target.subAgent.id,
    targetNodeId: target.node.id,
  }
}

function updateGlobalHandoffTarget(value: string) {
  const target = decodeGlobalHandoffTarget(value)
  if (!target || !graph.value?.globalHandoff) return
  graph.value.globalHandoff.targetSubAgentId = target.subAgentId
  graph.value.globalHandoff.targetNodeId = target.nodeId
}

function applyServerGraph(next: FlowGraphDocument) {
  graph.value = normalizeGraph(next, flowId)
  ensureSelection()
}

async function loadFlow() {
  loading.value = true
  loadError.value = ''
  try {
    const detail = await getRobotFlowDetail(flowId)
    flow.value = detail.flow
    flowName.value = detail.flow.flowName
    graph.value = normalizeGraph(detail.graph, flowId)
    ensureSelection()
    rememberSaved()
  } catch (error: any) {
    loadError.value = error?.message || '话术读取失败'
  } finally {
    loading.value = false
  }
}

function requireGraph(): boolean {
  if (!flowName.value.trim()) {
    message.warning('请输入话术名称')
    return false
  }
  if (!graph.value || !Array.isArray(graph.value.subAgents)) {
    message.warning('流程 JSON 缺少 subAgents 数组')
    return false
  }
  return true
}

async function saveDraft() {
  if (!requireGraph() || saving.value) return false
  const invalidTransfer = validateTransferTargets()
  if (invalidTransfer) {
    message.warning(invalidTransfer)
    return false
  }
  saving.value = true
  loadError.value = ''
  try {
    const detail: any = await saveRobotFlowDraft(flowId, flowName.value.trim(), graph.value as FlowGraphDocument)
    if (detail?.flow) {
      flow.value = detail.flow
      flowName.value = detail.flow.flowName
    }
    if (detail?.graph) applyServerGraph(detail.graph)
    rememberSaved()
    message.success('草稿已保存')
    return true
  } catch (error: any) {
    loadError.value = error?.message || '草稿保存失败'
    message.error(error?.message || '草稿保存失败')
    return false
  } finally {
    saving.value = false
  }
}

function confirmPublish() {
  if (!requireGraph() || publishing.value) return
  const invalidTransfer = validateTransferTargets()
  if (invalidTransfer) {
    message.warning(invalidTransfer)
    return
  }
  dialog.warning({
    title: '发布当前话术',
    content: '发布会生成新的不可变版本，并将它标记为当前生效版本。已有版本快照不会被覆盖；已绑定旧版本的机器人和已冻结版本的任务不会自动切换。',
    positiveText: '发布',
    negativeText: '取消',
    onPositiveClick: async () => { await publishCurrent() },
  })
}

async function publishCurrent() {
  const invalidTransfer = validateTransferTargets()
  if (invalidTransfer) {
    message.warning(invalidTransfer)
    return
  }
  publishing.value = true
  try {
    const result = await publishRobotFlow(flowId, flowName.value.trim(), graph.value as FlowGraphDocument)
    flow.value = result.flow
    if (graph.value) graph.value.version = result.version.versionNo
    rememberSaved()
    message.success(`已发布 ${result.version.versionNo}`)
    if (showVersions.value) await loadVersions()
  } catch (error: any) {
    message.error(error?.message || '发布失败')
  } finally {
    publishing.value = false
  }
}

function stopPreviewPolling() {
  if (previewTimer) {
    clearInterval(previewTimer)
    previewTimer = null
  }
}

function startPreviewPolling() {
  stopPreviewPolling()
  if (!previewCallId.value || !previewActive.value) return
  previewTimer = setInterval(() => { void refreshPreviewStatus() }, 2500)
  void refreshPreviewStatus()
}

async function refreshPreviewStatus() {
  if (!previewCallId.value || previewPolling.value) return
  previewPolling.value = true
  try {
    const status = await getRobotFlowPhonePreview(flowId, previewCallId.value)
    previewState.value = status.state || previewState.value
    previewHangupCause.value = status.hangupCause || ''
    previewCleanupWarning.value = status.cleanupWarning || ''
    previewError.value = ''
    if (status.cleanupWarning) message.warning(status.cleanupWarning)
    if (previewTerminal.value) stopPreviewPolling()
  } catch (error: any) {
    stopPreviewPolling()
    previewError.value = error?.message || '呼叫状态读取失败，可手动刷新重试'
  } finally {
    previewPolling.value = false
  }
}

async function startPhoneCall() {
  if (!requireGraph() || previewStarting.value || previewActive.value) return
  const invalidTransfer = validateTransferTargets()
  if (invalidTransfer) {
    previewError.value = invalidTransfer
    message.warning(invalidTransfer)
    return
  }
  if (!previewForm.callee.trim()) {
    message.warning(previewForm.endpointType === 'extension' ? '请输入软电话分机号' : '请输入被叫号码')
    return
  }
  if (previewForm.endpointType === 'gateway' && !previewForm.gateway.trim()) {
    message.warning('请输入 FreeSWITCH SIP 中继 gateway 名称')
    return
  }

  stopPreviewPolling()
  previewStarting.value = true
  previewCallId.value = ''
  previewFlowId.value = ''
  previewState.value = 'init'
  previewHangupCause.value = ''
  previewCleanupWarning.value = ''
  previewError.value = ''
  try {
    const session = await startRobotFlowPhonePreview(flowId, {
      graph: graph.value as FlowGraphDocument,
      endpointType: previewForm.endpointType,
      callee: previewForm.callee.trim(),
      caller: previewForm.caller.trim() || undefined,
      gateway: previewForm.endpointType === 'gateway' ? previewForm.gateway.trim() : undefined,
      timeoutSec: 30,
    })
    previewCallId.value = session.callId
    previewFlowId.value = session.previewFlowId
    previewState.value = session.state || 'dialing'
    message.success('预览呼叫请求已提交，等待 FreeSWITCH 处理')
    if (previewTerminal.value) {
      void refreshPreviewStatus()
    } else {
      startPreviewPolling()
    }
  } catch (error: any) {
    previewState.value = 'failed'
    previewError.value = error?.message || '发起预览呼叫失败'
  } finally {
    previewStarting.value = false
  }
}

async function hangupPreviewCall() {
  if (!previewCallId.value || previewHangingUp.value) return
  previewHangingUp.value = true
  previewError.value = ''
  try {
    const result = await hangupRobotFlowPhonePreview(flowId, previewCallId.value)
    previewState.value = result.state || 'closed'
    previewCleanupWarning.value = result.cleanupWarning || ''
    if (result.cleanupWarning) message.warning(result.cleanupWarning)
    stopPreviewPolling()
    message.success(result.cleanupWarning
      ? '挂断请求已发送，临时预览图将等待自动过期'
      : '挂断请求已发送，临时预览图已释放')
  } catch (error: any) {
    previewError.value = error?.message || '挂断失败'
  } finally {
    previewHangingUp.value = false
  }
}

interface QueueHandoffSelection {
  tenantId: number
  queueId: number
  skillGroupId: number
}

function parseQueueHandoffTarget(raw?: string | null): QueueHandoffSelection | null {
  const match = (raw || '').trim().match(queueHandoffPattern)
  if (!match) return null
  return {
    tenantId: Number(match[1]),
    queueId: Number(match[2]),
    skillGroupId: Number(match[3]),
  }
}

function formatQueueHandoffTarget(selection: QueueHandoffSelection): string {
  return `${handoffPrefix}t${selection.tenantId}_q${selection.queueId}_s${selection.skillGroupId}`
}

function parseQueueSkillIds(raw?: string): number[] {
  if (!raw) return []
  try {
    const parsed = JSON.parse(raw)
    if (Array.isArray(parsed)) {
      return Array.from(new Set(parsed
        .map((item) => typeof item === 'object' && item !== null ? Number(item.skill_id ?? item.id) : Number(item))
        .filter((id) => Number.isFinite(id) && id > 0)))
    }
  } catch {
    // 兼容历史逗号分隔配置。
  }
  return Array.from(new Set(raw.split(/[^0-9]+/).map(Number).filter((id) => Number.isFinite(id) && id > 0)))
}

async function loadTransferOptions() {
  transferOptionsLoading.value = true
  transferOptionsError.value = ''
  try {
    const [queueValue, skillValue]: any[] = await Promise.all([getQueueAll(), getSkillGroupAll()])
    queues.value = Array.isArray(queueValue) ? queueValue : (queueValue?.list || [])
    skillGroups.value = Array.isArray(skillValue) ? skillValue : (skillValue?.list || [])
    await ensureSelectedQueueSkills()
  } catch {
    transferOptionsError.value = '人工队列或技能组列表读取失败；请刷新页面后重试。'
  } finally {
    transferOptionsLoading.value = false
  }
}

async function loadQueueSkills(queueId: number): Promise<number[]> {
  const queue = queues.value.find((item) => item.id === queueId)
  if (!queue) return []
  const configured = parseQueueSkillIds(queue.skill_ids)
  if (configured.length) {
    queueSkillIdsCache.value = { ...queueSkillIdsCache.value, [queueId]: configured }
    return configured
  }
  if (queueSkillIdsCache.value[queueId]) return queueSkillIdsCache.value[queueId]

  queueSkillsLoading.value = true
  try {
    const result = await getQueueAgents(queueId)
    const skillIds = parseQueueSkillIds(result?.skill_ids)
    queueSkillIdsCache.value = { ...queueSkillIdsCache.value, [queueId]: skillIds }
    return skillIds
  } catch {
    return []
  } finally {
    queueSkillsLoading.value = false
  }
}

async function ensureSelectedQueueSkills() {
  const selection = queueHandoffSelection.value
  if (!selection?.queueId) return
  const queue = queues.value.find((item) => item.id === selection.queueId)
  if (!queue || parseQueueSkillIds(queue.skill_ids).length || queueSkillIdsCache.value[queue.id]) return
  const skillIds = await loadQueueSkills(queue.id)
  const current = queueHandoffSelection.value
  if (
    skillIds.length === 1
    && selectedNode.value
    && current?.queueId === queue.id
    && current.skillGroupId === 0
  ) {
    updateTransferSkill(skillIds[0])
  }
}

function updateTransferQueue(queueId: number | null) {
  if (!selectedNode.value) return
  if (!queueId) {
    selectedNode.value.transferTarget = ''
    return
  }
  const current = queueHandoffSelection.value
  const queue = queues.value.find((item) => item.id === queueId) || null
  const skillIds = queueSkillIdsCache.value[queueId] || parseQueueSkillIds(queue?.skill_ids)
  const skillGroupId = skillIds.length === 1 ? skillIds[0] : 0
  selectedNode.value.transferTarget = formatQueueHandoffTarget({
    tenantId: queue?.tenant_id || current?.tenantId || 1,
    queueId,
    skillGroupId,
  })
  if (!skillIds.length) void ensureSelectedQueueSkills()
}

function updateTransferSkill(skillGroupId: number | null) {
  if (!selectedNode.value) return
  const current = queueHandoffSelection.value
  if (!current?.queueId) return
  selectedNode.value.transferTarget = formatQueueHandoffTarget({
    tenantId: current.tenantId,
    queueId: current.queueId,
    skillGroupId: skillGroupId || 0,
  })
}

function validateTransferTargets(): string | null {
  const globalHandoffConfig = graph.value?.globalHandoff
  if (globalHandoffConfig?.enabled) {
    if (!(globalHandoffConfig.keywords || []).some((item) => item.trim())) {
      return '全局转人工至少需要一个关键词。'
    }
    const targetSubAgent = graph.value?.subAgents.find((item) => (
      item.id === globalHandoffConfig.targetSubAgentId
    ))
    const targetNode = targetSubAgent?.nodes.find((item) => (
      item.id === globalHandoffConfig.targetNodeId
    ))
    if (!targetSubAgent || !targetNode) {
      return '全局转人工选择的转接节点不存在，请重新选择。'
    }
    if (targetNode.kind !== 'transfer') {
      return '全局转人工目标必须是转人工节点，请重新选择。'
    }
  }
  for (const subAgent of graph.value?.subAgents || []) {
    for (const node of subAgent.nodes || []) {
      if (node.kind !== 'transfer') continue
      const target = (node.transferTarget || '').trim()
      const nodeLabel = `${subAgent.name || subAgent.id} / ${node.name || node.id}`
      if (!target) {
        return `转人工节点“${nodeLabel}”尚未选择人工队列。`
      }
      const handoff = parseQueueHandoffTarget(target)
      if (!handoff) {
        return `转人工节点“${nodeLabel}”使用了旧接入号或直接拨号配置，请重新选择人工队列。`
      }
      if (handoff.tenantId <= 0 || handoff.queueId <= 0) {
        return `转人工节点“${nodeLabel}”尚未选择完整的人工队列。`
      }
      if (handoff.skillGroupId <= 0) {
        return `转人工节点“${nodeLabel}”尚未选择技能组；队列关联多个技能组时必须明确选择。`
      }
      if (transferOptionsError.value) {
        return '人工队列或技能组列表读取失败，请刷新页面后再保存或发起预览。'
      }
      const queue = queues.value.find((item) => item.id === handoff.queueId)
      if (!queue) {
        return `转人工节点“${nodeLabel}”选择的人工队列不存在，请重新选择。`
      }
      if (queue.status !== 1) {
        return `转人工节点“${nodeLabel}”选择的人工队列已停用，请重新选择。`
      }
      const allowedSkillIds = queueSkillIdsCache.value[queue.id] || parseQueueSkillIds(queue.skill_ids)
      if (allowedSkillIds.length && !allowedSkillIds.includes(handoff.skillGroupId)) {
        return `转人工节点“${nodeLabel}”选择的技能组不属于该队列，请重新选择。`
      }
      const skill = skillGroups.value.find((item) => item.id === handoff.skillGroupId)
      if (!skill) {
        return `转人工节点“${nodeLabel}”选择的技能组不存在，请重新选择。`
      }
      if (skill.status !== 1) {
        return `转人工节点“${nodeLabel}”选择的技能组已停用，请重新选择。`
      }
    }
  }
  return null
}

function openPhonePreview() {
  if (!requireGraph()) return
  previewError.value = ''
  showPreview.value = true
  if (previewCallId.value && previewActive.value) startPreviewPolling()
}

function nodeName(nodeId: string): string {
  const node = currentSubAgent.value?.nodes.find((item) => item.id === nodeId)
  return node?.name || nodeId || '未选择'
}

function moveSelectedEdge(offset: number) {
  const sub = currentSubAgent.value
  const edge = selectedEdge.value
  const index = selectedEdgeIndex.value
  const siblings = selectedEdgeSiblings.value
  const target = siblings[index + offset]
  if (!sub || !edge || index < 0 || !target) return
  const currentIndex = sub.edges.findIndex((item) => item.id === edge.id)
  const targetIndex = sub.edges.findIndex((item) => item.id === target.id)
  if (currentIndex < 0 || targetIndex < 0) return
  const currentEdge = sub.edges[currentIndex]
  sub.edges[currentIndex] = sub.edges[targetIndex]
  sub.edges[targetIndex] = currentEdge
  message.info('同一来源节点的分支顺序已调整，保存草稿后生效')
}

function uniqueNodeId(): string {
  const nodes = currentSubAgent.value?.nodes || []
  let index = 1
  let id = `node-${Date.now().toString(36)}`
  while (nodes.some((node) => node.id === id)) {
    index += 1
    id = `node-${Date.now().toString(36)}-${index}`
  }
  return id
}

function uniqueEdgeId(sub: FlowSubAgent): string {
  const suffix = Date.now().toString(36)
  let id = `edge-${suffix}`
  let index = 1
  while (sub.edges.some((edge) => edge.id === id)) {
    index += 1
    id = `edge-${suffix}-${index}`
  }
  return id
}

function confirmRemoveNode(node: FlowNode) {
  const sub = currentSubAgent.value
  if (!sub) return
  dialog.warning({
    title: '删除节点',
    content: `确定删除“${node.name || node.id}”吗？与它直接相连的条件分支会一并删除，后续节点会保留并显示在未接入区域。`,
    positiveText: '删除',
    negativeText: '取消',
    onPositiveClick: () => removeNode(sub, node.id),
  })
}

function confirmRemoveNodeById(nodeId: string) {
  const node = currentSubAgent.value?.nodes.find((item) => item.id === nodeId)
  if (node) confirmRemoveNode(node)
}

function removeNode(sub: FlowSubAgent, nodeId: string) {
  let globalTargetRemoved = false
  const globalHandoffConfig = graph.value?.globalHandoff
  if (globalHandoffConfig?.targetSubAgentId === sub.id && globalHandoffConfig.targetNodeId === nodeId) {
    globalHandoffConfig.enabled = false
    globalHandoffConfig.targetNodeId = ''
    globalTargetRemoved = true
  }
  sub.nodes = sub.nodes.filter((node) => node.id !== nodeId)
  sub.edges = sub.edges.filter((edge) => edge.from !== nodeId && edge.to !== nodeId)
  if (sub.globalEdges) {
    sub.globalEdges = sub.globalEdges.filter((edge) => edge.from !== nodeId && edge.to !== nodeId)
  }
  for (const node of sub.nodes) {
    if (node.targetNodeId === nodeId) node.targetNodeId = ''
  }
  if (sub.entryNodeId === nodeId) sub.entryNodeId = sub.nodes[0]?.id || ''
  if (selectedNodeId.value === nodeId) selectedNodeId.value = sub.entryNodeId || sub.nodes[0]?.id || ''
  if (selectedEdgeId.value && !sub.edges.some((edge) => edge.id === selectedEdgeId.value)) {
    selectedEdgeId.value = ''
  }
  if (globalTargetRemoved) {
    message.warning('该节点是全局转人工目标，规则已停用；请重新选择转接节点')
  }
  void nextTick(() => canvasRef.value?.fitView())
}

function setEntryNode(node: FlowNode) {
  if (!currentSubAgent.value) return
  currentSubAgent.value.entryNodeId = node.id
  message.success(`已将“${node.name || node.id}”设为当前分区入口`)
}

function setEntryNodeById(nodeId: string) {
  const node = currentSubAgent.value?.nodes.find((item) => item.id === nodeId)
  if (node) setEntryNode(node)
}

function setEntrySubAgent() {
  if (!graph.value || !currentSubAgent.value) return
  graph.value.entrySubAgentId = currentSubAgent.value.id
  message.success('已设为流程入口分区')
}

function addSentence() {
  if (!selectedNode.value) return
  if (!Array.isArray(selectedNode.value.sentences)) selectedNode.value.sentences = []
  selectedNode.value.sentences.push({ type: 0, text: '' })
}

function removeSentence(index: number) {
  selectedNode.value?.sentences?.splice(index, 1)
}

function parseKeywords(text: string): string[] {
  return Array.from(new Set(text.split(/[\n,，;；]/).map((item) => item.trim()).filter(Boolean)))
}

function openCreateEdge(fromNodeId?: string) {
  if (!currentSubAgent.value?.nodes.length) {
    message.warning('请先添加节点')
    return
  }
  const from = fromNodeId || selectedNodeId.value || currentSubAgent.value.nodes[0].id
  Object.assign(edgeForm, {
    from,
    to: currentSubAgent.value.nodes.find((node) => node.id !== from)?.id || '',
    kind: 'match',
    name: '',
    intentsText: '',
    contains: true,
    threshold: 0,
  })
  showEdgeEditor.value = true
}

function addExistingBranch(fromNodeId: string) {
  openCreateEdge(fromNodeId)
}

function submitEdge() {
  const sub = currentSubAgent.value
  if (!sub) return
  if (!edgeForm.from || !edgeForm.to) {
    message.warning('请选择起点和终点节点')
    return
  }
  const intents = parseKeywords(edgeForm.intentsText)
  if (edgeForm.kind === 'match' && !intents.length) {
    message.warning('关键词分支至少填写一个关键词')
    return
  }
  const edge: FlowEdge = {
    id: uniqueEdgeId(sub),
    name: edgeForm.name.trim() || intents[0] || edgeKindLabels[edgeForm.kind],
    kind: edgeForm.kind,
    from: edgeForm.from,
    to: edgeForm.to,
  }
  if (edgeForm.kind === 'match') {
    edge.intents = intents
    edge.contains = edgeForm.contains
  }
  if (edgeForm.kind === 'rejected') edge.threshold = edgeForm.threshold || undefined
  sub.edges.push(edge)
  showEdgeEditor.value = false
  selectEdge(edge.id)
  message.success('分支已添加，保存草稿后生效')
}

function confirmRemoveEdge(edge: FlowEdge) {
  dialog.warning({
    title: '删除分支',
    content: `确定删除从 ${nodeName(edge.from)} 到 ${nodeName(edge.to)} 的“${edgeKindLabels[edge.kind] || edge.kind}”分支吗？下游节点会保留。`,
    positiveText: '删除',
    negativeText: '取消',
    onPositiveClick: () => {
      if (!currentSubAgent.value) return
      currentSubAgent.value.edges = currentSubAgent.value.edges.filter((item) => item.id !== edge.id)
      if (selectedEdgeId.value === edge.id) selectedEdgeId.value = ''
    },
  })
}

function confirmRemoveEdgeById(edgeId: string) {
  const edge = currentSubAgent.value?.edges.find((item) => item.id === edgeId)
  if (edge) confirmRemoveEdge(edge)
}

function addNextNode(fromNodeId: string) {
  const sub = currentSubAgent.value
  const source = sub?.nodes.find((node) => node.id === fromNodeId)
  if (!sub || !source) return
  if (source.kind === 'launch' && source.targetNodeId) {
    selectNode(source.id)
    message.info('该旧版入口跳转已有目标，可在右侧修改目标后再添加节点')
    return
  }
  const node: FlowNode = {
    id: uniqueNodeId(),
    name: `下一节点 ${sub.nodes.length + 1}`,
    kind: 'normal',
    sentences: [{ type: 0, text: '请在这里填写下一节点的播报内容。' }],
  }
  sub.nodes.push(node)

  if (source.kind === 'launch') {
    source.targetNodeId = node.id
  } else {
    const edge: FlowEdge = {
      id: uniqueEdgeId(sub),
      name: '用户说话后进入下一节点',
      kind: 'non_silence',
      from: source.id,
      to: node.id,
    }
    sub.edges.push(edge)
  }
  selectNode(node.id)
  message.success('已添加下一节点；可填写播报内容，再点击中间条件卡设置命中方式')
}

function addTargetForEdge(edgeId: string) {
  const sub = currentSubAgent.value
  const edge = sub?.edges.find((item) => item.id === edgeId)
  if (!sub || !edge) return
  const createTarget = () => {
    const previousTarget = edge.to
    const node: FlowNode = {
      id: uniqueNodeId(),
      name: `下一节点 ${sub.nodes.length + 1}`,
      kind: 'normal',
      sentences: [{ type: 0, text: '请在这里填写下一节点的播报内容。' }],
    }
    sub.nodes.push(node)
    edge.to = node.id
    selectNode(node.id)
    message.success(previousTarget ? '已为条件替换新的下一节点；原节点仍保留在画布中' : '已创建并连接下一节点')
  }
  if (edge.to && sub.nodes.some((node) => node.id === edge.to)) {
    dialog.warning({
      title: '替换条件的下一节点',
      content: '将新建一段话术并替换此条件当前的目标。原目标及其下游不会被删除，只会与当前条件断开；也可以在右侧“终点节点”中直接改选已有节点。',
      positiveText: '新建并替换',
      negativeText: '取消',
      onPositiveClick: createTarget,
    })
    return
  }
  createTarget()
}

function changeNodeKind(nodeId: string, kind: string) {
  const node = currentSubAgent.value?.nodes.find((item) => item.id === nodeId)
  if (!node) return
  node.kind = kind
  if (['normal', 'transfer', 'end'].includes(kind) && !node.sentences?.length) {
    node.sentences = [{ type: 0, text: kind === 'end' ? '感谢接听，再见。' : '请在这里填写播报内容。' }]
  }
  if (kind === 'llm' && node.promptTemplate === undefined) node.promptTemplate = ''
  if (kind === 'expert_agent' && node.targetSubAgentId === undefined) node.targetSubAgentId = ''
  if (kind === 'transfer' && node.transferTarget === undefined) node.transferTarget = ''
  selectNode(nodeId)
}

function changeEdgeKind(edgeId: string, kind: string) {
  const edge = currentSubAgent.value?.edges.find((item) => item.id === edgeId)
  if (!edge) return
  selectEdge(edgeId)
  edge.kind = kind
  if (kind === 'match') {
    if (!edge.intents) edge.intents = []
    if (edge.contains === undefined) edge.contains = true
  } else {
    delete edge.intents
    delete edge.contains
    delete edge.threshold
  }
}

function updateSelectedEdgeKind(kind: string) {
  if (!selectedEdge.value) return
  selectedEdge.value.kind = kind
  if (kind === 'match') {
    if (!selectedEdge.value.intents) selectedEdge.value.intents = []
    if (selectedEdge.value.contains === undefined) selectedEdge.value.contains = true
  } else {
    delete selectedEdge.value.intents
    delete selectedEdge.value.contains
    delete selectedEdge.value.threshold
  }
}

async function loadVersions() {
  versionsLoading.value = true
  try {
    versions.value = await getRobotFlowVersions(flowId)
    if (versions.value.length && !versions.value.some((item) => item.id === selectedVersionId.value)) {
      await viewVersion(versions.value[0])
    }
  } catch (error: any) {
    message.error(error?.message || '版本记录读取失败')
  } finally {
    versionsLoading.value = false
  }
}

async function openVersions() {
  showVersions.value = true
  await loadVersions()
}

async function viewVersion(version: FlowVersion) {
  selectedVersionId.value = version.id
  versionLoading.value = true
  try {
    const detail = await getRobotFlowVersionDetail(version.id)
    versionGraph.value = detail.graph
  } catch (error: any) {
    versionGraph.value = null
    message.error(error?.message || '版本快照读取失败')
  } finally {
    versionLoading.value = false
  }
}

function confirmLoadVersion() {
  if (!versionGraph.value || !selectedVersion.value) return
  dialog.warning({
    title: '载入版本到草稿',
    content: `将 ${selectedVersion.value.versionNo} 的图内容载入当前编辑器。此操作不会立即覆盖草稿或发布版本，检查后需手动保存。`,
    positiveText: '载入草稿',
    negativeText: '取消',
    onPositiveClick: () => {
      if (!versionGraph.value) return
      const copy = JSON.parse(JSON.stringify(versionGraph.value)) as FlowGraphDocument
      copy.flowId = flowId
      copy.version = 'draft'
      graph.value = normalizeGraph(copy, flowId)
      ensureSelection()
      showVersions.value = false
      message.success('已载入版本快照，保存草稿后生效')
      void nextTick(() => canvasRef.value?.fitView())
    },
  })
}

function backToList() {
  void router.push('/robot/flows')
}

onBeforeRouteLeave(() => {
  if (!dirty.value) return true
  return window.confirm('当前话术有未保存的修改，确定离开吗？')
})

onMounted(() => {
  void loadFlow()
  void loadTransferOptions()
})
onUnmounted(stopPreviewPolling)
</script>

<style scoped>
.flow-editor-page {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.loading-card {
  padding: 28px;
  color: #6b7280;
  text-align: center;
}
.command-card {
  flex-shrink: 0;
}
.editor-commandbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 18px;
}
.editor-title-block {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 12px;
  min-width: 0;
}
.title-divider {
  width: 1px;
  height: 24px;
  background: #e2e8e4;
  flex: 0 0 auto;
}
.flow-name-text {
  max-width: 360px;
  overflow: hidden;
  color: #1f2d25;
  font-size: 15px;
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.title-meta {
  display: flex;
  align-items: center;
  gap: 9px;
  font-size: 11px;
}
.meta-text {
  color: #738078;
  white-space: nowrap;
}
.dirty-mark {
  color: #f0a020;
}
.toolbar-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  justify-content: flex-end;
}
.flow-workspace {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 440px;
  gap: 12px;
  align-items: start;
}
.canvas-column {
  display: flex;
  flex-direction: column;
  gap: 9px;
  min-width: 0;
}
.canvas-section-controls {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
  min-width: 0;
}
.toolbar-caption {
  color: #6b7280;
  font-size: 12px;
  white-space: nowrap;
}
.subagent-select {
  width: 150px;
}
.entry-section-mark {
  color: #18a058;
  font-size: 11px;
  white-space: nowrap;
}
.canvas-frame {
  position: relative;
  height: calc(100vh - 250px);
  min-height: 540px;
  overflow: hidden;
  border: 1px solid #dfe8e1;
  border-radius: 10px;
  background: #cfe2d5;
}
.canvas-statusbar {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 4px 14px;
  min-height: 24px;
  padding: 3px 4px 0;
  color: #8a9690;
  font-size: 11px;
}
.canvas-statusbar > span:nth-child(2) {
  margin-right: auto;
}
.flow-inspector {
  position: sticky;
  top: 12px;
  max-height: calc(100vh - 190px);
  overflow-y: auto;
  scrollbar-gutter: stable;
}
.inspector-heading {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  padding: 16px 18px;
  border-bottom: 1px solid #e7ede9;
  background: #f7faf8;
}
.inspector-title-copy {
  min-width: 0;
}
.inspector-kicker {
  display: block;
  margin-bottom: 5px;
  color: #18a058;
  font-size: 10px;
  font-weight: 600;
  letter-spacing: 0.06em;
}
.inspector-heading h2 {
  margin: 0;
  overflow: hidden;
  font-size: 14px;
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.inspector-heading p {
  margin: 5px 0 0;
  overflow: hidden;
  color: #9aa79f;
  font-family: ui-monospace, SFMono-Regular, Consolas, monospace;
  font-size: 10px;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.inspector-body {
  display: flex;
  flex-direction: column;
  gap: 18px;
  padding: 18px;
}
.form-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
}
.form-grid .full {
  grid-column: 1 / -1;
}
.field-tip {
  margin-top: -4px;
  color: #718078;
  font-size: 11px;
  line-height: 1.6;
}
.field-tip-error {
  color: #c0392b;
}
.inspector-body :deep(.n-form-item) {
  margin-bottom: 0;
}
.subsection-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 14px;
  margin-bottom: 10px;
}
.subsection-head strong {
  display: block;
  font-size: 12px;
  font-weight: 600;
}
.subsection-head small {
  display: block;
  margin-top: 4px;
  color: #8a9690;
  font-size: 10px;
  line-height: 1.5;
}
.sentence-editor,
.outgoing-editor {
  padding-top: 15px;
  border-top: 1px solid #edf1ee;
}
.sentence-row {
  display: grid;
  grid-template-columns: 22px minmax(0, 1fr) auto;
  align-items: start;
  gap: 9px;
  margin-bottom: 10px;
}
.sentence-index {
  display: grid;
  place-items: center;
  width: 21px;
  height: 21px;
  margin-top: 5px;
  color: #738178;
  background: #f1f5f2;
  border-radius: 50%;
  font-size: 10px;
}
.sentence-row :deep(.n-button) {
  margin-top: 4px;
}
.empty-box {
  padding: 12px;
  color: #8a9690;
  background: #f7faf8;
  border-radius: 6px;
  font-size: 11px;
  line-height: 1.7;
}
.outgoing-edge-item {
  display: flex;
  align-items: center;
  gap: 9px;
  width: 100%;
  margin-top: 7px;
  padding: 9px 10px;
  text-align: left;
  background: #f8faf9;
  border: 1px solid #e5ebe7;
  border-radius: 7px;
}
.outgoing-edge-item:hover {
  background: #eef7f2;
  border-color: #c8dfd2;
}
.edge-type-dot {
  width: 7px;
  height: 7px;
  flex: 0 0 7px;
  border-radius: 50%;
  background: #7b9c8b;
}
.edge-type-dot[data-kind="match"] {
  background: #2080f0;
}
.edge-type-dot[data-kind="fallback"] {
  background: #f0a020;
}
.edge-type-dot[data-kind="rejected"] {
  background: #d03050;
}
.outgoing-edge-copy {
  display: flex;
  flex-direction: column;
  gap: 3px;
  min-width: 0;
  flex: 1;
}
.outgoing-edge-copy strong {
  overflow: hidden;
  font-size: 11px;
  font-weight: 500;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.outgoing-edge-copy small {
  overflow: hidden;
  color: #8a9690;
  font-size: 10px;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.edge-order {
  color: #9aa79f;
  font-size: 10px;
  white-space: nowrap;
}
.danger-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding-top: 14px;
  border-top: 1px solid #edf1ee;
  color: #9aa79f;
  font-size: 10px;
}
.switch-field {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  margin-top: 12px;
  color: #4b5b51;
  font-size: 12px;
  line-height: 1.6;
}
.threshold-field {
  margin-top: 14px;
}
.edge-order-editor {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 12px;
  background: #f7faf8;
  border: 1px solid #e8ede9;
  border-radius: 7px;
}
.edge-order-editor strong {
  display: block;
  font-size: 11px;
  font-weight: 600;
}
.edge-order-editor small {
  display: block;
  max-width: 230px;
  margin-top: 4px;
  color: #8a9690;
  font-size: 10px;
  line-height: 1.5;
}
.order-buttons {
  display: flex;
  gap: 5px;
  flex: 0 0 auto;
}
.flow-overview {
  gap: 18px;
}
.overview-entry {
  display: flex;
  flex-direction: column;
  gap: 5px;
  padding: 12px 13px;
  background: #eef7f2;
  border-radius: 8px;
}
.overview-entry span {
  color: #527062;
  font-size: 10px;
}
.overview-entry strong {
  font-size: 13px;
  font-weight: 600;
}
.overview-entry small {
  color: #648073;
  font-size: 10px;
}
.global-handoff-panel {
  padding: 13px;
  background: #f8faf9;
  border: 1px solid #e2eae5;
  border-radius: 8px;
}
.global-handoff-panel.enabled {
  background: #f1f8f4;
  border-color: #a9ceb7;
}
.global-handoff-panel .subsection-head {
  margin-bottom: 10px;
}
.global-handoff-panel :deep(.n-form-item) {
  margin-bottom: 10px;
}
.global-handoff-panel :deep(.n-form-item:last-child) {
  margin-bottom: 0;
}
.global-handoff-off {
  color: #738178;
  font-size: 11px;
  line-height: 1.7;
}
.canvas-guide {
  padding-bottom: 15px;
  border-bottom: 1px solid #edf1ee;
}
.canvas-guide strong,
.overview-branches strong {
  font-size: 12px;
  font-weight: 600;
}
.canvas-guide p {
  margin: 8px 0 0;
  color: #738178;
  font-size: 11px;
  line-height: 1.75;
}
.overview-edge-item {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  padding: 9px 5px;
  text-align: left;
  background: transparent;
  border: 0;
  border-bottom: 1px solid #eff3f0;
}
.overview-edge-item:hover {
  background: #f7faf8;
}
.overview-index {
  display: grid;
  place-items: center;
  width: 20px;
  height: 20px;
  flex: 0 0 20px;
  color: #738178;
  background: #eef3ef;
  border-radius: 50%;
  font-size: 10px;
}
.overview-edge-copy {
  display: flex;
  flex-direction: column;
  gap: 3px;
  min-width: 0;
}
.overview-edge-copy strong {
  overflow: hidden;
  font-size: 11px;
  font-weight: 500;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.overview-edge-copy small {
  overflow: hidden;
  color: #9aa79f;
  font-size: 10px;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.preview-notice {
  margin-bottom: 14px;
  padding: 10px 12px;
  color: #526b5e;
  background: #f1f8f4;
  border-left: 3px solid #36ad7a;
  border-radius: 6px;
  font-size: 12px;
  line-height: 1.7;
}
.preview-call-state {
  margin-top: 4px;
  padding: 12px 13px;
  background: #f7f9f8;
  border: 1px solid #e4eae6;
  border-radius: 8px;
}
.preview-call-state.answered {
  background: #f0f9f4;
  border-color: #bfe5d1;
}
.preview-call-state.failed {
  background: #fff5f6;
  border-color: #f3c6cf;
}
.preview-call-state.closed {
  background: #f7f8fa;
}
.preview-state-head {
  display: flex;
  align-items: center;
  gap: 8px;
}
.preview-state-head strong {
  flex: 1;
  font-size: 13px;
  font-weight: 600;
}
.preview-state-dot {
  width: 8px;
  height: 8px;
  background: #9aa69f;
  border-radius: 50%;
}
.preview-call-state.dialing .preview-state-dot,
.preview-call-state.init .preview-state-dot {
  background: #f0a020;
}
.preview-call-state.answered .preview-state-dot {
  background: #18a058;
}
.preview-call-state.failed .preview-state-dot {
  background: #d03050;
}
.preview-call-state p {
  margin: 8px 0 0;
  color: #66776e;
  font-size: 12px;
  line-height: 1.65;
}
.preview-call-id {
  display: block;
  margin-top: 8px;
  color: #87948c;
  font-size: 10px;
  word-break: break-all;
}
.preview-error,
.preview-warning {
  margin-top: 10px;
  padding: 9px 11px;
  border-radius: 6px;
  font-size: 12px;
  line-height: 1.6;
  word-break: break-word;
}
.preview-error {
  color: #b42342;
  background: #fff1f3;
}
.preview-warning {
  color: #8a5a00;
  background: #fff8e8;
}
.preview-footer {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}
.version-layout {
  display: grid;
  grid-template-columns: 245px minmax(0, 1fr);
  gap: 14px;
  min-height: 480px;
}
.version-list {
  max-height: 62vh;
  overflow-y: auto;
  border: 1px solid #e2e8e4;
  border-radius: 8px;
}
.version-item {
  display: grid;
  grid-template-columns: 1fr auto;
  gap: 5px 10px;
  width: 100%;
  padding: 12px 13px;
  text-align: left;
  background: #fff;
  border: 0;
  border-bottom: 1px solid #edf1ee;
}
.version-item:last-child {
  border-bottom: 0;
}
.version-item:hover {
  background: #f7faf8;
}
.version-item.active {
  background: #eef7f2;
}
.version-item strong {
  color: #1c6b48;
  font-size: 12px;
}
.version-item span {
  color: #8a9690;
  font-size: 10px;
}
.version-item code {
  grid-column: 1 / -1;
  color: #9aa79f;
  font-size: 9px;
}
.version-detail {
  min-width: 0;
  border: 1px solid #e2e8e4;
  border-radius: 8px;
  overflow: hidden;
}
.version-detail-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 11px 14px;
  border-bottom: 1px solid #e2e8e4;
  background: #f7faf8;
}
.version-detail-head > div {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}
.version-detail-head strong {
  font-size: 12px;
}
.version-detail-head small {
  overflow: hidden;
  color: #8a9690;
  font-family: ui-monospace, SFMono-Regular, Consolas, monospace;
  font-size: 10px;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.version-json {
  max-height: calc(62vh - 58px);
  margin: 0;
  padding: 15px;
  overflow: auto;
  color: #33473e;
  background: #fbfcfa;
  font: 11px/1.65 ui-monospace, SFMono-Regular, Consolas, monospace;
  white-space: pre;
}
.version-empty {
  margin: 16px;
}
@media (max-width: 1180px) {
  .flow-workspace {
    grid-template-columns: minmax(0, 1fr) 390px;
  }
}
@media (max-width: 1020px) {
  .flow-workspace {
    grid-template-columns: 1fr;
  }
  .canvas-frame {
    height: 620px;
    min-height: 480px;
  }
  .flow-inspector {
    position: static;
    max-height: none;
  }
}
@media (max-width: 720px) {
  .editor-commandbar {
    align-items: flex-start;
    flex-direction: column;
  }
  .toolbar-actions {
    width: 100%;
    justify-content: flex-start;
  }
  .form-grid {
    grid-template-columns: 1fr;
  }
  .form-grid .full {
    grid-column: auto;
  }
  .version-layout {
    grid-template-columns: 1fr;
  }
}
</style>
