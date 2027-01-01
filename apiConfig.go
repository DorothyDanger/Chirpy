package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"slices"
	"sync/atomic"
	"time"

	"github.com/DorothyDanger/Chirpy/internal/auth"
	"github.com/DorothyDanger/Chirpy/internal/database"
	"github.com/google/uuid"
)

type User struct {
	ID             uuid.UUID `json:"id"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
	Email          string    `json:"email"`
	HashedPassword string    `json:"hashed_password"`
	IsChirpyRed    bool      `json:"is_chirpy_red"`
}

type Chirp struct {
	ID        uuid.UUID `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Body      string    `json:"body"`
	UserID    uuid.UUID `json:"user_id"`
}

type apiConfig struct {
	fileserverHits atomic.Int32
	db             *database.Queries
	secretToken    string
	polkaAPI       string
}

func (cfg *apiConfig) middlewareMetricsInc(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cfg.fileserverHits.Add(1)
		next.ServeHTTP(w, r)
	})
}

func (cfg *apiConfig) HandlerMetrics(w http.ResponseWriter, req *http.Request) {
	w.Header().Add("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(fmt.Sprintf("<html><body><h1>Welcome, Chirpy Admin</h1><p>Chirpy has been visited %d times!</p></body></html>", cfg.fileserverHits.Load())))
}

func (cfg *apiConfig) HandlerReset(w http.ResponseWriter, req *http.Request) {
	platform := os.Getenv("PLATFORM")
	if platform != "dev" {
		RespondWithError(w, 403, "Forbidden")
	}
	err := cfg.db.ResetUsers(req.Context())
	if err != nil {
		RespondWithError(w, 500, fmt.Sprintf("Error resetting users: %s", err))
	}
}

func (cfg *apiConfig) HandlerValidate(w http.ResponseWriter, req *http.Request) {
	// Expect JSON of {"body": "text here"}
	// If body is >140 characters then respond with JSON {"error": "Chirp is too long"} and code 400
	// If a different error JSON {"error": "Something went wrong"} and code 400
	// Otherwise JSON {"valid": true} and code 200

	type parameters struct {
		Body string `json:"body"`
	}

	decoder := json.NewDecoder(req.Body)
	params := parameters{}
	err := decoder.Decode(&params)
	if err != nil {
		RespondWithError(w, 500, fmt.Sprintf("Error decoding parameters: %s", err))
		return
	}
	if len(params.Body) > 140 {
		RespondWithError(w, 400, fmt.Sprintf("Chirp is too long"))
		return
	}

	// For lesson 4 in JSON: Replace "profane" words with ****
	// The words are:
	// kerfuffle
	// sharbert
	// fornax
	// instead of the valid boolean, return the cleaned string in a JSON response.

	cleanedBody := ProfaneReplacement(params.Body)
	type returnBody struct {
		CleanedBody string `json:"cleaned_body"`
	}
	resp := returnBody{
		CleanedBody: cleanedBody,
	}

	RespondWithJSON(w, 200, resp)
}

func (cfg *apiConfig) HandlerCreateUser(w http.ResponseWriter, req *http.Request) {
	type parameters struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}

	decoder := json.NewDecoder(req.Body)
	params := parameters{}
	err := decoder.Decode(&params)
	if err != nil {
		RespondWithError(w, 500, fmt.Sprintf("Error decoding parameters: %s", err))
		return
	}
	hashedPassword, err := auth.HashPassword(params.Password)
	if err != nil {
		RespondWithError(w, 500, fmt.Sprintf("Error hashing password: %s", err))
		return
	}
	userParams := database.CreateUserParams{
		Email:          params.Email,
		HashedPassword: hashedPassword,
	}

	user, err := cfg.db.CreateUser(req.Context(), userParams)
	if err != nil {
		RespondWithError(w, 500, fmt.Sprintf("Error creating user: %s", err))
		return
	}

	RespondWithJSON(w, 201,
		User{ID: user.ID,
			CreatedAt:      user.CreatedAt,
			UpdatedAt:      user.UpdatedAt,
			Email:          user.Email,
			HashedPassword: hashedPassword,
			IsChirpyRed:    user.IsChirpyRed,
		})
}

func (cfg *apiConfig) HandlerCreateChirp(w http.ResponseWriter, req *http.Request) {
	type parameters struct {
		Body string    `json:"body"`
		ID   uuid.UUID `json:"user_id"`
	}

	bearerToken, err := auth.GetBearerToken(req.Header)
	if err != nil {
		RespondWithError(w, 401, err.Error())
		return
	}
	userID, err := auth.ValidateJWT(bearerToken, cfg.secretToken)
	if err != nil {
		RespondWithError(w, 401, fmt.Sprintf("Unauthorized"))
		return
	}

	decoder := json.NewDecoder(req.Body)
	params := parameters{}
	err = decoder.Decode(&params)
	if err != nil {
		RespondWithError(w, 500, fmt.Sprintf("Error decoding parameters: %s", err))
		return
	}
	// Validation start
	if len(params.Body) > 140 {
		RespondWithError(w, 400, fmt.Sprintf("Chirp is too long"))
		return
	}

	cleanedBody := ProfaneReplacement(params.Body)
	type returnBody struct {
		CleanedBody string `json:"cleaned_body"`
	}
	resp := returnBody{
		CleanedBody: cleanedBody,
	}
	// Validation End

	// Validated so create Chirp to add to database
	chirpParams := database.CreateChirpParams{
		UserID: userID,
		Body:   resp.CleanedBody,
	}

	chirp, err := cfg.db.CreateChirp(req.Context(), chirpParams)
	if err != nil {
		RespondWithError(w, 500, fmt.Sprintf("Error creating chirp: %s", err))
		return
	}

	//map to custom Chirp struct for JSON tags
	var finalChirp Chirp
	finalChirp = Chirp{
		ID:        chirp.ID,
		CreatedAt: chirp.CreatedAt,
		UpdatedAt: chirp.UpdatedAt,
		Body:      chirp.Body,
		UserID:    chirp.UserID,
	}
	RespondWithJSON(w, 201, finalChirp)
}

func (cfg *apiConfig) HandlerGetAllChirps(w http.ResponseWriter, req *http.Request) {

	var chirps []database.Chirp
	var err error

	authorIDString := req.URL.Query().Get("author_id")

	if authorIDString != "" {
		authorID, err := uuid.Parse(authorIDString)
		if err != nil {
			RespondWithError(w, 400, fmt.Sprintf("Invalid author_id: %s", err))
			return
		}

		chirps, err = cfg.db.GetChirpsByAuthor(req.Context(), authorID)
		if err != nil {
			RespondWithError(w, 500, fmt.Sprintf("Error getting chirps: %s", err))
			return
		}
	} else {

		chirps, err = cfg.db.GetAllChirps(req.Context())
		if err != nil {
			RespondWithError(w, 500, fmt.Sprintf("Error getting chirps: %s", err))
			return
		}
	}
	var finalChirps []Chirp
	var chirp Chirp

	for _, c := range chirps {
		chirp = Chirp{
			ID:        c.ID,
			CreatedAt: c.CreatedAt,
			UpdatedAt: c.UpdatedAt,
			Body:      c.Body,
			UserID:    c.UserID,
		}
		finalChirps = append(finalChirps, chirp)
	}

	sort := req.URL.Query().Get("sort")

	if sort == "desc" {
		slices.Reverse(finalChirps)
	}
	RespondWithJSON(w, 200, finalChirps)
}

func (cfg *apiConfig) HandlerGetChirp(w http.ResponseWriter, req *http.Request) {

	chirp, err := cfg.db.GetChirp(req.Context(), uuid.MustParse(req.PathValue("chirpID")))
	if err != nil {
		RespondWithError(w, 404, fmt.Sprintf("Error getting chirp: %s", err))
		return
	}

	var finalChirp Chirp
	finalChirp = Chirp{
		ID:        chirp.ID,
		CreatedAt: chirp.CreatedAt,
		UpdatedAt: chirp.UpdatedAt,
		Body:      chirp.Body,
		UserID:    chirp.UserID,
	}

	RespondWithJSON(w, 200, finalChirp)
}

// Allow user to login.
// Endpoint will be used to give the user a token to make authenticated requests
func (cfg *apiConfig) HandlerLogin(w http.ResponseWriter, req *http.Request) {
	/*
		Accepts json body in the form
		{
			"password": "xasxa",
			"email": "dasdasda",
		}
	*/
	type parameters struct {
		Password         string `json:"password"`
		Email            string `json:"email"`
		ExpiresInSeconds int    `json:"expires_in_seconds"`
	}

	type userNoPassword struct {
		ID           uuid.UUID `json:"id"`
		CreatedAt    time.Time `json:"created_at"`
		UpdatedAt    time.Time `json:"updated_at"`
		Email        string    `json:"email"`
		Token        string    `json:"token"`
		RefreshToken string    `json:"refresh_token"`
		IsChirpyRed  bool      `json:"is_chirpy_red"`
	}

	//Fetch user from email and compare passwords.
	// 401 unauth if comparison fails
	// 200 OK if comparison succeeds and a cody of the user without the password

	decoder := json.NewDecoder(req.Body)
	params := parameters{}
	err := decoder.Decode(&params)
	if err != nil {
		RespondWithError(w, 500, fmt.Sprintf("Error decoding parameters: %s", err))
		return
	}

	var userData userNoPassword
	user, err := cfg.db.FetchUserByEmail(req.Context(), params.Email)
	if err != nil {
		RespondWithError(w, 500, fmt.Sprintf("User %s not found: %s", params.Email, err))
		return
	}

	jwt, err := auth.MakeJWT(user.ID, cfg.secretToken, time.Duration(3600)*time.Second)
	if err != nil {
		RespondWithError(w, 500, fmt.Sprintf("Unable to make JWT: %s", err))
	}
	refresh := auth.MakeRefreshToken()

	var tokenParams database.CreateTokenParams
	tokenParams = database.CreateTokenParams{
		Token:     refresh,
		UserID:    user.ID,
		ExpiresAt: time.Now().Add(time.Duration(1440) * time.Hour),
		RevokedAt: sql.NullTime{},
	}

	_, err = cfg.db.CreateToken(req.Context(), tokenParams)
	if err != nil {
		RespondWithError(w, 500, fmt.Sprintf("Unable to create refresh token: %s", err))
		return
	}
	userData = userNoPassword{
		ID:           user.ID,
		CreatedAt:    user.CreatedAt,
		UpdatedAt:    user.UpdatedAt,
		Email:        user.Email,
		Token:        jwt,
		RefreshToken: refresh,
		IsChirpyRed:  user.IsChirpyRed,
	}

	ok, err := auth.CheckPasswordHash(params.Password, user.HashedPassword)
	if err != nil {
		RespondWithError(w, 500, fmt.Sprintf("Error comparing passwords: %s", err))
		return
	}
	if !ok {
		RespondWithError(w, 401, fmt.Sprint("Unauthorized"))
		return
	}
	RespondWithJSON(w, 200, userData)
}

func (cfg *apiConfig) HandlerRefresh(w http.ResponseWriter, req *http.Request) {
	// Creates and responds with a new access token for the user if their refresh token exists in the database
	type response struct {
		Token string `json:"token"`
	}

	// Get refresh token from header
	bearerToken, err := auth.GetBearerToken(req.Header)
	if err != nil {
		RespondWithError(w, 401, err.Error())
		return
	}
	// Get UserID from database if refresh token exists, otherwise 401 error
	userData, err := cfg.db.GetUserFromRefreshToken(req.Context(), bearerToken)
	if err != nil {
		RespondWithError(w, 401, err.Error())
		return
	}
	// This could have probably be done in SQL
	if userData.ExpiresAt.Compare(time.Now()) == -1 {
		RespondWithError(w, 401, fmt.Sprintf("Refresh token expired"))
		return
	}
	// This could have probably be done in SQL
	if userData.RevokedAt.Valid {
		RespondWithError(w, 401, fmt.Sprintf("Refresh token expired"))
		return
	}

	// Generate new JWT with 1 hour
	jwt, err := auth.MakeJWT(userData.UserID, cfg.secretToken, time.Duration(3600)*time.Second)
	if err != nil {
		RespondWithError(w, 500, fmt.Sprintf("Unable to make JWT: %s", err))
		return
	}
	// respond with 200 and jwt in body
	RespondWithJSON(w, 200, response{Token: jwt})
}

func (cfg *apiConfig) HandlerRevoke(w http.ResponseWriter, req *http.Request) {

	// Checks database for refresh token. If it has expired, revoke access by updating "revoked_at" to the current timestamp.
	// Respond with 204 upon success

	// Get refresh token from header
	bearerToken, err := auth.GetBearerToken(req.Header)
	if err != nil {
		RespondWithError(w, 401, err.Error())
		return
	}

	err = cfg.db.RevokeAccessFromRefreshToken(req.Context(), bearerToken)
	if err != nil {
		RespondWithError(w, 401, err.Error())
		return
	}
	w.WriteHeader(204)
}

func (cfg *apiConfig) HandlerUpdateUserEmailAndPassword(w http.ResponseWriter, req *http.Request) {
	// Verify user using JWT -> update email and password from request body
	// Hash password then update password
	// Respond with 200 and the newly updated User resource
	// if access token is missing or malfromed, 401

	type parameters struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	// handle JWT validation
	bearerToken, err := auth.GetBearerToken(req.Header)
	if err != nil {
		RespondWithError(w, 401, err.Error())
		return
	}
	userID, err := auth.ValidateJWT(bearerToken, cfg.secretToken)
	if err != nil {
		RespondWithError(w, 401, fmt.Sprintf("Unauthorized"))
		return
	}
	// handle getting params
	decoder := json.NewDecoder(req.Body)
	params := parameters{}
	err = decoder.Decode(&params)
	if err != nil {
		RespondWithError(w, 500, fmt.Sprintf("Error decoding parameters: %s", err))
		return
	}

	hashedPassword, err := auth.HashPassword(params.Password)
	if err != nil {
		RespondWithError(w, 500, fmt.Sprintf("Error hashing password: %s", err))
		return
	}

	// Update in database
	err = cfg.db.UpdateUserEmailAndPassword(req.Context(), database.UpdateUserEmailAndPasswordParams{Email: params.Email, HashedPassword: hashedPassword, ID: userID})
	if err != nil {
		RespondWithError(w, 500, fmt.Sprintf("Error updating user: %s", err))
		return
	}

	// Respond with new User data without password
	user, err := cfg.db.FetchUserByEmail(req.Context(), params.Email)
	if err != nil {
		RespondWithError(w, 500, fmt.Sprintf("Error fetching user data: %s", err))
		return
	}
	type userNoPassword struct {
		ID          uuid.UUID `json:"id"`
		CreatedAt   time.Time `json:"created_at"`
		UpdatedAt   time.Time `json:"updated_at"`
		Email       string    `json:"email"`
		IsChirpyRed bool      `json:"is_chirpy_red"`
	}

	userData := userNoPassword{
		ID:          user.ID,
		CreatedAt:   user.CreatedAt,
		UpdatedAt:   user.UpdatedAt,
		Email:       user.Email,
		IsChirpyRed: user.IsChirpyRed,
	}
	RespondWithJSON(w, 200, userData)
}

func (cfg *apiConfig) HandlerDeleteChirp(w http.ResponseWriter, req *http.Request) {
	// Authenticate user - 403 if not authenticated
	// Confirm user is author of chirp - 403 if not author
	// Delete chirp 203 if found 203 - 404 if not found

	// handle JWT validation
	bearerToken, err := auth.GetBearerToken(req.Header)
	if err != nil {
		RespondWithError(w, 401, err.Error())
		return
	}
	userID, err := auth.ValidateJWT(bearerToken, cfg.secretToken)
	if err != nil {
		RespondWithError(w, 403, fmt.Sprintf("Unauthorized"))
		return
	}

	chirpID, err := uuid.Parse(req.PathValue("chirpID"))
	if err != nil {
		RespondWithError(w, 403, fmt.Sprint("no chirpID: %s", err))
		return
	}

	ok, err := cfg.db.ValidateChirpAuthor(req.Context(), database.ValidateChirpAuthorParams{ID: chirpID, UserID: userID})
	if err != nil {
		RespondWithError(w, 403, fmt.Sprintf("Error validating authorship: %s", err))
		return
	}
	if !ok {
		RespondWithError(w, 403, fmt.Sprintf("Error validating authorship: %s", err))
		return
	}

	err = cfg.db.DeleteChirpFromID(req.Context(), chirpID)
	if err != nil {
		RespondWithError(w, 404, fmt.Sprintf("Chirp not found: %s", err))
		return
	}
	w.WriteHeader(204)
}

func (cfg *apiConfig) HandlerPolkaWebHook(w http.ResponseWriter, req *http.Request) {
	type parameters struct {
		Event string `json:"event`
		Data  struct {
			UserID uuid.UUID `json:"user_id"`
		} `json:"data"`
	}

	apiKey, err := auth.GetAPIKey(req.Header)
	if err != nil {
		RespondWithError(w, 401, fmt.Sprintf("Error fetching API key: %s", err))
		return
	}
	if apiKey != cfg.polkaAPI {
		RespondWithError(w, 401, fmt.Sprintf("Invalid API key: %s", err))
		return
	}
	decoder := json.NewDecoder(req.Body)
	params := parameters{}
	err = decoder.Decode(&params)
	if err != nil {
		RespondWithError(w, 500, fmt.Sprintf("Error decoding parameters: %s", err))
		return
	}
	if params.Event != "user.upgraded" {
		w.WriteHeader(204)
		return
	}

	err = cfg.db.UpdateUserRed(req.Context(), params.Data.UserID)
	if err != nil {
		RespondWithError(w, 404, fmt.Sprintf("Error finding user: %s", err))
		return
	}
	w.WriteHeader(204)
}
