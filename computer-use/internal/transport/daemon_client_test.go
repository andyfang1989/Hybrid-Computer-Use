package transport

import (
	"net"
	"sync"
	"testing"
	"time"

	"github.com/microsoft/Hybrid-Computer-Use/computer-use/internal/contract"
	"github.com/microsoft/Hybrid-Computer-Use/computer-use/internal/core"
)

// trackingListener records the connections it accepts, so a test can drop
// them the way an exiting daemon does. closeNext closes that many accepted
// connections at once, as a daemon that stops right after a client's dial.
type trackingListener struct {
	net.Listener
	mu        sync.Mutex
	conns     []net.Conn
	closeNext int
}

func (l *trackingListener) Accept() (net.Conn, error) {
	for {
		conn, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		l.mu.Lock()
		if l.closeNext > 0 {
			l.closeNext--
			l.mu.Unlock()
			conn.Close()
			continue
		}
		l.conns = append(l.conns, conn)
		l.mu.Unlock()
		return conn, nil
	}
}

func (l *trackingListener) dropAll() {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, conn := range l.conns {
		conn.Close()
	}
	l.conns = nil
}

// serveTrackedDaemon serves a fake desktop on socket through a tracking
// listener. done closes when serve has returned and removed the socket.
func serveTrackedDaemon(t *testing.T, socket string) (*daemon, *trackingListener, chan struct{}) {
	t.Helper()
	server := newDaemon(socket, core.NewDesktopState(newFakeDesktopBackend()), []string{"DISPLAY=:9"}, time.Minute)
	if err := server.listen(); err != nil {
		t.Fatal(err)
	}
	listener := &trackingListener{Listener: server.listener}
	server.listener = listener
	done := make(chan struct{})
	go func() {
		_ = server.serve()
		close(done)
	}()
	t.Cleanup(func() {
		server.stop()
		listener.dropAll()
		<-done
	})
	return server, listener, done
}

// A daemon that closes the connection during hello, as one stopping at its
// idle timeout does, costs the client one more attempt, not the call.
func TestConnectDaemonRetriesWhenHelloLosesTheDaemon(t *testing.T) {
	t.Setenv("COMPUTER_USE_ERROR_CONTEXT", "off")
	socket := shortSocket(t)
	_, listener, _ := serveTrackedDaemon(t, socket)
	listener.mu.Lock()
	listener.closeNext = 1
	listener.mu.Unlock()
	client, err := connectDaemon(socket, "", true)
	if err != nil {
		t.Fatal(err)
	}
	defer client.close()
	if id, _ := client.hello["instance_id"].(string); id == "" {
		t.Fatalf("hello: %v", client.hello)
	}
}

// An attached client keeps working after its daemon is restarted: the next
// request reconnects to the new daemon.
func TestDaemonClientReconnectsAfterDaemonRestart(t *testing.T) {
	t.Setenv("COMPUTER_USE_ERROR_CONTEXT", "off")
	socket := shortSocket(t)
	first, firstListener, firstDone := serveTrackedDaemon(t, socket)
	client, err := connectDaemon(socket, "mcp", false)
	if err != nil {
		t.Fatal(err)
	}
	defer client.close()
	before := client.hello["instance_id"]
	apps := map[string]any{"tool": contract.PublicToolAX, "args": map[string]any{"mode": "apps"}, "format": contract.FormatRecords}
	var record core.Record
	if err := client.request("call", apps, &record); err != nil || !record.OK {
		t.Fatalf("before the restart: %+v %v", record, err)
	}
	first.stop()
	firstListener.dropAll()
	<-firstDone
	serveTrackedDaemon(t, socket)
	record = core.Record{}
	if err := client.request("call", apps, &record); err != nil || !record.OK {
		t.Fatalf("after the restart: %+v %v", record, err)
	}
	if client.hello["instance_id"] == before {
		t.Fatal("the client did not reconnect to the new daemon")
	}
}
