package model_template_kotlin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JacobDoucet/forge/templates"
	"github.com/JacobDoucet/forge/types"
)

func TestEnumWireSerialization(t *testing.T) {
	registry := types.NewRegistry("example/models/", "example")
	tests := []struct {
		name string
		typ types.FieldType
		values []string
		want []string
		absent []string
	}{
		{"StringStatus", types.FieldTypeString, []string{"pending", "in-progress"}, []string{`@SerialName("pending")`, `Pending("pending")`, `@SerialName("in-progress")`, `val value: String`}, []string{"KSerializer", "encodeInt"}},
		{"IntStatus", types.FieldTypeInt, []string{"unknown = -1", "active = 42"}, []string{"Unknown(-1)", "Active(42)", "PrimitiveKind.INT", "encoder.encodeInt(value.value)", "decoder.decodeInt()", "SerializationException"}, []string{"@SerialName("}},
		{"Int32Status", types.FieldTypeInt32, []string{"active = 42"}, []string{"Active(42)", "val value: Int", "PrimitiveKind.INT"}, []string{"encodeLong"}},
		{"Int64Status", types.FieldTypeInt64, []string{"large = 4294967296", "minimum = -9223372036854775808"}, []string{"Large(4294967296L)", "Minimum(Long.MIN_VALUE)", "val value: Long", "PrimitiveKind.LONG", "encoder.encodeLong(value.value)", "decoder.decodeLong()"}, []string{"encodeInt"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gen, err := NewModelEnumKotlinGenerator(registry)
			if err != nil {
				t.Fatal(err)
			}
			e := types.Enum{Name: tt.name, Type: tt.typ, Values: tt.values}
			output, err := gen(templates.KotlinTemplateContext{Enum: e})
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range tt.want {
				if !strings.Contains(string(output), want) {
					t.Errorf("missing %q in generated enum:\n%s", want, output)
				}
			}
			for _, unwanted := range tt.absent {
				if strings.Contains(string(output), unwanted) {
					t.Errorf("unexpected %q in generated enum", unwanted)
				}
			}
		})
	}
}

// TestExportEnumWireFixtures exports the actual generator output for the JVM
// runtime test project when explicitly requested by CI.
func TestExportEnumWireFixtures(t *testing.T) {
	dir := os.Getenv("FORGE_KOTLIN_ENUM_FIXTURES")
	if dir == "" {
		t.Skip("fixture export not requested")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	registry := types.NewRegistry("example/models/", "com.forge.fixture")
	gen, err := NewModelEnumKotlinGenerator(registry)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range []types.Enum{
		{Name: "StringStatus", Type: types.FieldTypeString, Values: []string{"pending", "committed"}},
		{Name: "IntStatus", Type: types.FieldTypeInt, Values: []string{"unknown = -1", "active = 42"}},
		{Name: "Int32Status", Type: types.FieldTypeInt32, Values: []string{"active = 42"}},
		{Name: "Int64Status", Type: types.FieldTypeInt64, Values: []string{"large = 4294967296", "minimum = -9223372036854775808", "maximum = 9223372036854775807"}},
	} {
		out, err := gen(templates.KotlinTemplateContext{Enum: e})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, e.Name+".kt"), out, 0644); err != nil {
			t.Fatal(err)
		}
	}
}
