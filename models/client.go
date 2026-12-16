package models

import (
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const (
	outboundQueueSize = 128
	writeWait         = 10 * time.Second
	pingInterval      = 54 * time.Second
)

type Client struct {
	ID     string
	Conn   *websocket.Conn
	PubKey []byte
	Groups map[string]bool

	outbound chan []byte
	done     chan struct{}
	closeOnce sync.Once
}

func NewClient(id string, conn *websocket.Conn) *Client {
	return &Client{
		ID: id,
		Conn: conn,
		Groups: make(map[string]bool),
		outbound: make(chan []byte, outboundQueueSize),
		done: make(chan struct{}),
	}
}

// WriteJSON queues an outbound frame. Network writes happen only in WritePump,
// so broadcasts never hold the hub lock while waiting for a slow socket.
func (c *Client) WriteJSON(value any) error {
	if c == nil {
		return errors.New("nil websocket client")
	}
	payload, err := json.Marshal(value)
	if err != nil {
		return err
	}
	select {
	case <-c.done:
		return errors.New("websocket client is closed")
	default:
	}
	timer := time.NewTimer(250 * time.Millisecond)
	defer timer.Stop()
	select {
	case c.outbound <- payload:
		return nil
	case <-c.done:
		return errors.New("websocket client is closed")
	case <-timer.C:
		return errors.New("websocket outbound queue is full")
	}
}

func (c *Client) WritePump() {
	ticker := time.NewTicker(pingInterval)
	defer ticker.Stop()
	defer c.Close()

	for {
		select {
		case <-c.done:
			return
		case payload := <-c.outbound:
			_ = c.Conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.Conn.WriteMessage(websocket.TextMessage, payload); err != nil {
				return
			}
		case <-ticker.C:
			_ = c.Conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.Conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

func (c *Client) Close() {
	if c == nil {
		return
	}
	c.closeOnce.Do(func() {
		close(c.done)
		if c.Conn != nil {
			_ = c.Conn.Close()
		}
	})
}
