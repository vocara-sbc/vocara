<template>
  <div class="flow-page">
    <!-- 搜索栏 -->
    <n-card :bordered="false" class="search-card">
      <n-form :model="queryForm" inline label-placement="left" label-width="70" size="medium">
        <n-form-item label="关键字">
          <n-input
            v-model:value="queryForm.keyword"
            placeholder="话术名称"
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

    <!-- 列表 -->
    <n-card :bordered="false" class="table-card">
      <div class="table-header">
        <div class="table-title">话术流程</div>
        <div class="table-actions">
          <n-button type="primary" size="small" @click="openCreate">新建话术</n-button>
        </div>
      </div>

      <n-data-table
        :columns="columns"
        :data="tableData"
        :pagination="pagination"
        :loading="loading"
        :row-key="(row: Flow) => row.id"
        flex-height
        @update:page="handlePageChange"
        @update:page-size="handlePageSizeChange"
      />
    </n-card>

    <!-- 新建话术 -->
    <n-modal v-model:show="showCreate" preset="card" title="新建话术" :style="{ width: '520px' }">
      <n-form label-placement="top">
        <n-form-item label="话术名称" required>
          <n-input
            v-model:value="newName"
            autofocus
            maxlength="128"
            placeholder="例如：客户回访与预约确认"
            @keyup.enter="submitCreate"
          />
        </n-form-item>
      </n-form>
      <div class="create-tip">创建后进入自动竖向话术树编辑；可在任意节点后直接添加下一节点，不需要专门的开始或结束节点。</div>
      <template #footer>
        <n-button @click="showCreate = false">取消</n-button>
        <n-button type="primary" :loading="creating" @click="submitCreate">创建并编辑</n-button>
      </template>
    </n-modal>
  </div>
</template>

<script setup lang="ts">
import { h, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { NButton, NTag } from 'naive-ui'
import { dialog, message } from '@/utils/naive'
import { formatDateTime } from '@/utils/format'
import {
  createRobotFlow,
  deleteRobotFlow,
  duplicateRobotFlow,
  getRobotFlowPage,
  type Flow,
} from '@/api/robotFlow'

const router = useRouter()
const loading = ref(false)
const creating = ref(false)
const busyId = ref('')
const tableData = ref<Flow[]>([])

const queryForm = reactive({
  keyword: '',
  status: undefined as string | undefined,
})

const statusOptions = [
  { label: '草稿', value: 'DRAFT' },
  { label: '已发布', value: 'PUBLISHED' },
  { label: '待发布', value: 'PENDING' },
  { label: '审核中', value: 'REVIEWING' },
  { label: '未通过', value: 'REJECTED' },
]

const statusLabels: Record<string, string> = {
  DRAFT: '草稿',
  PUBLISHED: '已发布',
  PENDING: '待发布',
  REVIEWING: '审核中',
  REJECTED: '未通过',
}

const pagination = reactive({
  page: 1,
  pageSize: 10,
  itemCount: 0,
  showSizePicker: true,
  pageSizes: [10, 20, 50],
})

function statusTagType(status: string): 'default' | 'success' | 'warning' | 'error' | 'info' {
  if (status === 'PUBLISHED') return 'success'
  if (status === 'REJECTED') return 'error'
  if (status === 'REVIEWING' || status === 'PENDING') return 'warning'
  return 'default'
}

const columns = [
  {
    title: '话术名称',
    key: 'flowName',
    width: 220,
    render: (row: Flow) =>
      h(
        NButton,
        {
          text: true,
          type: 'primary',
          style: 'font-weight: 600',
          onClick: () => openEditor(row),
        },
        () => row.flowName
      ),
  },
  {
    title: '状态',
    key: 'status',
    width: 100,
    render: (row: Flow) =>
      h(
        NTag,
        { size: 'small', type: statusTagType(row.status) },
        () => statusLabels[row.status] || row.status || '草稿'
      ),
  },
  {
    title: '当前生效版本',
    key: 'currentVersion',
    width: 140,
    render: (row: Flow) => row.currentVersion || '未发布',
  },
  {
    title: '最近更新',
    key: 'updatedAt',
    width: 180,
    render: (row: Flow) => formatDateTime(row.updatedAt || row.createdAt),
  },
  {
    title: '流程 ID',
    key: 'flowId',
    width: 170,
    ellipsis: { tooltip: true },
    render: (row: Flow) => row.flowId,
  },
  {
    title: '操作',
    key: 'actions',
    width: 200,
    fixed: 'right' as const,
    render: (row: Flow) => [
      h(
        NButton,
        { size: 'small', type: 'primary', quaternary: true, onClick: () => openEditor(row) },
        () => '编辑'
      ),
      h(
        NButton,
        {
          size: 'small',
          quaternary: true,
          loading: busyId.value === row.flowId,
          onClick: () => copyFlow(row),
        },
        () => '复制'
      ),
      h(
        NButton,
        {
          size: 'small',
          type: 'error',
          quaternary: true,
          loading: busyId.value === row.flowId,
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
    const res = await getRobotFlowPage({
      page: pagination.page,
      page_size: pagination.pageSize,
      keyword: queryForm.keyword.trim() || undefined,
      status: queryForm.status,
    })
    tableData.value = res?.list || []
    pagination.itemCount = res?.total || 0
  } catch (e: any) {
    message.error(e?.message || '话术列表加载失败')
  } finally {
    loading.value = false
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

function openEditor(row: Flow) {
  void router.push(`/robot/flows/${encodeURIComponent(row.flowId)}`)
}

const showCreate = ref(false)
const newName = ref('')

function openCreate() {
  newName.value = ''
  showCreate.value = true
}

async function submitCreate() {
  const name = newName.value.trim()
  if (!name) {
    message.warning('请输入话术名称')
    return
  }
  creating.value = true
  try {
    const res: any = await createRobotFlow(name)
    const flowId = res?.flow?.flowId || res?.flowId
    message.success('话术已创建')
    showCreate.value = false
    if (flowId) {
      await router.push(`/robot/flows/${encodeURIComponent(flowId)}`)
    } else {
      await loadData()
    }
  } catch (e: any) {
    message.error(e?.message || '话术创建失败')
  } finally {
    creating.value = false
  }
}

async function copyFlow(row: Flow) {
  busyId.value = row.flowId
  try {
    const detail = await duplicateRobotFlow(row.flowId)
    message.success('已复制为新话术')
    await loadData()
    const newFlowId = detail?.flow?.flowId
    if (newFlowId) await router.push(`/robot/flows/${encodeURIComponent(newFlowId)}`)
  } catch (e: any) {
    message.error(e?.message || '复制失败')
  } finally {
    busyId.value = ''
  }
}

function confirmDelete(row: Flow) {
  dialog.warning({
    title: '删除话术',
    content: `确定删除“${row.flowName}”吗？删除后列表不再显示，已发布版本快照仍会保留用于审计。`,
    positiveText: '删除',
    negativeText: '取消',
    onPositiveClick: async () => {
      busyId.value = row.flowId
      try {
        await deleteRobotFlow(row.flowId)
        message.success('话术已删除')
        if (tableData.value.length === 1 && pagination.page > 1) pagination.page -= 1
        await loadData()
      } catch (e: any) {
        message.error(e?.message || '删除失败')
      } finally {
        busyId.value = ''
      }
    },
  })
}

onMounted(loadData)
</script>

<style scoped>
.flow-page {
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
.create-tip {
  color: #6b7280;
  font-size: 12px;
  line-height: 1.7;
}
</style>
