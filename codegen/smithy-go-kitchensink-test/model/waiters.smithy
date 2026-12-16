$version: "2.0"

namespace smithy.go.kitchensinktest

use smithy.waiters#waitable

// Failure acceptors: the error carries the evaluated acceptor message, or
// wraps the matched operation error.
// Tested by internal/kitchensinktest/rpcv2cbor/waiter_failure_error_test.go.
@waitable(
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
                matcher: { output: { path: "status", expected: "IMPAIRED", comparator: "stringEquals" } }
                message: "impairments"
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
)
operation DescribeWidget {
    input := {}

    output := {
        status: WidgetStatus
        statusReason: String
        reasons: WidgetReasonList
        impairments: WidgetImpairmentList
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
    IMPAIRED
    DELETED
}

list WidgetReasonList {
    member: String
}

@sparse
list WidgetImpairmentList {
    member: String
}

@error("client")
structure WidgetFailed {
    message: String
}
