package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/joonmo-you/chirpy/internal/auth"
	"github.com/joonmo-you/chirpy/internal/database"
	"github.com/joonmo-you/chirpy/internal/utils"
)

func (cfg *apiConfig) registerRoutes(mux *http.ServeMux) {
	cfg.registerUserRoutes(mux)
	cfg.registerChirpRoutes(mux)
}

func (cfg *apiConfig) registerUserRoutes(mux *http.ServeMux) {
	type parameters struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	type User struct {
		ID           uuid.UUID `json:"id"`
		CreatedAt    time.Time `json:"created_at"`
		UpdatedAt    time.Time `json:"updated_at"`
		Email        string    `json:"email"`
		Token        string    `json:"token"`
		RefreshToken string    `json:"refresh_token"`
	}

	mux.HandleFunc("POST /api/login", func(w http.ResponseWriter, r *http.Request) {
		params := parameters{}
		decoder := json.NewDecoder(r.Body)
		err := decoder.Decode(&params)
		if err != nil {
			respondWithError(w, http.StatusBadRequest, "Couldn't decode parameters", err)
			return
		}
		user, err := cfg.db.GetUser(r.Context(), params.Email)
		if err != nil {
			respondWithError(w, http.StatusUnauthorized, "Incorrect email or password", err)
			return
		}
		if match, err := auth.CheckPasswordHash(params.Password, user.HashedPassword); !match || (err != nil) {
			respondWithError(w, http.StatusUnauthorized, "Incorrect email or password", err)
			return
		}
		accessToken, err := auth.MakeJWT(user.ID, cfg.jwtSecret, time.Hour)
		if err != nil {
			respondWithError(w, http.StatusInternalServerError, "Couldn't create access JWT", err)
			return
		}
		refreshToken := auth.MakeRefreshToken()
		_, err = cfg.db.CreateRefreshToken(r.Context(), database.CreateRefreshTokenParams{
			Token:     refreshToken,
			UserID:    user.ID,
			ExpiresAt: time.Now().UTC().Add(time.Duration(time.Hour * 24 * 60)),
		})
		if err != nil {
			respondWithError(w, http.StatusInternalServerError, "Couldn't save refresh token", err)
			return
		}
		respondWithJSON(w, http.StatusOK, User{
			ID:           user.ID,
			CreatedAt:    user.CreatedAt,
			UpdatedAt:    user.UpdatedAt,
			Email:        user.Email,
			Token:        accessToken,
			RefreshToken: refreshToken,
		})
	})

	mux.HandleFunc("POST /api/refresh", func(w http.ResponseWriter, r *http.Request) {
		type Payload struct {
			Token string `json:"token"`
		}

		refreshToken, err := auth.GetBearerToken(r.Header)
		if err != nil {
			respondWithError(w, http.StatusBadRequest, "Couldn't find token", err)
			return
		}

		user, err := cfg.db.GetUserFromRefreshToken(r.Context(), refreshToken)
		if err != nil {
			respondWithError(w, http.StatusUnauthorized, "Couldn't get user for refresh token", err)
			return
		}

		accessToken, err := auth.MakeJWT(user.ID, cfg.jwtSecret, time.Hour)
		if err != nil {
			respondWithError(w, http.StatusInternalServerError, "Couldn't create access JWT", err)
			return
		}

		respondWithJSON(w, http.StatusOK, Payload{Token: accessToken})
	})

	mux.HandleFunc("POST /api/revoke", func(w http.ResponseWriter, r *http.Request) {
		token, err := auth.GetBearerToken(r.Header)
		if err != nil {
			respondWithError(w, http.StatusBadRequest, "Couldn't find token", err)
			return
		}

		err = cfg.db.RevokeRefreshToken(r.Context(), token)
		if err != nil {
			respondWithError(w, http.StatusInternalServerError, "Couldn't revoke session", err)
			return
		}

		respondWithJSON(w, http.StatusNoContent, nil)
	})

	mux.HandleFunc("POST /api/users", func(w http.ResponseWriter, r *http.Request) {
		params := parameters{}
		decoder := json.NewDecoder(r.Body)
		err := decoder.Decode(&params)
		if err != nil {
			respondWithError(w, http.StatusBadRequest, "Couldn't decode parameters", err)
			return
		}
		hashedPassword, err := auth.HashPassword(params.Password)
		if err != nil {
			respondWithError(w, http.StatusInternalServerError, "Couldn't create user", err)
			return
		}
		user, err := cfg.db.CreateUser(r.Context(), database.CreateUserParams{
			Email:          params.Email,
			HashedPassword: hashedPassword,
		})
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

	mux.HandleFunc("PUT /api/users", func(w http.ResponseWriter, r *http.Request) {
		token, err := auth.GetBearerToken(r.Header)
		if err != nil {
			respondWithError(w, http.StatusUnauthorized, "Couldn't find token", err)
			return

		}
		userID, err := auth.ValidateJWT(token, cfg.jwtSecret)
		if err != nil {
			respondWithError(w, http.StatusUnauthorized, "Couldn't validate token", err)
			return
		}

		params := parameters{}
		decoder := json.NewDecoder(r.Body)
		err = decoder.Decode(&params)
		if err != nil {
			respondWithError(w, http.StatusBadRequest, "Couldn't decode parameters", err)
			return
		}

		hashedPassword, err := auth.HashPassword(params.Password)
		if err != nil {
			respondWithError(w, http.StatusInternalServerError, "Couldn't hash password", err)
			return
		}

		user, err := cfg.db.UpdateUser(r.Context(), database.UpdateUserParams{
			Email:          params.Email,
			HashedPassword: hashedPassword,
			ID:             userID,
		})
		if err != nil {
			respondWithError(w, http.StatusInternalServerError, "Couldn't update user", err)
			return
		}

		respondWithJSON(w, http.StatusOK, User{
			ID:        user.ID,
			CreatedAt: user.CreatedAt,
			UpdatedAt: user.UpdatedAt,
			Email:     user.Email,
			Token:     token,
		})
	})
}

func (cfg *apiConfig) registerChirpRoutes(mux *http.ServeMux) {
	type Payload struct {
		ID        uuid.UUID `json:"id"`
		CreatedAt time.Time `json:"created_at"`
		UpdatedAt time.Time `json:"updated_at"`
		Body      string    `json:"body"`
		UserID    uuid.UUID `json:"user_id"`
	}

	mux.HandleFunc("GET /api/chirps", func(w http.ResponseWriter, r *http.Request) {
		chirps, err := cfg.db.GetChirps(r.Context())
		if err != nil {
			respondWithError(w, http.StatusInternalServerError, "Couldn't retrieve chirps", err)
			return
		}
		respondWithJSON(w, http.StatusOK, utils.Map(chirps, func(chirp database.Chirp) Payload {
			return Payload{
				ID:        chirp.ID,
				CreatedAt: chirp.CreatedAt,
				UpdatedAt: chirp.UpdatedAt,
				Body:      chirp.Body,
				UserID:    chirp.UserID,
			}
		}))
	})

	mux.HandleFunc("GET /api/chirps/{chirpID}", func(w http.ResponseWriter, r *http.Request) {
		chirpIDString := r.PathValue("chirpID")
		chirpID, err := uuid.Parse(chirpIDString)
		if err != nil {
			respondWithError(w, http.StatusBadRequest, "Invalid chirp ID", err)
			return
		}
		chirp, err := cfg.db.GetChirp(r.Context(), chirpID)
		if err != nil {
			respondWithError(w, http.StatusNotFound, "Couldn't get chirp", err)
			return
		}
		respondWithJSON(w, http.StatusOK, Payload{
			ID:        chirp.ID,
			CreatedAt: chirp.CreatedAt,
			UpdatedAt: chirp.UpdatedAt,
			Body:      chirp.Body,
			UserID:    chirp.UserID,
		})
	})

	mux.HandleFunc("POST /api/chirps", func(w http.ResponseWriter, r *http.Request) {
		type parameters struct {
			Body string `json:"body"`
		}

		token, err := auth.GetBearerToken(r.Header)
		if err != nil {
			respondWithError(w, http.StatusUnauthorized, "Couldn't find JWT", err)
			return
		}

		userId, err := auth.ValidateJWT(token, cfg.jwtSecret)
		if err != nil {
			respondWithError(w, http.StatusUnauthorized, "Couldn't validate JWT", err)
			return
		}

		params := parameters{}
		decoder := json.NewDecoder(r.Body)
		err = decoder.Decode(&params)
		if err != nil {
			respondWithError(w, http.StatusBadRequest, "Couldn't decode parameters", err)
			return
		}

		validatedChirp, err := validateChirp(params.Body)
		chirp, err := cfg.db.CreateChirp(r.Context(), database.CreateChirpParams{
			Body:   validatedChirp,
			UserID: userId,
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

	mux.HandleFunc("DELETE /api/chirps/{chirpID}", func(w http.ResponseWriter, r *http.Request) {
		token, err := auth.GetBearerToken(r.Header)
		if err != nil {
			respondWithError(w, http.StatusUnauthorized, "Couldn't find token", err)
			return

		}
		userID, err := auth.ValidateJWT(token, cfg.jwtSecret)
		if err != nil {
			respondWithError(w, http.StatusUnauthorized, "Couldn't validate token", err)
			return
		}

		chirpIDString := r.PathValue("chirpID")
		chirpID, err := uuid.Parse(chirpIDString)
		chirp, err := cfg.db.GetChirp(r.Context(), chirpID)
		if err != nil {
			respondWithError(w, http.StatusNotFound, "Invalid chirp ID", err)
			return
		}

		if userID != chirp.UserID {
			respondWithError(w, http.StatusForbidden, "Unathorized to delete chirp", err)
			return
		}

		err = cfg.db.DeleteChirp(r.Context(), chirpID)
		if err != nil {
			respondWithError(w, http.StatusInternalServerError, "Couldn't delete chirp", err)
			return
		}

		respondWithJSON(w, http.StatusNoContent, nil)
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
