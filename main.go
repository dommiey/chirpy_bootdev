package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
)

type apiConfig struct {
	fileServerHits atomic.Int32
}

// middle ware func for # of reqs processed
func (cfg *apiConfig) middleWareMetrics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// inc page hits counter, then serve response
		cfg.fileServerHits.Add(1)
		next.ServeHTTP(w, r)
	})
}

// custom metric method
func (cfg *apiConfig) Metrics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// serve # of page hits
		hits := fmt.Sprintf(`
			<html>
			<body>
			<h1>Welcome, Chirpy Admin</h1>
			<p>Chirpy has been visited %d times!</p>
			</body>
			</html>
			`, cfg.fileServerHits.Load())
		w.Header().Set("Content-Type", "text/html")
		_, err := w.Write([]byte(hits))
		if err != nil {
			fmt.Printf("Error writing response body: %s", err)
		}
	})
}

// custom reset method: resets hits count
func (cfg *apiConfig) Reset(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cfg.fileServerHits.Store(0)
		next.ServeHTTP(w, r)
	})
}

// JSON validation helper funcs.
func respondWithError(w http.ResponseWriter, code int, msg string) {
	type errResponse struct {
		Error string `json:"error"`
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	if err := json.NewEncoder(w).Encode(errResponse{Error: msg}); err != nil {
		fmt.Printf("Error encoding JSON payload: %s", err)
	}
}

func respondWithJSON(w http.ResponseWriter, code int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		fmt.Printf("Error encoding JSON payload: %s", err)
	}
}

func replaceProfanity(msg string) any {
	message := strings.Split(msg, " ")

	for n, p := range message {
		switch strings.ToLower(p) {
		case "kerfuffle":
			message[n] = "****"
		case "sharbert":
			message[n] = "****"
		case "fornax":
			message[n] = "****"
		}
	}

	return strings.Join(message, " ")
}

func main() {
	var apiCfg apiConfig

	// init http server mux
	mux := http.NewServeMux()

	// inti http server
	s := http.Server{
		Addr:    ":8080",
		Handler: mux,
	}

	// setup handler for rootpath
	mux.Handle("/app/", apiCfg.middleWareMetrics(http.StripPrefix("/app", http.FileServer(http.Dir(".")))))

	// Custom handler readiness endpoint
	mux.HandleFunc("GET /api/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, err := w.Write([]byte("OK\n"))
		if err != nil {
			fmt.Printf("Error writing response body: %s", err)
		}
	})

	// validate JSON body handler
	mux.HandleFunc("POST /api/validate_chirp", func(w http.ResponseWriter, r *http.Request) {
		type request struct {
			Body string `json:"body"`
		}

		type cleaned struct {
			CleanedBody string `json:"cleaned_body"`
		}

		decoder := json.NewDecoder(r.Body)
		req := request{}
		err := decoder.Decode(&req)
		if err != nil {
			respondWithError(w, 500, "Error decoding body.")
			return
		}

		// chirp rules: must not be empty, must not exceed 140 characters
		if req.Body == "" {
			respondWithError(w, 400, "Chirp body must not be empty.")
			return
		}
		if len(req.Body) > 140 {
			respondWithError(w, 400, "Chirp is too long")
			return
		}
		clean := replaceProfanity(req.Body)
		respondWithJSON(w, 200, clean)
	})

	// metrics handler
	mux.Handle("GET /admin/metrics", apiCfg.Metrics(http.FileServer(http.Dir("."))))

	// reset handler
	mux.Handle("POST /admin/reset", apiCfg.Reset(http.FileServer(http.Dir("."))))

	// handler for assets
	mux.Handle("/assets", http.FileServer(http.Dir(".")))
	err := s.ListenAndServe()
	if err != nil {
		fmt.Printf("Error starting server.")
	}
}
