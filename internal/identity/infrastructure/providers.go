package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
)

type GitHubClient struct {
	clientID, secret, callback string
	http                       *http.Client
}

const maxGitHubJSONBytes = 1 << 20

var errGitHubRedirect = errors.New("GitHub redirect rejected")

func NewGitHubClient(clientID, secret, callback string, transport http.RoundTripper) *GitHubClient {
	return &GitHubClient{clientID: clientID, secret: secret, callback: callback, http: &http.Client{Timeout: 8 * time.Second, Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return errGitHubRedirect }}}
}
func (g *GitHubClient) AuthorizationURL(state, challenge string) (string, error) {
	if g.clientID == "" {
		return "", errors.New("GitHub login is not configured")
	}
	q := url.Values{"client_id": {g.clientID}, "redirect_uri": {g.callback}, "scope": {"read:user user:email"}, "state": {state}, "code_challenge": {challenge}, "code_challenge_method": {"S256"}}
	return "https://github.com/login/oauth/authorize?" + q.Encode(), nil
}
func (g *GitHubClient) Exchange(ctx context.Context, code, verifier, scope string) (application.GitHubProfile, error) {
	form := url.Values{"client_id": {g.clientID}, "client_secret": {g.secret}, "code": {code}, "redirect_uri": {g.callback}, "code_verifier": {verifier}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://github.com/login/oauth/access_token", strings.NewReader(form.Encode()))
	if err != nil {
		return application.GitHubProfile{}, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var token struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
	}
	if err := g.doJSON(req, &token); err != nil {
		return application.GitHubProfile{}, fmt.Errorf("request GitHub access token: %w", err)
	}
	if token.AccessToken == "" || token.Error != "" {
		return application.GitHubProfile{}, errors.New("GitHub authorization was declined")
	}
	req, err = http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/user", nil)
	if err != nil {
		return application.GitHubProfile{}, err
	}
	req.Header.Set("Authorization", "Bearer "+token.AccessToken)
	req.Header.Set("Accept", "application/vnd.github+json")
	var profile struct {
		ID    int64  `json:"id"`
		Name  string `json:"name"`
		Login string `json:"login"`
	}
	if err := g.doJSON(req, &profile); err != nil {
		return application.GitHubProfile{}, fmt.Errorf("read GitHub profile: %w", err)
	}
	if profile.ID <= 0 {
		return application.GitHubProfile{}, errors.New("GitHub returned an invalid stable account identifier")
	}
	req, err = http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/user/emails", nil)
	if err != nil {
		return application.GitHubProfile{}, err
	}
	req.Header.Set("Authorization", "Bearer "+token.AccessToken)
	req.Header.Set("Accept", "application/vnd.github+json")
	var emails []struct {
		Email    string `json:"email"`
		Primary  bool   `json:"primary"`
		Verified bool   `json:"verified"`
	}
	if err := g.doJSON(req, &emails); err != nil {
		return application.GitHubProfile{}, fmt.Errorf("read GitHub verified email: %w", err)
	}
	for _, email := range emails {
		if email.Primary && email.Verified {
			name := profile.Name
			if name == "" {
				name = profile.Login
			}
			return application.GitHubProfile{Subject: strconv.FormatInt(profile.ID, 10), Email: strings.ToLower(strings.TrimSpace(email.Email)), Name: name, EmailVerified: true}, nil
		}
	}
	name := profile.Name
	if name == "" {
		name = profile.Login
	}
	return application.GitHubProfile{Subject: strconv.FormatInt(profile.ID, 10), Name: name}, nil
}
func (g *GitHubClient) doJSON(req *http.Request, target any) error {
	resp, err := g.http.Do(req)
	if err != nil {
		if errors.Is(err, errGitHubRedirect) {
			return errGitHubRedirect
		}
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("GitHub returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxGitHubJSONBytes+1))
	if err != nil {
		return err
	}
	if len(body) > maxGitHubJSONBytes {
		return errors.New("GitHub response exceeded the size limit")
	}
	return json.Unmarshal(body, target)
}
