package segment

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
)

const typeKey = "type"

var decoders = map[string]func([]byte) (Condition, error){
	City{}.Type():       decodeAs[City],
	Carts{}.Type():      decodeAs[Carts],
	Orders{}.Type():     decodeAs[Orders],
	TotalSpent{}.Type(): decodeAs[TotalSpent],
	Membership{}.Type(): decodeAs[Membership],
}

type ruleJSON struct {
	Conditions []json.RawMessage `json:"conditions"`
	AnyOf      []groupJSON       `json:"any_of,omitempty"`
}

type groupJSON struct {
	Conditions []json.RawMessage `json:"conditions"`
}

// UnmarshalJSON rejects unknown condition types and unknown fields: ignoring
// them would silently target a different audience than the one described.
func (r *Rule) UnmarshalJSON(data []byte) error {
	var raw ruleJSON
	if err := decodeStrict(data, &raw); err != nil {
		return err
	}
	conditions, err := decodeConditions(raw.Conditions)
	if err != nil {
		return err
	}
	var groups []Group
	for i, rawGroup := range raw.AnyOf {
		group, err := decodeConditions(rawGroup.Conditions)
		if err != nil {
			return fmt.Errorf("any_of[%d].%w", i, err)
		}
		groups = append(groups, Group{Conditions: group})
	}
	if len(groups) == 1 && len(groups[0].Conditions) > 0 {
		// At least one of one group is simply that group.
		conditions, groups = append(conditions, groups[0].Conditions...), nil
	}
	*r = Rule{Conditions: conditions, AnyOf: groups}
	return nil
}

// MarshalJSON leaves the groups out when there are none, so a rule without
// them looks as it did before groups existed.
func (r Rule) MarshalJSON() ([]byte, error) {
	conditions, err := encodeConditions(r.Conditions)
	if err != nil {
		return nil, err
	}
	raw := ruleJSON{Conditions: conditions}
	for _, group := range r.AnyOf {
		conditions, err := encodeConditions(group.Conditions)
		if err != nil {
			return nil, err
		}
		raw.AnyOf = append(raw.AnyOf, groupJSON{Conditions: conditions})
	}
	return json.Marshal(raw)
}

func decodeConditions(raw []json.RawMessage) ([]Condition, error) {
	if raw == nil {
		return nil, errors.New("conditions is required")
	}
	conditions := make([]Condition, 0, len(raw))
	for i, rawCondition := range raw {
		condition, err := decodeCondition(rawCondition)
		if err != nil {
			return nil, fmt.Errorf("conditions[%d]: %w", i, err)
		}
		conditions = append(conditions, condition)
	}
	return conditions, nil
}

func encodeConditions(conditions []Condition) ([]json.RawMessage, error) {
	raw := make([]json.RawMessage, 0, len(conditions))
	for _, condition := range conditions {
		encoded, err := encodeCondition(condition)
		if err != nil {
			return nil, err
		}
		raw = append(raw, encoded)
	}
	return raw, nil
}

func decodeCondition(data []byte) (Condition, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return nil, err
	}

	var conditionType string
	if err := json.Unmarshal(fields[typeKey], &conditionType); err != nil {
		return nil, errors.New("type must be a string")
	}
	decode, known := decoders[conditionType]
	if !known {
		return nil, fmt.Errorf("unknown condition type %q", conditionType)
	}

	delete(fields, typeKey)
	withoutType, err := json.Marshal(fields)
	if err != nil {
		return nil, err
	}
	return decode(withoutType)
}

func encodeCondition(condition Condition) (json.RawMessage, error) {
	encoded, err := json.Marshal(condition)
	if err != nil {
		return nil, err
	}
	var fields map[string]any
	if err := json.Unmarshal(encoded, &fields); err != nil {
		return nil, err
	}
	fields[typeKey] = condition.Type()
	return json.Marshal(fields)
}

func decodeAs[T Condition](data []byte) (Condition, error) {
	var condition T
	if err := decodeStrict(data, &condition); err != nil {
		return nil, err
	}
	return condition, nil
}

func decodeStrict(data []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	return decoder.Decode(target)
}
