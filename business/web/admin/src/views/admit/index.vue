<template>
  <div class="admit-page">
    <!-- 搜索栏 -->
    <n-card :bordered="false" class="search-card">
      <n-form :model="queryForm" inline label-placement="left" label-width="70" size="medium">
        <n-form-item label="关键字">
          <n-input
            v-model:value="queryForm.keyword"
            placeholder="配置名称/编码/接入号"
            clearable
            style="width: 220px"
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

    <!-- 操作栏 + 表格 -->
    <n-card :bordered="false" class="table-card">
      <div class="table-header">
        <div class="table-title">呼入接待（DID 路由）</div>
        <div class="table-actions">
          <n-button type="primary" size="small" @click="handleAdd">
            新增呼入接待
          </n-button>
        </div>
      </div>

      <n-data-table
        :columns="columns"
        :data="tableData"
        :pagination="pagination"
        :loading="loading"
        :row-key="(row: InboundRouteInfo) => row.id"
        flex-height
        @update:page="handlePageChange"
        @update:page-size="handlePageSizeChange"
      />
    </n-card>

    <!-- 新增/编辑弹窗 -->
    <n-modal v-model:show="showModal" preset="card" :title="isEdit ? '编辑呼入接待' : '新增呼入接待'" :style="{ width: '640px' }">
      <n-form
        ref="formRef"
        :model="form"
        :rules="formRules"
        label-placement="left"
        label-width="110"
        size="medium"
      >
        <n-form-item label="配置名称" path="route_name">
          <n-input v-model:value="form.route_name" placeholder="如：客服热线 6000" />
        </n-form-item>
        <n-form-item label="配置编码" path="route_code">
          <n-input v-model:value="form.route_code" placeholder="如：ADMIT-6000（创建后不可修改）" :disabled="isEdit" />
        </n-form-item>
        <n-form-item label="呼入接入号" path="did">
          <n-input v-model:value="form.did" placeholder="客户拨打的号码（4~12 位数字，如 6000 或运营商 DID）" />
        </n-form-item>
        <n-form-item label="接待目标" path="target_type">
          <n-radio-group v-model:value="form.target_type" @update:value="handleTargetTypeChange">
            <n-radio :value="1">人工队列</n-radio>
            <n-radio :value="2">话术机器人</n-radio>
          </n-radio-group>
        </n-form-item>
        <template v-if="form.target_type === 2">
          <n-form-item label="目标机器人" path="robot_id">
            <n-select
              v-model:value="form.robot_id"
              :options="robotOptions"
              :loading="robotsLoading"
              placeholder="选择已启用且绑定生效发布版本的机器人"
              clearable
              filterable
            />
          </n-form-item>
          <n-form-item label="目标话术">
            <n-input
              :value="selectedRobotFlowText"
              disabled
              placeholder="该机器人尚未绑定已发布话术"
            />
          </n-form-item>
        </template>
        <template v-else>
          <n-form-item label="目标队列" path="queue_id">
            <n-select
              v-model:value="form.queue_id"
              :options="queueOptions"
              placeholder="选择呼入进入的队列"
              clearable
              filterable
              @update:value="handleQueueChange"
            />
          </n-form-item>
          <n-form-item label="目标技能组" path="skill_group_id">
            <n-select
              v-model:value="form.skill_group_id"
              :options="skillGroupOptions"
              placeholder="留空时使用队列唯一技能组；多技能队列必选"
              clearable
              filterable
            />
          </n-form-item>
        </template>
        <n-form-item label="状态" path="status">
          <n-switch v-model:value="statusSwitch" />
          <span style="margin-left: 8px; color: #6b7280">{{ statusSwitch ? '启用' : '停用' }}</span>
        </n-form-item>
        <n-form-item label="排序" path="sort">
          <n-input-number v-model:value="form.sort" :min="0" style="width: 160px" />
        </n-form-item>
        <n-form-item label="备注" path="remark">
          <n-input v-model:value="form.remark" type="textarea" :rows="2" placeholder="可选" />
        </n-form-item>

        <n-collapse>
          <n-collapse-item title="高级设置（欢迎音 / 工作时间 / 非工作时间处理）" name="advanced">
            <n-form-item label="欢迎音文件" path="welcome_sound">
              <n-input v-model:value="form.welcome_sound" placeholder="可选，如 welcome.wav" />
            </n-form-item>
            <n-form-item label="等待音文件" path="wait_sound">
              <n-input v-model:value="form.wait_sound" placeholder="可选，如 wait.wav" />
            </n-form-item>
            <n-form-item label="工作时间" path="work_time_type">
              <n-radio-group v-model:value="form.work_time_type">
                <n-radio :value="0">全天候</n-radio>
                <n-radio :value="1">自定义</n-radio>
              </n-radio-group>
            </n-form-item>
            <n-form-item v-if="form.work_time_type === 1" label="时间配置" path="work_time_config">
              <n-input v-model:value="form.work_time_config" type="textarea" :rows="2" placeholder='JSON，如 {"mon":"09:00-18:00"}' />
            </n-form-item>
            <n-form-item label="非工作处理" path="off_work_type">
              <n-select
                v-model:value="form.off_work_type"
                :options="offWorkOptions"
                style="width: 220px"
              />
            </n-form-item>
            <n-form-item label="处理值" path="off_work_value">
              <n-input v-model:value="form.off_work_value" placeholder="转接目标（座席/队列/留言信箱）" />
            </n-form-item>
            <n-form-item label="提示音" path="off_work_sound">
              <n-input v-model:value="form.off_work_sound" placeholder="可选" />
            </n-form-item>
          </n-collapse-item>
        </n-collapse>
      </n-form>
      <template #footer>
        <n-button @click="showModal = false">取消</n-button>
        <n-button type="primary" :loading="saving" @click="handleSave">保存</n-button>
      </template>
    </n-modal>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted, nextTick, h } from 'vue'
import { NButton, NTag, NSwitch } from 'naive-ui'
import { message, dialog } from '@/utils/naive'
import {
  getInboundRoutePage,
  createInboundRoute,
  updateInboundRoute,
  deleteInboundRoute,
  type InboundRouteInfo,
} from '@/api/inboundRoute'
import { getQueueAgents, getQueueAll } from '@/api/queue'
import { getSkillGroupAll } from '@/api/agent'
import { getEnabledRobotList, type Robot } from '@/api/robot'
import { getRobotFlowList, type Flow } from '@/api/robotFlow'
import type { QueueInfo } from '@/types/queue'

const loading = ref(false)
const saving = ref(false)

// ===== 查询 =====
const queryForm = reactive({
  keyword: '',
  status: undefined as number | undefined,
})
const statusOptions = [
  { label: '启用', value: 1 },
  { label: '停用', value: 0 },
]

const tableData = ref<InboundRouteInfo[]>([])
const pagination = reactive({
  page: 1,
  pageSize: 10,
  itemCount: 0,
  showSizePicker: true,
  pageSizes: [10, 20, 50],
})

// ===== 下拉选项 =====
const queues = ref<QueueInfo[]>([])
const queueOptions = ref<Array<{ label: string; value: number }>>([])
const skillGroupOptions = ref<Array<{ label: string; value: number }>>([])
const robots = ref<Robot[]>([])
const flows = ref<Flow[]>([])
const robotsLoading = ref(false)

const flowNameMap = computed(() => new Map(flows.value.map((item) => [item.flowId, item.flowName])))
const robotOptions = computed(() => robots.value.map((robot) => ({
  label: robot.robot_name,
  value: robot.id,
})))

// 队列/技能组 id → 名称映射（表格展示用）
const queueNameMap = computed(() => {
  const m = new Map<number, string>()
  queueOptions.value.forEach((o) => m.set(o.value, o.label))
  return m
})
const skillGroupNameMap = computed(() => {
  const m = new Map<number, string>()
  skillGroupOptions.value.forEach((o) => m.set(o.value, o.label))
  return m
})
const robotNameMap = computed(() => new Map(robots.value.map((item) => [item.id, item.robot_name])))

function findRouteRobot(row: InboundRouteInfo) {
  return robots.value.find((item) => item.id === row.robot_id)
}

function routeRobotName(row: InboundRouteInfo) {
  const selectedRobot = findRouteRobot(row)
  return row.robot_name
    || selectedRobot?.robot_name
    || robotNameMap.value.get(row.robot_id || 0)
    || (row.robot_id ? `机器人 #${row.robot_id}` : '未选择机器人')
}

function routeFlowInfo(row: InboundRouteInfo) {
  const selectedRobot = findRouteRobot(row)
  const flowId = row.robot_flow_id || selectedRobot?.flow_id || ''
  const flowName = row.robot_flow_name
    || flowNameMap.value.get(flowId)
    || selectedRobot?.flow_name
    || flowId
    || '未绑定话术'
  const flowVersion = row.robot_flow_version || selectedRobot?.flow_version || '未发布'
  return { flowName, flowVersion }
}

const offWorkOptions = [
  { label: '挂断', value: 0 },
  { label: '留言', value: 1 },
  { label: '转座席', value: 2 },
  { label: '转队列', value: 3 },
]

// ===== 表格列 =====
const columns = [
  { title: '配置名称', key: 'route_name', width: 160 },
  { title: '配置编码', key: 'route_code', width: 130 },
  {
    title: '呼入接入号',
    key: 'did',
    width: 120,
    render: (row: InboundRouteInfo) =>
      row.did ? h(NTag, { size: 'small', type: 'success' }, () => row.did) : '-',
  },
  {
    title: '接待目标',
    key: 'target_type',
    width: 120,
    render: (row: InboundRouteInfo) => row.target_type === 2
      ? h(NTag, { size: 'small', type: 'info' }, () => '话术机器人')
      : h(NTag, { size: 'small', type: 'success' }, () => '人工队列'),
  },
  {
    title: '目标队列 / 机器人',
    key: 'reception_target',
    width: 180,
    render: (row: InboundRouteInfo) => {
      if (row.target_type === 2) return routeRobotName(row)
      return row.queue_name
        || queueNameMap.value.get(row.queue_id || 0)
        || (row.queue_id ? `#${row.queue_id}` : '-')
    },
  },
  {
    title: '目标技能组 / 话术',
    key: 'reception_detail',
    width: 220,
    render: (row: InboundRouteInfo) => {
      if (row.target_type === 2) {
        const { flowName, flowVersion } = routeFlowInfo(row)
        return `${flowName} / ${flowVersion}`
      }
      return row.skill_group_id
        ? skillGroupNameMap.value.get(row.skill_group_id) || `#${row.skill_group_id}`
        : '由队列解析'
    },
  },
  { title: '排序', key: 'sort', width: 70 },
  {
    title: '状态',
    key: 'status',
    width: 90,
    render: (row: InboundRouteInfo) =>
      h(
        NTag,
        { size: 'small', type: row.status === 1 ? 'success' : 'default' },
        () => (row.status === 1 ? '启用' : '停用')
      ),
  },
  {
    title: '操作',
    key: 'actions',
    width: 150,
    render: (row: InboundRouteInfo) => [
      h(
        NButton,
        { size: 'small', style: 'margin-right: 8px', onClick: () => handleEdit(row) },
        () => '编辑'
      ),
      h(
        NButton,
        { size: 'small', type: 'error', quaternary: true, onClick: () => handleDelete(row) },
        () => '删除'
      ),
    ],
  },
]

// ===== 表单 =====
const showModal = ref(false)
const isEdit = ref(false)
const formRef = ref()
const emptyForm = () => ({
  id: 0,
  route_name: '',
  route_code: '',
  did: '',
  target_type: 1,
  robot_id: undefined as number | undefined,
  queue_id: undefined as number | undefined,
  skill_group_id: undefined as number | undefined,
  status: 1,
  sort: 0,
  remark: '',
  welcome_sound: '',
  wait_sound: '',
  work_time_type: 0,
  work_time_config: '',
  holiday_ids: '',
  off_work_type: 0,
  off_work_value: '',
  off_work_sound: '',
})
const form = reactive(emptyForm())
const selectedRobot = computed(() => robots.value.find((item) => item.id === form.robot_id))
const selectedRobotFlowText = computed(() => {
  const robot = selectedRobot.value
  if (!robot) return ''
  const flowName = robot.flow_name || flowNameMap.value.get(robot.flow_id) || robot.flow_id || '未绑定话术'
  return [flowName, robot.flow_version || '未发布'].join(' / ')
})

const statusSwitch = computed({
  get: () => form.status === 1,
  set: (v: boolean) => {
    form.status = v ? 1 : 0
  },
})

const formRules = computed(() => {
  const rules: Record<string, any> = {
    route_name: { required: true, message: '请输入配置名称', trigger: 'blur' },
    route_code: { required: true, message: '请输入配置编码', trigger: 'blur' },
    did: {
      required: true,
      pattern: /^\d{4,12}$/,
      message: '呼入接入号须为 4~12 位纯数字',
      trigger: 'blur',
    },
  }
  if (form.target_type === 2) {
    rules.robot_id = {
      required: true,
      type: 'number',
      message: '请选择话术机器人',
      trigger: 'change',
    }
  } else {
    rules.queue_id = {
      required: true,
      type: 'number',
      message: '请选择目标队列',
      trigger: 'change',
    }
  }
  return rules
})

// ===== 数据加载 =====
async function loadOptions() {
  try {
    const [queueList, skillGroups]: any[] = await Promise.all([getQueueAll(), getSkillGroupAll()])
    queues.value = Array.isArray(queueList) ? queueList : (queueList?.list || [])
    queueOptions.value = queues.value.map((q: any) => ({
      label: q.queue_name || q.name || `#${q.id}`,
      value: q.id,
    }))
    skillGroupOptions.value = (skillGroups || []).map((g: any) => ({
      label: g.skill_name || g.name || `#${g.id}`,
      value: g.id,
    }))
  } catch (e) {
    // 选项加载失败不阻塞表格
  }
  await loadRobots()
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
  // 流程名称仅用于下拉和列表展示；失败时回退显示 flow_id。
  try {
    const res: any = await getRobotFlowList()
    flows.value = Array.isArray(res) ? res : (res?.list || [])
  } catch {
    flows.value = []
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
  form.skill_group_id = undefined
  if (!queueId || form.target_type !== 1) return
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
  if (skillIds.length === 1) form.skill_group_id = skillIds[0]
}

function handleTargetTypeChange(targetType: number) {
  if (targetType === 2) {
    form.queue_id = undefined
    form.skill_group_id = undefined
  } else {
    form.robot_id = undefined
  }
  void nextTick(() => formRef.value?.restoreValidation?.())
}

async function loadData() {
  loading.value = true
  try {
    const res: any = await getInboundRoutePage({
      page: pagination.page,
      page_size: pagination.pageSize,
      keyword: queryForm.keyword || undefined,
      status: queryForm.status,
    })
    tableData.value = res?.list || res?.data?.list || []
    pagination.itemCount = res?.total ?? res?.data?.total ?? 0
  } catch (e: any) {
    message.error(e?.message || '加载失败')
  } finally {
    loading.value = false
  }
}

function handleSearch() {
  pagination.page = 1
  loadData()
}

function handleReset() {
  queryForm.keyword = ''
  queryForm.status = undefined
  pagination.page = 1
  loadData()
}

function handlePageChange(page: number) {
  pagination.page = page
  loadData()
}

function handlePageSizeChange(pageSize: number) {
  pagination.pageSize = pageSize
  pagination.page = 1
  loadData()
}

// ===== 新增/编辑/删除 =====
function handleAdd() {
  Object.assign(form, emptyForm())
  isEdit.value = false
  showModal.value = true
  void nextTick(() => formRef.value?.restoreValidation?.())
}

function handleEdit(row: InboundRouteInfo) {
  const targetType = row.target_type === 2 ? 2 : 1
  Object.assign(form, emptyForm(), {
    ...row,
    target_type: targetType,
    robot_id: targetType === 2 ? row.robot_id || undefined : undefined,
    queue_id: targetType === 1 ? row.queue_id || undefined : undefined,
    skill_group_id: targetType === 1 ? row.skill_group_id || undefined : undefined,
  })
  isEdit.value = true
  showModal.value = true
  void nextTick(() => formRef.value?.restoreValidation?.())
}

async function handleSave() {
  try {
    await formRef.value?.validate()
  } catch {
    return
  }
  saving.value = true
  try {
    const payload: Record<string, any> = { ...form }
    if (form.target_type === 2) {
      // 显式传 0，确保从人工队列切换到机器人时清空旧关联。
      payload.queue_id = 0
      payload.skill_group_id = 0
    } else {
      // 显式传 0，确保从机器人切回人工队列时清空旧机器人关联。
      payload.robot_id = 0
    }
    if (isEdit.value) {
      await updateInboundRoute(payload)
      message.success('更新成功')
    } else {
      await createInboundRoute(payload)
      message.success('创建成功')
    }
    showModal.value = false
    loadData()
  } catch (e: any) {
    message.error(e?.message || '保存失败')
  } finally {
    saving.value = false
  }
}

function handleDelete(row: InboundRouteInfo) {
  dialog.warning({
    title: '删除确认',
    content: `确定删除呼入接待「${row.route_name}」（接入号 ${row.did || '-'}）吗？删除后该号码的呼入将无法路由。`,
    positiveText: '删除',
    negativeText: '取消',
    onPositiveClick: async () => {
      try {
        await deleteInboundRoute(row.id)
        message.success('删除成功')
        loadData()
      } catch (e: any) {
        message.error(e?.message || '删除失败')
      }
    },
  })
}

onMounted(() => {
  loadOptions()
  loadData()
})
</script>

<style scoped>
.admit-page {
  display: flex;
  flex-direction: column;
  gap: 16px;
  height: 100%;
}
.search-card :deep(.n-card-content) {
  padding-bottom: 8px;
}

/* 数据卡填满搜索区之外的剩余高度，表格主体内部滚动、分页固定卡底右侧 */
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
</style>
