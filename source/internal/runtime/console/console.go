// Package console implements the framed protocol on the local supervisor
// Unix socket. Framing: 4-byte big-endian length + JSON message. Message
// sizes are limited; slow clients are disconnected without blocking the game server.
package console

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/host"
	"github.com/Chansovisoth/Bonghos/internal/limits"
	"github.com/Chansovisoth/Bonghos/internal/minecraft"
	"github.com/Chansovisoth/Bonghos/internal/supervisor"
)

const maxFrame = 64 * 1024

// Message types exchanged on the socket.
type Message struct {
	Type        string           `json:"type"` // hello | history | line | status | command | internal_command | error | ok
	Line        string           `json:"line,omitempty"`
	Lines       []string         `json:"lines,omitempty"`
	MoreHistory bool             `json:"more_history,omitempty"`
	State       string           `json:"state,omitempty"`
	Command     string           `json:"command,omitempty"`
	Error       string           `json:"error,omitempty"`
	Auth        string           `json:"auth,omitempty"`
	RequestOnly bool             `json:"request_only,omitempty"`
	Match       string           `json:"match,omitempty"`
	Limits      *limits.Settings `json:"limits,omitempty"`
}

func writeFrame(w io.Writer, m *Message) error {
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if len(data) > maxFrame && len(m.Line) > maxFrame/2 {
		// One over-long console line must not drop the whole panel
		// console connection; send it clipped instead.
		clipped := *m
		clipped.Line = m.Line[:maxFrame/2] + " …[truncated]"
		data, err = json.Marshal(&clipped)
		if err != nil {
			return err
		}
	}
	if len(data) > maxFrame {
		return errors.New("frame too large")
	}
	frame := make([]byte, 4+len(data))
	binary.BigEndian.PutUint32(frame[:4], uint32(len(data)))
	copy(frame[4:], data)
	_, err = w.Write(frame)
	return err
}

// frameConn serializes frame writes on one connection. The command
// goroutine (error/ok replies) and the live-line writer loop share the
// socket; without a mutex their frames can interleave and corrupt the
// stream, and the write deadline races with them.
type frameConn struct {
	conn net.Conn
	mu   sync.Mutex
}

func (f *frameConn) write(m *Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	_ = f.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	defer f.conn.SetWriteDeadline(time.Time{})
	return writeFrame(f.conn, m)
}

// historyChunkBytes keeps each replayed history frame well inside maxFrame,
// leaving room for the JSON envelope around the lines.
const historyChunkBytes = maxFrame / 2

// writeHistory replays buffered console lines in frames small enough to send.
// A modded server's boot output does not fit in one frame: sending it as a
// single message meant the write failed and the client silently received no
// backlog at all. An over-long individual line is truncated rather than
// dropping its chunk, because slightly clipped output beats an empty console.
func writeHistory(conn *frameConn, history []string) error {
	if len(history) == 0 {
		return conn.write(&Message{Type: "history", Lines: nil})
	}
	chunk := make([]string, 0, 64)
	size := 0
	flush := func(more bool) error {
		if len(chunk) == 0 {
			return nil
		}
		err := conn.write(&Message{Type: "history", Lines: chunk, MoreHistory: more})
		chunk = chunk[:0]
		size = 0
		return err
	}
	for _, line := range history {
		if len(line) > historyChunkBytes {
			line = line[:historyChunkBytes-16] + " …[truncated]"
		}
		if size+len(line)+8 > historyChunkBytes {
			if err := flush(true); err != nil {
				return err
			}
		}
		chunk = append(chunk, line)
		size += len(line) + 8 // rough JSON overhead per element
	}
	return flush(false)
}

func readFrame(r io.Reader) (*Message, error) {
	var hdr [4]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return nil, err
	}
	n := binary.BigEndian.Uint32(hdr[:])
	if n > maxFrame {
		return nil, errors.New("frame too large")
	}
	data := make([]byte, n)
	if _, err := io.ReadFull(r, data); err != nil {
		return nil, err
	}
	var m Message
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

// ----- server ----------------------------------------------------------------

// Server exposes the supervisor console on the runtime Unix socket.
type Server struct {
	Home     string
	ServerID int64
	Sup      *supervisor.Supervisor

	ln   net.Listener
	auth string // shared token written next to the socket, mode 0600
	mu   sync.Mutex
}

// Start creates the socket (0600, supervisor lifetime only) and serves.
func (s *Server) Start() error {
	sockPath := config.SupervisorSocket(s.Home, s.ServerID)
	// Windows has a named pipe and a token file. Unix also has a
	// filesystem socket that may survive even if its token is missing.
	_, tokenErr := os.Lstat(sockPath + ".token")
	_, socketErr := os.Lstat(sockPath)
	if tokenErr == nil || socketErr == nil {
		if conn, err := host.Dial(sockPath, time.Second); err == nil {
			conn.Close()
			return fmt.Errorf("another supervisor is already listening on %s", sockPath)
		}
		os.Remove(sockPath)
	}
	// per-run auth token: even local clients must present it
	tok := make([]byte, 16)
	if _, err := readRand(tok); err != nil {
		return err
	}
	s.auth = fmt.Sprintf("%x", tok)
	tokPath := sockPath + ".token"
	if err := os.WriteFile(tokPath, []byte(s.auth), 0o600); err != nil {
		return err
	}
	ln, err := host.Listen(sockPath)
	if err != nil {
		return err
	}
	os.Chmod(sockPath, 0o600)
	s.ln = ln
	go s.acceptLoop()
	return nil
}

func readRand(b []byte) (int, error) {
	return rand.Read(b)
}

func (s *Server) Close() {
	if s.ln != nil {
		s.ln.Close()
	}
	sockPath := config.SupervisorSocket(s.Home, s.ServerID)
	os.Remove(sockPath)
	os.Remove(sockPath + ".token")
}

func (s *Server) acceptLoop() {
	for {
		conn, err := s.ln.Accept()
		if err != nil {
			return
		}
		go s.handle(conn)
	}
}

func (s *Server) handle(conn net.Conn) {
	defer conn.Close()
	conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	hello, err := readFrame(conn)
	if err != nil || hello.Type != "hello" || hello.Auth != s.auth {
		writeFrame(conn, &Message{Type: "error", Error: "authentication failed"})
		return
	}
	if hello.RequestOnly {
		s.request(conn)
		return
	}
	conn.SetReadDeadline(time.Time{})

	history, lines, cancel := s.Sup.Subscribe()
	defer cancel()
	frames := &frameConn{conn: conn}

	frames.write(&Message{Type: "status", State: string(s.Sup.State())})

	// History is replayed in chunks. A single frame is capped, and a modded
	// server's boot output does not fit in one: sending it as one frame meant
	// the write failed and the client silently received no backlog at all.
	if err := writeHistory(frames, history); err != nil {
		return
	}

	// Read game console commands.
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			m, err := readFrame(conn)
			if err != nil {
				return
			}
			switch m.Type {
			case "command":
				if err := s.Sup.SendCommand(m.Command); err != nil {
					frames.write(&Message{Type: "error", Error: err.Error()})
				}
			case "internal_command":
				// Bonghos bookkeeping (player polling). The supervisor only
				// hides commands on its own closed list, so this cannot be
				// used to run something invisibly.
				if err := s.Sup.SendInternalCommand(m.Command); err != nil {
					frames.write(&Message{Type: "error", Error: err.Error()})
				}
			case "control":
				// Fixed lifecycle verbs only — never a shell.
				err := s.control(m.Command)
				if err != nil {
					frames.write(&Message{Type: "error", Error: err.Error()})
				} else {
					frames.write(&Message{Type: "ok"})
				}
			}
		}
	}()

	// writer: live lines with backpressure (drop-slow behavior is upstream)
	for {
		select {
		case <-done:
			return
		case line, ok := <-lines:
			if !ok {
				return
			}
			if err := frames.write(&Message{Type: "line", Line: line}); err != nil {
				return // slow or dead client: disconnect without blocking the game server
			}
		}
	}
}

// ----- client ----------------------------------------------------------------

// Client connects the current terminal (or another consumer) to the supervisor.
type Client struct {
	Home string
	conn net.Conn
	// writeMu serializes frames if a caller sends from several goroutines.
	writeMu sync.Mutex
}

func (c *Client) write(m *Message) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	return writeFrame(c.conn, m)
}

// Dial connects and authenticates using the socket token.
func Dial(home string, id int64) (*Client, error) {
	return dial(home, id, false)
}

// dialToken uses the scoped token whenever it exists. Legacy state can
// outlive a migration, and Windows pipes have no filesystem socket entry.
func dialToken(home string, id int64) (string, []byte, error) {
	path := config.SupervisorSocket(home, id)
	token, err := os.ReadFile(path + ".token")
	if id > 0 && errors.Is(err, os.ErrNotExist) {
		if legacy, stateErr := supervisor.LoadPersisted(home); stateErr == nil && legacy.InstanceID == id {
			path = config.SupervisorSocket(home, 0)
			token, err = os.ReadFile(path + ".token")
		}
	}
	return path, token, err
}

func dial(home string, id int64, requestOnly bool) (*Client, error) {
	sockPath, tok, err := dialToken(home, id)
	if err != nil {
		return nil, errors.New("no active supervisor console is available (is the server running?)")
	}
	conn, err := host.Dial(sockPath, 3*time.Second)
	if err != nil {
		return nil, errors.New("no active supervisor console is available (is the server running?)")
	}
	if err := conn.SetWriteDeadline(time.Now().Add(3 * time.Second)); err != nil {
		conn.Close()
		return nil, err
	}
	err = writeFrame(conn, &Message{Type: "hello", Auth: strings.TrimSpace(string(tok)), RequestOnly: requestOnly})
	if err == nil {
		err = conn.SetWriteDeadline(time.Time{})
	}
	if err != nil {
		conn.Close()
		return nil, err
	}
	return &Client{Home: home, conn: conn}, nil
}

func (c *Client) Close() { c.conn.Close() }

// Read returns the next message from the supervisor.
func (c *Client) Read() (*Message, error) { return readFrame(c.conn) }

// Send forwards a game console command.
// Control sends a lifecycle verb (stop | restart | force-stop) to the supervisor.
func (c *Client) Control(verb string) error {
	return c.write(&Message{Type: "control", Command: verb})
}

func (c *Client) Send(cmd string) error {
	return c.write(&Message{Type: "command", Command: cmd})
}

// SendInternal issues a Bonghos bookkeeping command whose echo and reply are
// kept out of the operator's console.
func (c *Client) SendInternal(cmd string) error {
	return c.write(&Message{Type: "internal_command", Command: cmd})
}

// Interactive attaches stdin/stdout of the current terminal to the console.
func (c *Client) Interactive(stdin io.Reader, stdout io.Writer) error {
	go func() {
		// EOF (Ctrl+D on an empty terminal line) ends this console attachment.
		// Closing the client socket also unblocks the reader below.
		defer c.Close()
		sc := newLineScanner(stdin)
		for sc.Scan() {
			line := sc.Text()
			if strings.TrimSpace(line) == "" {
				continue
			}
			if err := c.Send(line); err != nil {
				return
			}
		}
	}()
	for {
		m, err := c.Read()
		if err != nil {
			return nil // supervisor went away (server stopped)
		}
		switch m.Type {
		case "history":
			for _, l := range m.Lines {
				fmt.Fprintln(stdout, l)
			}
		case "line":
			fmt.Fprintln(stdout, m.Line)
		case "status":
			fmt.Fprintf(stdout, "[bonghos] server state: %s\n", m.State)
		case "error":
			fmt.Fprintf(stdout, "[bonghos] %s\n", m.Error)
		}
	}
}

func newLineScanner(r io.Reader) *lineScanner { return &lineScanner{r: r} }

type lineScanner struct {
	r    io.Reader
	buf  []byte
	line string
}

func (s *lineScanner) Scan() bool {
	var out []byte
	one := make([]byte, 1)
	for {
		n, err := s.r.Read(one)
		if n > 0 {
			if one[0] == '\n' {
				s.line = string(out)
				return true
			}
			out = append(out, one[0])
			if len(out) > 4096 {
				s.line = string(out)
				return true
			}
			continue
		}
		if err != nil {
			if len(out) > 0 {
				s.line = string(out)
				return true
			}
			return false
		}
	}
}

func (s *lineScanner) Text() string { return s.line }

// Request sends a single authenticated RPC and waits for application-level
// acknowledgement. A successful socket write alone does not acknowledge a command.
func Request(home string, id int64, kind, command, match string, timeout time.Duration) (*Message, error) {
	c, err := dial(home, id, true)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	_ = c.conn.SetDeadline(time.Now().Add(timeout))
	if err := writeFrame(c.conn, &Message{Type: kind, Command: command, Match: match}); err != nil {
		return nil, err
	}
	msg, err := c.Read()
	if err != nil {
		return nil, err
	}
	if msg.Type == "error" {
		return nil, errors.New(msg.Error)
	}
	if msg.Type != "ok" {
		return nil, errors.New("supervisor did not acknowledge the request")
	}
	return msg, nil
}

// RequestLimits asks a running supervisor to apply new limits live
// (Windows Job Object; Linux scope via systemctl). An older supervisor
// answers "unknown supervisor request", which the panel labels as
// restart-required rather than pretending the change is live.
func RequestLimits(home string, id int64, next limits.Settings, timeout time.Duration) error {
	c, err := dial(home, id, true)
	if err != nil {
		return err
	}
	defer c.Close()
	_ = c.conn.SetDeadline(time.Now().Add(timeout))
	if err := writeFrame(c.conn, &Message{Type: "limits_apply", Limits: &next}); err != nil {
		return err
	}
	msg, err := c.Read()
	if err != nil {
		return err
	}
	if msg.Type == "error" {
		return errors.New(msg.Error)
	}
	if msg.Type != "ok" {
		return errors.New("supervisor did not acknowledge the request")
	}
	return nil
}

func (s *Server) request(conn net.Conn) {
	_ = conn.SetDeadline(time.Now().Add(10 * time.Minute))
	m, err := readFrame(conn)
	if err != nil {
		return
	}
	result := &Message{Type: "ok"}
	switch m.Type {
	case "history":
		history, _, cancel := s.Sup.Subscribe()
		cancel()
		result.Lines = history
		for {
			frame, _ := json.Marshal(result)
			if len(frame) <= maxFrame || len(result.Lines) == 0 {
				break
			}
			result.Lines = result.Lines[1:]
		}
	case "command":
		if m.Match == "" {
			err = s.Sup.SendCommand(m.Command)
		} else {
			err = s.waitCommand(m.Command, m.Match)
		}
	case "command_wait":
		// Plain substring confirmation for games whose console lines
		// are not Java-formatted (Bedrock save hold/resume). The
		// command is still a fixed Bonghos verb, never user input.
		result.Line, err = s.waitPlain(m.Command, m.Match)
	case "bedrock_save_query":
		result.Lines, err = s.bedrockSaveQuery()
	case "internal_command":
		err = s.Sup.SendInternalCommand(m.Command)
	case "player_list":
		result.Line, err = s.Sup.ListPlayerLine()
	case "limits_apply":
		if m.Limits == nil {
			err = errors.New("limits_apply requires limits")
		} else {
			err = s.Sup.ApplyLimitsLive(*m.Limits)
		}
	case "control":
		err = s.control(m.Command)
	default:
		err = errors.New("unknown supervisor request")
	}
	if err != nil {
		result.Type = "error"
		result.Error = err.Error()
	}
	_ = writeFrame(conn, result)
}

func (s *Server) control(verb string) error {
	switch verb {
	case "drain":
		return s.Sup.Drain()
	case "stop":
		return s.Sup.Stop(true)
	case "restart":
		return s.Sup.Restart()
	case "force-stop":
		return s.Sup.ForceStop()
	default:
		return fmt.Errorf("unknown control verb %q", verb)
	}
}

func (s *Server) waitCommand(command, match string) error {
	_, lines, cancel := s.Sup.Subscribe()
	defer cancel()
	if err := s.Sup.SendCommand(command); err != nil {
		return err
	}
	timeout := 45 * time.Second
	if command == "backup" {
		timeout = 10 * time.Minute
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		select {
		case <-timer.C:
			return errors.New("game did not confirm its save")
		case line, ok := <-lines:
			if !ok {
				return errors.New("server console disconnected")
			}
			if (command == "backup" && match == "Backup completed!" || command == "world save --all --confirm" && match == "Finished saving all worlds") && strings.TrimSpace(line) == match {
				return nil
			}
			if minecraft.JavaServerMessage(line) == match {
				return nil
			}
		}
	}
}

// waitPlain sends a fixed command and waits for a console line
// containing match (Bedrock lines carry a timestamp prefix, so exact
// Java-style matching cannot work).
func (s *Server) waitPlain(command, match string) (string, error) {
	if match == "" {
		return "", errors.New("command_wait requires a match")
	}
	_, lines, cancel := s.Sup.Subscribe()
	defer cancel()
	if err := s.Sup.SendCommand(command); err != nil {
		return "", err
	}
	timer := time.NewTimer(45 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-timer.C:
			return "", fmt.Errorf("game did not confirm %q", command)
		case line, ok := <-lines:
			if !ok {
				return "", errors.New("server console disconnected")
			}
			if strings.Contains(line, match) {
				return line, nil
			}
		}
	}
}

// bedrockSaveQuery sends `save query` and captures the answer: either
// "A previous save has not been completed." or the ready line plus the
// following file-list line. Subscribing before sending means a stale
// answer from an earlier backup can never be mistaken for this one.
func (s *Server) bedrockSaveQuery() ([]string, error) {
	_, lines, cancel := s.Sup.Subscribe()
	defer cancel()
	if err := s.Sup.SendCommand("save query"); err != nil {
		return nil, err
	}
	timer := time.NewTimer(30 * time.Second)
	defer timer.Stop()
	var captured []string
	ready := false
	for {
		select {
		case <-timer.C:
			return nil, errors.New("Bedrock did not answer save query")
		case line, ok := <-lines:
			if !ok {
				return nil, errors.New("server console disconnected")
			}
			if ready {
				if strings.TrimSpace(line) == "" {
					continue
				}
				return append(captured, line), nil
			}
			if strings.Contains(line, "A previous save has not been completed.") {
				return []string{line}, nil
			}
			if strings.Contains(line, "Data saved. Files are now ready to be copied.") {
				captured = append(captured, line)
				ready = true
			}
		}
	}
}
