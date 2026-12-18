import { request } from '@/utils/request'
import type { PageData } from '@/types/common'

// 话术机器人配置（snake_case，与 vocara 后端模型一致）
export interface Robot {
  id: number
  robot_code: string
  robot_name: string
  flow_id: string
  flow_name?: string
  flow_version: string
  flow_version_id?: number
  default_queue_id?: number
  default_skill_group_id?: number
  handoff_timeout_sec: number
  no_agent_action: 'hangup' | 'queue' | 'extension' | string
  no_agent_target?: string
  status: number
  remark?: string
  created_at?: string
  updated_at?: string
}

export interface RobotPageQuery {
  page?: number
  page_size?: number
  keyword?: string
  status?: number
}

export function getRobotPage(params: RobotPageQuery) {
  return request<PageData<Robot>>({
    url: '/v1/admin/robots/page',
    method: 'get',
    params,
  })
}

// 仅返回启用状态的机器人，供呼入路由和外呼任务选择
export function getEnabledRobotList() {
  return request<Robot[]>({
    url: '/v1/admin/robots/list',
    method: 'get',
  })
}

export function getRobotDetail(id: number) {
  return request<Robot>({
    url: `/v1/admin/robots/${id}`,
    method: 'get',
  })
}

export function createRobot(data: Partial<Robot>) {
  return request({
    url: '/v1/admin/robots/save',
    method: 'post',
    data,
  })
}

export function updateRobot(data: Partial<Robot>) {
  return request({
    url: '/v1/admin/robots/update',
    method: 'post',
    data,
  })
}

export function deleteRobot(id: number) {
  return request({
    url: `/v1/admin/robots/${id}`,
    method: 'delete',
  })
}
