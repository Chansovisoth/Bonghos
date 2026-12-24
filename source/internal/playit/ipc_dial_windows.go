//go:build windows

package playit

import (
	"context"
	"net"
	"os"

	"golang.org/x/sys/windows"
)

// pipeConn adapts a named-pipe file handle to net.Conn for the IPC query.
// Deadlines are unsupported; ManagedAgentStatus bounds reads by closing
// the connection when its context expires.
type pipeConn struct {
	*os.File
}

func (c pipeConn) LocalAddr() net.Addr  { return pipeAddr{} }
func (c pipeConn) RemoteAddr() net.Addr { return pipeAddr{} }

type pipeAddr struct{}

func (pipeAddr) Network() string { return "pipe" }
func (pipeAddr) String() string  { return "playitd" }

func dialAgent(ctx context.Context, path string) (net.Conn, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateFile(
		name,
		windows.GENERIC_READ|windows.GENERIC_WRITE,
		0,
		nil,
		windows.OPEN_EXISTING,
		0,
		0,
	)
	if err != nil {
		return nil, err
	}
	return pipeConn{os.NewFile(uintptr(handle), path)}, nil
}
