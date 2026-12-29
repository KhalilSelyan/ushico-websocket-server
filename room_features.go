package main

import (
	"encoding/json"
	"strings"
	"sync"
)

// Keep updates and the initial snapshot ordered, including concurrent joins.
var featureUpdates sync.Mutex

type roomPoll struct {
	ID        string            `json:"id"`
	Question  string            `json:"question"`
	CreatedBy string            `json:"createdBy"`
	Votes     map[string]string `json:"votes"`
}

func (r *Room) managesQueue(id string) bool {
	return id != "" && (r.HostID == id || r.Participants[id] == "host" || r.Participants[id] == "co-host")
}

func sendRoomFeatures(c *Client, id string) {
	featureUpdates.Lock()
	defer featureUpdates.Unlock()
	roomMutex.RLock()
	defer roomMutex.RUnlock()
	r := rooms[id]
	if r == nil {
		return
	}
	for _, entry := range []struct {
		event string
		value any
	}{
		{"queue_updated", QueueUpdatedData{RoomID: id, Queue: r.Queue}},
		{"poll_state", r.poll},
		{"bookmark_state", r.bookmarks},
	} {
		data, err := json.Marshal(entry.value)
		if err != nil {
			continue
		}
		select {
		case c.send <- Message{Channel: "room-" + id, Event: entry.event, Data: data}:
		default:
		}
	}
}

func (r *Room) updatePoll(id, kind string, raw json.RawMessage) bool {
	if strings.HasPrefix(id, "guest-") || id == "" {
		return false
	}
	switch kind {
	case "poll_started":
		var p roomPoll
		if r.CurrentStreamerID != id || json.Unmarshal(raw, &p) != nil || p.ID == "" || strings.TrimSpace(p.Question) == "" {
			return false
		}
		p.Votes = make(map[string]string)
		r.poll = &p
	case "poll_voted", "poll_closed":
		var v struct {
			PollID string `json:"pollId"`
			Choice string `json:"choice"`
		}
		if r.poll == nil || json.Unmarshal(raw, &v) != nil || v.PollID != r.poll.ID {
			return false
		}
		if kind == "poll_closed" {
			if r.CurrentStreamerID != id && !r.managesQueue(id) {
				return false
			}
			r.poll = nil
		} else {
			if v.Choice != "yes" && v.Choice != "no" {
				return false
			}
			r.poll.Votes[id] = v.Choice
		}
	default:
		return false
	}
	return true
}

func applyPoll(id, user, kind string, raw json.RawMessage) bool {
	featureUpdates.Lock()
	defer featureUpdates.Unlock()
	roomMutex.Lock()
	r := rooms[id]
	if r == nil || !r.updatePoll(user, kind, raw) {
		roomMutex.Unlock()
		return false
	}
	p := r.poll
	roomMutex.Unlock()
	broadcastToRoom(id, "poll_state", p)
	return true
}
