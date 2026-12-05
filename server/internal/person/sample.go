package person

import "github.com/google/uuid"

// SamplePersons returns fixed demo data for development.
func SamplePersons() []Person {
	return []Person{
		{ID: uuid.MustParse("6f1c2a9e-3b4d-4c1a-9e2f-1a2b3c4d5e01"), GivenName: "Max", FamilyName: "Mustermann"},
		{ID: uuid.MustParse("6f1c2a9e-3b4d-4c1a-9e2f-1a2b3c4d5e02"), GivenName: "Erika", FamilyName: "Musterfrau"},
		{ID: uuid.MustParse("6f1c2a9e-3b4d-4c1a-9e2f-1a2b3c4d5e03"), GivenName: "Anna", FamilyName: "Beispiel"},
	}
}
