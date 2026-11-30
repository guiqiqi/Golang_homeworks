package main

import (
	"log"
	"net/http"
	"os"

	"github.com/intamyuto/http-service/internal/handler"
	"github.com/intamyuto/http-service/internal/middleware"
	"github.com/intamyuto/http-service/internal/service"
)

const defaultAddr = ":8080"

func main() {
	addr := configuredAddress()

	mux := http.NewServeMux()

	users := handler.NewUserHandler(service.NewMemoryUserService())

	mux.HandleFunc("GET /{$}", handler.RootHandler{}.ServeHTTP)
	mux.HandleFunc("GET /healthz", handler.Health)
	mux.HandleFunc("/echo", handler.Echo)
	mux.HandleFunc("GET /users", users.List)
	mux.HandleFunc("POST /users", users.Create)
	mux.HandleFunc("GET /users/{user_id}", users.Get)
	mux.HandleFunc("PUT /users/{user_id}", users.Update)
	mux.HandleFunc("DELETE /users/{user_id}", users.Delete)

	router := middleware.RequestId(middleware.RequestLog(middleware.PanicRecover(mux)))

	server := http.Server{
		Addr:    addr,
		Handler: router,
	}

	log.Printf("server is listening on %s", addr)
	if err := server.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}

func configuredAddress() string {
	if addr := os.Getenv("HTTP_ADDR"); addr != "" {
		return addr
	}
	if port := os.Getenv("PORT"); port != "" {
		if port[0] == ':' {
			return port
		}
		return ":" + port
	}

	return defaultAddr
}
