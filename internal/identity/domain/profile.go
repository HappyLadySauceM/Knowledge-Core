package domain

// ManageReader restricts administrative account changes to reader registrations.
// ManageReader 将账号管理限制在自主注册的读者账号。
func (a *Account) ManageReader(action, username, email, name string) error {
	if !a.state.ReaderRegistration {
		return ErrNotFound
	}
	switch action {
	case "disable":
		if a.state.Status != AccountActive {
			return ErrConflict
		}
		a.state.Status = AccountDisabled
	case "enable":
		if a.state.Status != AccountDisabled {
			return ErrConflict
		}
		a.state.Status = AccountActive
	case "logout-all":
	case "edit":
		u, err := ValidateChosenUsername(username)
		if err != nil {
			return err
		}
		e, err := NewEmail(email)
		if err != nil && !(email == "" && a.state.Email == "") {
			return err
		}
		if err = a.Rename(name); err != nil {
			return err
		}
		if a.state.Username == u && a.state.Email == e {
			return nil
		}
		a.state.Username = u
		if a.state.Email != e {
			a.state.Email = e
			a.state.VerifiedAt = nil
		}
	default:
		return ErrConflict
	}
	return a.bumpVersion()
}
