package nosql

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"dbquickbrowser/internal/model"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

const (
	mongoFindMax    = 200
	mongoExportMax  = 10000
	mongoFindDef    = 50
	mongoCollMax    = 1000
	mongoDocMaxJSON = 1 << 20 // 1 MiB of JSON input per document/filter
)

// MongoDatabaseName is the database a MongoDB profile browses:
// the profile Database, or "admin" when empty.
func MongoDatabaseName(p model.Profile) string {
	if strings.TrimSpace(p.Database) == "" {
		return "admin"
	}
	return strings.TrimSpace(p.Database)
}

// mongoAuthSource: the profile database, or "admin" when the
// profile database is empty (the common Atlas/root-user setup).
func mongoAuthSource(p model.Profile) string {
	return MongoDatabaseName(p)
}

// mongoClientOptions builds driver options without a connection
// URI, so the password never sits in a string that an error could
// echo back. TLS only for TLSMode "required" (same rationale as
// Redis: no try-then-fall-back mode in the driver).
func mongoClientOptions(p model.Profile, secret string) (*options.ClientOptions, error) {
	host := strings.TrimSpace(p.Host)
	if host == "" {
		host = "127.0.0.1"
	}
	port := p.Port
	if port <= 0 {
		port = 27017
	}
	connectTimeout := time.Duration(p.ConnectTimeoutSec) * time.Second
	if connectTimeout <= 0 {
		connectTimeout = 5 * time.Second
	}
	opts := options.Client().
		SetHosts([]string{net.JoinHostPort(host, strconv.Itoa(port))}).
		SetAppName("db-quick-browser").
		SetConnectTimeout(connectTimeout).
		SetServerSelectionTimeout(connectTimeout).
		SetDirect(true)
	if p.Username != "" || secret != "" {
		opts.SetAuth(options.Credential{
			Username:   p.Username,
			Password:   secret,
			AuthSource: mongoAuthSource(p),
		})
	}
	switch strings.ToLower(strings.TrimSpace(p.TLSMode)) {
	case "", "preferred", "disable":
	case "required":
		tlsCfg := &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
		if strings.TrimSpace(p.TLSServerName) != "" {
			tlsCfg.ServerName = strings.TrimSpace(p.TLSServerName)
		}
		if strings.TrimSpace(p.TLSCAPath) != "" {
			pem, err := os.ReadFile(p.TLSCAPath)
			if err != nil {
				return nil, model.NewError("tls_ca_unreadable",
					"Could not read the TLS CA file", err.Error(), false)
			}
			pool := x509.NewCertPool()
			if !pool.AppendCertsFromPEM(pem) {
				return nil, model.NewError("tls_ca_invalid",
					"The TLS CA file does not contain a valid PEM certificate", p.TLSCAPath, false)
			}
			tlsCfg.RootCAs = pool
		}
		opts.SetTLSConfig(tlsCfg)
	default:
		return nil, model.NewError("invalid_profile",
			"Unknown TLS mode: "+p.TLSMode+" (use disable, preferred or required)", "", false)
	}
	return opts, nil
}

func mongoConnect(ctx context.Context, p model.Profile, secret string) (*mongo.Client, error) {
	opts, err := mongoClientOptions(p, secret)
	if err != nil {
		return nil, err
	}
	client, err := mongo.Connect(opts)
	if err != nil {
		return nil, err
	}
	if err := client.Ping(ctx, readpref.Primary()); err != nil {
		_ = client.Disconnect(context.Background())
		return nil, err
	}
	return client, nil
}

// MongoPing tests a MongoDB profile; returns the server version
// from buildInfo when available.
func MongoPing(ctx context.Context, p model.Profile, secret string) (string, error) {
	client, err := mongoConnect(ctx, p, secret)
	if err != nil {
		return "", err
	}
	defer client.Disconnect(context.Background())
	version := "MongoDB"
	var info bson.M
	if err := client.Database("admin").
		RunCommand(ctx, bson.D{{Key: "buildInfo", Value: 1}}).Decode(&info); err == nil {
		if v, ok := info["version"].(string); ok && v != "" {
			version = "MongoDB " + v
		}
	}
	return version, nil
}

func validateCollectionName(name string) error {
	if strings.TrimSpace(name) == "" {
		return model.NewError("validation", "Collection name is required", "", false)
	}
	if strings.ContainsRune(name, '\x00') {
		return model.NewError("validation", "Collection name is invalid", "", false)
	}
	return nil
}

// MongoListCollections lists collections with estimated counts.
func MongoListCollections(ctx context.Context, p model.Profile, secret string) ([]model.MongoCollectionInfo, error) {
	client, err := mongoConnect(ctx, p, secret)
	if err != nil {
		return nil, err
	}
	defer client.Disconnect(context.Background())
	db := client.Database(MongoDatabaseName(p))
	cursor, err := db.ListCollections(ctx, bson.D{})
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	collections := []model.MongoCollectionInfo{}
	for cursor.Next(ctx) {
		var entry struct {
			Name string `bson:"name"`
			Type string `bson:"type"`
		}
		if err := cursor.Decode(&entry); err != nil {
			return nil, err
		}
		info := model.MongoCollectionInfo{
			Name: entry.Name, Type: entry.Type, EstimatedDocs: -1,
		}
		if info.Type == "" {
			info.Type = "collection"
		}
		if n, err := db.Collection(entry.Name).EstimatedDocumentCount(ctx); err == nil {
			info.EstimatedDocs = n
		}
		collections = append(collections, info)
		if len(collections) >= mongoCollMax {
			break
		}
	}
	if err := cursor.Err(); err != nil {
		return nil, err
	}
	sort.Slice(collections, func(i, j int) bool { return collections[i].Name < collections[j].Name })
	return collections, nil
}

// ParseMongoJSON parses extended JSON (relaxed or canonical, so
// {"$oid": "..."} and {"$date": ...} work) into a BSON document.
// Empty input yields an empty document when allowEmpty.
func ParseMongoJSON(text, what string, allowEmpty bool) (bson.M, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		if allowEmpty {
			return bson.M{}, nil
		}
		return nil, model.NewError("validation", what+" JSON is required", "", false)
	}
	if len(text) > mongoDocMaxJSON {
		return nil, model.NewError("validation",
			fmt.Sprintf("%s JSON is too large (max %d bytes)", what, mongoDocMaxJSON), "", false)
	}
	var doc bson.M
	if err := bson.UnmarshalExtJSON([]byte(text), false, &doc); err != nil {
		return nil, model.NewError("validation",
			what+" is not valid JSON (extended JSON like {\"$oid\": \"...\"} is supported)",
			err.Error(), false)
	}
	if doc == nil {
		doc = bson.M{}
	}
	return doc, nil
}

// ParseMongoID parses an _id given as a JSON value: a string,
// number, or extended-JSON object like {"$oid": "..."}.
func ParseMongoID(idJSON string) (any, error) {
	idJSON = strings.TrimSpace(idJSON)
	if idJSON == "" {
		return nil, model.NewError("validation", "Document _id JSON is required", "", false)
	}
	wrapped, err := ParseMongoJSON(`{"_id":`+idJSON+`}`, "_id", false)
	if err != nil {
		return nil, err
	}
	id, ok := wrapped["_id"]
	if !ok || id == nil {
		return nil, model.NewError("validation", "Document _id must not be null", "", false)
	}
	return id, nil
}

func clampMongoLimit(limit int) int {
	return clampMongoLimitTo(limit, mongoFindMax)
}

func clampMongoLimitTo(limit, max int) int {
	if limit <= 0 {
		return mongoFindDef
	}
	if limit > max {
		return max
	}
	return limit
}

// documentJSON renders one raw document as relaxed extended JSON.
func documentJSON(raw bson.Raw) (string, error) {
	var doc bson.M
	if err := bson.Unmarshal(raw, &doc); err != nil {
		return "", err
	}
	data, err := bson.MarshalExtJSON(doc, false, false)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// insertedIDJSON renders an inserted _id as extended JSON.
func insertedIDJSON(id any) string {
	data, err := bson.MarshalExtJSON(bson.M{"_id": id}, false, false)
	if err != nil {
		return fmt.Sprintf("%v", id)
	}
	// Strip the {"_id": ...} wrapper.
	s := string(data)
	s = strings.TrimPrefix(s, `{"_id":`)
	s = strings.TrimSuffix(s, `}`)
	return strings.TrimSpace(s)
}

// MongoFind runs a find with an extended-JSON filter (limit
// clamped to 200 — the interactive browser cap).
func MongoFind(ctx context.Context, p model.Profile, secret, collection, filterJSON string,
	limit int) (model.MongoFindResult, error) {
	return mongoFind(ctx, p, secret, collection, filterJSON, limit, mongoFindMax)
}

// MongoExport is MongoFind with the export cap (limit clamped to
// 10000) for the dbqb CLI export; still read-only, same filter
// parsing and truncated/count reporting.
func MongoExport(ctx context.Context, p model.Profile, secret, collection, filterJSON string,
	limit int) (model.MongoFindResult, error) {
	return mongoFind(ctx, p, secret, collection, filterJSON, limit, mongoExportMax)
}

func mongoFind(ctx context.Context, p model.Profile, secret, collection, filterJSON string,
	limit, maxLimit int) (model.MongoFindResult, error) {
	if err := validateCollectionName(collection); err != nil {
		return model.MongoFindResult{}, err
	}
	filter, err := ParseMongoJSON(filterJSON, "Filter", true)
	if err != nil {
		return model.MongoFindResult{}, err
	}
	limit = clampMongoLimitTo(limit, maxLimit)
	client, err := mongoConnect(ctx, p, secret)
	if err != nil {
		return model.MongoFindResult{}, err
	}
	defer client.Disconnect(context.Background())
	coll := client.Database(MongoDatabaseName(p)).Collection(collection)
	result := model.MongoFindResult{
		Collection: collection, Documents: []string{},
		Count: -1, Limit: limit,
	}
	if n, err := coll.CountDocuments(ctx, filter); err == nil {
		result.Count = n
	}
	cursor, err := coll.Find(ctx, filter,
		options.Find().SetLimit(int64(limit)+1))
	if err != nil {
		return result, err
	}
	defer cursor.Close(ctx)
	for cursor.Next(ctx) {
		if len(result.Documents) >= limit {
			result.Truncated = true
			break
		}
		text, err := documentJSON(cursor.Current)
		if err != nil {
			return result, err
		}
		result.Documents = append(result.Documents, text)
	}
	if err := cursor.Err(); err != nil {
		return result, err
	}
	if result.Count > int64(len(result.Documents)) {
		result.Truncated = true
	}
	return result, nil
}

// MongoInsertDocument inserts one extended-JSON document.
func MongoInsertDocument(ctx context.Context, p model.Profile, secret, collection, docJSON string) (model.MongoMutationResult, error) {
	if err := validateCollectionName(collection); err != nil {
		return model.MongoMutationResult{}, err
	}
	doc, err := ParseMongoJSON(docJSON, "Document", false)
	if err != nil {
		return model.MongoMutationResult{}, err
	}
	client, err := mongoConnect(ctx, p, secret)
	if err != nil {
		return model.MongoMutationResult{}, err
	}
	defer client.Disconnect(context.Background())
	res, err := client.Database(MongoDatabaseName(p)).Collection(collection).
		InsertOne(ctx, doc)
	if err != nil {
		return model.MongoMutationResult{}, err
	}
	return model.MongoMutationResult{
		OK: true, Collection: collection, Affected: 1,
		InsertedID: insertedIDJSON(res.InsertedID),
		Message:    "Inserted document into " + collection,
	}, nil
}

// MongoUpdateDocument updates one document by _id. docJSON with
// top-level $-operators is applied as an update document;
// otherwise it is wrapped in $set (any _id inside is dropped —
// _id is immutable).
func MongoUpdateDocument(ctx context.Context, p model.Profile, secret, collection, idJSON, docJSON string) (model.MongoMutationResult, error) {
	if err := validateCollectionName(collection); err != nil {
		return model.MongoMutationResult{}, err
	}
	id, err := ParseMongoID(idJSON)
	if err != nil {
		return model.MongoMutationResult{}, err
	}
	doc, err := ParseMongoJSON(docJSON, "Document", false)
	if err != nil {
		return model.MongoMutationResult{}, err
	}
	update := mongoUpdateDoc(doc)
	client, err := mongoConnect(ctx, p, secret)
	if err != nil {
		return model.MongoMutationResult{}, err
	}
	defer client.Disconnect(context.Background())
	res, err := client.Database(MongoDatabaseName(p)).Collection(collection).
		UpdateOne(ctx, bson.M{"_id": id}, update)
	if err != nil {
		return model.MongoMutationResult{}, err
	}
	message := fmt.Sprintf("Updated document in %s (%d matched, %d modified)",
		collection, res.MatchedCount, res.ModifiedCount)
	if res.MatchedCount == 0 {
		message = "No document with that _id in " + collection
	}
	return model.MongoMutationResult{
		OK: true, Collection: collection, Affected: res.MatchedCount,
		Message: message,
	}, nil
}

// mongoUpdateDoc wraps a plain document in $set; operator
// documents pass through unchanged.
func mongoUpdateDoc(doc bson.M) bson.M {
	for key := range doc {
		if strings.HasPrefix(key, "$") {
			return doc
		}
	}
	set := bson.M{}
	for key, value := range doc {
		if key == "_id" {
			continue
		}
		set[key] = value
	}
	return bson.M{"$set": set}
}

// MongoDeleteDocument deletes one document by _id.
func MongoDeleteDocument(ctx context.Context, p model.Profile, secret, collection, idJSON string) (model.MongoMutationResult, error) {
	if err := validateCollectionName(collection); err != nil {
		return model.MongoMutationResult{}, err
	}
	id, err := ParseMongoID(idJSON)
	if err != nil {
		return model.MongoMutationResult{}, err
	}
	client, err := mongoConnect(ctx, p, secret)
	if err != nil {
		return model.MongoMutationResult{}, err
	}
	defer client.Disconnect(context.Background())
	res, err := client.Database(MongoDatabaseName(p)).Collection(collection).
		DeleteOne(ctx, bson.M{"_id": id})
	if err != nil {
		return model.MongoMutationResult{}, err
	}
	message := fmt.Sprintf("Deleted document from %s (%d removed)", collection, res.DeletedCount)
	if res.DeletedCount == 0 {
		message = "No document with that _id in " + collection
	}
	return model.MongoMutationResult{
		OK: true, Collection: collection, Affected: res.DeletedCount,
		Message: message,
	}, nil
}
