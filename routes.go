package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/joonmo-you/chirpy/internal/database"
)

func (cfg *apiConfig) registerRoutes(mux *http.ServeMux) {
	cfg.registerUserRoutes(mux)
	cfg.registerChirpRoutes(mux)
}

func (cfg *apiConfig) registerUserRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/users", func(w http.ResponseWriter, r *http.Request) {
		type parameters struct {
			Email string `json:"email"`
		}
		type User struct {
			ID        uuid.UUID `json:"id"`
			CreatedAt time.Time `json:"created_at"`
			UpdatedAt time.Time `json:"updated_at"`
			Email     string    `json:"email"`
		}
		params := parameters{}
		decoder := json.NewDecoder(r.Body)
		err := decoder.Decode(&params)
		fmt.Println(params)
		if err != nil {
			fmt.Println(err)
			respondWithError(w, http.StatusBadRequest, "Couldn't decode parameters", err)
			return
		}
		user, err := cfg.db.CreateUser(r.Context(), params.Email)
		if err != nil {
			respondWithError(w, http.StatusInternalServerError, "Couldn't create user", err)
			return
		}
		respondWithJSON(w, http.StatusCreated, User{
			ID:        user.ID,
			CreatedAt: user.CreatedAt,
			UpdatedAt: user.UpdatedAt,
			Email:     user.Email,
		})
	})
}

func (cfg *apiConfig) registerChirpRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/chirps", func(w http.ResponseWriter, r *http.Request) {
		type parameters struct {
			Body   string    `json:"body"`
			UserID uuid.UUID `json:"user_id"`
		}
		type Payload struct {
			ID        uuid.UUID `json:"id"`
			CreatedAt time.Time `json:"created_at"`
			UpdatedAt time.Time `json:"updated_at"`
			Body      string    `json:"body"`
			UserID    uuid.UUID `json:"user_id"`
		}
		params := parameters{}
		decoder := json.NewDecoder(r.Body)
		err := decoder.Decode(&params)
		if err != nil {
			fmt.Println(err)
			respondWithError(w, http.StatusBadRequest, "Couldn't decode parameters", err)
			return
		}
		validatedChirp, err := validateChirp(params.Body)
		chirp, err := cfg.db.CreateChirp(r.Context(), database.CreateChirpParams{
			Body:   validatedChirp,
			UserID: params.UserID,
		})
		if err != nil {
			respondWithError(w, http.StatusInternalServerError, "Couldn't create user", err)
			return
		}
		respondWithJSON(w, http.StatusCreated, Payload{
			ID:        chirp.ID,
			CreatedAt: chirp.CreatedAt,
			UpdatedAt: chirp.UpdatedAt,
			Body:      chirp.Body,
			UserID:    chirp.UserID,
		})
	})
}

func validateChirp(body string) (string, error) {
	const MaxChirpLength = 140
	if len(body) > MaxChirpLength {
		return "", errors.New("Chirp is too long")
	}
	cleanedBody := []string{}
	for _, word := range strings.Split(body, " ") {
		if slices.Contains([]string{"kerfuffle", "sharbert", "fornax"}, strings.ToLower(word)) {
			cleanedBody = append(cleanedBody, "****")
		} else {
			cleanedBody = append(cleanedBody, word)
		}
	}
	return strings.Join(cleanedBody, " "), nil
}
