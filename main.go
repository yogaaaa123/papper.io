package main

import (
	"encoding/json"
	"flag"
	"log"
	"net/http"
	"time"

	"github.com/gorilla/websocket"
)

type ClientMsg struct {
	Type string `json:"type"`
	Name string `json:"name"`
	Dir  int    `json:"dir"`
}

type Client struct {
	conn   *websocket.Conn
	game   *Game
	send   chan []byte
	done   chan struct{}
	player *Player
}

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 4096,
	CheckOrigin:     func(r *http.Request) bool { return true },
}

func (c *Client) trySend(data []byte) {
	select {
	case c.send <- data:
	default:
	}
}

func (c *Client) writePump() {
	defer c.conn.Close()
	for {
		select {
		case data := <-c.send:
			c.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if err := c.conn.WriteMessage(websocket.TextMessage, data); err != nil {
				return
			}
		case <-c.done:
			return
		}
	}
}

func (c *Client) readPump() {
	defer func() {
		c.game.Leave(c)
		c.conn.Close()
		close(c.done)
	}()
	c.conn.SetReadLimit(1024)
	for {
		_, data, err := c.conn.ReadMessage()
		if err != nil {
			return
		}
		var m ClientMsg
		if err := json.Unmarshal(data, &m); err != nil {
			continue
		}
		c.game.HandleClientMsg(c, &m)
	}
}

func serveWS(g *Game, w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	c := &Client{conn: conn, game: g, send: make(chan []byte, 256), done: make(chan struct{})}
	go c.writePump()
	go c.readPump()
}

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	flag.Parse()

	g := NewGame()

	go func() {
		ticker := time.NewTicker(TickMs * time.Millisecond)
		defer ticker.Stop()
		for range ticker.C {
			g.Tick()
			g.broadcastState()
		}
	}()

	mux := http.NewServeMux()
	mux.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		serveWS(g, w, r)
	})
	mux.Handle("/", http.FileServer(http.Dir(".")))

	log.Printf("paperzone listening on %s", *addr)
	if err := http.ListenAndServe(*addr, mux); err != nil {
		log.Fatal(err)
	}
}
