package main

import (
	"encoding/json"
	"testing"
)

func TestFeatureSnapshotAndPermissions(t *testing.T) {
	const id = "room-feature-test"
	r := &Room{ID: id, HostID: "owner", Participants: map[string]string{"co": "co-host", "viewer": "viewer"}, CurrentStreamerID: "owner", Queue: []QueueItem{{ID: "first"}}}
	rooms[id] = r
	defer delete(rooms, id)
	c := &Client{userID: "viewer", send: make(chan Message, 8), rooms: map[string]string{id: "viewer"}}
	data, _ := json.Marshal(QueueRemoveData{RoomID: id, QueueItemID: "first"})
	handleQueueRemove(c, Message{Data: data})
	if len(r.Queue) != 1 || !r.managesQueue("co") {
		t.Fatal("wrong queue permissions")
	}
	if !r.updatePoll("owner", "poll_started", json.RawMessage(`{"id":"p","question":"Watch?"}`)) {
		t.Fatal("missing poll")
	}
	for _, choice := range []string{"yes", "no"} {
		raw, _ := json.Marshal(map[string]string{"pollId": "p", "choice": choice})
		if !r.updatePoll("viewer", "poll_voted", raw) {
			t.Fatal("vote rejected")
		}
	}
	var a RealtimeRoomAccess
	a.Room.ID = id
	a.Room.HostID = "owner"
	upsertAuthorizedRoom(&a)
	peer := &Client{send: make(chan Message, 3)}
	sendRoomFeatures(peer, id)
	if len(peer.send) != 3 {
		t.Fatal("missing snapshot")
	}
	q, p := <-peer.send, <-peer.send
	var queue QueueUpdatedData
	var poll roomPoll
	if q.Channel != "room-"+id || json.Unmarshal(q.Data, &queue) != nil || len(queue.Queue) != 1 || queue.Queue[0].ID != "first" {
		t.Fatal("missing queue on rejoin")
	}
	if p.Event != "poll_state" || json.Unmarshal(p.Data, &poll) != nil || len(poll.Votes) != 1 || poll.Votes["viewer"] != "no" {
		t.Fatal("wrong vote on rejoin")
	}
	if rooms[id].updatePoll("viewer", "poll_closed", json.RawMessage(`{"pollId":"p"}`)) || !rooms[id].updatePoll("owner", "poll_closed", json.RawMessage(`{"pollId":"p"}`)) || rooms[id].poll != nil {
		t.Fatal("wrong close result")
	}
}

func TestUserBroadcastReachesEverySession(t *testing.T) {
	a, b, other := &Client{userID: "dm-a", send: make(chan Message, 1)}, &Client{userID: "dm-a", send: make(chan Message, 1)}, &Client{userID: "dm-b", send: make(chan Message, 1)}
	mutex.Lock()
	clients[a], clients[b], clients[other] = true, true, true
	mutex.Unlock()
	defer func() {
		mutex.Lock()
		defer mutex.Unlock()
		delete(clients, a)
		delete(clients, b)
		delete(clients, other)
	}()
	broadcastToSpecificUser("dm-a", "incoming_message", map[string]string{"senderId": "dm-a"})
	if len(a.send) != 1 || len(b.send) != 1 || len(other.send) != 0 {
		t.Fatal("incorrect private message fanout")
	}
}
