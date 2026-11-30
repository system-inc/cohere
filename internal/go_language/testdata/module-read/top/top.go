// Package top switches over sealing's Value naming Number alone, which is a finding only while sealing is a package
// of top's own module.
package top

import "example.com/moduleread/sealing"

// Kind names the kind of value.
func Kind(value sealing.Value) string {
	switch value.(type) {
	case sealing.Number:
		return "number"
	}
	return "other"
}
