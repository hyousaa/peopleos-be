package usecase

import (
	"errors"
	"testing"

	"github.com/hyousaa/peopleos-be/internal/modules/workflow/domain"
)

func TestParseRule(t *testing.T) {
	cases := []struct {
		rule string
		kind string
		want error
	}{
		{"manager", "manager", nil},
		{"role:HR Administrator", "role", nil},
		{"user:11111111-1111-4111-8111-111111111111", "user", nil},
		{"role:", "", domain.ErrRuleInvalid},
		{"user:", "", domain.ErrRuleInvalid},
		{"anyone", "", domain.ErrRuleInvalid},
		{"", "", domain.ErrRuleInvalid},
	}
	for _, tc := range cases {
		kind, _, err := ParseRule(tc.rule)
		if tc.want != nil {
			if !errors.Is(err, tc.want) {
				t.Fatalf("%q: err = %v", tc.rule, err)
			}
			continue
		}
		if err != nil || kind != tc.kind {
			t.Fatalf("%q: kind = %q err = %v", tc.rule, kind, err)
		}
	}
}
