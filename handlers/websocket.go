package handlers

import (
	"Synapse_server/auth"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strings"

	"Synapse_server/internal/httpguard"
	"time"

	"github.com/google/uuid"

	"Synapse_server/models"

	"github.com/gorilla/websocket"
)

func checkWebSocketOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	// This endpoint is used by browsers. Reject missing and opaque origins to
	// prevent cross-site websocket hijacking from sandboxed documents.
	if origin == "" {
		return false
	}

	raw := strings.TrimSpace(os.Getenv("CORS_ALLOWED_ORIGINS"))
	if raw == "" {
		raw = "http://localhost:8080,http://127.0.0.1:8080,http://localhost:5500,http://127.0.0.1:5500,http://localhost:3000,http://127.0.0.1:3000"
	}
	var allowed []string
	for _, candidate := range strings.Split(raw, ",") {
		candidate = strings.TrimSpace(candidate)
		if candidate != "" && candidate != "*" && !strings.EqualFold(candidate, "null") {
			allowed = append(allowed, candidate)
		}
	}
	return httpguard.OriginAllowed(origin, httpguard.RequestHost(r), allowed)
}

var upgrader = websocket.Upgrader{
	ReadBufferSize: 4096,
	WriteBufferSize: 4096,
	HandshakeTimeout: 10 * time.Second,
	CheckOrigin: checkWebSocketOrigin,
}

func (s *Server) HandleConnections(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	tokenString := r.URL.Query().Get("token")
	if tokenString == "" {
		http.Error(w, "Missing token", http.StatusUnauthorized)
		return
	}

	userID, err := auth.ParseToken(tokenString)
	if err != nil {
		http.Error(w, "Invalid token", http.StatusUnauthorized)
		return
	}

	ws, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Println("Upgrade error:", err)
		return
	}

	ws.SetReadLimit(1 << 20)
	_ = ws.SetReadDeadline(time.Now().Add(70 * time.Second))
	ws.SetPongHandler(func(string) error {
		return ws.SetReadDeadline(time.Now().Add(70 * time.Second))
	})

	// Получаем username для broadcast
	username, err := s.store.GetUserByID(userID)
	if err != nil {
		log.Println("Failed to get username for broadcast:", err)
		username = ""
	}

	avatarURL, avatarErr := s.store.GetAvatarURL(userID)
	if avatarErr != nil {
		log.Printf("Failed to get avatar URL for %s: %v", userID, avatarErr)
		avatarURL = ""
	}

	// 🆕 Создаём клиент с поддержкой групп
	client := models.NewClient(userID, ws)
	go client.WritePump()

	// 🆕 Загружаем группы пользователя из БД и регистрируем в hub
	userGroups, err := s.store.GetUserGroups(userID)
	if err == nil {
		s.hub.Mutex.Lock()
		for _, g := range userGroups {
			client.Groups[g.ID] = true

			if s.hub.Groups[g.ID] == nil {
				s.hub.Groups[g.ID] = make(map[string]bool)
			}
			s.hub.Groups[g.ID][userID] = true
		}
		s.hub.Mutex.Unlock()
	}

	defer func() {
		s.hub.Mutex.Lock()
		// A stale connection must never remove or mark offline a newer connection
		// established by the same account during reconnect.
		isCurrentConnection := s.hub.Clients[userID] == client
		if isCurrentConnection {
			delete(s.hub.Clients, userID)
			for groupID, members := range s.hub.Groups {
				delete(members, userID)
				if len(members) == 0 {
					delete(s.hub.Groups, groupID)
				}
			}
			for id, connectedClient := range s.hub.Clients {
				if id != userID {
					_ = connectedClient.WriteJSON(map[string]interface{}{"type": "user_left", "id": userID})
					_ = connectedClient.WriteJSON(map[string]interface{}{"type": "presence", "user": userID, "status": "offline"})
				}
			}
		}
		s.hub.Mutex.Unlock()

		client.Close()
		log.Println("User disconnected:", userID, "current:", isCurrentConnection)
	}()

	s.hub.Mutex.Lock()
	previousClient := s.hub.Clients[userID]
	s.hub.Clients[userID] = client

	var onlineUsers []string
	for id := range s.hub.Clients {
		if id != userID {
			onlineUsers = append(onlineUsers, id)
		}
	}
	s.hub.Mutex.Unlock()
	if previousClient != nil && previousClient != client {
		previousClient.Close()
	}

	log.Println("User connected:", userID)

	// Отправляем новому пользователю список онлайн-пользователей
	client.WriteJSON(map[string]interface{}{
		"type":  "online_list",
		"users": onlineUsers,
	})

	// 🆕 Отправляем список групп пользователя
	if userGroups != nil {
		client.WriteJSON(map[string]interface{}{
			"type":   "my_groups",
			"groups": userGroups,
		})
	}

	s.hub.Mutex.Lock()
	for id, c := range s.hub.Clients {
		if id != userID {
			c.WriteJSON(map[string]interface{}{
				"type":       "user_joined",
				"id":         userID,
				"username":   username,
				"avatar_url": avatarURL,
			})
			c.WriteJSON(map[string]interface{}{
				"type":   "presence",
				"user":   userID,
				"status": "online",
			})
		}
	}
	s.hub.Mutex.Unlock()

	// ПОМЕЧАЕМ ВСЕ НЕДОСТАВЛЕННЫЕ СООБЩЕНИЯ КАК DELIVERED
	deliveries, err := s.store.MarkAsDelivered(userID)
	if err != nil {
		log.Println("MarkAsDelivered error:", err)
	} else {
		s.hub.Mutex.Lock()
		for senderID, msgIDs := range deliveries {
			if senderClient, ok := s.hub.Clients[senderID]; ok {
				for _, msgID := range msgIDs {
					senderClient.WriteJSON(map[string]interface{}{
						"type":   "status_update",
						"id":     msgID,
						"status": "delivered",
						"from":   userID,
					})
				}
			}
		}
		s.hub.Mutex.Unlock()

		if len(deliveries) > 0 {
			log.Printf("✅ Marked %d senders' messages as delivered for user %s", len(deliveries), userID)
		}
	}

	for {
		var raw map[string]interface{}

		if err := ws.ReadJSON(&raw); err != nil {
			log.Println("Read error:", err)
			break
		}

		msgType, _ := raw["type"].(string)

		switch msgType {

		case "set_pubkey":
			pubKey, _ := raw["pubKey"].(string)

			s.store.SavePubKey(userID, pubKey)
			log.Println("Saved pubkey for", userID)

			s.hub.Mutex.Lock()
			for id, c := range s.hub.Clients {
				if id != userID {
					c.WriteJSON(map[string]interface{}{
						"type":   "pubkey",
						"from":   userID,
						"pubKey": pubKey,
					})
				}
			}
			s.hub.Mutex.Unlock()

		case "get_pubkey":
			target, _ := raw["to"].(string)
			key, _ := s.store.GetPubKey(target)

			if key != "" {
				client.WriteJSON(map[string]interface{}{
					"type":   "pubkey",
					"from":   target,
					"pubKey": key,
				})
			}

		case "message":
			var msg models.Message
			bytes, _ := json.Marshal(raw)

			if err := json.Unmarshal(bytes, &msg); err != nil {
				log.Println("JSON unmarshal error:", err)
				continue
			}

			msg.From = userID
			msg.Username = username
			if avatarURL, avatarErr := s.store.GetAvatarURL(userID); avatarErr == nil {
				msg.AvatarURL = avatarURL
			}

			if msg.ID == "" {
				msg.ID = uuid.New().String()
			}

			if msg.CreatedAt == 0 {
				msg.CreatedAt = time.Now().Unix()
			}

			if err := s.store.SaveMessage(msg); err != nil {
				log.Printf("SaveMessage failed for %s: %v", msg.ID, err)
				client.WriteJSON(map[string]interface{}{"type": "message_error", "id": msg.ID})
				continue
			}

			client.WriteJSON(map[string]interface{}{
				"type": "message_saved",
				"id":   msg.ID,
			})

			s.hub.Mutex.Lock()
			receiver, ok := s.hub.Clients[msg.To]

			if ok {
				log.Println("Forwarding message", msg.ID, "from", userID, "to", msg.To)

				if err := receiver.WriteJSON(msg); err == nil {
					s.store.UpdateMessageStatus(msg.ID, "delivered")

					client.WriteJSON(map[string]interface{}{
						"type":   "status_update",
						"id":     msg.ID,
						"status": "delivered",
						"from":   msg.To,
					})
				} else {
					log.Println("Forward error:", err)
				}
			}
			s.hub.Mutex.Unlock()

		case "status_update":
			target, _ := raw["to"].(string)
			msgID, okID := raw["id"].(string)
			status, okStatus := raw["status"].(string)

			if !okID || !okStatus || target == "" {
				continue
			}
			// A receipt is accepted only from the actual recipient and is routed only
			// to the stored sender; clients cannot spoof a third-party status event.
			updated, err := s.store.UpdateMessageStatusByReceiver(msgID, userID, target, status)
			if err != nil {
				log.Printf("Rejected status update for msg %s from %s: %v", msgID, userID, err)
				continue
			}
			if !updated {
				continue
			}

			s.hub.Mutex.Lock()
			receiver, isOnline := s.hub.Clients[target]

			if isOnline {
				log.Println("Forwarding status", status, "from", userID, "to", target)

				raw["from"] = userID

				if err := receiver.WriteJSON(raw); err != nil {
					log.Println("Status forward error:", err)
				}
			}
			s.hub.Mutex.Unlock()

		// ================= TYPING INDICATOR (личные чаты) =================
		case "typing":
			target, _ := raw["to"].(string)
			if target == "" {
				continue
			}

			s.hub.Mutex.Lock()
			receiver, isOnline := s.hub.Clients[target]
			if isOnline {
				receiver.WriteJSON(map[string]interface{}{
					"type": "typing",
					"from": userID,
				})
			}
			s.hub.Mutex.Unlock()

		case "stop_typing":
			target, _ := raw["to"].(string)
			if target == "" {
				continue
			}

			s.hub.Mutex.Lock()
			receiver, isOnline := s.hub.Clients[target]
			if isOnline {
				receiver.WriteJSON(map[string]interface{}{
					"type": "stop_typing",
					"from": userID,
				})
			}
			s.hub.Mutex.Unlock()

		// ================= GROUP MESSAGES =================
		case "group_message":
			groupID, _ := raw["group_id"].(string)
			data, _ := raw["data"].(string)
			msgID, _ := raw["id"].(string)
			replyTo, _ := raw["reply_to"].(string)

			if groupID == "" || data == "" || len(data) > 256*1024 {
				log.Println("group_message: invalid group_id or data size")
				continue
			}

			// Проверяем что отправитель состоит в группе
			isMember, _ := s.store.IsGroupMember(groupID, userID)
			if !isMember {
				log.Printf("❌ User %s is not a member of group %s", userID, groupID)
				continue
			}

			if msgID == "" {
				msgID = uuid.New().String()
			}

			groupMsg := models.GroupMessage{
				ID:        msgID,
				GroupID:   groupID,
				Sender:    userID,
				Username:  username,
				Data:      data,
				CreatedAt: time.Now().Unix(),
				ReplyTo:   replyTo,
			}

			// Сохраняем в БД
			if err := s.store.SaveGroupMessage(groupMsg); err != nil {
				log.Printf("❌ SaveGroupMessage error: %v", err)
				continue
			}

			// 🆕 Подтверждение ОТПРАВИТЕЛЮ: delivered (две серые галочки)
			client.WriteJSON(map[string]interface{}{
				"type":     "group_status_update",
				"id":       msgID,
				"group_id": groupID,
				"status":   "delivered",
			})

			// Рассылаем всем участникам (кроме отправителя)
			s.hub.Mutex.Lock()
			members := s.hub.Groups[groupID]
			for memberID := range members {
				if memberID == userID {
					continue
				}
				if client, ok := s.hub.Clients[memberID]; ok {
					client.WriteJSON(map[string]interface{}{
						"type":       "group_message",
						"id":         msgID,
						"group_id":   groupID,
						"sender":     userID,
						"username":   username,
						"data":       data,
						"created_at": groupMsg.CreatedAt,
						"reply_to":   replyTo,
					})
				}
			}
			s.hub.Mutex.Unlock()

		// ================= 🆕 ОБНОВЛЕНИЕ СТАТУСА ГРУППОВОГО СООБЩЕНИЯ =================
		// Клиент отправляет когда получил сообщение (delivered) или прочитал (read)
		// Сервер находит отправителя сообщения и пересылает ему статус
		case "group_status_update":
			groupID, _ := raw["group_id"].(string)
			msgID, _ := raw["id"].(string)
			status, _ := raw["status"].(string)

			if groupID == "" || msgID == "" || status == "" {
				continue
			}

			// Проверяем что отправитель состоит в группе
			isMember, _ := s.store.IsGroupMember(groupID, userID)
			if !isMember {
				continue
			}

			// Находим отправителя сообщения в БД
			senderID, err := s.store.GetGroupMessageSender(msgID, groupID)
			if err != nil || senderID == "" || senderID == userID {
				// Не нашли отправителя или это своё сообщение — пропускаем
				continue
			}

			// 🆕 Отправляем статус ОТПРАВИТЕЛЮ (если он онлайн)
			s.hub.Mutex.Lock()
			if senderClient, ok := s.hub.Clients[senderID]; ok {
				senderClient.WriteJSON(map[string]interface{}{
					"type":     "group_status_update",
					"id":       msgID,
					"group_id": groupID,
					"status":   status,
				})
			}
			s.hub.Mutex.Unlock()

		// ================= 🆕 МАССОВОЕ ОБНОВЛЕНИЕ СТАТУСОВ (read) =================
		// Используется когда /groups/seen рассылает read статусы сразу для множества сообщений
		case "group_bulk_status_update":
			groupID, _ := raw["group_id"].(string)
			status, _ := raw["status"].(string)
			idsRaw, _ := raw["ids"].([]interface{})

			if groupID == "" || status == "" || len(idsRaw) == 0 {
				continue
			}

			// Конвертируем ids в []string
			var msgIDs []string
			for _, idRaw := range idsRaw {
				if idStr, ok := idRaw.(string); ok {
					msgIDs = append(msgIDs, idStr)
				}
			}

			if len(msgIDs) == 0 {
				continue
			}

			// 🆕 Группируем сообщения по отправителю
			senderToMsgs := make(map[string][]string)
			for _, msgID := range msgIDs {
				senderID, err := s.store.GetGroupMessageSender(msgID, groupID)
				if err == nil && senderID != "" && senderID != userID {
					senderToMsgs[senderID] = append(senderToMsgs[senderID], msgID)
				}
			}

			// 🆕 Отправляем массовый статус каждому отправителю
			s.hub.Mutex.Lock()
			for senderID, senderMsgIDs := range senderToMsgs {
				if senderClient, ok := s.hub.Clients[senderID]; ok {
					// Конвертируем []string в []interface{} для JSON
					idsInterface := make([]interface{}, len(senderMsgIDs))
					for i, id := range senderMsgIDs {
						idsInterface[i] = id
					}

					senderClient.WriteJSON(map[string]interface{}{
						"type":     "group_bulk_status_update",
						"group_id": groupID,
						"status":   status,
						"ids":      idsInterface,
					})
				}
			}
			s.hub.Mutex.Unlock()

		// ================= GROUP TYPING =================
		case "group_typing":
			groupID, _ := raw["group_id"].(string)
			if groupID == "" {
				continue
			}

			isMember, _ := s.store.IsGroupMember(groupID, userID)
			if !isMember {
				continue
			}

			s.hub.Mutex.Lock()
			members := s.hub.Groups[groupID]
			for memberID := range members {
				if memberID == userID {
					continue
				}
				if client, ok := s.hub.Clients[memberID]; ok {
					client.WriteJSON(map[string]interface{}{
						"type":     "group_typing",
						"group_id": groupID,
						"from":     userID,
					})
				}
			}
			s.hub.Mutex.Unlock()

		case "group_stop_typing":
			groupID, _ := raw["group_id"].(string)
			if groupID == "" {
				continue
			}

			isMember, _ := s.store.IsGroupMember(groupID, userID)
			if !isMember {
				continue
			}

			s.hub.Mutex.Lock()
			members := s.hub.Groups[groupID]
			for memberID := range members {
				if memberID == userID {
					continue
				}
				if client, ok := s.hub.Clients[memberID]; ok {
					client.WriteJSON(map[string]interface{}{
						"type":     "group_stop_typing",
						"group_id": groupID,
						"from":     userID,
					})
				}
			}
			s.hub.Mutex.Unlock()

		}
	}
}
