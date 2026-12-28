package main

import (
	"database/sql"
	"log"
	"net/http"
	"os"

	"github.com/DorothyDanger/Chirpy/internal/database"
	"github.com/joho/godotenv"
	_ "github.com/lib/pq"
)

func main() {
	godotenv.Load()
	secret := os.Getenv("SECRET")
	polkaAPI := os.Getenv("POLKAKEY")
	dbURL := os.Getenv("DB_URL")
	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		log.Fatal(err)
	}
	dbQueries := database.New(db)
	var apiCfg apiConfig
	apiCfg = apiConfig{
		db:          dbQueries,
		secretToken: secret,
		polkaAPI:    polkaAPI,
	}

	serveMux := http.NewServeMux()
	serverStruct := http.Server{
		Addr:    ":8080",
		Handler: serveMux,
	}

	//serveMux.Handle("/app/", http.StripPrefix("/app", http.FileServer(http.Dir("."))))
	serveMux.Handle("/app/", apiCfg.middlewareMetricsInc(http.StripPrefix("/app", http.FileServer(http.Dir(".")))))

	serveMux.HandleFunc("GET /api/healthz", handlerReadiness)
	serveMux.HandleFunc("GET /admin/metrics", apiCfg.HandlerMetrics)
	serveMux.HandleFunc("POST /admin/reset", apiCfg.HandlerReset)
	//serveMux.HandleFunc("POST /api/validate_chirp", apiCfg.HandlerValidate)
	serveMux.HandleFunc("POST /api/users", apiCfg.HandlerCreateUser)
	serveMux.HandleFunc("POST /api/chirps", apiCfg.HandlerCreateChirp)
	//serveMux.HandleFunc("POST /admin/reset", apiCfg.HandlerDeleteAllUsers)
	serveMux.HandleFunc("GET /api/chirps", apiCfg.HandlerGetAllChirps)
	serveMux.HandleFunc("GET /api/chirps/{chirpID}", apiCfg.HandlerGetChirp)
	serveMux.HandleFunc("POST /api/login", apiCfg.HandlerLogin)
	serveMux.HandleFunc("POST /api/refresh", apiCfg.HandlerRefresh)
	serveMux.HandleFunc("POST /api/revoke", apiCfg.HandlerRevoke)
	serveMux.HandleFunc("PUT /api/users", apiCfg.HandlerUpdateUserEmailAndPassword)
	serveMux.HandleFunc("DELETE /api/chirps/{chirpID}", apiCfg.HandlerDeleteChirp)
	serveMux.HandleFunc("POST /api/polka/webhooks", apiCfg.HandlerPolkaWebHook)
	log.Fatal(serverStruct.ListenAndServe())
}
