package main

import (
	"encoding/json"
	"time"
)

type gesture struct {
	RoomID string `json:"roomId"`
	UserID string `json:"userId"`
	Target string `json:"target"`
	Kind   string `json:"kind"`
}

func allowGesture(room *Room, g gesture) bool {
	return room != nil && g.Target != g.UserID && (g.Kind == "heart" || g.Kind == "wave") && room.CinemaAvatars[g.Target] != nil && room.CinemaAvatars[g.UserID] != nil && canSendChat(room, g.UserID)
}

func handleGesture(c *Client, m Message) {
	var g gesture
	if json.Unmarshal(m.Data, &g) != nil || !c.isInRoom(g.RoomID) {
		return
	}
	g.UserID = c.userID
	roomMutex.RLock()
	ok := allowGesture(rooms[g.RoomID], g)
	roomMutex.RUnlock()
	if !ok {
		return
	}
	c.mu.Lock()
	if time.Since(c.lastGesture) < 1500*time.Millisecond {
		c.mu.Unlock()
		return
	}
	c.lastGesture = time.Now()
	c.mu.Unlock()
	broadcastToSpecificUser(g.Target, "cinema_gesture", g)
	broadcastToSpecificUser(g.UserID, "cinema_gesture", g)
}
