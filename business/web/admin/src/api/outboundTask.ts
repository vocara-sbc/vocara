import { request } from '@/utils/request'
import type { PageData } from '@/types/common'

export interface OutboundTask {
  id: number
  task_name: string
  task_code: string
  status: string
  robot_id: number
  robot_name?: string
  robot_code?: string
  flow_id?: string
  flow_version?: string
  line_id?: number
  caller_number?: string
  concurrency?: number
  // 具体调度语义由后端定义，前端只保留并在编辑时透传
  pacing?: string | number
  max_attempts?: number
  retry_interval_sec?: number
  remark?: string
  contact_count?: number
  called_count?: number
  answered_count?: number
  created_at?: string
  updated_at?: string
}

// 联系人字段以后端列表返回为准；这里保留索引签名以兼容第一阶段字段差异
export interface OutboundContact {
  id: number
  task_id?: number
  phone?: string
  phone_number?: string
  mobile?: string
  number?: string
  status?: string
  attempt_count?: number
  called_count?: number
  last_attempt_at?: string
  next_attempt_at?: string
  next_call_at?: string
  created_at?: string
  updated_at?: string
  [key: string]: unknown
}

export interface OutboundTaskPageQuery {
  page?: number
  page_size?: number
  keyword?: string
  status?: string
}

export interface ContactPageQuery {
  page?: number
  page_size?: number
  keyword?: string
  status?: string
}

export interface ContactImportResult {
  total: number
  inserted: number
  duplicates: number
  invalid: number
  invalid_samples?: string[]
}

export function getOutboundTaskPage(params: OutboundTaskPageQuery) {
  return request<PageData<OutboundTask>>({
    url: '/v1/admin/outbound-tasks/page',
    method: 'get',
    params,
  })
}

export function getOutboundTaskDetail(id: number) {
  return request<OutboundTask>({
    url: `/v1/admin/outbound-tasks/${id}`,
    method: 'get',
  })
}

export function createOutboundTask(data: Partial<OutboundTask>) {
  return request({
    url: '/v1/admin/outbound-tasks/save',
    method: 'post',
    data,
  })
}

export function updateOutboundTask(data: Partial<OutboundTask>) {
  return request({
    url: '/v1/admin/outbound-tasks/update',
    method: 'post',
    data,
  })
}

export function deleteOutboundTask(id: number) {
  return request({
    url: `/v1/admin/outbound-tasks/${id}`,
    method: 'delete',
  })
}

export function importOutboundContacts(id: number, numbers: string) {
  return request<ContactImportResult>({
    url: `/v1/admin/outbound-tasks/${id}/contacts/import`,
    method: 'post',
    data: { numbers },
  })
}

export function getOutboundContactPage(id: number, params: ContactPageQuery) {
  return request<PageData<OutboundContact>>({
    url: `/v1/admin/outbound-tasks/${id}/contacts/page`,
    method: 'get',
    params,
  })
}
