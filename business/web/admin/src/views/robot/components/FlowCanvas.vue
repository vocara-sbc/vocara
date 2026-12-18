<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import type { FlowEdge, FlowNode, FlowSubAgent } from '@/api/robotFlow'

const NODE_WIDTH = 150
const NODE_HEIGHT = 40
const CONDITION_WIDTH = 150
const CONDITION_HEIGHT = 32
const REFERENCE_WIDTH = 150
const REFERENCE_HEIGHT = 34
const BRANCH_GAP = 30
const ROOT_GAP = 82
const ROOT_Y = 34

interface Point { x: number; y: number }
interface BranchSeed {
  key: string
  edge: FlowEdge | null
  launch: boolean
  from: string
  to: string
}
interface LayoutReference {
  x: number
  y: number
  width: number
  height: number
  title: string
  detail: string
  missing: boolean
}
interface LayoutBranch {
  key: string
  edge: FlowEdge | null
  launch: boolean
  from: string
  to: string
  caption: string
  kindLabel: string
  width: number
  x: number
  y: number
  center: number
  child?: LayoutNode
  reference?: LayoutReference
}
interface LayoutNode {
  node: FlowNode
  width: number
  x: number
  cardX: number
  cardY: number
  branches: LayoutBranch[]
  hasChildren: boolean
  collapsed: boolean
}
interface Connector { path: string; key: string }
interface TreeLayout {
  roots: LayoutNode[]
  nodes: LayoutNode[]
  branches: LayoutBranch[]
  connectors: Connector[]
  width: number
  height: number
  contentWidth: number
  contentHeight: number
}
interface PanState {
  pointerId: number
  startClientX: number
  startClientY: number
  originX: number
  originY: number
  moved: boolean
}
interface ContextMenuState {
  x: number
  y: number
  type: 'node' | 'edge'
  id: string
}

const props = defineProps<{
  subAgent: FlowSubAgent
  selectedNodeId?: string
  selectedEdgeId?: string
}>()

const emit = defineEmits<{
  (event: 'select-node', nodeId: string): void
  (event: 'select-edge', edgeId: string): void
  (event: 'clear-selection'): void
  (event: 'add-next', from: string): void
  (event: 'add-target', edgeId: string): void
  (event: 'add-existing-branch', from: string): void
  (event: 'delete-node', nodeId: string): void
  (event: 'delete-edge', edgeId: string): void
  (event: 'set-entry', nodeId: string): void
  (event: 'change-node-kind', nodeId: string, kind: string): void
  (event: 'change-edge-kind', edgeId: string, kind: string): void
}>()

const viewport = ref<HTMLElement | null>(null)
const transform = ref({ x: 48, y: 42, scale: 0.9 })
const viewportSize = ref({ width: 900, height: 600 })
const panning = ref<PanState | null>(null)
const collapsedNodes = ref<Set<string>>(new Set())
const contextMenu = ref<ContextMenuState | null>(null)
const miniSvg = ref<SVGSVGElement | null>(null)
const miniDragging = ref(false)
let resizeObserver: ResizeObserver | null = null

const kindLabels: Record<string, string> = {
  launch: '入口跳转', normal: '对话播报', llm: '大模型', expert_agent: '专家分区', transfer: '转人工', end: '结束',
}
const edgeKindLabels: Record<string, string> = {
  match: '关键词', silence: '静默', non_silence: '非静默', rejected: '拒识',
  fallback: '兜底', expert_agent_complete: '专家完成',
}
const nodeKindMenu = Object.entries(kindLabels).map(([value, label]) => ({ value, label }))
const edgeKindMenu = Object.entries(edgeKindLabels).map(([value, label]) => ({ value, label }))

const nodesById = computed(() => new Map((props.subAgent.nodes || []).map((node) => [node.id, node])))
const incomingCounts = computed(() => {
  const counts = new Map<string, number>()
  for (const edge of props.subAgent.edges || []) {
    counts.set(edge.to, (counts.get(edge.to) || 0) + 1)
  }
  for (const node of props.subAgent.nodes || []) {
    if (node.kind === 'launch' && node.targetNodeId) {
      counts.set(node.targetNodeId, (counts.get(node.targetNodeId) || 0) + 1)
    }
  }
  return counts
})

function seedsForNode(node: FlowNode): BranchSeed[] {
  const seeds: BranchSeed[] = (props.subAgent.edges || [])
    .filter((edge) => edge.from === node.id)
    .map((edge) => ({ key: edge.id, edge, launch: false, from: edge.from, to: edge.to }))
  if (node.kind === 'launch' && node.targetNodeId) {
    const alreadyConnected = seeds.some((seed) => seed.to === node.targetNodeId)
    if (!alreadyConnected) {
      seeds.push({
        key: `launch-${node.id}`, edge: null, launch: true, from: node.id, to: node.targetNodeId,
      })
    }
  }
  return seeds
}

function edgeCaption(edge: FlowEdge | null, launch: boolean): string {
  if (launch) return '启动后进入'
  if (!edge) return '未命名条件'
  if (edge.kind === 'match') {
    const words = (edge.intents || []).map((word) => word.trim()).filter(Boolean)
    if (!words.length) return '请设置关键词'
    return words.slice(0, 2).join(' / ') + (words.length > 2 ? ` +${words.length - 2}` : '')
  }
  return edge.name || edgeKindLabels[edge.kind] || edge.kind
}

/**
 * 主图按入口递归成竖向树。汇合、循环和跨组件跳转只显示跳转引用，
 * 不复制整棵子树，也不会因为脏数据递归死循环。
 */
const layout = computed<TreeLayout>(() => {
  const allNodes = props.subAgent.nodes || []
  const byId = nodesById.value
  const resultNodes: LayoutNode[] = []
  const resultBranches: LayoutBranch[] = []
  const connectors: Connector[] = []
  let maxY = ROOT_Y

  function buildNode(nodeId: string, treeEdges: Map<string, string>, ancestors: Set<string>): LayoutNode {
    const node = byId.get(nodeId)!
    const seeds = seedsForNode(node)
    const collapsed = collapsedNodes.value.has(nodeId)
    const branches: LayoutBranch[] = []

    if (!collapsed) {
      const nextAncestors = new Set(ancestors)
      nextAncestors.add(nodeId)
      for (const seed of seeds) {
        const target = byId.get(seed.to)
        let child: LayoutNode | undefined
        let reference: LayoutReference | undefined
        let width = REFERENCE_WIDTH
        if (!target) {
          reference = {
            x: 0, y: 0, width: REFERENCE_WIDTH, height: REFERENCE_HEIGHT,
            title: '目标节点不存在', detail: seed.to, missing: true,
          }
        } else if (nextAncestors.has(target.id)) {
          reference = {
            x: 0, y: 0, width: REFERENCE_WIDTH, height: REFERENCE_HEIGHT,
            title: `循环回到：${target.name || target.id}`, detail: '回边不在此重复展开', missing: false,
          }
        } else if (treeEdges.get(target.id) !== seed.key) {
          reference = {
            x: 0, y: 0, width: REFERENCE_WIDTH, height: REFERENCE_HEIGHT,
            title: `跳转到：${target.name || target.id}`, detail: '该节点已在其他父分支展开', missing: false,
          }
        } else {
          child = buildNode(target.id, treeEdges, nextAncestors)
          width = child.width
        }
        branches.push({
          ...seed,
          caption: edgeCaption(seed.edge, seed.launch),
          kindLabel: seed.launch ? '入口' : (seed.edge ? edgeKindLabels[seed.edge.kind] || seed.edge.kind : '条件'),
          width, x: 0, y: 0, center: 0, child, reference,
        })
      }
    }

    const childrenWidth = branches.reduce((sum, branch) => sum + branch.width, 0)
      + Math.max(0, branches.length - 1) * BRANCH_GAP
    return {
      node,
      width: Math.max(NODE_WIDTH, childrenWidth),
      x: 0,
      cardX: 0,
      cardY: 0,
      branches,
      hasChildren: seeds.length > 0,
      collapsed,
    }
  }

  function placeNode(treeNode: LayoutNode, left: number, y: number) {
    treeNode.x = left
    treeNode.cardX = left + (treeNode.width - NODE_WIDTH) / 2
    treeNode.cardY = y
    resultNodes.push(treeNode)
    maxY = Math.max(maxY, y + NODE_HEIGHT)
    if (treeNode.collapsed || !treeNode.branches.length) return

    const parentCenter = treeNode.cardX + NODE_WIDTH / 2
    const parentBottom = y + NODE_HEIGHT
    const busY = parentBottom + 18
    const conditionY = parentBottom + 36
    const childY = conditionY + CONDITION_HEIGHT + 34
    const totalWidth = treeNode.branches.reduce((sum, branch) => sum + branch.width, 0)
      + Math.max(0, treeNode.branches.length - 1) * BRANCH_GAP
    let cursor = left + (treeNode.width - totalWidth) / 2

    connectors.push({
      key: `stem-${treeNode.node.id}`,
      path: `M ${parentCenter} ${parentBottom} V ${busY}`,
    })
    if (treeNode.branches.length > 1) {
      const firstCenter = cursor + treeNode.branches[0].width / 2
      const lastBranch = treeNode.branches[treeNode.branches.length - 1]
      const lastCenter = cursor + totalWidth - lastBranch.width / 2
      connectors.push({
        key: `bus-${treeNode.node.id}`,
        path: `M ${firstCenter} ${busY} H ${lastCenter}`,
      })
    }

    treeNode.branches.forEach((branch, index) => {
      const center = cursor + branch.width / 2
      branch.x = center - CONDITION_WIDTH / 2
      branch.y = conditionY
      branch.center = center
      resultBranches.push(branch)
      connectors.push({
        key: `down-${branch.key}`,
        path: `M ${center} ${busY} V ${conditionY}`,
      })

      if (branch.child) {
        connectors.push({
          key: `child-line-${branch.key}`,
          path: `M ${center} ${conditionY + CONDITION_HEIGHT} V ${childY}`,
        })
        placeNode(branch.child, cursor, childY)
      } else if (branch.reference) {
        branch.reference.x = center - REFERENCE_WIDTH / 2
        branch.reference.y = childY
        connectors.push({
          key: `ref-line-${branch.key}`,
          path: `M ${center} ${conditionY + CONDITION_HEIGHT} V ${childY}`,
        })
        maxY = Math.max(maxY, childY + REFERENCE_HEIGHT)
      }
      cursor += branch.width + BRANCH_GAP
      if (index === treeNode.branches.length - 1) maxY = Math.max(maxY, childY)
    })
  }

  // 弱连通分量只选一个根，避免折叠的后代被误当成“独立节点”另画一次。
  const adjacency = new Map<string, Set<string>>()
  for (const node of allNodes) adjacency.set(node.id, new Set())
  for (const node of allNodes) {
    for (const seed of seedsForNode(node)) {
      if (!byId.has(seed.to)) continue
      adjacency.get(node.id)?.add(seed.to)
      adjacency.get(seed.to)?.add(node.id)
    }
  }
  const assignedComponent = new Set<string>()
  const componentRoots: string[] = []
  for (const node of allNodes) {
    if (assignedComponent.has(node.id)) continue
    const queue = [node.id]
    assignedComponent.add(node.id)
    let entryRoot = ''
    while (queue.length) {
      const id = queue.shift()!
      if (id === props.subAgent.entryNodeId) entryRoot = id
      for (const next of adjacency.get(id) || []) {
        if (!assignedComponent.has(next)) {
          assignedComponent.add(next)
          queue.push(next)
        }
      }
    }
    componentRoots.push(entryRoot || node.id)
  }
  componentRoots.sort((a, b) => {
    if (a === props.subAgent.entryNodeId) return -1
    if (b === props.subAgent.entryNodeId) return 1
    return 0
  })

  const roots: LayoutNode[] = []
  let rootCursor = 0
  let contentHeight = 0
  for (const rootId of componentRoots) {
    if (!byId.has(rootId)) continue
    // BFS 先保留每个节点最浅的一条父边，保证入口的直接分支优先显示为话术卡。
    const treeEdges = new Map<string, string>()
    const seen = new Set<string>([rootId])
    const queue = [rootId]
    let cursor = 0
    while (cursor < queue.length) {
      const id = queue[cursor++]
      const node = byId.get(id)
      if (!node) continue
      for (const seed of seedsForNode(node)) {
        if (!byId.has(seed.to) || seen.has(seed.to)) continue
        seen.add(seed.to)
        treeEdges.set(seed.to, seed.key)
        queue.push(seed.to)
      }
    }
    const root = buildNode(rootId, treeEdges, new Set())
    root.x = rootCursor
    roots.push(root)
    placeNode(root, rootCursor, ROOT_Y)
    rootCursor += root.width + ROOT_GAP
    contentHeight = Math.max(contentHeight, maxY - ROOT_Y)
  }
  const contentWidth = Math.max(NODE_WIDTH, rootCursor - (roots.length ? ROOT_GAP : 0))
  return {
    roots,
    nodes: resultNodes,
    branches: resultBranches,
    connectors,
    width: Math.max(900, contentWidth + 180),
    height: Math.max(590, maxY + 120),
    contentWidth,
    contentHeight,
  }
})

const worldStyle = computed(() => ({
  width: `${layout.value.width}px`,
  height: `${layout.value.height}px`,
  transform: `translate(${transform.value.x}px, ${transform.value.y}px) scale(${transform.value.scale})`,
}))

const structureKey = computed(() => {
  const nodes = (props.subAgent.nodes || [])
    .map((node) => `${node.id}:${node.kind}:${node.targetNodeId || ''}`).join('|')
  const edges = (props.subAgent.edges || [])
    .map((edge) => `${edge.id}:${edge.from}:${edge.to}`).join('|')
  return `${props.subAgent.entryNodeId}#${nodes}#${edges}`
})

const miniMap = computed(() => {
  const width = Math.max(NODE_WIDTH, layout.value.contentWidth)
  const height = Math.max(100, layout.value.contentHeight)
  const scale = Math.min(174 / width, 100 / height)
  const offsetX = 100 - (width * scale) / 2
  const offsetY = 58 - (height * scale) / 2
  const visibleWidth = viewportSize.value.width / transform.value.scale
  const visibleHeight = viewportSize.value.height / transform.value.scale
  const view = {
    x: offsetX + (-transform.value.x / transform.value.scale) * scale,
    y: offsetY + (-transform.value.y / transform.value.scale) * scale,
    width: visibleWidth * scale,
    height: visibleHeight * scale,
  }
  return { scale, offsetX, offsetY, view }
})

function selectNode(nodeId: string) {
  contextMenu.value = null
  emit('select-node', nodeId)
}

function selectEdge(edgeId: string) {
  contextMenu.value = null
  emit('select-edge', edgeId)
}

function addNext(event: MouseEvent, node: FlowNode) {
  event.stopPropagation()
  selectNode(node.id)
  emit('add-next', node.id)
}

function toggleCollapse(event: MouseEvent, node: LayoutNode) {
  event.stopPropagation()
  const next = new Set(collapsedNodes.value)
  if (next.has(node.node.id)) next.delete(node.node.id)
  else next.add(node.node.id)
  collapsedNodes.value = next
}

function expandAll() {
  collapsedNodes.value = new Set()
  void nextTick(fitView)
}

function clampScale(value: number): number {
  return Math.min(1.6, Math.max(0.2, value))
}

function zoomAt(nextScale: number, clientX?: number, clientY?: number) {
  const rect = viewport.value?.getBoundingClientRect()
  if (!rect) return
  const mx = clientX ?? rect.left + rect.width / 2
  const my = clientY ?? rect.top + rect.height / 2
  const localX = mx - rect.left
  const localY = my - rect.top
  const previous = transform.value.scale
  const scale = clampScale(nextScale)
  transform.value = {
    scale,
    x: localX - ((localX - transform.value.x) / previous) * scale,
    y: localY - ((localY - transform.value.y) / previous) * scale,
  }
}

function zoomBy(factor: number) {
  zoomAt(transform.value.scale * factor)
}

function fitView() {
  const rect = viewport.value?.getBoundingClientRect()
  if (!rect || !layout.value.nodes.length) return
  const graphWidth = Math.max(NODE_WIDTH, layout.value.contentWidth)
  const graphHeight = Math.max(NODE_HEIGHT, layout.value.contentHeight)
  const padding = 64
  const scale = clampScale(Math.min(
    (rect.width - padding * 2) / graphWidth,
    (rect.height - padding * 2) / graphHeight,
    1,
  ))
  transform.value = {
    scale,
    x: (rect.width - graphWidth * scale) / 2,
    y: Math.max(30, (rect.height - graphHeight * scale) / 2),
  }
}

function resetView() {
  const rect = viewport.value?.getBoundingClientRect()
  const root = layout.value.roots[0]
  if (!rect || !root) return
  transform.value = {
    scale: 1,
    x: rect.width / 2 - (root.cardX + NODE_WIDTH / 2),
    y: 42,
  }
}

function startPan(event: PointerEvent) {
  if (event.button !== 0) return
  const target = event.target as HTMLElement
  if (target.closest('.tree-node, .condition-card, .canvas-control, .canvas-minimap, .context-menu')) return
  contextMenu.value = null
  panning.value = {
    pointerId: event.pointerId,
    startClientX: event.clientX,
    startClientY: event.clientY,
    originX: transform.value.x,
    originY: transform.value.y,
    moved: false,
  }
  viewport.value?.setPointerCapture(event.pointerId)
}

function movePan(event: PointerEvent) {
  const state = panning.value
  if (!state || state.pointerId !== event.pointerId) return
  const dx = event.clientX - state.startClientX
  const dy = event.clientY - state.startClientY
  if (Math.abs(dx) + Math.abs(dy) > 3) state.moved = true
  transform.value.x = state.originX + dx
  transform.value.y = state.originY + dy
}

function endPan(event: PointerEvent) {
  const state = panning.value
  if (!state || state.pointerId !== event.pointerId) return
  if (!state.moved) emit('clear-selection')
  panning.value = null
}

function onWheel(event: WheelEvent) {
  if (event.ctrlKey || event.metaKey) {
    event.preventDefault()
    zoomAt(transform.value.scale * (event.deltaY < 0 ? 1.09 : 0.91), event.clientX, event.clientY)
    return
  }
  event.preventDefault()
  if (event.shiftKey) transform.value.x -= event.deltaY
  else transform.value.y -= event.deltaY
}

function onDoubleClick(event: MouseEvent) {
  const target = event.target as HTMLElement
  if (target.closest('.tree-node, .condition-card, .canvas-control, .canvas-minimap')) return
  resetView()
}

function openNodeMenu(event: MouseEvent, node: FlowNode) {
  selectNode(node.id)
  const rect = viewport.value?.getBoundingClientRect()
  if (!rect) return
  contextMenu.value = {
    x: Math.min(event.clientX - rect.left, Math.max(12, rect.width - 178)),
    y: Math.min(event.clientY - rect.top, Math.max(12, rect.height - 260)),
    type: 'node', id: node.id,
  }
}

function openEdgeMenu(event: MouseEvent, edge: FlowEdge) {
  selectEdge(edge.id)
  const rect = viewport.value?.getBoundingClientRect()
  if (!rect) return
  contextMenu.value = {
    x: Math.min(event.clientX - rect.left, Math.max(12, rect.width - 178)),
    y: Math.min(event.clientY - rect.top, Math.max(12, rect.height - 238)),
    type: 'edge', id: edge.id,
  }
}

function menuNodeAction(action: 'add' | 'existing' | 'entry' | 'delete') {
  const menu = contextMenu.value
  if (!menu || menu.type !== 'node') return
  if (action === 'add') emit('add-next', menu.id)
  if (action === 'existing') emit('add-existing-branch', menu.id)
  if (action === 'entry') emit('set-entry', menu.id)
  if (action === 'delete') emit('delete-node', menu.id)
  contextMenu.value = null
}

function menuNodeKind(kind: string) {
  const menu = contextMenu.value
  if (!menu || menu.type !== 'node') return
  emit('change-node-kind', menu.id, kind)
  contextMenu.value = null
}

function menuEdgeKind(kind: string) {
  const menu = contextMenu.value
  if (!menu || menu.type !== 'edge') return
  emit('change-edge-kind', menu.id, kind)
  contextMenu.value = null
}

function menuDeleteEdge() {
  const menu = contextMenu.value
  if (!menu || menu.type !== 'edge') return
  emit('delete-edge', menu.id)
  contextMenu.value = null
}

function miniPoint(event: PointerEvent | MouseEvent): Point | null {
  const svg = miniSvg.value
  if (!svg) return null
  const rect = svg.getBoundingClientRect()
  const x = (event.clientX - rect.left) * (200 / Math.max(1, rect.width))
  const y = (event.clientY - rect.top) * (116 / Math.max(1, rect.height))
  const mini = miniMap.value
  return {
    x: (x - mini.offsetX) / mini.scale,
    y: (y - mini.offsetY) / mini.scale,
  }
}

function centerFromMini(event: PointerEvent | MouseEvent) {
  const point = miniPoint(event)
  if (!point) return
  transform.value.x = viewportSize.value.width / 2 - point.x * transform.value.scale
  transform.value.y = viewportSize.value.height / 2 - point.y * transform.value.scale
}

function startMiniDrag(event: PointerEvent) {
  event.stopPropagation()
  miniDragging.value = true
  miniSvg.value?.setPointerCapture(event.pointerId)
  centerFromMini(event)
}

function moveMiniDrag(event: PointerEvent) {
  if (!miniDragging.value) return
  centerFromMini(event)
}

function endMiniDrag() {
  miniDragging.value = false
}

async function revealSelection() {
  await nextTick()
  const node = layout.value.nodes.find((item) => item.node.id === props.selectedNodeId)
  const branch = layout.value.branches.find((item) => item.edge?.id === props.selectedEdgeId)
  const x = node?.cardX ?? branch?.x
  const y = node?.cardY ?? branch?.y
  const width = node ? NODE_WIDTH : CONDITION_WIDTH
  const height = node ? NODE_HEIGHT : CONDITION_HEIGHT
  if (x === undefined || y === undefined) return
  const scale = transform.value.scale
  const left = transform.value.x + x * scale
  const top = transform.value.y + y * scale
  const right = left + width * scale
  const bottom = top + height * scale
  const margin = 74
  if (left < margin || right > viewportSize.value.width - margin) {
    transform.value.x = viewportSize.value.width / 2 - (x + width / 2) * scale
  }
  if (top < margin || bottom > viewportSize.value.height - margin) {
    transform.value.y = viewportSize.value.height / 2 - (y + height / 2) * scale
  }
}

watch(() => props.selectedNodeId, () => { void revealSelection() })
watch(() => props.selectedEdgeId, () => { void revealSelection() })
watch(structureKey, async () => {
  await nextTick()
  if (props.selectedNodeId || props.selectedEdgeId) await revealSelection()
})

onMounted(() => {
  resizeObserver = new ResizeObserver((entries) => {
    const rect = entries[0]?.contentRect
    if (rect) viewportSize.value = { width: rect.width, height: rect.height }
  })
  if (viewport.value) {
    const rect = viewport.value.getBoundingClientRect()
    viewportSize.value = { width: rect.width, height: rect.height }
    resizeObserver.observe(viewport.value)
  }
  void nextTick(fitView)
})

onBeforeUnmount(() => resizeObserver?.disconnect())

function getNodePosition(nodeId: string): Point | undefined {
  const node = layout.value.nodes.find((item) => item.node.id === nodeId)
  return node ? { x: node.cardX, y: node.cardY } : undefined
}

defineExpose({ fitView, resetView, zoomBy, getNodePosition })
</script>

<template>
  <div class="flow-canvas">
    <div
      ref="viewport"
      class="canvas-viewport"
      :class="{ panning: !!panning }"
      @pointerdown="startPan"
      @pointermove="movePan"
      @pointerup="endPan"
      @pointercancel="endPan"
      @wheel="onWheel"
      @dblclick="onDoubleClick"
    >
      <div class="canvas-world" :style="worldStyle">
        <svg class="edge-layer" :width="layout.width" :height="layout.height">
          <path
            v-for="connector in layout.connectors"
            :key="connector.key"
            :d="connector.path"
            class="tree-line"
          />
        </svg>

        <div
          v-for="root in layout.roots.filter((item) => item.node.id !== subAgent.entryNodeId)"
          :key="`root-label-${root.node.id}`"
          class="root-label"
          :style="{ left: `${root.cardX}px`, top: '8px', width: `${NODE_WIDTH}px` }"
        >未接入分区入口</div>

        <div
          v-for="item in layout.nodes"
          :key="item.node.id"
          :data-node-id="item.node.id"
          class="tree-node"
          :class="{
            selected: item.node.id === selectedNodeId,
            entry: item.node.id === subAgent.entryNodeId,
            collapsed: item.collapsed,
          }"
          :data-kind="item.node.kind"
          :style="{ left: `${item.cardX}px`, top: `${item.cardY}px`, width: `${NODE_WIDTH}px`, height: `${NODE_HEIGHT}px` }"
          role="button"
          tabindex="0"
          :title="`${kindLabels[item.node.kind] || item.node.kind}：${item.node.name || item.node.id}`"
          @click.stop="selectNode(item.node.id)"
          @contextmenu="openNodeMenu($event, item.node)"
          @keydown.enter.prevent="selectNode(item.node.id)"
          @keydown.space.prevent="selectNode(item.node.id)"
        >
          <span class="node-color-bar" />
          <strong>{{ item.node.name || item.node.id }}</strong>
          <span v-if="item.node.id === subAgent.entryNodeId" class="entry-dot" title="分区入口" />
          <span
            v-if="(incomingCounts.get(item.node.id) || 0) > 1"
            class="jump-count"
            :title="`${incomingCounts.get(item.node.id)} 条进入连线；重复汇合以引用方式显示`"
          >{{ incomingCounts.get(item.node.id) }}</span>

          <button
            v-if="item.hasChildren"
            type="button"
            class="node-collapse"
            :title="item.collapsed ? '展开下游分支' : '收起下游分支'"
            @click="toggleCollapse($event, item)"
          >{{ item.collapsed ? '+' : '−' }}</button>
          <button
            v-if="item.node.id === selectedNodeId"
            type="button"
            class="node-delete"
            title="删除节点"
            @click.stop="emit('delete-node', item.node.id)"
          >×</button>
          <button
            v-if="item.node.kind !== 'end'"
            type="button"
            class="node-add"
            title="添加下一节点和对话条件"
            @click="addNext($event, item.node)"
          >+</button>
        </div>

        <template v-for="branch in layout.branches" :key="`branch-${branch.key}`">
          <div
            v-if="branch.edge"
            class="condition-card"
            :class="{ selected: branch.edge.id === selectedEdgeId, launch: branch.launch }"
            :style="{ left: `${branch.x}px`, top: `${branch.y}px`, width: `${CONDITION_WIDTH}px`, height: `${CONDITION_HEIGHT}px` }"
            role="button"
            tabindex="0"
            :title="`${branch.kindLabel}：${branch.caption}`"
            @click.stop="selectEdge(branch.edge!.id)"
            @contextmenu="openEdgeMenu($event, branch.edge!)"
            @keydown.enter.prevent="selectEdge(branch.edge!.id)"
            @keydown.space.prevent="selectEdge(branch.edge!.id)"
          >
            <span class="condition-type">{{ branch.kindLabel }}</span>
            <strong :class="{ warning: branch.caption === '请设置关键词' }">{{ branch.caption }}</strong>
            <button
              v-if="branch.edge.id === selectedEdgeId"
              type="button"
              class="condition-delete"
              title="只删除此条件分支，保留下游节点"
              @click.stop="emit('delete-edge', branch.edge!.id)"
            >×</button>
            <button
              v-if="branch.edge.id === selectedEdgeId"
              type="button"
              class="condition-add"
              title="新建并设置该条件的下一节点"
              @click.stop="emit('add-target', branch.edge!.id)"
            >+</button>
          </div>
          <div
            v-else
            class="condition-card launch-card"
            :style="{ left: `${branch.x}px`, top: `${branch.y}px`, width: `${CONDITION_WIDTH}px`, height: `${CONDITION_HEIGHT}px` }"
            @click.stop="selectNode(branch.from)"
          >
            <span class="condition-type">入口</span>
            <strong>启动后进入</strong>
          </div>

          <div
            v-if="branch.reference"
            class="node-reference"
            :class="{ missing: branch.reference.missing }"
            :style="{
              left: `${branch.reference.x}px`, top: `${branch.reference.y}px`,
              width: `${REFERENCE_WIDTH}px`, height: `${REFERENCE_HEIGHT}px`,
            }"
            :title="branch.reference.detail"
            @click.stop="branch.edge && selectEdge(branch.edge.id)"
          >
            <span>{{ branch.reference.title }}</span>
          </div>
        </template>
      </div>
    </div>

    <div class="canvas-minimap canvas-control" @pointerdown.stop>
      <svg
        ref="miniSvg"
        viewBox="0 0 200 116"
        role="img"
        aria-label="话术树小地图，点击或拖动可移动画布"
        @pointerdown="startMiniDrag"
        @pointermove="moveMiniDrag"
        @pointerup="endMiniDrag"
        @pointercancel="endMiniDrag"
      >
        <g :transform="`translate(${miniMap.offsetX} ${miniMap.offsetY}) scale(${miniMap.scale})`">
          <path
            v-for="connector in layout.connectors"
            :key="`mini-${connector.key}`"
            :d="connector.path"
            class="mini-line"
          />
          <rect
            v-for="item in layout.nodes"
            :key="`mini-node-${item.node.id}`"
            :x="item.cardX" :y="item.cardY" :width="NODE_WIDTH" :height="NODE_HEIGHT" rx="5"
            class="mini-node"
          />
          <rect
            v-for="branch in layout.branches"
            :key="`mini-edge-${branch.key}`"
            :x="branch.x" :y="branch.y" :width="CONDITION_WIDTH" :height="CONDITION_HEIGHT" rx="4"
            class="mini-edge"
          />
        </g>
        <rect
          class="mini-viewport"
          :x="miniMap.view.x" :y="miniMap.view.y"
          :width="miniMap.view.width" :height="miniMap.view.height"
        />
      </svg>
      <div class="minimap-toolbar">
        <button type="button" title="缩小" @click="zoomBy(0.87)">−</button>
        <span>{{ Math.round(transform.scale * 100) }}%</span>
        <button type="button" title="放大" @click="zoomBy(1.15)">＋</button>
        <i />
        <button type="button" title="恢复 100% 并定位入口" @click="resetView">1:1</button>
        <button type="button" title="展开全部下游" @click="expandAll">展开</button>
        <button type="button" title="适应画布" @click="fitView">适应</button>
      </div>
    </div>

    <div class="canvas-hint">
      <span>空白处拖动平移</span><i />
      <span>Ctrl + 滚轮缩放</span><i />
      <span>右键节点切换类型</span>
    </div>

    <div v-if="contextMenu" class="context-menu" :style="{ left: `${contextMenu.x}px`, top: `${contextMenu.y}px` }" @pointerdown.stop>
      <template v-if="contextMenu.type === 'node'">
        <button type="button" @click="menuNodeAction('add')">＋ 添加下一节点</button>
        <button type="button" @click="menuNodeAction('existing')">连接到已有节点…</button>
        <button type="button" @click="menuNodeAction('entry')">设为分区入口</button>
        <div class="menu-separator" />
        <div class="menu-label">转换为</div>
        <button
          v-for="option in nodeKindMenu" :key="option.value" type="button"
          :class="{ active: nodesById.get(contextMenu.id)?.kind === option.value }"
          @click="menuNodeKind(option.value)"
        >{{ option.label }}</button>
        <div class="menu-separator" />
        <button type="button" class="danger" @click="menuNodeAction('delete')">删除节点</button>
      </template>
      <template v-else>
        <div class="menu-label">条件类型</div>
        <button
          v-for="option in edgeKindMenu" :key="option.value" type="button"
          :class="{ active: (subAgent.edges || []).find((edge) => edge.id === contextMenu?.id)?.kind === option.value }"
          @click="menuEdgeKind(option.value)"
        >{{ option.label }}</button>
        <div class="menu-separator" />
        <button type="button" class="danger" @click="menuDeleteEdge">删除此条件分支</button>
      </template>
    </div>
  </div>
</template>

<style scoped>
.flow-canvas { position: absolute; inset: 0; overflow: hidden; background: #cfe2d5; }
.canvas-viewport {
  position: absolute; inset: 0; overflow: hidden; touch-action: none; cursor: grab;
  background-color: #cfe2d5;
  background-image: radial-gradient(#b3ccba 0.8px, transparent 0.8px);
  background-size: 18px 18px;
  user-select: none;
}
.canvas-viewport.panning { cursor: grabbing; }
.canvas-world { position: absolute; left: 0; top: 0; transform-origin: 0 0; }
.edge-layer { position: absolute; left: 0; top: 0; overflow: visible; pointer-events: none; }
.tree-line { fill: none; stroke: #a7b8ad; stroke-width: 1; shape-rendering: crispEdges; }
.root-label {
  position: absolute; color: #84948a; font-size: 10px; text-align: center;
  pointer-events: none; white-space: nowrap;
}

.tree-node {
  position: absolute; display: flex; align-items: center; justify-content: center;
  padding: 0 12px; color: #26352d; background: #ffffff;
  border: 1px solid #8fbda3; border-radius: 6px;
  box-shadow: 0 2px 6px rgba(24, 64, 42, 0.1); cursor: pointer; outline: none;
  transition: box-shadow 100ms ease, filter 100ms ease;
}
.tree-node:hover { filter: brightness(1.015); }
.tree-node.selected {
  border-color: #18a058;
  box-shadow: 0 0 0 2px #d9f2e4, 0 0 0 4px #18a058, 0 3px 8px rgba(24, 64, 42, 0.16);
  z-index: 4;
}
.tree-node[data-kind="normal"] { background: #ffffff; }
.tree-node[data-kind="llm"] { color: #55419b; background: #f0ebff; border-color: #b7a6e3; }
.tree-node[data-kind="expert_agent"] { color: #1d5f9e; background: #e9f3fd; border-color: #9cc3e8; }
.tree-node[data-kind="transfer"] { color: #0f6b62; background: #e6f7f4; border-color: #8fd3ca; }
.tree-node[data-kind="end"] { color: #9a4b12; background: #fff1e6; border-color: #eab78e; }
.tree-node[data-kind="launch"] { color: #53616b; background: #eef1f3; border-color: #b7c2c9; }
.node-color-bar { display: none; }
.tree-node strong {
  overflow: hidden; font-size: 12px; font-weight: 600; line-height: 40px;
  text-align: center; text-overflow: ellipsis; white-space: nowrap;
}
.entry-dot {
  position: absolute; left: 6px; top: 6px; width: 6px; height: 6px;
  border: 1px solid rgba(255,255,255,0.9); border-radius: 50%; background: #18a058;
}
.jump-count {
  position: absolute; left: -7px; top: -7px; min-width: 17px; height: 17px; padding: 0 4px;
  color: #fff; background: #f0a020; border: 1px solid #fff; border-radius: 9px;
  font-size: 9px; line-height: 15px; text-align: center;
}
.node-collapse {
  position: absolute; right: -8px; bottom: -8px; width: 16px; height: 16px; padding: 0;
  color: #fff; background: #18a058; border: 1px solid #fff; border-radius: 50%;
  box-shadow: 0 1px 3px rgba(0,0,0,0.2); font-size: 12px; line-height: 13px;
  opacity: 0; pointer-events: none;
}
.tree-node.selected .node-collapse, .tree-node:hover .node-collapse, .tree-node.collapsed .node-collapse {
  opacity: 1; pointer-events: auto;
}
.node-delete, .condition-delete {
  position: absolute; right: -8px; top: -8px; width: 16px; height: 16px; padding: 0;
  color: #fff; background: #d03050; border: 1px solid #fff; border-radius: 50%;
  box-shadow: 0 1px 3px rgba(0,0,0,0.2); font-size: 12px; line-height: 13px;
}
.node-add, .condition-add {
  position: absolute; left: 50%; bottom: -10px; width: 18px; height: 18px; margin-left: -9px;
  padding: 0; color: #18a058; background: #fff; border: 1px solid #18a058; border-radius: 50%;
  box-shadow: 0 1px 3px rgba(0,0,0,0.16); font-size: 14px; line-height: 15px;
  opacity: 0; pointer-events: none; z-index: 5;
}
.tree-node.selected .node-add, .tree-node:hover .node-add, .node-add:focus-visible,
.condition-card.selected .condition-add, .condition-add:focus-visible {
  opacity: 1; pointer-events: auto;
}
.node-add:hover, .condition-add:hover { color: #fff; background: #18a058; }

.condition-card {
  position: absolute; display: flex; align-items: center; gap: 6px;
  padding: 0 9px; overflow: hidden; color: #23466d; background: #e8f3ff;
  border: 1px solid #9cc3ec; border-radius: 4px; cursor: pointer; outline: none;
  box-shadow: 0 1px 3px rgba(24, 64, 42, 0.08);
}
.condition-card:hover { background: #d8ebff; }
.condition-card.selected {
  border-color: #2080f0;
  box-shadow: 0 0 0 2px #e3f0fd, 0 0 0 3px #2080f0;
  z-index: 3;
}
.condition-type {
  flex: 0 0 auto; padding-right: 5px; color: #315e8e; border-right: 1px solid rgba(49, 94, 142, 0.24);
  font-size: 9px; line-height: 14px; white-space: nowrap;
}
.condition-card strong {
  display: block; overflow: hidden; font-size: 10px; font-weight: 560;
  text-overflow: ellipsis; white-space: nowrap;
}
.condition-card strong.warning { color: #9a4c16; }
.condition-card.launch { background: #eef1f3; border-color: #b7c2c9; color: #53616b; }
.node-reference {
  position: absolute; display: grid; place-items: center; padding: 0 10px;
  color: #8a4d0d; background: #fff7e8; border: 1px dashed #d99a45; border-radius: 4px;
  font-size: 10px; text-align: center; cursor: pointer;
}
.node-reference span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.node-reference.missing { color: #8e3029; background: #ffebe8; border-color: #d77a70; }

.canvas-hint {
  position: absolute; left: 50%; bottom: 14px; transform: translateX(-50%);
  display: flex; align-items: center; gap: 8px; padding: 6px 10px;
  color: #64746a; background: rgba(255, 255, 255, 0.92); border: 1px solid #dfe8e1;
  border-radius: 5px; font-size: 10px; pointer-events: none; white-space: nowrap;
  box-shadow: 0 2px 8px rgba(24, 64, 42, 0.06);
}
.canvas-hint i { width: 2px; height: 2px; border-radius: 50%; background: #9aa99f; }

.canvas-minimap {
  position: absolute; left: 14px; bottom: 14px; width: 200px; overflow: hidden;
  background: rgba(255, 255, 255, 0.96); border: 1px solid #dfe8e1;
  border-radius: 6px; box-shadow: 0 5px 16px rgba(24, 64, 42, 0.1);
}
.canvas-minimap svg { display: block; width: 200px; height: 116px; cursor: crosshair; touch-action: none; }
.mini-line { fill: none; stroke: #a7b8ad; stroke-width: 1; }
.mini-node { fill: #9fd3b4; }
.mini-edge { fill: #9cc3ec; }
.mini-viewport { fill: rgba(24, 160, 88, 0.05); stroke: #18a058; stroke-width: 1; pointer-events: none; }
.minimap-toolbar { display: flex; align-items: center; height: 29px; border-top: 1px solid #e7ede9; }
.minimap-toolbar button {
  min-width: 27px; height: 28px; padding: 0 5px; color: #526158; background: transparent;
  border: 0; font-size: 11px;
}
.minimap-toolbar button:hover { background: #f0f7f3; }
.minimap-toolbar span { min-width: 38px; color: #738178; font-size: 9px; text-align: center; }
.minimap-toolbar i { width: 1px; height: 13px; margin: 0 2px; background: #e2e8e4; }

.context-menu {
  position: absolute; z-index: 30; width: 168px; max-height: calc(100% - 24px); overflow-y: auto;
  padding: 5px; color: #26332d; background: #fff; border: 1px solid #d6ddd8;
  border-radius: 6px; box-shadow: 0 10px 30px rgba(8, 18, 22, 0.2);
}
.context-menu button {
  display: block; width: 100%; height: 31px; padding: 0 9px; color: #34443c;
  background: transparent; border: 0; border-radius: 4px; font-size: 11px; text-align: left;
  white-space: nowrap;
}
.context-menu button:hover { background: #eef4ef; }
.context-menu button.active { color: #18a058; background: #e3efe7; font-weight: 600; }
.context-menu button.danger { color: #d03050; }
.menu-label { padding: 6px 9px 4px; color: #8a9690; font-size: 9px; }
.menu-separator { height: 1px; margin: 4px 5px; background: #edf0ed; }

@media (max-width: 900px) {
  .canvas-hint { display: none; }
}
@media (max-width: 620px) {
  .canvas-minimap { width: 168px; }
  .canvas-minimap svg { width: 168px; height: 98px; }
  .minimap-toolbar button { padding: 0 3px; }
}
@media (prefers-reduced-motion: reduce) {
  .tree-node, .condition-card { transition: none; }
}
</style>
