package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

func TestProfilePhotoLifecycle(t *testing.T) {
	ctx := context.Background()
	st, err := Open(filepath.Join(t.TempDir(), "photos.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	aliceID, err := st.CreateUser(ctx, &User{Nick: "Alice", PasswordHash: "x"})
	if err != nil {
		t.Fatal(err)
	}
	bobID, err := st.CreateUser(ctx, &User{Nick: "Bob", PasswordHash: "x"})
	if err != nil {
		t.Fatal(err)
	}
	alicePhoto := &ProfilePhoto{
		UserID: aliceID, Sex: 2, Filename: "alice.jpg", MIME: "image/jpeg",
		Size: 1000, Width: 100, Height: 100,
	}
	if err := st.CreateProfilePhoto(ctx, alicePhoto); err != nil {
		t.Fatal(err)
	}
	bobPhoto := &ProfilePhoto{
		UserID: bobID, Sex: 1, Filename: "bob.png", MIME: "image/png",
		Size: 2000, Width: 100, Height: 100,
	}
	if err := st.CreateProfilePhoto(ctx, bobPhoto); err != nil {
		t.Fatal(err)
	}
	if alicePhoto.ID == 0 || alicePhoto.CreatedAt == 0 {
		t.Fatal("photo id and timestamp were not assigned")
	}

	byAlice, err := st.ListProfilePhotosByUser(ctx, aliceID)
	if err != nil || len(byAlice) != 1 || byAlice[0].Nick != "Alice" {
		t.Fatalf("photos by user = %#v, err=%v", byAlice, err)
	}
	all, total, err := st.ListProfilePhotosGallery(ctx, "all", 0, 10)
	if err != nil || total != 2 || len(all) != 2 {
		t.Fatalf("all gallery = %d/%d, err=%v", len(all), total, err)
	}
	male, maleTotal, err := st.ListProfilePhotosGallery(ctx, "m", 0, 10)
	if err != nil || maleTotal != 1 || len(male) != 1 || male[0].UserID != bobID {
		t.Fatalf("male gallery = %#v/%d, err=%v", male, maleTotal, err)
	}
	if err := st.UpdateProfilePhotoSex(ctx, aliceID, 1); err != nil {
		t.Fatal(err)
	}
	if _, total, err := st.ListProfilePhotosGallery(ctx, "m", 0, 10); err != nil || total != 2 {
		t.Fatalf("male gallery after sex update = %d, err=%v", total, err)
	}

	comment := &ProfilePhotoComment{
		PhotoID: alicePhoto.ID, UserID: &bobID, Nick: "Bob", Body: "Классное фото",
	}
	if err := st.AddProfilePhotoComment(ctx, comment); err != nil {
		t.Fatal(err)
	}
	comments, err := st.ListProfilePhotoComments(ctx, alicePhoto.ID)
	if err != nil || len(comments) != 1 || comments[0].Body != "Классное фото" {
		t.Fatalf("comments = %#v, err=%v", comments, err)
	}
	if err := st.DeleteProfilePhotoComment(ctx, comment.ID); err != nil {
		t.Fatal(err)
	}
	comments, err = st.ListProfilePhotoComments(ctx, alicePhoto.ID)
	if err != nil || len(comments) != 0 {
		t.Fatalf("comments after delete = %#v, err=%v", comments, err)
	}

	voted, err := st.VoteProfilePhoto(ctx, alicePhoto.ID, bobID, 5)
	if err != nil || !voted {
		t.Fatalf("first vote = %v, err=%v", voted, err)
	}
	voted, err = st.VoteProfilePhoto(ctx, alicePhoto.ID, bobID, 1)
	if err != nil || voted {
		t.Fatalf("duplicate vote = %v, err=%v", voted, err)
	}
	if mark, err := st.GetProfilePhotoVote(ctx, alicePhoto.ID, bobID); err != nil || mark != 5 {
		t.Fatalf("vote mark = %d, err=%v", mark, err)
	}
	if top, total, err := st.ListProfilePhotosGallery(ctx, "top", 0, 10); err != nil || total != 2 ||
		len(top) != 2 || top[0].ID != alicePhoto.ID {
		t.Fatalf("top gallery = %#v/%d, err=%v", top, total, err)
	}
	if err := st.IncrementProfilePhotoViews(ctx, alicePhoto.ID); err != nil {
		t.Fatal(err)
	}
	photo, err := st.GetProfilePhoto(ctx, alicePhoto.ID)
	if err != nil {
		t.Fatal(err)
	}
	if photo.Views != 1 || photo.VoteUsers != 1 || photo.VoteScore != 5 || photo.Comments != 0 {
		t.Fatalf("photo counters = %#v", photo)
	}
	users, err := st.ListPhotoGalleryUsers(ctx)
	if err != nil || len(users) != 2 {
		t.Fatalf("gallery users = %#v, err=%v", users, err)
	}
	stats, err := st.PhotoGalleryStats(ctx)
	if err != nil || stats.All != 2 {
		t.Fatalf("gallery stats = %#v, err=%v", stats, err)
	}

	if err := st.DeleteProfilePhoto(ctx, alicePhoto.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetProfilePhoto(ctx, alicePhoto.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted photo lookup err = %v", err)
	}
	if comments, err := st.ListProfilePhotoComments(ctx, alicePhoto.ID); err != nil || len(comments) != 0 {
		t.Fatalf("remaining comments = %#v, err=%v", comments, err)
	}
}

func TestProfileViewLifecycle(t *testing.T) {
	ctx := context.Background()
	st, err := Open(filepath.Join(t.TempDir(), "views.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	targetID, err := st.CreateUser(ctx, &User{Nick: "Target", PasswordHash: "x"})
	if err != nil {
		t.Fatal(err)
	}
	viewerID, err := st.CreateUser(ctx, &User{Nick: "Viewer", PasswordHash: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.RecordProfileView(ctx, targetID, "u:1", &viewerID, "Viewer", 100); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordProfileView(ctx, targetID, "u:1", &viewerID, "Viewer", 200); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordProfileView(ctx, targetID, "g:guest", nil, "Гость", 300); err != nil {
		t.Fatal(err)
	}
	view, err := st.GetProfileView(ctx, targetID, "u:1")
	if err != nil || view.Views != 2 || view.ViewerNick != "Viewer" || view.LastViewedAt != 200 {
		t.Fatalf("profile view = %#v, err=%v", view, err)
	}
	views, err := st.ListProfileViewers(ctx, targetID, 150, 25)
	if err != nil || len(views) != 2 || views[0].ViewerNick != "Гость" {
		t.Fatalf("viewers = %#v, err=%v", views, err)
	}
	if len(views) > 0 && views[0].ViewerUserID != nil {
		t.Fatal("guest viewer unexpectedly has a user id")
	}
	totalViews, unique, err := st.ProfileViewStats(ctx, targetID)
	if err != nil || totalViews != 3 || unique != 2 {
		t.Fatalf("stats = %d/%d, err=%v", totalViews, unique, err)
	}
}

func TestGraphicNickLifecycle(t *testing.T) {
	ctx := context.Background()
	st, err := Open(filepath.Join(t.TempDir(), "nicks.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	userID, err := st.CreateUser(ctx, &User{Nick: "Pixel", PasswordHash: "x"})
	if err != nil {
		t.Fatal(err)
	}
	nick := &GraphicNick{
		UserID: userID, Filename: "a.png", OriginalName: "a.png",
		MIME: "image/png", Size: 100, Width: 10, Height: 10,
	}
	if err := st.SetGraphicNick(ctx, nick); err != nil {
		t.Fatal(err)
	}
	got, err := st.GetGraphicNick(ctx, userID)
	if err != nil || got.Nick != "Pixel" || got.Filename != "a.png" {
		t.Fatalf("graphic nick = %#v, err=%v", got, err)
	}
	nick.Filename = "b.png"
	if err := st.SetGraphicNick(ctx, nick); err != nil {
		t.Fatal(err)
	}
	got, err = st.GetGraphicNick(ctx, userID)
	if err != nil || got.Filename != "b.png" {
		t.Fatalf("replaced graphic nick = %#v, err=%v", got, err)
	}
	if list, err := st.ListGraphicNicks(ctx); err != nil || len(list) != 1 {
		t.Fatalf("graphic nick list = %#v, err=%v", list, err)
	}
	deleted, err := st.DeleteGraphicNick(ctx, userID)
	if err != nil || deleted.Filename != "b.png" {
		t.Fatalf("deleted graphic nick = %#v, err=%v", deleted, err)
	}
	if _, err := st.GetGraphicNick(ctx, userID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("graphic nick after delete err = %v", err)
	}
}
