package api

import (
	"errors"
	"net/http"

	"sleepplanner/gateway/internal/auth"
	"sleepplanner/gateway/internal/store"
)

// The token's own account (plans/web-app.md, Design 2 to 4). These routes
// have no user id in the path: each acts on the user of the request's token.
//
//	GET  /v1/me/login      {"email", "has_password"}: the address the person signs in with
//	POST /v1/me/logout     revokes this token only; 204
//	POST /v1/me/password   {"current_password", "new_password"}: revokes every token, returns one

func (s *Server) mountSelf() {
	s.handleSelf("GET /v1/me/login", s.meLogin)
	s.handleSelf("POST /v1/me/logout", s.logout)
	s.handleSelf("POST /v1/me/password", s.changePassword)
}

type loginInfo struct {
	Email       *string `json:"email"`
	HasPassword bool    `json:"has_password"`
}

// meLogin shows the person their own login email. A plain read, so it never
// waits behind a password change.
func (s *Server) meLogin(w http.ResponseWriter, r *http.Request, userID string) {
	l, err := s.store.Logins.ByUser(r.Context(), userID)
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusOK, loginInfo{})
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, loginInfo{Email: &l.Email, HasPassword: l.PasswordHash != nil})
}

// logout revokes the token the request came with, and no other.
func (s *Server) logout(w http.ResponseWriter, r *http.Request, _ string) {
	hash, _ := bearerHash(r) // already checked by handleSelf
	if err := s.store.APITokens.RevokeHash(r.Context(), hash); err != nil {
		internalError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func wrongPassword(w http.ResponseWriter) {
	writeJSON(w, http.StatusBadRequest, errorBody{Error: errorDetail{Code: "wrong_password",
		Message: "the current password is wrong; after 5 wrong tries, wait 15 minutes", Field: "current_password"}})
}

func noPassword(w http.ResponseWriter) {
	writeError(w, http.StatusBadRequest, "no_password", "this account has no password yet; use Forgot password to set one")
}

// changePassword checks the current password and sets a new one. Like a
// reset (plans/email-auth.md D5) it revokes every token of the user, the
// caller's too, and returns one new token. A wrong current password counts
// toward the same 5-try lock as login.
func (s *Server) changePassword(w http.ResponseWriter, r *http.Request, userID string) {
	in, ok := decodeInput[store.ChangePasswordInput](w, r)
	if !ok || !s.takeSlot(w) {
		return
	}
	defer s.freeSlot()
	ctx := r.Context()
	ph, err := auth.HashPassword(in.NewPassword)
	if err != nil {
		internalError(w, r, err)
		return
	}
	const (
		changed = iota
		none
		wrong
	)
	var out tokenAnswer
	result := wrong
	err = s.store.InTx(ctx, func(tx *store.Store) error {
		l, err := tx.Logins.ByUserForUpdate(ctx, userID)
		if errors.Is(err, store.ErrNotFound) || (err == nil && l.PasswordHash == nil) {
			result = none
			return nil
		}
		if err != nil {
			return err
		}
		cur := auth.PasswordHash{Hash: l.PasswordHash, Salt: l.PasswordSalt}
		if l.PasswordIter != nil {
			cur.Iter = int(*l.PasswordIter)
		}
		right := auth.CheckPassword(in.CurrentPassword, cur)
		switch {
		case l.Locked: // not counted
			return nil
		case !right:
			return tx.Logins.Failed(ctx, userID)
		}
		if err := tx.Logins.SetPassword(ctx, userID, ph.Hash, ph.Salt, ph.Iter); err != nil {
			return err
		}
		if err := tx.APITokens.RevokeAll(ctx, userID); err != nil {
			return err
		}
		out, err = newToken(ctx, tx, userID)
		if err == nil {
			result = changed
		}
		return err
	})
	switch {
	case err != nil:
		internalError(w, r, err)
	case result == none:
		noPassword(w)
	case result == wrong:
		wrongPassword(w)
	default:
		writeJSON(w, http.StatusOK, out)
	}
}
