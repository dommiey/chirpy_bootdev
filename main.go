package main

import (
	"net/http"
)

func main() {
	mux := http.NewServeMux()
	s := http.Server{
		Addr: ":8080",
		Handler: mux,
	}
	
	// setup handler for rootpath
	mux.Handle("/", http.FileServer(http.Dir(".")))

	// handler for assets
	mux.Handle("/assets", http.FileServer(http.Dir("/assets")))
	s.ListenAndServe()
}
