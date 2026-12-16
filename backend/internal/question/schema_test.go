package question

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// TestSchemaMatchesLLMResult は、schema.json の項目と、LLMResult の json のタグが、入れ子まで合っていることを確かめる。
//
// 2つがずれても、ほかのテストは落ちない。たとえば schema.json に項目を足して Go の型に足し忘れると、
// json.Unmarshal は知らない項目を黙って捨てる。気づくのは、本物の API を呼んだあとになる。
//
// 比べ方：スキーマと Go の型のそれぞれから、「項目の場所 : 種類」の一覧を作り、2つの一覧が同じかを見る。
// 一覧の1行は、たとえば "questions[].evidence[].supports[] : integer"。[] は配列の中身を表す。
func TestSchemaMatchesLLMResult(t *testing.T) {
	var root schemaNode
	if err := json.Unmarshal(schemaJSON, &root); err != nil {
		t.Fatalf("schema.json を読めない: %v", err)
	}
	if root.Type != "object" {
		t.Fatalf("schema.json のいちばん外側の type = %q, want \"object\"", root.Type)
	}

	inSchema := schemaFields("", root)
	inType := typeFields(t, "", reflect.TypeOf(LLMResult{}))

	// 一覧が空どうしで合ってしまうと、何も確かめていないことになる
	if len(inSchema) == 0 || len(inType) == 0 {
		t.Fatalf("項目の一覧が空（スキーマ %d 件、Go の型 %d 件）", len(inSchema), len(inType))
	}

	onlyInSchema := missingFrom(inSchema, inType)
	onlyInType := missingFrom(inType, inSchema)

	if len(onlyInSchema) > 0 {
		t.Errorf("schema.json にだけある項目（Go の型にない、または種類が違う）:\n  %s", strings.Join(onlyInSchema, "\n  "))
	}
	if len(onlyInType) > 0 {
		t.Errorf("Go の型にだけある項目（schema.json にない、または種類が違う）:\n  %s", strings.Join(onlyInType, "\n  "))
	}
}

// schemaNode は、JSON Schema のうち、項目の名前と種類をたどるのに要るところだけを読む型。
// required や minItems などは、構造体にないので json.Unmarshal が捨てる。
type schemaNode struct {
	// Type は種類（"object"、"array"、"string"、"integer" など）
	Type string `json:"type"`
	// Properties は、種類が object のときの項目
	Properties map[string]schemaNode `json:"properties"`
	// Items は、種類が array のときの中身
	Items *schemaNode `json:"items"`
}

// schemaFields は、スキーマの node より下にある項目を、「場所 : 種類」の一覧にして返す。
// path は node の場所。いちばん外側は空文字で、いちばん外側そのものは一覧に載せない。
func schemaFields(path string, node schemaNode) []string {
	var fields []string
	if path != "" {
		fields = append(fields, path+" : "+node.Type)
	}

	for name, child := range node.Properties {
		fields = append(fields, schemaFields(joinPath(path, name), child)...)
	}
	if node.Items != nil {
		fields = append(fields, schemaFields(path+"[]", *node.Items)...)
	}
	return fields
}

// typeFields は、Go の型 typ より下にある項目を、schemaFields と同じ形の一覧にして返す。
// 項目の名前は json のタグから取り、種類は Go の型から JSON Schema の種類の名前に読み替える。
// 読み替えを決めていない型（map、ポインタなど）と、json のタグがないフィールドは、テストを止める。
func typeFields(t *testing.T, path string, typ reflect.Type) []string {
	t.Helper()

	var kind string
	var fields []string

	switch typ.Kind() {
	case reflect.String:
		kind = "string"
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		kind = "integer"
	case reflect.Float32, reflect.Float64:
		kind = "number"
	case reflect.Bool:
		kind = "boolean"
	case reflect.Slice:
		kind = "array"
		fields = typeFields(t, path+"[]", typ.Elem())
	case reflect.Struct:
		kind = "object"
		for i := range typ.NumField() {
			field := typ.Field(i)
			if !field.IsExported() {
				continue
			}

			// タグは `json:"名前,オプション"` の形。名前だけを取り出す
			name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
			if name == "-" {
				continue
			}
			if name == "" {
				// タグがないと、Go はフィールドの名前（KeyPoints など）をキーにするので、スキーマの名前（key_points）と合わない
				t.Fatalf("%s.%s に json のタグがない", typ.Name(), field.Name)
			}

			fields = append(fields, typeFields(t, joinPath(path, name), field.Type)...)
		}
	default:
		t.Fatalf("%q の型 %s を、JSON Schema のどの種類にするかを決めていない", path, typ)
	}

	if path != "" {
		fields = append(fields, path+" : "+kind)
	}
	return fields
}

// joinPath は、親の場所 path と項目の名前 name をつなぐ。いちばん外側（path が空）では name だけを返す。
func joinPath(path, name string) string {
	if path == "" {
		return name
	}
	return path + "." + name
}

// missingFrom は、a にあって b にないものを、名前順に並べて返す。
func missingFrom(a, b []string) []string {
	var missing []string
	for _, s := range a {
		if !slices.Contains(b, s) {
			missing = append(missing, s)
		}
	}
	slices.Sort(missing)
	return missing
}
