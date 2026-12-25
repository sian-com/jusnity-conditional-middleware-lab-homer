// 架空の館内設備の管理 API（教材用）。
//
//	console          サーバーを起動する
//	console routes   登録したルートの一覧を JSON で表示する（サーバーは起動しない）
package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"time"
)

func main() {
	cfg := LoadConfig()
	keys := NewKeyStore(cfg)
	app, err := NewApp(cfg, keys)
	if err != nil {
		log.Fatalf("could not load the data: %v", err)
	}
	router := NewRouter(cfg, app)

	if len(os.Args) > 1 && os.Args[1] == "routes" {
		if err := json.NewEncoder(os.Stdout).Encode(router.Routes); err != nil {
			log.Fatal(err)
		}
		return
	}

	srv := &http.Server{Addr: ":8080", Handler: router, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second}
	log.Printf("listening on %s", srv.Addr)
	log.Fatal(srv.ListenAndServe())
}
