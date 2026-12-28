package xml

import "testing"

func TestProtocolError(t *testing.T) {
	const restBody = `<Error><Type>Sender</Type><Code>NoSuchThing</Code><Message>a &amp; <![CDATA[<b>]]><x>skipped</x></Message></Error>`

	tests := map[string]struct {
		payload, code, message, body, requestID, hostID string
		wantErr                                         bool
	}{
		"wrapped": {
			payload: `<?xml version="1.0"?><ErrorResponse>` + restBody + `<RequestId> id </RequestId></ErrorResponse>`,
			code:    "NoSuchThing", message: "a & <b>", body: restBody, requestID: "id",
		},
		"ec2": {
			payload: `<Response><Errors><Error><Code>C</Code></Error></Errors><RequestID>id</RequestID></Response>`,
			code:    "C", message: "UnknownError", body: `<Error><Code>C</Code></Error>`, requestID: "id",
		},
		"unwrapped": {
			payload: `<Error><Code>C</Code><RequestId>id</RequestId><HostId>host</HostId></Error>`,
			code:    "C", message: "UnknownError",
			body:      `<Error><Code>C</Code><RequestId>id</RequestId><HostId>host</HostId></Error>`,
			requestID: "id", hostID: "host",
		},
		"self closing": {
			payload: `<a><Error/></a>`,
			code:    "UnknownError", message: "UnknownError", body: `<Error/>`,
		},
		"empty":     {code: "UnknownError", message: "UnknownError"},
		"no error":  {payload: `<a/>`, code: "UnknownError", message: "UnknownError"},
		"truncated": {payload: `<Error><Code>C</Code>`, code: "UnknownError", message: "UnknownError", wantErr: true},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			code, message, body, err := GetProtocolErrorInfo([]byte(tt.payload))
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if code != tt.code || message != tt.message || string(body) != tt.body {
				t.Errorf("got %q, %q, %q; want %q, %q, %q", code, message, body, tt.code, tt.message, tt.body)
			}

			requestID, hostID := errorIDs([]byte(tt.payload))
			if requestID != tt.requestID || hostID != tt.hostID {
				t.Errorf("got IDs %q, %q; want %q, %q", requestID, hostID, tt.requestID, tt.hostID)
			}
		})
	}
}
