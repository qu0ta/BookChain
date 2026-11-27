package auth

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"

	"github.com/qu0ta/BookChain/internal/users"
)

type AuthService interface {
	Login(ctx context.Context, initData string) (*LoginResult, error)
}
type Handler struct {
	service AuthService
}

const maxBytes = 16 << 10

func NewHandler(service AuthService) *Handler {
	return &Handler{service: service}
}

type LoginRequest struct {
	InitData string `json:"init_data"`
}

type LoginResponse struct {
	AccessToken string           `json:"access_token"`
	TokenType   string           `json:"token_type"`
	ExpiresIn   int64            `json:"expires_in"`
	User        users.PublicUser `json:"user"`
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/auth/telegram", h.Login)
}

func matchAuthServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalidInitData), errors.Is(err, ErrExpiredInitData):
		http.Error(w, "unauthorized", http.StatusUnauthorized)
	default:
		log.Printf("telegram authentication failed: %v", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)

	}
	return
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	var req LoginRequest

	if err := decoder.Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	if req.InitData == "" {
		http.Error(w, "init_data is required", http.StatusBadRequest)
		return
	}

	result, err := h.service.Login(r.Context(), req.InitData)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidInitData),
			errors.Is(err, ErrExpiredInitData):
			http.Error(w, "unauthorized", http.StatusUnauthorized)

		default:
			log.Printf("telegram login failed: %v", err)
			http.Error(w, "internal server error", http.StatusInternalServerError)
		}
		return
	}

	if result == nil || result.User == nil || result.AccessToken == "" {
		log.Print("telegram login returned invalid result")
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	response := LoginResponse{
		AccessToken: result.AccessToken,
		TokenType:   "Bearer",
		ExpiresIn:   result.ExpiresIn,
		User:        users.ToPublicUser(result.User),
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")

	if err := json.NewEncoder(w).Encode(response); err != nil {
		log.Printf("encode login response: %v", err)
	}
}
