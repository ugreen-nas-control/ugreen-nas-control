// Package lazy keeps one tool's setup out of the other tools in the multicall binary.
package lazy

import (
	"regexp"
	"sync"
)

// Regexp compiles a constant pattern once, on first use. LED activity helpers
// in particular start often and never use the profile or diagnostic parsers.
func Regexp(pattern string) func() *regexp.Regexp {
	return sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(pattern) })
}
