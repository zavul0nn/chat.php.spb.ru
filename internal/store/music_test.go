package store

import (
	"context"
	"testing"
)

func TestMusicStoreLifecycle(t *testing.T) {
	ctx := context.Background()
	st := openResetTestStore(t)
	uid, err := st.CreateUser(ctx, &User{Nick: "Admin", PasswordHash: "x"})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	section, err := st.CreateMusicSection(ctx, "Рок")
	if err != nil {
		t.Fatalf("create section: %v", err)
	}
	track := &MusicTrack{
		SectionID: &section.ID, Title: "Песня", Artist: "Группа",
		Filename: "song.mp3", OriginalName: "song.mp3", MIME: "audio/mpeg",
		Size: 42, UploadedBy: &uid, UploadedNick: "Admin",
	}
	if err := st.CreateMusicTrack(ctx, track); err != nil {
		t.Fatalf("create track: %v", err)
	}
	if !track.Active {
		t.Fatal("new track should be active")
	}
	got, err := st.GetMusicTrack(ctx, track.ID)
	if err != nil {
		t.Fatalf("get track: %v", err)
	}
	if got.Title != "Песня" || got.SectionName != "Рок" || !got.Active {
		t.Fatalf("unexpected track: %+v", got)
	}
	tracks, err := st.ListMusicTracks(ctx, false)
	if err != nil || len(tracks) != 1 || tracks[0].ID != track.ID {
		t.Fatalf("list tracks = %+v, err = %v", tracks, err)
	}

	playReq := &MusicRequest{
		Kind: "play", TrackID: &track.ID, UserID: &uid,
		SessionID: "session", Nick: "Admin",
	}
	if err := st.CreateMusicRequest(ctx, playReq); err != nil {
		t.Fatalf("create play request: %v", err)
	}
	if err := st.CreateMusicRequest(ctx, &MusicRequest{
		Kind: "play", TrackID: &track.ID, UserID: &uid,
		SessionID: "session", Nick: "Admin",
	}); err != nil {
		t.Fatalf("create second play request: %v", err)
	}
	count, err := st.CountPendingMusicRequests(ctx, "play", &uid, "session")
	if err != nil || count != 2 {
		t.Fatalf("pending play count = %d, err = %v", count, err)
	}
	ids, err := st.PendingMusicPlayTrackIDs(ctx, &uid, "session")
	if err != nil || len(ids) != 1 || ids[0] != track.ID {
		t.Fatalf("pending track ids = %v, err = %v", ids, err)
	}
	queue, err := st.ListPendingMusicRequests(ctx, "play", 10)
	if err != nil || len(queue) != 2 || queue[0].TrackTitle != "Песня" {
		t.Fatalf("pending queue = %+v, err = %v", queue, err)
	}
	allQueue, err := st.ListPendingMusicRequests(ctx, "play", 0)
	if err != nil || len(allQueue) != 2 {
		t.Fatalf("unlimited pending queue = %+v, err = %v", allQueue, err)
	}
	gotReq, err := st.GetMusicRequest(ctx, playReq.ID)
	if err != nil || gotReq.TrackTitle != "Песня" || gotReq.TrackArtist != "Группа" {
		t.Fatalf("get request = %+v, err = %v", gotReq, err)
	}
	originalTitle, originalArtist := track.Title, track.Artist
	track.Title = "Новая песня"
	track.Artist = "Новая группа"
	track.SectionID = nil
	if err := st.UpdateMusicTrack(ctx, track); err != nil {
		t.Fatalf("move track to no section: %v", err)
	}
	updated, err := st.GetMusicTrack(ctx, track.ID)
	if err != nil || updated.Title != "Новая песня" || updated.Artist != "Новая группа" || updated.SectionID != nil {
		t.Fatalf("updated track = %+v, err = %v", updated, err)
	}
	track.Title, track.Artist, track.SectionID = originalTitle, originalArtist, &section.ID
	if err := st.UpdateMusicTrack(ctx, track); err != nil {
		t.Fatalf("restore track: %v", err)
	}

	addReq := &MusicRequest{
		Kind: "add", UserID: &uid, SessionID: "session", Nick: "Admin",
		Title: "Новая песня", Artist: "Группа", URL: "https://example.com/song",
	}
	if err := st.CreateMusicRequest(ctx, addReq); err != nil {
		t.Fatalf("create add request: %v", err)
	}
	if err := st.SetMusicRequestStatus(ctx, addReq.ID, "fulfilled", "Admin"); err != nil {
		t.Fatalf("fulfill add request: %v", err)
	}
	if err := st.SetMusicRequestStatus(ctx, addReq.ID, "rejected", "Admin"); err == nil {
		t.Fatal("already handled request should not change again")
	}

	if err := st.DeactivateMusicTrack(ctx, track.ID, "Admin"); err != nil {
		t.Fatalf("deactivate track: %v", err)
	}
	got, err = st.GetMusicTrack(ctx, track.ID)
	if err != nil || got.Active {
		t.Fatalf("deactivated track = %+v, err = %v", got, err)
	}
	count, err = st.CountPendingMusicRequests(ctx, "play", &uid, "session")
	if err != nil || count != 0 {
		t.Fatalf("pending play count after deactivate = %d, err = %v", count, err)
	}
	all, err := st.ListMusicTracks(ctx, true)
	if err != nil || len(all) != 1 {
		t.Fatalf("all tracks = %+v, err = %v", all, err)
	}
	if err := st.RenameMusicSection(ctx, section.ID, "Поп"); err != nil {
		t.Fatalf("rename section: %v", err)
	}
	if err := st.DeleteMusicSection(ctx, section.ID); err != nil {
		t.Fatalf("delete section: %v", err)
	}
	got, err = st.GetMusicTrack(ctx, track.ID)
	if err != nil || got.SectionID != nil {
		t.Fatalf("track section after section delete = %+v, err = %v", got, err)
	}
}
