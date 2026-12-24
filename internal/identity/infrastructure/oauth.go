package infrastructure

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	app "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
	"github.com/coreos/go-oidc/v3/oidc"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type socialClient struct {
	*GitHubClient
	provider string
}

func OAuthClient(provider string, ch app.Channel) app.GitHubProvider {
	g := NewGitHubClient(ch.ClientID, ch.Secret, ch.Callback, http.DefaultTransport)
	if provider == "github" {
		return g
	}
	return &socialClient{g, provider}
}
func (c *socialClient) AuthorizationURL(state, challenge string) (string, error) {
	q := url.Values{"response_type": {"code"}, "redirect_uri": {c.callback}, "state": {state}, "client_id": {c.clientID}}
	switch c.provider {
	case "google":
		q.Set("scope", "openid email profile")
		q.Set("code_challenge", challenge)
		q.Set("code_challenge_method", "S256")
		q.Set("nonce", challenge)
		return "https://accounts.google.com/o/oauth2/v2/auth?" + q.Encode(), nil
	case "qq":
		q.Set("scope", "get_user_info")
		return "https://graph.qq.com/oauth2.0/authorize?" + q.Encode(), nil
	case "wechat":
		q.Del("client_id")
		q.Set("appid", c.clientID)
		q.Set("scope", "snsapi_login")
		return "https://open.weixin.qq.com/connect/qrconnect?" + q.Encode() + "#wechat_redirect", nil
	}
	return "", app.ErrUnavailable
}
func (c *socialClient) Exchange(ctx context.Context, code, verifier, _ string) (app.GitHubProfile, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	var out app.GitHubProfile
	invalid := errors.New("invalid provider response")
	form := url.Values{"client_id": {c.clientID}, "client_secret": {c.secret}, "code": {code}, "redirect_uri": {c.callback}, "grant_type": {"authorization_code"}}
	var token struct {
		Access string `json:"access_token"`
		ID     string `json:"id_token"`
		OpenID string `json:"openid"`
	}
	call := func(endpoint string, values url.Values, post bool, dst any) error {
		method := "GET"
		body := ""
		if post {
			method = "POST"
			body = values.Encode()
		} else {
			endpoint += "?" + values.Encode()
		}
		req, e := http.NewRequestWithContext(ctx, method, endpoint, strings.NewReader(body))
		if e != nil {
			return invalid
		}
		if post {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		if e = c.doJSON(req, dst); e != nil {
			return invalid
		}
		return nil
	}
	switch c.provider {
	case "google":
		form.Set("code_verifier", verifier)
		if call("https://oauth2.googleapis.com/token", form, true, &token) != nil {
			return out, invalid
		}
		ctx = oidc.ClientContext(ctx, c.http)
		keys := oidc.NewRemoteKeySet(ctx, "https://www.googleapis.com/oauth2/v3/certs")
		id, e := oidc.NewVerifier("https://accounts.google.com", keys, &oidc.Config{ClientID: c.clientID}).Verify(ctx, token.ID)
		h := sha256.Sum256([]byte(verifier))
		if e != nil || id.Nonce != base64.RawURLEncoding.EncodeToString(h[:]) {
			return out, invalid
		}
		var user struct {
			Name, Email string
			Verified    bool `json:"email_verified"`
		}
		if id.Claims(&user) != nil {
			return out, invalid
		}
		return app.GitHubProfile{Subject: id.Subject, Name: user.Name, Email: user.Email, EmailVerified: user.Verified}, nil
	case "qq":
		form.Set("fmt", "json")
		form.Set("need_openid", "1")
		if call("https://graph.qq.com/oauth2.0/token", form, false, &token) != nil {
			return out, invalid
		}
	case "wechat":
		form = url.Values{"appid": {c.clientID}, "secret": {c.secret}, "code": {code}, "grant_type": {"authorization_code"}}
		if call("https://api.weixin.qq.com/sns/oauth2/access_token", form, false, &token) != nil {
			return out, invalid
		}
	default:
		return out, invalid
	}
	if token.OpenID == "" || token.Access == "" {
		return out, invalid
	}
	info := url.Values{"access_token": {token.Access}, "openid": {token.OpenID}}
	endpoint := "https://api.weixin.qq.com/sns/userinfo"
	if c.provider == "qq" {
		endpoint = "https://graph.qq.com/user/get_user_info"
		info.Set("oauth_consumer_key", c.clientID)
	}
	var user struct {
		Nickname     string
		Ret, ErrCode int
	}
	if call(endpoint, info, false, &user) != nil || user.Ret != 0 || user.ErrCode != 0 {
		return out, invalid
	}
	return app.GitHubProfile{Subject: token.OpenID, Name: user.Nickname}, nil
}
