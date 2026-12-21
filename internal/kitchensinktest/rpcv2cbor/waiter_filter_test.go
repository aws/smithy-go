package rpcv2cbor

import (
	"context"
	"testing"
)

// ComponentsActive:
//
//	success: length(components[?state != 'ACTIVE']) == `0`
//	failure: components[?state == 'FAILED'].name anyStringEquals "primary"
//	failure: length(components[?state == 'FAILED']) > `1`
func TestWaiterFilterProjection(t *testing.T) {
	cases := map[string]struct {
		resps   []waiterResponse
		wantErr string
	}{
		"all active": {
			resps: []waiterResponse{ok(`{"components":[{"name":"a","state":"ACTIVE"},{"name":"b","state":"ACTIVE"}]}`)},
		},
		"no components": {
			resps: []waiterResponse{ok(`{}`)},
		},
		// A filter followed by a field (aws/smithy-go#764).
		"filter then field matches": {
			resps:   []waiterResponse{ok(`{"components":[{"name":"a","state":"ACTIVE"},{"name":"primary","state":"FAILED"}]}`)},
			wantErr: "waiter state transitioned to Failure",
		},
		"filter then field does not match": {
			resps: []waiterResponse{
				ok(`{"components":[{"name":"a","state":"ACTIVE"},{"name":"secondary","state":"FAILED"}]}`),
				ok(`{"components":[{"name":"a","state":"ACTIVE"},{"name":"secondary","state":"ACTIVE"}]}`),
			},
		},
		"field matches but filter excludes it": {
			resps: []waiterResponse{
				ok(`{"components":[{"name":"primary","state":"CREATING"}]}`),
				ok(`{"components":[{"name":"primary","state":"ACTIVE"}]}`),
			},
		},
		"length of filter": {
			resps:   []waiterResponse{ok(`{"components":[{"name":"a","state":"FAILED"},{"name":"b","state":"FAILED"}]}`)},
			wantErr: "waiter state transitioned to Failure",
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			svc, calls := newWaiterTestClient(t, c.resps...)
			err := NewComponentsActiveWaiter(svc).Wait(context.Background(), &DescribeWidgetInput{}, waiterTestMaxWait,
				func(o *ComponentsActiveWaiterOptions) {
					o.MinDelay = waiterTestDelay
					o.MaxDelay = waiterTestDelay
				})
			checkWaiterOutcome(t, err, c.wantErr, *calls, len(c.resps))
		})
	}
}
