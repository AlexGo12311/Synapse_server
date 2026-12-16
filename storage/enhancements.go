package storage

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"Synapse_server/models"

	"github.com/google/uuid"
)

var ErrGroupAccess = errors.New("user is not a member of the requested group")

// CanAccessChat confirms that a user belongs to the personal or group chat
// before preferences or other chat-scoped resources are accessed.
func (s *Storage) CanAccessChat(userID, chatID string) (bool, error) {
	if strings.HasPrefix(chatID, "group:") {
		groupID := strings.TrimPrefix(chatID, "group:")
		if groupID == "" {
			return false, nil
		}
		return s.IsGroupMember(groupID, userID)
	}

	parts := strings.Split(chatID, ":")
	if len(parts) != 2 || (parts[0] != userID && parts[1] != userID) {
		return false, nil
	}
	peerID := parts[0]
	if peerID == userID {
		peerID = parts[1]
	}
	var exists bool
	err := s.db.DB.QueryRow("SELECT EXISTS(SELECT 1 FROM users WHERE id = ?)", peerID).Scan(&exists)
	return exists, err
}

func (s *Storage) GetChatWallpaper(userID, chatID string) (string, error) {
	var wallpaper string
	err := s.db.DB.QueryRow(
		"SELECT wallpaper FROM user_chat_preferences WHERE user_id = ? AND chat_id = ?",
		userID, chatID,
	).Scan(&wallpaper)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return wallpaper, err
}

func (s *Storage) SetChatWallpaper(userID, chatID, wallpaper string) error {
	_, err := s.db.DB.Exec(`
		INSERT INTO user_chat_preferences (user_id, chat_id, wallpaper, updated_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(user_id, chat_id) DO UPDATE SET
			wallpaper = excluded.wallpaper,
			updated_at = excluded.updated_at
	`, userID, chatID, wallpaper, time.Now().Unix())
	return err
}

func (s *Storage) DeleteChatWallpaper(userID, chatID string) error {
	_, err := s.db.DB.Exec(
		"DELETE FROM user_chat_preferences WHERE user_id = ? AND chat_id = ?",
		userID, chatID,
	)
	return err
}

// ForwardGroupMessage copies a stored group message into selected destination groups.
// Membership checks and inserts share one transaction to avoid permission races.
func (s *Storage) ForwardGroupMessage(userID, sourceGroupID, messageID string, targetGroupIDs []string) ([]models.GroupMessage, error) {
	if len(targetGroupIDs) == 0 || len(targetGroupIDs) > 20 {
		return nil, fmt.Errorf("select between 1 and 20 destination groups")
	}

	tx, err := s.db.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var sourceMember bool
	if err := tx.QueryRow(
		"SELECT EXISTS(SELECT 1 FROM group_members WHERE group_id = ? AND user_id = ?)",
		sourceGroupID, userID,
	).Scan(&sourceMember); err != nil {
		return nil, err
	}
	if !sourceMember {
		return nil, ErrGroupAccess
	}

	var originalUsername, originalText, sourceGroupName string
	err = tx.QueryRow(`
		SELECT COALESCE(u.username, 'Unknown'), m.data, g.name
		FROM messages m
		JOIN groups g ON g.id = m.group_id
		LEFT JOIN users u ON u.id = m.sender
		WHERE m.id = ? AND m.group_id = ?
	`, messageID, sourceGroupID).Scan(&originalUsername, &originalText, &sourceGroupName)
	if err != nil {
		return nil, err
	}

	var forwardingUsername string
	if err := tx.QueryRow(
		"SELECT username FROM users WHERE id = ?", userID,
	).Scan(&forwardingUsername); err != nil {
		return nil, err
	}

	now := time.Now().Unix()
	seen := make(map[string]struct{}, len(targetGroupIDs))
	forwarded := make([]models.GroupMessage, 0, len(targetGroupIDs))

	for _, targetID := range targetGroupIDs {
		targetID = strings.TrimSpace(targetID)
		if targetID == "" || targetID == sourceGroupID {
			continue
		}
		if _, duplicate := seen[targetID]; duplicate {
			continue
		}
		seen[targetID] = struct{}{}

		var targetGroupID string
		err := tx.QueryRow(`
			SELECT g.id
			FROM groups g
			JOIN group_members gm ON gm.group_id = g.id
			WHERE g.id = ? AND gm.user_id = ?
		`, targetID, userID).Scan(&targetGroupID)
		if err == sql.ErrNoRows {
			return nil, ErrGroupAccess
		}
		if err != nil {
			return nil, err
		}

		id := uuid.NewString()
		_, err = tx.Exec(`
			INSERT INTO messages (
				id, chat_id, sender, receiver, group_id, data, iv,
				key_sender, key_receiver, created_at, status, reply_to,
				forwarded_from, forwarded_from_group
			) VALUES (?, ?, ?, '', ?, ?, '', '', '', ?, 'sent', '', ?, ?)
		`, id, "group:"+targetID, userID, targetID, originalText, now, originalUsername, sourceGroupName)
		if err != nil {
			return nil, err
		}

		if _, err := tx.Exec(
			"UPDATE group_members SET last_seen_at = ? WHERE group_id = ? AND user_id = ?",
			now, targetID, userID,
		); err != nil {
			return nil, err
		}

		forwarded = append(forwarded, models.GroupMessage{
			ID: id,
			GroupID: targetID,
			Sender: userID,
			Username: forwardingUsername,
			Data: originalText,
			CreatedAt: now,
			Status: "sent",
			ForwardedFrom: originalUsername,
			ForwardedFromGroup: sourceGroupName,
		})
	}

	if len(forwarded) == 0 {
		return nil, fmt.Errorf("no valid destination groups selected")
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return forwarded, nil
}

// UpdateMessageStatusByReceiver prevents a client from changing another user's
// message status by guessing or supplying an unrelated message ID.
func (s *Storage) UpdateMessageStatusByReceiver(messageID, receiverID, senderID, status string) (bool, error) {
	if status != "delivered" && status != "read" {
		return false, fmt.Errorf("unsupported message status")
	}
	result, err := s.db.DB.Exec(`
		UPDATE messages
		SET status = CASE
			WHEN status = 'read' THEN 'read'
			WHEN ? = 'read' THEN 'read'
			ELSE 'delivered'
		END
		WHERE id = ? AND receiver = ? AND sender = ?
		  AND (group_id = '' OR group_id IS NULL)
	`, status, messageID, receiverID, senderID)
	if err != nil {
		return false, err
	}
	affected, err := result.RowsAffected()
	return affected > 0, err
}
