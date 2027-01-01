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
	answer := object(schema{
		"language": schema{"type": "string"},
		"rule":     ruleSchema(),
		"unsupported": array(object(schema{
			"quote":       schema{"type": "string"},
			"reason":      schema{"type": "string", "enum": reportableReasons()},
			"replaced_by": schema{"type": []string{"integer", "null"}},
		})),
	})
	answer["$defs"] = schema{"condition": conditionSchema(vocabulary)}
	return answer
}

// ruleSchema puts the conditions for all customers before the groups. The
// model writes the fields in this order, and does worse when it has to write
// the groups before it has decided what all of them share. A struct keeps the
// order, while a map would be sorted by name.
func ruleSchema() schema {
	conditions := array(schema{"$ref": "#/$defs/condition"})
	return schema{
		"type": "object",
		"properties": struct {
			Conditions schema `json:"conditions"`
			AnyOf      schema `json:"any_of"`
		}{conditions, array(object(schema{"conditions": conditions}))},
		"required":             []string{"conditions", "any_of"},
		"additionalProperties": false,
	}
}

func conditionSchema(vocabulary segment.Vocabulary) schema {
	category := anyOf(enum(vocabulary.Categories), schema{"type": "null"})
	withinDays := schema{"type": "integer"}
	return anyOf(
		condition("city", schema{"cities": array(enum(vocabulary.Cities))}),
		condition("carts", schema{"count": rangeSchema(), "within_days": withinDays, "category": category}),
		condition("orders", schema{"count": rangeSchema(), "within_days": withinDays, "category": category}),
		condition("total_spent", schema{"amount_try": rangeSchema(), "within_days": withinDays}),
		condition("membership", schema{"days": rangeSchema()}),
	)
}

// reportableReasons leaves out the "or", which a rule can express.
func reportableReasons() []segment.GapReason {
	return slices.DeleteFunc(slices.Clone(segment.GapReasons), func(reason segment.GapReason) bool { return reason == segment.Alternative })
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
