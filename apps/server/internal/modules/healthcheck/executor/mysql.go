package executor

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"net/url"
	"peekaping/internal/modules/shared"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"go.uber.org/zap"
)

type MySQLConfig struct {
	ConnectionString string `json:"connection_string" validate:"required" example:"mysql://user:password@host:3306/dbname"`
	Query            string `json:"query" validate:"omitempty" example:"SELECT 1"`
}

type MySQLExecutor struct {
	guarded
	logger *zap.SugaredLogger
}

func NewMySQLExecutor(logger *zap.SugaredLogger) *MySQLExecutor {
	return &MySQLExecutor{
		logger: logger,
	}
}

func (m *MySQLExecutor) Unmarshal(configJSON string) (any, error) {
	return GenericUnmarshal[MySQLConfig](configJSON)
}

func (m *MySQLExecutor) Validate(configJSON string) error {
	cfg, err := m.Unmarshal(configJSON)
	if err != nil {
		return err
	}

	mysqlCfg := cfg.(*MySQLConfig)

	if err := ValidateConnectionString(mysqlCfg.ConnectionString, []string{"mysql"}); err != nil {
		return fmt.Errorf("invalid connection string: %w", err)
	}

	if mysqlCfg.Query != "" && strings.TrimSpace(mysqlCfg.Query) != "" {
		if err := m.validateQuery(mysqlCfg.Query); err != nil {
			return fmt.Errorf("invalid query: %w", err)
		}
	}

	return GenericValidator(mysqlCfg)
}

// Targets lists the host a MySQL check connects to
func (m *MySQLExecutor) Targets(configJSON string) ([]string, error) {
	cfg, err := GenericUnmarshal[MySQLConfig](configJSON)
	if err != nil {
		return nil, err
	}
	return connectionStringHosts(cfg.ConnectionString), nil
}

func (m *MySQLExecutor) validateQuery(query string) error {
	if query == "" {
		return fmt.Errorf("query cannot be empty")
	}

	trimmedQuery := strings.TrimSpace(query)
	if trimmedQuery == "" {
		return fmt.Errorf("query cannot be empty or whitespace only")
	}

	// Basic SQL injection prevention - check for dangerous patterns
	lowerQuery := strings.ToLower(trimmedQuery)

	// Allow only SELECT, SHOW, DESCRIBE, EXPLAIN statements for safety
	allowedPrefixes := []string{"select", "show", "describe", "explain", "desc"}
	isAllowed := false
	for _, prefix := range allowedPrefixes {
		if strings.HasPrefix(lowerQuery, prefix) {
			isAllowed = true
			break
		}
	}

	if !isAllowed {
		return fmt.Errorf("only SELECT, SHOW, DESCRIBE, and EXPLAIN statements are allowed for monitoring queries")
	}

	return nil
}

// parseMySQLURL turns a mysql:// URL into the driver's configuration. The
// driver reads the URL's query parameters itself (tls=skip-verify, charset=...)
// and escapes the credentials and the address, so a password with reserved
// characters or an IPv6 host reach the server as they are.
func (m *MySQLExecutor) parseMySQLURL(connectionString string) (*mysql.Config, error) {
	// Parse the URL
	u, err := url.Parse(connectionString)
	if err != nil {
		return nil, fmt.Errorf("invalid connection string format: %w", err)
	}

	// Check if it's a mysql:// URL
	if u.Scheme != "mysql" {
		return nil, fmt.Errorf("connection string must use mysql:// scheme, got: %s", u.Scheme)
	}

	// Extract user and password
	var user, pass string
	if u.User != nil {
		user = u.User.Username()
		if p, ok := u.User.Password(); ok {
			pass = p
		}
	}

	if user == "" {
		return nil, fmt.Errorf("username is required in connection string")
	}

	// Extract host and port
	port := u.Port()
	if port == "" {
		port = "3306" // Default MySQL port
	}

	// Extract database name
	database := strings.TrimPrefix(u.Path, "/")
	if database == "" {
		return nil, fmt.Errorf("database name is required in connection string")
	}

	// Let the driver read the query parameters, with the address in the string
	// it reads: for tls=true it verifies the certificate against the host name
	// it finds there, and sets that name when it normalizes, so the address
	// can't be filled in afterwards. The parameters go back in escaped, since
	// the driver takes the last "/" as the end of the address.
	addr := net.JoinHostPort(u.Hostname(), port)
	cfg, err := mysql.ParseDSN("tcp(" + addr + ")/?" + u.Query().Encode())
	if err != nil {
		return nil, err
	}
	cfg.User = user
	cfg.Passwd = pass
	cfg.DBName = database

	// A check must never read a file off the server to send to the monitor's
	// MySQL server, whatever the connection string asks: the server is the one
	// the monitor's author picked, and it drives LOAD DATA LOCAL INFILE. The
	// driver reads a local file only for AllowAllFiles or a path registered with
	// mysql.RegisterLocalFile, and Peekaping registers none, so clearing this
	// leaves no file the server can request. A rogue server's INFILE request is
	// then refused with "local file '...' is not registered".
	cfg.AllowAllFiles = false

	return cfg, nil
}

func (m *MySQLExecutor) Execute(ctx context.Context, monitor *Monitor, proxyModel *Proxy) *Result {
	cfgAny, err := m.Unmarshal(monitor.Config)
	if err != nil {
		return DownResult(err, time.Now(), time.Now())
	}
	cfg := cfgAny.(*MySQLConfig)

	startTime := time.Now()

	// Validate configuration before execution
	if err := ValidateConnectionString(cfg.ConnectionString, []string{"mysql"}); err != nil {
		return DownResult(fmt.Errorf("connection string validation failed: %w", err), startTime, time.Now())
	}

	query := cfg.Query
	if query == "" || strings.TrimSpace(query) == "" {
		query = "SELECT 1"
	} else {
		// Validate query before execution
		if err := m.validateQuery(query); err != nil {
			return DownResult(fmt.Errorf("query validation failed: %w", err), startTime, time.Now())
		}
	}

	message, err := m.mysqlQuery(ctx, cfg.ConnectionString, query, time.Duration(monitor.Timeout)*time.Second)
	endTime := time.Now()

	if err != nil {
		m.logger.Infof("MySQL query failed: %s, %s", monitor.Name, err.Error())
		return &Result{
			Status:    shared.MonitorStatusDown,
			Message:   fmt.Sprintf("MySQL query failed: %v", err),
			StartTime: startTime,
			EndTime:   endTime,
		}
	}

	ping := endTime.Sub(startTime).Milliseconds()
	m.logger.Debugf("MySQL query successful: %s, ping: %dms", monitor.Name, ping)
	return &Result{
		Status:    shared.MonitorStatusUp,
		Message:   fmt.Sprintf("Query successful, ping: %dms, %s", ping, message),
		StartTime: startTime,
		EndTime:   endTime,
	}
}

func (m *MySQLExecutor) mysqlQuery(ctx context.Context, connectionString, query string, timeout time.Duration) (string, error) {
	// Parse the mysql:// URL format into the driver's configuration
	cfg, err := m.parseMySQLURL(connectionString)
	if err != nil {
		return "", fmt.Errorf("failed to parse MySQL connection string: %w", err)
	}

	// Dial through the guard (see hasGuard). The driver would look up a network name that is
	// registered for the whole process; the DialFunc of this configuration is the guard's alone, and
	// it gets the network too, so a Unix socket is refused while the guard is on.
	if m.hasGuard() {
		cfg.DialFunc = m.guard.DialContext
	}

	// Open connection
	connector, err := mysql.NewConnector(cfg)
	if err != nil {
		return "", fmt.Errorf("failed to open MySQL connection: %w", err)
	}
	db := sql.OpenDB(connector)
	defer db.Close()

	// Set connection timeout using the monitor's configured timeout
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// Test connection
	if err := db.PingContext(ctx); err != nil {
		return "", fmt.Errorf("failed to ping MySQL database: %w", err)
	}

	// Execute query
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return "", fmt.Errorf("failed to execute query: %w", err)
	}
	defer rows.Close()

	// Count rows
	rowCount := 0
	for rows.Next() {
		rowCount++
	}

	if err := rows.Err(); err != nil {
		return "", fmt.Errorf("error while iterating rows: %w", err)
	}

	return fmt.Sprintf("Rows: %d", rowCount), nil
}
