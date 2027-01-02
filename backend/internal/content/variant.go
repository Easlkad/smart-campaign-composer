package content

import "slices"

// Variant tells the two texts of an A/B test apart. Without a test every text
// is A.
type Variant string

const (
	A Variant = "a"
	B Variant = "b"
)

func (v Variant) Known() bool { return v == A || v == B }

// Angle is the reason that text B gives the customer to react. It is not the
// tone, which the brief decides for both texts.
type Angle string

const (
	Benefit   Angle = "benefit"
	Curiosity Angle = "curiosity"
	Urgency   Angle = "urgency"
	Reminder  Angle = "reminder"
)

// Angles lists every angle.
var Angles = []Angle{Benefit, Curiosity, Urgency, Reminder}

func (a Angle) Known() bool { return slices.Contains(Angles, a) }
