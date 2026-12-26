package main

import (
	"encoding/json"
	"testing"
	"time"
)

func TestPlaybackSessionLifecycle(t *testing.T) {
	room := &Room{CurrentStreamerID: "viewer", CurrentStreamMode: "url", StreamMetadata: StreamMetadata{SessionID: "new"}}
	frame := SyncData{VideoID: "new", URL: "https://example.test/sample"}
	if storePlayback(room, "other", frame) || storePlayback(room, "viewer", SyncData{VideoID: "old"}) {
		t.Fatal("stale frame accepted")
	}
	if !storePlayback(room, "viewer", frame) {
		t.Fatal("active frame rejected")
	}
	clearRoomStreamer(room)
	if room.CurrentVideo.VideoID != "" || storePlayback(room, "viewer", frame) {
		t.Fatal("playback survived stop")
	}
}
func TestSeatClaimsSurviveJoinAndRelease(t *testing.T) {
	resetStreamTestGlobals()
	room := &Room{ID: "test-room", CinemaAvatars: map[string]json.RawMessage{"a": json.RawMessage("{}")}, FaceModeParticipants: map[string]bool{"a": true}}
	rooms[room.ID] = room
	if reserveSeat(room, "a", 6) != 6 || reserveSeat(room, "b", 6) == 6 {
		t.Fatal("seat collision")
	}
	access := &RealtimeRoomAccess{}
	access.Room.ID = room.ID
	upsertAuthorizedRoom(access)
	room = rooms[room.ID]
	if len(room.Seats) != 2 || len(room.CinemaAvatars) != 1 {
		t.Fatal("join wiped existing state")
	}
	client := &Client{userID: "a", rooms: map[string]string{"test-room": "host"}}
	handleCinemaPresence(client, Message{Event: "cinema_leave", Data: json.RawMessage(`{"roomId":"test-room"}`)})
	if len(room.CinemaAvatars) != 0 || len(room.FaceModeParticipants) != 0 || len(room.Seats) != 1 || reserveSeat(room, "b", 6) != 6 {
		t.Fatal("exit did not release seat and avatar")
	}
}
func TestChatMuteExpires(t *testing.T) {
	r := &Room{MutedUsers: map[string]MuteInfo{"a": {ExpiresAt: time.Now().Add(time.Minute)}, "b": {ExpiresAt: time.Now().Add(-time.Minute)}}}
	if canSendChat(r, "a") || canSendChat(r, "guest-test") || !canSendChat(r, "b") || !canSendChat(r, "c") {
		t.Fatal("unexpected mute policy")
	}
}
func TestDelayedStopKeepsNewSource(t *testing.T) {
	resetStreamTestGlobals()
	room := &Room{ID: "test-room", CurrentStreamerID: "a", CurrentStreamMode: "url", StreamMetadata: StreamMetadata{SessionID: "new"}}
	rooms[room.ID] = room
	client := &Client{userID: "a", rooms: map[string]string{"test-room": "viewer"}}
	handleStreamModeChanged(client, Message{Data: json.RawMessage(`{"roomId":"test-room","mode":"none","metadata":{"sessionId":"old"}}`)})
	if room.CurrentStreamerID != "a" {
		t.Fatal("delayed stop cleared new source")
	}
}
