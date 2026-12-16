package rpcv2cbor

import (
	"context"
	"testing"
)

// TagsApplied:
//
//	success: attributes.*.state allStringEquals "APPLIED"
//	failure: components[].tags[] anyStringEquals "rejected"
func TestWaiterProjections(t *testing.T) {
	cases := map[string]struct {
		resps   []waiterResponse
		wantErr string
	}{
		"object projection, all match": {
			resps: []waiterResponse{ok(`{"attributes":{"a":{"state":"APPLIED"},"b":{"state":"APPLIED"}}}`)},
		},
		"object projection, one does not match": {
			resps: []waiterResponse{
				ok(`{"attributes":{"a":{"state":"APPLIED"},"b":{"state":"PENDING"}}}`),
				ok(`{"attributes":{"a":{"state":"APPLIED"},"b":{"state":"APPLIED"}}}`),
			},
		},
		// allStringEquals is false for an empty result.
		"object projection, empty map": {
			resps: []waiterResponse{
				ok(`{"attributes":{}}`),
				ok(`{"attributes":{"a":{"state":"APPLIED"}}}`),
			},
		},
		"flattened list projection, one matches": {
			resps:   []waiterResponse{ok(`{"components":[{"tags":["ok"]},{"tags":["ok","rejected"]}]}`)},
			wantErr: "waiter state transitioned to Failure",
		},
		"flattened list projection, none match": {
			resps: []waiterResponse{
				ok(`{"components":[{"tags":["ok"]},{}]}`),
				ok(`{"attributes":{"a":{"state":"APPLIED"}}}`),
			},
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			svc, calls := newWaiterTestClient(t, c.resps...)
			err := NewTagsAppliedWaiter(svc).Wait(context.Background(), &DescribeWidgetInput{}, waiterTestMaxWait,
				func(o *TagsAppliedWaiterOptions) {
					o.MinDelay = waiterTestDelay
					o.MaxDelay = waiterTestDelay
				})
			checkWaiterOutcome(t, err, c.wantErr, *calls, len(c.resps))
		})
	}
}
