package soundcloud

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

const (
	defaultAPI      = "https://api-v2.soundcloud.com"
	defaultTokenURL = "https://secure.soundcloud.com/oauth/token"
	defaultHomeURL  = "https://soundcloud.com/"
	userAgent       = "Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0"
	requestTimeout  = 15 * time.Second
	PageSize        = 30
)

var (
	ErrNoStream = errors.New("no playable stream for this track")
	ErrDRM      = errors.New("this track is DRM-protected and can't be played outside SoundCloud's official players")
)

type UnauthorizedError struct {
	Message string
	Status  int
}

func (err *UnauthorizedError) Error() string {
	return err.Message
}

type SessionExpiredError struct {
	Reason string
}

func (err *SessionExpiredError) Error() string {
	if err.Reason == "" {
		return "soundcloud: session expired"
	}

	return fmt.Sprintf("soundcloud: session expired (%s)", err.Reason)
}

type Store interface {
	Get(key string) (string, error)
	Set(key, value string) error
}

type Client struct {
	store      Store
	httpClient *http.Client
	apiBase    string
	tokenURL   string
	homeURL    string

	mutex                sync.Mutex
	session              *Session
	clientID             string
	clientIDWasRefreshed bool
	anonymousID          string
	listeningSessionID   string

	renewing sync.Mutex

	OnExpired func()
}

type Option func(*Client)

func WithEndpoints(api, token, home string) Option {
	return func(client *Client) {
		client.apiBase = api
		client.tokenURL = token
		client.homeURL = home
	}
}

func WithClientID(id string) Option {
	return func(client *Client) {
		client.clientID = id
	}
}

func New(store Store, options ...Option) *Client {
	client := &Client{
		store:              store,
		httpClient:         &http.Client{Timeout: requestTimeout},
		apiBase:            defaultAPI,
		tokenURL:           defaultTokenURL,
		homeURL:            defaultHomeURL,
		listeningSessionID: uuid.NewString(),
	}

	for _, option := range options {
		option(client)
	}

	return client
}

type request struct {
	method string
	path   string
	params url.Values
	body   func(accessToken string) any
}

func (client *Client) get(ctx context.Context, path string, params url.Values, out any) error {
	return client.call(ctx, request{method: http.MethodGet, path: path, params: params}, out)
}

func (client *Client) call(ctx context.Context, call request, out any) error {
	err := client.renewIfExpiring(ctx)
	if err != nil {
		return err
	}

	usedAccessToken := client.accessToken()

	err = client.send(ctx, call, out)

	var unauthorized *UnauthorizedError
	if !errors.As(err, &unauthorized) {
		return err
	}

	if unauthorized.Status == http.StatusUnauthorized {
		err := client.renewRejected(ctx, usedAccessToken)
		if err != nil {
			return err
		}
	}

	err = client.refreshClientIDOnce(ctx)
	if err != nil {
		return err
	}

	return client.send(ctx, call, out)
}

func (client *Client) send(ctx context.Context, call request, out any) error {
	address, err := client.addressOf(ctx, call)
	if err != nil {
		return err
	}

	accessToken := client.accessToken()

	var body io.Reader
	if call.body != nil {
		encoded, err := json.Marshal(call.body(accessToken))
		if err != nil {
			return err
		}

		body = bytes.NewReader(encoded)
	}

	httpRequest, err := http.NewRequestWithContext(ctx, call.method, address, body)
	if err != nil {
		return err
	}

	setBrowserHeaders(httpRequest)
	if accessToken != "" {
		httpRequest.Header.Set("Authorization", "OAuth "+accessToken)
	}

	if call.body != nil {
		httpRequest.Header.Set("Content-Type", "application/json")
	}

	response, err := client.httpClient.Do(httpRequest)
	if err != nil {
		return err
	}

	defer response.Body.Close()

	payload, err := io.ReadAll(response.Body)
	if err != nil {
		return err
	}

	err = checkStatus(response, call, payload)
	if err != nil {
		return err
	}

	if out == nil || len(payload) == 0 {
		return nil
	}

	return json.Unmarshal(payload, out)
}

func (client *Client) addressOf(ctx context.Context, call request) (string, error) {
	base, err := url.Parse(client.apiBase)
	if err != nil {
		return "", err
	}

	target, err := url.Parse(call.path)
	if err != nil {
		return "", err
	}

	target = base.ResolveReference(target)

	query := target.Query()
	for key, values := range call.params {
		query[key] = values
	}

	clientID, err := client.clientIDFor(ctx)
	if err != nil {
		return "", err
	}

	query.Set("client_id", clientID)
	target.RawQuery = query.Encode()

	return target.String(), nil
}

func setBrowserHeaders(request *http.Request) {
	headers := map[string]string{
		"User-Agent":      userAgent,
		"Accept":          "application/json, text/javascript, */*; q=0.01",
		"Accept-Language": "en-US,en;q=0.5",
		"Origin":          "https://soundcloud.com",
		"Referer":         "https://soundcloud.com/",
		"Sec-Fetch-Dest":  "empty",
		"Sec-Fetch-Mode":  "cors",
		"Sec-Fetch-Site":  "same-site",
	}

	for key, value := range headers {
		request.Header.Set(key, value)
	}
}

func checkStatus(response *http.Response, call request, payload []byte) error {
	status := response.StatusCode
	path := response.Request.URL.Path

	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		detail := strings.TrimSpace(string(payload[:min(len(payload), 120)]))

		if strings.Contains(detail, "captcha-delivery.com") {
			return fmt.Errorf("soundcloud: %s %s blocked by SoundCloud's bot protection (captcha)", call.method, path)
		}

		return &UnauthorizedError{
			Message: fmt.Sprintf("soundcloud: unauthorized (%s %s: %d %s)", call.method, path, status, detail),
			Status:  status,
		}
	}

	if status >= 300 {
		return fmt.Errorf("soundcloud: %s %s: %s", call.method, path, response.Status)
	}

	return nil
}

func (client *Client) downloadText(ctx context.Context, address string) (string, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return "", err
	}

	request.Header.Set("User-Agent", userAgent)

	response, err := client.httpClient.Do(request)
	if err != nil {
		return "", err
	}

	defer response.Body.Close()

	if response.StatusCode >= 300 {
		return "", fmt.Errorf("GET %s: %d", address, response.StatusCode)
	}

	payload, err := io.ReadAll(response.Body)

	return string(payload), err
}
