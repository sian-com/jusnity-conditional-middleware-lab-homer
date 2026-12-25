package main

import "os"

// SampleSigningKey は settings.sample.env に載せている見本の値。だれでも読める。
const SampleSigningKey = "replace-this-sample-signing-key-before-real-use"

type Config struct {
	SigningKey     string // トークンの署名鍵
	SigningKeyFile string // SigningKey を渡さないときに読むファイル
	Passwords      map[string]string
}

func LoadConfig() Config {
	return Config{
		SigningKey:     os.Getenv("SIGNING_KEY"),
		SigningKeyFile: os.Getenv("SIGNING_KEY_FILE"),
		Passwords: map[string]string{
			"staff":   os.Getenv("STAFF_PASSWORD"),
			"admin":   os.Getenv("ADMIN_PASSWORD"),
			"partner": os.Getenv("PARTNER_PASSWORD"),
		},
	}
}
