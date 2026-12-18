import { request } from '@/utils/request'
import type { PageData } from '@/types/common'

// 话术流程使用 camelCase，图结构与 robot 已验证的 Document/subAgents/nodes/edges 保持一致
export interface Flow {
  id: number
  flowId: string
  flowName: string
  status: string
  currentVersion?: string
  currentVersionId?: number
  createdAt?: string
  updatedAt?: string
}

export interface FlowSentence {
  type: number
  text?: string
  [key: string]: unknown
}

export interface FlowNode {
  id: string
  name: string
  kind: string
  description?: string
  targetNodeId?: string
  sentences?: FlowSentence[]
  promptTemplate?: string
  targetSubAgentId?: string
  transferTarget?: string
  /** 旧数据中的画布坐标；自动竖向树布局不使用它。 */
  position?: { x: number; y: number }
  [key: string]: unknown
}

export interface FlowEdge {
  id: string
  name?: string
  kind: string
  from: string
  to: string
  intents?: string[]
  contains?: boolean
  threshold?: number
  fromSubAgentId?: string
  [key: string]: unknown
}

export interface FlowSubAgent {
  id: string
  name: string
  entryNodeId: string
  nodes: FlowNode[]
  edges: FlowEdge[]
  globalEdges?: FlowEdge[]
  [key: string]: unknown
}

export interface FlowGlobalHandoff {
  enabled: boolean
  keywords: string[]
  /** 已确认的 ASR 误识别整句；与归一化后的识别文本精确匹配。 */
  aliases?: string[]
  targetSubAgentId: string
  targetNodeId: string
}

export interface FlowGraphDocument {
  flowId: string
  version: string
  entrySubAgentId: string
  globalHandoff?: FlowGlobalHandoff
  subAgents: FlowSubAgent[]
  [key: string]: unknown
}

export interface FlowDetail {
  flow: Flow
  graph: FlowGraphDocument
}

export interface FlowVersion {
  id: number
  flowId: string
  versionNo: string
  md5: string
  publishedAt?: string
  createdAt?: string
}

export interface FlowVersionDetail {
  version: FlowVersion
  graph: FlowGraphDocument
}

export interface PhonePreviewStartRequest {
  graph: FlowGraphDocument
  endpointType: 'extension' | 'gateway'
  callee: string
  caller?: string
  gateway?: string
  timeoutSec?: number
}

export interface PhonePreviewSession {
  callId: string
  previewFlowId: string
  state: string
  callee?: string
  endpointType?: string
}

export interface PhonePreviewStatus {
  callId: string
  previewFlowId: string
  state: string
  hangupCause?: string
  callee?: string
  graphReleased?: boolean
  cleanupWarning?: string
}

export interface PhonePreviewHangupResult {
  callId: string
  state: string
  graphReleased?: boolean
  cleanupWarning?: string
}

export interface FlowPageQuery {
  page?: number
  page_size?: number
  keyword?: string
  status?: string
}

export function getRobotFlowPage(params: FlowPageQuery) {
  return request<PageData<Flow>>({
    url: '/v1/admin/robot-flows/page',
    method: 'get',
    params,
  })
}

export function getRobotFlowList() {
  return request<Flow[]>({
    url: '/v1/admin/robot-flows/list',
    method: 'get',
  })
}

export function getRobotFlowDetail(flowId: string) {
  return request<FlowDetail>({
    url: `/v1/admin/robot-flows/${encodeURIComponent(flowId)}`,
    method: 'get',
  })
}

// 新建流程；兼容后端返回 FlowDetail 或 Flow
export function createRobotFlow(flowName: string) {
  return request<FlowDetail | Flow>({
    url: '/v1/admin/robot-flows/save',
    method: 'post',
    data: { flowName },
  })
}

export function saveRobotFlowDraft(flowId: string, flowName: string, graph: FlowGraphDocument) {
  return request<FlowDetail | undefined>({
    url: `/v1/admin/robot-flows/${encodeURIComponent(flowId)}/draft`,
    method: 'post',
    data: { flowName, graph },
  })
}

export function publishRobotFlow(flowId: string, flowName: string, graph: FlowGraphDocument) {
  return request<{ flow: Flow; version: FlowVersion }>({
    url: `/v1/admin/robot-flows/${encodeURIComponent(flowId)}/publish`,
    method: 'post',
    data: { flowName, graph },
  })
}

export function duplicateRobotFlow(flowId: string) {
  return request<FlowDetail>({
    url: `/v1/admin/robot-flows/${encodeURIComponent(flowId)}/duplicate`,
    method: 'post',
  })
}

export function deleteRobotFlow(flowId: string) {
  return request({
    url: `/v1/admin/robot-flows/${encodeURIComponent(flowId)}`,
    method: 'delete',
  })
}

export function getRobotFlowVersions(flowId: string) {
  return request<FlowVersion[]>({
    url: `/v1/admin/robot-flows/${encodeURIComponent(flowId)}/versions`,
    method: 'get',
  })
}

export function getRobotFlowVersionDetail(id: number) {
  return request<FlowVersionDetail>({
    url: `/v1/admin/robot-flow-versions/${id}`,
    method: 'get',
  })
}

export function startRobotFlowPhonePreview(flowId: string, data: PhonePreviewStartRequest) {
  return request<PhonePreviewSession>({
    url: `/v1/admin/robot-flows/${encodeURIComponent(flowId)}/preview`,
    method: 'post',
    data,
    timeout: 45000,
  })
}

export function getRobotFlowPhonePreview(flowId: string, callId: string) {
  return request<PhonePreviewStatus>({
    url: `/v1/admin/robot-flows/${encodeURIComponent(flowId)}/preview/${encodeURIComponent(callId)}`,
    method: 'get',
  })
}

export function hangupRobotFlowPhonePreview(flowId: string, callId: string) {
  return request<PhonePreviewHangupResult>({
    url: `/v1/admin/robot-flows/${encodeURIComponent(flowId)}/preview/${encodeURIComponent(callId)}/hangup`,
    method: 'post',
  })
}
