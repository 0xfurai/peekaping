package config

import (
	"database/sql/driver"
	"net"
	"net/url"

	"github.com/go-sql-driver/mysql"
)

// DBConnection is the part of the database settings a connection is made from. A URI replaces
// the rest.
type DBConnection struct {
	Host, Port, Name, User, Pass, SSLMode, URI string
}

// DBConnection is the connection part of the settings.
func (c *Config) DBConnection() DBConnection {
	return DBConnection{Host: c.DBHost, Port: c.DBPort, Name: c.DBName, User: c.DBUser, Pass: c.DBPass, SSLMode: c.DBSSLMode, URI: c.DBUri}
}

// DBConnection is the connection part of the settings.
func (c *DBConfig) DBConnection() DBConnection {
	return DBConnection{Host: c.DBHost, Port: c.DBPort, Name: c.DBName, User: c.DBUser, Pass: c.DBPass, SSLMode: c.DBSSLMode, URI: c.DBUri}
}

// hostPort is the address of the host. An IPv6 host is written with or without brackets in
// DB_HOST ("[::1]" worked when the string was built by hand), and JoinHostPort adds its own.
func (c DBConnection) hostPort() string {
	host := c.Host
	if len(host) >= 2 && host[0] == '[' && host[len(host)-1] == ']' {
		host = host[1 : len(host)-1]
	}
	return net.JoinHostPort(host, c.Port)
}

// PostgresDSN is the PostgreSQL connection string, which both the server and the migration
// runner connect with. The user and the password are escaped, so a value such as "p@ss:w/rd#1?"
// keeps its meaning. searchPath, when it is not empty, is added as the search_path option. A URI
// is returned as it is: it is the operator's, who escapes it.
func PostgresDSN(c DBConnection, searchPath string) string {
	if c.URI != "" {
		return c.URI
	}
	query := "sslmode=" + url.QueryEscape(PostgresSSLMode(c.SSLMode))
	if searchPath != "" {
		query += "&search_path=" + url.QueryEscape(searchPath)
	}
	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(c.User, c.Pass),
		Host:     c.hostPort(),
		Path:     "/" + c.Name,
		RawPath:  "/" + url.PathEscape(c.Name),
		RawQuery: query,
	}
	return u.String()
}

// MySQLConfig is the MySQL connection, which both the server and the migration runner connect
// with, through mysql.NewConnector. It is not a DSN, since the driver's DSN has no escaping: a
// ':' in the user name can't be written in one. A URI is parsed as it is, as the driver parses
// a DSN it opens.
func MySQLConfig(c DBConnection) (*mysql.Config, error) {
	if c.URI != "" {
		return mysql.ParseDSN(c.URI)
	}
	cfg := mysql.NewConfig()
	cfg.User = c.User
	cfg.Passwd = c.Pass
	cfg.Net = "tcp"
	cfg.Addr = c.hostPort()
	cfg.DBName = c.Name
	cfg.ParseTime = true
	return cfg, nil
}

// MySQLConnector is what sql.OpenDB opens MySQL with.
func MySQLConnector(c DBConnection) (driver.Connector, error) {
	cfg, err := MySQLConfig(c)
	if err != nil {
		return nil, err
	}
	return mysql.NewConnector(cfg)
}
