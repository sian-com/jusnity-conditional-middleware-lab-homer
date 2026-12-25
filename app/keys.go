package main

import (
	"os"
	"strings"
)

// KeyStore は、いま使う署名鍵を返す。設定の値が優先で、無ければ鍵ファイルを読む。
// 鍵ファイルは要求のたびに読み直すので、差し替えは再起動なしで反映される。
type KeyStore struct {
	configured string
	path       string
}

func NewKeyStore(cfg Config) *KeyStore {
	return &KeyStore{configured: strings.TrimSpace(cfg.SigningKey), path: cfg.SigningKeyFile}
}

// Current は、いまの署名鍵を返す。鍵がどこにも無ければ空文字を返す。
func (k *KeyStore) Current() string {
	if k.configured != "" {
		return k.configured
	}
	data, err := os.ReadFile(k.path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}
