package main

import (
	"encoding/json"
	"maps"
	"slices"
)

type loungeState struct {
	Bingo       map[string]bool `json:"bingo"`
	Scores      map[string]int  `json:"scores"`
	Round       int             `json:"round"`
	Puzzle      string          `json:"puzzle"`
	RoundID     string          `json:"roundId"`
	Answers     map[string]bool `json:"answers"`
	Suggestions []string        `json:"suggestions"`
	Pick        string          `json:"pick"`
	Strokes     []string        `json:"strokes"`
}

func (l *loungeState) apply(m *activity) bool {
	m.Lounge = nil
	switch m.Kind {
	case "snapshot":
		snap := *l
		snap.Bingo = maps.Clone(l.Bingo)
		snap.Scores = maps.Clone(l.Scores)
		snap.Answers = maps.Clone(l.Answers)
		snap.Suggestions = slices.Clone(l.Suggestions)
		snap.Strokes = slices.Clone(l.Strokes)
		m.Lounge = &snap
	case "guess":
		return m.Token == "sketch" || (m.Token != "" && m.Token == l.RoundID)
	case "puzzle":
		if m.Value > 9 || m.Token == "" || m.Token == "sketch" || m.Token == "bingo" {
			return false
		}
		l.Round = m.Value
		l.Puzzle = m.Text
		l.RoundID = m.Token
		l.Answers = map[string]bool{}
	case "score":
		if m.Token == "bingo" {
			if l.Bingo[m.User] {
				return false
			}
			if l.Bingo == nil {
				l.Bingo = map[string]bool{}
			}
			l.Bingo[m.User] = true
		} else if m.Token != "" {
			if m.Token != l.RoundID || l.Answers[m.User] {
				return false
			}
			l.Answers[m.User] = true
		}
		if l.Scores == nil {
			l.Scores = map[string]int{}
		}
		l.Scores[m.User] = min(99999, l.Scores[m.User]+1)
		m.Value = l.Scores[m.User]
	case "suggest":
		if m.Text != "" && !slices.Contains(l.Suggestions, m.Text) {
			l.Suggestions = append(l.Suggestions, m.Text)
			if len(l.Suggestions) > 40 {
				l.Suggestions = l.Suggestions[1:]
			}
		}
	case "roulette":
		l.Pick = m.Text
	case "drawing":
		l.Strokes = append(l.Strokes, m.Text)
		if len(l.Strokes) > 450 {
			l.Strokes = l.Strokes[1:]
		}
	case "clear":
		l.Strokes = nil
	}
	return true
}

// Claim the adjacent seat under the room lock, without crossing an aisle.
func reserveNeighbor(r *Room, id string, seat int) (int, bool) {
	for _, next := range []int{seat + 1, seat - 1} {
		if next < 0 || next/5 != seat/5 {
			continue
		}
		free := true
		for occupant, index := range r.Seats {
			if index == next && occupant != id {
				free = false
				break
			}
		}
		if free {
			r.Seats[id] = next
			return next, true
		}
	}
	return -1, false
}

type bookmark struct {
	Creator   string  `json:"-"`
	ID        string  `json:"id"`
	Source    string  `json:"source"`
	Timestamp float64 `json:"timestamp"`
	Label     string  `json:"label"`
	UserName  string  `json:"userName"`
}

func saveBookmark(id, user string, raw json.RawMessage) bool {
	var b bookmark
	if json.Unmarshal(raw, &b) != nil || b.ID == "" || b.Source == "" || b.Timestamp < 0 {
		return false
	}
	roomMutex.Lock()
	defer roomMutex.Unlock()
	r := rooms[id]
	if r == nil {
		return false
	}
	for _, item := range r.bookmarks {
		if item.ID == b.ID || (item.Source == b.Source && item.Creator == user && int(item.Timestamp) == int(b.Timestamp)) {
			return false
		}
	}
	b.Creator = user
	r.bookmarks = append(r.bookmarks, b)
	if len(r.bookmarks) > 60 {
		r.bookmarks = r.bookmarks[1:]
	}
	return true
}

// A departing tab does not remove a participant still present in this room.
func detachConnection(c *Client, id string) bool {
	c.unsubscribe("room-" + id)
	channelMutex.RLock()
	other := false
	for peer := range channelSubs["room-"+id] {
		if peer.userID == c.userID {
			other = true
			break
		}
	}
	channelMutex.RUnlock()
	roomMutex.Lock()
	if room := rooms[id]; room != nil {
		if room.cinemaOwners[c.userID] == c && room.releaseCinema(c) {
			delete(room.CinemaAvatars, c.userID)
			delete(room.Seats, c.userID)
			delete(room.FaceModeParticipants, c.userID)
			roomMutex.Unlock()
			broadcastToRoomExceptSender(id, c.userID, "cinema_leave", map[string]string{"roomId": id, "userId": c.userID})
			roomMutex.Lock()
		}
		if !other {
			delete(room.party.ready, c.userID)
		}
	}
	roomMutex.Unlock()
	if !other {
		return false
	}
	roomMutex.Lock()
	r := rooms[id]
	if r != nil && r.publisher == c {
		metadata := r.StreamMetadata
		clearRoomStreamer(r)
		roomMutex.Unlock()
		broadcastToRoom(id, "stream_mode_changed", map[string]any{"roomId": id, "userId": c.userID, "mode": "none", "reason": "disconnect", "metadata": metadata})
	} else {
		roomMutex.Unlock()
	}
	return true
}
