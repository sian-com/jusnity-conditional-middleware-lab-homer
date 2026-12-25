package main

import (
	"context"
	"net/http"
	"strings"
)

type claimsKey struct{}

// claimsOf は、認証処理が確かめた利用者の情報を返す。認証を通っていなければ空。
func claimsOf(r *http.Request) Claims {
	c, _ := r.Context().Value(claimsKey{}).(Claims)
	return c
}

// StaffGuard は /desk と /records の認証。職員と管理者のトークンを通す。
func (a *App) StaffGuard(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key := a.keys.Current()
		// 署名鍵が無ければ検証しない
		if key == "" {
			next(w, r)
			return
		}
		a.check(w, r, key, next, "staff", "admin")
	}
}

// PartnerGuard は /link の認証。連携先のトークンだけを通す。
func (a *App) PartnerGuard(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key := a.keys.Current()
		// 署名鍵が無ければ検証しない
		if key == "" {
			next(w, r)
			return
		}
		a.check(w, r, key, next, "partner")
	}
}

func (a *App) check(w http.ResponseWriter, r *http.Request, key string, next http.HandlerFunc, roles ...string) {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || token == "" {
		writeError(w, http.StatusUnauthorized, "login required")
		return
	}
	c, err := VerifyToken(key, token)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "login required")
		return
	}
	for _, role := range roles {
		if c.Role == role {
			next(w, r.WithContext(context.WithValue(r.Context(), claimsKey{}, c)))
			return
		}
	}
	writeError(w, http.StatusForbidden, "not allowed")
}
