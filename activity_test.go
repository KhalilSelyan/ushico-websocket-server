package main

import (
	"encoding/json"
	"testing"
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
