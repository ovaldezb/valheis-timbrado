package cfdi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"sync"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
)

// MaxBody es el tamaño máximo del comprobante en JSON.
const MaxBody = 1 << 20

// prefijos de namespace que se aceptan (y se ignoran) en los nombres de elemento de la entrada,
// separados por ":" (cfdi:CfdiRelacionado) o "_" (cfdi_Comprobante, cartaporte31_CartaPorte).
var prefijos = []string{"cfdi", "cartaporte31", "pago20", "nomina12"}

// Decode lee el cuerpo de una solicitud de timbrado: un objeto con una sola llave, el nodo raíz
// (cfdi_Comprobante, cfdi:Comprobante o Comprobante). Es estricto: cualquier llave desconocida, un
// valor que no sea cadena en un atributo o un nodo no soportado se rechaza con la ruta del campo.
// Devuelve todos los errores encontrados, no solo el primero.
func Decode(body []byte) (*Comprobante, error) {
	if len(body) > MaxBody {
		return nil, apperr.New(apperr.Validation, "body_too_large", "El comprobante excede 1 MiB")
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var raw any
	if err := dec.Decode(&raw); err != nil {
		return nil, apperr.New(apperr.Validation, "invalid_json", "El cuerpo no es JSON válido")
	}
	if dec.More() {
		return nil, apperr.New(apperr.Validation, "invalid_json", "El cuerpo tiene datos después del JSON")
	}
	root, ok := raw.(map[string]any)
	if !ok || len(root) != 1 {
		return nil, apperr.Invalid("", "el cuerpo debe ser un objeto con una sola llave: cfdi_Comprobante", "")
	}
	var nodo any
	for k, v := range root {
		if normalizar(k) != "Comprobante" {
			return nil, apperr.Invalid(k, "llave raíz desconocida", "cfdi_Comprobante")
		}
		nodo = v
	}
	m, ok := nodo.(map[string]any)
	if !ok {
		return nil, apperr.Invalid("", "el comprobante debe ser un objeto", "")
	}
	var c Comprobante
	var errs apperr.Fields
	asignar(reflect.ValueOf(&c).Elem(), m, "", &errs)
	if err := errs.Err(); err != nil {
		return nil, err
	}
	return &c, nil
}

// normalizar quita un prefijo de namespace conocido de un nombre de elemento.
func normalizar(k string) string {
	for _, p := range prefijos {
		for _, sep := range []string{":", "_"} {
			if rest, ok := strings.CutPrefix(k, p+sep); ok && rest != "" {
				return rest
			}
		}
	}
	return k
}

type tipoCampo int

const (
	campoAtributo    tipoCampo = iota
	campoElemento              // *T
	campoLista                 // []T
	campoNoSoportado           // *NoSoportado
)

type campo struct {
	indice int
	tipo   tipoCampo
}

var (
	cacheCampos sync.Map // reflect.Type → map[string]campo
	tipoNoSop   = reflect.TypeFor[NoSoportado]()
)

// campos deriva las llaves JSON de un struct a partir de sus tags xml.
func campos(t reflect.Type) map[string]campo {
	if v, ok := cacheCampos.Load(t); ok {
		return v.(map[string]campo)
	}
	out := map[string]campo{}
	for i := range t.NumField() {
		f := t.Field(i)
		tag := f.Tag.Get("xml")
		if tag == "" || tag == "-" || f.Name == "XMLName" {
			continue
		}
		nombre, opts, _ := strings.Cut(tag, ",")
		if strings.Contains(opts, "attr") {
			if strings.HasPrefix(nombre, "xmlns") || strings.HasPrefix(nombre, "xsi:") {
				continue // los namespaces los pone el servicio
			}
			out["@"+nombre] = campo{i, campoAtributo}
			continue
		}
		if _, local, ok := strings.Cut(nombre, ":"); ok {
			nombre = local
		}
		switch {
		case f.Type.Kind() == reflect.Pointer && f.Type.Elem() == tipoNoSop:
			out[nombre] = campo{i, campoNoSoportado}
		case f.Type.Kind() == reflect.Slice:
			out[nombre] = campo{i, campoLista}
		default:
			out[nombre] = campo{i, campoElemento}
		}
	}
	cacheCampos.Store(t, out)
	return out
}

func unir(path, k string) string {
	if path == "" {
		return k
	}
	return path + "." + k
}

// asignar copia el mapa JSON al struct v. Las llaves se recorren en orden para que los errores
// salgan siempre en el mismo orden.
func asignar(v reflect.Value, m map[string]any, path string, errs *apperr.Fields) {
	fs := campos(v.Type())
	llaves := make([]string, 0, len(m))
	for k := range m {
		llaves = append(llaves, k)
	}
	sort.Strings(llaves)
	vistos := map[string]string{}
	for _, k := range llaves {
		val := m[k]
		if strings.HasPrefix(k, "@xmlns") || strings.HasPrefix(k, "@xsi:") {
			continue // declaraciones de namespace de la entrada: el servicio pone las suyas
		}
		nombre := k
		if !strings.HasPrefix(k, "@") {
			nombre = normalizar(k)
		}
		p := unir(path, nombre)
		if previa, dup := vistos[nombre]; dup {
			errs.Add(p, fmt.Sprintf("llave duplicada (%q y %q)", previa, k), "")
			continue
		}
		vistos[nombre] = k
		f, ok := fs[nombre]
		if !ok {
			errs.Add(p, "campo desconocido", "")
			continue
		}
		dst := v.Field(f.indice)
		switch f.tipo {
		case campoAtributo:
			s, ok := val.(string)
			if !ok {
				errs.Add(p, "el valor debe ser una cadena", `"123.45"`)
				continue
			}
			dst.SetString(s)
		case campoNoSoportado:
			errs.Add(p, "nodo no soportado por el servicio", "")
		case campoElemento:
			obj, ok := val.(map[string]any)
			if !ok {
				errs.Add(p, "debe ser un objeto", "")
				continue
			}
			ptr := reflect.New(dst.Type().Elem())
			asignar(ptr.Elem(), obj, p, errs)
			dst.Set(ptr)
		case campoLista:
			// Un elemento repetido puede llegar como arreglo o, si es uno solo, como objeto.
			items, ok := val.([]any)
			if !ok {
				items = []any{val}
			}
			lista := reflect.MakeSlice(dst.Type(), len(items), len(items))
			for i, it := range items {
				pi := fmt.Sprintf("%s[%d]", p, i)
				obj, ok := it.(map[string]any)
				if !ok {
					errs.Add(pi, "debe ser un objeto", "")
					continue
				}
				asignar(lista.Index(i), obj, pi, errs)
			}
			dst.Set(lista)
		}
	}
}
