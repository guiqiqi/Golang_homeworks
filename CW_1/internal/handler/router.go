package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"example.com/order-service/internal/order"
	"github.com/go-chi/chi/v5"
	httpSwagger "github.com/swaggo/http-swagger"
	"github.com/swaggo/swag"
)

const maxRequestBodyBytes = 1 << 20

type OrderService interface {
	Create(ctx context.Context, input order.CreateOrderInput) (order.Order, error)
	GetByID(ctx context.Context, id int64) (order.Order, error)
	List(ctx context.Context) ([]order.Order, error)
	UpdateStatus(ctx context.Context, id int64, status order.Status) (order.Order, error)
	History(ctx context.Context, id int64) ([]order.StatusChange, error)
}

type HealthChecker func(context.Context) error

type Handler struct {
	service     OrderService
	logger      *slog.Logger
	healthCheck HealthChecker
}

func NewRouter(
	service OrderService,
	logger *slog.Logger,
	healthCheck HealthChecker,
	requestTimeout time.Duration,
) http.Handler {
	handler := &Handler{service: service, logger: logger, healthCheck: healthCheck}
	router := chi.NewRouter()
	router.Use(requestLoggingMiddleware(logger))
	router.Use(recoveryMiddleware(logger))
	router.Use(requestTimeoutMiddleware(requestTimeout))

	router.Get("/health", handler.health)
	router.Route("/api/v1/orders", func(route chi.Router) {
		route.Post("/", handler.createOrder)
		route.Get("/", handler.listOrders)
		route.Get("/{id}", handler.getOrder)
		route.Patch("/{id}/status", handler.updateOrderStatus)
		route.Get("/{id}/history", handler.getOrderHistory)
	})

	router.Get("/swagger", func(response http.ResponseWriter, request *http.Request) {
		http.Redirect(response, request, "/swagger/index.html", http.StatusMovedPermanently)
	})
	router.Get("/swagger/doc.json", handler.swaggerDocument)
	router.Get("/swagger/*", httpSwagger.Handler(
		httpSwagger.URL("/swagger/doc.json"),
		httpSwagger.DeepLinking(true),
		httpSwagger.DocExpansion("list"),
	))

	return router
}

// health checks service availability.
//
// @Summary Check service health
// @Description Returns the service availability status.
// @Tags health
// @Produce json
// @Success 200 {object} HealthResponse
// @Failure 408 {object} ErrorResponse
// @Failure 503 {object} ErrorResponse
// @Failure 504 {object} ErrorResponse
// @Router /health [get]
func (handler *Handler) health(response http.ResponseWriter, request *http.Request) {
	if handler.healthCheck != nil {
		if err := handler.healthCheck(request.Context()); err != nil {
			handler.logger.Error(
				"database health check failed",
				slog.String("request_id", requestIDFromContext(request.Context())),
				slog.String("error", err.Error()),
			)
			writeError(response, http.StatusServiceUnavailable, ErrorResponse{
				Error: "database is unavailable",
				Code:  "DATABASE_UNAVAILABLE",
			})
			return
		}
	}

	writeJSON(response, http.StatusOK, HealthResponse{Status: "ok"})
}

// createOrder creates an order.
//
// @Summary Create an order
// @Description Validates order items, calculates the total price and creates an order with status `new`.
// @Tags orders
// @Accept json
// @Produce json
// @Param request body order.CreateOrderInput true "Order items"
// @Success 201 {object} order.Order
// @Failure 400 {object} ErrorResponse
// @Failure 408 {object} ErrorResponse
// @Failure 500 {object} ErrorResponse
// @Failure 504 {object} ErrorResponse
// @Router /api/v1/orders [post]
func (handler *Handler) createOrder(response http.ResponseWriter, request *http.Request) {
	var input order.CreateOrderInput
	if err := decodeJSON(response, request, &input); err != nil {
		writeError(response, http.StatusBadRequest, ErrorResponse{
			Error: "request body must contain valid JSON",
			Code:  "INVALID_JSON",
		})
		return
	}

	created, err := handler.service.Create(request.Context(), input)
	if err != nil {
		handler.handleServiceError(response, request, err)
		return
	}

	response.Header().Set("Location", "/api/v1/orders/"+strconv.FormatInt(created.ID, 10))
	writeJSON(response, http.StatusCreated, created)
}

// listOrders returns all orders.
//
// @Summary List orders
// @Description Returns all stored orders in creation order.
// @Tags orders
// @Produce json
// @Success 200 {array} order.Order
// @Failure 408 {object} ErrorResponse
// @Failure 500 {object} ErrorResponse
// @Failure 504 {object} ErrorResponse
// @Router /api/v1/orders [get]
func (handler *Handler) listOrders(response http.ResponseWriter, request *http.Request) {
	orders, err := handler.service.List(request.Context())
	if err != nil {
		handler.handleServiceError(response, request, err)
		return
	}

	if orders == nil {
		orders = make([]order.Order, 0)
	}

	writeJSON(response, http.StatusOK, orders)
}

// getOrder returns one order by ID.
//
// @Summary Get an order
// @Description Returns the order with the requested ID.
// @Tags orders
// @Produce json
// @Param id path integer true "Order ID"
// @Success 200 {object} order.Order
// @Failure 400 {object} ErrorResponse
// @Failure 408 {object} ErrorResponse
// @Failure 404 {object} ErrorResponse
// @Failure 500 {object} ErrorResponse
// @Failure 504 {object} ErrorResponse
// @Router /api/v1/orders/{id} [get]
func (handler *Handler) getOrder(response http.ResponseWriter, request *http.Request) {
	id, ok := orderIDFromRequest(response, request)
	if !ok {
		return
	}

	value, err := handler.service.GetByID(request.Context(), id)
	if err != nil {
		handler.handleServiceError(response, request, err)
		return
	}

	writeJSON(response, http.StatusOK, value)
}

// updateOrderStatus changes an order status.
//
// @Summary Change order status
// @Description Applies one of the allowed status transitions and records it in the order history.
// @Tags orders
// @Accept json
// @Produce json
// @Param id path integer true "Order ID"
// @Param request body order.UpdateStatusInput true "New status"
// @Success 200 {object} order.Order
// @Failure 400 {object} ErrorResponse
// @Failure 408 {object} ErrorResponse
// @Failure 404 {object} ErrorResponse
// @Failure 409 {object} ErrorResponse
// @Failure 500 {object} ErrorResponse
// @Failure 504 {object} ErrorResponse
// @Router /api/v1/orders/{id}/status [patch]
func (handler *Handler) updateOrderStatus(response http.ResponseWriter, request *http.Request) {
	id, ok := orderIDFromRequest(response, request)
	if !ok {
		return
	}

	var input order.UpdateStatusInput
	if err := decodeJSON(response, request, &input); err != nil {
		writeError(response, http.StatusBadRequest, ErrorResponse{
			Error: "request body must contain valid JSON",
			Code:  "INVALID_JSON",
		})
		return
	}

	value, err := handler.service.UpdateStatus(request.Context(), id, input.Status)
	if err != nil {
		handler.handleServiceError(response, request, err)
		return
	}

	writeJSON(response, http.StatusOK, value)
}

// getOrderHistory returns status changes for an order.
//
// @Summary Get order status history
// @Description Returns status changes in chronological order.
// @Tags orders
// @Produce json
// @Param id path integer true "Order ID"
// @Success 200 {array} order.StatusChange
// @Failure 400 {object} ErrorResponse
// @Failure 408 {object} ErrorResponse
// @Failure 404 {object} ErrorResponse
// @Failure 500 {object} ErrorResponse
// @Failure 504 {object} ErrorResponse
// @Router /api/v1/orders/{id}/history [get]
func (handler *Handler) getOrderHistory(response http.ResponseWriter, request *http.Request) {
	id, ok := orderIDFromRequest(response, request)
	if !ok {
		return
	}

	history, err := handler.service.History(request.Context(), id)
	if err != nil {
		handler.handleServiceError(response, request, err)
		return
	}

	if history == nil {
		history = make([]order.StatusChange, 0)
	}

	writeJSON(response, http.StatusOK, history)
}

func (handler *Handler) swaggerDocument(response http.ResponseWriter, _ *http.Request) {
	document, err := swag.ReadDoc()
	if err != nil {
		writeError(response, http.StatusInternalServerError, ErrorResponse{
			Error: "Swagger documentation is unavailable",
			Code:  "INTERNAL_ERROR",
		})
		return
	}

	response.Header().Set("Content-Type", "application/json")
	_, _ = response.Write([]byte(document))
}

func (handler *Handler) handleServiceError(response http.ResponseWriter, request *http.Request, err error) {
	switch {
	case errors.Is(err, order.ErrOrderNotFound):
		writeError(response, http.StatusNotFound, ErrorResponse{
			Error: "order not found",
			Code:  "ORDER_NOT_FOUND",
		})
	case errors.Is(err, order.ErrInvalidStatusTransition):
		writeError(response, http.StatusConflict, ErrorResponse{
			Error: "status transition is not allowed",
			Code:  "INVALID_STATUS_TRANSITION",
		})
	case errors.Is(err, order.ErrInvalidStatus):
		writeError(response, http.StatusBadRequest, ErrorResponse{
			Error: "status is invalid",
			Code:  "INVALID_STATUS",
		})
	case errors.Is(err, order.ErrInvalidOrder):
		message := "order is invalid"
		var validationError *order.ValidationError
		if errors.As(err, &validationError) {
			message = validationError.Error()
		}

		writeError(response, http.StatusBadRequest, ErrorResponse{
			Error: message,
			Code:  "INVALID_ORDER",
		})
	case errors.Is(err, context.DeadlineExceeded):
		writeError(response, http.StatusGatewayTimeout, ErrorResponse{
			Error: "request deadline exceeded",
			Code:  "REQUEST_TIMEOUT",
		})
	case errors.Is(err, context.Canceled):
		handler.logger.Info(
			"request cancelled",
			slog.String("method", request.Method),
			slog.String("path", request.URL.Path),
			slog.String("request_id", requestIDFromContext(request.Context())),
		)
		writeError(response, http.StatusRequestTimeout, ErrorResponse{
			Error: "request cancelled",
			Code:  "REQUEST_CANCELLED",
		})
	default:
		handler.logger.Error(
			"request failed",
			slog.String("method", request.Method),
			slog.String("path", request.URL.Path),
			slog.String("request_id", requestIDFromContext(request.Context())),
			slog.String("error", err.Error()),
		)
		writeError(response, http.StatusInternalServerError, ErrorResponse{
			Error: "internal server error",
			Code:  "INTERNAL_ERROR",
		})
	}
}

func orderIDFromRequest(response http.ResponseWriter, request *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(request, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(response, http.StatusBadRequest, ErrorResponse{
			Error: "id must be a positive integer",
			Code:  "INVALID_REQUEST",
		})
		return 0, false
	}

	return id, true
}

func decodeJSON(response http.ResponseWriter, request *http.Request, value any) error {
	request.Body = http.MaxBytesReader(response, request.Body, maxRequestBodyBytes)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(value); err != nil {
		return err
	}

	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("request body must contain a single JSON value")
	}

	return nil
}

type HealthResponse struct {
	Status string `json:"status"`
}

type ErrorResponse struct {
	Error string `json:"error"`
	Code  string `json:"code"`
}

func writeError(output http.ResponseWriter, status int, response ErrorResponse) {
	writeJSON(output, status, response)
}

func writeJSON(output http.ResponseWriter, status int, value any) {
	output.Header().Set("Content-Type", "application/json")
	output.WriteHeader(status)
	_ = json.NewEncoder(output).Encode(value)
}
