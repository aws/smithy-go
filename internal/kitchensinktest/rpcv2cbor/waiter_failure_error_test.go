package rpcv2cbor

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/aws/smithy-go"
	"github.com/aws/smithy-go/internal/kitchensinktest/rpcv2cbor/types"
)

func waitWidgetReady(t *testing.T, resps ...waiterResponse) (error, int) {
	t.Helper()
	svc, calls := newWaiterTestClient(t, resps...)
	err := NewWidgetReadyWaiter(svc).Wait(context.Background(), &DescribeWidgetInput{}, waiterTestMaxWait,
		func(o *WidgetReadyWaiterOptions) {
			o.MinDelay = waiterTestDelay
			o.MaxDelay = waiterTestDelay
		})
	return err, *calls
}

// Failure acceptors with a message include the evaluated message in the error.
func TestWaiterFailureMessage(t *testing.T) {
	cases := map[string]struct {
		resps   []waiterResponse
		wantErr string
	}{
		"string member": {
			resps:   []waiterResponse{ok(`{"status":"FAILED","statusReason":"disk full"}`)},
			wantErr: "waiter state transitioned to Failure: disk full",
		},
		"string member not set": {
			resps:   []waiterResponse{ok(`{"status":"FAILED"}`)},
			wantErr: "waiter state transitioned to Failure",
		},
		"string member empty": {
			resps:   []waiterResponse{ok(`{"status":"FAILED","statusReason":""}`)},
			wantErr: "waiter state transitioned to Failure",
		},
		"list of strings is joined": {
			resps:   []waiterResponse{ok(`{"status":"DEGRADED","reasons":["node 1 down","node 2 down"]}`)},
			wantErr: "waiter state transitioned to Failure: node 1 down; node 2 down",
		},
		"empty list elements are skipped": {
			resps:   []waiterResponse{ok(`{"status":"DEGRADED","reasons":["","node 2 down"]}`)},
			wantErr: "waiter state transitioned to Failure: node 2 down",
		},
		"null and empty sparse list elements are skipped": {
			resps:   []waiterResponse{ok(`{"status":"IMPAIRED","impairments":[null,"","fan 3 slow"]}`)},
			wantErr: "waiter state transitioned to Failure: fan 3 slow",
		},
		"sparse list of only null elements": {
			resps:   []waiterResponse{ok(`{"status":"IMPAIRED","impairments":[null]}`)},
			wantErr: "waiter state transitioned to Failure",
		},
		"list of strings not set": {
			resps:   []waiterResponse{ok(`{"status":"DEGRADED"}`)},
			wantErr: "waiter state transitioned to Failure",
		},
		"literal": {
			resps:   []waiterResponse{ok(`{"status":"DELETED"}`)},
			wantErr: "waiter state transitioned to Failure: widget was deleted",
		},
		"retry then failure": {
			resps: []waiterResponse{
				ok(`{"status":"UPDATING"}`),
				ok(`{"status":"FAILED","statusReason":"disk full"}`),
			},
			wantErr: "waiter state transitioned to Failure: disk full",
		},
		"success": {
			resps: []waiterResponse{ok(`{"status":"READY","statusReason":"ignored"}`)},
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			err, calls := waitWidgetReady(t, c.resps...)
			checkWaiterOutcome(t, err, c.wantErr, calls, len(c.resps))
		})
	}
}

// errorType failure acceptors wrap the matched operation error.
func TestWaiterFailureWrapsError(t *testing.T) {
	t.Run("modeled error", func(t *testing.T) {
		err, calls := waitWidgetReady(t, apiError("WidgetFailed", "widget exploded"))
		checkFailurePrefix(t, err, calls)

		var widgetFailed *types.WidgetFailed
		if !errors.As(err, &widgetFailed) {
			t.Fatalf("expected errors.As to find *types.WidgetFailed in %v", err)
		}
		if got := widgetFailed.ErrorMessage(); got != "widget exploded" {
			t.Errorf("expected message %q, got %q", "widget exploded", got)
		}
	})

	t.Run("unmodeled error", func(t *testing.T) {
		err, calls := waitWidgetReady(t, apiError("UnmodeledFailure", "something else"))
		checkFailurePrefix(t, err, calls)

		var apiErr smithy.APIError
		if !errors.As(err, &apiErr) {
			t.Fatalf("expected errors.As to find smithy.APIError in %v", err)
		}
		if got := apiErr.ErrorCode(); got != "UnmodeledFailure" {
			t.Errorf("expected error code %q, got %q", "UnmodeledFailure", got)
		}
	})

	t.Run("other errors are not failure states", func(t *testing.T) {
		err, calls := waitWidgetReady(t, apiError("ThrottlingException", "slow down"))
		if err == nil || strings.Contains(err.Error(), "waiter state transitioned to Failure") {
			t.Fatalf("expected the operation error, got %v", err)
		}
		if calls != 1 {
			t.Errorf("expected 1 attempt, got %d", calls)
		}
	})
}

func checkFailurePrefix(t *testing.T, err error, calls int) {
	t.Helper()
	if err == nil {
		t.Fatal("expected failure, got success")
	}
	if !strings.HasPrefix(err.Error(), "waiter state transitioned to Failure: ") {
		t.Errorf("expected waiter failure error, got %v", err)
	}
	if calls != 1 {
		t.Errorf("expected 1 attempt, got %d", calls)
	}
}
