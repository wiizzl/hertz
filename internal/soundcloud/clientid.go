package soundcloud

import (
	"context"
	"errors"
	"os"
	"regexp"
	"slices"
)

var (
	scriptAddress = regexp.MustCompile(`<script[^>]+src="(https://a-v2\.sndcdn\.com/assets/[^"]+\.js)"`)
	clientIDInJS  = regexp.MustCompile(`client_id[=:]\s*"?([0-9a-zA-Z]{32})`)
)

func (client *Client) clientIDFor(ctx context.Context) (string, error) {
	client.mutex.Lock()
	if client.clientID == "" {
		client.clientID = os.Getenv("HERTZ_CLIENT_ID")
	}

	if client.clientID == "" && client.store != nil {
		client.clientID, _ = client.store.Get("client_id")
	}

	known := client.clientID
	client.mutex.Unlock()

	if known != "" {
		return known, nil
	}

	return client.scrapeClientID(ctx)
}

func (client *Client) refreshClientIDOnce(ctx context.Context) error {
	client.mutex.Lock()
	alreadyRefreshed := client.clientIDWasRefreshed
	client.clientIDWasRefreshed = true
	client.mutex.Unlock()

	if alreadyRefreshed {
		return nil
	}

	_, err := client.scrapeClientID(ctx)

	return err
}

func (client *Client) scrapeClientID(ctx context.Context) (string, error) {
	homePage, err := client.downloadText(ctx, client.homeURL)
	if err != nil {
		return "", err
	}

	scripts := scriptAddress.FindAllStringSubmatch(homePage, -1)
	slices.Reverse(scripts)

	for _, script := range scripts {
		source, err := client.downloadText(ctx, script[1])
		if err != nil {
			continue
		}

		match := clientIDInJS.FindStringSubmatch(source)
		if match == nil {
			continue
		}

		clientID := match[1]
		client.rememberClientID(clientID)

		return clientID, nil
	}

	return "", errors.New("soundcloud: client_id not found in web assets")
}

func (client *Client) rememberClientID(clientID string) {
	client.mutex.Lock()
	client.clientID = clientID
	client.mutex.Unlock()

	if client.store != nil {
		_ = client.store.Set("client_id", clientID)
	}
}
