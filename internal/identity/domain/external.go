package domain

import "time"

// BootstrapEmail is a local sign-in placeholder, never a delivery address.
// BootstrapEmail 仅用于初始化登录，不能作为投递地址。
const BootstrapEmail = "knowledgecore@knowledge-core.local"

type External struct{ provider, subject, email string }

func ValidProvider(p string) bool {
	switch p {
	case "github", "google", "qq", "wechat":
		return true
	}
	return false
}
func (v AccountState) Credentials() []External {
	var out []External
	if v.GitHubSubject != "" {
		out = append(out, External{"github", v.GitHubSubject, v.GitHubEmail})
	}
	for _, x := range v.Others {
		if x.subject != "" {
			out = append(out, x)
		}
	}
	return out
}
func (v AccountState) Subject(provider string) string {
	for _, x := range v.Credentials() {
		if x.provider == provider {
			return x.subject
		}
	}
	return ""
}
func (a *Account) BindExternal(x External) error {
	if !a.CanAuthenticate() || !ValidProvider(x.provider) || x.subject == "" || a.state.Subject(x.provider) != "" {
		return ErrConflict
	}
	if x.provider == "github" {
		return a.BindGitHub(x.subject, x.email)
	}
	for i, y := range a.state.Others {
		if y.subject == "" {
			if e := a.bumpVersion(); e != nil {
				return e
			}
			a.state.Others[i] = x
			return nil
		}
	}
	return ErrConflict
}
func (a *Account) UnbindExternal(provider string, enabled map[string]bool) error {
	if !a.CanAuthenticate() || a.state.Subject(provider) == "" {
		return ErrConflict
	}
	usable := a.state.PasswordHash != ""
	for _, x := range a.state.Credentials() {
		if x.provider != provider && enabled[x.provider] {
			usable = true
		}
	}
	if !usable {
		return ErrConflict
	}
	if e := a.bumpVersion(); e != nil {
		return e
	}
	if provider == "github" {
		a.state.GitHubSubject = ""
		a.state.GitHubEmail = ""
	}
	for i, x := range a.state.Others {
		if x.provider == provider {
			a.state.Others[i] = External{}
		}
	}
	return nil
}
func (a *Account) VerifyEmail(email Email, now time.Time) error {
	if !a.CanAuthenticate() || email == "" || email == BootstrapEmail || a.state.Email != "" && a.state.Email != BootstrapEmail && a.state.Email != email {
		return ErrConflict
	}
	if e := a.bumpVersion(); e != nil {
		return e
	}
	n := now.Unix()
	a.state.Email = email
	a.state.VerifiedAt = &n
	return nil
}

func ExternalCredential(provider, subject, email string) External {
	return External{provider, subject, email}
}
func (x External) Values() (string, string, string) { return x.provider, x.subject, x.email }
