package handler

import (
	"fmt"
	"io"
	"net/http"
)

func Echo(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	fmt.Fprintf(w, "echo: %s\n", body)
}
