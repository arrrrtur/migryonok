package httpapi

import (
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"
)

const schemaFile = "../../../webapp/src/api/schema.gen.ts"

// apiTypes — ответы и тела запросов, которыми пользуется Mini App. Вложенные типы добавляются сами.
var apiTypes = []struct {
	name string
	v    any
}{
	{"Me", meResponse{}},
	{"OnboardingInput", onboardingInput{}},
	{"Medication", medicationJSON{}},
	{"MedicationInput", medicationInput{}},
	{"MedReminderInput", medReminderInput{}},
	{"Trigger", triggerJSON{}},
	{"Attack", attackJSON{}},
	{"AttackInput", attackInput{}},
	{"ReadingInput", readingInput{}},
	{"Today", todayResponse{}},
	{"CalendarMonth", calendarResponse{}},
	{"Insights", insightsJSON{}},
	{"DoctorReport", reportJSON{}},
	{"ReminderSettings", remindersJSON{}},
	{"ReminderPatch", remindersPatch{}},
	{"MidasState", midasStateJSON{}},
	{"VisitState", visitJSON{}},
	{"DoctorLinkState", linkStateJSON{}},
	{"ErrorReport", clientError{}},
}

// Схема API для приложения — из тех же структур, что отвечает сервер. Приложение сверяет с ней свои
// типы при сборке (webapp/src/api/contract.ts). Обновить: make api-types.
func TestAPISchema(t *testing.T) {
	g := &schemaGen{names: map[reflect.Type]string{}, used: map[string]bool{}}

	for _, x := range apiTypes {
		g.names[reflect.TypeOf(x.v)] = x.name
		g.used[x.name] = true
	}

	for _, x := range apiTypes {
		g.define(x.name, reflect.TypeOf(x.v))
	}

	got := "// Создано из структур backend/internal/httpapi: make api-types. Не править руками.\n\n" +
		strings.Join(g.out, "\n")

	if os.Getenv("UPDATE_API_TYPES") != "" {
		if err := os.WriteFile(schemaFile, []byte(got), 0o600); err != nil {
			t.Fatal(err)
		}

		return
	}

	want, err := os.ReadFile(schemaFile)
	if err != nil {
		t.Fatal(err)
	}

	if got != string(want) {
		t.Error("ответы API изменились, а webapp/src/api/schema.gen.ts нет: запустите make api-types")
	}
}

type schemaGen struct {
	names map[reflect.Type]string
	used  map[string]bool
	out   []string
}

func (g *schemaGen) define(name string, typ reflect.Type) {
	i := len(g.out)
	g.out = append(g.out, "") // место до вложенных типов
	g.out[i] = fmt.Sprintf("export interface %s {\n%s}\n", name, g.fields(typ, "  ", false))
}

func (g *schemaGen) fields(typ reflect.Type, indent string, maybe bool) string {
	var b strings.Builder

	for f := range typ.Fields() {
		tag, opts, _ := strings.Cut(f.Tag.Get("json"), ",")

		switch {
		case f.Anonymous && tag == "":
			// Полей вложенного указателя в ответе может не быть.
			if f.Type.Kind() == reflect.Pointer {
				b.WriteString(g.fields(f.Type.Elem(), indent, true))
			} else {
				b.WriteString(g.fields(f.Type, indent, maybe))
			}
		case tag != "" && tag != "-":
			typ, optional := f.Type, ""
			if slices.Contains(strings.Split(opts, ","), "omitempty") {
				optional = "?"

				// Пустой указатель с omitempty в ответ не попадает, null приложение не увидит.
				if typ.Kind() == reflect.Pointer {
					typ = typ.Elem()
				}
			} else if maybe {
				optional = "?"
			}

			fmt.Fprintf(&b, "%s%s%s: %s;\n", indent, tag, optional, g.ts(typ, indent))
		}
	}

	return b.String()
}

func (g *schemaGen) ts(typ reflect.Type, indent string) string {
	if typ == reflect.TypeFor[time.Time]() {
		return "string"
	}

	switch typ.Kind() {
	case reflect.Pointer:
		return g.ts(typ.Elem(), indent) + " | null"
	case reflect.Slice, reflect.Array:
		el := g.ts(typ.Elem(), indent)
		if strings.Contains(el, " | ") {
			el = "(" + el + ")"
		}

		return el + "[]"
	case reflect.Map:
		return "Record<string, " + g.ts(typ.Elem(), indent) + ">"
	case reflect.String:
		return "string"
	case reflect.Bool:
		return "boolean"
	case reflect.Int, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Float64:
		return "number"
	case reflect.Struct:
		return g.object(typ, indent)
	default:
		panic("схема API: неизвестный вид " + typ.String())
	}
}

func (g *schemaGen) object(typ reflect.Type, indent string) string {
	if name, ok := g.names[typ]; ok {
		return name
	}

	if typ.NumField() == 0 {
		return "Record<string, never>"
	}

	if typ.Name() == "" {
		return "{\n" + g.fields(typ, indent+"  ", false) + indent + "}"
	}

	name := strings.TrimSuffix(typ.Name(), "JSON")
	name = string(unicode.ToUpper(rune(name[0]))) + name[1:]

	if g.used[name] {
		panic("схема API: два типа " + name)
	}

	g.names[typ], g.used[name] = name, true
	g.define(name, typ)

	return name
}
