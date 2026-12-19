package transport

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/microsoft/Hybrid-Computer-Use/computer-use/internal/contract"
)

// countingReader counts the bytes readMessage pulled from its source.
type countingReader struct {
	source io.Reader
	read   int
}

func (r *countingReader) Read(p []byte) (int, error) {
	n, err := r.source.Read(p)
	r.read += n
	return n, err
}

func TestReadMessageReturnsOneLine(t *testing.T) {
	reader := bufio.NewReaderSize(strings.NewReader("{\"a\":1}\n{\"b\":2}\n"), 64*1024)
	first, err := readMessage(reader)
	if err != nil || string(first) != "{\"a\":1}\n" {
		t.Fatalf("first=%q err=%v", first, err)
	}
	second, err := readMessage(reader)
	if err != nil || string(second) != "{\"b\":2}\n" {
		t.Fatalf("second=%q err=%v", second, err)
	}
	if _, err := readMessage(reader); err != io.EOF {
		t.Fatalf("after the last line: %v", err)
	}
}

// A client that never sends a newline cannot keep the server reading: the
// reader stops soon after the limit instead of scanning the whole stream.
func TestReadMessageStopsAtTheLimit(t *testing.T) {
	source := &countingReader{source: strings.NewReader(strings.Repeat("x", 8*contract.MaxMCPMessageBytes))}
	_, err := readMessage(bufio.NewReaderSize(source, 64*1024))
	if !errors.Is(err, errMessageTooLarge) {
		t.Fatalf("err=%v", err)
	}
	if source.read > contract.MaxMCPMessageBytes+64*1024 {
		t.Fatalf("read %d bytes of an oversized message", source.read)
	}
}

// The daemon answers an oversized message with the same error as the stdio
// server and keeps serving the connection.
func TestDaemonAnswersOversizedMessageAndKeepsServing(t *testing.T) {
	_, _, socket := startInProcessDaemon(t, time.Minute)
	conn, err := net.Dial("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	oversized := `{"jsonrpc":"2.0","id":1,"method":"call","params":{"x":"` +
		strings.Repeat("x", contract.MaxMCPMessageBytes) + `"}}` + "\n"
	status := `{"jsonrpc":"2.0","id":2,"method":"status","params":{}}` + "\n"
	go func() { _, _ = conn.Write([]byte(oversized + status)) }()
	reader := bufio.NewReader(conn)
	var responses []map[string]any
	for len(responses) < 2 {
		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		line, err := reader.ReadBytes('\n')
		if err != nil {
			t.Fatalf("after %d responses: %v", len(responses), err)
		}
		var response map[string]any
		if err := json.Unmarshal(line, &response); err != nil {
			t.Fatal(err)
		}
		responses = append(responses, response)
	}
	tooLarge, _ := responses[0]["error"].(map[string]any)
	if tooLarge == nil || tooLarge["code"] != float64(-32600) ||
		!strings.Contains(tooLarge["message"].(string), "exceeds") {
		t.Fatalf("oversized message: %v", responses[0])
	}
	if responses[1]["id"] != float64(2) || responses[1]["result"] == nil {
		t.Fatalf("request after the oversized one: %v", responses[1])
	}
}
