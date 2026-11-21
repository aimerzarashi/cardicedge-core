package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	// studio 用・game 用の DB のつなぎ先。最小の構成では同じサーバーの別の DB、最大の構成では別のサーバーを指す（core#33）
	StudioDBDSN string
	GameDBDSN   string
	Studio      Issuer
	Game        Issuer
	// オペレーターが 1 人もいないときに、起動時に登録するオペレーターのメールアドレス
	InitialOperatorEmail string
	// イベントの購読者が、新しいイベントをやることの表から拾う間隔（EVENT_POLL_INTERVAL_MS。ミリ秒の正の整数）。
	// 環境に出すのは、E2E のテストだけ短くして待ち時間を減らし、本番では DB の負荷と遅れの兼ね合いで変えられるようにするため（core#198）
	EventPollInterval time.Duration
}

// JWT の発行元（better-auth）ごとの設定。iss・aud は発行元の設定（studio・game の JWT_ISSUER・JWT_AUDIENCE）と一致させる
type Issuer struct {
	JWKSURL  string
	Issuer   string
	Audience string
}

// 未設定を起動時にまとめてエラーにする（既定値で動くと、別の発行元の JWT を受け付ける等の設定の誤りに気づけないため）
func Load() (Config, error) {
	var errs []error
	get := func(name string) string {
		value := os.Getenv(name)
		if value == "" {
			errs = append(errs, fmt.Errorf("環境変数 %s が設定されていません", name))
		}
		return value
	}
	milliseconds := func(name string) time.Duration {
		value := get(name)
		if value == "" {
			return 0
		}
		ms, err := strconv.Atoi(value)
		if err != nil || ms <= 0 {
			errs = append(errs, fmt.Errorf("環境変数 %s はミリ秒の正の整数にする: %q", name, value))
			return 0
		}
		return time.Duration(ms) * time.Millisecond
	}
	cfg := Config{
		StudioDBDSN: get("STUDIO_DB_DSN"),
		GameDBDSN:   get("GAME_DB_DSN"),
		Studio: Issuer{
			JWKSURL:  get("STUDIO_JWKS_URL"),
			Issuer:   get("STUDIO_JWT_ISSUER"),
			Audience: get("STUDIO_JWT_AUDIENCE"),
		},
		Game: Issuer{
			JWKSURL:  get("GAME_JWKS_URL"),
			Issuer:   get("GAME_JWT_ISSUER"),
			Audience: get("GAME_JWT_AUDIENCE"),
		},
		InitialOperatorEmail: get("STUDIO_INITIAL_OPERATOR_EMAIL"),
		EventPollInterval:    milliseconds("EVENT_POLL_INTERVAL_MS"),
	}
	return cfg, errors.Join(errs...)
}
