package kumaimport

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"strconv"
	"strings"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// maxCell is the longest value, and the longest row, that SQLite may read from the file, and maxRead
// what all the rows read may add up to. A setup of thousands of monitors is a few megabytes.
const (
	maxCell = 16 << 20
	maxRead = 64 << 20
	// maxRows is the most rows a table may have. The ones that are read hold a setup, not its history.
	maxRows = 20_000
)

// row is one row of a table: the value of each column that was asked for and that the table has. A
// column that this version of Kuma doesn't have reads as an empty one.
type row map[string]any

// text is a column as a string, without what a database can't store: "" for NULL
func (r row) text(column string) string {
	switch v := r[column].(type) {
	case string:
		return strings.ReplaceAll(strings.ToValidUTF8(v, ""), "\x00", "")
	case []byte:
		return row{column: string(v)}.text(column)
	case int64:
		return strconv.FormatInt(v, 10)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(v)
	}
	return ""
}

// integer is a column as a whole number, a fraction cut off: 0 for NULL and for what isn't a number
func (r row) integer(column string) int {
	switch v := r[column].(type) {
	case int64:
		return int(v)
	case bool:
		if v {
			return 1
		}
		return 0
	}
	f, err := strconv.ParseFloat(r.text(column), 64)
	if err != nil || f > 1<<31 || f < -(1<<31) {
		return 0
	}
	return int(f)
}

// flag is a BOOLEAN column
func (r row) flag(column string) bool { return r.integer(column) != 0 || r.text(column) == "true" }

// null reports whether the column is NULL or missing
func (r row) null(column string) bool { return r[column] == nil }

// decode reads a column that holds JSON. An empty column leaves into as it is.
func (r row) decode(column string, into any) error {
	if text := r.text(column); text != "" {
		return json.Unmarshal([]byte(text), into)
	}
	return nil
}

// ref is the row's id, which is its ref in the document
func (r row) ref() string { return r.text("id") }

// source reads tables of an uploaded database
type source struct {
	conn *sql.Conn
	read int
}

// sqliteHeader starts every SQLite database
const sqliteHeader = "SQLite format 3\x00"

func checkHeader(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	header := make([]byte, len(sqliteHeader))
	if _, err := io.ReadFull(file, header); err != nil || string(header) != sqliteHeader {
		return ErrNotKuma
	}
	return nil
}

// sourceDSN opens the file so that nothing in it can act. immutable reads a database that was in
// WAL mode without its -wal file and makes no file beside it. With trusted_schema off, no function
// in the file's schema can do more than compute.
func sourceDSN(path string) string {
	query := url.Values{
		"mode":      {"ro"},
		"immutable": {"1"},
		"_pragma":   {"query_only(ON)", "trusted_schema(OFF)", "cell_size_check(ON)", "mmap_size(0)"},
	}
	return (&url.URL{Scheme: "file", Opaque: (&url.URL{Path: path}).EscapedPath(), RawQuery: query.Encode()}).String()
}

// withSource opens the database at path for as long as fn runs
func withSource(ctx context.Context, path string, fn func(*source) error) error {
	if err := checkHeader(path); err != nil {
		return err
	}
	db, err := sql.Open("sqlite", sourceDSN(path))
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	conn, err := db.Conn(ctx)
	if err != nil {
		return damaged(ctx, err)
	}
	defer func() { _ = conn.Close() }()
	if _, err := sqlite.Limit(conn, sqlite3.SQLITE_LIMIT_LENGTH, maxCell); err != nil {
		return err
	}
	return fn(&source{conn: conn})
}

// damaged turns an error of SQLite into the refusal of the file, and leaves the end of the request
// as it is
func damaged(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var failure *sqlite.Error
	if errors.As(err, &failure) && failure.Code()&0xff == sqlite3.SQLITE_TOOBIG {
		return fmt.Errorf("%w: %s", ErrTooLarge, err)
	}
	return fmt.Errorf("%w: %s", ErrDamaged, err)
}

// tables are the names of the ordinary tables. A view or a virtual table runs SQL of the file's
// own when it is read, so neither counts as a table.
func (s *source) tables(ctx context.Context) (map[string]bool, error) {
	rows, err := s.conn.QueryContext(ctx, `SELECT name FROM sqlite_master WHERE type = 'table' AND sql NOT LIKE 'CREATE VIRTUAL%'`)
	if err != nil {
		return nil, damaged(ctx, err)
	}
	defer func() { _ = rows.Close() }()
	names := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, damaged(ctx, err)
		}
		names[name] = true
	}
	if err := rows.Err(); err != nil {
		return nil, damaged(ctx, err)
	}
	return names, nil
}

// columns are those of the wanted columns that the table stores. A generated one runs an expression
// of the file's own, so it doesn't count.
func (s *source) columns(ctx context.Context, table string, wanted []string) ([]string, error) {
	rows, err := s.conn.QueryContext(ctx, `SELECT name FROM pragma_table_xinfo(?) WHERE hidden = 0`, table)
	if err != nil {
		return nil, damaged(ctx, err)
	}
	defer func() { _ = rows.Close() }()
	has := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, damaged(ctx, err)
		}
		has[name] = true
	}
	if err := rows.Err(); err != nil {
		return nil, damaged(ctx, err)
	}
	columns := []string{}
	for _, column := range wanted {
		if has[column] {
			columns = append(columns, column)
		}
	}
	return columns, nil
}

// rows reads the wanted columns of every row of a table, in the order of their ids. Table and
// columns are names of this package, never of the file.
func (s *source) rows(ctx context.Context, table string, wanted []string) ([]row, error) {
	columns, err := s.columns(ctx, table, wanted)
	if err != nil || len(columns) == 0 {
		return nil, err
	}
	// The unary plus makes each column an expression, so that the driver hands over what is stored
	// and doesn't parse it by the type the file declares
	query := `SELECT +"` + strings.Join(columns, `", +"`) + `" FROM "` + table + `" ORDER BY rowid`
	found, err := s.conn.QueryContext(ctx, query)
	if err != nil {
		return nil, damaged(ctx, err)
	}
	defer func() { _ = found.Close() }()
	var all []row
	ids := map[string]bool{}
	for found.Next() {
		r, err := s.scan(found, columns)
		if errors.Is(err, ErrTooLarge) {
			return nil, err
		}
		if err != nil {
			return nil, damaged(ctx, err)
		}
		if err := checkID(r, ids); err != nil {
			return nil, err
		}
		all = append(all, r)
	}
	if err := found.Err(); err != nil {
		return nil, damaged(ctx, err)
	}
	return all, nil
}

// checkID adds the row's id to the ones seen in its table. Every table that is read has an id, which
// Kuma's schema keeps unique, and the walks through the groups and the links rely on it.
func checkID(r row, seen map[string]bool) error {
	ref := r.ref()
	if ref == "" || seen[ref] {
		return ErrDamaged
	}
	if len(seen) == maxRows {
		return ErrTooLarge
	}
	seen[ref] = true
	return nil
}

// scan reads one row and counts it into what the file has been read for
func (s *source) scan(found *sql.Rows, columns []string) (row, error) {
	values, pointers := make([]any, len(columns)), make([]any, len(columns))
	for i := range values {
		pointers[i] = &values[i]
	}
	if err := found.Scan(pointers...); err != nil {
		return nil, err
	}
	r := make(row, len(columns))
	for i, column := range columns {
		r[column] = values[i]
		s.read += 16 // what a value costs at the least, so that empty rows count too
		switch v := values[i].(type) {
		case string:
			s.read += len(v)
		case []byte:
			s.read += len(v)
		}
	}
	if s.read > maxRead {
		return nil, ErrTooLarge
	}
	return r, nil
}

// count is the number of rows of a table
func (s *source) count(ctx context.Context, table string) (int, error) {
	var n int
	if err := s.conn.QueryRowContext(ctx, `SELECT count(*) FROM "`+table+`"`).Scan(&n); err != nil {
		return 0, damaged(ctx, err)
	}
	return n, nil
}

// quickCheck has SQLite walk the pages of a table, which finds damage that reading the rows may
// pass over. The history isn't checked: it isn't read.
func (s *source) quickCheck(ctx context.Context, table string) error {
	var answer string
	if err := s.conn.QueryRowContext(ctx, `SELECT quick_check FROM pragma_quick_check(?)`, table).Scan(&answer); err != nil {
		return damaged(ctx, err)
	}
	if answer != "ok" {
		return fmt.Errorf("%w: table %s: %s", ErrDamaged, table, answer)
	}
	return nil
}
