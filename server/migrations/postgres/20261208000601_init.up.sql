-- create "persons" table
CREATE TABLE "persons" ("id" uuid NOT NULL, "given_name" character varying NOT NULL, "family_name" character varying NOT NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("id"));
-- create index "person_family_name_given_name" to table: "persons"
CREATE INDEX "person_family_name_given_name" ON "persons" ("family_name", "given_name");
