package claude

import (
	"maps"
	"slices"

	"smart-campaign-composer/internal/segment"
)

type schema = map[string]any

// segmentSchema describes the JSON shape of compose.SegmentProposal.
// The API cannot enforce numeric limits, so the backend checks them later.
func segmentSchema(vocabulary segment.Vocabulary) schema {
	category := anyOf(enum(vocabulary.Categories), schema{"type": "null"})
	withinDays := schema{"type": "integer"}

	return object(schema{
		"language": schema{"type": "string"},
		"rule": object(schema{
			"conditions": array(anyOf(
				condition("city", schema{"cities": array(enum(vocabulary.Cities))}),
				condition("carts", schema{"count": rangeSchema(), "within_days": withinDays, "category": category}),
				condition("orders", schema{"count": rangeSchema(), "within_days": withinDays, "category": category}),
				condition("total_spent", schema{"amount_try": rangeSchema(), "within_days": withinDays}),
				condition("membership", schema{"days": rangeSchema()}),
			)),
		}),
		"unsupported": array(object(schema{
			"quote":       schema{"type": "string"},
			"reason":      schema{"type": "string", "enum": segment.GapReasons},
			"replaced_by": schema{"type": []string{"integer", "null"}},
		})),
	})
}

func condition(conditionType string, properties schema) schema {
	properties["type"] = enum([]string{conditionType})
	return object(properties)
}

func rangeSchema() schema {
	bound := schema{"type": []string{"integer", "null"}}
	return object(schema{"min": bound, "max": bound})
}

// object requires every property: the model may silently skip optional ones.
func object(properties schema) schema {
	return schema{
		"type":                 "object",
		"properties":           properties,
		"required":             slices.Sorted(maps.Keys(properties)),
		"additionalProperties": false,
	}
}

func array(items schema) schema { return schema{"type": "array", "items": items} }

func enum(values []string) schema { return schema{"type": "string", "enum": values} }

func anyOf(options ...schema) schema { return schema{"anyOf": options} }
