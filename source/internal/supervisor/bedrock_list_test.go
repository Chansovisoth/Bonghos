package supervisor

import "testing"

// Bedrock answers `list` in its own format. The supervisor must deliver
// that reply to ListPlayerLine (idle auto-stop depends on it) and keep
// it out of the visible console, exactly like the Java reply. Before
// the fix only the Java format was recognised, so every Bedrock poll
// timed out, the player count stayed unknown, and idle auto-stop
// never fired (tiny11 evidence, 2027-01-01).
func TestBedrockListReplyIsDeliveredAndSuppressed(t *testing.T) {
	s := &Supervisor{subs: map[chan string]bool{}}
	reply := make(chan string, 1)
	s.listReply = reply
	_ = s.SendInternalCommand("list")
	line := "[2027-01-01 16:23:00:000 INFO] There are 0/10 players online:"
	if !s.suppressed(line) {
		t.Fatal("Bedrock list reply was not suppressed/delivered")
	}
	select {
	case got := <-reply:
		if got != line {
			t.Fatalf("reply = %q, want %q", got, line)
		}
	default:
		t.Fatal("Bedrock list reply never reached ListPlayerLine")
	}
	// Suppression ends with the reply, as for Java.
	if s.suppressed("[2027-01-01 16:24:00:000 INFO] There are 1/10 players online: Steve") {
		t.Fatal("suppression persisted past the Bedrock reply")
	}
}

// A chat line must not forge a Bedrock list reply: the timestamped
// INFO prefix is required.
func TestBedrockListChatForgeryNotSuppressed(t *testing.T) {
	s := &Supervisor{subs: map[chan string]bool{}}
	reply := make(chan string, 1)
	s.listReply = reply
	_ = s.SendInternalCommand("list")
	if s.suppressed("<Steve> There are 0/10 players online:") {
		t.Fatal("chat forgery was treated as a list reply")
	}
	select {
	case got := <-reply:
		t.Fatalf("chat forgery delivered as reply: %q", got)
	default:
	}
}
