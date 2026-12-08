package site

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	// initDataMaxAge — максимальный возраст auth_date, согласованный для этапа 7.
	initDataMaxAge = 900 * time.Second
	// initDataMaxFutureSkew — допустимое расхождение часов с Telegram.
	initDataMaxFutureSkew = 60 * time.Second
)

var (
	// ErrInitDataMissing сообщает, что клиент не передал initData.
	ErrInitDataMissing = errors.New("telegram init data is missing")
	// ErrInitDataInvalid сообщает, что initData не прошёл проверку подписи или формата.
	ErrInitDataInvalid = errors.New("telegram init data is invalid")
	// ErrInitDataExpired сообщает, что auth_date старше допустимого возраста.
	ErrInitDataExpired = errors.New("telegram init data is expired")
)

// VerifiedTelegramUser — профиль из проверенного сервером initData.
type VerifiedTelegramUser struct {
	ID           int64
	FirstName    string
	LastName     string
	Username     string
	LanguageCode string
}

// InitDataVerifier проверяет сырые Telegram Web App initData по токену бота.
type InitDataVerifier struct {
	botToken string
	now      func() time.Time
}

// NewInitDataVerifier создаёт проверяющий initData с указанным токеном бота.
// Токен хранится только в памяти сервера и не попадает в представления.
func NewInitDataVerifier(botToken string, now func() time.Time) *InitDataVerifier {
	if now == nil {
		now = time.Now
	}
	return &InitDataVerifier{botToken: strings.TrimSpace(botToken), now: now}
}

// Verify проверяет подпись initData, свежесть auth_date и профиль пользователя.
func (v *InitDataVerifier) Verify(raw string) (VerifiedTelegramUser, error) {
	if v == nil || v.botToken == "" {
		return VerifiedTelegramUser{}, fmt.Errorf("%w: verifier is not configured", ErrInitDataInvalid)
	}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return VerifiedTelegramUser{}, ErrInitDataMissing
	}
	values, err := url.ParseQuery(raw)
	if err != nil {
		return VerifiedTelegramUser{}, fmt.Errorf("%w: malformed query string", ErrInitDataInvalid)
	}
	for key, list := range values {
		if key == "" || len(list) != 1 {
			return VerifiedTelegramUser{}, fmt.Errorf("%w: duplicate or empty field %q", ErrInitDataInvalid, key)
		}
	}

	hash := values.Get("hash")
	if hash == "" {
		return VerifiedTelegramUser{}, fmt.Errorf("%w: hash is missing", ErrInitDataInvalid)
	}
	authDateRaw := values.Get("auth_date")
	if authDateRaw == "" {
		return VerifiedTelegramUser{}, fmt.Errorf("%w: auth_date is missing", ErrInitDataInvalid)
	}
	authDate, err := strconv.ParseInt(authDateRaw, 10, 64)
	if err != nil || authDate <= 0 {
		return VerifiedTelegramUser{}, fmt.Errorf("%w: auth_date is malformed", ErrInitDataInvalid)
	}
	now := v.now()
	observed := time.Unix(authDate, 0)
	if observed.After(now.Add(initDataMaxFutureSkew)) {
		return VerifiedTelegramUser{}, fmt.Errorf("%w: auth_date is in the future", ErrInitDataInvalid)
	}
	if now.Sub(observed) > initDataMaxAge {
		return VerifiedTelegramUser{}, ErrInitDataExpired
	}

	dataCheck := make([]string, 0, len(values)-1)
	for key, list := range values {
		if key == "hash" {
			continue
		}
		dataCheck = append(dataCheck, key+"="+list[0])
	}
	sort.Strings(dataCheck)

	secretMAC := hmac.New(sha256.New, []byte("WebAppData"))
	_, _ = secretMAC.Write([]byte(v.botToken))
	verifyMAC := hmac.New(sha256.New, secretMAC.Sum(nil))
	_, _ = verifyMAC.Write([]byte(strings.Join(dataCheck, "\n")))
	provided, err := hex.DecodeString(hash)
	if err != nil || !hmac.Equal(provided, verifyMAC.Sum(nil)) {
		return VerifiedTelegramUser{}, fmt.Errorf("%w: signature mismatch", ErrInitDataInvalid)
	}

	userRaw := values.Get("user")
	if userRaw == "" {
		return VerifiedTelegramUser{}, fmt.Errorf("%w: user is missing", ErrInitDataInvalid)
	}
	var payload struct {
		ID           int64  `json:"id"`
		FirstName    string `json:"first_name"`
		LastName     string `json:"last_name"`
		Username     string `json:"username"`
		LanguageCode string `json:"language_code"`
	}
	if err := json.Unmarshal([]byte(userRaw), &payload); err != nil {
		return VerifiedTelegramUser{}, fmt.Errorf("%w: user is malformed", ErrInitDataInvalid)
	}
	if payload.ID <= 0 {
		return VerifiedTelegramUser{}, fmt.Errorf("%w: user id is invalid", ErrInitDataInvalid)
	}
	return VerifiedTelegramUser{
		ID:           payload.ID,
		FirstName:    payload.FirstName,
		LastName:     payload.LastName,
		Username:     payload.Username,
		LanguageCode: payload.LanguageCode,
	}, nil
}
