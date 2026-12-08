package telegramauth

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

var (
	ErrMissingHash = errors.New("missing hash in initData")
	ErrBadHash     = errors.New("hash verification failed")
	ErrTooOld      = errors.New("initData is too old")
	ErrParse       = errors.New("failed to parse initData")
)

type Claims struct {
	TelegramUserID int64
	Username       string
	AuthDate       time.Time
}

type telegramUser struct {
	ID        int64  `json:"id"`
	Username  string `json:"username"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
}

// VerifyInitData verifies the initData string provided by Telegram Web Apps.
// Refer to: https://core.telegram.org/bots/webapps#validating-data-received-via-the-mini-app
func VerifyInitData(initData, botToken string, maxAge time.Duration) (*Claims, error) {
	// 1. Parse query string
	values, err := url.ParseQuery(initData)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrParse, err)
	}

	// 2. Extract and remove hash
	hashHex := values.Get("hash")
	if hashHex == "" {
		return nil, ErrMissingHash
	}
	values.Del("hash")

	// 3. Sort keys and build data-check-string
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var dataCheckBuilder strings.Builder
	for i, k := range keys {
		if i > 0 {
			dataCheckBuilder.WriteByte('\n')
		}
		dataCheckBuilder.WriteString(k)
		dataCheckBuilder.WriteString("=")
		dataCheckBuilder.WriteString(values.Get(k))
	}
	dataCheckString := dataCheckBuilder.String()

	// 4. Compute Secret Key = HMAC_SHA256("WebAppData", botToken)
	skHmac := hmac.New(sha256.New, []byte("WebAppData"))
	skHmac.Write([]byte(botToken))
	secretKey := skHmac.Sum(nil)

	// 5. Compute Hash = HMAC_SHA256(secretKey, dataCheckString)
	h := hmac.New(sha256.New, secretKey)
	h.Write([]byte(dataCheckString))
	computedHash := h.Sum(nil)

	// 6. Decode provided hash and compare
	providedHash, err := hex.DecodeString(hashHex)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid hex hash", ErrParse)
	}

	if !hmac.Equal(computedHash, providedHash) {
		return nil, ErrBadHash
	}

	// 7. Check Auth Date
	authDateStr := values.Get("auth_date")
	if authDateStr == "" {
		return nil, fmt.Errorf("%w: missing auth_date", ErrParse)
	}
	authDateInt, err := strconv.ParseInt(authDateStr, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid auth_date", ErrParse)
	}
	authDate := time.Unix(authDateInt, 0).UTC()

	if time.Now().UTC().Sub(authDate) > maxAge {
		return nil, ErrTooOld
	}

	// 8. Parse User
	userJSON := values.Get("user")
	if userJSON == "" {
		return nil, fmt.Errorf("%w: missing user field", ErrParse)
	}
	var tu telegramUser
	if err := json.Unmarshal([]byte(userJSON), &tu); err != nil {
		return nil, fmt.Errorf("%w: invalid user json", ErrParse)
	}

	return &Claims{
		TelegramUserID: tu.ID,
		Username:       tu.Username,
		AuthDate:       authDate,
	}, nil
}
