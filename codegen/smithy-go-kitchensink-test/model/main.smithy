$version: "2.0"

namespace smithy.go.kitchensinktest

// A small service whose generated Go client is checked in at
// internal/kitchensinktest/rpcv2cbor and exercised by the hand-written
// _test.go files there.
//
// To cover a new codegen feature area, add a model file next to this one,
// add its operations to this service, regenerate (cd codegen && ./gradlew build)
// and add a matching _test.go file.
@smithy.protocols#rpcv2Cbor
service KitchenSink {
    version: "2025-01-01"
    operations: [
        GetItem
        SubscribeItems
        ChatItems
    ]
}
