package handler_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	_ "example.com/order-service/docs"
	"example.com/order-service/internal/handler"
	"example.com/order-service/internal/order"
	"example.com/order-service/internal/repository/memory"
	"example.com/order-service/internal/service"
	"github.com/stretchr/testify/require"
)

func TestOrderAPI_Scenario(t *testing.T) {
	router := newTestRouter(nil)

	response := performRequest(t, router, http.MethodGet, "/health", "")
	require.Equal(t, http.StatusOK, response.StatusCode)
	var health handler.HealthResponse
	decodeResponse(t, response, &health)
	require.Equal(t, "ok", health.Status)

	response = performRequest(t, router, http.MethodGet, "/api/v1/orders", "")
	require.Equal(t, http.StatusOK, response.StatusCode)
	body := readBody(t, response)
	require.Equal(t, "[]", strings.TrimSpace(body))

	response = performRequest(
		t,
		router,
		http.MethodPost,
		"/api/v1/orders",
		`{"items":[{"name":"Keyboard","quantity":2,"price":150000}]}`,
	)
	require.Equal(t, http.StatusCreated, response.StatusCode)
	var created order.Order
	decodeResponse(t, response, &created)
	require.Positive(t, created.ID)
	require.Equal(t, "new", string(created.Status))
	require.Equal(t, int64(300000), created.TotalPrice)

	orderURL := "/api/v1/orders"
	response = performRequest(t, router, http.MethodGet, orderURL, "")
	require.Equal(t, http.StatusOK, response.StatusCode)
	var orders []order.Order
	decodeResponse(t, response, &orders)
	require.Len(t, orders, 1)

	response = performRequest(t, router, http.MethodGet, orderURL+"/1", "")
	require.Equal(t, http.StatusOK, response.StatusCode)
	var fetched order.Order
	decodeResponse(t, response, &fetched)
	require.Equal(t, created.ID, fetched.ID)
	require.Equal(t, created.Items, fetched.Items)

	response = performRequest(
		t,
		router,
		http.MethodPatch,
		orderURL+"/1/status",
		`{"status":"processing"}`,
	)
	require.Equal(t, http.StatusOK, response.StatusCode)

	response = performRequest(
		t,
		router,
		http.MethodPatch,
		orderURL+"/1/status",
		`{"status":"completed"}`,
	)
	require.Equal(t, http.StatusOK, response.StatusCode)

	response = performRequest(t, router, http.MethodGet, orderURL+"/1/history", "")
	require.Equal(t, http.StatusOK, response.StatusCode)
	var history []order.StatusChange
	decodeResponse(t, response, &history)
	require.Len(t, history, 3)
	require.Equal(t, order.StatusNew, history[0].Status)
	require.Equal(t, order.StatusProcessing, history[1].Status)
	require.Equal(t, order.StatusCompleted, history[2].Status)

	response = performRequest(
		t,
		router,
		http.MethodPatch,
		orderURL+"/1/status",
		`{"status":"cancelled"}`,
	)
	require.Equal(t, http.StatusConflict, response.StatusCode)
	var errorResponse handler.ErrorResponse
	decodeResponse(t, response, &errorResponse)
	require.Equal(t, "INVALID_STATUS_TRANSITION", errorResponse.Code)

	response = performRequest(t, router, http.MethodGet, orderURL+"/1", "")
	var unchanged order.Order
	decodeResponse(t, response, &unchanged)
	require.Equal(t, order.StatusCompleted, unchanged.Status)

	response = performRequest(t, router, http.MethodGet, orderURL+"/1/history", "")
	decodeResponse(t, response, &history)
	require.Len(t, history, 3)
}

func TestOrderAPI_ValidationAndErrors(t *testing.T) {
	router := newTestRouter(nil)

	testCases := []struct {
		name       string
		method     string
		path       string
		body       string
		wantStatus int
		wantCode   string
	}{
		{
			name:       "empty items",
			method:     http.MethodPost,
			path:       "/api/v1/orders",
			body:       `{"items":[]}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "INVALID_ORDER",
		},
		{
			name:       "unknown JSON field",
			method:     http.MethodPost,
			path:       "/api/v1/orders",
			body:       `{"items":[],"unknown":true}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "INVALID_JSON",
		},
		{
			name:       "invalid JSON",
			method:     http.MethodPost,
			path:       "/api/v1/orders",
			body:       `{invalid}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "INVALID_JSON",
		},
		{
			name:       "unknown order",
			method:     http.MethodGet,
			path:       "/api/v1/orders/404",
			wantStatus: http.StatusNotFound,
			wantCode:   "ORDER_NOT_FOUND",
		},
		{
			name:       "invalid order ID",
			method:     http.MethodGet,
			path:       "/api/v1/orders/0",
			wantStatus: http.StatusBadRequest,
			wantCode:   "INVALID_REQUEST",
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			response := performRequest(
				t,
				router,
				testCase.method,
				testCase.path,
				testCase.body,
			)

			require.Equal(t, testCase.wantStatus, response.StatusCode)
			var errorResponse handler.ErrorResponse
			decodeResponse(t, response, &errorResponse)
			require.Equal(t, testCase.wantCode, errorResponse.Code)
		})
	}
}

func TestHealth_DatabaseUnavailable(t *testing.T) {
	router := newTestRouter(func(context.Context) error {
		return errors.New("database is down")
	})
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/health", nil)

	router.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusServiceUnavailable, recorder.Code)
	var errorResponse handler.ErrorResponse
	require.NoError(t, json.NewDecoder(recorder.Body).Decode(&errorResponse))
	require.Equal(t, "DATABASE_UNAVAILABLE", errorResponse.Code)
}

func TestRequestTimeoutReachesService(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	router := handler.NewRouter(blockingService{}, logger, nil, 10*time.Millisecond)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/orders",
		strings.NewReader(`{"items":[{"name":"Keyboard","quantity":1,"price":1}]}`),
	)

	router.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusGatewayTimeout, recorder.Code)
	var errorResponse handler.ErrorResponse
	require.NoError(t, json.NewDecoder(recorder.Body).Decode(&errorResponse))
	require.Equal(t, "REQUEST_TIMEOUT", errorResponse.Code)
}

func TestCancelledRequestReachesService(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	router := handler.NewRouter(blockingService{}, logger, nil, time.Second)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/orders",
		strings.NewReader(`{"items":[{"name":"Keyboard","quantity":1,"price":1}]}`),
	)
	requestContext, cancel := context.WithCancel(context.Background())
	cancel()

	router.ServeHTTP(recorder, request.WithContext(requestContext))

	require.Equal(t, http.StatusRequestTimeout, recorder.Code)
	var errorResponse handler.ErrorResponse
	require.NoError(t, json.NewDecoder(recorder.Body).Decode(&errorResponse))
	require.Equal(t, "REQUEST_CANCELLED", errorResponse.Code)
}

func TestSwaggerDocumentIsAvailable(t *testing.T) {
	router := newTestRouter(nil)

	response := performRequest(t, router, http.MethodGet, "/swagger/doc.json", "")

	require.Equal(t, http.StatusOK, response.StatusCode)
	require.Contains(t, readBody(t, response), `"/api/v1/orders"`)
}

func newTestRouter(healthCheck handler.HealthChecker) http.Handler {
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	repository := memory.NewOrderRepository()
	orderService := service.NewOrderService(repository)
	return handler.NewRouter(orderService, logger, healthCheck, time.Second)
}

func performRequest(
	t *testing.T,
	router http.Handler,
	method string,
	path string,
	body string,
) *http.Response {
	t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	return recorder.Result()
}

func decodeResponse(t *testing.T, response *http.Response, destination any) {
	t.Helper()
	defer response.Body.Close()
	require.NoError(t, json.NewDecoder(response.Body).Decode(destination))
}

func readBody(t *testing.T, response *http.Response) string {
	t.Helper()
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	return string(body)
}

type blockingService struct{}

func (blockingService) Create(
	ctx context.Context,
	_ order.CreateOrderInput,
) (order.Order, error) {
	<-ctx.Done()
	return order.Order{}, ctx.Err()
}

func (blockingService) GetByID(context.Context, int64) (order.Order, error) {
	return order.Order{}, errors.New("not implemented")
}

func (blockingService) List(context.Context) ([]order.Order, error) {
	return nil, errors.New("not implemented")
}

func (blockingService) UpdateStatus(context.Context, int64, order.Status) (order.Order, error) {
	return order.Order{}, errors.New("not implemented")
}

func (blockingService) History(context.Context, int64) ([]order.StatusChange, error) {
	return nil, errors.New("not implemented")
}
