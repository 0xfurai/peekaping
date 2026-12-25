-- The tables of an Uptime Kuma 3.0.0-beta.1 database, as its own migrations make them: the output of
-- sqlite_master of a new install. Don't edit it by hand.

CREATE TABLE "api_key" (`id` INTEGER PRIMARY KEY AUTOINCREMENT NOT NULL, `key` VARCHAR(255) NOT NULL, `name` VARCHAR(255) NOT NULL, `created_date` DATETIME NOT NULL DEFAULT (DATETIME('now')), `active` BOOLEAN NOT NULL DEFAULT 1, `expires` DATETIME DEFAULT NULL, `user_id` varchar(255) NULL, FOREIGN KEY (`user_id`) REFERENCES `better_auth_user` (`id`) ON DELETE CASCADE ON UPDATE CASCADE);

CREATE TABLE `better_auth_account` (`id` varchar(255), `userId` varchar(255) not null, `accountId` varchar(255) not null, `providerId` varchar(255) not null, `accessToken` varchar(255), `refreshToken` varchar(255), `accessTokenExpiresAt` datetime, `refreshTokenExpiresAt` datetime, `scope` varchar(255), `idToken` varchar(255), `password` varchar(255), `createdAt` datetime not null, `updatedAt` datetime not null, foreign key(`userId`) references `better_auth_user`(`id`), primary key (`id`));

CREATE TABLE `better_auth_apikey` (`id` varchar(255), `configId` varchar(255) not null default 'default', `name` varchar(255), `start` varchar(255), `prefix` varchar(255), `key` varchar(255) not null, `referenceId` varchar(255) not null, `refillInterval` integer, `refillAmount` integer, `lastRefillAt` datetime, `enabled` boolean default '1', `rateLimitEnabled` boolean default '1', `rateLimitTimeWindow` bigint, `rateLimitMax` integer, `requestCount` integer default '0', `remaining` integer, `lastRequest` datetime, `expiresAt` datetime, `createdAt` datetime not null, `updatedAt` datetime not null, `permissions` text, `metadata` text, foreign key(`referenceId`) references `better_auth_user`(`id`) on delete CASCADE on update CASCADE, primary key (`id`));

CREATE TABLE `better_auth_session` (`id` varchar(255), `userId` varchar(255) not null, `token` varchar(255) not null, `expiresAt` datetime not null, `ipAddress` varchar(255), `userAgent` varchar(255), `createdAt` datetime not null, `updatedAt` datetime not null, `impersonatedBy` text, foreign key(`userId`) references `better_auth_user`(`id`), primary key (`id`));

CREATE TABLE `better_auth_twoFactor` (`id` varchar(255), `secret` varchar(255) not null, `backupCodes` varchar(255) not null, `verified` boolean not null, `userId` varchar(255) not null, `failedVerificationCount` integer not null default '0', `lockedUntil` datetime, foreign key(`userId`) references `better_auth_user`(`id`) on delete CASCADE on update CASCADE, primary key (`id`));

CREATE TABLE `better_auth_user` (`id` varchar(255), `name` varchar(255) not null, `email` varchar(255) not null, `emailVerified` boolean not null, `image` varchar(255), `createdAt` datetime not null, `updatedAt` datetime not null, `username` varchar(255), `displayUsername` varchar(255), `role` text, `banned` boolean, `banReason` text, `banExpires` datetime, `twoFactorEnabled` boolean, primary key (`id`));

CREATE TABLE `better_auth_verification` (`id` varchar(255), `identifier` varchar(255) not null, `value` varchar(255) not null, `expiresAt` datetime not null, `createdAt` datetime not null, `updatedAt` datetime not null, primary key (`id`));

CREATE TABLE "docker_host" (`id` INTEGER PRIMARY KEY AUTOINCREMENT NOT NULL, `docker_daemon` VARCHAR(255), `docker_type` VARCHAR(255), `name` VARCHAR(255), `user_id` varchar(255) NULL, FOREIGN KEY (`user_id`) REFERENCES `better_auth_user` (`id`) ON DELETE SET NULL ON UPDATE CASCADE);

CREATE TABLE "domain_expiry" (`id` integer PRIMARY KEY AUTOINCREMENT NOT NULL, `last_check` datetime, `domain` varchar(255) NOT NULL, `expiry` datetime, `last_expiry_notification_sent` integer DEFAULT null);

CREATE TABLE `group`
(
    id           INTEGER      not null
        constraint group_pk
            primary key autoincrement,
    name         VARCHAR(255) not null,
    created_date DATETIME              default (DATETIME('now')) not null,
    public       BOOLEAN               default 0 not null,
    active       BOOLEAN               default 1 not null,
    weight       BOOLEAN      NOT NULL DEFAULT 1000
, status_page_id INTEGER);

CREATE TABLE "heartbeat" (`id` INTEGER PRIMARY KEY AUTOINCREMENT NOT NULL, `important` BOOLEAN NOT NULL DEFAULT 0, `monitor_id` INTEGER NOT NULL REFERENCES `monitor` (`id`) ON DELETE CASCADE ON UPDATE CASCADE, `status` SMALLINT NOT NULL, `msg` TEXT, `time` DATETIME NOT NULL, `ping` bigint, `duration` INTEGER NOT NULL DEFAULT 0, `down_count` INTEGER NOT NULL DEFAULT 0, `end_time` datetime NULL DEFAULT null, `retries` integer NOT NULL DEFAULT '0', `response` text NULL DEFAULT null);

CREATE TABLE incident
(
    id INTEGER not null
        constraint incident_pk
            primary key autoincrement,
    title VARCHAR(255) not null,
    content TEXT not null,
    style VARCHAR(30) default 'warning' not null,
    created_date DATETIME default (DATETIME('now')) not null,
    last_updated_date DATETIME,
    pin BOOLEAN default 1 not null,
    active BOOLEAN default 1 not null
, status_page_id INTEGER);

CREATE TABLE `knex_migrations` (`id` integer not null primary key autoincrement, `name` varchar(255), `batch` integer, `migration_time` datetime);

CREATE TABLE `knex_migrations_lock` (`index` integer not null primary key autoincrement, `is_locked` integer);

CREATE TABLE "maintenance" (`id` INTEGER PRIMARY KEY AUTOINCREMENT NOT NULL, `title` VARCHAR(150) NOT NULL, `description` TEXT NOT NULL, `active` BOOLEAN NOT NULL DEFAULT 1, `strategy` VARCHAR(50) NOT NULL DEFAULT 'single', `start_date` DATETIME, `end_date` DATETIME, `start_time` TIME, `end_time` TIME, `weekdays` VARCHAR2(250) DEFAULT '[]', `days_of_month` TEXT DEFAULT '[]', `interval_day` INTEGER, `cron` TEXT, `timezone` VARCHAR(255), `duration` INTEGER, `last_start_date` datetime, `user_id` varchar(255) NULL, FOREIGN KEY (`user_id`) REFERENCES `better_auth_user` (`id`) ON DELETE SET NULL ON UPDATE CASCADE);

CREATE TABLE maintenance_status_page (
    id INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    status_page_id INTEGER NOT NULL,
    maintenance_id INTEGER NOT NULL,
    CONSTRAINT FK_maintenance FOREIGN KEY (maintenance_id) REFERENCES maintenance (id) ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT FK_status_page FOREIGN KEY (status_page_id) REFERENCES status_page (id) ON DELETE CASCADE ON UPDATE CASCADE
);

CREATE TABLE "monitor" (`id` INTEGER PRIMARY KEY AUTOINCREMENT NOT NULL, `name` VARCHAR(150), `active` BOOLEAN NOT NULL DEFAULT 1, `interval` INTEGER NOT NULL DEFAULT 20, `url` TEXT, `type` VARCHAR(20), `weight` INTEGER DEFAULT 2000, `hostname` VARCHAR(255), `port` INTEGER, `created_date` DATETIME NOT NULL DEFAULT (DATETIME('now')), `keyword` VARCHAR(255), `maxretries` INTEGER NOT NULL DEFAULT 0, `ignore_tls` BOOLEAN NOT NULL DEFAULT 0, `upside_down` BOOLEAN NOT NULL DEFAULT 0, `maxredirects` INTEGER NOT NULL DEFAULT 10, `accepted_statuscodes_json` TEXT NOT NULL DEFAULT '["200-299"]', `dns_resolve_type` VARCHAR(5), `dns_resolve_server` VARCHAR(255), `dns_last_result` text, `retry_interval` INTEGER NOT NULL DEFAULT 0, `push_token` varchar(32), `method` TEXT NOT NULL DEFAULT 'GET', `body` TEXT DEFAULT null, `headers` TEXT DEFAULT null, `basic_auth_user` TEXT DEFAULT null, `basic_auth_pass` TEXT DEFAULT null, `docker_host` INTEGER REFERENCES `docker_host` (`id`), `docker_container` VARCHAR(255), `proxy_id` INTEGER REFERENCES `proxy` (`id`), `expiry_notification` BOOLEAN DEFAULT 1, `mqtt_topic` TEXT, `mqtt_success_message` VARCHAR(255), `mqtt_username` VARCHAR(255), `mqtt_password` VARCHAR(255), `database_connection_string` VARCHAR(2000), `database_query` TEXT, `auth_method` VARCHAR(250), `auth_domain` TEXT, `auth_workstation` TEXT, `grpc_url` VARCHAR(255) DEFAULT null, `grpc_protobuf` TEXT DEFAULT null, `grpc_body` TEXT DEFAULT null, `grpc_metadata` TEXT DEFAULT null, `grpc_method` VARCHAR(255) DEFAULT null, `grpc_service_name` VARCHAR(255) DEFAULT null, `grpc_enable_tls` BOOLEAN NOT NULL DEFAULT 0, `radius_username` VARCHAR(255), `radius_password` VARCHAR(255), `radius_calling_station_id` VARCHAR(50), `radius_called_station_id` VARCHAR(50), `radius_secret` VARCHAR(255), `resend_interval` INTEGER NOT NULL DEFAULT 0, `packet_size` INTEGER NOT NULL DEFAULT 56, `game` VARCHAR(255), `http_body_encoding` VARCHAR(25), `description` TEXT DEFAULT null, `tls_ca` TEXT DEFAULT null, `tls_cert` TEXT DEFAULT null, `tls_key` TEXT DEFAULT null, `parent` INTEGER REFERENCES `monitor` (`id`) ON DELETE SET NULL ON UPDATE CASCADE, `invert_keyword` BOOLEAN NOT NULL DEFAULT 0, `json_path` TEXT, `expected_value` VARCHAR(255), `kafka_producer_topic` VARCHAR(255), `kafka_producer_brokers` TEXT, `kafka_producer_sasl_options` TEXT, `kafka_producer_message` TEXT, `oauth_client_id` TEXT DEFAULT null, `oauth_client_secret` TEXT DEFAULT null, `oauth_token_url` TEXT DEFAULT null, `oauth_scopes` TEXT DEFAULT null, `oauth_auth_method` TEXT DEFAULT null, `timeout` DOUBLE NOT NULL DEFAULT 0, `gamedig_given_port_only` BOOLEAN NOT NULL DEFAULT 1, `kafka_producer_ssl` BOOLEAN NOT NULL DEFAULT 0, `kafka_producer_allow_auto_topic_creation` BOOLEAN NOT NULL DEFAULT 0, `mqtt_check_type` varchar(255) NOT NULL DEFAULT 'keyword', `remote_browser` integer NULL DEFAULT null, `snmp_oid` varchar(255) DEFAULT null, `snmp_version` text CHECK (`snmp_version` in('1' , '2c' , '3')) DEFAULT '2c', `json_path_operator` varchar(255) DEFAULT null, `cache_bust` boolean NOT NULL DEFAULT '0', `conditions` text NOT NULL DEFAULT '[]', `rabbitmq_nodes` text, `rabbitmq_username` varchar(255), `rabbitmq_password` varchar(255), `smtp_security` varchar(255) DEFAULT null, `ws_ignore_sec_websocket_accept_header` boolean NOT NULL DEFAULT '0', `ws_subprotocol` varchar(255) NOT NULL DEFAULT '', `ping_count` integer NOT NULL DEFAULT '1', `ping_numeric` boolean NOT NULL DEFAULT '1', `ping_per_request_timeout` integer NOT NULL DEFAULT '2', `ip_family` varchar(4) DEFAULT null, `manual_status` integer, `oauth_audience` varchar(255) NULL DEFAULT null, `mqtt_websocket_path` varchar(255) NULL, `domain_expiry_notification` boolean DEFAULT '0', `save_response` boolean NOT NULL DEFAULT '0', `save_error_response` boolean NOT NULL DEFAULT '1', `response_max_length` integer NOT NULL DEFAULT '1024', `subtype` varchar(10) NULL, `location` varchar(255) NULL, `protocol` varchar(20) NULL, `snmp_v3_username` varchar(255), `expected_tls_alert` varchar(50) DEFAULT null, `retry_only_on_status_code_failure` boolean NOT NULL DEFAULT '0', `screenshot_delay` integer NOT NULL DEFAULT '0', `ntp_stratum_threshold` integer DEFAULT '5', `ntp_time_offset_threshold` integer DEFAULT '1000', `ntp_root_dispersion_threshold` integer DEFAULT '500', `bearer_token` text DEFAULT null, `gamedig_token` text DEFAULT null, `user_id` varchar(255) NULL, `ssh_username` varchar(255), `ssh_password` varchar(255), `sftp_path` varchar(255), `ssh_private_key` text, `ssh_passphrase` varchar(255), `ssh_auth_method` varchar(255) DEFAULT 'password', `config` text NOT NULL DEFAULT '{}', FOREIGN KEY (`remote_browser`) REFERENCES `remote_browser` (`id`), FOREIGN KEY (`user_id`) REFERENCES `better_auth_user` (`id`) ON DELETE SET NULL ON UPDATE CASCADE);

CREATE TABLE [monitor_group]
(
    [id]         INTEGER PRIMARY KEY AUTOINCREMENT NOT NULL,
    [monitor_id] INTEGER                           NOT NULL REFERENCES [monitor] ([id]) ON DELETE CASCADE ON UPDATE CASCADE,
    [group_id]   INTEGER                           NOT NULL REFERENCES [group] ([id]) ON DELETE CASCADE ON UPDATE CASCADE,
    weight BOOLEAN NOT NULL DEFAULT 1000
, send_url BOOLEAN DEFAULT 0 NOT NULL, `custom_url` text);

CREATE TABLE monitor_maintenance (
    id INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    monitor_id INTEGER NOT NULL,
    maintenance_id INTEGER NOT NULL,
    CONSTRAINT FK_maintenance FOREIGN KEY (maintenance_id) REFERENCES maintenance (id) ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT FK_monitor FOREIGN KEY (monitor_id) REFERENCES monitor (id) ON DELETE CASCADE ON UPDATE CASCADE
);

CREATE TABLE [monitor_notification](
  [id] INTEGER PRIMARY KEY NOT NULL, 
  [monitor_id] INTEGER NOT NULL REFERENCES [monitor]([id]) ON DELETE CASCADE ON UPDATE CASCADE, 
  [notification_id] INTEGER NOT NULL REFERENCES [notification]([id]) ON DELETE CASCADE ON UPDATE CASCADE);

CREATE TABLE monitor_tag (
	id INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
	monitor_id INTEGER NOT NULL,
	tag_id INTEGER NOT NULL,
	value TEXT,
	CONSTRAINT FK_tag FOREIGN KEY (tag_id) REFERENCES tag(id) ON DELETE CASCADE ON UPDATE CASCADE,
	CONSTRAINT FK_monitor FOREIGN KEY (monitor_id) REFERENCES monitor(id) ON DELETE CASCADE ON UPDATE CASCADE
);

CREATE TABLE "monitor_tls_info" (`id` INTEGER PRIMARY KEY AUTOINCREMENT NOT NULL, `monitor_id` INTEGER NOT NULL REFERENCES `monitor` (`id`) ON DELETE CASCADE ON UPDATE CASCADE, `info_json` text);

CREATE TABLE "notification" (`id` INTEGER PRIMARY KEY AUTOINCREMENT NOT NULL, `name` VARCHAR(255), `active` BOOLEAN NOT NULL DEFAULT 1, `is_default` BOOLEAN NOT NULL DEFAULT 0, `config` TEXT, `user_id` varchar(255) NULL, FOREIGN KEY (`user_id`) REFERENCES `better_auth_user` (`id`) ON DELETE SET NULL ON UPDATE CASCADE);

CREATE TABLE [notification_sent_history] (
    [id] INTEGER PRIMARY KEY AUTOINCREMENT NOT NULL,
    [type] VARCHAR(50) NOT NULL,
    [monitor_id] INTEGER NOT NULL,
    [days] INTEGER NOT NULL,
    UNIQUE([type], [monitor_id], [days])
);

CREATE TABLE "proxy" (`id` INTEGER PRIMARY KEY AUTOINCREMENT NOT NULL, `protocol` VARCHAR(10) NOT NULL, `host` VARCHAR(255) NOT NULL, `port` integer, `auth` BOOLEAN NOT NULL, `username` VARCHAR(255) NULL, `password` VARCHAR(255) NULL, `active` BOOLEAN NOT NULL DEFAULT 1, `default` BOOLEAN NOT NULL DEFAULT 0, `created_date` DATETIME NOT NULL DEFAULT (DATETIME('now')), `user_id` varchar(255) NULL, FOREIGN KEY (`user_id`) REFERENCES `better_auth_user` (`id`) ON DELETE SET NULL ON UPDATE CASCADE);

CREATE TABLE "remote_browser" (`id` integer PRIMARY KEY AUTOINCREMENT NOT NULL, `name` varchar(255) NOT NULL, `url` varchar(255) NOT NULL, `user_id` varchar(255) NULL, FOREIGN KEY (`user_id`) REFERENCES `better_auth_user` (`id`) ON DELETE SET NULL ON UPDATE CASCADE);

CREATE TABLE "setting"
(
    id INTEGER
        primary key autoincrement,
    key VARCHAR(200) not null
        unique,
    value TEXT,
    type VARCHAR(20)
);

CREATE TABLE "stat_daily" (`id` integer PRIMARY KEY AUTOINCREMENT NOT NULL, `monitor_id` integer NOT NULL, `timestamp` integer NOT NULL, `ping` float NOT NULL, `up` integer NOT NULL, `down` integer NOT NULL, `ping_min` float NOT NULL DEFAULT '0', `ping_max` float NOT NULL DEFAULT '0', `extras` text DEFAULT null, FOREIGN KEY (`monitor_id`) REFERENCES `monitor` (`id`) ON DELETE CASCADE ON UPDATE CASCADE);

CREATE TABLE "stat_hourly" (`id` integer PRIMARY KEY AUTOINCREMENT NOT NULL, `monitor_id` integer NOT NULL, `timestamp` integer NOT NULL, `ping` float NOT NULL, `ping_min` float NOT NULL DEFAULT '0', `ping_max` float NOT NULL DEFAULT '0', `up` integer NOT NULL, `down` integer NOT NULL, `extras` text DEFAULT null, FOREIGN KEY (`monitor_id`) REFERENCES `monitor` (`id`) ON DELETE CASCADE ON UPDATE CASCADE);

CREATE TABLE "stat_minutely" (`id` integer PRIMARY KEY AUTOINCREMENT NOT NULL, `monitor_id` integer NOT NULL, `timestamp` integer NOT NULL, `ping` float NOT NULL, `up` integer NOT NULL, `down` integer NOT NULL, `ping_min` float NOT NULL DEFAULT '0', `ping_max` float NOT NULL DEFAULT '0', `extras` text DEFAULT null, FOREIGN KEY (`monitor_id`) REFERENCES `monitor` (`id`) ON DELETE CASCADE ON UPDATE CASCADE);

CREATE TABLE "status_page" (`id` INTEGER PRIMARY KEY AUTOINCREMENT NOT NULL, `slug` VARCHAR(255) NOT NULL UNIQUE, `title` VARCHAR(255) NOT NULL, `description` TEXT, `icon` VARCHAR(255) NOT NULL, `theme` VARCHAR(30) NOT NULL, `published` BOOLEAN NOT NULL DEFAULT 1, `search_engine_index` BOOLEAN NOT NULL DEFAULT 1, `show_tags` BOOLEAN NOT NULL DEFAULT 0, `password` VARCHAR, `created_date` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP, `modified_date` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP, `footer_text` TEXT, `custom_css` TEXT, `show_powered_by` BOOLEAN NOT NULL DEFAULT 1, `analytics_id` VARCHAR, `show_certificate_expiry` BOOLEAN NOT NULL DEFAULT 0, `auto_refresh_interval` integer DEFAULT '300', `analytics_script_url` varchar(255), `show_only_last_heartbeat` boolean NOT NULL DEFAULT '0', `rss_title` varchar(255), `analytics_type` varchar(255) null default null);

CREATE TABLE [status_page_cname](
    [id] INTEGER PRIMARY KEY AUTOINCREMENT NOT NULL,
    [status_page_id] INTEGER NOT NULL REFERENCES [status_page]([id]) ON DELETE CASCADE ON UPDATE CASCADE,
    [domain] VARCHAR NOT NULL UNIQUE
);

CREATE TABLE tag (
	id INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
	name VARCHAR(255) NOT NULL,
    color VARCHAR(255) NOT NULL,
	created_date DATETIME DEFAULT (DATETIME('now')) NOT NULL
);

CREATE TABLE [user](
  [id] INTEGER PRIMARY KEY AUTOINCREMENT NOT NULL, 
  [username] VARCHAR(255) NOT NULL UNIQUE, 
  [password] VARCHAR(255), 
  [active] BOOLEAN NOT NULL DEFAULT 1, 
  [timezone] VARCHAR(150), twofa_secret VARCHAR(64), twofa_status BOOLEAN default 0 NOT NULL, twofa_last_token VARCHAR(6));

CREATE INDEX `active` on `maintenance` (`active`);

CREATE INDEX `better_auth_apikey_configid_index` on `better_auth_apikey` (`configId`);

CREATE INDEX `better_auth_apikey_key_index` on `better_auth_apikey` (`key`);

CREATE INDEX `better_auth_apikey_referenceid_index` on `better_auth_apikey` (`referenceId`);

CREATE UNIQUE INDEX `better_auth_user_username_unique` on `better_auth_user` (`username`);

CREATE UNIQUE INDEX `domain_expiry_domain_unique` on `domain_expiry` (`domain`);

CREATE INDEX [fk]
    ON [monitor_group] (
                        [monitor_id],
                        [group_id]);

CREATE INDEX [good_index] ON [notification_sent_history] (
    [type],
    [monitor_id],
    [days]
);

CREATE INDEX `heartbeat_important_index` on `heartbeat` (`important`) where important = 1;

CREATE INDEX [important] ON [heartbeat]([important]);

CREATE INDEX [maintenance_id_index]
    ON [maintenance_status_page]([maintenance_id]);

CREATE INDEX [maintenance_id_index2] ON [monitor_maintenance]([maintenance_id]);

CREATE INDEX `manual_active` on `maintenance` (`strategy`, `active`);

CREATE INDEX [monitor_id] ON [heartbeat]([monitor_id]);

CREATE INDEX [monitor_id_index] ON [monitor_maintenance]([monitor_id]);

CREATE INDEX `monitor_important_time_index` on `heartbeat` (`monitor_id`, `time`) where important = 1;

CREATE INDEX [monitor_notification_index]
ON [monitor_notification](
  [monitor_id], 
  [notification_id]);

CREATE INDEX `monitor_remote_browser_index` on `monitor` (`remote_browser`);

CREATE INDEX monitor_tag_monitor_id_index ON monitor_tag (monitor_id);

CREATE INDEX monitor_tag_tag_id_index ON monitor_tag (tag_id);

CREATE INDEX monitor_time_index ON heartbeat (monitor_id, time);

CREATE INDEX `proxy_id` on `monitor` (`proxy_id`);

CREATE UNIQUE INDEX `slug` on `status_page` (`slug`);

CREATE UNIQUE INDEX `stat_daily_monitor_id_timestamp_unique` on `stat_daily` (`monitor_id`, `timestamp`);

CREATE UNIQUE INDEX `stat_hourly_monitor_id_timestamp_unique` on `stat_hourly` (`monitor_id`, `timestamp`);

CREATE UNIQUE INDEX `stat_minutely_monitor_id_timestamp_unique` on `stat_minutely` (`monitor_id`, `timestamp`);

CREATE INDEX [status_page_id_index]
    ON [maintenance_status_page]([status_page_id]);

INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (1, '2023-08-16-0000-create-uptime.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (2, '2023-08-18-0301-heartbeat.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (3, '2023-09-29-0000-heartbeat-retires.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (4, '2023-10-08-0000-mqtt-query.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (5, '2023-10-11-1915-push-token-to-32.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (6, '2023-10-16-0000-create-remote-browsers.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (7, '2023-12-20-0000-alter-status-page.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (8, '2023-12-21-0000-stat-ping-min-max.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (9, '2023-12-22-0000-hourly-uptime.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (10, '2024-01-22-0000-stats-extras.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (11, '2024-04-26-0000-snmp-monitor.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (12, '2024-08-24-000-add-cache-bust.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (13, '2024-08-24-0000-conditions.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (14, '2024-10-1315-rabbitmq-monitor.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (15, '2024-10-31-0000-fix-snmp-monitor.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (16, '2024-11-27-1927-fix-info-json-data-type.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (17, '2025-01-01-0000-add-smtp.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (18, '2025-02-15-2312-add-wstest.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (19, '2025-02-17-2142-generalize-analytics.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (20, '2025-03-04-0000-ping-advanced-options.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (21, '2025-03-25-0127-fix-5721.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (22, '2025-05-09-0000-add-custom-url.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (23, '2025-06-03-0000-add-ip-family.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (24, '2025-06-11-0000-add-manual-monitor.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (25, '2025-06-13-0000-maintenance-add-last-start.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (26, '2025-06-15-0001-manual-monitor-fix.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (27, '2025-06-24-0000-add-audience-to-oauth.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (28, '2025-07-17-0000-mqtt-websocket-path.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (29, '2025-09-02-0000-add-domain-expiry.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (30, '2025-10-14-0000-add-ip-family-fix.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (31, '2025-10-15-0000-stat-table-fix.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (32, '2025-10-15-0001-add-monitor-response-config.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (33, '2025-10-15-0002-add-response-to-heartbeat.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (34, '2025-10-24-0000-show-only-last-heartbeat.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (35, '2025-10-29-0000-better-auth.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (36, '2025-12-09-0000-add-system-service-monitor.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (37, '2025-12-17-0000-add-globalping-monitor.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (38, '2025-12-22-0121-optimize-important-indexes.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (39, '2025-12-29-0000-remove-line-notify.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (40, '2025-12-31-2143-add-snmp-v3-username.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (41, '2026-01-02-0551-dns-last-result-to-text.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (42, '2026-01-02-0713-gamedig-v4-to-v5.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (43, '2026-01-05-0000-add-rss-title.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (44, '2026-01-05-0000-add-tls-monitor.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (45, '2026-01-06-0000-fix-domain-expiry-column-type.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (46, '2026-01-10-0000-convert-float-precision.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (47, '2026-01-15-0000-add-json-query-retry-only-status-code.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (48, '2026-01-16-0000-add-screenshot-delay.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (49, '2026-02-07-0000-disable-domain-expiry-unsupported-tlds.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (50, '2026-03-27-0000-add-ntp-monitor.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (51, '2026-05-20-0000-add-bearer-token.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (52, '2026-05-25-0000-add-gamedig-token.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (53, '2026-05-26-0000-better-auth-username.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (54, '2026-05-26-0010-better-auth-admin.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (55, '2026-05-28-0010-better-auth-foreign-key.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (56, '2026-06-08-0000-better-auth-2fa.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (57, '2026-06-19-1411-add-rybbit-analytics-type.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (58, '2026-06-19-1412-analytics-type-to-string.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (59, '2026-06-29-0000-better-auth-api-key.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (60, '2026-07-22-0000-fix-stat-daily-overflow.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (61, '2026-08-07-0000-add-sftp-monitor.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (62, '2026-08-18-0000-sqlite-only-drop-analytics-type-check.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (63, '2026-10-27-0000-add-monitor-config.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (64, '2026-10-27-0001-migrate-system-service-to-config.js', 1, 0);
INSERT INTO knex_migrations (id, name, batch, migration_time) VALUES (65, '2026-11-08-0000-better-auth-2fa-lockout.js', 1, 0);
INSERT INTO setting (key, value, type) VALUES ('database_version', '10', NULL);
