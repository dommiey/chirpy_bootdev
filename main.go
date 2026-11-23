package main

import (
	"net/http"
	"sync/atomic"
	"fmt"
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
		w.Write([]byte(hits))
	})
}

// custom reset method: resets hits count
func (cfg *apiConfig) Reset(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cfg.fileServerHits.Store(0)
	})
}

func main() {
	var apiCfg apiConfig
	mux := http.NewServeMux()
	s := http.Server{
		Addr: ":8080",
		Handler: mux,
	}
	
	// setup handler for rootpath
	mux.Handle("/app/", apiCfg.middleWareMetrics(http.StripPrefix("/app",http.FileServer(http.Dir(".")))))
	
	// Custom handler readiness endpoint
	mux.HandleFunc("GET /api/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK\n"))
	})

	// Custom handler for metrics
	mux.Handle("GET /admin/metrics", apiCfg.Metrics(http.FileServer(http.Dir("."))))

	// reset handler
	mux.Handle("POST /admin/reset", apiCfg.Reset(http.FileServer(http.Dir("."))))

	// handler for assets
	mux.Handle("/assets", http.FileServer(http.Dir(".")))
	s.ListenAndServe()
}
