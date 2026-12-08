package appinfo

import "testing"

func env(m map[string]string) func(string) string {
	return func(key string) string { return m[key] }
}

func TestFromEnv(t *testing.T) {
	got, err := FromEnv(env(map[string]string{
		"APPLICATION_NAME":        "Pachomius",
		"APPLICATION_VERSION":     "1.2.0",
		"APPLICATION_ENVIRONMENT": "development",
	}))
	if err != nil {
		t.Fatal(err)
	}
	want := Info{Name: "Pachomius", Version: "1.2.0", Environment: Development}
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if s := got.String(); s != "Pachomius 1.2.0 (development)" {
		t.Errorf("String() = %q", s)
	}
}

func TestFromEnvDefaults(t *testing.T) {
	got, err := FromEnv(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != DefaultName {
		t.Errorf("Name = %q, want %q", got.Name, DefaultName)
	}
	if got.Version == "" {
		t.Error("Version is empty, want the build version")
	}
	if got.Environment != Production {
		t.Errorf("Environment = %q, want %q (fail safe)", got.Environment, Production)
	}
}

func TestFromEnvRejectsUnknownEnv(t *testing.T) {
	for _, v := range []string{"prod", "dev", "stage", "Production", "Staging", "test", " development"} {
		if _, err := FromEnv(env(map[string]string{"APPLICATION_ENVIRONMENT": v})); err == nil {
			t.Errorf("APPLICATION_ENVIRONMENT=%q accepted, want error", v)
		}
	}
}

func TestFromEnvAcceptsAllEnvs(t *testing.T) {
	for _, want := range []Environment{Development, Staging, Production} {
		got, err := FromEnv(env(map[string]string{"APPLICATION_ENVIRONMENT": string(want)}))
		if err != nil {
			t.Errorf("APPLICATION_ENVIRONMENT=%q: %v", want, err)
			continue
		}
		if got.Environment != want {
			t.Errorf("APPLICATION_ENVIRONMENT=%q: Environment = %q", want, got.Environment)
		}
	}
}

func TestReleaseVersion(t *testing.T) {
	for in, want := range map[string]string{
		"":                                   "dev",
		"(devel)":                            "dev",
		"v0.0.0-20261207221500-c9a285641135": "dev", // untagged commit
		"v0.0.0-20261207221500-c9a285641135+dirty":  "dev",
		"v1.2.1-0.20261207221500-c9a285641135":      "dev", // commit after tag v1.2.0
		"v1.3.0-rc.1.0.20261207221500-c9a285641135": "dev", // commit after tag v1.3.0-rc.1
		"v1.2.0":       "v1.2.0",
		"v1.3.0-rc.1":  "v1.3.0-rc.1",
		"v1.2.0+dirty": "v1.2.0+dirty",
	} {
		if got := releaseVersion(in); got != want {
			t.Errorf("releaseVersion(%q) = %q, want %q", in, got, want)
		}
	}
}
