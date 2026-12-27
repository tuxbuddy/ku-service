-- KuBuddy 0.6.0, fresh installation only.
CREATE TABLE kb_backup_record (
    id character varying(36) NOT NULL,
    export_time timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    user_id character varying(36),
    user_name character varying(120),
    sections character varying(1000),
    include_sensitive smallint DEFAULT 0,
    create_time timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    update_time timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    resource_version bigint DEFAULT 0
);

CREATE TABLE kb_cluster (
    id character varying(36) NOT NULL,
    name character varying(120) NOT NULL,
    description character varying(1024),
    import_type character varying(24) NOT NULL,
    import_secret_info text NOT NULL,
    import_status character varying(42),
    api_server_url character varying(512) NOT NULL,
    api_server_skip_verify_hostname boolean DEFAULT false NOT NULL,
    api_server_reverse_port integer,
    cache_k8s_version character varying(1024),
    cache_last_update_time timestamp without time zone,
    cache_health_status character varying(42) DEFAULT 'unknown'::character varying,
    cache_health_status_reason text,
    cache_health_status_last_check_time timestamp without time zone DEFAULT '-infinity'::timestamp without time zone,
    create_time timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    update_time timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    deleted smallint DEFAULT 0,
    resource_version bigint DEFAULT 0,
    proxy_url character varying(300),
    time_zone character varying(60) DEFAULT NULL::character varying,
    service_node_port_range character varying(32) DEFAULT NULL::character varying
);

CREATE TABLE kb_cluster_sync_data (
    id character varying(64) NOT NULL,
    cluster_id character varying(36) NOT NULL,
    cluster_sync_task_id character varying(128) NOT NULL,
    full_sync_batch_id character varying(36),
    k8s_uid character varying(36) NOT NULL,
    k8s_api_group character varying(128) NOT NULL,
    k8s_api_version character varying(512) NOT NULL,
    k8s_kind character varying(128) NOT NULL,
    k8s_resource_name character varying(128) NOT NULL,
    k8s_namespace character varying(128),
    cluster_id_and_k8s_namespace character varying(128) NOT NULL,
    k8s_name character varying(253) NOT NULL,
    k8s_resource_version character varying(48),
    k8s_owner_uid_1 character varying(253),
    k8s_owner_uid_2 character varying(36),
    k8s_owner_uid_3 character varying(36),
    k8s_object_content text,
    k8s_creation_timestamp timestamp without time zone,
    column_1 character varying(253),
    column_2 character varying(128),
    column_3 character varying(128),
    create_time timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    delete_time timestamp without time zone,
    health_value smallint DEFAULT 0,
    request_cpu_milli bigint,
    request_memory_byte bigint,
    k8s_resource_version_num bigint
);

CREATE TABLE kb_cluster_sync_data_deleted (
    id character varying(64) NOT NULL,
    cluster_id character varying(36) NOT NULL,
    cluster_sync_task_id character varying(128) NOT NULL,
    full_sync_batch_id character varying(36) DEFAULT NULL::character varying,
    k8s_uid character varying(36) NOT NULL,
    k8s_api_group character varying(128) NOT NULL,
    k8s_api_version character varying(512) NOT NULL,
    k8s_kind character varying(128) NOT NULL,
    k8s_resource_name character varying(128) NOT NULL,
    k8s_namespace character varying(128) DEFAULT NULL::character varying,
    cluster_id_and_k8s_namespace character varying(128) NOT NULL,
    k8s_name character varying(253) NOT NULL,
    k8s_resource_version character varying(48) DEFAULT NULL::character varying,
    k8s_owner_uid_1 character varying(253) DEFAULT NULL::character varying,
    k8s_owner_uid_2 character varying(36) DEFAULT NULL::character varying,
    k8s_owner_uid_3 character varying(36) DEFAULT NULL::character varying,
    k8s_object_content text,
    k8s_creation_timestamp timestamp(3) without time zone DEFAULT NULL::timestamp without time zone,
    column_1 character varying(253) DEFAULT NULL::character varying,
    column_2 character varying(128) DEFAULT NULL::character varying,
    column_3 character varying(128) DEFAULT NULL::character varying,
    create_time timestamp(3) without time zone DEFAULT CURRENT_TIMESTAMP(3) NOT NULL,
    delete_time timestamp(3) without time zone DEFAULT NULL::timestamp without time zone,
    health_value smallint DEFAULT 0,
    request_cpu_milli bigint,
    request_memory_byte bigint,
    k8s_resource_version_num bigint
);

CREATE TABLE kb_cluster_sync_task (
    id character varying(128) NOT NULL,
    cluster_id character varying(36) NOT NULL,
    k8s_api_group character varying(128) NOT NULL,
    k8s_api_version character varying(512) NOT NULL,
    k8s_kind character varying(128) NOT NULL,
    k8s_resource_name character varying(128) NOT NULL,
    k8s_resource_version character varying(128),
    object_count bigint DEFAULT 0,
    full_sync_status character varying(36) NOT NULL,
    full_sync_start_time timestamp without time zone DEFAULT '-infinity'::timestamp without time zone,
    full_sync_end_time timestamp without time zone DEFAULT '-infinity'::timestamp without time zone,
    incremental_sync_status character varying(36),
    incremental_sync_start_time timestamp without time zone DEFAULT '-infinity'::timestamp without time zone,
    incremental_sync_end_time timestamp without time zone DEFAULT '-infinity'::timestamp without time zone,
    incremental_sync_cycle_count bigint DEFAULT 0,
    create_time timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    resource_version bigint DEFAULT 0,
    incremental_sync_owner character varying(128),
    incremental_resume_attempts integer DEFAULT 0,
    sync_degraded smallint DEFAULT 0,
    sync_degraded_since timestamp without time zone,
    sync_degraded_reason character varying(64),
    sync_degraded_evidence text
);

CREATE TABLE kb_cluster_sync_task_log (
    id character varying(36) NOT NULL,
    cluster_sync_task_id character varying(128) NOT NULL,
    sync_type character varying(36) NOT NULL,
    request_url character varying(512),
    response_code integer,
    response text,
    exception_message text,
    exception_stack text,
    create_time timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL
);

CREATE TABLE kb_helm_chart_repo (
    id character varying(36) NOT NULL,
    name character varying(128) NOT NULL,
    url character varying(512) NOT NULL,
    username character varying(128),
    password character varying(256),
    insecure_skip_tls_verify smallint DEFAULT 0,
    pass_credentials_all smallint DEFAULT 0,
    status character varying(36) DEFAULT 'pending'::character varying,
    last_update_time timestamp(3) without time zone DEFAULT CURRENT_TIMESTAMP,
    last_error text,
    chart_count integer DEFAULT 0,
    create_time timestamp(3) without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    resource_version bigint DEFAULT 0
);

CREATE TABLE kb_instance_runtime (
    id character varying(36) NOT NULL,
    owner_id character varying(64) NOT NULL,
    owner_host character varying(256) NOT NULL,
    started_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    heartbeat_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    create_time timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    update_time timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    resource_version bigint DEFAULT 0
);

CREATE TABLE kb_jwt_blacklist (
    jti character varying(36) NOT NULL,
    user_id character varying(36) NOT NULL,
    expires_at timestamp without time zone NOT NULL,
    created_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL
);

CREATE TABLE kb_license (
    id character varying(36) NOT NULL,
    name character varying(128) NOT NULL,
    content text NOT NULL,
    sign_data text NOT NULL,
    valid_until date NOT NULL,
    create_time timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    update_time timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    resource_version bigint DEFAULT 0
);

CREATE TABLE kb_mcp_change_plan (
    id character varying(36) NOT NULL,
    user_id character varying(36) NOT NULL,
    agent_session_id character varying(64),
    client_name character varying(64),
    description character varying(512) DEFAULT ''::character varying NOT NULL,
    status character varying(32) NOT NULL,
    danger_level character varying(16),
    approval_token character varying(64),
    approver_user_id character varying(36),
    approved_at timestamp without time zone DEFAULT '1970-01-10 00:00:00'::timestamp without time zone,
    apply_started_at timestamp without time zone DEFAULT '1970-01-10 00:00:00'::timestamp without time zone,
    apply_finished_at timestamp without time zone DEFAULT '1970-01-10 00:00:00'::timestamp without time zone,
    current_step_id character varying(64),
    create_time timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    expires_at timestamp without time zone DEFAULT '1970-01-10 00:00:00'::timestamp without time zone,
    resource_version bigint DEFAULT 0,
    client_task_id character varying(64),
    task_title character varying(256)
);

CREATE TABLE kb_mcp_change_plan_step (
    id character varying(64) NOT NULL,
    plan_id character varying(36) NOT NULL,
    seq integer NOT NULL,
    tool_name character varying(64) NOT NULL,
    description character varying(512) DEFAULT ''::character varying NOT NULL,
    cluster_id character varying(36),
    namespace character varying(128),
    resource character varying(256),
    danger_level character varying(16),
    approved smallint DEFAULT 1,
    status character varying(32) NOT NULL,
    args_json text,
    before_obj_json text,
    after_obj_json text,
    dry_run_status_code integer,
    dry_run_resp_body text,
    dry_run_unsupported smallint DEFAULT 0,
    apply_status_code integer,
    apply_resp_body text,
    error_message character varying(1024),
    dry_run_at timestamp without time zone,
    applied_at timestamp without time zone,
    create_time timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL
);

CREATE TABLE kb_mcp_event_cursor (
    user_id character varying(36) NOT NULL,
    touched_at timestamp(3) without time zone DEFAULT CURRENT_TIMESTAMP(3) NOT NULL
);

CREATE TABLE kb_mcp_plan_event (
    id bigint NOT NULL,
    event_id character varying(40) NOT NULL,
    user_id character varying(36) NOT NULL,
    plan_id character varying(36) NOT NULL,
    client_task_id character varying(64),
    plan_seq bigint DEFAULT 0,
    event character varying(32) NOT NULL,
    status character varying(32) NOT NULL,
    payload text,
    create_time timestamp(3) without time zone DEFAULT CURRENT_TIMESTAMP(3) NOT NULL
);

CREATE SEQUENCE kb_mcp_plan_event_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE kb_mcp_plan_event_id_seq OWNED BY kb_mcp_plan_event.id;

CREATE TABLE kb_system_config (
    id character varying(36) NOT NULL,
    name character varying(128) NOT NULL,
    value text NOT NULL,
    is_current boolean NOT NULL,
    is_inject boolean NOT NULL,
    target_type character varying(64) NOT NULL,
    target_service character varying(128) NOT NULL,
    create_time timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    update_time timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    resource_version bigint DEFAULT 0
);

CREATE TABLE kb_u_group (
    id character varying(36) NOT NULL,
    name character varying(120) NOT NULL,
    description character varying(500) NOT NULL,
    status character varying(30) NOT NULL,
    create_time timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    update_time timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    resource_version bigint DEFAULT 0,
    deleted smallint DEFAULT 0
);

CREATE TABLE kb_u_group_role (
    id character varying(36) NOT NULL,
    kb_group_id character varying(36) NOT NULL,
    kb_role_id character varying(36) NOT NULL,
    scope_cluster character varying(36) DEFAULT ''::character varying NOT NULL,
    scope_namespace character varying(256) DEFAULT ''::character varying NOT NULL,
    create_time timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    resource_version bigint DEFAULT 0,
    deleted smallint DEFAULT 0
);

CREATE TABLE kb_u_key_secret (
    id character varying(36) NOT NULL,
    kb_user_id character varying(36) NOT NULL,
    user_source character varying(42) NOT NULL,
    secret character varying(128) NOT NULL,
    description text NOT NULL,
    status character varying(30) NOT NULL,
    expiry_date date,
    create_time timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    update_time timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    resource_version bigint DEFAULT 0
);

CREATE TABLE kb_u_oidc_session (
    id character varying(36) NOT NULL,
    user_id character varying(36) NOT NULL,
    idp_id_token text,
    idp_refresh_token text,
    idp_access_token text,
    idp_id_token_expires_at timestamp without time zone,
    idp_refresh_expires_at timestamp without time zone,
    created_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    last_refresh_at timestamp without time zone,
    refresh_lock_until timestamp without time zone,
    idp_sub character varying(255),
    idp_sid character varying(255)
);

CREATE TABLE kb_u_role (
    id character varying(36) NOT NULL,
    name character varying(120) NOT NULL,
    description character varying(500) NOT NULL,
    scope_type character varying(20) NOT NULL,
    role_rules text NOT NULL,
    create_time timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    update_time timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    resource_version bigint DEFAULT 0,
    deleted smallint DEFAULT 0
);

CREATE TABLE kb_u_user (
    id character varying(36) NOT NULL,
    username character varying(120),
    full_name character varying(120),
    email character varying(180),
    source character varying(20) DEFAULT 'dao'::character varying NOT NULL,
    password character varying(120),
    status character varying(30) NOT NULL,
    password_expiry_date date,
    password_try_count integer DEFAULT 0,
    password_try_time timestamp without time zone,
    user_expiry_date date,
    last_login_token_id character varying(36),
    last_login_time timestamp without time zone DEFAULT '-infinity'::timestamp without time zone,
    last_login_ip character varying(60),
    create_time timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    update_time timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    mfa_secret character varying(255),
    mfa_bound_at timestamp without time zone,
    mfa_recovery_codes text,
    mfa_emergency_codes text,
    resource_version bigint DEFAULT 0,
    deleted smallint DEFAULT 0,
    password_modify_history text,
    password_lock_time timestamp without time zone,
    password_lock_count integer,
    terminal_theme character varying(5000),
    backup_reminder_muted_until timestamp(3) without time zone,
    sync_degraded_todo_muted_until timestamp(3) without time zone,
    sync_failed_todo_muted_until timestamp(3) without time zone
);

CREATE TABLE kb_u_user_group (
    id character varying(36) NOT NULL,
    kb_user_id character varying(36) NOT NULL,
    kb_user_source character varying(36) DEFAULT 'dao'::character varying NOT NULL,
    kb_group_id character varying(36) NOT NULL,
    status character varying(30) NOT NULL,
    expiry_date date,
    create_time timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    update_time timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    resource_version bigint DEFAULT 0,
    deleted smallint DEFAULT 0
);

ALTER TABLE ONLY kb_mcp_plan_event ALTER COLUMN id SET DEFAULT nextval('kb_mcp_plan_event_id_seq'::regclass);

ALTER TABLE ONLY kb_cluster
    ADD CONSTRAINT cluster_pk PRIMARY KEY (id);

ALTER TABLE ONLY kb_cluster
    ADD CONSTRAINT cluster_un UNIQUE (name);

ALTER TABLE ONLY kb_backup_record
    ADD CONSTRAINT kb_backup_record_pk PRIMARY KEY (id);

ALTER TABLE ONLY kb_cluster_sync_data_deleted
    ADD CONSTRAINT kb_cluster_sync_data_deleted_k8s_uid_cluster_id_key UNIQUE (k8s_uid, cluster_id);

ALTER TABLE ONLY kb_cluster_sync_data_deleted
    ADD CONSTRAINT kb_cluster_sync_data_deleted_pkey PRIMARY KEY (id);

ALTER TABLE ONLY kb_cluster_sync_data
    ADD CONSTRAINT kb_cluster_sync_data_k8s_uid_un UNIQUE (k8s_uid, cluster_id);

ALTER TABLE ONLY kb_cluster_sync_data
    ADD CONSTRAINT kb_cluster_sync_data_pk PRIMARY KEY (id);

ALTER TABLE ONLY kb_cluster_sync_task_log
    ADD CONSTRAINT kb_cluster_sync_task_log_pk PRIMARY KEY (id);

ALTER TABLE ONLY kb_cluster_sync_task_log
    ADD CONSTRAINT kb_cluster_sync_task_log_task_id_idx UNIQUE (id, cluster_sync_task_id);

ALTER TABLE ONLY kb_cluster_sync_task
    ADD CONSTRAINT kb_cluster_sync_task_pk PRIMARY KEY (id);

ALTER TABLE ONLY kb_cluster_sync_task
    ADD CONSTRAINT kb_cluster_sync_task_un UNIQUE (cluster_id, k8s_api_version, k8s_resource_name);

ALTER TABLE ONLY kb_helm_chart_repo
    ADD CONSTRAINT kb_helm_chart_repo_pk PRIMARY KEY (id);

ALTER TABLE ONLY kb_helm_chart_repo
    ADD CONSTRAINT kb_helm_chart_repo_un UNIQUE (name);

ALTER TABLE ONLY kb_instance_runtime
    ADD CONSTRAINT kb_instance_runtime_pk PRIMARY KEY (id);

ALTER TABLE ONLY kb_jwt_blacklist
    ADD CONSTRAINT kb_jwt_blacklist_pk PRIMARY KEY (jti);

ALTER TABLE ONLY kb_license
    ADD CONSTRAINT kb_license_name_un UNIQUE (name);

ALTER TABLE ONLY kb_license
    ADD CONSTRAINT kb_license_pk PRIMARY KEY (id);

ALTER TABLE ONLY kb_mcp_change_plan
    ADD CONSTRAINT kb_mcp_change_plan_pk PRIMARY KEY (id);

ALTER TABLE ONLY kb_mcp_change_plan_step
    ADD CONSTRAINT kb_mcp_change_plan_step_pk PRIMARY KEY (id);

ALTER TABLE ONLY kb_mcp_change_plan
    ADD CONSTRAINT kb_mcp_change_plan_token_un UNIQUE (approval_token);

ALTER TABLE ONLY kb_mcp_event_cursor
    ADD CONSTRAINT kb_mcp_event_cursor_pk PRIMARY KEY (user_id);

ALTER TABLE ONLY kb_mcp_plan_event
    ADD CONSTRAINT kb_mcp_plan_event_event_un UNIQUE (event_id);

ALTER TABLE ONLY kb_mcp_plan_event
    ADD CONSTRAINT kb_mcp_plan_event_pk PRIMARY KEY (id);

ALTER TABLE ONLY kb_system_config
    ADD CONSTRAINT kb_system_config_pk PRIMARY KEY (id);

ALTER TABLE ONLY kb_u_group
    ADD CONSTRAINT kb_u_group_name_un UNIQUE (name);

ALTER TABLE ONLY kb_u_group
    ADD CONSTRAINT kb_u_group_pk PRIMARY KEY (id);

ALTER TABLE ONLY kb_u_group_role
    ADD CONSTRAINT kb_u_group_role_pk PRIMARY KEY (id);

ALTER TABLE ONLY kb_u_group_role
    ADD CONSTRAINT kb_u_group_role_un UNIQUE (kb_role_id, kb_group_id, scope_cluster, scope_namespace);

ALTER TABLE ONLY kb_u_key_secret
    ADD CONSTRAINT kb_u_key_secret_pk PRIMARY KEY (id);

ALTER TABLE ONLY kb_u_oidc_session
    ADD CONSTRAINT kb_u_oidc_session_pk PRIMARY KEY (id);

ALTER TABLE ONLY kb_u_role
    ADD CONSTRAINT kb_u_role_pk PRIMARY KEY (id);

ALTER TABLE ONLY kb_u_role
    ADD CONSTRAINT kb_u_role_un UNIQUE (name);

ALTER TABLE ONLY kb_u_user_group
    ADD CONSTRAINT kb_u_user_group_pk PRIMARY KEY (id);

ALTER TABLE ONLY kb_u_user_group
    ADD CONSTRAINT kb_u_user_group_un UNIQUE (kb_user_id, kb_group_id);

ALTER TABLE ONLY kb_u_user
    ADD CONSTRAINT kb_u_user_pk PRIMARY KEY (id);

ALTER TABLE ONLY kb_u_user
    ADD CONSTRAINT kb_u_user_username_idx UNIQUE (source, username);

CREATE INDEX idx_kb_cluster_cache_health ON kb_cluster USING btree (cache_health_status);

CREATE INDEX idx_kb_cluster_sync_data_creation_time ON kb_cluster_sync_data USING btree (k8s_creation_timestamp DESC);

CREATE INDEX idx_kb_cluster_sync_data_creation_time_deleted ON kb_cluster_sync_data_deleted USING btree (k8s_creation_timestamp DESC);

CREATE INDEX idx_kb_cluster_sync_data_delete_time ON kb_cluster_sync_data_deleted USING btree (delete_time);

CREATE INDEX idx_kb_cluster_sync_data_events_2 ON kb_cluster_sync_data_deleted USING btree (k8s_api_group, k8s_resource_name, cluster_id_and_k8s_namespace, k8s_owner_uid_1);

CREATE INDEX idx_kb_cluster_sync_data_events_2_live ON kb_cluster_sync_data USING btree (k8s_api_group, k8s_resource_name, cluster_id_and_k8s_namespace, k8s_owner_uid_1);

CREATE INDEX idx_kb_cluster_sync_data_list_order ON kb_cluster_sync_data USING btree (cluster_id, k8s_api_group, k8s_resource_name, k8s_namespace, k8s_name, health_value);

CREATE INDEX idx_kb_cluster_sync_data_list_order_deleted ON kb_cluster_sync_data_deleted USING btree (cluster_id, k8s_api_group, k8s_resource_name, k8s_namespace, k8s_name, health_value);

CREATE INDEX idx_kb_cluster_sync_data_namespace ON kb_cluster_sync_data_deleted USING btree (cluster_id_and_k8s_namespace);

CREATE INDEX idx_kb_cluster_sync_data_pod_count ON kb_cluster_sync_data USING btree (cluster_id, k8s_api_group, k8s_resource_name, column_1);

CREATE INDEX idx_kb_cluster_sync_data_request ON kb_cluster_sync_data USING btree (cluster_id, k8s_api_group, k8s_resource_name, column_1, request_cpu_milli, request_memory_byte);

CREATE INDEX idx_kb_cluster_sync_data_task_batch_rv ON kb_cluster_sync_data USING btree (cluster_sync_task_id, full_sync_batch_id, k8s_resource_version_num);

CREATE INDEX idx_kb_cluster_sync_data_task_id ON kb_cluster_sync_data USING btree (cluster_sync_task_id);

CREATE INDEX kb_backup_record_export_time_idx ON kb_backup_record USING btree (export_time);

CREATE INDEX kb_cluster_sync_data_deleted_health_value_idx ON kb_cluster_sync_data_deleted USING btree (health_value);

CREATE INDEX kb_cluster_sync_data_health_value_idx ON kb_cluster_sync_data USING btree (health_value);

CREATE INDEX kb_cluster_sync_data_k8s_name_idx ON kb_cluster_sync_data USING btree (k8s_name);

CREATE INDEX kb_cluster_sync_data_k8s_xxx_idx ON kb_cluster_sync_data USING btree (cluster_id, k8s_uid, k8s_api_version, k8s_kind);

CREATE INDEX kb_cluster_sync_task_log_task_ctime_id_idx ON kb_cluster_sync_task_log USING btree (cluster_sync_task_id, create_time, id);

CREATE INDEX kb_jwt_blacklist_expires_at_idx ON kb_jwt_blacklist USING btree (expires_at);

CREATE INDEX kb_jwt_blacklist_user_id_idx ON kb_jwt_blacklist USING btree (user_id);

CREATE INDEX kb_mcp_change_plan_expires_idx ON kb_mcp_change_plan USING btree (expires_at);

CREATE INDEX kb_mcp_change_plan_step_plan_idx ON kb_mcp_change_plan_step USING btree (plan_id);

CREATE INDEX kb_mcp_change_plan_task_idx ON kb_mcp_change_plan USING btree (user_id, client_task_id, status);

CREATE INDEX kb_mcp_change_plan_user_ctime_id_idx ON kb_mcp_change_plan USING btree (user_id, create_time, id);

CREATE INDEX kb_mcp_change_plan_user_status_ctime_id_idx ON kb_mcp_change_plan USING btree (user_id, status, create_time, id);

CREATE INDEX kb_mcp_change_plan_user_status_ctime_idx ON kb_mcp_change_plan USING btree (user_id, status, create_time);

CREATE INDEX kb_mcp_change_plan_user_status_idx ON kb_mcp_change_plan USING btree (user_id, status);

CREATE INDEX kb_mcp_plan_event_create_time_idx ON kb_mcp_plan_event USING btree (create_time);

CREATE INDEX kb_mcp_plan_event_user_idx ON kb_mcp_plan_event USING btree (user_id, id);

CREATE INDEX kb_mcp_plan_event_user_task_idx ON kb_mcp_plan_event USING btree (user_id, client_task_id, id);

CREATE INDEX kb_system_config_name_idx ON kb_system_config USING btree (name);

CREATE INDEX kb_u_oidc_session_sub_idx ON kb_u_oidc_session USING btree (idp_sub);

CREATE INDEX kb_u_oidc_session_user_idx ON kb_u_oidc_session USING btree (user_id);
