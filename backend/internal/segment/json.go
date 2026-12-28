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
}

// UnmarshalJSON rejects unknown condition types and unknown fields: ignoring
// them would silently target a different audience than the one described.
func (r *Rule) UnmarshalJSON(data []byte) error {
	var raw ruleJSON
	if err := decodeStrict(data, &raw); err != nil {
		return err
	}
	if raw.Conditions == nil {
		return errors.New("conditions is required")
	}

	conditions := make([]Condition, 0, len(raw.Conditions))
	for i, rawCondition := range raw.Conditions {
		condition, err := decodeCondition(rawCondition)
		if err != nil {
			return fmt.Errorf("conditions[%d]: %w", i, err)
		}
		conditions = append(conditions, condition)
	}
	r.Conditions = conditions
	return nil
}

func (r Rule) MarshalJSON() ([]byte, error) {
	raw := ruleJSON{Conditions: make([]json.RawMessage, 0, len(r.Conditions))}
	for _, condition := range r.Conditions {
		encoded, err := encodeCondition(condition)
		if err != nil {
			return nil, err
		}
		raw.Conditions = append(raw.Conditions, encoded)
	}
	return json.Marshal(raw)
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
