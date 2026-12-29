package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestConnectionOwnership(t *testing.T) {
	a, b := &Client{userID: "owner"}, &Client{userID: "owner"}
	r := &Room{publisher: a, CurrentStreamerID: "owner"}
	if !r.claimCinema(a) || r.claimCinema(b) || r.releaseCinema(b) || !r.otherPublisher(b) || r.otherPublisher(a) {
		t.Fatal("sibling controlled another window")
	}
	if !r.releaseCinema(a) || !r.claimCinema(b) || r.releaseCinema(a) {
		t.Fatal("cinema handoff failed")
	}
}
func TestBoardAndGuessScope(t *testing.T) {
	l := loungeState{RoundID: "current"}
	m := activity{User: "player", Token: "bingo", Kind: "score"}
	if !l.apply(&m) || l.apply(&m) || l.Scores[m.User] != 1 {
		t.Fatal("duplicate board point")
	}
	m.User = "other"
	if !l.apply(&m) {
		t.Fatal("independent player blocked")
	}
	if l.apply(&activity{Kind: "guess", Token: "old"}) || !l.apply(&activity{Kind: "guess", Token: "sketch"}) {
		t.Fatal("wrong guess scope")
	}
}
func TestPublishRequiresSignature(t *testing.T) {
	t.Setenv("WEBSOCKET_AUTH_SECRET", "test-only")
	w := httptest.NewRecorder()
	publishChat(w, httptest.NewRequest("POST", "/ws/chat", strings.NewReader("{}")))
	if w.Code != 403 {
		t.Fatal(w.Code)
	}
}
