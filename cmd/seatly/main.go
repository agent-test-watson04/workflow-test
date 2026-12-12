package main

import (
	"log"
	"net/http"
	"os"
	"seatly/internal/seatly"
)

func main() {
	path := os.Getenv("SEATLY_DB")
	if path == "" {
		path = "seatly.db"
	}
	app, err := seatly.Open(path)
	if err != nil {
		log.Fatal(err)
	}
	defer app.Close()
	log.Println("Seatly listening on http://localhost:8080")
	log.Fatal(http.ListenAndServe("localhost:8080", app.Router()))
}
