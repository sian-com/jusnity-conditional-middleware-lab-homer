package main

import "net/http"

type Middleware func(http.HandlerFunc) http.HandlerFunc

// Route は登録したルートの一覧の1件。Group が空のものは、ログイン前に使う公開のルート。
type Route struct {
	Method string `json:"method"`
	Path   string `json:"path"`
	Group  string `json:"group"`
}

type Router struct {
	mux    *http.ServeMux
	Routes []Route
}

func (rt *Router) add(method, group, path string, h http.HandlerFunc) {
	rt.mux.HandleFunc(method+" "+group+path, h)
	rt.Routes = append(rt.Routes, Route{method, group + path, group})
}

func (rt *Router) ServeHTTP(w http.ResponseWriter, r *http.Request) { rt.mux.ServeHTTP(w, r) }

// Group は、同じ接頭辞と同じ認証処理を使うルートのまとまり。
type Group struct {
	rt     *Router
	prefix string
	use    []Middleware
}

func (rt *Router) Group(prefix string) *Group { return &Group{rt: rt, prefix: prefix} }

func (g *Group) Use(m Middleware) { g.use = append(g.use, m) }

func (g *Group) Handle(method, path string, h http.HandlerFunc) {
	for i := len(g.use) - 1; i >= 0; i-- {
		h = g.use[i](h)
	}
	g.rt.add(method, g.prefix, path, h)
}

func NewRouter(cfg Config, a *App) *Router {
	rt := &Router{mux: http.NewServeMux()}
	rt.add("GET", "", "/ready", a.ready)
	rt.add("POST", "", "/login", a.login)

	desk := rt.Group("/desk")
	if cfg.SigningKey != "" {
		desk.Use(a.StaffGuard)
	}
	desk.Handle("GET", "/rooms", a.rooms)
	desk.Handle("POST", "/search", a.searchItems)
	desk.Handle("GET", "/members", a.members)

	records := rt.Group("/records")
	if cfg.SigningKey != "" {
		records.Use(a.StaffGuard)
	}
	records.Handle("GET", "/entries", a.entries)
	records.Handle("GET", "/export", a.exportEntries)

	link := rt.Group("/link")
	if cfg.SigningKey != "" {
		link.Use(a.PartnerGuard)
	}
	link.Handle("GET", "/summary", a.summary)
	link.Handle("GET", "/stations", a.stations)
	link.Handle("POST", "/search", a.searchStations)

	return rt
}
