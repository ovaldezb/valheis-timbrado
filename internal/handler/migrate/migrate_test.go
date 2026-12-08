package migrate

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/ovaldezb/valheis-timbrado/internal/mongodb"
	"github.com/ovaldezb/valheis-timbrado/internal/obs"
)

func handler(names []string, err error) Handler {
	return Handler{Environment: "pruebas", Database: "valheis_timbrado_pruebas",
		Apply: func(context.Context) ([]string, error) { return names, err },
		Log:   obs.NewLogger(io.Discard, "pruebas")}
}

func TestMigrate(t *testing.T) {
	r, err := handler(nil, mongodb.ErrNotConfigured).Handle(context.Background(), nil)
	if err != nil || r.Status != "skipped" {
		t.Errorf("skipped: %+v %v", r, err)
	}
	r, err = handler(nil, &mongodb.IndexConflictError{Name: "x"}).Handle(context.Background(), nil)
	if err != nil || r.Status != "error" || r.Error.Code != "index_conflict" {
		t.Errorf("error: %+v %v", r, err)
	}
	r, err = handler([]string{"a", "b"}, nil).Handle(context.Background(), map[string]any{"x": 1})
	if err != nil || r.Status != "ok" || len(r.IndexesApplied) != 2 || r.Database != "valheis_timbrado_pruebas" {
		t.Errorf("ok: %+v %v", r, err)
	}
	if _, err := handler(nil, errors.New("boom")).Handle(context.Background(), nil); err == nil {
		t.Error("debe propagar errores inesperados")
	}
}
