-- KuBuddy 0.6.0, fresh installation only.
CREATE TABLE `kb_backup_record` (
  `id` varchar(36) NOT NULL,
  `export_time` timestamp(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `user_id` varchar(36) DEFAULT NULL,
  `user_name` varchar(120) DEFAULT NULL,
  `sections` varchar(1000) DEFAULT NULL,
  `include_sensitive` tinyint DEFAULT '0',
  `create_time` timestamp(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `update_time` timestamp(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `resource_version` bigint DEFAULT '0',
  PRIMARY KEY (`id`),
  KEY `kb_backup_record_export_time_IDX` (`export_time`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE `kb_cluster` (
  `id` varchar(36) NOT NULL,
  `name` varchar(120) NOT NULL,
  `description` varchar(1024) DEFAULT NULL,
  `import_type` varchar(24) NOT NULL,
  `import_secret_info` text NOT NULL,
  `import_status` varchar(42) DEFAULT NULL,
  `api_server_url` varchar(512) NOT NULL,
  `api_server_skip_verify_hostname` tinyint(1) NOT NULL DEFAULT '0',
  `api_server_reverse_port` int DEFAULT NULL,
  `cache_k8s_version` varchar(1024) DEFAULT NULL,
  `cache_last_update_time` timestamp(3) NULL DEFAULT NULL,
  `cache_health_status` varchar(42) DEFAULT 'unknown',
  `cache_health_status_reason` mediumtext,
  `cache_health_status_last_check_time` timestamp(3) NULL DEFAULT '1970-01-10 00:00:00.000',
  `create_time` timestamp(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `update_time` timestamp(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `deleted` tinyint DEFAULT '0',
  `resource_version` bigint DEFAULT '0',
  `proxy_url` varchar(300) DEFAULT NULL,
  `time_zone` varchar(60) DEFAULT NULL,
  `service_node_port_range` varchar(32) DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `cluster_UN` (`name`),
  KEY `idx_kb_cluster_cache_health` (`cache_health_status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE `kb_cluster_sync_data` (
  `id` varchar(64) NOT NULL,
  `cluster_id` varchar(36) NOT NULL,
  `cluster_sync_task_id` varchar(128) NOT NULL,
  `full_sync_batch_id` varchar(36) DEFAULT NULL,
  `k8s_uid` varchar(36) NOT NULL,
  `k8s_api_group` varchar(128) NOT NULL,
  `k8s_api_version` varchar(512) NOT NULL,
  `k8s_kind` varchar(128) NOT NULL,
  `k8s_resource_name` varchar(128) NOT NULL,
  `k8s_namespace` varchar(128) DEFAULT NULL,
  `cluster_id_and_k8s_namespace` varchar(128) NOT NULL,
  `k8s_name` varchar(253) NOT NULL,
  `k8s_resource_version` varchar(48) DEFAULT NULL,
  `k8s_owner_uid_1` varchar(253) DEFAULT NULL,
  `k8s_owner_uid_2` varchar(36) DEFAULT NULL,
  `k8s_owner_uid_3` varchar(36) DEFAULT NULL,
  `k8s_object_content` mediumtext,
  `k8s_creation_timestamp` timestamp(3) NULL DEFAULT NULL,
  `column_1` varchar(253) DEFAULT NULL,
  `column_2` varchar(128) DEFAULT NULL,
  `column_3` varchar(128) DEFAULT NULL,
  `create_time` timestamp(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `delete_time` timestamp(3) NULL DEFAULT NULL,
  `health_value` tinyint DEFAULT '0' COMMENT '健康程度（0：正常，1：异常）',
  `request_cpu_milli` bigint DEFAULT NULL COMMENT 'Pod 资源请求量：CPU 毫核之和（含 initContainers 取 max 与 overhead）',
  `request_memory_byte` bigint DEFAULT NULL COMMENT 'Pod 资源请求量：内存字节之和（含 initContainers 取 max 与 overhead）',
  `k8s_resource_version_num` bigint DEFAULT NULL COMMENT 'RV 的数值副本（P14 清理谓词专用）；RV 非纯数字时为 NULL（保守保留，不当作幻影删）',
  PRIMARY KEY (`id`),
  UNIQUE KEY `kb_cluster_sync_data_k8s_uid_UN` (`k8s_uid`,`cluster_id`),
  KEY `kb_cluster_sync_data_k8s_name_IDX` (`k8s_name`) USING BTREE,
  KEY `idx_kb_cluster_sync_data_creation_time` (`k8s_creation_timestamp` DESC),
  KEY `idx_kb_cluster_sync_data_events_2` (`k8s_api_group`,`k8s_resource_name`,`cluster_id_and_k8s_namespace`,`k8s_owner_uid_1`),
  KEY `kb_cluster_sync_data_health_value_IDX` (`health_value`) USING BTREE,
  KEY `idx_kb_cluster_sync_data_list_order` (`cluster_id`,`k8s_api_group`,`k8s_resource_name`,`k8s_namespace`,`k8s_name`,`health_value`),
  KEY `idx_kb_cluster_sync_data_request` (`cluster_id`,`k8s_api_group`,`k8s_resource_name`,`column_1`,`request_cpu_milli`,`request_memory_byte`),
  KEY `idx_kb_cluster_sync_data_task_batch_rv` (`cluster_sync_task_id`,`full_sync_batch_id`,`k8s_resource_version_num`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE `kb_cluster_sync_data_deleted` (
  `id` varchar(64) NOT NULL,
  `cluster_id` varchar(36) NOT NULL,
  `cluster_sync_task_id` varchar(128) NOT NULL,
  `full_sync_batch_id` varchar(36) DEFAULT NULL,
  `k8s_uid` varchar(36) NOT NULL,
  `k8s_api_group` varchar(128) NOT NULL,
  `k8s_api_version` varchar(512) NOT NULL,
  `k8s_kind` varchar(128) NOT NULL,
  `k8s_resource_name` varchar(128) NOT NULL,
  `k8s_namespace` varchar(128) DEFAULT NULL,
  `cluster_id_and_k8s_namespace` varchar(128) NOT NULL,
  `k8s_name` varchar(253) NOT NULL,
  `k8s_resource_version` varchar(48) DEFAULT NULL,
  `k8s_owner_uid_1` varchar(253) DEFAULT NULL,
  `k8s_owner_uid_2` varchar(36) DEFAULT NULL,
  `k8s_owner_uid_3` varchar(36) DEFAULT NULL,
  `k8s_object_content` mediumtext,
  `k8s_creation_timestamp` timestamp(3) NULL DEFAULT NULL,
  `column_1` varchar(253) DEFAULT NULL,
  `column_2` varchar(128) DEFAULT NULL,
  `column_3` varchar(128) DEFAULT NULL,
  `create_time` timestamp(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `delete_time` timestamp(3) NULL DEFAULT NULL,
  `health_value` tinyint DEFAULT '0' COMMENT '健康程度（0：正常，1：异常）',
  `request_cpu_milli` bigint DEFAULT NULL COMMENT 'Pod 资源请求量：CPU 毫核之和（含 initContainers 取 max 与 overhead）',
  `request_memory_byte` bigint DEFAULT NULL COMMENT 'Pod 资源请求量：内存字节之和（含 initContainers 取 max 与 overhead）',
  `k8s_resource_version_num` bigint DEFAULT NULL COMMENT 'RV 的数值副本（与活表同形，DELETED 事件搬运时保留）',
  PRIMARY KEY (`id`),
  UNIQUE KEY `kb_cluster_sync_data_k8s_uid_UN` (`k8s_uid`,`cluster_id`),
  KEY `kb_cluster_sync_data_cluster_id_IDX` (`cluster_id`),
  KEY `kb_cluster_sync_data_k8s_xxx_IDX` (`k8s_uid`,`k8s_api_version`,`k8s_kind`),
  KEY `kb_cluster_sync_data_k8s_name_IDX` (`k8s_name`) USING BTREE,
  KEY `idx_kb_cluster_sync_data_creation_time` (`k8s_creation_timestamp` DESC),
  KEY `idx_kb_cluster_sync_data_task_id` (`cluster_sync_task_id`),
  KEY `idx_kb_cluster_sync_data_namespace` (`cluster_id_and_k8s_namespace`),
  KEY `idx_kb_cluster_sync_data_events_2` (`k8s_api_group`,`k8s_resource_name`,`cluster_id_and_k8s_namespace`,`k8s_owner_uid_1`),
  KEY `idx_kb_cluster_sync_data_delete_time` (`delete_time`),
  KEY `kb_cluster_sync_data_deleted_health_value_IDX` (`health_value`) USING BTREE,
  KEY `idx_kb_cluster_sync_data_list_order_deleted` (`cluster_id`,`k8s_api_group`,`k8s_resource_name`,`k8s_namespace`,`k8s_name`,`health_value`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE `kb_cluster_sync_task` (
  `id` varchar(128) NOT NULL,
  `cluster_id` varchar(36) NOT NULL,
  `k8s_api_group` varchar(128) NOT NULL,
  `k8s_api_version` varchar(512) NOT NULL,
  `k8s_kind` varchar(128) NOT NULL,
  `k8s_resource_name` varchar(128) NOT NULL,
  `k8s_resource_version` varchar(128) DEFAULT NULL,
  `object_count` bigint DEFAULT '0',
  `full_sync_status` varchar(36) NOT NULL,
  `full_sync_start_time` timestamp(3) NULL DEFAULT '1970-01-10 00:00:00.000',
  `full_sync_end_time` timestamp(3) NULL DEFAULT '1970-01-10 00:00:00.000',
  `incremental_sync_status` varchar(36) DEFAULT NULL,
  `incremental_sync_start_time` timestamp(3) NULL DEFAULT '1970-01-10 00:00:00.000',
  `incremental_sync_end_time` timestamp(3) NULL DEFAULT '1970-01-10 00:00:00.000',
  `incremental_sync_cycle_count` bigint DEFAULT '0',
  `create_time` timestamp(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `resource_version` bigint DEFAULT '0',
  `incremental_sync_owner` varchar(128) DEFAULT NULL,
  `incremental_resume_attempts` int DEFAULT '0',
  `sync_degraded` tinyint DEFAULT '0',
  `sync_degraded_since` timestamp(3) NULL DEFAULT NULL,
  `sync_degraded_reason` varchar(64) DEFAULT NULL,
  `sync_degraded_evidence` mediumtext,
  PRIMARY KEY (`id`),
  UNIQUE KEY `kb_cluster_sync_task_UN` (`cluster_id`,`k8s_api_version`,`k8s_resource_name`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE `kb_cluster_sync_task_log` (
  `id` varchar(36) NOT NULL,
  `cluster_sync_task_id` varchar(128) NOT NULL,
  `sync_type` varchar(36) NOT NULL,
  `request_url` varchar(512) DEFAULT NULL,
  `response_code` int DEFAULT NULL,
  `response` text,
  `exception_message` text,
  `exception_stack` text,
  `create_time` timestamp(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  KEY `kb_cluster_sync_task_log_task_id_IDX` (`cluster_sync_task_id`),
  KEY `kb_cluster_sync_task_log_task_ctime_id_IDX` (`cluster_sync_task_id`,`create_time`,`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE `kb_helm_chart_repo` (
  `id` varchar(36) NOT NULL,
  `name` varchar(128) NOT NULL,
  `url` varchar(512) NOT NULL,
  `username` varchar(128) DEFAULT NULL,
  `password` varchar(256) DEFAULT NULL,
  `insecure_skip_tls_verify` tinyint DEFAULT '0',
  `pass_credentials_all` tinyint DEFAULT '0',
  `status` varchar(36) DEFAULT 'pending',
  `last_update_time` timestamp(3) NULL DEFAULT CURRENT_TIMESTAMP(3),
  `last_error` text,
  `chart_count` int DEFAULT '0',
  `create_time` timestamp(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `resource_version` bigint DEFAULT '0',
  PRIMARY KEY (`id`),
  UNIQUE KEY `kb_helm_chart_repo_UN` (`name`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE `kb_instance_runtime` (
  `id` varchar(36) NOT NULL,
  `owner_id` varchar(64) NOT NULL,
  `owner_host` varchar(256) NOT NULL,
  `started_at` timestamp(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `heartbeat_at` timestamp(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `create_time` timestamp(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `update_time` timestamp(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `resource_version` bigint DEFAULT '0',
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE `kb_jwt_blacklist` (
  `jti` varchar(36) NOT NULL,
  `user_id` varchar(36) NOT NULL,
  `expires_at` timestamp NOT NULL,
  `created_at` timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`jti`),
  KEY `kb_jwt_blacklist_user_id_IDX` (`user_id`),
  KEY `kb_jwt_blacklist_expires_at_IDX` (`expires_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE `kb_license` (
  `id` varchar(36) NOT NULL,
  `name` varchar(128) NOT NULL,
  `content` text NOT NULL,
  `sign_data` text NOT NULL,
  `valid_until` date NOT NULL,
  `create_time` timestamp(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `update_time` timestamp(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `resource_version` bigint DEFAULT '0',
  PRIMARY KEY (`id`),
  UNIQUE KEY `kb_license_name_UN` (`name`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE `kb_mcp_change_plan` (
  `id` varchar(36) NOT NULL,
  `user_id` varchar(36) NOT NULL,
  `agent_session_id` varchar(64) DEFAULT NULL,
  `client_name` varchar(64) DEFAULT NULL,
  `description` varchar(512) NOT NULL DEFAULT '',
  `status` varchar(32) NOT NULL,
  `danger_level` varchar(16) DEFAULT NULL,
  `approval_token` varchar(64) DEFAULT NULL,
  `approver_user_id` varchar(36) DEFAULT NULL,
  `approved_at` timestamp(3) NULL DEFAULT '1970-01-10 00:00:00.000',
  `apply_started_at` timestamp(3) NULL DEFAULT '1970-01-10 00:00:00.000',
  `apply_finished_at` timestamp(3) NULL DEFAULT '1970-01-10 00:00:00.000',
  `current_step_id` varchar(64) DEFAULT NULL,
  `create_time` timestamp(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `expires_at` timestamp(3) NULL DEFAULT '1970-01-10 00:00:00.000',
  `resource_version` bigint DEFAULT '0',
  `client_task_id` varchar(64) DEFAULT NULL,
  `task_title` varchar(256) DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `kb_mcp_change_plan_token_UN` (`approval_token`),
  KEY `kb_mcp_change_plan_user_status_IDX` (`user_id`,`status`),
  KEY `kb_mcp_change_plan_expires_IDX` (`expires_at`),
  KEY `kb_mcp_change_plan_user_status_ctime_IDX` (`user_id`,`status`,`create_time`),
  KEY `kb_mcp_change_plan_task_IDX` (`user_id`,`client_task_id`,`status`),
  KEY `kb_mcp_change_plan_user_ctime_id_IDX` (`user_id`,`create_time`,`id`),
  KEY `kb_mcp_change_plan_user_status_ctime_id_IDX` (`user_id`,`status`,`create_time`,`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE `kb_mcp_change_plan_step` (
  `id` varchar(64) NOT NULL,
  `plan_id` varchar(36) NOT NULL,
  `seq` int NOT NULL,
  `tool_name` varchar(64) NOT NULL,
  `description` varchar(512) NOT NULL DEFAULT '',
  `cluster_id` varchar(36) DEFAULT NULL,
  `namespace` varchar(128) DEFAULT NULL,
  `resource` varchar(256) DEFAULT NULL,
  `danger_level` varchar(16) DEFAULT NULL,
  `approved` tinyint DEFAULT '1',
  `status` varchar(32) NOT NULL,
  `args_json` mediumtext,
  `before_obj_json` mediumtext,
  `after_obj_json` mediumtext,
  `dry_run_status_code` int DEFAULT NULL,
  `dry_run_resp_body` mediumtext,
  `dry_run_unsupported` tinyint DEFAULT '0',
  `apply_status_code` int DEFAULT NULL,
  `apply_resp_body` mediumtext,
  `error_message` varchar(1024) DEFAULT NULL,
  `dry_run_at` timestamp(3) NULL DEFAULT NULL,
  `applied_at` timestamp(3) NULL DEFAULT NULL,
  `create_time` timestamp(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  KEY `kb_mcp_change_plan_step_plan_IDX` (`plan_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE `kb_mcp_event_cursor` (
  `user_id` varchar(36) NOT NULL,
  `touched_at` timestamp(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`user_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE `kb_mcp_plan_event` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `event_id` varchar(40) NOT NULL,
  `user_id` varchar(36) NOT NULL,
  `plan_id` varchar(36) NOT NULL,
  `client_task_id` varchar(64) DEFAULT NULL,
  `plan_seq` bigint DEFAULT '0',
  `event` varchar(32) NOT NULL,
  `status` varchar(32) NOT NULL,
  `payload` mediumtext,
  `create_time` timestamp(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  UNIQUE KEY `kb_mcp_plan_event_event_UN` (`event_id`),
  KEY `kb_mcp_plan_event_user_IDX` (`user_id`,`id`),
  KEY `kb_mcp_plan_event_user_task_IDX` (`user_id`,`client_task_id`,`id`),
  KEY `kb_mcp_plan_event_create_time_IDX` (`create_time`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE `kb_system_config` (
  `id` varchar(36) NOT NULL,
  `name` varchar(128) NOT NULL,
  `value` text NOT NULL,
  `is_current` tinyint NOT NULL,
  `is_inject` tinyint NOT NULL,
  `target_type` varchar(64) NOT NULL,
  `target_service` varchar(128) NOT NULL,
  `create_time` timestamp(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `update_time` timestamp(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `resource_version` bigint DEFAULT '0',
  PRIMARY KEY (`id`),
  KEY `kb_system_config_name_IDX` (`name`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE `kb_u_group` (
  `id` varchar(36) NOT NULL,
  `name` varchar(120) NOT NULL,
  `description` varchar(500) NOT NULL,
  `status` varchar(30) NOT NULL,
  `create_time` timestamp(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `update_time` timestamp(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `resource_version` bigint DEFAULT '0',
  `deleted` tinyint DEFAULT '0',
  PRIMARY KEY (`id`),
  UNIQUE KEY `kb_u_group_name_UN` (`name`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE `kb_u_group_role` (
  `id` varchar(36) NOT NULL,
  `kb_group_id` varchar(36) NOT NULL,
  `kb_role_id` varchar(36) NOT NULL,
  `scope_cluster` varchar(36) NOT NULL DEFAULT '',
  `scope_namespace` varchar(256) NOT NULL DEFAULT '',
  `create_time` timestamp(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `resource_version` bigint DEFAULT '0',
  `deleted` tinyint DEFAULT '0',
  PRIMARY KEY (`id`),
  UNIQUE KEY `kb_u_group_role_UN` (`kb_role_id`,`kb_group_id`,`scope_cluster`,`scope_namespace`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE `kb_u_key_secret` (
  `id` varchar(36) NOT NULL,
  `kb_user_id` varchar(36) NOT NULL,
  `user_source` varchar(42) NOT NULL,
  `secret` varchar(128) NOT NULL,
  `description` text NOT NULL,
  `status` varchar(30) NOT NULL,
  `expiry_date` date DEFAULT NULL,
  `create_time` timestamp(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `update_time` timestamp(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `resource_version` bigint DEFAULT '0',
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE `kb_u_oidc_session` (
  `id` varchar(36) NOT NULL,
  `user_id` varchar(36) NOT NULL,
  `idp_id_token` text,
  `idp_refresh_token` text,
  `idp_access_token` text,
  `idp_id_token_expires_at` timestamp(3) NULL DEFAULT NULL,
  `idp_refresh_expires_at` timestamp(3) NULL DEFAULT NULL,
  `created_at` timestamp(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `last_refresh_at` timestamp(3) NULL DEFAULT NULL,
  `refresh_lock_until` timestamp(3) NULL DEFAULT NULL,
  `idp_sub` varchar(255) DEFAULT NULL,
  `idp_sid` varchar(255) DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `kb_u_oidc_session_user_IDX` (`user_id`),
  KEY `kb_u_oidc_session_sub_IDX` (`idp_sub`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE `kb_u_role` (
  `id` varchar(36) NOT NULL,
  `name` varchar(120) NOT NULL,
  `description` varchar(500) NOT NULL,
  `scope_type` varchar(20) NOT NULL,
  `role_rules` text NOT NULL,
  `create_time` timestamp(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `update_time` timestamp(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `resource_version` bigint DEFAULT '0',
  `deleted` tinyint DEFAULT '0',
  PRIMARY KEY (`id`),
  UNIQUE KEY `kb_u_role_UN` (`name`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE `kb_u_user` (
  `id` varchar(36) NOT NULL,
  `username` varchar(120) DEFAULT NULL,
  `full_name` varchar(120) DEFAULT NULL,
  `email` varchar(180) DEFAULT NULL,
  `source` varchar(20) NOT NULL DEFAULT 'dao',
  `password` varchar(120) DEFAULT NULL,
  `status` varchar(30) NOT NULL,
  `password_expiry_date` date DEFAULT NULL,
  `password_try_count` int DEFAULT '0',
  `password_try_time` timestamp(3) NULL DEFAULT NULL,
  `user_expiry_date` date DEFAULT NULL,
  `last_login_token_id` varchar(36) DEFAULT NULL,
  `last_login_time` timestamp(3) NULL DEFAULT '1970-01-10 00:00:00.000',
  `last_login_ip` varchar(60) DEFAULT NULL,
  `create_time` timestamp(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `update_time` timestamp(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `mfa_secret` varchar(255) DEFAULT NULL,
  `mfa_bound_at` timestamp(3) NULL DEFAULT NULL,
  `mfa_recovery_codes` text,
  `mfa_emergency_codes` text,
  `resource_version` bigint DEFAULT '0',
  `deleted` tinyint DEFAULT '0',
  `password_modify_history` text,
  `password_lock_time` timestamp(3) NULL DEFAULT NULL,
  `password_lock_count` int DEFAULT NULL,
  `terminal_theme` varchar(5000) DEFAULT NULL,
  `backup_reminder_muted_until` timestamp(3) NULL DEFAULT NULL,
  `sync_degraded_todo_muted_until` timestamp(3) NULL DEFAULT NULL,
  `sync_failed_todo_muted_until` timestamp(3) NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `kb_u_username_UN` (`source`,`username`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE `kb_u_user_group` (
  `id` varchar(36) NOT NULL,
  `kb_user_id` varchar(36) NOT NULL,
  `kb_user_source` varchar(36) NOT NULL DEFAULT 'dao',
  `kb_group_id` varchar(36) NOT NULL,
  `status` varchar(30) NOT NULL,
  `expiry_date` date DEFAULT NULL,
  `create_time` timestamp(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `update_time` timestamp(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `resource_version` bigint DEFAULT '0',
  `deleted` tinyint DEFAULT '0',
  PRIMARY KEY (`id`),
  UNIQUE KEY `kb_u_user_group_UN` (`kb_user_id`,`kb_group_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
