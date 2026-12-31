package rpcv2cbor

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	smithy "github.com/aws/smithy-go"
	"github.com/aws/smithy-go/middleware"
	"github.com/aws/smithy-go/ptr"
)

// Model: codegen/smithy-go-kitchensink-test/model/eventstream.smithy

var eventStreamCalls = map[string]func(context.Context, *Client, ...func(*Options)) error{
	"SubscribeItems": func(ctx context.Context, c *Client, optFns ...func(*Options)) error {
		_, err := c.SubscribeItems(ctx, &SubscribeItemsInput{Id: ptr.String("item-1")}, optFns...)
		return err
	},
	"ChatItems": func(ctx context.Context, c *Client, optFns ...func(*Options)) error {
		_, err := c.ChatItems(ctx, &ChatItemsInput{}, optFns...)
		return err
	},
}

// callWithTimeout fails the test if call blocks, so a hang is reported here
// rather than by the test binary's timeout.
func callWithTimeout(t *testing.T, call func() error) error {
	t.Helper()

	done := make(chan error, 1)
	go func() { done <- call() }()

	select {
	case err := <-done:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("operation did not return")
		return nil
	}
}

// finalizeStub adds a middleware at the start of the Finalize step which returns
// err without calling the rest of the stack.
func finalizeStub(err error) func(*Options) {
	return func(o *Options) {
		o.APIOptions = append(o.APIOptions, func(stack *middleware.Stack) error {
			return stack.Finalize.Add(middleware.FinalizeMiddlewareFunc("stub",
				func(context.Context, middleware.FinalizeInput, middleware.FinalizeHandler) (
					middleware.FinalizeOutput, middleware.Metadata, error,
				) {
					return middleware.FinalizeOutput{}, middleware.Metadata{}, err
				}), middleware.Before)
		})
	}
}

func TestEventStream_ErrorBeforeSend(t *testing.T) {
	for name, call := range eventStreamCalls {
		t.Run(name, func(t *testing.T) {
			client, req := newTestClient(t, 200, nil)
			expect := errors.New("failed before send")

			err := callWithTimeout(t, func() error {
				return call(context.Background(), client, finalizeStub(expect))
			})

			if !errors.Is(err, expect) {
				t.Errorf("expect %v, got %v", expect, err)
			}
			if req.Method != "" {
				t.Errorf("expect no request to be sent")
			}
		})
	}
}

func TestEventStream_ValidationError(t *testing.T) {
	client, req := newTestClient(t, 200, nil)

	err := callWithTimeout(t, func() error {
		_, err := client.SubscribeItems(context.Background(), &SubscribeItemsInput{})
		return err
	})

	var invalid smithy.InvalidParamsError
	if !errors.As(err, &invalid) {
		t.Errorf("expect InvalidParamsError, got %v", err)
	}
	if req.Method != "" {
		t.Errorf("expect no request to be sent")
	}
}

func TestEventStream_NoOutputAndNoError(t *testing.T) {
	for name, call := range eventStreamCalls {
		t.Run(name, func(t *testing.T) {
			client, _ := newTestClient(t, 200, nil)

			err := callWithTimeout(t, func() error {
				return call(context.Background(), client, finalizeStub(nil))
			})

			if err == nil || !strings.Contains(err.Error(), "none was found") {
				t.Fatalf("expect missing output error, got %v", err)
			}
			if strings.Contains(err.Error(), "%!") {
				t.Errorf("expect no formatting verb errors, got %v", err)
			}
		})
	}
}
