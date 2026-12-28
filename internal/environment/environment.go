// Package environment reads the program's environment variables.
package environment

import "os"

// Variables reads environment variables.
type Variables struct{}

// NewVariables returns a Variables.
func NewVariables() *Variables {
	return &Variables{}
}

// Value gives the value of the variable called name, which is nothing when it
// isn't set.
func (v *Variables) Value(name string) string {
	return os.Getenv(name)
}
