package rpcv2cbor

import (
	"context"
	"testing"
)

// ComponentsSettled:
//
//	success: length(components[?state == 'CREATING' || state == 'UPDATING']) == `0`
//	failure: length(components[?state == 'FAILED' && name == 'primary']) > `0`
func TestWaiterBooleanOperators(t *testing.T) {
	cases := map[string]struct {
		resps   []waiterResponse
		wantErr string
	}{
		"nothing in progress": {
			resps: []waiterResponse{ok(`{"components":[{"name":"a","state":"ACTIVE"},{"name":"b","state":"FAILED"}]}`)},
		},
		"left side of or": {
			resps: []waiterResponse{
				ok(`{"components":[{"name":"a","state":"CREATING"}]}`),
				ok(`{"components":[{"name":"a","state":"ACTIVE"}]}`),
			},
		},
		"right side of or": {
			resps: []waiterResponse{
				ok(`{"components":[{"name":"a","state":"UPDATING"}]}`),
				ok(`{"components":[{"name":"a","state":"ACTIVE"}]}`),
			},
		},
		"both sides of and": {
			resps:   []waiterResponse{ok(`{"components":[{"name":"primary","state":"FAILED"},{"name":"b","state":"UPDATING"}]}`)},
			wantErr: "waiter state transitioned to Failure",
		},
		"only left side of and": {
			resps: []waiterResponse{
				ok(`{"components":[{"name":"secondary","state":"FAILED"},{"name":"b","state":"UPDATING"}]}`),
				ok(`{"components":[{"name":"secondary","state":"FAILED"},{"name":"b","state":"ACTIVE"}]}`),
			},
		},
		"only right side of and": {
			resps: []waiterResponse{
				ok(`{"components":[{"name":"primary","state":"UPDATING"}]}`),
				ok(`{"components":[{"name":"primary","state":"ACTIVE"}]}`),
			},
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			svc, calls := newWaiterTestClient(t, c.resps...)
			err := NewComponentsSettledWaiter(svc).Wait(context.Background(), &DescribeWidgetInput{}, waiterTestMaxWait,
				func(o *ComponentsSettledWaiterOptions) {
					o.MinDelay = waiterTestDelay
					o.MaxDelay = waiterTestDelay
				})
			checkWaiterOutcome(t, err, c.wantErr, *calls, len(c.resps))
		})
	}
}
