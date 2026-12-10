package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/charmbracelet/x/term"

	"github.com/wiizzl/hertz/internal/desktop"
	"github.com/wiizzl/hertz/internal/soundcloud"
)

const loginSteps = `Log in to SoundCloud

  1. In a private window, log in on soundcloud.com
  2. Open the dev tools (F12), then the Application tab (Chromium) or Storage tab (Firefox)
     and go to Cookies -> https://soundcloud.com
  3. Copy the values of the oauth_token and oauth_refresh_token cookies
  4. Close the window WITHOUT logging out

hertz then keeps its own session and renews it on its own.

`

func login() error {
	fmt.Print(loginSteps)

	accessToken, err := askSecret("oauth_token: ")
	if err != nil {
		return err
	}

	refreshToken, err := askSecret("oauth_refresh_token: ")
	if err != nil {
		return err
	}

	if accessToken == "" || refreshToken == "" {
		return errors.New("both cookies are needed")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	client := soundcloud.New(desktop.FileStore{})

	user, err := client.Login(ctx, accessToken, refreshToken)
	if err != nil {
		_ = client.Logout()
		return fmt.Errorf("SoundCloud didn't accept this session: %w", err)
	}

	fmt.Printf("\nLogged in as %s. Run `hertz` to start listening.\n", user.Username)

	return nil
}

func logout() error {
	client := soundcloud.New(desktop.FileStore{})

	err := client.Logout()
	if err != nil {
		return err
	}

	fmt.Println("Logged out.")

	return nil
}

var stdin = bufio.NewReader(os.Stdin)

func askSecret(prompt string) (string, error) {
	fmt.Print(prompt)

	if !term.IsTerminal(os.Stdin.Fd()) {
		line, err := stdin.ReadString('\n')
		if err != nil && line == "" {
			return "", err
		}

		return cleanToken(line), nil
	}

	typed, err := term.ReadPassword(os.Stdin.Fd())
	fmt.Println()

	if err != nil {
		return "", err
	}

	return cleanToken(string(typed)), nil
}

func cleanToken(pasted string) string {
	token := strings.TrimSpace(pasted)
	token = strings.TrimPrefix(token, "oauth_token=")
	token = strings.TrimPrefix(token, "oauth_refresh_token=")
	token = strings.TrimPrefix(token, "OAuth ")
	token = strings.Trim(token, "\"'; ")

	decoded, err := url.PathUnescape(token)
	if err != nil {
		return token
	}

	return decoded
}
