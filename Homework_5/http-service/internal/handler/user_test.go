package handler_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/intamyuto/http-service/internal/handler"
	"github.com/intamyuto/http-service/internal/service"
)

func TestUserEndpoints(t *testing.T) {
	users := service.NewMemoryUserService()
	userHandler := handler.NewUserHandler(users)
	router := http.NewServeMux()
	router.HandleFunc("POST /users", userHandler.Create)
	router.HandleFunc("GET /users", userHandler.List)
	router.HandleFunc("GET /users/{user_id}", userHandler.Get)
	router.HandleFunc("PUT /users/{user_id}", userHandler.Update)
	router.HandleFunc("DELETE /users/{user_id}", userHandler.Delete)

	create := request(t, router, http.MethodPost, "/users", `{"name":"Alice","age":30}`)
	if create.Code != http.StatusOK {
		t.Fatalf("create status = %d, body = %s", create.Code, create.Body.String())
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(create.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	if !regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`).MatchString(created.ID) {
		t.Fatalf("created id %q is not UUIDv7", created.ID)
	}

	list := request(t, router, http.MethodGet, "/users", "")
	if list.Code != http.StatusOK || !strings.Contains(list.Body.String(), `"name":"Alice"`) {
		t.Fatalf("list response = %d %s", list.Code, list.Body.String())
	}

	update := request(t, router, http.MethodPut, "/users/"+created.ID, `{"name":"Alice Smith","age":31}`)
	if update.Code != http.StatusOK || !strings.Contains(update.Body.String(), `"name":"Alice Smith"`) {
		t.Fatalf("update response = %d %s", update.Code, update.Body.String())
	}

	remove := request(t, router, http.MethodDelete, "/users/"+created.ID, "")
	if remove.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d", remove.Code)
	}
	if get := request(t, router, http.MethodGet, "/users/"+created.ID, ""); get.Code != http.StatusNotFound {
		t.Fatalf("get deleted user status = %d", get.Code)
	}
}

func TestCreateRejectsInvalidInput(t *testing.T) {
	users := service.NewMemoryUserService()
	userHandler := handler.NewUserHandler(users)
	router := http.NewServeMux()
	router.HandleFunc("POST /users", userHandler.Create)

	for _, body := range []string{`{}`, `{"name":"","age":30}`, `{"name":"Alice","age":0}`, `{"name":"Alice"}`} {
		response := request(t, router, http.MethodPost, "/users", body)
		if response.Code != http.StatusBadRequest {
			t.Fatalf("body %q: status = %d, body = %s", body, response.Code, response.Body.String())
		}
	}
}

func request(t *testing.T, handler http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()

	request := httptest.NewRequest(method, path, strings.NewReader(body))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	return response
}
