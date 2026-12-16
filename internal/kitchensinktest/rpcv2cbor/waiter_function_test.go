package rpcv2cbor

import (
	"context"
	"testing"
)

// ReplicasInService, the shape of auto-scaling's GroupInService:
//
//	success: contains(components[].[length(replicas[?state == 'InService']) >= minReplicas][], `false`) == false
//	retry:   the same expression == true
func TestWaiterFunctions(t *testing.T) {
	cases := map[string]struct {
		resps []waiterResponse
	}{
		"every component has enough replicas": {
			resps: []waiterResponse{ok(`{"components":[
				{"minReplicas":2,"replicas":[{"state":"InService"},{"state":"InService"}]},
				{"minReplicas":1,"replicas":[{"state":"InService"},{"state":"Pending"}]}]}`)},
		},
		"one component short, then in service": {
			resps: []waiterResponse{
				ok(`{"components":[
					{"minReplicas":2,"replicas":[{"state":"InService"},{"state":"InService"}]},
					{"minReplicas":2,"replicas":[{"state":"InService"},{"state":"Pending"}]}]}`),
				ok(`{"components":[
					{"minReplicas":2,"replicas":[{"state":"InService"},{"state":"InService"}]},
					{"minReplicas":2,"replicas":[{"state":"InService"},{"state":"InService"}]}]}`),
			},
		},
		"no replicas and minReplicas 0": {
			resps: []waiterResponse{ok(`{"components":[{"minReplicas":0}]}`)},
		},
		// A missing minReplicas compares as 0.
		"minReplicas not set": {
			resps: []waiterResponse{ok(`{"components":[{"replicas":[{"state":"Pending"}]}]}`)},
		},
		"no components": {
			resps: []waiterResponse{ok(`{}`)},
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			svc, calls := newWaiterTestClient(t, c.resps...)
			err := NewReplicasInServiceWaiter(svc).Wait(context.Background(), &DescribeWidgetInput{}, waiterTestMaxWait,
				func(o *ReplicasInServiceWaiterOptions) {
					o.MinDelay = waiterTestDelay
					o.MaxDelay = waiterTestDelay
				})
			checkWaiterOutcome(t, err, "", *calls, len(c.resps))
		})
	}
}
