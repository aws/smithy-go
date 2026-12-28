// Package request gives the protocols access to unexported parts of
// [github.com/aws/smithy-go/transport/http.Request].
package request

import "io"

// SetStream sets the stream of req, a *http.Request of smithy-go, in place. It
// behaves as the request's SetStream method does, without cloning the request.
//
// The transport/http package assigns it.
var SetStream func(req any, reader io.Reader) error
