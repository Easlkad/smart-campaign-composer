package account

// DemoUser has a password that everybody can read in the README.
type DemoUser struct {
	User
	Password string
}

// DemoPrefix is reserved, so switching the demo off disables nobody else.
const DemoPrefix = "demo-"

var DemoUsers = []DemoUser{
	{User{Username: DemoPrefix + "pazarlama", Name: "Demo Pazarlamacı", Role: Marketer}, "demo-pazarlama"},
	{User{Username: DemoPrefix + "onay", Name: "Demo Onaylayıcı", Role: Approver}, "demo-onay"},
}
