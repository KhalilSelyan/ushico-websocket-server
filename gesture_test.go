package main

import (
	"encoding/json"
	"testing"
	"time"
)

func TestCinemaGestures(t *testing.T) {
	r := &Room{CinemaAvatars: map[string]json.RawMessage{"a": {1}, "b": {1}}, MutedUsers: map[string]MuteInfo{}}
	g := gesture{UserID: "a", Target: "b", Kind: "heart"}
	if !allowGesture(r, g) {
		t.Fatal("heart rejected")
	}
	g.Kind = "wave"
	if !allowGesture(r, g) {
		t.Fatal("wave rejected")
	}
	for _, bad := range []gesture{{UserID: "a", Target: "a", Kind: "wave"}, {UserID: "a", Target: "c", Kind: "heart"}, {UserID: "a", Target: "b", Kind: "other"}} {
		if allowGesture(r, bad) {
			t.Fatal(bad)
		}
	}
	r.MutedUsers["a"] = MuteInfo{ExpiresAt: time.Now().Add(time.Minute)}
	if allowGesture(r, g) {
		t.Fatal("mute ignored")
	}
}

func TestGestureReceiptAndCooldown(t *testing.T) {
	id := "gesture-room"
	rooms[id] = &Room{CinemaAvatars: map[string]json.RawMessage{"a": {1}, "b": {1}}}
	defer delete(rooms, id)
	for _, uid := range []string{"a", "b", "other"} {
		c := &Client{userID: uid, rooms: map[string]string{id: "viewer"}, send: make(chan Message, 3)}
		clients[c] = true
		defer delete(clients, c)
	}
	var sender *Client
	for c := range clients {
		if c.userID == "a" {
			sender = c
		}
	}
	m := Message{Data: json.RawMessage(`{"roomId":"gesture-room","kind":"wave","target":"b"}`)}
	handleGesture(sender, m)
	handleGesture(sender, m)
	for c := range clients {
		if !c.isInRoom(id) {
			continue
		}
		if c.userID == "other" {
			if len(c.send) != 0 {
				t.Fatal("gesture delivered to bystander")
			}
			continue
		}
		if len(c.send) != 1 {
			t.Fatal("expected a single gesture")
		}
		var got gesture
		if json.Unmarshal((<-c.send).Data, &got) != nil || got.UserID != "a" || got.Target != "b" {
			t.Fatal(got)
		}
	}
}
