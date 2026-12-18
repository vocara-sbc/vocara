-- 智能机器人融合增量迁移（MySQL 8.0+）
-- 日期：2026-12-14
--
-- 重要：
-- 1. 本脚本不删除、不重建任何现有业务表，禁止在现有库重跑 001_init_schema.sql。
-- 2. 新建表使用 IF NOT EXISTS；最后的 tb_inbound_route ALTER 是一次性变更。
--    若 admin 的 mysql.auto_migrate=true 已由新版程序添加这些列，
--    请跳过对应 ALTER 小节，不要重复执行。
-- 3. 本阶段不改分区表 tb_call_record；人机统一 CDR 扩列在事件接入阶段单独评审。

CREATE TABLE IF NOT EXISTS `tb_robot` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `tenant_id` bigint unsigned NOT NULL DEFAULT 0 COMMENT '租户ID',
  `robot_code` varchar(50) NOT NULL COMMENT '机器人编码',
  `robot_name` varchar(100) NOT NULL COMMENT '机器人名称',
  `flow_id` varchar(64) NOT NULL COMMENT '话术流程ID',
  `flow_version_id` bigint unsigned NOT NULL DEFAULT 0 COMMENT '生效发布版本ID',
  `flow_version` varchar(32) NOT NULL COMMENT '生效版本号',
  `default_queue_id` bigint unsigned NOT NULL DEFAULT 0 COMMENT '默认人工队列ID',
  `default_skill_group_id` bigint unsigned NOT NULL DEFAULT 0 COMMENT '默认人工技能组ID',
  `handoff_timeout_sec` int NOT NULL DEFAULT 60 COMMENT '转人工排队超时秒数',
  `no_agent_action` varchar(20) NOT NULL DEFAULT 'hangup' COMMENT '无人接听策略: hangup/extension/queue',
  `no_agent_target` varchar(100) NOT NULL DEFAULT '' COMMENT '无人接听备用目标',
  `status` tinyint NOT NULL DEFAULT 1 COMMENT '1-启用 0-停用',
  `remark` varchar(500) NOT NULL DEFAULT '' COMMENT '备注',
  `created_at` datetime(3) DEFAULT NULL,
  `updated_at` datetime(3) DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_tenant_business_code` (`tenant_id`,`robot_code`),
  KEY `idx_tb_robot_tenant_id` (`tenant_id`),
  KEY `idx_tb_robot_flow_id` (`flow_id`),
  KEY `idx_tb_robot_default_queue_id` (`default_queue_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='话术机器人';

CREATE TABLE IF NOT EXISTS `tb_robot_flow` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `tenant_id` bigint unsigned NOT NULL DEFAULT 0,
  `flow_id` varchar(64) NOT NULL COMMENT '对外流程ID',
  `flow_name` varchar(128) NOT NULL,
  `status` varchar(20) NOT NULL DEFAULT 'DRAFT',
  `current_version` varchar(32) NOT NULL DEFAULT '' COMMENT '当前发布版本号',
  `current_version_id` bigint unsigned NOT NULL DEFAULT 0,
  `remark` varchar(500) NOT NULL DEFAULT '',
  `deleted_at` datetime(3) DEFAULT NULL,
  `created_at` datetime(3) DEFAULT NULL,
  `updated_at` datetime(3) DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_tenant_business_code` (`tenant_id`,`flow_id`),
  KEY `idx_tb_robot_flow_tenant_id` (`tenant_id`),
  KEY `idx_tb_robot_flow_deleted_at` (`deleted_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='话术流程';

CREATE TABLE IF NOT EXISTS `tb_robot_flow_draft` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `tenant_id` bigint unsigned NOT NULL DEFAULT 0,
  `flow_id` varchar(64) NOT NULL,
  `flow_name` varchar(128) NOT NULL,
  `graph_json` longtext NOT NULL COMMENT '当前草稿 Document JSON',
  `revision` bigint unsigned NOT NULL DEFAULT 1,
  `created_at` datetime(3) DEFAULT NULL,
  `updated_at` datetime(3) DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_tenant_flow_draft` (`tenant_id`,`flow_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='话术流程草稿';

CREATE TABLE IF NOT EXISTS `tb_robot_flow_version` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `tenant_id` bigint unsigned NOT NULL DEFAULT 0,
  `flow_id` varchar(64) NOT NULL,
  `version_no` varchar(32) NOT NULL COMMENT '展示版本号 v1/v2',
  `version_number` int unsigned NOT NULL,
  `flow_name` varchar(128) NOT NULL,
  `graph_json` longtext NOT NULL COMMENT '不可变发布快照',
  `graph_md5` char(32) NOT NULL,
  `published_by` bigint unsigned NOT NULL DEFAULT 0,
  `published_name` varchar(64) NOT NULL DEFAULT '',
  `published_at` datetime(3) NOT NULL,
  `created_at` datetime(3) DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_tenant_flow_version_no` (`tenant_id`,`flow_id`,`version_no`),
  UNIQUE KEY `uk_tenant_flow_version_number` (`tenant_id`,`flow_id`,`version_number`),
  KEY `idx_tb_robot_flow_version_tenant_id` (`tenant_id`),
  KEY `idx_tb_robot_flow_version_flow_id` (`flow_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='话术流程不可变版本';

CREATE TABLE IF NOT EXISTS `tb_outbound_task` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `tenant_id` bigint unsigned NOT NULL DEFAULT 0,
  `task_name` varchar(128) NOT NULL,
  `task_code` varchar(50) NOT NULL,
  `status` varchar(20) NOT NULL DEFAULT 'CREATED' COMMENT 'CREATED/RUNNING/PAUSED/STOPPING/STOPPED/FINISHED/EXPIRED/EXCEPTION',
  `robot_id` bigint unsigned NOT NULL,
  `flow_id` varchar(64) NOT NULL,
  `flow_version` varchar(32) NOT NULL COMMENT '任务冻结的流程版本',
  `line_id` bigint unsigned NOT NULL DEFAULT 0 COMMENT 'vocara tb_line.id，不是 robot 旧线路表',
  `caller_number` varchar(30) NOT NULL DEFAULT '',
  `concurrency` int NOT NULL DEFAULT 1,
  `pacing` int NOT NULL DEFAULT 0 COMMENT '每分钟呼叫节奏，0-不限',
  `max_attempts` int NOT NULL DEFAULT 1,
  `retry_interval_sec` int NOT NULL DEFAULT 300,
  `work_time_config` text,
  `scheduled_start_at` datetime(3) DEFAULT NULL,
  `expire_at` datetime(3) DEFAULT NULL,
  `started_at` datetime(3) DEFAULT NULL,
  `stopped_at` datetime(3) DEFAULT NULL,
  `finished_at` datetime(3) DEFAULT NULL,
  `contact_count` bigint NOT NULL DEFAULT 0,
  `called_count` bigint NOT NULL DEFAULT 0,
  `answered_count` bigint NOT NULL DEFAULT 0,
  `handoff_count` bigint NOT NULL DEFAULT 0,
  `error_message` varchar(500) NOT NULL DEFAULT '',
  `version` bigint unsigned NOT NULL DEFAULT 0 COMMENT '状态乐观锁',
  `remark` varchar(500) NOT NULL DEFAULT '',
  `created_at` datetime(3) DEFAULT NULL,
  `updated_at` datetime(3) DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_tenant_business_code` (`tenant_id`,`task_code`),
  KEY `idx_tb_outbound_task_tenant_id` (`tenant_id`),
  KEY `idx_tb_outbound_task_status` (`status`),
  KEY `idx_tb_outbound_task_robot_id` (`robot_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='外呼任务';

CREATE TABLE IF NOT EXISTS `tb_outbound_contact` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `tenant_id` bigint unsigned NOT NULL DEFAULT 0,
  `task_id` bigint unsigned NOT NULL,
  `customer_id` bigint unsigned NOT NULL DEFAULT 0,
  `phone` varchar(30) NOT NULL,
  `variables_json` text,
  `status` varchar(20) NOT NULL DEFAULT 'PENDING',
  `attempt_count` int NOT NULL DEFAULT 0,
  `next_attempt_at` datetime(3) DEFAULT NULL,
  `last_attempt_at` datetime(3) DEFAULT NULL,
  `last_call_id` varchar(64) NOT NULL DEFAULT '',
  `last_result_code` varchar(50) NOT NULL DEFAULT '',
  `created_at` datetime(3) DEFAULT NULL,
  `updated_at` datetime(3) DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_task_contact_phone` (`task_id`,`phone`),
  KEY `idx_tb_outbound_contact_tenant_id` (`tenant_id`),
  KEY `idx_tb_outbound_contact_task_id` (`task_id`),
  KEY `idx_outbound_contact_due` (`status`,`next_attempt_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='外呼联系人';

CREATE TABLE IF NOT EXISTS `tb_outbound_attempt` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `tenant_id` bigint unsigned NOT NULL DEFAULT 0,
  `task_id` bigint unsigned NOT NULL,
  `contact_id` bigint unsigned NOT NULL,
  `attempt_no` int NOT NULL,
  `call_id` varchar(64) NOT NULL DEFAULT '',
  `robot_id` bigint unsigned NOT NULL,
  `flow_id` varchar(64) NOT NULL,
  `flow_version` varchar(32) NOT NULL,
  `line_id` bigint unsigned NOT NULL DEFAULT 0,
  `status` varchar(20) NOT NULL DEFAULT 'CREATED',
  `result_code` varchar(50) NOT NULL DEFAULT '',
  `hangup_cause` varchar(100) NOT NULL DEFAULT '',
  `originate_at` datetime(3) DEFAULT NULL,
  `ring_at` datetime(3) DEFAULT NULL,
  `answer_at` datetime(3) DEFAULT NULL,
  `end_at` datetime(3) DEFAULT NULL,
  `created_at` datetime(3) DEFAULT NULL,
  `updated_at` datetime(3) DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_task_contact_attempt` (`task_id`,`contact_id`,`attempt_no`),
  KEY `idx_tb_outbound_attempt_tenant_id` (`tenant_id`),
  KEY `idx_tb_outbound_attempt_task_id` (`task_id`),
  KEY `idx_tb_outbound_attempt_call_id` (`call_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='外呼尝试；调度阶段使用';

-- 仅在确认新版 GORM AutoMigrate 尚未添加字段时执行本节。
ALTER TABLE `tb_inbound_route`
  ADD COLUMN `target_type` tinyint NOT NULL DEFAULT 1 COMMENT '1-人工队列 2-话术机器人' AFTER `skill_group_id`,
  ADD COLUMN `robot_id` bigint unsigned NOT NULL DEFAULT 0 COMMENT '话术机器人ID' AFTER `target_type`,
  ADD KEY `idx_tb_inbound_route_target_type` (`target_type`),
  ADD KEY `idx_tb_inbound_route_robot_id` (`robot_id`);

-- 4. 人机统一 CDR 所需的 tb_call_record 扩列留到通话事件接入阶段。
--    该表按时间分区，加列、索引、回填和发布窗口必须单独评审；本期不修改它。
