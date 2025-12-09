# --- FASE 1: BUILD (Compilazione) ---
FROM golang:1.23-alpine AS builder

# Imposta la directory di lavoro all'interno del container
WORKDIR /app

# Copia i file del modulo (go.mod e go.sum) e scarica le dipendenze.
# Questo ottimizza la cache di Docker.
COPY go.mod .
COPY go.sum .
RUN go mod download

# Copia il codice sorgente del progetto
COPY src/ ./src/

# Compila l'applicazione Go.
# Flags: -o specifica il nome dell'output (api-server), -ldflags "-s -w" rimuove simboli di debug (riduce la dimensione).
RUN go build -o generic-api-server ./src

# --- FASE 2: RUN (Esecuzione) ---
# Usa un'immagine minimalista e sicura per il runtime (solo il binario compilato)
FROM alpine:latest

# Crea una cartella per l'applicazione
WORKDIR /root/

# Copia il binario compilato dalla fase di build
COPY --from=builder /app/generic-api-server .

# Espone la porta su cui gira il server Go (8080 nel codice main.go)
EXPOSE 8080

# Comando per avviare l'applicazione
CMD ["./generic-api-server"]