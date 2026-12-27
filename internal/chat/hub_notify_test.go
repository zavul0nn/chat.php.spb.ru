package chat

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestNotifyStaffThreshold(t *testing.T) {
	h := &Hub{presences: map[string]*Presence{}}
	high := &Presence{Key: "high", Nick: "high", Access: 200, hub: h}
	low := &Presence{Key: "low", Nick: "low", Access: 100, hub: h}
	high.client = &client{hub: h, presence: high, send: make(chan []byte, 2), done: make(chan struct{})}
	low.client = &client{hub: h, presence: low, send: make(chan []byte, 2), done: make(chan struct{})}
	h.presences[high.Key] = high
	h.presences[low.Key] = low

	h.NotifyStaff(200, "ADDBAN <bad>")
	select {
	case data := <-high.client.send:
		var payload map[string]any
		if err := json.Unmarshal(data, &payload); err != nil {
			t.Fatalf("admin notice JSON: %v", err)
		}
		if payload["type"] != "notice" || payload["admin"] != true {
			t.Fatalf("unexpected notice payload: %v", payload)
		}
		if payload["text"] != "ADDBAN <bad>" {
			t.Fatalf("notice text = %v", payload["text"])
		}
		htmlText, _ := payload["html"].(string)
		if !strings.Contains(htmlText, "&lt;bad&gt;") || strings.Contains(htmlText, "<bad>") {
			t.Fatalf("notice html was not escaped: %q", htmlText)
		}
	default:
		t.Fatal("admin with sufficient access received no notice")
	}
	select {
	case data := <-low.client.send:
		t.Fatalf("low-access user received staff notice: %s", data)
	default:
	}
}
