package main

import (
	"net/http"

	authv1 "github.com/koz/filevault/gen/auth/v1"
)

func (g *gateway) handleRegister(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		Name     string `json:"name"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeMessage(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	resp, err := g.auth.Register(r.Context(), &authv1.RegisterRequest{
		Email: body.Email, Password: body.Password, Name: body.Name,
	})
	if err != nil {
		writeError(w, err)
		return
	}
	g.logAudit(r.Context(), resp.GetUser().GetId(), "user.register", "user", resp.GetUser().GetId(), "{}")
	writeJSON(w, http.StatusCreated, authPayload(resp))
}

func (g *gateway) handleLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeMessage(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	resp, err := g.auth.Login(r.Context(), &authv1.LoginRequest{Email: body.Email, Password: body.Password})
	if err != nil {
		writeError(w, err)
		return
	}
	g.logAudit(r.Context(), resp.GetUser().GetId(), "user.login", "user", resp.GetUser().GetId(), "{}")
	writeJSON(w, http.StatusOK, authPayload(resp))
}

func (g *gateway) handleMe(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"user": map[string]string{
			"id":    userID(r),
			"email": userEmail(r),
		},
	})
}

func authPayload(resp *authv1.AuthResponse) map[string]any {
	u := resp.GetUser()
	return map[string]any{
		"token": resp.GetToken(),
		"user": map[string]string{
			"id":         u.GetId(),
			"email":      u.GetEmail(),
			"name":       u.GetName(),
			"created_at": u.GetCreatedAt(),
		},
	}
}
