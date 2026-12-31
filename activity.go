package main

import (
	"encoding/json"
	"math"
	"time"
)

// Ephemeral events only. Position, media ownership and seat reservations
// continue to use the existing authoritative room paths.
type partyState struct {
	session      string
	ready, votes map[string]bool
	paused       bool
	deadline     int64
	offers       map[string]activity
	stamps       map[string]int
}
type activity struct {
	Reason   string         `json:"reason,omitempty"`
	Lounge   *loungeState   `json:"lounge,omitempty"`
	Adjacent *int           `json:"adjacent,omitempty"`
	Ready    []string       `json:"ready,omitempty"`
	Votes    []string       `json:"votes,omitempty"`
	Break    bool           `json:"intermission,omitempty"`
	Deadline int64          `json:"deadline,omitempty"`
	Passed   bool           `json:"passed,omitempty"`
	Token    string         `json:"token,omitempty"`
	Stamps   map[string]int `json:"stamps,omitempty"`
	expires  time.Time
	RoomID   string `json:"roomId"`
	User     string `json:"user"`
	Target   string `json:"target"`
	Kind     string `json:"kind"`
	Text     string `json:"text"`
	Value    int    `json:"value"`
	Session  string `json:"session"`
	Count    int    `json:"count"`
}

func allowedActivity(r *Room, m activity) bool {
	if len(m.Token) > 64 || r == nil || (m.Kind != "snapshot" && !canSendChat(r, m.User)) || len(m.Text) > 240 || len(m.Target) > 128 || m.Value < 0 || m.Value > 1000000 {
		return false
	}
	owner := r.CurrentStreamerID == m.User || (r.CurrentStreamerID == "" && r.HostID == m.User)
	switch m.Kind {
	case "ready-check", "start", "break", "resume":
		return owner
	case "snapshot", "ready", "skip", "break-request", "drawing", "clear", "guess", "score", "puzzle", "suggest", "stamp", "catch", "look", "join-look", "join-game":
		return true
	case "roulette":
		return owner
	case "throw", "offer", "accept", "decline":
		return m.User != m.Target && r.CinemaAvatars[m.User] != nil && r.CinemaAvatars[m.Target] != nil
	}
	return false
}
func handleActivity(c *Client, msg Message) {
	var m activity
	if json.Unmarshal(msg.Data, &m) != nil || !c.isInRoom(m.RoomID) {
		return
	}
	m.Reason = ""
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
	m.Ready = nil
	m.Votes = nil
	m.Stamps = nil
	m.Passed = false
	m.Break = false
	m.Deadline = 0
	m.Count = 0
	ids := map[string]bool{}
	channelMutex.RLock()
	for peer := range channelSubs["room-"+m.RoomID] {
		ids[peer.userID] = true
	}
	channelMutex.RUnlock()
	roomMutex.Lock()
	r = rooms[m.RoomID]
	if !allowedActivity(r, m) {
		roomMutex.Unlock()
		return
	}
	m.Session = r.StreamMetadata.SessionID
	m.Adjacent = nil
	switch m.Kind {
	case "start", "resume", "break", "ready-check", "roulette":
		if r.otherPublisher(c) {
			roomMutex.Unlock()
			return
		}
	case "offer", "throw", "accept", "decline":
		if owner := r.cinemaOwners[c.userID]; owner != nil && owner != c {
			roomMutex.Unlock()
			return
		}
	}
	if !r.lounge.apply(&m) {
		roomMutex.Unlock()
		return
	}
	p := &r.party
	if p.votes == nil || p.session != m.Session {
		p.resetPlayback(m.Session)
	}
	for id := range ids {
		if !canSendChat(r, id) {
			delete(ids, id)
		}
	}
	for id := range p.votes {
		if !ids[id] {
			delete(p.votes, id)
		}
	}
	switch m.Kind {
	case "ready-check":
		p.ready = map[string]bool{}
	case "ready":
		if p.ready != nil {
			p.ready[m.User] = true
		}
	case "break":
		p.paused = true
		p.deadline = 0
	case "start", "resume":
		p.paused = false
		p.ready = nil
		p.deadline = now.Add(5 * time.Second).UnixMilli()
	case "skip":
		if ids[m.User] {
			p.votes[m.User] = true
		}
		if len(p.votes)*2 > len(ids) {
			m.Passed = true
			p.votes = map[string]bool{}
		}
	case "stamp":
		if len(p.stamps) < 1000 {
			p.stamps[m.Text] = m.Value
		}
	case "snapshot":
		m.Stamps = map[string]int{}
		for k, v := range p.stamps {
			m.Stamps[k] = v
		}
	case "offer":
		if m.Token == "" {
			roomMutex.Unlock()
			return
		}
		m.expires = now.Add(15 * time.Second)
		for k, old := range p.offers {
			if now.After(old.expires) || (old.User == m.User && old.Target == m.Target) {
				delete(p.offers, k)
			}
		}
		p.offers[m.Token] = m
	case "accept", "decline":
		o := p.offers[m.Token]
		var a, b CinemaAvatarData
		json.Unmarshal(r.CinemaAvatars[m.User], &a)
		json.Unmarshal(r.CinemaAvatars[m.Target], &b)
		valid := o.User == m.Target && o.Target == m.User && o.Token == m.Token && o.Text == m.Text && o.Value == m.Value && now.Before(o.expires)
		if !valid {
			roomMutex.Unlock()
			m.Kind = "declined"
			m.Reason = "expired"
			broadcastToSpecificUser(m.User, "room_activity", m)
			return
		}
		delete(p.offers, m.Token)
		if m.Kind == "decline" {
			roomMutex.Unlock()
			m.Kind = "declined"
			m.Reason = "declined"
			broadcastToSpecificUser(m.Target, "room_activity", m)
			return
		}
		if m.Text == "Sit together" {
			seat, ok := r.Seats[m.Target]
			valid = valid && ok && seat == m.Value
			if valid {
				next, available := reserveNeighbor(r, m.User, seat)
				valid = available
				m.Adjacent = &next
			}
		} else if m.Text != "Dance" {
			valid = valid && math.Abs(a.PY-b.PY) < 0.25 && math.Hypot(a.PX-b.PX, a.PZ-b.PZ) <= 2.5
		}
		if !valid {
			roomMutex.Unlock()
			m.Kind = "declined"
			m.Reason = "distance"
			if m.Text == "Sit together" {
				m.Reason = "seat"
			}
			broadcastToSpecificUser(m.User, "room_activity", m)
			broadcastToSpecificUser(m.Target, "room_activity", m)
			return
		}

	}
	if p.ready != nil {
		m.Count = len(ids)
		for id := range p.ready {
			if ids[id] {
				m.Ready = append(m.Ready, id)
			}
		}
	}
	if m.Kind == "skip" {
		m.Count = len(ids)
	}
	for id := range p.votes {
		m.Votes = append(m.Votes, id)
	}
	m.Break = p.paused
	m.Deadline = p.deadline
	roomMutex.Unlock()
	if m.Kind == "snapshot" {
		broadcastToSpecificUser(m.User, "room_activity", m)
		return
	}
	if m.Kind == "offer" {
		broadcastToSpecificUser(m.Target, "room_activity", m)
		return
	}
	broadcastToRoom(m.RoomID, "room_activity", m)
}

// Recompute the active check when the last tab leaves or a participant joins.
func publishReadyMembers(roomID string) {
	ids := map[string]bool{}
	channelMutex.RLock()
	for peer := range channelSubs["room-"+roomID] {
		ids[peer.userID] = true
	}
	channelMutex.RUnlock()
	roomMutex.Lock()
	r := rooms[roomID]
	if r == nil {
		roomMutex.Unlock()
		return
	}
	for id := range r.party.votes {
		if !ids[id] {
			delete(r.party.votes, id)
		}
	}
	if r.party.ready == nil || r.party.session != r.StreamMetadata.SessionID {
		roomMutex.Unlock()
		return
	}
	m := activity{RoomID: roomID, Kind: "ready", Session: r.party.session}
	for id := range ids {
		if canSendChat(r, id) {
			m.Count++
			if r.party.ready[id] {
				m.Ready = append(m.Ready, id)
			}
		}
	}
	roomMutex.Unlock()
	broadcastToRoom(roomID, "room_activity", m)
}

// Invitations belong to cinema presence and outlive the current media.
func (p *partyState) resetPlayback(session string) {
	offers := p.offers
	if offers == nil {
		offers = make(map[string]activity)
	}
	*p = partyState{session: session, votes: map[string]bool{}, offers: offers, stamps: map[string]int{}}
}
