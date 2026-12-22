package main

import (
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/Sajadmiri1387/mahdieh-panel/internal/api"
)

func main() {
	addr := env("HTTP_ADDR", ":8080")
	token := env("API_TOKEN", "")
	if token == "" || token == "replace-this-with-a-long-random-secret" {
		log.Fatal("API_TOKEN must be set to a strong random value")
	}
	handler := api.New(token, env("CORS_ORIGIN", "http://localhost:5173"))
	srv := &http.Server{Addr: addr, Handler: handler, ReadHeaderTimeout: 5*time.Second, ReadTimeout: 10*time.Second, WriteTimeout: 15*time.Second, IdleTimeout: 60*time.Second}
	log.Printf("Mahdieh Panel API listening on %s", addr)
	log.Fatal(srv.ListenAndServe())
}
func env(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" { return v }
	return fallback
}
