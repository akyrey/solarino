package fronius

import "testing"

func TestCondition(t *testing.T) {
	number := func(n int) *int { return &n }
	power := func(w float64) *float64 { return &w }
	for name, c := range map[string]struct {
		live Live
		want Condition
	}{
		"producing":         {Live{StatusCode: number(7), ErrorCode: number(0), PowerW: power(45)}, ConditionProducing},
		"running, no power": {Live{StatusCode: number(7), ErrorCode: number(0), PowerW: power(0)}, ConditionIdle},
		"dusk":              {Live{StatusCode: number(3), ErrorCode: number(306)}, ConditionIdle},
		"dawn":              {Live{StatusCode: number(2), ErrorCode: number(307)}, ConditionIdle},
		"error code":        {Live{StatusCode: number(7), ErrorCode: number(482), PowerW: power(45)}, ConditionFault},
		"error status":      {Live{StatusCode: number(10), ErrorCode: number(0)}, ConditionFault},
		"nothing reported":  {Live{}, ConditionIdle},
	} {
		if got := c.live.Condition(); got != c.want {
			t.Errorf("%s: got %s, want %s", name, got, c.want)
		}
	}
}
