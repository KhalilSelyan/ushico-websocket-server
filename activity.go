package main

import (
	"encoding/json"
	"strings"
	"time"
)

// Ephemeral events only. Position, media ownership and seat reservations
// continue to use the existing authoritative room paths.
type activity struct {
	RoomID  string `json:"roomId"`
	User    string `json:"user"`
	Target  string `json:"target"`
	Kind    string `json:"kind"`
	Text    string `json:"text"`
	Value   int    `json:"value"`
	Session string `json:"session"`
	Count   int    `json:"count"`
}

func allowedActivity(r *Room, m activity) bool {
	if r == nil || !canSendChat(r, m.User) || len(m.Text) > 240 || len(m.Target) > 128 || m.Value < 0 || m.Value > 1000000 {
		return false
	}
	owner := r.CurrentStreamerID == m.User || (r.CurrentStreamerID == "" && r.HostID == m.User)
	switch m.Kind {
	case "ready-check", "start", "break", "resume":
		return owner
	case "ready", "skip", "break-request", "drawing", "clear", "guess", "score", "puzzle", "suggest", "stamp", "catch", "look", "join-look", "join-game":
		return true
	case "roulette":
		return owner
	case "throw", "offer", "accept":
		return m.User != m.Target && r.CinemaAvatars[m.User] != nil && r.CinemaAvatars[m.Target] != nil
	}
	return false
}
func handleActivity(c *Client, msg Message) {
	var m activity
	if json.Unmarshal(msg.Data, &m) != nil || !c.isInRoom(m.RoomID) {
		return
	}
	m.User = c.userID
	roomMutex.RLock()
	r := rooms[m.RoomID]
	ok := allowedActivity(r, m)
	if ok {
		m.Session = r.StreamMetadata.SessionID
	}
	roomMutex.RUnlock()
	if !ok {
		return
	}
	c.mu.Lock()
	now := time.Now()
	// Permit bursts from simultaneous UI actions while limiting sustained traffic.
	if c.partyAt.Before(now.Add(-400 * time.Millisecond)) {
		c.partyAt = now.Add(-400 * time.Millisecond)
	}
	if c.partyAt.After(now) {
		c.mu.Unlock()
		return
	}
	c.partyAt = c.partyAt.Add(60 * time.Millisecond)
	c.mu.Unlock()
	m.Count = 0
	if m.Kind == "ready-check" || m.Kind == "skip" {
		ids := map[string]bool{}
		channelMutex.RLock()
		for peer := range channelSubs["room-"+m.RoomID] {
			if !strings.HasPrefix(peer.userID, "guest-") {
				ids[peer.userID] = true
			}
		}
		channelMutex.RUnlock()
		m.Count = max(len(ids), 1)
	}
	if m.Kind == "offer" || m.Kind == "accept" {
		broadcastToSpecificUser(m.Target, "room_activity", m)
		return
	}
	broadcastToRoom(m.RoomID, "room_activity", m)
}
