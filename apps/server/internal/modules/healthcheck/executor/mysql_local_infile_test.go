package executor

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"peekaping/internal/modules/shared"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// startFileRequestingMySQL runs a MySQL server that answers every query by asking the client for
// the file at path, as the server of a LOAD DATA LOCAL INFILE does. It returns the server's address
// and a channel that gets what the client sent for each request.
func startFileRequestingMySQL(t *testing.T, path string) (addr string, sent <-chan []byte) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })

	received := make(chan []byte, 16)
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go serveFileRequestingMySQL(conn, path, received)
		}
	}()
	return listener.Addr().String(), received
}

func serveFileRequestingMySQL(conn net.Conn, path string, received chan<- []byte) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	reader := bufio.NewReader(conn)

	const (
		comQuit  = 0x01
		comQuery = 0x03
	)
	// Capabilities: long password, connect with database, local files, protocol 4.1, transactions,
	// secure connection and plugin auth
	const capabilities = uint32(0x1 | 0x8 | 0x80 | 0x200 | 0x2000 | 0x8000 | 0x80000)
	ok := []byte{0x00, 0x00, 0x00, 0x02, 0x00, 0x00, 0x00}

	hello := append([]byte{10}, "8.0.0\x00"...)
	hello = binary.LittleEndian.AppendUint32(hello, 1) // connection id
	hello = append(hello, "12345678\x00"...)           // first part of the challenge
	hello = binary.LittleEndian.AppendUint16(hello, uint16(capabilities&0xffff))
	hello = append(hello, 45, 2, 0) // utf8mb4, autocommit
	hello = binary.LittleEndian.AppendUint16(hello, uint16(capabilities>>16))
	hello = append(hello, 21)
	hello = append(hello, make([]byte, 10)...)
	hello = append(hello, "123456789012\x00mysql_native_password\x00"...)
	if writeMySQLPacket(conn, 0, hello) != nil {
		return
	}
	if _, _, err := readMySQLPacket(reader); err != nil { // the login
		return
	}
	if writeMySQLPacket(conn, 2, ok) != nil {
		return
	}

	for {
		_, command, err := readMySQLPacket(reader)
		if err != nil || len(command) == 0 || command[0] == comQuit {
			return
		}
		sequence := byte(0)
		if command[0] == comQuery {
			if writeMySQLPacket(conn, 1, append([]byte{0xfb}, path...)) != nil {
				return
			}
			var content []byte
			for { // the file's content ends with an empty packet
				var part []byte
				if sequence, part, err = readMySQLPacket(reader); err != nil {
					return
				}
				if len(part) == 0 {
					break
				}
				content = append(content, part...)
			}
			received <- content
		}
		if writeMySQLPacket(conn, sequence+1, ok) != nil {
			return
		}
	}
}

func writeMySQLPacket(w io.Writer, sequence byte, payload []byte) error {
	header := []byte{byte(len(payload)), byte(len(payload) >> 8), byte(len(payload) >> 16), sequence}
	_, err := w.Write(append(header, payload...))
	return err
}

func readMySQLPacket(r io.Reader) (sequence byte, payload []byte, err error) {
	var header [4]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return 0, nil, err
	}
	payload = make([]byte, int(header[0])|int(header[1])<<8|int(header[2])<<16)
	_, err = io.ReadFull(r, payload)
	return header[3], payload, err
}

func mysqlConfigJSON(t *testing.T, connectionString string) string {
	t.Helper()
	config, err := json.Marshal(MySQLConfig{ConnectionString: connectionString, Query: "SELECT 1"})
	require.NoError(t, err)
	return string(config)
}

// A MySQL server can ask the client for any file by name, so a check must never send one,
// whatever the connection string says: the server is the one the monitor's author picked.
func TestMySQLExecutor_Execute_NeverSendsALocalFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "secret")
	require.NoError(t, os.WriteFile(path, []byte("content of a local file"), 0o600))

	for _, query := range []string{
		"",
		"?allowAllFiles=true",
		"?allowAllFiles=1",
		"?allowAllFiles=TRUE",
		"?allowAllFiles=false&allowAllFiles=true",
		"?allowAllFiles=true&allowAllFiles=false",
		"?allow%41llFiles=%74rue",
		"?charset=utf8mb4&allowAllFiles=true",
	} {
		t.Run(query, func(t *testing.T) {
			addr, sent := startFileRequestingMySQL(t, path)
			executor := NewMySQLExecutor(zap.NewNop().Sugar())

			result := executor.Execute(context.Background(), &Monitor{
				Type:    "mysql",
				Name:    "mysql",
				Timeout: 5,
				Config:  mysqlConfigJSON(t, "mysql://user:pass@"+addr+"/db"+query),
			}, nil)

			require.NotNil(t, result)
			assert.Equal(t, shared.MonitorStatusDown, result.Status, result.Message)
			// The check must have reached the server's file request and sent no
			// file. Wait for it rather than reading what happens to be buffered, so
			// a handshake that never gets that far fails the test instead of passing
			// without exercising the protection.
			select {
			case content := <-sent:
				assert.Empty(t, string(content), "the check sent a local file to the server")
			case <-time.After(5 * time.Second):
				t.Fatal("the check never reached the server's file request")
			}
			// And it failed for the right reason: the driver refused the file, not
			// an unrelated connection error.
			assert.Contains(t, result.Message, "not registered", result.Message)
		})
	}
}
