$version: "2.0"

namespace smithy.go.kitchensinktest

use smithy.waiters#waitable

// Waiters and the JMESPath expressions in their acceptors. Each waiter covers
// one feature area; the tests are in
// internal/kitchensinktest/rpcv2cbor/waiter_<area>_test.go.
@waitable(
    // Failure acceptors: the error carries the evaluated acceptor message, or
    // wraps the matched operation error.
    // Tested by waiter_failure_error_test.go.
    WidgetReady: {
        acceptors: [
            {
                state: "success"
                matcher: { output: { path: "status", expected: "READY", comparator: "stringEquals" } }
            }
            {
                state: "failure"
                matcher: { output: { path: "status", expected: "FAILED", comparator: "stringEquals" } }
                message: "statusReason"
            }
            {
                state: "failure"
                matcher: { output: { path: "status", expected: "DEGRADED", comparator: "stringEquals" } }
                message: "reasons"
            }
            {
                state: "failure"
                matcher: { output: { path: "status", expected: "DELETED", comparator: "stringEquals" } }
                message: "'widget was deleted'"
            }
            {
                state: "failure"
                matcher: { errorType: "WidgetFailed" }
            }
            {
                state: "failure"
                matcher: { errorType: "UnmodeledFailure" }
            }
        ]
    }
    // Filter projections, including a filter followed by a field (#764).
    // Tested by waiter_filter_test.go.
    ComponentsActive: {
        acceptors: [
            {
                state: "success"
                matcher: { output: { path: "length(components[?state != 'ACTIVE']) == `0`", expected: "true", comparator: "booleanEquals" } }
            }
            {
                state: "failure"
                matcher: { output: { path: "components[?state == 'FAILED'].name", expected: "primary", comparator: "anyStringEquals" } }
            }
            {
                state: "failure"
                matcher: { output: { path: "length(components[?state == 'FAILED']) > `1`", expected: "true", comparator: "booleanEquals" } }
            }
        ]
    }
    // Boolean operators inside filters.
    // Tested by waiter_boolean_test.go.
    ComponentsSettled: {
        acceptors: [
            {
                state: "success"
                matcher: { output: { path: "length(components[?state == 'CREATING' || state == 'UPDATING']) == `0`", expected: "true", comparator: "booleanEquals" } }
            }
            {
                state: "failure"
                matcher: { output: { path: "length(components[?state == 'FAILED' && name == 'primary']) > `0`", expected: "true", comparator: "booleanEquals" } }
            }
        ]
    }
    // Functions and nested expressions, in the shape of auto-scaling's
    // GroupInService: contains() over a flattened multi-select of comparisons
    // against a nullable integer.
    // Tested by waiter_function_test.go.
    ReplicasInService: {
        acceptors: [
            {
                state: "success"
                matcher: { output: { path: "contains(components[].[length(replicas[?state == 'InService']) >= minReplicas][], `false`)", expected: "false", comparator: "booleanEquals" } }
            }
            {
                state: "retry"
                matcher: { output: { path: "contains(components[].[length(replicas[?state == 'InService']) >= minReplicas][], `false`)", expected: "true", comparator: "booleanEquals" } }
            }
        ]
    }
    // List flattening and object projection over a map.
    // Tested by waiter_projection_test.go.
    TagsApplied: {
        acceptors: [
            {
                state: "success"
                matcher: { output: { path: "attributes.*.state", expected: "APPLIED", comparator: "allStringEquals" } }
            }
            {
                state: "failure"
                matcher: { output: { path: "components[].tags[]", expected: "rejected", comparator: "anyStringEquals" } }
            }
        ]
    }
)
operation DescribeWidget {
    input := {}

    output := {
        status: WidgetStatus
        statusReason: String
        reasons: WidgetReasonList
        components: WidgetComponentList
        attributes: WidgetAttributeMap
    }

    errors: [
        WidgetFailed
    ]
}

enum WidgetStatus {
    READY
    UPDATING
    FAILED
    DEGRADED
    DELETED
}

list WidgetReasonList {
    member: String
}

list WidgetComponentList {
    member: WidgetComponent
}

structure WidgetComponent {
    name: String
    state: String
    minReplicas: Integer
    replicas: WidgetReplicaList
    tags: WidgetTagList
}

list WidgetReplicaList {
    member: WidgetReplica
}

structure WidgetReplica {
    state: String
}

list WidgetTagList {
    member: String
}

map WidgetAttributeMap {
    key: String
    value: WidgetAttribute
}

structure WidgetAttribute {
    state: String
}

@error("client")
structure WidgetFailed {
    message: String
}
