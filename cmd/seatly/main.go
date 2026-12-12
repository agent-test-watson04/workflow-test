package main

import (
	"log"
	"net/http"
	"os"

	"seatly"
)

func main() {
	path := os.Getenv("SEATLY_DB_PATH")
	if path == "" {
		path = "seatly.db"
	}
	app, err := seatly.Open(path)
	if err != nil {
		log.Fatal(err)
	}
	defer app.DB.Close()
	log.Println("Seatly listening on http://localhost:8080")
	log.Fatal(http.ListenAndServe("127.0.0.1:8080", app.Handler()))
}
