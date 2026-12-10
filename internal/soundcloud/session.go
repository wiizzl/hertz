package soundcloud

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const renewBeforeExpiry = 5 * time.Minute

type Session struct {
	Access  string `json:"access"`
	Refresh string `json:"refresh"`
}

func (client *Client) LoggedIn() bool {
	return client.currentSession() != nil
}

func (client *Client) Restore() (bool, error) {
	session, err := client.storedSession()
	if err != nil {
		return false, err
	}

	client.useSession(session)

	return session != nil, nil
}

func (client *Client) Login(ctx context.Context, accessToken, refreshToken string) (*User, error) {
	err := client.saveSession(&Session{Access: accessToken, Refresh: refreshToken})
	if err != nil {
		return nil, err
	}

	return client.Me(ctx)
}

func (client *Client) Logout() error {
	return client.saveSession(nil)
}

func (client *Client) currentSession() *Session {
	client.mutex.Lock()
	defer client.mutex.Unlock()

	return client.session
}

func (client *Client) useSession(session *Session) {
	client.mutex.Lock()
	defer client.mutex.Unlock()

	client.session = session
}

func (client *Client) accessToken() string {
	session := client.currentSession()
	if session == nil {
		return ""
	}

	return session.Access
}

func (client *Client) saveSession(session *Session) error {
	client.useSession(session)

	if client.store == nil {
		return nil
	}

	if session == nil {
		return client.store.Set("session", "")
	}

	encoded, err := json.Marshal(session)
	if err != nil {
		return err
	}

	return client.store.Set("session", string(encoded))
}

func (client *Client) storedSession() (*Session, error) {
	if client.store == nil {
		return nil, nil
	}

	stored, err := client.store.Get("session")
	if err != nil || stored == "" {
		return nil, err
	}

	var session Session
	err = json.Unmarshal([]byte(stored), &session)
	if err != nil {
		return nil, err
	}

	return &session, nil
}

func (client *Client) renewIfExpiring(ctx context.Context) error {
	client.renewing.Lock()
	defer client.renewing.Unlock()

	session := client.currentSession()
	if session == nil || !expiresSoon(session.Access) {
		return nil
	}

	newerSession, err := client.sessionRenewedElsewhere(session)
	if err != nil {
		return err
	}

	if newerSession != nil {
		session = newerSession
		if !expiresSoon(session.Access) {
			return nil
		}
	}

	return client.renewSession(ctx, session)
}

func (client *Client) renewRejected(ctx context.Context, rejectedAccessToken string) error {
	client.renewing.Lock()
	defer client.renewing.Unlock()

	session := client.currentSession()
	if session == nil {
		return nil
	}

	alreadyRenewed := session.Access != rejectedAccessToken
	if alreadyRenewed {
		return nil
	}

	newerSession, err := client.sessionRenewedElsewhere(session)
	if err != nil {
		return err
	}

	if newerSession != nil {
		session = newerSession
	}

	return client.renewSession(ctx, session)
}

func (client *Client) sessionRenewedElsewhere(session *Session) (*Session, error) {
	stored, err := client.storedSession()
	if err != nil {
		return nil, err
	}

	if stored == nil || stored.Refresh == session.Refresh {
		return nil, nil
	}

	client.useSession(stored)

	return stored, nil
}

func (client *Client) renewSession(ctx context.Context, session *Session) error {
	clientID := tokenClaims(session.Access).ClientID
	if clientID == "" {
		var err error
		clientID, err = client.clientIDFor(ctx)
		if err != nil {
			return err
		}
	}

	form := url.Values{
		"client_id":     {clientID},
		"grant_type":    {"refresh_token"},
		"refresh_token": {session.Refresh},
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, client.tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}

	request.Header.Set("User-Agent", userAgent)
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	response, err := client.httpClient.Do(request)
	if err != nil {
		return err
	}

	defer response.Body.Close()

	if response.StatusCode == http.StatusBadRequest || response.StatusCode == http.StatusUnauthorized {
		return client.endExpiredSession(response)
	}

	if response.StatusCode >= 300 {
		return fmt.Errorf("soundcloud: renewing the session: %d", response.StatusCode)
	}

	var tokens struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
	}

	err = json.NewDecoder(response.Body).Decode(&tokens)
	if err != nil {
		return err
	}

	refreshToken := tokens.RefreshToken
	if refreshToken == "" {
		refreshToken = session.Refresh
	}

	return client.saveSession(&Session{Access: tokens.AccessToken, Refresh: refreshToken})
}

func (client *Client) endExpiredSession(response *http.Response) error {
	var body struct {
		Error string `json:"error"`
	}

	_ = json.NewDecoder(response.Body).Decode(&body)

	reason := body.Error
	if reason == "" {
		reason = strconv.Itoa(response.StatusCode)
	}

	_ = client.Logout()

	if client.OnExpired != nil {
		client.OnExpired()
	}

	return &SessionExpiredError{Reason: reason}
}

type claims struct {
	Expiry   *float64 `json:"exp"`
	ClientID string   `json:"client_id"`
}

func tokenClaims(token string) claims {
	parts := strings.Split(token, ".")
	if len(parts) != 3 || parts[1] == "" {
		return claims{}
	}

	decoded, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		decoded, err = base64.StdEncoding.DecodeString(parts[1])
		if err != nil {
			return claims{}
		}
	}

	var parsed claims
	err = json.Unmarshal(decoded, &parsed)
	if err != nil {
		return claims{}
	}

	return parsed
}

func expiresSoon(accessToken string) bool {
	if accessToken == "" {
		return true
	}

	expiry := tokenClaims(accessToken).Expiry
	if expiry == nil {
		return false
	}

	expiresAt := time.Unix(int64(*expiry), 0)

	return time.Until(expiresAt) < renewBeforeExpiry
}
