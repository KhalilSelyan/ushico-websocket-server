package main

import (
	"encoding/json"
	"testing"
)

func TestIndependentInvitations(t *testing.T) {
	const id = "invite-test"
	r := &Room{CinemaAvatars: map[string]json.RawMessage{"a": []byte("{}"), "b": []byte("{}"), "c": []byte("{}")}}
	rooms[id] = r
	defer delete(rooms, id)
	send := func(from, to, kind, token string) {
		c := &Client{userID: from, rooms: map[string]string{id: "viewer"}}
		data, _ := json.Marshal(activity{RoomID: id, Kind: kind, Target: to, Text: "Dance", Token: token})
		handleActivity(c, Message{Data: data})
	}
	send("a", "b", "offer", "one")
	send("a", "c", "offer", "two")
	if len(r.party.offers) != 2 {
		t.Fatal("lost concurrent invitation")
	}
	send("b", "a", "accept", "one")
	if r.party.offers["two"].Target != "c" || len(r.party.offers) != 1 {
		t.Fatal("wrong offer consumed")
	}
	recipient := &Client{userID: "b", send: make(chan Message, 1)}
	clients[recipient] = true
	defer delete(clients, recipient)
	send("b", "a", "accept", "one")
	select {
	case reply := <-recipient.send:
		var rejection activity
		if json.Unmarshal(reply.Data, &rejection) != nil || rejection.Reason != "expired" {
			t.Fatal("wrong rejection reason")
		}
	default:
		t.Fatal("no expiry feedback")
	}
	send("c", "a", "decline", "two")
	if len(r.party.offers) != 0 {
		t.Fatal("decline left offer active")
	}
}
func TestChatPositionAndBookmarkScope(t *testing.T) {
	const id = "message-test"
	r := &Room{StreamMetadata: StreamMetadata{SessionID: "active"}}
	rooms[id] = r
	defer delete(rooms, id)
	rememberChatPosition(id, "one", "active", 8)
	rememberChatPosition(id, "other", "stale", 10)
	if len(r.party.stamps) != 1 || r.party.stamps["one"] != 8 {
		t.Fatal("wrong position")
	}
	save := func(user, key string) bool {
		raw, _ := json.Marshal(bookmark{Source: "film", Timestamp: 1, ID: key})
		return saveBookmark(id, user, raw)
	}
	if !save("a", "1") || save("a", "2") || !save("b", "3") {
		t.Fatal("wrong bookmark scope")
	}
}
