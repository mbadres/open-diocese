package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/google/uuid"
)

// User holds the schema definition for the User entity (table "users"): a platform
// account, identified by the identity provider (issuer) and its user id (subject).
// A user is not a person; see internal/user.
type User struct {
	ent.Schema
}

// Fields of the User.
func (User) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("id", uuid.UUID{}).Default(uuid.New).Immutable(),
		// OIDC limits "sub" to 255 ASCII characters; issuer URLs fit as well.
		field.String("issuer").NotEmpty().MaxLen(255).Immutable(),
		field.String("subject").NotEmpty().MaxLen(255).Immutable(),
		// Email and name come from the token and are optional there: empty when unknown.
		// 320 is the maximum length of an email address.
		field.String("email").Default("").MaxLen(320),
		field.String("name").Default("").MaxLen(255),
		field.Time("created_at").Default(time.Now).Immutable().SchemaType(timestamp),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now).SchemaType(timestamp),
	}
}

// Indexes of the User.
func (User) Indexes() []ent.Index {
	return []ent.Index{
		// A subject is only unique per issuer, so the pair identifies an account.
		index.Fields("issuer", "subject").Unique(),
	}
}
