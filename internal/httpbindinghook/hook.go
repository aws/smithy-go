// Package httpbindinghook gives the protocols access to unexported parts of
// [github.com/aws/smithy-go/encoding/httpbinding.Encoder].
package httpbindinghook

import "net/http"

// SetHeader makes enc, a *httpbinding.Encoder, write into header itself rather
// than into a clone of it.
//
// The encoding/httpbinding package assigns it.
var SetHeader func(enc any, header http.Header)
