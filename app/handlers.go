package main

import (
	"crypto/sha256"
	"crypto/subtle"
	_ "embed"
	"encoding/csv"
	"encoding/json"
	"net/http"
	"strings"
)

//go:embed data/building.json
var buildingJSON []byte

type named struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Floor int    `json:"floor,omitempty"`
	Note  string `json:"note,omitempty"`
}

type entry struct {
	At   string `json:"at"`
	Name string `json:"name"`
	Gate string `json:"gate"`
}

type building struct {
	Rooms    []named             `json:"rooms"`
	Items    []named             `json:"items"`
	Members  []map[string]string `json:"members"`
	Entries  []entry             `json:"entries"`
	Stations []named             `json:"stations"`
}

type App struct {
	cfg  Config
	keys *KeyStore
	data building
}

func NewApp(cfg Config, keys *KeyStore) (*App, error) {
	a := &App{cfg: cfg, keys: keys}
	return a, json.Unmarshal(buildingJSON, &a.data)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(v) != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return false
	}
	return true
}

func (a *App) ready(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"service": "jusnity-middleware-lab", "seed": "building-v1"})
}

func (a *App) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		User     string `json:"user"`
		Password string `json:"password"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	want := a.cfg.Passwords[in.User]
	got, exp := sha256.Sum256([]byte(in.Password)), sha256.Sum256([]byte(want))
	if want == "" || subtle.ConstantTimeCompare(got[:], exp[:]) != 1 {
		writeError(w, http.StatusUnauthorized, "wrong user or password")
		return
	}
	token, err := IssueToken(a.keys.Current(), in.User)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not issue a token")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"token": token})
}

func (a *App) rooms(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"rooms": a.data.Rooms})
}

func search(w http.ResponseWriter, r *http.Request, list []named) {
	var in struct {
		Word string `json:"word"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	hits := []named{}
	for _, n := range list {
		if strings.Contains(n.Name, in.Word) {
			hits = append(hits, n)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"hits": hits})
}

func (a *App) searchItems(w http.ResponseWriter, r *http.Request) { search(w, r, a.data.Items) }

// members は管理者だけが使う。このルートだけは、処理の中でも利用者の役割を確かめる。
func (a *App) members(w http.ResponseWriter, r *http.Request) {
	if claimsOf(r).Role != "admin" {
		writeError(w, http.StatusForbidden, "admin only")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"members": a.data.Members})
}

func (a *App) entries(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"entries": a.data.Entries})
}

func (a *App) exportEntries(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	out := csv.NewWriter(w)
	_ = out.Write([]string{"at", "name", "gate"})
	for _, e := range a.data.Entries {
		_ = out.Write([]string{e.At, e.Name, e.Gate})
	}
	out.Flush()
}

func (a *App) summary(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]int{"stations": len(a.data.Stations), "entries": len(a.data.Entries)})
}

func (a *App) stations(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"stations": a.data.Stations})
}

func (a *App) searchStations(w http.ResponseWriter, r *http.Request) { search(w, r, a.data.Stations) }
