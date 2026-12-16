package storage

import (
	"errors"
	"path/filepath"
	"testing"

	"Synapse_server/database"
	"Synapse_server/models"
)

func newEnhancementTestStorage(t *testing.T) (*Storage, func()) {
	t.Helper()
	t.Setenv("DB_PATH", filepath.Join(t.TempDir(), "synapse-test.db"))
	db, err := database.New()
	if err != nil {
		t.Fatal(err)
	}
	for _, user := range []struct{ id, name string }{
		{"u1", "alice"}, {"u2", "bob"}, {"u3", "charlie"},
	} {
		if _, err := db.DB.Exec(
			"INSERT INTO users (id, username, password) VALUES (?, ?, ?)",
			user.id, user.name, "test",
		); err != nil {
			_ = db.Close()
			t.Fatal(err)
		}
	}
	store := New(db)
	return store, func() { _ = db.Close() }
}

func TestForwardGroupMessageChecksMembershipAndPersistsMetadata(t *testing.T) {
	store, cleanup := newEnhancementTestStorage(t)
	defer cleanup()

	source, err := store.CreateGroup("Source", "u1")
	if err != nil { t.Fatal(err) }
	target, err := store.CreateGroup("Target", "u1")
	if err != nil { t.Fatal(err) }
	privateTarget, err := store.CreateGroup("Private", "u2")
	if err != nil { t.Fatal(err) }

	original := models.GroupMessage{
		ID: "source-message", GroupID: source.ID, Sender: "u2",
		Username: "bob", Data: "Forward this message", CreatedAt: 100,
	}
	if err := store.AddMember(source.ID, "u2"); err != nil { t.Fatal(err) }
	if err := store.SaveGroupMessage(original); err != nil { t.Fatal(err) }

	forwarded, err := store.ForwardGroupMessage("u1", source.ID, original.ID, []string{target.ID, target.ID})
	if err != nil { t.Fatalf("forward should succeed for a member: %v", err) }
	if len(forwarded) != 1 {
		t.Fatalf("duplicate destination should be deduplicated; got %d messages", len(forwarded))
	}
	if forwarded[0].Data != original.Data || forwarded[0].ForwardedFrom != "bob" || forwarded[0].ForwardedFromGroup != "Source" {
		t.Fatalf("forward metadata is incorrect: %#v", forwarded[0])
	}

	if _, err := store.ForwardGroupMessage("u3", source.ID, original.ID, []string{target.ID}); !errors.Is(err, ErrGroupAccess) {
		t.Fatalf("non-member must not forward from source group, got %v", err)
	}
	if _, err := store.ForwardGroupMessage("u1", source.ID, original.ID, []string{privateTarget.ID}); !errors.Is(err, ErrGroupAccess) {
		t.Fatalf("non-member destination must be rejected, got %v", err)
	}

	var privateCount int
	if err := store.db.DB.QueryRow("SELECT COUNT(*) FROM messages WHERE group_id = ?", privateTarget.ID).Scan(&privateCount); err != nil {
		t.Fatal(err)
	}
	if privateCount != 0 {
		t.Fatalf("unauthorized destination must remain untouched, got %d messages", privateCount)
	}
}

func TestChatWallpaperIsScopedToUserAndChat(t *testing.T) {
	store, cleanup := newEnhancementTestStorage(t)
	defer cleanup()

	group, err := store.CreateGroup("Team", "u1")
	if err != nil { t.Fatal(err) }

	chatID := GetChatID("u1", "u2")
	allowed, err := store.CanAccessChat("u1", chatID)
	if err != nil || !allowed {
		t.Fatalf("chat participant should have access: allowed=%v err=%v", allowed, err)
	}
	allowed, err = store.CanAccessChat("u3", chatID)
	if err != nil || allowed {
		t.Fatalf("unrelated user must not have access: allowed=%v err=%v", allowed, err)
	}
	allowed, err = store.CanAccessChat("u1", "group:"+group.ID)
	if err != nil || !allowed {
		t.Fatalf("group member should have access: allowed=%v err=%v", allowed, err)
	}

	if err := store.SetChatWallpaper("u1", chatID, "/uploads/chat-wallpapers/example.png"); err != nil {
		t.Fatal(err)
	}
	wallpaper, err := store.GetChatWallpaper("u1", chatID)
	if err != nil || wallpaper != "/uploads/chat-wallpapers/example.png" {
		t.Fatalf("unexpected wallpaper: %q err=%v", wallpaper, err)
	}
	otherUserWallpaper, err := store.GetChatWallpaper("u2", chatID)
	if err != nil || otherUserWallpaper != "" {
		t.Fatalf("wallpaper must be private to the setting user: %q err=%v", otherUserWallpaper, err)
	}
	if err := store.DeleteChatWallpaper("u1", chatID); err != nil {
		t.Fatal(err)
	}
	wallpaper, err = store.GetChatWallpaper("u1", chatID)
	if err != nil || wallpaper != "" {
		t.Fatalf("wallpaper should be removed: %q err=%v", wallpaper, err)
	}
}

func TestMessageStatusCanOnlyBeUpdatedByRecipient(t *testing.T) {
	store, cleanup := newEnhancementTestStorage(t)
	defer cleanup()

	_, err := store.db.DB.Exec(`
		INSERT INTO messages (id, chat_id, sender, receiver, data, created_at, status)
		VALUES ('private-message', 'u1:u2', 'u1', 'u2', 'ciphertext', 1, 'sent')
	`)
	if err != nil { t.Fatal(err) }

	if updated, err := store.UpdateMessageStatusByReceiver("private-message", "u3", "u1", "read"); err != nil || updated {
		t.Fatalf("unrelated recipient must not update message: updated=%v err=%v", updated, err)
	}
	if updated, err := store.UpdateMessageStatusByReceiver("private-message", "u2", "u3", "read"); err != nil || updated {
		t.Fatalf("a recipient must not spoof another sender: updated=%v err=%v", updated, err)
	}
	var status string
	if err := store.db.DB.QueryRow("SELECT status FROM messages WHERE id = 'private-message'").Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "sent" {
		t.Fatalf("unrelated user must not update message status; got %q", status)
	}

	if updated, err := store.UpdateMessageStatusByReceiver("private-message", "u2", "u1", "read"); err != nil || !updated {
		t.Fatalf("message recipient should be able to mark as read: updated=%v err=%v", updated, err)
	}
	if updated, err := store.UpdateMessageStatusByReceiver("private-message", "u2", "u1", "delivered"); err != nil || !updated {
		t.Fatalf("same recipient should be able to confirm delivery without downgrading read: updated=%v err=%v", updated, err)
	}
	if err := store.db.DB.QueryRow("SELECT status FROM messages WHERE id = 'private-message'").Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "read" {
		t.Fatalf("read status must not move backwards; got %q", status)
	}
}

func TestProfileAvatarURLIsPersistedAndPubliclyReturned(t *testing.T) {
	store, cleanup := newEnhancementTestStorage(t)
	defer cleanup()

	const avatarURL = "/uploads/avatars/alice-test.png"
	if err := store.SetAvatarURL("u1", avatarURL); err != nil {
		t.Fatalf("SetAvatarURL: %v", err)
	}
	got, err := store.GetAvatarURL("u1")
	if err != nil || got != avatarURL {
		t.Fatalf("GetAvatarURL = %q, %v; want %q", got, err, avatarURL)
	}

	profile, err := store.GetProfile("u1")
	if err != nil {
		t.Fatalf("GetProfile: %v", err)
	}
	if profile.AvatarURL != avatarURL {
		t.Fatalf("profile avatar_url = %q, want %q", profile.AvatarURL, avatarURL)
	}

	users, err := store.GetAllUsers()
	if err != nil {
		t.Fatalf("GetAllUsers: %v", err)
	}
	found := false
	for _, user := range users {
		if user.ID == "u1" {
			found = true
			if user.AvatarURL != avatarURL {
				t.Fatalf("user avatar_url = %q, want %q", user.AvatarURL, avatarURL)
			}
		}
	}
	if !found {
		t.Fatal("expected user u1 in GetAllUsers")
	}

	if err := store.SetAvatarURL("u1", ""); err != nil {
		t.Fatalf("remove avatar URL: %v", err)
	}
	got, err = store.GetAvatarURL("u1")
	if err != nil || got != "" {
		t.Fatalf("GetAvatarURL after removal = %q, %v; want empty", got, err)
	}
}