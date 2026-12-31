$version: "2.0"

namespace smithy.go.kitchensinktest

// Event stream operations that fail before a request is sent.
// Tested by internal/kitchensinktest/rpcv2cbor/eventstream_test.go.
operation SubscribeItems {
    input := {
        @required
        id: String
    }

    output := {
        events: ItemEvents
    }
}

operation ChatItems {
    input := {
        messages: ItemEvents
    }

    output := {
        events: ItemEvents
    }
}

@streaming
union ItemEvents {
    item: ItemEvent
}

structure ItemEvent {
    id: String
}
