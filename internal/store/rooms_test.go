package store

import (
	"context"
	"path/filepath"
	"testing"
)

func TestRenameRoomMovesMessages(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "rooms.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()

	if err := st.CreateRoom(ctx, &Room{Name: "flirt", Title: "Флирт"}); err != nil {
		t.Fatal(err)
	}
	if err := st.InsertMessage(ctx, &Message{Room: "flirt", Kind: "msg", Text: "привет"}); err != nil {
		t.Fatal(err)
	}
	if err := st.RenameRoom(ctx, "flirt", "flirt2"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetRoom(ctx, "flirt"); err == nil {
		t.Fatal("old room still exists")
	}
	if _, err := st.GetRoom(ctx, "flirt2"); err != nil {
		t.Fatalf("new room: %v", err)
	}
	msgs, err := st.LastMessages(ctx, "flirt2", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 1 || msgs[0].Text != "привет" {
		t.Fatalf("messages after rename: %+v", msgs)
	}
	oldMsgs, err := st.LastMessages(ctx, "flirt", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(oldMsgs) != 0 {
		t.Fatalf("old room still has messages: %+v", oldMsgs)
	}
}

func TestRenameRoomRejectsExistingName(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "rooms.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()

	for _, name := range []string{"flirt", "flirt2"} {
		if err := st.CreateRoom(ctx, &Room{Name: name, Title: name}); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.RenameRoom(ctx, "flirt", "flirt2"); err == nil {
		t.Fatal("rename over an existing room must fail")
	}
	if _, err := st.GetRoom(ctx, "flirt"); err != nil {
		t.Fatalf("source room must remain after failed rename: %v", err)
	}
}
