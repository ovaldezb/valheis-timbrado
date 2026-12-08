package config

import (
	"maps"
	"strings"
	"testing"
)

func env(over map[string]string) Getenv {
	base := map[string]string{
		"STAGE":       "pruebas",
		"AWS_REGION":  "us-east-1",
		"APP_VERSION": "main-abcdef1",
		"APP_COMMIT":  strings.Repeat("a", 40),
	}
	maps.Copy(base, over)
	return func(k string) string { return base[k] }
}

func TestFromEnvValid(t *testing.T) {
	s, err := FromEnv(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if s.DatabaseName() != "valheis_timbrado_pruebas" ||
		s.MongoURIParam() != "/valheis-timbrado/pruebas/mongodb/uri" ||
		s.PepperSecretID() != "valheis-timbrado/pruebas/token-pepper" ||
		s.SWSecretID() != "valheis-timbrado/pruebas/sw" ||
		s.UsagePlanName() != "valheis-timbrado-pruebas" || !s.SWTestMode() ||
		s.StackName() != "valheis-timbrado-pruebas" || s.OperatorRoleName() != "valheis-timbrado-pruebas-operator" {
		t.Errorf("nombres derivados incorrectos: %+v", s)
	}
	p, err := FromEnv(env(map[string]string{"STAGE": "produccion", "APP_VERSION": "v1.2.3"}))
	if err != nil || p.SWTestMode() {
		t.Errorf("produccion: %v %+v", err, p)
	}
}

func TestFromEnvRejects(t *testing.T) {
	cases := []map[string]string{
		{"STAGE": "dev"},
		{"STAGE": "pruebas\n"},
		{"STAGE": ""},
		{"AWS_REGION": "US East"},
		{"APP_VERSION": "1.2.3"},
		{"APP_VERSION": "main-ABCDEF1"},
		{"APP_COMMIT": "abc"},
	}
	for _, c := range cases {
		if _, err := FromEnv(env(c)); err == nil {
			t.Errorf("FromEnv(%v) debió fallar", c)
		}
	}
}
