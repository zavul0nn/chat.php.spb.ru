package store

import (
	"context"
	"testing"
)

func TestUserMessagesHistory(t *testing.T) {
	ctx := context.Background()
	st := openResetTestStore(t)
	uid, err := st.CreateUser(ctx, &User{Nick: "Eve", PasswordHash: "x"})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	insert := func(kind, nick, text string, fromID *int64) {
		t.Helper()
		if err := st.InsertMessage(ctx, &Message{
			Kind: kind, FromID: fromID, FromNick: nick, Text: text,
		}); err != nil {
			t.Fatalf("insert %s message: %v", kind, err)
		}
	}
	insert("private", "Eve", "secret", &uid)
	insert("public", "Eve", "first public", &uid)
	insert("action", "Eve", "second action", &uid)
	insert("big", "Eve", "third big", &uid)
	insert("public", "Guest", "guest public", nil)
	insert("public", "Guest", "guest second", nil)

	authMsgs, err := st.UserMessages(ctx, &uid, "Eve", 2)
	if err != nil {
		t.Fatalf("auth user messages: %v", err)
	}
	if len(authMsgs) != 2 || authMsgs[0].Text != "second action" || authMsgs[1].Text != "third big" {
		t.Fatalf("unexpected auth history: %+v", authMsgs)
	}
	guestMsgs, err := st.UserMessages(ctx, nil, "Guest", 10)
	if err != nil {
		t.Fatalf("guest user messages: %v", err)
	}
	if len(guestMsgs) != 2 || guestMsgs[0].Text != "guest public" || guestMsgs[1].Text != "guest second" {
		t.Fatalf("unexpected guest history: %+v", guestMsgs)
	}
}

func TestLastPublicMessages(t *testing.T) {
	ctx := context.Background()
	st := openResetTestStore(t)
	uid, err := st.CreateUser(ctx, &User{Nick: "Eve", PasswordHash: "x"})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	insert := func(kind, room, text string) {
		t.Helper()
		if err := st.InsertMessage(ctx, &Message{
			Room: room, Kind: kind, FromID: &uid, FromNick: "Eve", Text: text,
		}); err != nil {
			t.Fatalf("insert %s message: %v", kind, err)
		}
	}
	insert("public", "main", "first")
	insert("private", "main", "secret")
	insert("action", "main", "second")
	insert("notice", "main", "system")
	insert("big", "flirt", "third")
	insert("join", "main", "joined")

	msgs, err := st.LastPublicMessages(ctx, 10)
	if err != nil {
		t.Fatalf("last public messages: %v", err)
	}
	if len(msgs) != 3 {
		t.Fatalf("got %d public messages, want 3: %+v", len(msgs), msgs)
	}
	want := []struct {
		kind, room, text string
	}{
		{"public", "main", "first"},
		{"action", "main", "second"},
		{"big", "flirt", "third"},
	}
	for i, w := range want {
		if msgs[i].Kind != w.kind || msgs[i].Room != w.room || msgs[i].Text != w.text {
			t.Fatalf("message %d = %+v, want %+v", i, msgs[i], w)
		}
	}
	limited, err := st.LastPublicMessages(ctx, 2)
	if err != nil {
		t.Fatalf("limited public messages: %v", err)
	}
	if len(limited) != 2 || limited[0].Text != "second" || limited[1].Text != "third" {
		t.Fatalf("unexpected limited feed: %+v", limited)
	}
}
