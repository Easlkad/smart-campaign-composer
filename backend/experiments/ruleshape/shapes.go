package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"

	"smart-campaign-composer/internal/segment"
)

// maxConditions is higher than in the application, because two separate "or"s
// have to be multiplied out in groups.
const maxConditions = 20

// gap is a reported part of the brief, with the condition that it points to.
type gap struct {
	Quote      string            `json:"quote"`
	Reason     segment.GapReason `json:"reason"`
	ReplacedBy *int              `json:"replaced_by"`
	replacedBy segment.Condition
}

type proposal struct {
	language string
	rule     expr
	gaps     []gap
}

// shape is one way to write a rule.
type shape struct {
	name   string
	prompt string
	schema func(segment.Vocabulary) schema // nil for the flat list, which was asked through the application
	// read also returns the conditions by the numbers that gaps refer to.
	read func(rule json.RawMessage) (expr, map[int]segment.Condition, error)
}

var shapes = []shape{
	{name: "flat", read: readFlat},
	{name: "groups", prompt: groupsPrompt, schema: groupsSchema, read: readGroups},
	{name: "groups-2", prompt: groups2Prompt, schema: groupsSchema, read: readGroups},
	{name: "groups-guarded", prompt: guardedPrompt, schema: guardedSchema, read: readGuarded},
	{name: "tree", prompt: treePrompt, schema: treeSchema, read: readTree},
}

func readFlat(data json.RawMessage) (expr, map[int]segment.Condition, error) {
	var rule struct{ Conditions []json.RawMessage }
	if err := strict(data, &rule); err != nil {
		return expr{}, nil, err
	}
	numbered := map[int]segment.Condition{}
	parts, err := readConditions(rule.Conditions, numbered)
	return all(parts...), numbered, err
}

// readGroups expects conditions that all customers meet, and groups of which
// they meet at least one.
func readGroups(data json.RawMessage) (expr, map[int]segment.Condition, error) {
	var rule struct {
		Conditions []json.RawMessage `json:"conditions"`
		AnyOf      []struct {
			Conditions []json.RawMessage `json:"conditions"`
		} `json:"any_of"`
	}
	if err := strict(data, &rule); err != nil {
		return expr{}, nil, err
	}
	numbered := map[int]segment.Condition{}
	parts, err := readConditions(rule.Conditions, numbered)
	if err != nil {
		return expr{}, nil, err
	}
	var groups []expr
	for i, group := range rule.AnyOf {
		if len(group.Conditions) == 0 {
			return expr{}, nil, fmt.Errorf("any_of[%d]: must not be empty", i)
		}
		conditions, err := readConditions(group.Conditions, numbered)
		if err != nil {
			return expr{}, nil, fmt.Errorf("any_of[%d]: %w", i, err)
		}
		groups = append(groups, all(conditions...))
	}
	if len(groups) > 0 {
		parts = append(parts, anyOf(groups...))
	}
	return all(parts...), numbered, nil
}

// readGuarded expects that the model also says whether it means everyone. An
// empty rule without that word is a rule that the model has lost.
func readGuarded(data json.RawMessage) (expr, map[int]segment.Condition, error) {
	var fields map[string]json.RawMessage
	var everyone *bool
	if err := json.Unmarshal(data, &fields); err != nil {
		return expr{}, nil, err
	}
	if err := json.Unmarshal(fields["everyone"], &everyone); err != nil || everyone == nil {
		return expr{}, nil, errors.New("everyone must be true or false")
	}
	delete(fields, "everyone")
	groups, err := json.Marshal(fields)
	if err != nil {
		return expr{}, nil, err
	}
	rule, numbered, err := readGroups(groups)
	if err == nil && *everyone && len(numbered) > 0 {
		err = errors.New("everyone is true, but the rule has conditions")
	}
	rule.lost = !*everyone && len(numbered) == 0
	return rule, numbered, err
}

func readConditions(encoded []json.RawMessage, numbered map[int]segment.Condition) ([]expr, error) {
	var parts []expr
	for i, data := range encoded {
		condition, err := decodeCondition(data)
		if err != nil {
			return nil, fmt.Errorf("conditions[%d]: %w", i, err)
		}
		numbered[len(numbered)] = condition
		parts = append(parts, leaf(condition))
	}
	return parts, nil
}

// readTree expects a list of nodes that name their parent. Zero is the top,
// where everything must be met.
func readTree(data json.RawMessage) (expr, map[int]segment.Condition, error) {
	var rule struct{ Nodes []map[string]json.RawMessage }
	if err := strict(data, &rule); err != nil {
		return expr{}, nil, err
	}
	children := map[int][]int{}
	nodes := map[int]map[string]json.RawMessage{}
	for i, node := range rule.Nodes {
		var id, parent int
		if json.Unmarshal(node["id"], &id) != nil || json.Unmarshal(node["parent"], &parent) != nil {
			return expr{}, nil, fmt.Errorf("nodes[%d]: id and parent must be numbers", i)
		}
		if id < 1 || nodes[id] != nil {
			return expr{}, nil, fmt.Errorf("nodes[%d]: id must be above 0 and unique", i)
		}
		delete(node, "id")
		delete(node, "parent")
		nodes[id] = node
		children[parent] = append(children[parent], id)
	}

	numbered := map[int]segment.Condition{}
	reached := 0
	var build func(id int) (expr, error)
	buildChildren := func(id int) ([]expr, error) {
		var parts []expr
		for _, child := range children[id] {
			part, err := build(child)
			if err != nil {
				return nil, err
			}
			parts = append(parts, part)
		}
		return parts, nil
	}
	build = func(id int) (expr, error) {
		reached++
		var nodeType string
		_ = json.Unmarshal(nodes[id]["type"], &nodeType)
		if nodeType == "all" || nodeType == "any" {
			parts, err := buildChildren(id)
			if err == nil && len(parts) == 0 {
				err = fmt.Errorf("node %d: a group must not be empty", id)
			}
			return expr{anyOf: nodeType == "any", parts: parts}, err
		}
		if len(children[id]) > 0 {
			return expr{}, fmt.Errorf("node %d: a condition cannot be a parent", id)
		}
		encoded, err := json.Marshal(nodes[id])
		if err != nil {
			return expr{}, err
		}
		condition, err := decodeCondition(encoded)
		if err != nil {
			return expr{}, fmt.Errorf("node %d: %w", id, err)
		}
		numbered[id] = condition
		return leaf(condition), nil
	}
	parts, err := buildChildren(0)
	if err == nil && reached != len(nodes) {
		err = errors.New("every node must lead to parent 0")
	}
	return all(parts...), numbered, err
}

// verify applies the checks of the application to an answer of any shape.
func (s shape) verify(answer []byte, vocabulary segment.Vocabulary) (proposal, error) {
	var decoded struct {
		Language    string          `json:"language"`
		Rule        json.RawMessage `json:"rule"`
		Unsupported []gap           `json:"unsupported"`
	}
	if err := strict(answer, &decoded); err != nil {
		return proposal{}, err
	}
	rule, numbered, err := s.read(decoded.Rule)
	if err != nil {
		return proposal{}, err
	}
	conditions := rule.conditions()
	if len(conditions) > maxConditions {
		return proposal{}, fmt.Errorf("must have at most %d conditions", maxConditions)
	}
	for condition := range slices.Values(conditions) {
		if err := (segment.Rule{Conditions: []segment.Condition{condition}}).Validate(vocabulary); err != nil {
			return proposal{}, err
		}
	}
	for i := range decoded.Unsupported {
		reported := &decoded.Unsupported[i]
		if reported.ReplacedBy == nil {
			continue
		}
		condition, known := numbered[*reported.ReplacedBy]
		if !known {
			return proposal{}, fmt.Errorf("unsupported[%d].replaced_by: must be the number of a condition or null", i)
		}
		reported.replacedBy = condition
	}
	if rule.lost && len(decoded.Unsupported) == 0 {
		return proposal{}, errors.New("everyone is false, but the rule has no conditions and nothing is unsupported")
	}
	return proposal{language: decoded.Language, rule: rule, gaps: decoded.Unsupported}, nil
}

func strict(data []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	return decoder.Decode(target)
}

// The schema below repeats llm/claude/segment_schema.go with other rules.

type schema = map[string]any

func groupsSchema(vocabulary segment.Vocabulary) schema {
	conditions := schema{"type": "array", "items": schema{"$ref": "#/$defs/condition"}}
	answer := answerSchema(object(schema{
		"conditions": conditions,
		"any_of":     array(object(schema{"conditions": conditions})),
	}, "conditions", "any_of"))
	answer["$defs"] = schema{"condition": schema{"anyOf": conditionSchemas(vocabulary, nil)}}
	return answer
}

func guardedSchema(vocabulary segment.Vocabulary) schema {
	answer := groupsSchema(vocabulary)
	conditions := schema{"type": "array", "items": schema{"$ref": "#/$defs/condition"}}
	answer["properties"].(ordered).values["rule"] = object(schema{
		"everyone":   schema{"type": "boolean"},
		"conditions": conditions,
		"any_of":     array(object(schema{"conditions": conditions})),
	}, "everyone", "conditions", "any_of")
	return answer
}

func treeSchema(vocabulary segment.Vocabulary) schema {
	place := schema{"id": schema{"type": "integer"}, "parent": schema{"type": "integer"}}
	group := object(merge(schema{"type": enum("all", "any")}, place), "id", "parent", "type")
	nodes := append([]schema{group}, conditionSchemas(vocabulary, place)...)
	return answerSchema(object(schema{"nodes": array(schema{"anyOf": nodes})}))
}

func answerSchema(rule schema) schema {
	// An "or" can be written in these shapes, so it is no reason for a gap.
	reasons := slices.DeleteFunc(slices.Clone(segment.GapReasons), func(r segment.GapReason) bool { return r == segment.Alternative })
	return object(schema{
		"language": schema{"type": "string"},
		"rule":     rule,
		"unsupported": array(object(schema{
			"quote":       schema{"type": "string"},
			"reason":      schema{"type": "string", "enum": reasons},
			"replaced_by": schema{"type": []string{"integer", "null"}},
		})),
	})
}

func conditionSchemas(vocabulary segment.Vocabulary, extra schema) []schema {
	days := schema{"type": "integer"}
	bound := schema{"type": []string{"integer", "null"}}
	bounds := object(schema{"min": bound, "max": bound})
	category := schema{"anyOf": []schema{enum(vocabulary.Categories...), {"type": "null"}}}
	condition := func(name string, properties schema) schema {
		properties = merge(properties, extra, schema{"type": enum(name)})
		if extra != nil {
			return object(properties, "id", "parent", "type")
		}
		return object(properties)
	}
	return []schema{
		condition("city", schema{"cities": array(enum(vocabulary.Cities...))}),
		condition("carts", schema{"count": bounds, "within_days": days, "category": category}),
		condition("orders", schema{"count": bounds, "within_days": days, "category": category}),
		condition("total_spent", schema{"amount_try": bounds, "within_days": days}),
		condition("membership", schema{"days": bounds}),
	}
}

// object puts some properties first and the others in alphabetical order. The
// model writes them in the order of the schema, so the order decides what it
// has to know before it goes on.
func object(properties schema, first ...string) schema {
	others := slices.DeleteFunc(slices.Sorted(maps.Keys(properties)), func(name string) bool { return slices.Contains(first, name) })
	names := slices.Concat(first, others)
	return schema{"type": "object", "properties": ordered{names, properties}, "required": names, "additionalProperties": false}
}

type ordered struct {
	names  []string
	values schema
}

func (o ordered) MarshalJSON() ([]byte, error) {
	var encoded bytes.Buffer
	for i, name := range o.names {
		value, err := json.Marshal(o.values[name])
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(&encoded, "%c%q:%s", "{,"[min(i, 1)], name, value)
	}
	encoded.WriteByte('}')
	return encoded.Bytes(), nil
}

func array(items schema) schema { return schema{"type": "array", "items": items} }

func enum(values ...string) schema { return schema{"type": "string", "enum": values} }

func merge(parts ...schema) schema {
	merged := schema{}
	for _, part := range parts {
		maps.Copy(merged, part)
	}
	return merged
}
