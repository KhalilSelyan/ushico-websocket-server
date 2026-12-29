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
		RoomID string `json:"roomId"`
	}
	if json.Unmarshal(body, &msg) != nil || !validateRoomID(msg.RoomID) {
		w.WriteHeader(400)
		return
	}
	broadcastToRoom(msg.RoomID, "room_message", json.RawMessage(body))
	w.WriteHeader(204)
}
