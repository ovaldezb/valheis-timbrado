package acceso

import (
	"slices"
	"testing"
)

func TestPermisosPorRol(t *testing.T) {
	super, cliente := Sesion{Rol: SuperAdmin}, Sesion{Rol: Admin, TenantID: "acme"}
	soloPlataforma := []Permiso{CerrarFacturacion, ListarTenants, EditarTenants, AdministrarTarifas,
		EditarEmisores, DesactivarCSD, VerSaldo, VerAuditoria, AdministrarUsuarios}
	for _, p := range soloPlataforma {
		if !super.Puede(p) || cliente.Puede(p) {
			t.Errorf("%s: super=%v cliente=%v", p, super.Puede(p), cliente.Puede(p))
		}
	}
	for _, p := range cliente.Permisos() {
		if !super.Puede(p) {
			t.Errorf("el super administrador no tiene %s", p)
		}
	}
	if n := len(super.Permisos()); n != len(cliente.Permisos())+len(soloPlataforma) {
		t.Errorf("hay permisos sin clasificar en esta prueba: %d", n)
	}
	// La lista que se entrega es una copia
	super.Permisos()[0] = "otro"
	if !slices.Contains(super.Permisos(), VerPerfil) {
		t.Error("la tabla se puede modificar desde fuera")
	}
}

func TestAlcance(t *testing.T) {
	c := Sesion{Rol: Admin, TenantID: "acme", Emisores: []string{"EKU9003173C9"}}
	if !c.AlcanzaTenant("acme") || c.AlcanzaTenant("otro") || c.AlcanzaTenant("") {
		t.Error("tenant")
	}
	if !c.AlcanzaEmisor("EKU9003173C9") || c.AlcanzaEmisor("IIA040805DZ4") || c.AlcanzaEmisor("") {
		t.Error("emisor")
	}
	s := Sesion{Rol: SuperAdmin}
	if !s.Global() || !s.AlcanzaTenant("x") || !s.AlcanzaEmisor("x") {
		t.Error("super administrador")
	}
	// Falla cerrado: sin rol, con un rol inventado o sin tenant no se alcanza nada
	for _, s := range []Sesion{{}, {Rol: "root"}, {Rol: "root", TenantID: "a", Emisores: []string{"R"}},
		{Rol: Admin, Emisores: []string{"R"}}} {
		if s.Global() || s.AlcanzaTenant("") || s.AlcanzaTenant("a") || s.AlcanzaEmisor("R") {
			t.Errorf("%+v", s)
		}
	}
	if (Sesion{Rol: "root"}).Puede(VerPerfil) || Rol("root").Valido() || Rol("").Valido() || !Admin.Valido() {
		t.Error("rol desconocido")
	}
}
