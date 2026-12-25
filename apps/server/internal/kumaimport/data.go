package kumaimport

import (
	"context"
	"maps"
	"slices"
)

// data is what is read of a Kuma database, table by table
type data struct {
	tables map[string][]row
	// counts is how many rows each of notImported has
	counts map[string]int
}

func (d *data) rows(table string) []row { return d.tables[table] }

// The tables that are read, with the columns read of each. A column of a table that isn't here is
// never read; add one here to use it.
var readTables = map[string][]string{
	"monitor":                 monitorColumns,
	"docker_host":             {"id", "docker_daemon", "docker_type", "name"},
	"proxy":                   {"id", "protocol", "host", "port", "auth", "username", "password", "active", "default"},
	"notification":            {"id", "name", "active", "is_default", "config"},
	"monitor_notification":    {"id", "monitor_id", "notification_id"},
	"tag":                     {"id", "name", "color"},
	"monitor_tag":             {"id", "monitor_id", "tag_id", "value"},
	"maintenance":             {"id", "title", "description", "active", "strategy", "start_date", "end_date", "start_time", "end_time", "weekdays", "days_of_month", "interval_day", "cron", "timezone", "duration"},
	"monitor_maintenance":     {"id", "monitor_id", "maintenance_id"},
	"maintenance_status_page": {"id", "maintenance_id", "status_page_id"},
	"status_page": {"id", "slug", "title", "description", "icon", "theme", "published", "search_engine_index", "show_tags",
		"password", "footer_text", "custom_css", "show_powered_by", "google_analytics_tag_id", "analytics_id",
		"analytics_script_url", "analytics_type", "show_certificate_expiry", "auto_refresh_interval", "show_only_last_heartbeat", "rss_title"},
	"status_page_cname": {"id", "status_page_id", "domain"},
	"incident":          {"id", "title", "content", "style", "created_date", "last_updated_date", "pin", "active", "status_page_id"},
	"group":             {"id", "name", "public", "active", "weight", "status_page_id"},
	"monitor_group":     {"id", "monitor_id", "group_id", "weight", "send_url", "custom_url"},
	"setting":           {"id", "key", "value", "type"},
}

// notImported are the tables whose records stay behind: a note says how many there are
var notImported = []string{"user", "better_auth_user", "api_key", "better_auth_apikey", "remote_browser"}

// kumaTables are the tables that tell a Kuma database from any other. Every version has them.
var kumaTables = []string{"monitor", "notification", "heartbeat", "setting", "status_page"}

// migrationsTable is what 2.0 brought: a database without it is from 1.x
const migrationsTable = "knex_migrations"

func read(ctx context.Context, path string) (*data, error) {
	d := &data{tables: map[string][]row{}, counts: map[string]int{}}
	err := withSource(ctx, path, func(s *source) error {
		has, err := s.tables(ctx)
		if err != nil {
			return err
		}
		if err := checkVersion(has); err != nil {
			return err
		}
		return d.load(ctx, s, has)
	})
	if err != nil {
		return nil, err
	}
	return d, nil
}

func checkVersion(has map[string]bool) error {
	for _, table := range kumaTables {
		if has[table] {
			continue
		}
		// The first releases of 1.x had no status page, and are Kuma's all the same
		if table == "status_page" && !has[migrationsTable] {
			return ErrOldVersion
		}
		return ErrNotKuma
	}
	if !has[migrationsTable] {
		return ErrOldVersion
	}
	return nil
}

func (d *data) load(ctx context.Context, s *source, has map[string]bool) error {
	for _, table := range slices.Sorted(maps.Keys(readTables)) {
		if !has[table] {
			continue
		}
		if err := s.quickCheck(ctx, table); err != nil {
			return err
		}
		rows, err := s.rows(ctx, table, readTables[table])
		if err != nil {
			return err
		}
		d.tables[table] = rows
	}
	for _, table := range notImported {
		if !has[table] {
			continue
		}
		n, err := s.count(ctx, table)
		if err != nil {
			return err
		}
		d.counts[table] = n
	}
	return nil
}
