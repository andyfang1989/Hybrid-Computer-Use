package transport

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"time"

	"github.com/microsoft/Hybrid-Computer-Use/computer-use/internal/contract"
)

// daemonClient is one connection to the daemon. The CLI and an attached MCP
// server use it; the Python SDK speaks the same line protocol.
type daemonClient struct {
	conn   net.Conn
	reader *bufio.Reader
	nextID int
	hello  map[string]any
	// socket, session and autoStart are set by connectDaemon, so request can
	// reconnect after the daemon goes away. A client from dialDaemon alone
	// never reconnects.
	socket    string
	session   string
	autoStart bool
}

// errDaemonUnavailable marks failures to reach or start the daemon.
var errDaemonUnavailable = errors.New("daemon unavailable")

func dialDaemon(socket string) (*daemonClient, error) {
	conn, err := net.DialTimeout("unix", socket, 2*time.Second)
	if err != nil {
		return nil, err
	}
	return &daemonClient{conn: conn, reader: bufio.NewReaderSize(conn, 64*1024)}, nil
}

// connectDaemon connects to the daemon for this desktop, starting it when
// no daemon answers, and says hello. session "" lets the daemon assign a
// per-connection session.
//
// A daemon that reaches its idle timeout can stop after a client's dial
// succeeded but before it accepted the connection; hello then sees the
// connection close. connectDaemon tries once more, which starts a fresh
// daemon when autoStart is set.
func connectDaemon(socket, session string, autoStart bool) (*daemonClient, error) {
	client, err := openDaemon(socket, session, autoStart)
	if errors.Is(err, errDaemonUnavailable) && autoStart {
		client, err = openDaemon(socket, session, autoStart)
	}
	if err != nil {
		return nil, err
	}
	client.socket, client.session, client.autoStart = socket, session, autoStart
	return client, nil
}

// openDaemon makes one connection attempt for connectDaemon.
func openDaemon(socket, session string, autoStart bool) (*daemonClient, error) {
	client, err := dialDaemon(socket)
	if err != nil && autoStart {
		client, err = startDaemon(socket)
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errDaemonUnavailable, err)
	}
	params := map[string]any{"display": environmentDisplay(os.Environ())}
	if session != "" {
		params["session"] = session
	}
	var hello map[string]any
	if err := client.request("hello", params, &hello); err != nil {
		client.close()
		return nil, err
	}
	if fmt.Sprint(hello["contract_version"]) != contract.ContractVersion {
		client.close()
		return nil, fmt.Errorf("daemon contract %v differs from this client (%s); stop the daemon "+
			"(computer-use daemon stop) and retry", hello["contract_version"], contract.ContractVersion)
	}
	client.hello = hello
	return client, nil
}

func (c *daemonClient) close() {
	if c != nil && c.conn != nil {
		c.conn.Close()
	}
}

// request sends one JSON-RPC request and decodes its result into out, which
// may be a *json.RawMessage to keep the bytes.
//
// When the daemon closed the connection (it was stopped or restarted), a
// client from connectDaemon reconnects once and sends the request again.
// Only the connection is retried: the daemon's request_id store answers a
// repeated call with the stored result, so a retry does not repeat input.
// An attached MCP server therefore survives a daemon restart instead of
// failing every later call.
func (c *daemonClient) request(method string, params any, out any) error {
	err := c.exchange(method, params, out)
	if !errors.Is(err, errDaemonUnavailable) || c.socket == "" {
		return err
	}
	c.close()
	if fresh, err := connectDaemon(c.socket, c.session, c.autoStart); err == nil {
		c.conn, c.reader, c.nextID, c.hello = fresh.conn, fresh.reader, fresh.nextID, fresh.hello
		return c.exchange(method, params, out)
	}
	return err
}

// exchange writes one request and reads its response on the current
// connection.
func (c *daemonClient) exchange(method string, params any, out any) error {
	c.nextID++
	message, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": c.nextID, "method": method, "params": params,
	})
	if err != nil {
		return err
	}
	if _, err := c.conn.Write(append(message, '\n')); err != nil {
		return fmt.Errorf("%w: %v", errDaemonUnavailable, err)
	}
	line, err := c.reader.ReadBytes('\n')
	if err != nil {
		return fmt.Errorf("%w: connection closed: %v", errDaemonUnavailable, err)
	}
	var response struct {
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(line, &response); err != nil {
		return err
	}
	if response.Error != nil {
		return &daemonRPCError{code: response.Error.Code, message: response.Error.Message}
	}
	if raw, ok := out.(*json.RawMessage); ok {
		*raw = response.Result
		return nil
	}
	decoder := json.NewDecoder(strings.NewReader(string(response.Result)))
	decoder.UseNumber()
	return decoder.Decode(out)
}

type daemonRPCError struct {
	code    int
	message string
}

func (e *daemonRPCError) Error() string { return e.message }

// daemonLive reports whether a daemon answers on socket.
func daemonLive(socket string) bool {
	conn, err := net.DialTimeout("unix", socket, 200*time.Millisecond)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}
