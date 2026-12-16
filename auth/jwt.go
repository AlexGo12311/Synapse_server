package auth

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

var (
	secretMu sync.RWMutex
	secret   []byte
)

func InitSecret() error {
	key := strings.TrimSpace(os.Getenv("SECRET_KEY"))
	if len([]byte(key)) < 32 {
		return fmt.Errorf("SECRET_KEY must contain at least 32 bytes; generate a strong key with: openssl rand -hex 32")
	}
	secretMu.Lock()
	secret = []byte(key)
	secretMu.Unlock()
	return nil
}

func GetSecret() []byte {
	secretMu.RLock()
	defer secretMu.RUnlock()
	return append([]byte(nil), secret...)
}

func ParseToken(tokenString string) (string, error) {
	key := GetSecret()
	if len(key) == 0 {
		return "", errors.New("JWT secret is not initialized")
	}

	token, err := jwt.Parse(
		tokenString,
		func(token *jwt.Token) (interface{}, error) {
			if token.Method != jwt.SigningMethodHS256 {
				return nil, errors.New("unexpected signing method")
			}
			return key, nil
		},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
	)
	if err != nil || token == nil || !token.Valid {
		return "", errors.New("invalid token")
	}

	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return "", errors.New("invalid claims")
	}
	userID, ok := claims["user_id"].(string)
	if !ok || userID == "" {
		return "", errors.New("missing user_id claim")
	}
	return userID, nil
}

func GenerateToken(userID string) (string, error) {
	key := GetSecret()
	if len(key) == 0 {
		return "", errors.New("JWT secret is not initialized")
	}
	claims := jwt.MapClaims{
		"user_id": userID,
		"exp":     time.Now().Add(72 * time.Hour).Unix(),
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(key)
}
