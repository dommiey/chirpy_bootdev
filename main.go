package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/dommiey/chirpy_bootdev/internal/auth"
	"github.com/dommiey/chirpy_bootdev/internal/database"
	"github.com/google/uuid"
	"github.com/joho/godotenv"
	_ "github.com/lib/pq" // import psql driver
)

type apiConfig struct {
	fileServerHits atomic.Int32
	dbQueries      *database.Queries
	secret         string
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

// custom reset method: resets hits count and deletes all users (dev platform only)
func (cfg *apiConfig) Reset(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// only allow resets when running on the dev platform
		if os.Getenv("PLATFORM") != "dev" {
			respondWithError(w, 403, "Forbidden")
			return
		}

		cfg.fileServerHits.Store(0)

		// delete all users
		if err := cfg.dbQueries.DeleteUsers(r.Context()); err != nil {
			respondWithError(w, 500, "Error deleting users")
			return
		}

		respondWithJSON(w, 200, map[string]string{"message": "All users deleted"})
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

// custom profanity filter
func replaceProfanity(msg string) string {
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

	// load .env
	if err := godotenv.Load(); err != nil {
		fmt.Printf("Unable to load godotenv.")
	}

	// init db
	dbURL := os.Getenv("DB_URL")
	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		fmt.Printf("Error opening database: %s\n", err)
		return
	}
	dbQueries := database.New(db)
	apiCfg.dbQueries = dbQueries

	// Load secret
	secret := os.Getenv("secret")
	apiCfg.secret = secret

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

	// Create users api handler
	mux.HandleFunc("POST /api/users", func(w http.ResponseWriter, r *http.Request) {
		type request struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}

		req := request{}

		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			respondWithError(w, 500, "Error decoding body.")
			return
		}

		// hash the password before storing it
		hash, err := auth.HashPassword(req.Password)
		if err != nil {
			respondWithError(w, 500, "Error hashing password.")
			return
		}

		createdUser, err := apiCfg.dbQueries.CreateUser(r.Context(), database.CreateUserParams{
			Email:          req.Email,
			HashedPassword: hash,
		})
		if err != nil {
			respondWithError(w, 500, "Error creating user")
			return
		}

		respondWithJSON(w, 201, createdUser)
	})

	// handle for login
	mux.HandleFunc("POST /api/login", func(w http.ResponseWriter, r *http.Request) {
		type request struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}

		req := request{}

		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			respondWithError(w, 500, "Error decoding body.")
			return
		}

		user, err := apiCfg.dbQueries.GetUserByEmail(r.Context(), req.Email)
		if err != nil {
			respondWithError(w, 401, "Incorrect email or password.")
			return
		}

		match, err := auth.CheckPasswordHash(req.Password, user.HashedPassword)
		if err != nil || !match {
			respondWithError(w, 401, "Incorrect email or password.")
			return
		}

		// access token: JWT that expires after 1 hour
		token, err := auth.MakeJWT(user.ID, secret, time.Hour)
		if err != nil {
			respondWithError(w, 500, "Error creating access token.")
			return
		}

		// refresh token: stored in the db, expires after 60 days
		refreshToken, err := auth.MakeRefreshToken()
		if err != nil {
			respondWithError(w, 500, "Error creating refresh token.")
			return
		}

		_, err = apiCfg.dbQueries.CreateRefreshToken(r.Context(), database.CreateRefreshTokenParams{
			Token:  refreshToken,
			UserID: user.ID,
		})
		if err != nil {
			respondWithError(w, 500, "Error storing refresh token.")
			return
		}

		// return the user without exposing the password hash
		respondWithJSON(w, 200, struct {
			ID           uuid.UUID `json:"id"`
			CreatedAt    time.Time `json:"created_at"`
			UpdatedAt    time.Time `json:"updated_at"`
			Email        string    `json:"email"`
			Token        string    `json:"token"`
			RefreshToken string    `json:"refresh_token"`
		}{
			ID:           user.ID,
			CreatedAt:    user.CreatedAt,
			UpdatedAt:    user.UpdatedAt,
			Email:        user.Email,
			Token:        token,
			RefreshToken: refreshToken,
		})
	})

	// handle for updating a user's email and password
	mux.HandleFunc("PUT /api/users", func(w http.ResponseWriter, r *http.Request) {
		type request struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}

		token, err := auth.GetBearerToken(r.Header)
		if err != nil {
			respondWithError(w, 401, "Couldn't retrieve JWT")
			return
		}

		userID, err := auth.ValidateJWT(token, apiCfg.secret)
		if err != nil {
			respondWithError(w, 401, "Couldn't validate JWT")
			return
		}

		req := request{}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			respondWithError(w, 500, "Error decoding body.")
			return
		}

		hash, err := auth.HashPassword(req.Password)
		if err != nil {
			respondWithError(w, 500, "Error hashing password.")
			return
		}

		updatedUser, err := apiCfg.dbQueries.UpdateUser(r.Context(), database.UpdateUserParams{
			Email:          req.Email,
			HashedPassword: hash,
			ID:             userID,
		})
		if err != nil {
			respondWithError(w, 500, "Error updating user.")
			return
		}

		respondWithJSON(w, 200, updatedUser)
	})

	// handle for creating a chirp
	mux.HandleFunc("POST /api/chirps", func(w http.ResponseWriter, r *http.Request) {
		type request struct {
			Body string `json:"body"`
		}

		// users must be authenticated: pull the JWT from the request
		// headers and validate it before allowing the chirp to be created
		tokenString, err := auth.GetBearerToken(r.Header)
		if err != nil {
			respondWithError(w, 401, "Couldn't retrieve JWT")
			return
		}

		userID, err := auth.ValidateJWT(tokenString, apiCfg.secret)
		if err != nil {
			respondWithError(w, 401, "Couldn't validate JWT")
			return
		}

		req := request{}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			respondWithError(w, 500, "Error decoding body.")
			return
		}

		// chirp rules: must not be empty, must not exceed 140 characters
		if req.Body == "" {
			respondWithError(w, 400, "Chirp body must not be empty.")
			return
		}
		if len(req.Body) > 140 {
			respondWithError(w, 400, "Chirp is too long.")
			return
		}

		clean := replaceProfanity(req.Body)

		// attribute the chirp to the user embedded in the JWT
		createdChirp, err := apiCfg.dbQueries.CreateChirp(r.Context(), database.CreateChirpParams{
			Body:   clean,
			UserID: userID,
		})
		if err != nil {
			respondWithError(w, 500, "Error creating chirp.")
			return
		}

		respondWithJSON(w, 201, createdChirp)
	})

	// handle for refreshing an access token with a valid refresh token
	mux.HandleFunc("POST /api/refresh", func(w http.ResponseWriter, r *http.Request) {
		// pull the refresh token from the request headers
		refreshToken, err := auth.GetBearerToken(r.Header)
		if err != nil {
			respondWithError(w, 401, "Couldn't validate token")
			return
		}

		// look the token up in the db and confirm it's still usable
		storedToken, err := apiCfg.dbQueries.GetRefreshToken(r.Context(), refreshToken)
		if err != nil {
			respondWithError(w, 401, "Couldn't validate refresh token")
			return
		}
		if storedToken.RevokedAt.Valid || storedToken.ExpiresAt.Before(time.Now()) {
			respondWithError(w, 401, "Couldn't validate refresh token")
			return
		}

		// issue a fresh 1-hour JWT for the user the token belongs to
		newToken, err := auth.MakeJWT(storedToken.UserID, secret, time.Hour)
		if err != nil {
			respondWithError(w, 500, "Error creating access token.")
			return
		}

		respondWithJSON(w, 200, struct {
			Token string `json:"token"`
		}{
			Token: newToken,
		})
	})

	// handle for revoking a refresh token
	mux.HandleFunc("POST /api/revoke", func(w http.ResponseWriter, r *http.Request) {
		refreshToken, err := auth.GetBearerToken(r.Header)
		if err != nil {
			respondWithError(w, 401, "Couldn't validate refresh token")
			return
		}

		// mark the token revoked and bump updated_at to match
		err = apiCfg.dbQueries.RevokeToken(r.Context(), refreshToken)
		if err != nil {
			respondWithError(w, 500, "Error revoking refresh token.")
			return
		}

		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("GET /api/chirps", func(w http.ResponseWriter, r *http.Request) {
		chirps, err := apiCfg.dbQueries.GetChirps(r.Context())
		if err != nil {
			respondWithError(w, 500, "Error getting chirps.")
			return
		}

		respondWithJSON(w, 200, chirps)
	})

	// handle for getting chirps by their IDs
	mux.HandleFunc("GET /api/chirps/{chirpID}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("chirpID")
		chirps, err := apiCfg.dbQueries.GetChirps(r.Context())
		if err != nil {
			respondWithError(w, 500, "Error getting chirps.")
		}

		for _, c := range chirps {
			if id == c.ID.String() {
				respondWithJSON(w, 200, c)
				return
			}

			respondWithError(w, 404, "Chirp not found.")
		}
	})

	// metrics handler
	mux.Handle("GET /admin/metrics", apiCfg.Metrics(http.FileServer(http.Dir("."))))

	// reset handler
	mux.Handle("POST /admin/reset", apiCfg.Reset(http.FileServer(http.Dir("."))))

	// handler for assets
	mux.Handle("/assets", http.FileServer(http.Dir(".")))
	if err := s.ListenAndServe(); err != nil {
		fmt.Printf("Error starting server: %s\n", err)
	}
}
