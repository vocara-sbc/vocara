<template>
  <div class="outbound-page">
    <n-alert type="warning" :show-icon="true" class="stage-alert">
      当前开放任务配置和名单导入；批量外呼调度将在下一阶段接入，尚未发起呼叫
    </n-alert>

    <n-card :bordered="false" class="search-card">
      <n-form :model="queryForm" inline label-placement="left" label-width="70" size="medium">
        <n-form-item label="关键字">
          <n-input
            v-model:value="queryForm.keyword"
            placeholder="任务名称/编码"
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
            style="width: 150px"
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
        <div class="table-title">外呼任务</div>
        <div class="table-actions">
          <n-button type="primary" size="small" @click="handleAdd">新建任务</n-button>
        </div>
      </div>

      <n-data-table
        :columns="columns"
        :data="tableData"
        :pagination="pagination"
        :loading="loading"
        :row-key="(row: OutboundTask) => row.id"
        flex-height
        @update:page="handlePageChange"
        @update:page-size="handlePageSizeChange"
      />
    </n-card>

    <!-- 新建/编辑任务 -->
    <n-modal
      v-model:show="showForm"
      preset="card"
      :title="isEdit ? '编辑外呼任务' : '新建外呼任务'"
      style="width: min(760px, calc(100vw - 32px))"
    >
      <n-form ref="formRef" :model="form" :rules="formRules" label-placement="top" size="small">
        <n-grid :cols="2" :x-gap="18" :y-gap="2">
          <n-gi>
            <n-form-item label="任务名称" path="task_name">
              <n-input v-model:value="form.task_name" maxlength="128" placeholder="例如：12 月客户回访" />
            </n-form-item>
          </n-gi>
          <n-gi>
            <n-form-item label="任务编码" path="task_code">
              <n-input
                v-model:value="form.task_code"
                maxlength="64"
                placeholder="可选，例如：CALLBACK-202612"
                :disabled="isEdit"
              />
            </n-form-item>
          </n-gi>

          <n-gi :span="2">
            <n-form-item label="话术机器人" path="robot_id">
              <n-select
                v-model:value="form.robot_id"
                :options="robotOptions"
                :loading="robotsLoading"
                placeholder="选择已启用的话术机器人"
                filterable
              />
            </n-form-item>
            <div v-if="selectedRobot" class="robot-binding-card">
              <div><span>机器人</span><strong>{{ selectedRobot.robot_name }}</strong></div>
              <div><span>流程</span><strong>{{ selectedRobotFlowName }}</strong></div>
              <div><span>生效版本</span><strong>{{ selectedRobot.flow_version || '未绑定' }}</strong></div>
              <small>保存任务时由后端冻结机器人、流程和版本；之后修改机器人绑定不会改变本任务的配置。</small>
            </div>
          </n-gi>

          <n-gi>
            <n-form-item label="外呼线路（可选）" path="line_id">
              <n-select
                v-model:value="form.line_id"
                :options="lineOptions"
                :loading="linesLoading"
                placeholder="不指定时由后续调度选择"
                clearable
                filterable
                @update:value="handleLineChange"
              />
            </n-form-item>
          </n-gi>
          <n-gi>
            <n-form-item label="主叫号码" path="caller_number">
              <n-input v-model:value="form.caller_number" placeholder="可选；留空时使用线路主叫" />
            </n-form-item>
          </n-gi>

          <n-gi>
            <n-form-item label="并发上限" path="concurrency">
              <n-input-number v-model:value="form.concurrency" :min="1" :max="1000" style="width: 100%" />
            </n-form-item>
          </n-gi>
          <n-gi>
            <n-form-item label="最大尝试次数" path="max_attempts">
              <n-input-number v-model:value="form.max_attempts" :min="1" :max="20" style="width: 100%" />
            </n-form-item>
          </n-gi>
          <n-gi>
            <n-form-item label="重试间隔（秒）" path="retry_interval_sec">
              <n-input-number v-model:value="form.retry_interval_sec" :min="0" :max="86400" style="width: 100%" />
            </n-form-item>
          </n-gi>

          <n-gi :span="2">
            <n-form-item label="备注" path="remark">
              <n-input v-model:value="form.remark" type="textarea" :rows="2" placeholder="可选" />
            </n-form-item>
          </n-gi>
        </n-grid>
      </n-form>
      <div class="form-stage-note">本阶段仅保存任务配置，不会启动外呼，也不会产生呼叫结果。</div>
      <template #footer>
        <n-button @click="showForm = false">取消</n-button>
        <n-button type="primary" :loading="saving" @click="handleSave">保存任务</n-button>
      </template>
    </n-modal>

    <!-- 导入名单 -->
    <n-modal v-model:show="showImport" preset="card" title="导入外呼名单" style="width: 620px; max-width: calc(100vw - 32px)">
      <div class="import-task-name">任务：{{ importTask?.task_name || '-' }}</div>
      <n-form label-placement="top" size="small">
        <n-form-item label="手机号码" required>
          <n-input
            v-model:value="importNumbers"
            type="textarea"
            :autosize="{ minRows: 9, maxRows: 16 }"
            placeholder="每行一个号码，也支持逗号、分号分隔；重复号码由后端按任务去重"
          />
        </n-form-item>
      </n-form>
      <div class="form-stage-note">仅导入联系人，不会因此发起呼叫。</div>
      <template #footer>
        <n-button @click="showImport = false">取消</n-button>
        <n-button type="primary" :loading="importing" @click="submitImport">导入</n-button>
      </template>
    </n-modal>

    <!-- 联系人列表 -->
    <n-modal
      v-model:show="showContacts"
      preset="card"
      title="任务联系人"
      style="width: min(980px, calc(100vw - 32px))"
    >
      <div class="contact-task-name">
        <span>{{ contactTask?.task_name || '-' }}</span>
        <span>仅查看名单及后端记录的联系状态，不提供人工呼叫操作。</span>
      </div>
      <n-data-table
        :columns="contactColumns"
        :data="contacts"
        :pagination="contactPagination"
        :loading="contactsLoading"
        :row-key="(row: OutboundContact) => row.id"
        size="small"
        @update:page="handleContactPageChange"
        @update:page-size="handleContactPageSizeChange"
      />
      <template #footer>
        <n-button @click="showContacts = false">关闭</n-button>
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
  createOutboundTask,
  deleteOutboundTask,
  getOutboundContactPage,
  getOutboundTaskPage,
  importOutboundContacts,
  updateOutboundTask,
  type OutboundContact,
  type OutboundTask,
} from '@/api/outboundTask'
import { getEnabledRobotList, type Robot } from '@/api/robot'
import { getRobotFlowList, type Flow } from '@/api/robotFlow'
import { getLineAll } from '@/api/line'
import type { LineInfo } from '@/types/line'

const loading = ref(false)
const saving = ref(false)
const importing = ref(false)
const robotsLoading = ref(false)
const linesLoading = ref(false)
const contactsLoading = ref(false)
const tableData = ref<OutboundTask[]>([])
const robots = ref<Robot[]>([])
const flows = ref<Flow[]>([])
const lines = ref<LineInfo[]>([])

const queryForm = reactive({
  keyword: '',
  status: undefined as string | undefined,
})
const statusOptions = [
  { label: '待启动', value: 'CREATED' },
  { label: '运行中', value: 'RUNNING' },
  { label: '已暂停', value: 'PAUSED' },
  { label: '停止中', value: 'STOPPING' },
  { label: '已停止', value: 'STOPPED' },
  { label: '已完成', value: 'FINISHED' },
  { label: '已过期', value: 'EXPIRED' },
  { label: '异常', value: 'EXCEPTION' },
]
const statusLabels: Record<string, string> = {
  CREATED: '待启动',
  RUNNING: '运行中',
  PAUSED: '已暂停',
  STOPPING: '停止中',
  STOPPED: '已停止',
  FINISHED: '已完成',
  EXPIRED: '已过期',
  EXCEPTION: '异常',
}

const pagination = reactive({
  page: 1,
  pageSize: 10,
  itemCount: 0,
  showSizePicker: true,
  pageSizes: [10, 20, 50],
})

type TaskForm = {
  id: number
  task_name: string
  task_code: string
  robot_id?: number
  line_id?: number
  caller_number: string
  concurrency: number
  max_attempts: number
  retry_interval_sec: number
  remark: string
  pacing?: string | number
}

function emptyForm(): TaskForm {
  return {
    id: 0,
    task_name: '',
    task_code: '',
    robot_id: undefined,
    line_id: undefined,
    caller_number: '',
    concurrency: 1,
    max_attempts: 1,
    retry_interval_sec: 300,
    remark: '',
    pacing: undefined,
  }
}

const showForm = ref(false)
const isEdit = ref(false)
const formRef = ref()
const form = reactive<TaskForm>(emptyForm())
const editingTask = ref<OutboundTask | null>(null)

const formRules = {
  task_name: { required: true, message: '请输入任务名称', trigger: 'blur' },
  robot_id: { required: true, type: 'number', message: '请选择话术机器人', trigger: 'change' },
}

const robotNameMap = computed(() => new Map(robots.value.map((item) => [item.id, item.robot_name])))
const flowNameMap = computed(() => new Map(flows.value.map((item) => [item.flowId, item.flowName])))
const lineNameMap = computed(() => new Map(lines.value.map((item) => [item.id, item.line_name])))

const robotOptions = computed(() => {
  const options = robots.value.map((robot) => ({
    label: `${robot.robot_name}（${robot.flow_name || flowNameMap.value.get(robot.flow_id) || robot.flow_id || '未绑定流程'} / ${robot.flow_version || '未发布'}）`,
    value: robot.id,
  }))
  if (form.robot_id && !robots.value.some((item) => item.id === form.robot_id)) {
    const task = editingTask.value
    options.unshift({
      label: task?.robot_name || task?.robot_code || `机器人 #${form.robot_id}（当前任务绑定）`,
      value: form.robot_id,
    })
  }
  return options
})

const selectedRobot = computed<Robot | null>(() => {
  const robot = robots.value.find((item) => item.id === form.robot_id)
  if (robot) return robot
  if (!form.robot_id) return null
  const task = editingTask.value
  return {
    id: form.robot_id,
    robot_code: task?.robot_code || '',
    robot_name: task?.robot_name || `机器人 #${form.robot_id}`,
    flow_id: task?.flow_id || '',
    flow_version: task?.flow_version || '',
    handoff_timeout_sec: 30,
    no_agent_action: 'hangup',
    status: 1,
  }
})

const selectedRobotFlowName = computed(() => {
  const robot = selectedRobot.value
  if (!robot) return '-'
  return robot.flow_name || flowNameMap.value.get(robot.flow_id) || robot.flow_id || '-'
})

const lineOptions = computed(() => lines.value.map((line) => ({
  label: `${line.line_name}（${line.line_code}）`,
  value: line.id,
})))

function statusTagType(status: string): 'default' | 'success' | 'warning' | 'error' | 'info' {
  if (status === 'RUNNING' || status === 'FINISHED') return 'success'
  if (status === 'PAUSED' || status === 'STOPPING' || status === 'EXPIRED') return 'warning'
  if (status === 'EXCEPTION') return 'error'
  if (status === 'STOPPED') return 'default'
  return 'info'
}

function displayCount(value?: number): string | number {
  return value === undefined || value === null ? '-' : value
}

function taskFlowName(row: OutboundTask): string {
  const robot = robots.value.find((item) => item.id === row.robot_id)
  const flowId = row.flow_id || robot?.flow_id || ''
  return flowNameMap.value.get(flowId) || robot?.flow_name || flowId || '-'
}

function taskFlowVersion(row: OutboundTask): string {
  return row.flow_version || robots.value.find((item) => item.id === row.robot_id)?.flow_version || '-'
}

const columns = [
  {
    title: '任务',
    key: 'task_name',
    width: 200,
    render: (row: OutboundTask) => h('div', [
      h('div', { style: 'font-weight:600' }, row.task_name),
      h('div', { style: 'color:#8a9690;font-size:11px;margin-top:3px' }, row.task_code),
    ]),
  },
  {
    title: '机器人 / 冻结流程版本',
    key: 'robot_id',
    width: 250,
    render: (row: OutboundTask) => h('div', [
      h('div', row.robot_name || robotNameMap.value.get(row.robot_id) || `机器人 #${row.robot_id}`),
      h(
        'div',
        { style: 'color:#8a9690;font-size:11px;margin-top:3px;line-height:1.5' },
        `${taskFlowName(row)} / ${taskFlowVersion(row)}`
      ),
    ]),
  },
  {
    title: '线路 / 主叫',
    key: 'line_id',
    width: 170,
    render: (row: OutboundTask) => h('div', [
      h('div', row.line_id ? lineNameMap.value.get(row.line_id) || `线路 #${row.line_id}` : '默认线路'),
      h('div', { style: 'color:#8a9690;font-size:11px;margin-top:3px' }, row.caller_number || '-'),
    ]),
  },
  {
    title: '名单 / 已呼 / 接听',
    key: 'contact_count',
    width: 160,
    render: (row: OutboundTask) => [
      displayCount(row.contact_count),
      ' / ',
      displayCount(row.called_count),
      ' / ',
      displayCount(row.answered_count),
    ],
  },
  {
    title: '状态',
    key: 'status',
    width: 100,
    render: (row: OutboundTask) => h(
      NTag,
      { size: 'small', type: statusTagType(row.status) },
      () => statusLabels[row.status] || row.status || '-'
    ),
  },
  {
    title: '创建时间',
    key: 'created_at',
    width: 170,
    render: (row: OutboundTask) => formatDateTime(row.created_at || row.updated_at),
  },
  {
    title: '操作',
    key: 'actions',
    width: 290,
    fixed: 'right' as const,
    render: (row: OutboundTask) => {
      const editable = row.status === 'CREATED'
      return [
        h(
          NButton,
          {
            size: 'small',
            type: 'primary',
            quaternary: true,
            disabled: !editable,
            title: editable ? '编辑任务配置' : '仅 CREATED 状态可编辑',
            onClick: () => editable && handleEdit(row),
          },
          () => '编辑'
        ),
        h(
          NButton,
          {
            size: 'small',
            quaternary: true,
            disabled: !editable,
            title: editable ? '导入任务名单' : '仅 CREATED 状态可导入名单',
            onClick: () => editable && openImport(row),
          },
          () => '导入名单'
        ),
        h(
          NButton,
          { size: 'small', quaternary: true, onClick: () => openContacts(row) },
          () => '联系人'
        ),
        h(
          NButton,
          {
            size: 'small',
            type: 'error',
            quaternary: true,
            disabled: !editable,
            title: editable ? '删除任务' : '仅 CREATED 状态可删除',
            onClick: () => editable && confirmDelete(row),
          },
          () => '删除'
        ),
      ]
    },
  },
]

async function loadData() {
  loading.value = true
  try {
    const res = await getOutboundTaskPage({
      page: pagination.page,
      page_size: pagination.pageSize,
      keyword: queryForm.keyword.trim() || undefined,
      status: queryForm.status,
    })
    tableData.value = res?.list || []
    pagination.itemCount = res?.total || 0
  } catch (error: any) {
    message.error(error?.message || '外呼任务加载失败')
  } finally {
    loading.value = false
  }
}

async function loadRobots() {
  robotsLoading.value = true
  try {
    const res: any = await getEnabledRobotList()
    robots.value = Array.isArray(res) ? res : (res?.list || [])
  } catch {
    robots.value = []
  } finally {
    robotsLoading.value = false
  }
  // 流程名称仅用于展示；无流程查看权限或加载失败时回退显示 flow_id。
  try {
    const res: any = await getRobotFlowList()
    flows.value = Array.isArray(res) ? res : (res?.list || [])
  } catch {
    flows.value = []
  }
}

async function loadLines() {
  linesLoading.value = true
  try {
    lines.value = await getLineAll()
  } catch {
    lines.value = []
  } finally {
    linesLoading.value = false
  }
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
  editingTask.value = null
  Object.assign(form, emptyForm())
  showForm.value = true
  setTimeout(() => formRef.value?.restoreValidation?.(), 0)
}

function handleEdit(row: OutboundTask) {
  if (row.status !== 'CREATED') {
    message.warning('只有 CREATED 状态的任务可以编辑')
    return
  }
  isEdit.value = true
  editingTask.value = row
  Object.assign(form, emptyForm(), {
    id: row.id,
    task_name: row.task_name,
    task_code: row.task_code,
    robot_id: row.robot_id,
    line_id: row.line_id || undefined,
    caller_number: row.caller_number || '',
    concurrency: row.concurrency || 1,
    max_attempts: row.max_attempts || 1,
    retry_interval_sec: row.retry_interval_sec ?? 300,
    remark: row.remark || '',
    pacing: row.pacing,
  })
  showForm.value = true
  setTimeout(() => formRef.value?.restoreValidation?.(), 0)
}

function handleLineChange(lineId?: number) {
  if (form.caller_number || !lineId) return
  const line = lines.value.find((item) => item.id === lineId)
  if (line?.caller_id) form.caller_number = line.caller_id
}

async function handleSave() {
  try {
    await formRef.value?.validate()
  } catch {
    return
  }
  saving.value = true
  try {
    // 不提交 flow_id/flow_version：冻结版本由后端在保存任务时确定。
    const payload: Partial<OutboundTask> = {
      task_name: form.task_name.trim(),
      task_code: form.task_code.trim() || undefined,
      robot_id: form.robot_id,
      line_id: form.line_id || 0,
      caller_number: form.caller_number.trim(),
      concurrency: form.concurrency,
      max_attempts: form.max_attempts,
      retry_interval_sec: form.retry_interval_sec,
      remark: form.remark.trim(),
    }
    if (isEdit.value && form.pacing !== undefined) payload.pacing = form.pacing
    if (isEdit.value) {
      await updateOutboundTask({ ...payload, id: form.id })
      message.success('任务配置已保存')
    } else {
      await createOutboundTask(payload)
      message.success('任务已创建，尚未发起呼叫')
    }
    showForm.value = false
    await loadData()
  } catch (error: any) {
    message.error(error?.message || '任务保存失败')
  } finally {
    saving.value = false
  }
}

function confirmDelete(row: OutboundTask) {
  if (row.status !== 'CREATED') {
    message.warning('只有 CREATED 状态的任务可以删除')
    return
  }
  dialog.warning({
    title: '删除外呼任务',
    content: `确定删除“${row.task_name}”吗？仅待启动任务可删除，任务配置和联系人名单会一并删除。`,
    positiveText: '删除',
    negativeText: '取消',
    onPositiveClick: async () => {
      try {
        await deleteOutboundTask(row.id)
        message.success('任务已删除')
        if (tableData.value.length === 1 && pagination.page > 1) pagination.page -= 1
        await loadData()
      } catch (error: any) {
        message.error(error?.message || '删除失败')
      }
    },
  })
}

// ===== 名单导入 =====
const showImport = ref(false)
const importTask = ref<OutboundTask | null>(null)
const importNumbers = ref('')

function openImport(row: OutboundTask) {
  if (row.status !== 'CREATED') {
    message.warning('只有待启动（CREATED）任务可以导入名单')
    return
  }
  importTask.value = row
  importNumbers.value = ''
  showImport.value = true
}

async function submitImport() {
  const numbers = importNumbers.value.trim()
  if (!numbers) {
    message.warning('请输入至少一个手机号码')
    return
  }
  if (!importTask.value) return
  importing.value = true
  try {
    const result = await importOutboundContacts(importTask.value.id, numbers)
    const inserted = Number(result?.inserted || 0)
    const duplicates = Number(result?.duplicates || 0)
    const invalid = Number(result?.invalid || 0)
    const summary = `名单导入完成：新增 ${inserted}，重复 ${duplicates}，无效 ${invalid}`
    if (invalid > 0) {
      const samples = (result?.invalid_samples || []).filter(Boolean).slice(0, 3)
      message.warning(samples.length ? `${summary}；无效示例：${samples.join('、')}` : summary)
    } else {
      message.success(summary)
    }
    showImport.value = false
    await loadData()
  } catch (error: any) {
    message.error(error?.message || '名单导入失败')
  } finally {
    importing.value = false
  }
}

// ===== 联系人查看 =====
const showContacts = ref(false)
const contactTask = ref<OutboundTask | null>(null)
const contacts = ref<OutboundContact[]>([])
const contactPagination = reactive({
  page: 1,
  pageSize: 10,
  itemCount: 0,
  showSizePicker: true,
  pageSizes: [10, 20, 50],
})

function contactPhone(row: OutboundContact): string {
  return row.phone || row.phone_number || row.mobile || row.number || '-'
}

function contactAttempts(row: OutboundContact): number | string {
  return row.attempt_count ?? row.called_count ?? '-'
}

const contactColumns = [
  {
    title: '手机号码',
    key: 'phone',
    width: 170,
    render: (row: OutboundContact) => contactPhone(row),
  },
  {
    title: '状态',
    key: 'status',
    width: 120,
    render: (row: OutboundContact) => row.status || '-',
  },
  {
    title: '尝试次数',
    key: 'attempt_count',
    width: 100,
    render: (row: OutboundContact) => contactAttempts(row),
  },
  {
    title: '最近拨打时间',
    key: 'last_attempt_at',
    width: 175,
    render: (row: OutboundContact) => formatDateTime(row.last_attempt_at),
  },
  {
    title: '下次拨打时间',
    key: 'next_attempt_at',
    width: 175,
    render: (row: OutboundContact) => formatDateTime(row.next_attempt_at),
  },
  {
    title: '导入时间',
    key: 'created_at',
    width: 175,
    render: (row: OutboundContact) => formatDateTime(row.created_at),
  },
]

async function loadContacts() {
  if (!contactTask.value) return
  contactsLoading.value = true
  try {
    const res = await getOutboundContactPage(contactTask.value.id, {
      page: contactPagination.page,
      page_size: contactPagination.pageSize,
    })
    contacts.value = res?.list || []
    contactPagination.itemCount = res?.total || 0
  } catch (error: any) {
    message.error(error?.message || '联系人加载失败')
  } finally {
    contactsLoading.value = false
  }
}

function openContacts(row: OutboundTask) {
  contactTask.value = row
  contactPagination.page = 1
  showContacts.value = true
  void loadContacts()
}

function handleContactPageChange(page: number) {
  contactPagination.page = page
  void loadContacts()
}

function handleContactPageSizeChange(pageSize: number) {
  contactPagination.pageSize = pageSize
  contactPagination.page = 1
  void loadContacts()
}

onMounted(() => {
  void loadData()
  void loadRobots()
  void loadLines()
})
</script>

<style scoped>
.outbound-page {
  display: flex;
  flex-direction: column;
  gap: 14px;
  height: 100%;
}
.stage-alert {
  flex-shrink: 0;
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
.robot-binding-card {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 10px;
  width: 100%;
  margin: -2px 0 14px;
  padding: 11px 12px;
  background: #f3f8f5;
  border: 1px solid #e1ece5;
  border-radius: 7px;
}
.robot-binding-card > div {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}
.robot-binding-card span {
  color: #829087;
  font-size: 10px;
}
.robot-binding-card strong {
  overflow: hidden;
  color: #2c4a3b;
  font-size: 12px;
  font-weight: 500;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.robot-binding-card small {
  grid-column: 1 / -1;
  color: #6f8076;
  font-size: 10px;
  line-height: 1.6;
}
.form-stage-note {
  margin-top: 2px;
  color: #8a9690;
  font-size: 11px;
  line-height: 1.6;
}
.import-task-name {
  margin-bottom: 12px;
  color: #4b5b51;
  font-size: 12px;
}
.contact-task-name {
  display: flex;
  align-items: baseline;
  gap: 12px;
  margin-bottom: 12px;
}
.contact-task-name > span:first-child {
  font-size: 14px;
  font-weight: 600;
}
.contact-task-name > span:last-child {
  color: #8a9690;
  font-size: 11px;
}
@media (max-width: 720px) {
  .robot-binding-card {
    grid-template-columns: 1fr;
  }
}
</style>
