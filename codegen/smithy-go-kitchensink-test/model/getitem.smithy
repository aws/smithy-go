$version: "2.0"

namespace smithy.go.kitchensinktest

// Basic request/response round trip and a modeled error.
// Tested by internal/kitchensinktest/rpcv2cbor/getitem_test.go.
operation GetItem {
    input := {
        @required
        id: String
    }

    output := {
        id: String
        name: String
        count: Integer
        tags: TagList
        attributes: AttributeMap
        details: ItemDetails
    }

    errors: [
        ItemNotFound
    ]
}

list TagList {
    member: String
}

map AttributeMap {
    key: String
    value: String
}

structure ItemDetails {
    color: String
    weight: Double
}

@error("client")
structure ItemNotFound {
    message: String
    id: String
}
