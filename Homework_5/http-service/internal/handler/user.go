package handler

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/intamyuto/http-service/internal/domain"
	"github.com/intamyuto/http-service/internal/service"
)

const maxRequestBodySize = 1 << 20

type UserHandler struct {
	users service.UserService
}

func NewUserHandler(users service.UserService) UserHandler {
	return UserHandler{users: users}
}

func (h UserHandler) List(w http.ResponseWriter, r *http.Request) {
	users, err := h.users.Get(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, users)
}

func (h UserHandler) Create(w http.ResponseWriter, r *http.Request) {
	input, err := decodeUserInput(w, r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	id := userID(r)
	user, err := h.users.Create(r.Context(), id, input)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, struct {
		ID string `json:"id"`
	}{ID: user.ID})
}

func (h UserHandler) Get(w http.ResponseWriter, r *http.Request) {
	id := userID(r)
	user, err := h.users.GetById(r.Context(), id)
	if err != nil {
		writeServiceError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, user)
}

func (h UserHandler) Update(w http.ResponseWriter, r *http.Request) {
	input, err := decodeUserInput(w, r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	id := userID(r)
	user := domain.User{
		ID:   id,
		Name: input.Name,
		Age:  input.Age,
	}
	if err := h.users.Update(r.Context(), id, user); err != nil {
		writeServiceError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, user)
}

func (h UserHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := userID(r)
	if err := h.users.Delete(r.Context(), id); err != nil {
		writeServiceError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func decodeUserInput(w http.ResponseWriter, r *http.Request) (domain.CreateUser, error) {
	var input domain.CreateUser
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBodySize))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		if errors.Is(err, io.EOF) {
			return domain.CreateUser{}, errors.New("request body is required")
		}
		return domain.CreateUser{}, errors.New("invalid JSON: " + err.Error())
	}

	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return domain.CreateUser{}, errors.New("request body must contain one JSON object")
	}
	if err := input.Validate(); err != nil {
		return domain.CreateUser{}, err
	}

	return input, nil
}

func writeServiceError(w http.ResponseWriter, err error) {
	if errors.Is(err, service.ErrUserNotFound) {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	if errors.Is(err, domain.ErrNameRequired) || errors.Is(err, domain.ErrInvalidAge) {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeError(w, http.StatusInternalServerError, err.Error())
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, struct {
		Error string `json:"error"`
	}{Error: message})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func userID(r *http.Request) string {
	if id := r.PathValue("user_id"); id != "" {
		return id
	}

	path := strings.Trim(r.URL.Path, "/")
	if !strings.HasPrefix(path, "users/") {
		return ""
	}

	id := strings.TrimPrefix(path, "users/")
	if id != "" && !strings.Contains(id, "/") {
		return id
	}

	return ""
}
