package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

func TestMarriageProposalAcceptDivorce(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "marriages.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ctx := context.Background()
	alice, err := st.CreateUser(ctx, &User{Nick: "Alice", PasswordHash: "x"})
	if err != nil {
		t.Fatal(err)
	}
	bob, err := st.CreateUser(ctx, &User{Nick: "Bob", PasswordHash: "x"})
	if err != nil {
		t.Fatal(err)
	}
	carol, err := st.CreateUser(ctx, &User{Nick: "Carol", PasswordHash: "x"})
	if err != nil {
		t.Fatal(err)
	}
	first := &Marriage{ProposerID: alice, PartnerID: bob, ProposerNick: "Alice", PartnerNick: "Bob", Message: "Привет"}
	if err := st.CreateMarriageProposal(ctx, first); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateMarriageProposal(ctx, &Marriage{
		ProposerID: alice, PartnerID: carol, ProposerNick: "Alice", PartnerNick: "Carol",
	}); !errors.Is(err, ErrPendingProposal) {
		t.Fatalf("second outgoing proposal err = %v", err)
	}
	second := &Marriage{ProposerID: carol, PartnerID: bob, ProposerNick: "Carol", PartnerNick: "Bob"}
	if err := st.CreateMarriageProposal(ctx, second); err != nil {
		t.Fatal(err)
	}
	if err := st.AcceptMarriageProposal(ctx, first.ID, bob); err != nil {
		t.Fatal(err)
	}
	active, err := st.ActiveMarriageForUser(ctx, alice)
	if err != nil || active.ID != first.ID || active.Status != "active" {
		t.Fatalf("active marriage = %#v, err=%v", active, err)
	}
	pending, err := st.ListPendingProposalsForPartner(ctx, bob)
	if err != nil || len(pending) != 0 {
		t.Fatalf("pending after accept = %#v, err=%v", pending, err)
	}
	declined, err := st.GetMarriage(ctx, second.ID)
	if err != nil || declined.Status != "declined" {
		t.Fatalf("other pending = %#v, err=%v", declined, err)
	}
	if err := st.CreateMarriageProposal(ctx, &Marriage{
		ProposerID: alice, PartnerID: carol, ProposerNick: "Alice", PartnerNick: "Carol",
	}); !errors.Is(err, ErrMarriageConflict) {
		t.Fatalf("proposal during active marriage err = %v", err)
	}
	if err := st.DivorceMarriage(ctx, first.ID, bob, "разошлись"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.ActiveMarriageForUser(ctx, alice); !errors.Is(err, ErrNotFound) {
		t.Fatalf("active after divorce err = %v", err)
	}
	divorces, err := st.ListRecentDivorces(ctx, 10)
	if err != nil || len(divorces) != 1 || divorces[0].DivorceReason != "разошлись" {
		t.Fatalf("recent divorces = %#v, err=%v", divorces, err)
	}
	if err := st.AcceptMarriageProposal(ctx, first.ID, bob); !errors.Is(err, ErrNotFound) {
		t.Fatalf("accept after divorce err = %v", err)
	}
}

func TestMarriageCancelAndDecline(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "marriages2.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ctx := context.Background()
	alice, err := st.CreateUser(ctx, &User{Nick: "Alice", PasswordHash: "x"})
	if err != nil {
		t.Fatal(err)
	}
	bob, err := st.CreateUser(ctx, &User{Nick: "Bob", PasswordHash: "x"})
	if err != nil {
		t.Fatal(err)
	}
	one := &Marriage{ProposerID: alice, PartnerID: bob, ProposerNick: "Alice", PartnerNick: "Bob"}
	if err := st.CreateMarriageProposal(ctx, one); err != nil {
		t.Fatal(err)
	}
	if err := st.CancelMarriageProposal(ctx, one.ID, bob); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cancel by target err = %v", err)
	}
	if err := st.CancelMarriageProposal(ctx, one.ID, alice); err != nil {
		t.Fatal(err)
	}
	two := &Marriage{ProposerID: bob, PartnerID: alice, ProposerNick: "Bob", PartnerNick: "Alice"}
	if err := st.CreateMarriageProposal(ctx, two); err != nil {
		t.Fatal(err)
	}
	if err := st.DeclineMarriageProposal(ctx, two.ID, alice); err != nil {
		t.Fatal(err)
	}
}
