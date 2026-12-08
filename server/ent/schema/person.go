// Package schema defines the database schema for Ent. Changing it requires a new
// migration: see cmd/migrations.
package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/google/uuid"
)

// Person holds the schema definition for the Person entity (table "persons").
type Person struct {
	ent.Schema
}

// Fields of the Person.
func (Person) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("id", uuid.UUID{}).Default(uuid.New).Immutable(),
		// MaxLen gives both databases the same limit (MySQL varchar defaults to 255,
		// Postgres would be unbounded) and is checked in Go before any query.
		field.String("given_name").NotEmpty().MaxLen(255),
		field.String("family_name").NotEmpty().MaxLen(255),
		field.Time("created_at").Default(time.Now).Immutable().SchemaType(timestamp),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now).SchemaType(timestamp),
	}
}

// timestamp avoids MySQL's TIMESTAMP type, which ends in 2038 and has whole seconds
// only; Postgres keeps timestamptz.
var timestamp = map[string]string{dialect.MySQL: "datetime(6)"}

// Indexes of the Person.
func (Person) Indexes() []ent.Index {
	return []ent.Index{
		// Lists are ordered by name.
		index.Fields("family_name", "given_name"),
	}
}
