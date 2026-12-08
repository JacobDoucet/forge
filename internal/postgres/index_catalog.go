package postgres

import "fmt"

// IndexCatalogSQL reads one JSON array of index definitions for schema $1 and
// table $2. Capture expected and observed definitions on the same PostgreSQL
// version, with search_path set to pg_catalog and standard_conforming_strings on.
const IndexCatalogSQL = `
SELECT COALESCE(pg_catalog.jsonb_agg(pg_catalog.jsonb_build_object(
    'name', index_relation.relname,
    'method', method.amname,
    'unique', ix.indisunique,
    'primary', ix.indisprimary,
    'immediate', ix.indimmediate,
    'exclusion', ix.indisexclusion,
    'nullsNotDistinct', ix.indnullsnotdistinct,
    'ready', ix.indisready,
    'valid', ix.indisvalid,
    'live', ix.indislive,
    'predicate', COALESCE(pg_catalog.pg_get_expr(ix.indpred, ix.indrelid, false), ''),
    'keys', keys.definition
) ORDER BY index_relation.relname::text COLLATE pg_catalog."C"), '[]'::jsonb)
FROM pg_catalog.pg_index AS ix
JOIN pg_catalog.pg_class AS relation ON relation.oid = ix.indrelid
JOIN pg_catalog.pg_namespace AS relation_schema ON relation_schema.oid = relation.relnamespace
JOIN pg_catalog.pg_class AS index_relation ON index_relation.oid = ix.indexrelid
JOIN pg_catalog.pg_am AS method ON method.oid = index_relation.relam
CROSS JOIN LATERAL (
    SELECT pg_catalog.jsonb_agg(pg_catalog.jsonb_build_object(
        'column', COALESCE(attribute.attname::text, ''),
        'expression', CASE WHEN key.attnum = 0 THEN pg_catalog.pg_get_indexdef(ix.indexrelid, key.ordinality::int, false) ELSE '' END,
        'options', COALESCE(ix.indoption[(key.ordinality-1)::int], 0),
        'included', key.ordinality > ix.indnkeyatts,
        'collation', CASE WHEN key_collation.oid IS NOT NULL THEN pg_catalog.format('%I.%I', collation_schema.nspname, key_collation.collname) ELSE '' END,
        'operatorClass', CASE WHEN opclass.oid IS NOT NULL THEN pg_catalog.format('%I.%I', opclass_schema.nspname, opclass.opcname) ELSE '' END
    ) ORDER BY key.ordinality) AS definition
    FROM pg_catalog.unnest(ix.indkey) WITH ORDINALITY AS key(attnum, ordinality)
    LEFT JOIN pg_catalog.pg_attribute AS attribute ON attribute.attrelid = ix.indrelid AND attribute.attnum = key.attnum
    LEFT JOIN pg_catalog.pg_collation AS key_collation ON key_collation.oid = ix.indcollation[(key.ordinality-1)::int]
    LEFT JOIN pg_catalog.pg_namespace AS collation_schema ON collation_schema.oid = key_collation.collnamespace
    LEFT JOIN pg_catalog.pg_opclass AS opclass ON opclass.oid = ix.indclass[(key.ordinality-1)::int]
    LEFT JOIN pg_catalog.pg_namespace AS opclass_schema ON opclass_schema.oid = opclass.opcnamespace
) AS keys
WHERE relation_schema.nspname::text COLLATE pg_catalog."C" = $1
  AND relation.relname::text COLLATE pg_catalog."C" = $2`

type CatalogIndex struct {
	Name             string       `json:"name"`
	Method           string       `json:"method"`
	Unique           bool         `json:"unique"`
	Primary          bool         `json:"primary"`
	Immediate        bool         `json:"immediate"`
	Exclusion        bool         `json:"exclusion"`
	NullsNotDistinct bool         `json:"nullsNotDistinct"`
	Ready            bool         `json:"ready"`
	Valid            bool         `json:"valid"`
	Live             bool         `json:"live"`
	Predicate        string       `json:"predicate"`
	Keys             []CatalogKey `json:"keys"`
}

type CatalogKey struct {
	Column        string `json:"column"`
	Expression    string `json:"expression"`
	Options       int16  `json:"options"`
	Included      bool   `json:"included"`
	Collation     string `json:"collation"`
	OperatorClass string `json:"operatorClass"`
}

// VerifyIndexCatalog compares managed entries with the snapshot of rendered
// DDL applied to a clean schema. Extra observed indexes are left alone.
func VerifyIndexCatalog(expected, observed []CatalogIndex) error {
	if len(expected) == 0 {
		return fmt.Errorf("expected index catalog is empty")
	}
	managed := make(map[string]bool, len(expected))
	for _, index := range expected {
		if index.Name == "" || index.Method == "" || len(index.Keys) == 0 || !index.Ready || !index.Valid || !index.Live {
			return fmt.Errorf("index %q has an incomplete or unusable expected definition", index.Name)
		}
		if managed[index.Name] {
			return fmt.Errorf("index %q is repeated in the expected catalog", index.Name)
		}
		for position, key := range index.Keys {
			if (key.Column == "") == (key.Expression == "") {
				return fmt.Errorf("index %q has an invalid expected column %d", index.Name, position+1)
			}
		}
		managed[index.Name] = true
	}
	byName := make(map[string]CatalogIndex, len(expected))
	for _, index := range observed {
		if !managed[index.Name] {
			continue
		}
		if _, exists := byName[index.Name]; exists {
			return fmt.Errorf("index %q is repeated in the observed catalog", index.Name)
		}
		byName[index.Name] = index
	}
	for _, want := range expected {
		got, exists := byName[want.Name]
		if !exists {
			return fmt.Errorf("index %q is missing", want.Name)
		}
		if err := compareCatalogIndex(want, got); err != nil {
			return fmt.Errorf("index %q: %w", want.Name, err)
		}
	}
	return nil
}

func compareCatalogIndex(want, got CatalogIndex) error {
	switch {
	case !got.Ready || !got.Valid || !got.Live:
		return fmt.Errorf("index is unusable (ready=%t, valid=%t, live=%t)", got.Ready, got.Valid, got.Live)
	case want.Method != got.Method:
		return fmt.Errorf("method is %q, expected %q", got.Method, want.Method)
	case want.Unique != got.Unique:
		return fmt.Errorf("uniqueness is %t, expected %t", got.Unique, want.Unique)
	case want.Primary != got.Primary || want.Immediate != got.Immediate || want.Exclusion != got.Exclusion:
		return fmt.Errorf("constraint flags differ (primary=%t, immediate=%t, exclusion=%t)", got.Primary, got.Immediate, got.Exclusion)
	case want.NullsNotDistinct != got.NullsNotDistinct:
		return fmt.Errorf("NULLS NOT DISTINCT is %t, expected %t", got.NullsNotDistinct, want.NullsNotDistinct)
	case want.Predicate != got.Predicate:
		return fmt.Errorf("predicate differs from the expected definition")
	case len(want.Keys) != len(got.Keys):
		return fmt.Errorf("column count is %d, expected %d", len(got.Keys), len(want.Keys))
	}
	for position, expected := range want.Keys {
		actual := got.Keys[position]
		switch {
		case expected.Column != actual.Column || expected.Expression != actual.Expression || expected.Included != actual.Included:
			return fmt.Errorf("column %d differs from the expected key or INCLUDE definition", position+1)
		case expected.Options != actual.Options:
			return fmt.Errorf("column %d has different sort or NULL order", position+1)
		case expected.Collation != actual.Collation:
			return fmt.Errorf("column %d has collation %q, expected %q", position+1, actual.Collation, expected.Collation)
		case expected.OperatorClass != actual.OperatorClass:
			return fmt.Errorf("column %d has operator class %q, expected %q", position+1, actual.OperatorClass, expected.OperatorClass)
		}
	}
	return nil
}
