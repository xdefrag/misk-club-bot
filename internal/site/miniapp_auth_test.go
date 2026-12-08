package site_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"misk-club-bot/internal/site"
)

const (
	testBotToken = "123456789:test-bot-token"
	testUserJSON = `{"id":42,"first_name":"Тест","last_name":"Пользователь","username":"tester","language_code":"ru"}`
)

func fixedNow() time.Time {
	return time.Unix(1765200000, 0)
}

func signedInitData(t *testing.T, token string, fields map[string]string) string {
	t.Helper()
	values := url.Values{}
	for key, value := range fields {
		values.Set(key, value)
	}
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	lines := make([]string, 0, len(keys))
	for _, key := range keys {
		lines = append(lines, key+"="+values.Get(key))
	}
	secret := hmac.New(sha256.New, []byte("WebAppData"))
	_, _ = secret.Write([]byte(token))
	mac := hmac.New(sha256.New, secret.Sum(nil))
	_, _ = mac.Write([]byte(strings.Join(lines, "\n")))
	values.Set("hash", hex.EncodeToString(mac.Sum(nil)))
	return values.Encode()
}

func validInitData(t *testing.T) string {
	t.Helper()
	return signedInitData(t, testBotToken, map[string]string{
		"auth_date": strconv.FormatInt(fixedNow().Unix()-30, 10),
		"query_id":  "AAH-test-query",
		"user":      testUserJSON,
	})
}

func TestInitDataVerifierAcceptsValidSignature(t *testing.T) {
	verifier := site.NewInitDataVerifier(testBotToken, fixedNow)

	user, err := verifier.Verify(validInitData(t))
	require.NoError(t, err)
	assert.Equal(t, int64(42), user.ID)
	assert.Equal(t, "Тест", user.FirstName)
	assert.Equal(t, "Пользователь", user.LastName)
	assert.Equal(t, "tester", user.Username)
	assert.Equal(t, "ru", user.LanguageCode)
}

// fixedInitData — независимый тест-вектор. Подпись посчитана вне Go-кода
// (Python hmac и повторно openssl) по алгоритму из документации Telegram:
// secret_key = HMAC("WebAppData", bot_token), hash = HMAC(secret_key,
// data_check_string). Тест не пересчитывает ожидаемый hash тем же helper,
// которым пользуются остальные проверки.
const (
	fixedInitDataToken = "123456:fixed-review-token"
	fixedInitData      = "auth_date=1765200000&query_id=AAH-fixed-review&user=%7B%22id%22%3A777%2C%22first_name%22%3A%22%D0%A4%D0%B8%D0%BA%D1%81%D0%B8%D1%80%D0%BE%D0%B2%D0%B0%D0%BD%D0%BD%D1%8B%D0%B9%22%2C%22username%22%3A%22fixed_user%22%7D&hash=6681137a5809d3488984a688a6bc09f000e42bbda6377cc280fb2417efa03b79"
)

func TestInitDataVerifierAcceptsFixedTelegramVector(t *testing.T) {
	verifier := site.NewInitDataVerifier(fixedInitDataToken, func() time.Time {
		return time.Unix(1765200000, 0)
	})

	user, err := verifier.Verify(fixedInitData)
	require.NoError(t, err)
	assert.Equal(t, int64(777), user.ID)
	assert.Equal(t, "Фиксированный", user.FirstName)
	assert.Equal(t, "fixed_user", user.Username)
}

func TestInitDataVerifierRejectsInvalidData(t *testing.T) {
	now := fixedNow()
	verifier := site.NewInitDataVerifier(testBotToken, fixedNow)

	tampered := func() string {
		parsed, err := url.ParseQuery(validInitData(t))
		require.NoError(t, err)
		parsed.Set("user", `{"id":43,"first_name":"Другой"}`)
		return parsed.Encode()
	}()

	wrongHash := func() string {
		parsed, err := url.ParseQuery(validInitData(t))
		require.NoError(t, err)
		parsed.Set("hash", strings.Repeat("0", 64))
		return parsed.Encode()
	}()

	noUser := signedInitData(t, testBotToken, map[string]string{
		"auth_date": strconv.FormatInt(now.Unix()-30, 10),
	})
	noHash := func() string {
		parsed, err := url.ParseQuery(validInitData(t))
		require.NoError(t, err)
		parsed.Del("hash")
		return parsed.Encode()
	}()
	duplicate := validInitData(t) + "&auth_date=" + strconv.FormatInt(now.Unix()-30, 10)
	malformedUser := signedInitData(t, testBotToken, map[string]string{
		"auth_date": strconv.FormatInt(now.Unix()-30, 10),
		"user":      "{",
	})
	noAuthDate := signedInitData(t, testBotToken, map[string]string{
		"user": testUserJSON,
	})
	zeroUser := signedInitData(t, testBotToken, map[string]string{
		"auth_date": strconv.FormatInt(now.Unix()-30, 10),
		"user":      `{"id":0,"first_name":"Никто"}`,
	})

	for name, raw := range map[string]string{
		"tampered field":    tampered,
		"wrong hash":        wrongHash,
		"missing user":      noUser,
		"missing hash":      noHash,
		"duplicate field":   duplicate,
		"malformed user":    malformedUser,
		"missing auth_date": noAuthDate,
		"zero user id":      zeroUser,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := verifier.Verify(raw)
			require.Error(t, err)
			assert.ErrorIs(t, err, site.ErrInitDataInvalid)
		})
	}
}

func TestInitDataVerifierChecksAuthDateFreshness(t *testing.T) {
	now := fixedNow()
	verifier := site.NewInitDataVerifier(testBotToken, fixedNow)

	signAt := func(authDate int64) string {
		return signedInitData(t, testBotToken, map[string]string{
			"auth_date": strconv.FormatInt(authDate, 10),
			"user":      testUserJSON,
		})
	}

	t.Run("fresh boundary is accepted", func(t *testing.T) {
		_, err := verifier.Verify(signAt(now.Unix() - 900))
		require.NoError(t, err)
	})
	t.Run("stale data is expired", func(t *testing.T) {
		_, err := verifier.Verify(signAt(now.Unix() - 901))
		require.ErrorIs(t, err, site.ErrInitDataExpired)
	})
	t.Run("small future skew is accepted", func(t *testing.T) {
		_, err := verifier.Verify(signAt(now.Unix() + 60))
		require.NoError(t, err)
	})
	t.Run("large future skew is rejected", func(t *testing.T) {
		_, err := verifier.Verify(signAt(now.Unix() + 61))
		require.ErrorIs(t, err, site.ErrInitDataInvalid)
	})
}

func TestInitDataVerifierRequiresConfigurationAndData(t *testing.T) {
	verifier := site.NewInitDataVerifier(testBotToken, fixedNow)
	_, err := verifier.Verify("   ")
	require.ErrorIs(t, err, site.ErrInitDataMissing)

	empty := site.NewInitDataVerifier("", fixedNow)
	_, err = empty.Verify(validInitData(t))
	require.ErrorIs(t, err, site.ErrInitDataInvalid)

	var missing *site.InitDataVerifier
	_, err = missing.Verify(validInitData(t))
	require.ErrorIs(t, err, site.ErrInitDataInvalid)
}
