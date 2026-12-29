package main

import "testing"

func TestSeatReservation(t *testing.T) {
	r := &Room{Seats: map[string]int{"host": 2, "other": 3}}
	if i, ok := reserveNeighbor(r, "guest", 2); !ok || i != 1 || r.Seats["guest"] != 1 {
		t.Fatal(r.Seats)
	}
	for _, seat := range []int{2, 4, 0} {
		if _, ok := reserveNeighbor(r, "late", seat); ok {
			t.Fatal(seat)
		}
	}
}
func TestRoundSnapshot(t *testing.T) {
	var l loungeState
	l.apply(&activity{Kind: "puzzle", Token: "first"})
	score := activity{Kind: "score", User: "one", Token: "first", Value: 500}
	if !l.apply(&score) || score.Value != 1 || l.apply(&score) {
		t.Fatal(score)
	}
	snap := activity{Kind: "snapshot"}
	l.apply(&snap)
	l.apply(&activity{Kind: "puzzle", Token: "second"})
	if l.apply(&score) {
		t.Fatal("stale answer")
	}
	score.Token = "second"
	if !l.apply(&score) || score.Value != 2 || snap.Lounge.Scores["one"] != 1 || !snap.Lounge.Answers["one"] {
		t.Fatal(score)
	}
}

func TestSpareConnectionDoesNotStopStream(t *testing.T) {
	const id = "spare-test"
	tab := func() *Client {
		c := &Client{userID: "owner", channels: map[string]bool{}, send: make(chan Message, 4)}
		c.subscribe("room-" + id)
		t.Cleanup(func() { c.unsubscribe("room-" + id) })
		return c
	}
	owner, spare := tab(), tab()
	r := &Room{ID: id, CurrentStreamerID: "owner", publisher: owner}
	rooms[id] = r
	defer delete(rooms, id)
	if !detachConnection(spare, id) || r.publisher != owner || r.CurrentStreamerID != "owner" {
		t.Fatal("spare disconnected publisher")
	}
	tab()
	if !detachConnection(owner, id) || r.publisher != nil || r.CurrentStreamerID != "" {
		t.Fatal("stale publisher")
	}
}
