package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strconv"
	"time"
)

func publishChat(w http.ResponseWriter, r *http.Request) {
	secret := os.Getenv("WEBSOCKET_AUTH_SECRET")
	if r.Method != "POST" || secret == "" {
		w.WriteHeader(403)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 65536))
	ts := r.Header.Get("X-Chat-Time")
	stamp, e := strconv.ParseInt(ts, 10, 64)
	sig, _ := hex.DecodeString(r.Header.Get("X-Chat-Signature"))
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("chat:" + ts + ":"))
	mac.Write(body)
	if err != nil || e != nil || stamp < time.Now().Unix()-60 || stamp > time.Now().Unix()+60 || !hmac.Equal(mac.Sum(nil), sig) {
		w.WriteHeader(403)
		return
	}
	var msg struct {
		PlaybackSession string `json:"playbackSession,omitempty"`
		PlaybackSecond  int    `json:"playbackSecond,omitempty"`
		MessageID       string `json:"messageId"`
		RoomID          string `json:"roomId"`
	}
	if json.Unmarshal(body, &msg) != nil || !validateRoomID(msg.RoomID) {
		w.WriteHeader(400)
		return
	}
	rememberChatPosition(msg.RoomID, msg.MessageID, msg.PlaybackSession, msg.PlaybackSecond)
	broadcastToRoom(msg.RoomID, "room_message", json.RawMessage(body))
	w.WriteHeader(204)
}

// Make the position available to rejoining viewers before live delivery.
func rememberChatPosition(id, message, session string, second int) {
	if session == "" || message == "" || second < 0 {
		return
	}
	roomMutex.Lock()
	defer roomMutex.Unlock()
	r := rooms[id]
	if r == nil || r.StreamMetadata.SessionID != session {
		return
	}
	p := &r.party
	if p.session != session || p.votes == nil {
		*p = partyState{session: session, votes: map[string]bool{}, offers: map[string]activity{}, stamps: map[string]int{}}
	}
	if p.stamps == nil {
		p.stamps = map[string]int{}
	}
	if len(p.stamps) < 1000 {
		p.stamps[message] = second
	}
}
