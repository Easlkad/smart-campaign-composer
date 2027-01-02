package campaign

import (
	"errors"
	"reflect"
	"slices"

	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/validation"
)

// keepInstructions lets a person remove instructions, but not write any: only an
// accepted proposal has shown what an instruction does.
func keepInstructions(chosen, current []compose.Instruction) ([]compose.Instruction, error) {
	if chosen == nil {
		return append([]compose.Instruction{}, current...), nil
	}
	left := slices.Clone(current)
	for _, instruction := range chosen {
		place := slices.IndexFunc(left, func(known compose.Instruction) bool { return reflect.DeepEqual(known, instruction) })
		if place < 0 {
			var problems validation.Problems
			problems.AddCoded("instructions", "instruction", "", "may only be removed")
			return nil, errors.Join(ErrInvalidContent, problems.Err())
		}
		// What stands before it was removed, so the order stays the same.
		left = left[place+1:]
	}
	return chosen, nil
}
