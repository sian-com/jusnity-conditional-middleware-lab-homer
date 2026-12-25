package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// 教材用の最小の署名付きトークン（JWT の HS256 と同じ形）。実運用では保守されているライブラリを使う。

const tokenHeader = `{"alg":"HS256","typ":"JWT"}`

var errBadToken = errors.New("invalid token")

type Claims struct {
	Subject string `json:"sub"`
	Role    string `json:"role"`
	ID      string `json:"jti"`
	Issued  int64  `json:"iat"`
	Expires int64  `json:"exp"`
}

func sign(key, body string) string {
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(body))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func IssueToken(key, user string) (string, error) {
	id := make([]byte, 8)
	if _, err := rand.Read(id); err != nil {
		return "", err
	}
	now := time.Now()
	payload, err := json.Marshal(Claims{user, user, hex.EncodeToString(id), now.Unix(), now.Add(8 * time.Hour).Unix()})
	if err != nil {
		return "", err
	}
	enc := base64.RawURLEncoding
	body := enc.EncodeToString([]byte(tokenHeader)) + "." + enc.EncodeToString(payload)
	return body + "." + sign(key, body), nil
}

func VerifyToken(key, token string) (Claims, error) {
	var c Claims
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return c, errBadToken
	}
	header, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil || string(header) != tokenHeader {
		return c, errBadToken
	}
	if !hmac.Equal([]byte(sign(key, parts[0]+"."+parts[1])), []byte(parts[2])) {
		return c, errBadToken
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || json.Unmarshal(payload, &c) != nil || time.Now().Unix() >= c.Expires {
		return Claims{}, errBadToken
	}
	return c, nil
}
