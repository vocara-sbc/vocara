<template>
  <div class="robot-page">
    <n-card :bordered="false" class="search-card">
      <n-form :model="queryForm" inline label-placement="left" label-width="70" size="medium">
        <n-form-item label="关键字">
          <n-input
            v-model:value="queryForm.keyword"
            placeholder="机器人名称/编码"
            clearable
            style="width: 220px"
            @keyup.enter="handleSearch"
          />
        </n-form-item>
        <n-form-item label="状态">
          <n-select
            v-model:value="queryForm.status"
            :options="statusOptions"
            placeholder="全部"
            clearable
            style="width: 140px"
          />
        </n-form-item>
        <n-form-item>
          <n-button type="primary" @click="handleSearch">查询</n-button>
          <n-button style="margin-left: 8px" @click="handleReset">重置</n-button>
        </n-form-item>
      </n-form>
    </n-card>

    <n-card :bordered="false" class="table-card">
      <div class="table-header">
        <div class="table-title">话术机器人</div>
        <div class="table-actions">
          <n-button type="primary" size="small" @click="handleAdd">新增机器人</n-button>
        </div>
      </div>

      <n-data-table
        :columns="columns"
        :data="tableData"
        :pagination="pagination"
        :loading="loading"
        :row-key="(row: Robot) => row.id"
        flex-height
        @update:page="handlePageChange"
        @update:page-size="handlePageSizeChange"
      />
    </n-card>

    <n-modal
      v-model:show="showModal"
      preset="card"
      :title="isEdit ? '编辑话术机器人' : '新增话术机器人'"
      style="width: min(780px, calc(100vw - 32px))"
    >
      <n-form
        ref="formRef"
        :model="form"
        :rules="formRules"
        label-placement="top"
        size="small"
      >
        <n-grid :cols="2" :x-gap="18" :y-gap="2">
          <n-gi>
            <n-form-item label="机器人名称" path="robot_name">
              <n-input v-model:value="form.robot_name" maxlength="128" placeholder="例如：售后回访机器人" />
            </n-form-item>
          </n-gi>
          <n-gi>
            <n-form-item label="机器人编码（可选）" path="robot_code">
              <n-input
                v-model:value="form.robot_code"
                maxlength="50"
                placeholder="留空自动生成，例如：ROBOT-SERVICE-01"
                :disabled="isEdit"
              />
            </n-form-item>
          </n-gi>

          <n-gi>
            <n-form-item label="话术流程" path="flow_id">
              <n-select
                v-model:value="form.flow_id"
                :options="flowOptions"
                :loading="flowsLoading"
                placeholder="选择已发布话术"
                filterable
                @update:value="handleFlowChange"
              />
            </n-form-item>
          </n-gi>
          <n-gi>
            <n-form-item label="绑定发布版本" path="flow_version">
              <n-select
                v-model:value="form.flow_version"
                :options="versionOptions"
                :loading="versionsLoading"
                placeholder="选择已发布版本"
                filterable
                @update:value="handleFlowVersionChange"
              />
            </n-form-item>
          </n-gi>
          <n-gi :span="2">
            <div class="flow-binding-tip">
              机器人固定使用此处显式选择的发布版本；流程后续发布新版本不会自动改变现有绑定。
              <template v-if="selectedFlow?.currentVersion">
                当前流程生效版本：{{ selectedFlow.currentVersion }}
              </template>
            </div>
          </n-gi>

          <n-gi>
            <n-form-item label="默认人工队列" path="default_queue_id">
              <n-select
                v-model:value="form.default_queue_id"
                :options="queueOptions"
                placeholder="转人工时使用，可选"
                clearable
                filterable
                @update:value="handleQueueChange"
              />
            </n-form-item>
          </n-gi>
          <n-gi>
            <n-form-item label="默认技能组" path="default_skill_group_id">
              <n-select
                v-model:value="form.default_skill_group_id"
                :options="skillGroupOptions"
                placeholder="可选；队列仅一个技能组时自动填入"
                clearable
                filterable
              />
            </n-form-item>
          </n-gi>

          <n-gi>
            <n-form-item label="转人工等待超时（秒）" path="handoff_timeout_sec">
              <n-input-number v-model:value="form.handoff_timeout_sec" :min="5" :max="600" style="width: 100%" />
            </n-form-item>
          </n-gi>
          <n-gi>
            <n-form-item label="无可用座席时" path="no_agent_action">
              <n-select v-model:value="form.no_agent_action" :options="noAgentActionOptions" />
            </n-form-item>
          </n-gi>
          <n-gi v-if="form.no_agent_action === 'extension'" :span="2">
            <n-form-item label="无座席时转接分机" path="no_agent_target">
              <n-input v-model:value="form.no_agent_target" placeholder="请输入分机号或转接目标" />
            </n-form-item>
          </n-gi>

          <n-gi>
            <n-form-item label="状态" path="status">
              <n-switch v-model:value="statusSwitch" />
              <span class="status-text">{{ statusSwitch ? '启用' : '停用' }}</span>
            </n-form-item>
          </n-gi>
          <n-gi :span="2">
            <n-form-item label="备注" path="remark">
              <n-input v-model:value="form.remark" type="textarea" :rows="2" placeholder="可选" />
            </n-form-item>
          </n-gi>
        </n-grid>
      </n-form>
      <template #footer>
        <n-button @click="showModal = false">取消</n-button>
        <n-button type="primary" :loading="saving" @click="handleSave">保存</n-button>
      </template>
    </n-modal>
  </div>
</template>

<script setup lang="ts">
import { computed, h, onMounted, reactive, ref } from 'vue'
import { NButton, NTag } from 'naive-ui'
import { dialog, message } from '@/utils/naive'
import { formatDateTime } from '@/utils/format'
import {
  createRobot,
  deleteRobot,
  getRobotPage,
  updateRobot,
  type Robot,
} from '@/api/robot'
import {
  getRobotFlowList,
  getRobotFlowVersions,
  type Flow,
  type FlowVersion,
} from '@/api/robotFlow'
import { getQueueAgents, getQueueAll } from '@/api/queue'
import { getSkillGroupAll } from '@/api/agent'
import type { QueueInfo } from '@/types/queue'

const loading = ref(false)
const saving = ref(false)
const flowsLoading = ref(false)
const versionsLoading = ref(false)
const tableData = ref<Robot[]>([])
const flows = ref<Flow[]>([])
const flowVersions = ref<FlowVersion[]>([])
const queues = ref<QueueInfo[]>([])
const queueOptions = ref<Array<{ label: string; value: number }>>([])
const skillGroupOptions = ref<Array<{ label: string; value: number }>>([])

const queryForm = reactive({
  keyword: '',
  status: undefined as number | undefined,
})
const statusOptions = [
  { label: '启用', value: 1 },
  { label: '停用', value: 0 },
]
const noAgentActionOptions = [
  { label: '挂断', value: 'hangup' },
  { label: '进入默认队列', value: 'queue' },
  { label: '转指定分机', value: 'extension' },
]
const noAgentActionLabels: Record<string, string> = {
  hangup: '挂断',
  queue: '进入默认队列',
  extension: '转指定分机',
}

const pagination = reactive({
  page: 1,
  pageSize: 10,
  itemCount: 0,
  showSizePicker: true,
  pageSizes: [10, 20, 50],
})

type RobotForm = {
  id: number
  robot_code: string
  robot_name: string
  flow_id: string
  flow_version: string
  flow_version_id?: number
  default_queue_id?: number
  default_skill_group_id?: number
  handoff_timeout_sec: number
  no_agent_action: string
  no_agent_target: string
  status: number
  remark: string
}

function emptyForm(): RobotForm {
  return {
    id: 0,
    robot_code: '',
    robot_name: '',
    flow_id: '',
    flow_version: '',
    flow_version_id: undefined,
    default_queue_id: undefined,
    default_skill_group_id: undefined,
    handoff_timeout_sec: 30,
    no_agent_action: 'hangup',
    no_agent_target: '',
    status: 1,
    remark: '',
  }
}

const showModal = ref(false)
const isEdit = ref(false)
const formRef = ref()
const form = reactive<RobotForm>(emptyForm())

const statusSwitch = computed({
  get: () => form.status === 1,
  set: (value: boolean) => { form.status = value ? 1 : 0 },
})
const selectedFlow = computed(() => flows.value.find((item) => item.flowId === form.flow_id))
const flowOptions = computed(() => {
  const options = flows.value.map((item) => ({
    label: `${item.flowName}（${item.currentVersion ? `生效 ${item.currentVersion}` : '未发布'}）`,
    value: item.flowId,
    disabled: !item.currentVersion,
  }))
  if (form.flow_id && !flows.value.some((item) => item.flowId === form.flow_id)) {
    options.unshift({ label: `${form.flow_id}（当前绑定流程）`, value: form.flow_id, disabled: false })
  }
  return options
})
const versionOptions = computed(() => {
  const options = flowVersions.value.map((item) => ({
    label: item.versionNo === selectedFlow.value?.currentVersion
      ? `${item.versionNo}（当前生效）`
      : item.versionNo,
    value: item.versionNo,
  }))
  if (form.flow_version && !flowVersions.value.some((item) => item.versionNo === form.flow_version)) {
    options.unshift({ label: `${form.flow_version}（当前绑定）`, value: form.flow_version })
  }
  return options
})

const formRules = {
  robot_name: { required: true, message: '请输入机器人名称', trigger: 'blur' },
  flow_id: { required: true, type: 'string', message: '请选择话术流程', trigger: 'change' },
  flow_version: { required: true, type: 'string', message: '请选择已发布版本', trigger: 'change' },
  handoff_timeout_sec: { required: true, type: 'number', message: '请输入转人工等待超时', trigger: 'change' },
}

const queueNameMap = computed(() => new Map(queueOptions.value.map((item) => [item.value, item.label])))
const skillNameMap = computed(() => new Map(skillGroupOptions.value.map((item) => [item.value, item.label])))
const flowNameMap = computed(() => new Map(flows.value.map((item) => [item.flowId, item.flowName])))

function flowName(row: Robot): string {
  return row.flow_name || flowNameMap.value.get(row.flow_id) || row.flow_id || '-'
}

const columns = [
  {
    title: '机器人',
    key: 'robot_name',
    width: 200,
    render: (row: Robot) => h('div', [
      h('div', { style: 'font-weight:600' }, row.robot_name),
      h('div', { style: 'color:#8a9690;font-size:11px;margin-top:3px' }, row.robot_code),
    ]),
  },
  {
    title: '话术流程',
    key: 'flow_id',
    width: 220,
    render: (row: Robot) => h('div', [
      h('div', flowName(row)),
      h('div', { style: 'color:#8a9690;font-size:11px;margin-top:3px' }, row.flow_id),
    ]),
  },
  {
    title: '绑定版本',
    key: 'flow_version',
    width: 120,
    render: (row: Robot) => row.flow_version || '未绑定',
  },
  {
    title: '默认人工目标',
    key: 'default_queue_id',
    width: 200,
    render: (row: Robot) => {
      if (!row.default_queue_id && !row.default_skill_group_id) return '-'
      const queue = row.default_queue_id
        ? queueNameMap.value.get(row.default_queue_id) || `队列 #${row.default_queue_id}`
        : '未指定队列'
      const skill = row.default_skill_group_id
        ? skillNameMap.value.get(row.default_skill_group_id) || `技能组 #${row.default_skill_group_id}`
        : '由队列解析'
      return `${queue} / ${skill}`
    },
  },
  {
    title: '无座席处理',
    key: 'no_agent_action',
    width: 150,
    render: (row: Robot) => {
      const action = noAgentActionLabels[row.no_agent_action] || row.no_agent_action || '-'
      return row.no_agent_action === 'extension' && row.no_agent_target
        ? `${action}：${row.no_agent_target}`
        : action
    },
  },
  {
    title: '状态',
    key: 'status',
    width: 90,
    render: (row: Robot) => h(
      NTag,
      { size: 'small', type: row.status === 1 ? 'success' : 'default' },
      () => row.status === 1 ? '启用' : '停用'
    ),
  },
  {
    title: '最近更新',
    key: 'updated_at',
    width: 170,
    render: (row: Robot) => formatDateTime(row.updated_at || row.created_at),
  },
  {
    title: '操作',
    key: 'actions',
    width: 150,
    fixed: 'right' as const,
    render: (row: Robot) => [
      h(
        NButton,
        { size: 'small', type: 'primary', quaternary: true, onClick: () => handleEdit(row) },
        () => '编辑'
      ),
      h(
        NButton,
        {
          size: 'small',
          type: 'error',
          quaternary: true,
          loading: saving.value,
          onClick: () => confirmDelete(row),
        },
        () => '删除'
      ),
    ],
  },
]

async function loadData() {
  loading.value = true
  try {
    const res = await getRobotPage({
      page: pagination.page,
      page_size: pagination.pageSize,
      keyword: queryForm.keyword.trim() || undefined,
      status: queryForm.status,
    })
    tableData.value = res?.list || []
    pagination.itemCount = res?.total || 0
  } catch (error: any) {
    message.error(error?.message || '机器人列表加载失败')
  } finally {
    loading.value = false
  }
}

async function loadFlows() {
  flowsLoading.value = true
  try {
    const res: any = await getRobotFlowList()
    flows.value = Array.isArray(res) ? res : (res?.list || [])
  } catch {
    flows.value = []
  } finally {
    flowsLoading.value = false
  }
}

async function loadQueueAndSkills() {
  try {
    const [queueList, skillGroups]: any[] = await Promise.all([getQueueAll(), getSkillGroupAll()])
    queues.value = Array.isArray(queueList) ? queueList : (queueList?.list || [])
    queueOptions.value = queues.value.map((item) => ({
      label: item.queue_name || `#${item.id}`,
      value: item.id,
    }))
    skillGroupOptions.value = (skillGroups || []).map((item: any) => ({
      label: item.skill_name || item.name || `#${item.id}`,
      value: item.id,
    }))
  } catch {
    // 人工目标为可选项；选项加载失败不阻塞机器人列表
  }
}

function parseSkillIds(raw?: string): number[] {
  if (!raw) return []
  try {
    const parsed = JSON.parse(raw)
    if (Array.isArray(parsed)) {
      return parsed
        .map((item) => typeof item === 'object' && item !== null ? Number(item.skill_id ?? item.id) : Number(item))
        .filter((id) => Number.isFinite(id) && id > 0)
    }
  } catch {
    // 兼容逗号分隔的历史配置
  }
  return raw.split(/[^0-9]+/).map(Number).filter((id) => Number.isFinite(id) && id > 0)
}

async function handleQueueChange(queueId?: number) {
  form.default_skill_group_id = undefined
  if (!queueId) return
  const queue = queues.value.find((item) => item.id === queueId)
  let skillIds = parseSkillIds(queue?.skill_ids)
  if (!skillIds.length) {
    try {
      const res = await getQueueAgents(queueId)
      skillIds = parseSkillIds(res?.skill_ids)
    } catch {
      return
    }
  }
  if (skillIds.length === 1) form.default_skill_group_id = skillIds[0]
}

async function loadFlowVersions(flowId: string, preferredVersion?: string) {
  if (!flowId) {
    flowVersions.value = []
    return
  }
  versionsLoading.value = true
  try {
    const res: any = await getRobotFlowVersions(flowId)
    if (form.flow_id !== flowId) return
    flowVersions.value = Array.isArray(res) ? res : (res?.list || [])
    const versionNo = preferredVersion || form.flow_version
    const target = flowVersions.value.find((item) => item.versionNo === versionNo)
    if (target) {
      form.flow_version = target.versionNo
      form.flow_version_id = target.id
    }
  } catch {
    if (form.flow_id === flowId) flowVersions.value = []
  } finally {
    versionsLoading.value = false
  }
}

async function handleFlowChange(flowId: string) {
  const flow = flows.value.find((item) => item.flowId === flowId)
  flowVersions.value = []
  form.flow_version = flow?.currentVersion || ''
  form.flow_version_id = flow?.currentVersionId
  if (flow && !flow.currentVersion) {
    message.warning('该流程还没有发布版本，请先在话术流程中发布')
    return
  }
  await loadFlowVersions(flowId, flow?.currentVersion)
}

function handleFlowVersionChange(versionNo: string) {
  form.flow_version = versionNo
  const target = flowVersions.value.find((item) => item.versionNo === versionNo)
  // The backend accepts flow_version_id first, so it must follow the selected
  // version number instead of retaining the previously loaded version ID.
  form.flow_version_id = target?.id
}

function handleSearch() {
  pagination.page = 1
  void loadData()
}
function handleReset() {
  queryForm.keyword = ''
  queryForm.status = undefined
  pagination.page = 1
  void loadData()
}
function handlePageChange(page: number) {
  pagination.page = page
  void loadData()
}
function handlePageSizeChange(pageSize: number) {
  pagination.pageSize = pageSize
  pagination.page = 1
  void loadData()
}

function handleAdd() {
  isEdit.value = false
  Object.assign(form, emptyForm())
  flowVersions.value = []
  showModal.value = true
  void nextTickRestoreValidation()
}

async function handleEdit(row: Robot) {
  isEdit.value = true
  Object.assign(form, emptyForm(), {
    id: row.id,
    robot_code: row.robot_code,
    robot_name: row.robot_name,
    flow_id: row.flow_id,
    flow_version: row.flow_version,
    flow_version_id: row.flow_version_id,
    default_queue_id: row.default_queue_id || undefined,
    default_skill_group_id: row.default_skill_group_id || undefined,
    handoff_timeout_sec: row.handoff_timeout_sec || 30,
    no_agent_action: row.no_agent_action || 'hangup',
    no_agent_target: row.no_agent_target || '',
    status: row.status,
    remark: row.remark || '',
  })
  flowVersions.value = []
  showModal.value = true
  await loadFlowVersions(row.flow_id, row.flow_version)
}

function nextTickRestoreValidation() {
  // 弹窗重新打开后清除上一次的校验提示
  setTimeout(() => formRef.value?.restoreValidation?.(), 0)
}

async function handleSave() {
  try {
    await formRef.value?.validate()
  } catch {
    return
  }
  if (form.no_agent_action === 'extension' && !form.no_agent_target.trim()) {
    message.warning('请输入无可用座席时的转接分机')
    return
  }
  saving.value = true
  try {
    const payload: Partial<Robot> = {
      robot_code: form.robot_code.trim(),
      robot_name: form.robot_name.trim(),
      flow_id: form.flow_id,
      flow_version: form.flow_version,
      flow_version_id: form.flow_version_id || 0,
      default_queue_id: form.default_queue_id || 0,
      default_skill_group_id: form.default_skill_group_id || 0,
      handoff_timeout_sec: form.handoff_timeout_sec,
      no_agent_action: form.no_agent_action,
      no_agent_target: form.no_agent_action === 'extension' ? form.no_agent_target.trim() : '',
      status: form.status,
      remark: form.remark.trim(),
    }
    if (isEdit.value) {
      await updateRobot({ ...payload, id: form.id })
      message.success('机器人已更新')
    } else {
      await createRobot(payload)
      message.success('机器人已创建')
    }
    showModal.value = false
    await loadData()
  } catch (error: any) {
    message.error(error?.message || '保存失败')
  } finally {
    saving.value = false
  }
}

function confirmDelete(row: Robot) {
  dialog.warning({
    title: '删除话术机器人',
    content: `确定删除“${row.robot_name}”吗？已被呼入路由或外呼任务引用的机器人可能无法删除，需先调整引用配置。`,
    positiveText: '删除',
    negativeText: '取消',
    onPositiveClick: async () => {
      try {
        await deleteRobot(row.id)
        message.success('机器人已删除')
        if (tableData.value.length === 1 && pagination.page > 1) pagination.page -= 1
        await loadData()
      } catch (error: any) {
        message.error(error?.message || '删除失败')
      }
    },
  })
}

onMounted(() => {
  void loadData()
  void loadFlows()
  void loadQueueAndSkills()
})
</script>

<style scoped>
.robot-page {
  display: flex;
  flex-direction: column;
  gap: 16px;
  height: 100%;
}
.search-card :deep(.n-card-content) {
  padding-bottom: 8px;
}
.table-card {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
}
.table-card :deep(.n-card-content) {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
}
.table-card :deep(.n-data-table) {
  flex: 1;
  min-height: 0;
}
.table-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 12px;
}
.table-title {
  font-weight: 600;
  font-size: 14px;
}
.flow-binding-tip {
  margin: -4px 0 12px;
  padding: 8px 10px;
  color: #64746b;
  background: #f3f8f5;
  border-radius: 6px;
  font-size: 11px;
  line-height: 1.6;
}
.status-text {
  margin-left: 8px;
  color: #6b7280;
  font-size: 12px;
}
</style>
