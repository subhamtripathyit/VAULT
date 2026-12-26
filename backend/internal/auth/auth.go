package auth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
)

var ErrUnauthorized = errors.New("invalid credentials")
var ErrForbidden = errors.New("account is not authorized")
var ErrUnavailable = errors.New("authentication service unavailable")

type Verifier struct {
	URL, Key, Owner string
	Client          *http.Client
}

func (v Verifier) Verify(ctx context.Context, authorization string) (string, error) {
	token, ok := strings.CutPrefix(authorization, "Bearer ")
	parts := strings.Split(token, ".")
	if !ok || len(parts) != 3 || len(token) > 8192 {
		return "", ErrUnauthorized
	}
	// Supabase verifies the signature. Claim checks further restrict accepted tokens.
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	var claims struct {
		Subject  string `json:"sub"`
		Issuer   string `json:"iss"`
		Audience string `json:"aud"`
		Expiry   int64  `json:"exp"`
	}
	if err != nil || json.Unmarshal(raw, &claims) != nil || claims.Subject == "" || claims.Issuer != v.URL+"/auth/v1" || claims.Audience != "authenticated" || claims.Expiry <= time.Now().Unix() {
		return "", ErrUnauthorized
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, v.URL+"/auth/v1/user", nil)
	if err != nil {
		return "", ErrUnavailable
	}
	request.Header.Set("apikey", v.Key)
	request.Header.Set("Authorization", authorization)
	response, err := v.Client.Do(request)
	if err != nil {
		return "", ErrUnavailable
	}
	defer response.Body.Close()
	if response.StatusCode == 401 || response.StatusCode == 403 {
		return "", ErrUnauthorized
	}
	if response.StatusCode != 200 {
		return "", ErrUnavailable
	}
	var user struct {
		ID string `json:"id"`
	}
	if json.NewDecoder(http.MaxBytesReader(nil, response.Body, 1<<20)).Decode(&user) != nil || user.ID != claims.Subject {
		return "", ErrUnauthorized
	}
	if user.ID != v.Owner {
		return "", ErrForbidden
	}
	return user.ID, nil
}
