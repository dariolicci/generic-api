package repository

import (
	"context"
)

// Generico è l'interfaccia che definisce le operazioni CRUD per una risorsa.
// Questa interfaccia è agnostica al database (non menziona MongoDB, SQL, ecc.).
type Generico interface {
	Create(ctx context.Context, resource string, data map[string]interface{}) (string, error)
	Read(ctx context.Context, resource string, id string) (map[string]interface{}, error)
	ReadAll(ctx context.Context, resource string) ([]map[string]interface{}, error)
	Update(ctx context.Context, resource string, id string, data map[string]interface{}) error
	Delete(ctx context.Context, resource string, id string) error
}
