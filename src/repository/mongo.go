package repository

import (
	"context"
	"fmt"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

// MongoRepository implementa l'interfaccia Generico.
type MongoRepository struct {
	Client       *mongo.Client
	DatabaseName string
}

// NewMongoRepository crea una nuova istanza del repository MongoDB.
func NewMongoRepository(client *mongo.Client, dbName string) *MongoRepository {
	return &MongoRepository{
		Client:       client,
		DatabaseName: dbName,
	}
}

// getCollection restituisce la collection (che è il nostro 'resource' dinamico).
func (r *MongoRepository) getCollection(resource string) *mongo.Collection {
	return r.Client.Database(r.DatabaseName).Collection(resource)
}

// --- Implementazione delle Operazioni Generiche CRUD ---

func (r *MongoRepository) Create(ctx context.Context, resource string, data map[string]interface{}) (string, error) {
	coll := r.getCollection(resource)

	delete(data, "id")

	result, err := coll.InsertOne(ctx, data)
	if err != nil {
		return "", fmt.Errorf("errore MongoDB Create: %w", err)
	}

	return result.InsertedID.(primitive.ObjectID).Hex(), nil
}

func (r *MongoRepository) Read(ctx context.Context, resource string, id string) (map[string]interface{}, error) {
	coll := r.getCollection(resource)

	// Controlla se l'ID è un ObjectID valido, altrimenti potrebbe non essere mai trovato.
	objID, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		// Se l'ID non è un ObjectID valido, assumiamo che non esista.
		// Questo previene un errore di conversione e ritorna una risorsa non trovata.
		return nil, nil
	}

	var result map[string]interface{}
	filter := bson.M{"_id": objID}

	err = coll.FindOne(ctx, filter).Decode(&result)
	if err == mongo.ErrNoDocuments {
		return nil, nil // Nessun documento trovato
	}
	if err != nil {
		return nil, fmt.Errorf("errore MongoDB Read: %w", err)
	}

	result["id"] = result["_id"].(primitive.ObjectID).Hex()
	delete(result, "_id")

	return result, nil
}

func (r *MongoRepository) ReadAll(ctx context.Context, resource string) ([]map[string]interface{}, error) {
	coll := r.getCollection(resource)

	cursor, err := coll.Find(ctx, bson.M{})
	if err != nil {
		return nil, fmt.Errorf("errore MongoDB ReadAll: %w", err)
	}
	defer cursor.Close(ctx)

	var results []map[string]interface{}
	for cursor.Next(ctx) {
		var doc map[string]interface{}
		if err = cursor.Decode(&doc); err != nil {
			return nil, fmt.Errorf("errore decoding documento: %w", err)
		}

		// Gestisce _id se è un ObjectID
		if oid, ok := doc["_id"].(primitive.ObjectID); ok {
			doc["id"] = oid.Hex()
			delete(doc, "_id")
		} else {
			// Se _id non è un ObjectID (es. è stato inserito manualmente come stringa), lo si ignora o gestisce diversamente
		}

		results = append(results, doc)
	}

	return results, nil
}

func (r *MongoRepository) Update(ctx context.Context, resource string, id string, data map[string]interface{}) error {
	coll := r.getCollection(resource)
	objID, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		return fmt.Errorf("ID non valido: %s", id)
	}

	delete(data, "id")

	// Utilizziamo $set per aggiornare solo i campi forniti
	update := bson.D{{Key: "$set", Value: data}}
	filter := bson.M{"_id": objID}

	result, err := coll.UpdateOne(ctx, filter, update)
	if err != nil {
		return fmt.Errorf("errore MongoDB Update: %w", err)
	}
	if result.MatchedCount == 0 {
		return fmt.Errorf("risorsa con ID %s non trovata per l'aggiornamento", id)
	}

	return nil
}

func (r *MongoRepository) Delete(ctx context.Context, resource string, id string) error {
	coll := r.getCollection(resource)
	objID, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		return fmt.Errorf("ID non valido: %s", id)
	}

	filter := bson.M{"_id": objID}
	result, err := coll.DeleteOne(ctx, filter)
	if err != nil {
		return fmt.Errorf("errore MongoDB Delete: %w", err)
	}
	if result.DeletedCount == 0 {
		return fmt.Errorf("risorsa con ID %s non trovata per l'eliminazione", id)
	}

	return nil
}
