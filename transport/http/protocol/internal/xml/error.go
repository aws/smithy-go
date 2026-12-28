package xml

import (
	"io"
	"strings"
)

// GetProtocolErrorInfo extracts Smithy error details from a query-protocol
// response.
//
// This version of GetProtocolErrorInfo also handles the extraction of the
// modeled error body from the protocol wrapper so the caller can operate on it
// directly. The returned errorBody is the first <Error> element of payload, and
// shares its memory.
func GetProtocolErrorInfo(payload []byte) (code, message string, errorBody []byte, err error) {
	code = "UnknownError"
	message = code

	var sc scanner
	sc.reset(payload)

	var start int
	for {
		start = sc.i
		kind, err := sc.next()
		if err == io.EOF {
			return code, message, nil, nil
		}
		if err != nil {
			return code, message, nil, err
		}
		if kind == tokStart && strings.EqualFold(string(sc.local), "Error") {
			break
		}
	}

	var errCode, errMessage string
	err = sc.children(func(name []byte) (err error) {
		switch string(name) {
		case "Code":
			errCode, err = sc.elementText()
		case "Message":
			errMessage, err = sc.elementText()
		default:
			err = sc.skipElement()
		}
		return err
	})
	if err != nil {
		return code, message, nil, err
	}

	if errCode != "" {
		code = errCode
	}
	if errMessage != "" {
		message = errMessage
	}
	return code, message, payload[start:sc.i], nil
}

// children reads the rest of the element whose start was just returned, calling
// f at the start of each child element. f must consume that element.
func (s *scanner) children(f func(name []byte) error) error {
	for {
		kind, err := s.next()
		if err != nil {
			return err
		}
		switch kind {
		case tokStart:
			if err := f(s.local); err != nil {
				return err
			}
		case tokEnd:
			return nil
		}
	}
}

// elementText reads the rest of the current element and returns its character
// data, not including that of child elements.
func (s *scanner) elementText() (string, error) {
	var text []byte
	for {
		kind, err := s.next()
		if err != nil {
			return "", err
		}
		switch kind {
		case tokText:
			text = append(text, s.text...)
		case tokStart:
			if err := s.skipElement(); err != nil {
				return "", err
			}
		case tokEnd:
			return string(text), nil
		}
	}
}

// skipElement reads the rest of the current element.
func (s *scanner) skipElement() error {
	for depth := 1; depth > 0; {
		kind, err := s.next()
		if err != nil {
			return err
		}
		switch kind {
		case tokStart:
			depth++
		case tokEnd:
			depth--
		}
	}
	return nil
}

// WithRequestID wraps err with the service request ID, and the S3 host ID,
// found in an XML error response payload, if there are any.
//
// Legacy (pre schema serde) clients for the XML-error protocols (restXml,
// awsQuery, ec2Query) used the <RequestId> element of the error body as the
// request ID of the error when the response had no request ID header, and S3
// did the same for <HostId>. These IDs are AWS SDK concepts that smithy-go has
// no place to record, so the protocols hand the values over on the error
// instead: the returned error reports them through ServiceRequestID() and
// ServiceHostID(), the same methods the SDK's error wrappers
// (aws/transport/http ResponseErrorWrapper, and S3's) expose, and the wrappers
// use them when they have no value from a response header.
func WithRequestID(err error, payload []byte) error {
	requestID, hostID := errorIDs(payload)
	if requestID == "" && hostID == "" {
		return err
	}

	return &requestIDError{err: err, requestID: requestID, hostID: hostID}
}

type requestIDError struct {
	err       error
	requestID string
	hostID    string
}

func (e *requestIDError) Error() string { return e.err.Error() }

func (e *requestIDError) Unwrap() error { return e.err }

func (e *requestIDError) ServiceRequestID() string { return e.requestID }

func (e *requestIDError) ServiceHostID() string { return e.hostID }

// errorIDs returns the text of the <RequestId> (<RequestID> for ec2Query) and
// <HostId> children of the root element, which is where the services put
// them.
func errorIDs(payload []byte) (requestID, hostID string) {
	var sc scanner
	sc.reset(payload)

	// each root element's children are searched, to the end of the payload or
	// the first syntax error
	for {
		kind, err := sc.next()
		if err != nil {
			return requestID, hostID
		}
		if kind != tokStart {
			continue
		}

		err = sc.children(func(name []byte) error {
			var dst *string
			switch {
			case strings.EqualFold(string(name), "RequestId"):
				dst = &requestID
			case strings.EqualFold(string(name), "HostId"):
				dst = &hostID
			default:
				return sc.skipElement()
			}

			v, err := sc.elementText()
			if err != nil {
				return err
			}
			*dst = strings.TrimSpace(v)
			return nil
		})
		if err != nil {
			return requestID, hostID
		}
	}
}
