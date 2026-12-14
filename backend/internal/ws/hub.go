package ws

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

type AuthValidator func(token string) (userID string, roles []string, ok bool)
type RoomAuthorizer func(userID string, roles []string, room string) bool

type Client struct {
	hub    *Hub
	conn   *websocket.Conn
	userID string
	roles  []string
	send   chan []byte
	rooms  map[string]bool
}

type Hub struct {
	mu          sync.RWMutex
	clients     map[*Client]bool
	rooms       map[string]map[*Client]bool
	userClients map[string]map[*Client]bool
	upgrader    websocket.Upgrader
	validate    AuthValidator
	authorize   RoomAuthorizer
}

func NewHub(allowedOrigins []string, validate AuthValidator, authorize RoomAuthorizer) *Hub {
	originSet := make(map[string]bool, len(allowedOrigins))
	for _, o := range allowedOrigins {
		originSet[o] = true
	}
	return &Hub{
		clients:     make(map[*Client]bool),
		rooms:       make(map[string]map[*Client]bool),
		userClients: make(map[string]map[*Client]bool),
		validate:    validate,
		authorize:   authorize,
		upgrader: websocket.Upgrader{
			Subprotocols:    []string{"andiamo.v1"},
			ReadBufferSize:  1024,
			WriteBufferSize: 1024,
			CheckOrigin: func(r *http.Request) bool {
				orig := r.Header.Get("Origin")
				if orig == "" {
					return true
				}
				return originSet[orig]
			},
		},
	}
}

func (h *Hub) ServeWS(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	if protocols := websocket.Subprotocols(r); len(protocols) == 2 && protocols[0] == "andiamo.v1" {
		token = protocols[1]
	}
	if token == "" {
		http.Error(w, "missing token", http.StatusUnauthorized)
		return
	}
	userID, roles, ok := h.validate(token)
	if !ok {
		http.Error(w, "invalid token", http.StatusUnauthorized)
		return
	}

	conn, err := h.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}

	client := &Client{
		hub:    h,
		conn:   conn,
		userID: userID,
		roles:  roles,
		send:   make(chan []byte, 64),
		rooms:  make(map[string]bool),
	}

	h.register(client)
	go client.writePump()
	go client.readPump()
}

func (h *Hub) register(c *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.clients[c] = true
	if h.userClients[c.userID] == nil {
		h.userClients[c.userID] = make(map[*Client]bool)
	}
	h.userClients[c.userID][c] = true
}

func (h *Hub) unregister(c *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.clients[c]; !ok {
		return
	}
	delete(h.clients, c)
	for room := range c.rooms {
		if set := h.rooms[room]; set != nil {
			delete(set, c)
			if len(set) == 0 {
				delete(h.rooms, room)
			}
		}
	}
	if uSet := h.userClients[c.userID]; uSet != nil {
		delete(uSet, c)
		if len(uSet) == 0 {
			delete(h.userClients, c.userID)
		}
	}
	close(c.send)
}

func (h *Hub) subscribe(c *Client, room string) bool {
	if h.authorize != nil && !h.authorize(c.userID, c.roles, room) {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.rooms[room] == nil {
		h.rooms[room] = make(map[*Client]bool)
	}
	h.rooms[room][c] = true
	c.rooms[room] = true
	return true
}

func (h *Hub) BroadcastRoom(room string, payload any) {
	b, err := json.Marshal(payload)
	if err != nil {
		return
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	for c := range h.rooms[room] {
		select {
		case c.send <- b:
		default:
		}
	}
}

func (h *Hub) SendToUser(userID string, payload any) {
	b, err := json.Marshal(payload)
	if err != nil {
		return
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	for c := range h.userClients[userID] {
		select {
		case c.send <- b:
		default:
		}
	}
}

type wsMsg struct {
	Action string `json:"action"`
	Room   string `json:"room"`
}

func (c *Client) readPump() {
	defer func() {
		c.hub.unregister(c)
		_ = c.conn.Close()
	}()
	c.conn.SetReadLimit(4096)
	_ = c.conn.SetReadDeadline(time.Now().Add(90 * time.Second))
	c.conn.SetPongHandler(func(string) error {
		_ = c.conn.SetReadDeadline(time.Now().Add(90 * time.Second))
		return nil
	})
	for {
		_, data, err := c.conn.ReadMessage()
		if err != nil {
			break
		}
		var msg wsMsg
		if err := json.Unmarshal(data, &msg); err != nil {
			continue
		}
		if msg.Action == "subscribe" && msg.Room != "" {
			ok := c.hub.subscribe(c, msg.Room)
			ack, _ := json.Marshal(map[string]any{
				"type": "subscription",
				"room": msg.Room,
				"ok":   ok,
			})
			select {
			case c.send <- ack:
			default:
			}
		}
	}
}

func (c *Client) writePump() {
	ticker := time.NewTicker(30 * time.Second)
	defer func() {
		ticker.Stop()
		_ = c.conn.Close()
	}()
	for {
		select {
		case msg, ok := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if !ok {
				_ = c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		case <-ticker.C:
			_ = c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}
