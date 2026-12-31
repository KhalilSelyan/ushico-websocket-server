package main

import (
	"encoding/json"
	"testing"
	"time"
)

func TestActivityRoles(t *testing.T) {
	r := &Room{HostID: "host", CurrentStreamerID: "viewer", CinemaAvatars: map[string]json.RawMessage{"viewer": {1}, "host": {1}}}
	for _, tc := range []struct {
		user, kind, target string
		ok                 bool
	}{
		{"host", "start", "", false}, {"viewer", "start", "", true}, {"host", "ready", "", true}, {"guest-id", "score", "", false}, {"viewer", "offer", "viewer", false}, {"host", "accept", "viewer", true}, {"host", "throw", "missing", false}, {"host", "unknown", "", false}} {
		if allowedActivity(r, activity{User: tc.user, Kind: tc.kind, Target: tc.target}) != tc.ok {
			t.Error(tc)
		}
	}
}

func TestReauthorizationPreservesParty(t *testing.T) {
	var access RealtimeRoomAccess
	access.Room.ID = "party-rejoin"
	rooms[access.Room.ID] = &Room{party: partyState{paused: true, ready: map[string]bool{"viewer": true}, votes: map[string]bool{"host": true}, deadline: 1234}}
	defer delete(rooms, access.Room.ID)
	upsertAuthorizedRoom(&access)
	p := rooms[access.Room.ID].party
	if !p.paused || !p.ready["viewer"] || !p.votes["host"] || p.deadline != 1234 {
		t.Fatal("lost party on rejoin")
	}
}

func TestMutedMemberCanReadPlaybackOnly(t *testing.T) {
	r := &Room{MutedUsers: map[string]MuteInfo{"viewer": {ExpiresAt: time.Now().Add(time.Minute)}}}
	for _, kind := range []string{"snapshot", "ready", "drawing", "skip"} {
		if allowedActivity(r, activity{User: "viewer", Kind: kind}) != (kind == "snapshot") {
			t.Error(kind)
		}
	}
}

func TestPlaybackChangePreservesInvitations(t *testing.T) {
	p := partyState{offers: map[string]activity{"first": {User: "a", Target: "b"}}, paused: true, stamps: map[string]int{"old": 10}}
	p.resetPlayback("next")
	if p.offers["first"].Target != "b" || p.paused || len(p.stamps) != 0 {
		t.Fatal("incorrect playback reset")
	}
}
