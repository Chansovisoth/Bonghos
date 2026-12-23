// Package websocket implements the authenticated hub. Connections exist only
// while authenticated pages are open; everything important continues without
// them. Topics map to pages: overview, console, performance, players,
// servers, backups, schedules.
package websocket

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"

	ws "github.com/gorilla/websocket"
)

const (
	maxMessageBytes = 8 * 1024
	writeWait       = 10 * time.Second
	pongWait        = 60 * time.Second
	pingPeriod      = 45 * time.Second
)

var upgrader = ws.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
	// Same-origin check: the embedded UI is served from the same host.
	CheckOrigin: func(r *http.Request) bool {
		origin := r.Header.Get("Origin")
		if origin == "" {
			return true
		}
		return origin == "http://"+r.Host || origin == "https://"+r.Host
	},
}

// Event is a broadcast message.
type Event struct {
	Topic    string          `json:"topic"`
	ServerID int64           `json:"server_id,omitempty"`
	Type     string          `json:"type"`
	Data     json.RawMessage `json:"data"`
}

type delivery struct {
	topic   string
	payload []byte
}

type client struct {
	conn       *ws.Conn
	send       chan delivery
	topics     map[string]bool
	intervals  map[string]time.Duration
	lastSent   map[string]time.Time
	userID     int64
	sessionKey string
	serverID   int64
	canUse     func(topic string) bool // per-role topic authorization
	mu         sync.Mutex
}

// Hub tracks connected clients and their subscriptions.
type Hub struct {
	closed  bool
	mu      sync.RWMutex
	clients map[*client]bool
}

func NewHub() *Hub {
	return &Hub{clients: map[*client]bool{}}
}

// SubscriberCount returns how many clients subscribe to a topic (used to
// avoid unnecessary polling like periodic `list` when nobody is watching).
func (h *Hub) ServerSubscriberCount(serverID int64, topic string) int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	n := 0
	for c := range h.clients {
		c.mu.Lock()
		if c.serverID == serverID && c.topics[topic] {
			n++
		}
		c.mu.Unlock()
	}
	return n
}

func isPerformanceTopic(topic string) bool {
	return topic == "performance" || topic == "overview_performance" || topic == "host_performance"
}

func (h *Hub) HasSubscribers(topic string) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for c := range h.clients {
		c.mu.Lock()
		subscribed := c.topics[topic]
		c.mu.Unlock()
		if subscribed {
			return true
		}
	}
	return false
}

// ServerIDsWithSubscribers returns the server IDs currently watching a topic.
func (h *Hub) ServerIDsWithSubscribers(topics ...string) []int64 {
	h.mu.RLock()
	defer h.mu.RUnlock()
	ids := make(map[int64]bool)
	for c := range h.clients {
		c.mu.Lock()
		for _, topic := range topics {
			if c.serverID > 0 && c.topics[topic] {
				ids[c.serverID] = true
				break
			}
		}
		c.mu.Unlock()
	}
	result := make([]int64, 0, len(ids))
	for id := range ids {
		result = append(result, id)
	}
	return result
}

// Broadcast sends an event to all clients subscribed to its topic.
func (h *Hub) Broadcast(topic, typ string, data any) {
	h.BroadcastServer(0, topic, typ, data)
}

func (h *Hub) BroadcastServer(serverID int64, topic, typ string, data any) {
	raw, err := json.Marshal(data)
	if err != nil {
		return
	}
	msg, _ := json.Marshal(Event{Topic: topic, ServerID: serverID, Type: typ, Data: raw})
	h.mu.RLock()
	defer h.mu.RUnlock()
	for c := range h.clients {
		c.mu.Lock()
		subscribed := c.topics[topic]
		if subscribed && serverID > 0 && c.serverID != serverID {
			subscribed = false
		}
		if subscribed && isPerformanceTopic(topic) {
			now := time.Now()
			if now.Sub(c.lastSent[topic]) < c.intervals[topic] {
				subscribed = false
			} else {
				c.lastSent[topic] = now
			}
		}
		c.mu.Unlock()
		if !subscribed {
			continue
		}
		select {
		case c.send <- delivery{topic: topic, payload: msg}:
		default: // slow client: drop message rather than block
		}
	}
}

// Serve upgrades an already-authenticated request. canUse gates topics by
// the user's role (e.g. Members cannot subscribe to console).
func (h *Hub) Serve(w http.ResponseWriter, r *http.Request, userID, serverID int64, sessionKey string,
	canUse func(topic string) bool, onCommand func(command string)) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	c := &client{
		conn: conn, send: make(chan delivery, 256),
		topics: map[string]bool{}, intervals: map[string]time.Duration{}, lastSent: map[string]time.Time{}, userID: userID, serverID: serverID, sessionKey: sessionKey, canUse: canUse,
	}
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		conn.Close()
		return
	}
	h.clients[c] = true
	h.mu.Unlock()

	go c.writeLoop()
	c.readLoop(onCommand)

	h.mu.Lock()
	delete(h.clients, c)
	h.mu.Unlock()
	close(c.send)
}

// Close detaches upgraded connections that http.Server.Shutdown does not own.
func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	for c := range h.clients {
		_ = c.conn.Close()
	}
}

// DisconnectUser applies account changes to all of its existing sockets.
func (h *Hub) DisconnectUser(id int64) {
	h.disconnect(func(c *client) bool { return c.userID == id })
}

func (h *Hub) DisconnectSession(key string) {
	h.disconnect(func(c *client) bool { return c.sessionKey == key })
}

func (h *Hub) disconnect(matches func(*client) bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for c := range h.clients {
		if matches(c) {
			_ = c.conn.Close()
		}
	}
}

func (c *client) readLoop(onCommand func(string)) {
	defer c.conn.Close()
	c.conn.SetReadLimit(maxMessageBytes)
	c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		c.conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})
	for {
		_, raw, err := c.conn.ReadMessage()
		if err != nil {
			return
		}
		var msg struct {
			Action          string `json:"action"` // subscribe | unsubscribe | console_command
			Type            string `json:"type"`   // accepted alias for "action"
			Topic           string `json:"topic"`
			Command         string `json:"command"`
			IntervalSeconds int    `json:"interval_seconds"`
		}
		if json.Unmarshal(raw, &msg) != nil {
			continue
		}
		// Accept either key. "action" is canonical, but tolerating "type"
		// means a client using the other spelling degrades to nothing
		// happening rather than silently receiving no events at all.
		verb := msg.Action
		if verb == "" {
			verb = msg.Type
		}
		switch verb {
		case "subscribe":
			if c.canUse == nil || c.canUse(msg.Topic) {
				c.mu.Lock()
				c.topics[msg.Topic] = true
				if isPerformanceTopic(msg.Topic) {
					seconds := msg.IntervalSeconds
					if seconds < 1 {
						seconds = 2
					}
					if seconds > 60 {
						seconds = 60
					}
					c.intervals[msg.Topic] = time.Duration(seconds) * time.Second
					delete(c.lastSent, msg.Topic)
				}
				c.mu.Unlock()
			}
		case "unsubscribe":
			c.mu.Lock()
			delete(c.topics, msg.Topic)
			delete(c.intervals, msg.Topic)
			delete(c.lastSent, msg.Topic)
			c.mu.Unlock()
		case "console_command":
			if (c.canUse == nil || c.canUse("console_use")) && onCommand != nil {
				onCommand(msg.Command)
			}
		}
	}
}

func (c *client) writeLoop() {
	defer c.conn.Close()
	ticker := time.NewTicker(pingPeriod)
	defer ticker.Stop()
	for {
		select {
		case msg, ok := <-c.send:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				c.conn.WriteMessage(ws.CloseMessage, []byte{})
				return
			}
			if !c.canUse(msg.topic) {
				continue
			}
			if err := c.conn.WriteMessage(ws.TextMessage, msg.payload); err != nil {
				return
			}
		case <-ticker.C:
			if !c.canUse("session") {
				return
			}
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(ws.PingMessage, nil); err != nil {
				return
			}
		}
	}
}
