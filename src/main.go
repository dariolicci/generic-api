package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"generic-api/src/repository"

	"github.com/golang-jwt/jwt/v5"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// --- Variabili Globali/Configurazione ---
const (
	JWTKey       = "la_tua_chiave_segreta_fortissima"
	MongoURI     = "mongodb://mongodb_generic_api:27017" // Assicurati che il tuo Mongo sia in esecuzione
	DatabaseName = "genericapidb"
)

// --- 1. Strutture Dati JWT ---
type Claims struct {
	Username string `json:"username"`
	jwt.RegisteredClaims
}

// --- 2. Struttura del Server per Dependency Injection ---
type GenericServer struct {
	Repo repository.Generico // L'interfaccia!
}

// --- 3. Middleware di Autenticazione JWT ---

func jwtMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")
		if authHeader == "" || !strings.HasPrefix(authHeader, "Bearer ") {
			http.Error(w, "Token JWT mancante o malformato", http.StatusUnauthorized)
			return
		}

		tokenString := strings.TrimPrefix(authHeader, "Bearer ")
		claims := &Claims{}

		token, err := jwt.ParseWithClaims(tokenString, claims, func(token *jwt.Token) (interface{}, error) {
			return []byte(JWTKey), nil
		})

		if err != nil || !token.Valid {
			log.Printf("Errore JWT: %v", err)
			http.Error(w, "Token JWT invalido o scaduto", http.StatusUnauthorized)
			return
		}

		next.ServeHTTP(w, r)
	}
}

// --- 4. Handler Generico con Dependency Injection ---

func (s *GenericServer) genericAPIHandler(w http.ResponseWriter, r *http.Request) {
	// Imposta un timeout per le operazioni del database
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	pathParts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")

	if len(pathParts) < 1 {
		http.Error(w, "Path API non valido. Formato atteso: /api/v1/{risorsa}[/{id}]", http.StatusBadRequest)
		return
	}

	resource := pathParts[0]
	var resourceID string
	if len(pathParts) > 1 {
		resourceID = pathParts[1]
	}

	w.Header().Set("Content-Type", "application/json")

	switch r.Method {
	case "GET":
		s.handleGet(ctx, w, resource, resourceID)
	case "POST":
		s.handlePost(ctx, w, r, resource)
	case "PUT":
		s.handlePut(ctx, w, r, resource, resourceID)
	case "DELETE":
		s.handleDelete(ctx, w, resource, resourceID)
	default:
		http.Error(w, "Metodo non supportato", http.StatusMethodNotAllowed)
	}
}

// --- Funzioni che chiamano il Repository (Logica CRUD) ---

func (s *GenericServer) handleGet(ctx context.Context, w http.ResponseWriter, resource string, id string) {
	if id != "" {
		data, err := s.Repo.Read(ctx, resource, id)
		if err != nil {
			log.Printf("Errore Read: %v", err)
			http.Error(w, "Errore interno nella lettura", http.StatusInternalServerError)
			return
		}
		if data == nil {
			http.Error(w, fmt.Sprintf("Risorsa %s con ID %s non trovata", resource, id), http.StatusNotFound)
			return
		}
		json.NewEncoder(w).Encode(data)
		return
	}

	list, err := s.Repo.ReadAll(ctx, resource)
	if err != nil {
		log.Printf("Errore ReadAll: %v", err)
		http.Error(w, "Errore interno nella lettura della lista", http.StatusInternalServerError)
		return
	}
	json.NewEncoder(w).Encode(list)
}

func (s *GenericServer) handlePost(ctx context.Context, w http.ResponseWriter, r *http.Request, resource string) {
	var payload map[string]interface{}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		http.Error(w, "Payload JSON invalido", http.StatusBadRequest)
		return
	}

	newID, err := s.Repo.Create(ctx, resource, payload)
	if err != nil {
		log.Printf("Errore Create: %v", err)
		http.Error(w, fmt.Sprintf("Errore di salvataggio: %v", err), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]string{"message": "Risorsa creata con successo", "id": newID})
}

func (s *GenericServer) handlePut(ctx context.Context, w http.ResponseWriter, r *http.Request, resource string, id string) {
	if id == "" {
		http.Error(w, "ID risorsa mancante", http.StatusBadRequest)
		return
	}

	var payload map[string]interface{}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		http.Error(w, "Payload JSON invalido", http.StatusBadRequest)
		return
	}

	err := s.Repo.Update(ctx, resource, id, payload)
	if err != nil {
		if strings.Contains(err.Error(), "non trovata") || strings.Contains(err.Error(), "ID non valido") {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		log.Printf("Errore Update: %v", err)
		http.Error(w, fmt.Sprintf("Errore di aggiornamento: %v", err), http.StatusInternalServerError)
		return
	}

	json.NewEncoder(w).Encode(map[string]string{"message": "Risorsa aggiornata con successo"})
}

func (s *GenericServer) handleDelete(ctx context.Context, w http.ResponseWriter, resource string, id string) {
	if id == "" {
		http.Error(w, "ID risorsa mancante", http.StatusBadRequest)
		return
	}

	err := s.Repo.Delete(ctx, resource, id)
	if err != nil {
		if strings.Contains(err.Error(), "non trovata") || strings.Contains(err.Error(), "ID non valido") {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		log.Printf("Errore Delete: %v", err)
		http.Error(w, fmt.Sprintf("Errore di eliminazione: %v", err), http.StatusInternalServerError)
		return
	}

	json.NewEncoder(w).Encode(map[string]string{"message": fmt.Sprintf("Risorsa %s con ID %s eliminata", resource, id)})
}

// Funzione di Login (Genera un Token JWT)
func loginHandler(w http.ResponseWriter, r *http.Request) {
	expirationTime := time.Now().Add(24 * time.Hour) // Token valido per 24 ore
	claims := &Claims{
		Username: "testuser",
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(expirationTime),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString([]byte(JWTKey))

	if err != nil {
		http.Error(w, "Errore nella creazione del token", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"token": tokenString})
}

// --- 5. Funzione Main (Connessione e Iniezione delle Dipendenze) ---

func main() {
	// 1. Connessione a MongoDB
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	client, err := mongo.Connect(ctx, options.Client().ApplyURI(MongoURI))
	if err != nil {
		log.Fatalf("Errore connessione a MongoDB: %v", err)
	}
	defer func() {
		if err = client.Disconnect(context.Background()); err != nil {
			log.Fatal(err)
		}
	}()

	if err = client.Ping(ctx, nil); err != nil {
		log.Fatalf("Impossibile fare il ping a MongoDB. Assicurati che sia in esecuzione su %s. Errore: %v", MongoURI, err)
	}
	fmt.Println("Connesso a MongoDB con successo!")

	// 2. Inizializzazione del Repository Concreto
	repo := repository.NewMongoRepository(client, DatabaseName)

	// 3. Iniezione del Repository nel Server
	server := &GenericServer{
		Repo: repo,
	}

	// 4. Configurazione delle Rotte
	http.HandleFunc("/login", loginHandler)

	// Rotta protetta: /api/v1/*
	apiHandler := http.StripPrefix("/api/v1", http.HandlerFunc(server.genericAPIHandler))
	http.Handle("/api/v1/", jwtMiddleware(apiHandler.ServeHTTP))

	fmt.Println("Server in ascolto sulla porta :8080. Database:", DatabaseName)
	log.Fatal(http.ListenAndServe(":8080", nil))
}
