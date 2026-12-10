package rpcv2cbor

import (
	"context"
	"errors"
	"reflect"
	"testing"

	smithy "github.com/aws/smithy-go"
	"github.com/aws/smithy-go/encoding/cbor"
	"github.com/aws/smithy-go/internal/kitchensinktest/rpcv2cbor/types"
	"github.com/aws/smithy-go/ptr"
)

// Model: codegen/smithy-go-kitchensink-test/model/getitem.smithy

func TestGetItem_Success(t *testing.T) {
	client, req := newTestClient(t, 200, cbor.Map{
		"id":    cbor.String("item-1"),
		"name":  cbor.String("widget"),
		"count": cbor.Uint(3),
		"tags":  cbor.List{cbor.String("a"), cbor.String("b")},
		"attributes": cbor.Map{
			"size": cbor.String("large"),
		},
		"details": cbor.Map{
			"color":  cbor.String("red"),
			"weight": cbor.Float64(1.5),
		},
	})

	out, err := client.GetItem(context.Background(), &GetItemInput{
		Id: ptr.String("item-1"),
	})
	if err != nil {
		t.Fatalf("GetItem: %v", err)
	}

	// The request on the wire follows rpcv2Cbor.
	if expect, actual := "POST", req.Method; expect != actual {
		t.Errorf("method: expect %q, got %q", expect, actual)
	}
	if expect, actual := "/service/KitchenSink/operation/GetItem", req.Path; expect != actual {
		t.Errorf("path: expect %q, got %q", expect, actual)
	}
	if expect, actual := "rpc-v2-cbor", req.Header.Get("Smithy-Protocol"); expect != actual {
		t.Errorf("Smithy-Protocol header: expect %q, got %q", expect, actual)
	}
	if expect, actual := "application/cbor", req.Header.Get("Content-Type"); expect != actual {
		t.Errorf("Content-Type header: expect %q, got %q", expect, actual)
	}
	body := decodeCBORMap(t, req.Body)
	if expect, actual := (cbor.Map{"id": cbor.String("item-1")}), body; !reflect.DeepEqual(expect, actual) {
		t.Errorf("request body: expect %#v, got %#v", expect, actual)
	}

	// The response is deserialized into the generated output type.
	if expect, actual := "item-1", ptr.ToString(out.Id); expect != actual {
		t.Errorf("Id: expect %q, got %q", expect, actual)
	}
	if expect, actual := "widget", ptr.ToString(out.Name); expect != actual {
		t.Errorf("Name: expect %q, got %q", expect, actual)
	}
	if expect, actual := int32(3), ptr.ToInt32(out.Count); expect != actual {
		t.Errorf("Count: expect %d, got %d", expect, actual)
	}
	if expect, actual := []string{"a", "b"}, out.Tags; !reflect.DeepEqual(expect, actual) {
		t.Errorf("Tags: expect %v, got %v", expect, actual)
	}
	if expect, actual := map[string]string{"size": "large"}, out.Attributes; !reflect.DeepEqual(expect, actual) {
		t.Errorf("Attributes: expect %v, got %v", expect, actual)
	}
	if out.Details == nil {
		t.Fatalf("Details: expect non-nil")
	}
	if expect, actual := "red", ptr.ToString(out.Details.Color); expect != actual {
		t.Errorf("Details.Color: expect %q, got %q", expect, actual)
	}
	if expect, actual := 1.5, ptr.ToFloat64(out.Details.Weight); expect != actual {
		t.Errorf("Details.Weight: expect %v, got %v", expect, actual)
	}
}

func TestGetItem_ModeledError(t *testing.T) {
	client, _ := newTestClient(t, 400, cbor.Map{
		"__type":  cbor.String("smithy.go.kitchensinktest#ItemNotFound"),
		"message": cbor.String("no such item"),
		"id":      cbor.String("missing"),
	})

	_, err := client.GetItem(context.Background(), &GetItemInput{
		Id: ptr.String("missing"),
	})
	if err == nil {
		t.Fatal("expect error, got none")
	}

	var notFound *types.ItemNotFound
	if !errors.As(err, &notFound) {
		t.Fatalf("expect *types.ItemNotFound, got %T: %v", err, err)
	}
	if expect, actual := "no such item", notFound.ErrorMessage(); expect != actual {
		t.Errorf("ErrorMessage: expect %q, got %q", expect, actual)
	}
	if expect, actual := "missing", ptr.ToString(notFound.Id); expect != actual {
		t.Errorf("Id: expect %q, got %q", expect, actual)
	}
	if expect, actual := "ItemNotFound", notFound.ErrorCode(); expect != actual {
		t.Errorf("ErrorCode: expect %q, got %q", expect, actual)
	}
	if expect, actual := smithy.FaultClient, notFound.ErrorFault(); expect != actual {
		t.Errorf("ErrorFault: expect %v, got %v", expect, actual)
	}
}

func TestGetItem_UnmodeledError(t *testing.T) {
	client, _ := newTestClient(t, 500, cbor.Map{
		"__type":  cbor.String("smithy.go.kitchensinktest#SomethingElse"),
		"message": cbor.String("boom"),
	})

	_, err := client.GetItem(context.Background(), &GetItemInput{
		Id: ptr.String("item-1"),
	})

	var notFound *types.ItemNotFound
	if errors.As(err, &notFound) {
		t.Fatalf("expect unmodeled error not to match *types.ItemNotFound")
	}
	var apiErr smithy.APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expect smithy.APIError, got %T: %v", err, err)
	}
	if expect, actual := "SomethingElse", apiErr.ErrorCode(); expect != actual {
		t.Errorf("ErrorCode: expect %q, got %q", expect, actual)
	}
	if expect, actual := "boom", apiErr.ErrorMessage(); expect != actual {
		t.Errorf("ErrorMessage: expect %q, got %q", expect, actual)
	}
}

func TestGetItem_MissingRequiredMember(t *testing.T) {
	client, req := newTestClient(t, 200, cbor.Map{})

	_, err := client.GetItem(context.Background(), &GetItemInput{})

	// Generated validators return the error by value.
	var invalid smithy.InvalidParamsError
	if !errors.As(err, &invalid) {
		t.Fatalf("expect smithy.InvalidParamsError, got %T: %v", err, err)
	}
	if expect, actual := 1, invalid.Len(); expect != actual {
		t.Errorf("invalid params: expect %d, got %d: %v", expect, actual, invalid)
	}
	if req.Method != "" {
		t.Errorf("expect no request to be sent, got %s %s", req.Method, req.Path)
	}
}
