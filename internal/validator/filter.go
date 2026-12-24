// Copyright The Miniflux Authors. Modified by The sss Authors.
// SPDX-License-Identifier: Apache-2.0

package validator

import (
	"fmt"
	"strings"

	"sss/internal/reader/filter"
)

// IsValidFilterRules validates block or keep filter rules the way the filter applies them; filterType is "block" or "keep".
func IsValidFilterRules(filterEntryRules string, filterType string) error {
	ruleErrors := filter.ValidateRules(filterEntryRules)
	if len(ruleErrors) == 0 {
		return nil
	}

	kind := strings.ToUpper(filterType[:1]) + filterType[1:]
	ruleError := ruleErrors[0]
	switch ruleError.Kind {
	case filter.RuleErrMissingSeparator:
		return fmt.Errorf("Invalid %s rule: rule #%d's pattern is required to be separated by a '='", kind, ruleError.Line)
	case filter.RuleErrEmptyPattern:
		return fmt.Errorf("Invalid %s rule: rule #%d's pattern is not provided", kind, ruleError.Line)
	case filter.RuleErrInvalidRegex:
		return fmt.Errorf("Invalid %s rule: rule #%d's pattern is not a valid regex", kind, ruleError.Line)
	case filter.RuleErrInvalidDate:
		return fmt.Errorf("Invalid %s rule: rule #%d's pattern is not a valid date filter (future, before:YYYY-MM-DD, after:YYYY-MM-DD, between:YYYY-MM-DD,YYYY-MM-DD or max-age:30d)", kind, ruleError.Line)
	default:
		return fmt.Errorf("Invalid %s rule: rule #%d is missing a valid field name (Options: '%s')", kind, ruleError.Line, strings.Join(filter.FieldNames(), "', '"))
	}
}
