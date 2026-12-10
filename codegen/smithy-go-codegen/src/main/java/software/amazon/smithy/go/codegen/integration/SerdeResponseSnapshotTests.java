/*
 * Copyright Amazon.com, Inc. or its affiliates. All Rights Reserved.
 *
 * Licensed under the Apache License, Version 2.0 (the "License").
 * You may not use this file except in compliance with the License.
 * A copy of the License is located at
 *
 *  http://aws.amazon.com/apache2.0
 *
 * or in the "license" file accompanying this file. This file is distributed
 * on an "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either
 * express or implied. See the License for the specific language governing
 * permissions and limitations under the License.
 */

package software.amazon.smithy.go.codegen.integration;

import java.util.ArrayList;
import java.util.Comparator;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import software.amazon.smithy.aws.traits.protocols.AwsJson1_0Trait;
import software.amazon.smithy.aws.traits.protocols.AwsJson1_1Trait;
import software.amazon.smithy.aws.traits.protocols.AwsQueryTrait;
import software.amazon.smithy.aws.traits.protocols.Ec2QueryTrait;
import software.amazon.smithy.aws.traits.protocols.RestJson1Trait;
import software.amazon.smithy.aws.traits.protocols.RestXmlTrait;
import software.amazon.smithy.codegen.core.Symbol;
import software.amazon.smithy.codegen.core.SymbolProvider;
import software.amazon.smithy.go.codegen.ChainWritable;
import software.amazon.smithy.go.codegen.GoDelegator;
import software.amazon.smithy.go.codegen.GoSettings;
import software.amazon.smithy.go.codegen.GoStdlibTypes;
import software.amazon.smithy.go.codegen.SchemaGenerator;
import software.amazon.smithy.go.codegen.SmithyGoDependency;
import software.amazon.smithy.go.codegen.Writable;
import software.amazon.smithy.model.Model;
import software.amazon.smithy.model.knowledge.EventStreamIndex;
import software.amazon.smithy.model.knowledge.TopDownIndex;
import software.amazon.smithy.model.shapes.OperationShape;
import software.amazon.smithy.model.shapes.ServiceShape;
import software.amazon.smithy.model.shapes.ShapeId;
import software.amazon.smithy.model.shapes.StructureShape;
import software.amazon.smithy.model.traits.ErrorTrait;
import software.amazon.smithy.model.traits.HttpErrorTrait;
import software.amazon.smithy.model.traits.HttpHeaderTrait;
import software.amazon.smithy.model.traits.HttpLabelTrait;
import software.amazon.smithy.model.traits.HttpPrefixHeadersTrait;
import software.amazon.smithy.model.traits.HttpQueryParamsTrait;
import software.amazon.smithy.model.traits.HttpQueryTrait;
import software.amazon.smithy.model.traits.XmlNameTrait;
import software.amazon.smithy.protocol.traits.Rpcv2CborTrait;
import software.amazon.smithy.utils.StringUtils;
import static software.amazon.smithy.go.codegen.GoWriter.goTemplate;

public class SerdeResponseSnapshotTests implements GoIntegration {
    private static final ShapeId S3_UNWRAPPED_XML_OUTPUT = ShapeId.from("aws.customizations#s3UnwrappedXmlOutput");

    // SDK customizations that aren't visible in the model, so they can't be
    // detected by inspecting traits
    //
    // shape id -> reason
    private static final Map<String, String> SKIP_OPERATIONS = Map.of(
            "com.amazonaws.machinelearning#Predict", "endpoint customization",
            "com.amazonaws.sqs#ReceiveMessage", "md5 customization",
            "com.amazonaws.sqs#SendMessage", "md5 customization",
            "com.amazonaws.sqs#SendMessageBatch", "md5 customization"
    );

    @Override
    public void writeAdditionalFiles(
            GoSettings settings, Model model, SymbolProvider symbolProvider, GoDelegator goDelegator
    ) {
        var service = settings.getService(model);
        var protoNew = resolveProtocolCtor(settings.getProtocol());
        if (protoNew == null) {
            return;
        }

        if (sortedOperations(model, service, EventStreamIndex.of(model)).isEmpty()) {
            return;
        }

        var serviceSchemaRef = "schemas." + StringUtils.capitalize(service.getId().getName(service));
        var generator = new SnapshotOutputGenerator(model, symbolProvider, settings);

        // The Check tests are ALWAYS generated: they only read a fixture, inject it, run the real deserialize path,
        // and compare the output. They have no dependency on output Serialize/schemas, so they compile and run whether
        // the service is on legacy serde or schema-serde, and skip cleanly when no fixture is committed yet (services
        // are migrated to schema-serde in waves).
        goDelegator.useFileWriter("response_snapshot_test.go", settings.getModuleName(), writer -> {
            writer.addBuildTag("response_snapshot");
            writer.write(checkCommonSource());
            writer.write(checks(settings, model, service, symbolProvider, generator));
        });

        // The Update tests (fixture generation) serialize the output value via a throwaway protocol, which requires
        // the generated output Serialize method + schemas package. Those only exist under schema-serde, so this file
        // is generated only when schema-serde is enabled -- otherwise the service would not compile.
        if (!settings.useLegacySerde()) {
            goDelegator.useFileWriter("response_snapshot_update_test.go", settings.getModuleName(), writer -> {
                writer.addBuildTag("response_snapshot");
                writer.addImport(settings.getModuleName() + "/schemas", "schemas");
                var unwrapped = sortedOperations(model, service, EventStreamIndex.of(model)).stream()
                        .anyMatch(op -> hasUnwrappedXmlOutput(op, settings.getProtocol()));
                var noErrorWrapping = service.getTrait(RestXmlTrait.class)
                        .map(RestXmlTrait::isNoErrorWrapping)
                        .orElse(false);
                writer.write(updateCommonSource(settings.getProtocol(), unwrapped, noErrorWrapping));
                writer.write(updaters(model, service, symbolProvider, generator, serviceSchemaRef, protoNew,
                        settings.getProtocol()));
            });
        }
    }

    private Symbol resolveProtocolCtor(ShapeId protocol) {
        if (Rpcv2CborTrait.ID.equals(protocol)) {
            return SmithyGoDependency.SMITHY_PROTOCOL_RPCV2.func("NewCBOR");
        } else if (AwsJson1_0Trait.ID.equals(protocol)) {
            return SmithyGoDependency.SMITHY_PROTOCOL_AWSJSON.func("New10");
        } else if (AwsJson1_1Trait.ID.equals(protocol)) {
            return SmithyGoDependency.SMITHY_PROTOCOL_AWSJSON.func("New11");
        } else if (RestJson1Trait.ID.equals(protocol)) {
            return SmithyGoDependency.SMITHY_PROTOCOL_RESTJSON1.func("New");
        } else if (RestXmlTrait.ID.equals(protocol)) {
            return SmithyGoDependency.SMITHY_PROTOCOL_RESTXML.func("New");
        } else if (AwsQueryTrait.ID.equals(protocol)) {
            // awsQuery requests are form-encoded but its responses are XML, so the XML-speaking restXml protocol
            // stands in as the response writer.
            return SmithyGoDependency.SMITHY_PROTOCOL_RESTXML.func("New");
        } else if (Ec2QueryTrait.ID.equals(protocol)) {
            return SmithyGoDependency.SMITHY_PROTOCOL_RESTXML.func("New");
        }
        return null;
    }

    // HTTP status for an error fixture: explicit @httpError code, else Smithy's default (400 client / 500 server).
    private int errorStatus(StructureShape error) {
        if (error.hasTrait(HttpErrorTrait.class)) {
            return error.expectTrait(HttpErrorTrait.class).getCode();
        }
        var errorTrait = error.getTrait(ErrorTrait.class).orElse(null);
        if (errorTrait != null && "server".equals(errorTrait.getValue())) {
            return 500;
        }
        return 400;
    }

    // checkCommonSource emits helpers used by the (always-generated) Check tests: fixture path + reader, the injecting
    // client, and the endpoint resolver. No dependency on schema-serde-only symbols.
    private Writable checkCommonSource() {
        return writer -> {
            writer.addUseImports(SmithyGoDependency.OS);
            writer.addUseImports(SmithyGoDependency.FS);
            writer.addUseImports(SmithyGoDependency.IO);
            writer.addUseImports(SmithyGoDependency.BUFIO);
            writer.addUseImports(SmithyGoDependency.ERRORS);
            writer.addUseImports(SmithyGoDependency.FMT);
            writer.addUseImports(SmithyGoDependency.BYTES);
            writer.addUseImports(SmithyGoDependency.STRCONV);
            writer.addUseImports(SmithyGoDependency.STRINGS);
            writer.addUseImports(SmithyGoDependency.CONTEXT);
            writer.addUseImports(SmithyGoDependency.NET_HTTP);
            writer.addUseImports(SmithyGoDependency.NET_URL);
            writer.addUseImports(SmithyGoDependency.SMITHY_MIDDLEWARE);
            writer.addUseImports(SmithyGoDependency.SMITHY_HTTP_TRANSPORT);
            writer.addUseImports(SmithyGoDependency.SMITHY_ENDPOINTS);
            writer.write("""
                    const serdeRespSSPrefix = "response_snapshot"

                    func serdeRespSSPath(op string) string {
                        return fmt.Sprintf("%s/%s.snap", serdeRespSSPrefix, op)
                    }

                    // serdeRespReadSnapshot parses a frozen wire response fixture: a status-code
                    // line, HTTP headers, a blank line, then the raw body.
                    func serdeRespReadSnapshot(op string) (int, http.Header, []byte, error) {
                        raw, err := os.ReadFile(serdeRespSSPath(op))
                        if err != nil {
                            return 0, nil, nil, err
                        }

                        r := bufio.NewReader(bytes.NewReader(raw))
                        statusLine, err := r.ReadString('\\n')
                        if err != nil {
                            return 0, nil, nil, fmt.Errorf("read status line: %w", err)
                        }
                        status, err := strconv.Atoi(strings.TrimSpace(statusLine))
                        if err != nil {
                            return 0, nil, nil, fmt.Errorf("parse status: %w", err)
                        }

                        header := http.Header{}
                        for {
                            line, err := r.ReadString('\\n')
                            if err != nil && err != io.EOF {
                                return 0, nil, nil, err
                            }
                            trimmed := strings.TrimRight(line, "\\r\\n")
                            if trimmed == "" {
                                break
                            }
                            k, v, ok := strings.Cut(trimmed, ": ")
                            if !ok {
                                return 0, nil, nil, fmt.Errorf("malformed header %q", trimmed)
                            }
                            header.Add(k, v)
                            if err == io.EOF {
                                break
                            }
                        }

                        body, err := io.ReadAll(r)
                        if err != nil {
                            return 0, nil, nil, err
                        }
                        return status, header, body, nil
                    }

                    type serdeRespEndpointResolver struct{}

                    func (*serdeRespEndpointResolver) ResolveEndpoint(ctx context.Context, params EndpointParameters) (smithyendpoints.Endpoint, error) {
                        return smithyendpoints.Endpoint{URI: url.URL{Scheme: "https", Host: "test.example.com"}}, nil
                    }

                    func serdeRespClient(status int, header http.Header, body []byte) *Client {
                        return New(Options{
                            Region: "us-east-1",
                            HTTPClient: smithyhttp.ClientDoFunc(func(req *http.Request) (*http.Response, error) {
                                resp := &http.Response{StatusCode: status, Header: header, Request: req}
                                if len(body) > 0 {
                                    resp.ContentLength = int64(len(body))
                                    resp.Body = io.NopCloser(bytes.NewReader(body))
                                } else {
                                    resp.Body = http.NoBody
                                }
                                return resp, nil
                            }),
                            EndpointResolverV2: &serdeRespEndpointResolver{},
                            APIOptions: []func(*middleware.Stack) error{
                                func(s *middleware.Stack) error {
                                    s.Finalize.Clear()
                                    s.Initialize.Remove("OperationInputValidation")
                                    return nil
                                },
                            },
                        })
                    }
                    """);
        };
    }

    // updateCommonSource emits helpers used only by the (schema-serde-gated) Update tests: fixture directory creation
    // and the fixture writer. serdeRespSSPath / serdeRespSSPrefix live in the always-generated Check file.
    private Writable updateCommonSource(ShapeId protocol, boolean unwrappedXmlOutput, boolean noErrorWrapping) {
        var errorEnvelope = noErrorWrapping
                ? "\"<Error><Code>\" + code + \"</Code>\" + inner + \"</Error>\""
                : "\"<ErrorResponse><Error><Code>\" + code + \"</Code>\" + inner + \"</Error></ErrorResponse>\"";
        return writer -> {
            writer.addUseImports(SmithyGoDependency.TESTING);
            writer.addUseImports(SmithyGoDependency.SMITHY_CBOR);
            writer.addUseImports(SmithyGoDependency.JSON);
            writer.addUseImports(SmithyGoDependency.BYTES);
            writer.addUseImports(SmithyGoDependency.OS);
            writer.addUseImports(SmithyGoDependency.FS);
            writer.addUseImports(SmithyGoDependency.IO);
            writer.addUseImports(SmithyGoDependency.ERRORS);
            writer.addUseImports(SmithyGoDependency.STRCONV);
            writer.addUseImports(SmithyGoDependency.STRINGS);
            writer.addUseImports(SmithyGoDependency.SLICES);
            writer.addUseImports(SmithyGoDependency.NET_HTTP);
            writer.addUseImports(SmithyGoDependency.SMITHY_HTTP_TRANSPORT);
            writer.write("""
                    func serdeRespCreatePath(path string) (*os.File, error) {
                        if err := os.MkdirAll(serdeRespSSPrefix, 0700); err != nil && !errors.Is(err, fs.ErrExist) {
                            return nil, err
                        }
                        return os.Create(path)
                    }

                    func serdeRespWriteSnapshot(op string, status int, header http.Header, body []byte) error {
                        if es, eh, eb, err := serdeRespReadSnapshot(op); err == nil &&
                            es == status && serdeRespHeaderEqual(eh, header) && bytes.Equal(body, eb) {
                            return nil
                        }

                        f, err := serdeRespCreatePath(serdeRespSSPath(op))
                        if err != nil {
                            return err
                        }
                        defer f.Close()

                        var sb strings.Builder
                        sb.WriteString(strconv.Itoa(status))
                        sb.WriteString("\\n")
                        keys := make([]string, 0, len(header))
                        for k := range header {
                            keys = append(keys, k)
                        }
                        slices.Sort(keys)
                        for _, k := range keys {
                            for _, v := range header[k] {
                                sb.WriteString(k)
                                sb.WriteString(": ")
                                sb.WriteString(v)
                                sb.WriteString("\\n")
                            }
                        }
                        sb.WriteString("\\n")
                        sb.Write(body)
                        _, err = f.WriteString(sb.String())
                        return err
                    }

                    func serdeRespHeaderEqual(a, b http.Header) bool {
                        if len(a) != len(b) {
                            return false
                        }
                        for k, av := range a {
                            bv, ok := b[k]
                            if !ok || !slices.Equal(av, bv) {
                                return false
                            }
                        }
                        return true
                    }

                    // inject __type into cbor since our error "serializers" don't like a real response would have
                    func serdeRespSpliceCBORType(t *testing.T, body []byte, code string) []byte {
                        pair := append(
                            smithycbor.Encode(smithycbor.String("__type")),
                            smithycbor.Encode(smithycbor.String(code))...,
                        )
                        if len(body) == 0 {
                            return append(append([]byte{0xbf}, pair...), 0xff)
                        }

                        if body[0] != 0xbf {
                            t.Fatalf("expected cbor indefinite map header, got %#x", body[0])
                        }

                        out := make([]byte, 0, len(body)+len(pair))
                        out = append(out, 0xbf)
                        out = append(out, pair...)
                        return append(out, body[1:]...)
                    }

                    // inject __type into json since our error "serializers" don't like a real response would have
                    func serdeRespSpliceJSONType(t *testing.T, body []byte, code string) []byte {
                        quoted, err := json.Marshal(code)
                        if err != nil {
                            t.Fatal(err)
                        }

                        entry := append([]byte(`"__type":`), quoted...)
                        trimmed := bytes.TrimLeft(body, " \\t\\r\\n")
                        if len(trimmed) == 0 {
                            return append(append([]byte{'{'}, entry...), '}')
                        }
                        if trimmed[0] != '{' {
                            t.Fatalf("expected json object body, got %q", trimmed[0])
                        }

                        rest := bytes.TrimLeft(trimmed[1:], " \\t\\r\\n")
                        out := append([]byte{'{'}, entry...)
                        if len(rest) > 0 && rest[0] != '}' {
                            out = append(out, ',')
                        }
                        return append(out, rest...)
                    }

                    // inject the xml envelope since our error "serializers" don't like a real response woul have
                    func serdeRespXMLErrorEnvelope(body []byte, code string) []byte {
                        inner := ""
                        s := strings.TrimSpace(string(body))
                        if strings.HasPrefix(s, "<?xml") {
                            if i := strings.Index(s, "?>"); i >= 0 {
                                s = strings.TrimSpace(s[i+2:])
                            }
                        }
                        if start := strings.Index(s, ">"); start >= 0 {
                            if end := strings.LastIndex(s, "<"); end > start {
                                inner = s[start+1 : end]
                            }
                        }
                        return []byte(ERROR_ENVELOPE)
                    }
                    """.replace("ERROR_ENVELOPE", errorEnvelope));
            if (isQuery(protocol)) {
                writer.addUseImports(SmithyGoDependency.SMITHY);
                writer.addUseImports(SmithyGoDependency.SMITHY_TRAITS);
                writer.write("""

                        func serdeRespQueryOpSchema(op, in, out *smithy.Schema) *smithy.OperationSchema {
                            withHTTP := smithy.NewSchema(op.ID(), smithy.ShapeTypeOperation, 0,
                                &smithytraits.HTTP{Method: "POST", URI: "/", Code: 200})
                            return smithy.NewOperationSchema(withHTTP, in, out)
                        }
                        """);
            }
            if (unwrappedXmlOutput) {
                writer.write("""

                        // s3UnwrappedXmlOutput operations return the bare member element, with the namespace on it, in
                        // place of the output structure wrapping it. The serialized output is <Root><Member>v</Member></Root>.
                        func serdeRespUnwrapXMLOutput(body []byte) []byte {
                            s := strings.TrimSpace(string(body))
                            rootEnd := strings.Index(s, ">")
                            rootClose := strings.LastIndex(s, "</")
                            if rootEnd < 0 || rootClose < rootEnd {
                                return body
                            }

                            rootStart := s[:rootEnd+1]
                            inner := s[rootEnd+1 : rootClose]
                            innerStart := strings.Index(inner, ">")
                            innerEnd := strings.LastIndex(inner, "<")
                            if innerStart < 0 || innerEnd < innerStart {
                                return body
                            }

                            name := strings.TrimSuffix(strings.Fields(strings.TrimPrefix(rootStart, "<"))[0], ">")
                            return []byte(rootStart + inner[innerStart+1:innerEnd] + "</" + name + ">")
                        }
                        """);
            }
            if (AwsQueryTrait.ID.equals(protocol)) {
                writer.write("""

                        // awsQuery wraps the output in <Op>Response><Op>Result>, unlike restXml's bare output element
                        func serdeRespQueryResultEnvelope(body []byte, op string) []byte {
                            inner := ""
                            s := strings.TrimSpace(string(body))
                            if start := strings.Index(s, ">"); start >= 0 {
                                if end := strings.LastIndex(s, "<"); end > start {
                                    inner = s[start+1 : end]
                                }
                            }
                            return []byte("<" + op + "Response><" + op + "Result>" + inner + "</" + op + "Result></" + op + "Response>")
                        }
                        """);
            }
            if (Ec2QueryTrait.ID.equals(protocol)) {
                writer.write("""

                        // ec2Query wraps the output in <Op>Response> with no Result element
                        func serdeRespEC2Envelope(body []byte, op string) []byte {
                            inner := ""
                            s := strings.TrimSpace(string(body))
                            if start := strings.Index(s, ">"); start >= 0 {
                                if end := strings.LastIndex(s, "<"); end > start {
                                    inner = s[start+1 : end]
                                }
                            }
                            return []byte("<" + op + "Response>" + inner + "</" + op + "Response>")
                        }

                        func serdeRespEC2ErrorEnvelope(body []byte, code string) []byte {
                            inner := ""
                            s := strings.TrimSpace(string(body))
                            if start := strings.Index(s, ">"); start >= 0 {
                                if end := strings.LastIndex(s, "<"); end > start {
                                    inner = s[start+1 : end]
                                }
                            }
                            return []byte("<Response><Errors><Error><Code>" + code + "</Code>" + inner + "</Error></Errors></Response>")
                        }
                        """);
            }
        };
    }

    private Writable checks(
            GoSettings settings, Model model, ServiceShape service, SymbolProvider symbolProvider,
            SnapshotOutputGenerator generator
    ) {
        var eventStreamIndex = EventStreamIndex.of(model);
        var inputs = new SnapshotInputGenerator(model, symbolProvider, settings, false);
        var writables = new ArrayList<Writable>();
        var operations = sortedOperations(model, service, eventStreamIndex);
        for (var operation : allOperations(model, service)) {
            var reason = skipReason(model, operation, eventStreamIndex);
            if (reason != null) {
                writables.add(writeSkip(
                        "TestCheckResponseSnapshot_" + symbolProvider.toSymbol(operation).getName(), reason));
                continue;
            }
            var inputValue = inputs.generateCases(operation).get(0).input();
            for (var testCase : generator.generateCases(operation)) {
                writables.add(writeCheck(operation, testCase, symbolProvider, inputValue));
            }
        }
        // Modeled errors run the same ReadStruct/ReadUnion deserialize machinery as success outputs (the
        // smithy-go#671 defect class). Under schema-serde an error is resolved against the whole service type
        // registry, so its deser behavior is a property of the error SHAPE, not of (operation, error). Snapshot
        // each unique error shape ONCE, via a deterministic representative operation that models it -- so the
        // legacy before/after check (legacy only recognizes errors modeled on the op) stays valid.
        for (var entry : errorRepOps(model, operations).entrySet()) {
            var errorShape = entry.getKey();
            var repOp = entry.getValue();
            var inputValue = inputs.generateCases(repOp).get(0).input();
            var errorSymbol = symbolProvider.toSymbol(errorShape);
            if (isAsymmetric(errorShape)) {
                writables.add(writeSkip(
                        "TestCheckResponseSnapshot_Error_" + errorSymbol.getName(), "asymmetric"));
                continue;
            }
            if (isQuery(settings.getProtocol()) && hasCodeMember(errorShape)) {
                writables.add(writeSkip(
                        "TestCheckResponseSnapshot_Error_" + errorSymbol.getName(), "member collides with error code"));
                continue;
            }
            for (var errorCase : generator.generateCasesForError(errorShape)) {
                writables.add(writeErrorCheck(repOp, errorCase, symbolProvider, inputValue, errorSymbol));
            }
        }
        return ChainWritable.of(writables).compose();
    }

    // Every operation the service contains, sorted by shape id, skipped or not.
    private List<OperationShape> allOperations(Model model, ServiceShape service) {
        var operations = new ArrayList<>(TopDownIndex.of(model).getContainedOperations(service));
        operations.sort(Comparator.comparing(o -> o.getId().toString()));
        return operations;
    }

    // A test that exists only to record, in the generated SDK, that an operation or error has no snapshot coverage.
    private Writable writeSkip(String testName, String reason) {
        return goTemplate("""
                func $name:L(t *$testingT:T) {
                    t.Skip($reason:S)
                }
                """,
                Map.of(
                        "name", testName,
                        "reason", reason,
                        "testingT", GoStdlibTypes.Testing.T
                ));
    }

    // Returns the service's non-skipped operations sorted by shape id, so the representative-operation choice for
    // each error (and thus fixture/test names) is stable across regenerations.
    private List<OperationShape> sortedOperations(Model model, ServiceShape service, EventStreamIndex esi) {
        var operations = new ArrayList<OperationShape>();
        for (var operation : TopDownIndex.of(model).getContainedOperations(service)) {
            if (!skip(model, operation, esi)) {
                operations.add(operation);
            }
        }
        operations.sort(Comparator.comparing(o -> o.getId().toString()));
        return operations;
    }

    // Maps each modeled error shape to a single, stable representative operation: the first operation (in sorted
    // order) that models it. Deterministic regardless of how many operations return the error, so re-running codegen
    // never reshuffles which op an error's fixture is generated/checked through.
    private LinkedHashMap<StructureShape, OperationShape> errorRepOps(
            Model model, List<OperationShape> sortedOps
    ) {
        var repByErrorId = new LinkedHashMap<ShapeId, OperationShape>();
        for (var operation : sortedOps) {
            var errorIds = new ArrayList<>(operation.getErrors());
            errorIds.sort(Comparator.comparing(ShapeId::toString));
            for (var errorId : errorIds) {
                repByErrorId.putIfAbsent(errorId, operation);
            }
        }
        var orderedErrorIds = new ArrayList<>(repByErrorId.keySet());
        orderedErrorIds.sort(Comparator.comparing(ShapeId::toString));
        var result = new LinkedHashMap<StructureShape, OperationShape>();
        for (var errorId : orderedErrorIds) {
            result.put(model.expectShape(errorId, StructureShape.class), repByErrorId.get(errorId));
        }
        return result;
    }

    private Writable updaters(
            Model model, ServiceShape service, SymbolProvider symbolProvider, SnapshotOutputGenerator generator,
            String serviceSchemaRef, Symbol protoNew, ShapeId protocol
    ) {
        var eventStreamIndex = EventStreamIndex.of(model);
        var writables = new ArrayList<Writable>();
        var operations = sortedOperations(model, service, eventStreamIndex);
        for (var operation : operations) {
            var outputShape = model.expectShape(operation.getOutputShape(), StructureShape.class);
            var opSchemaRef = SchemaGenerator.getSchemaRef(operation, service);
            var outSchemaRef = SchemaGenerator.getSchemaRef(outputShape, service);
            for (var testCase : generator.generateCases(operation)) {
                writables.add(writeUpdate(operation, testCase, symbolProvider, serviceSchemaRef, protoNew,
                        opSchemaRef, outSchemaRef, protocol));
            }
        }
        for (var entry : errorRepOps(model, operations).entrySet()) {
            var errorShape = entry.getKey();
            var repOp = entry.getValue();
            var opSchemaRef = SchemaGenerator.getSchemaRef(repOp, service);
            var errSchemaRef = SchemaGenerator.getSchemaRef(errorShape, service);
            var errorSymbol = symbolProvider.toSymbol(errorShape);
            for (var errorCase : generator.generateCasesForError(errorShape)) {
                writables.add(writeErrorUpdate(
                        repOp, errorCase, symbolProvider, serviceSchemaRef, protoNew, opSchemaRef,
                        errSchemaRef, errorSymbol, errorShape, protocol, errorStatus(errorShape)));
            }
        }
        return ChainWritable.of(writables).compose();
    }

    private boolean skip(Model model, OperationShape operation, EventStreamIndex eventStreamIndex) {
        return skipReason(model, operation, eventStreamIndex) != null;
    }

    private String skipReason(Model model, OperationShape operation, EventStreamIndex eventStreamIndex) {
        var staticReason = SKIP_OPERATIONS.get(operation.getId().toString());
        if (staticReason != null) {
            return staticReason;
        }

        if (eventStreamIndex.getInputInfo(operation).isPresent() || eventStreamIndex.getOutputInfo(operation).isPresent()) {
            return "event stream operation";
        }

        var output = model.expectShape(operation.getOutputShape(), StructureShape.class);
        if (isAsymmetric(output)) {
            return "asymmetric";
        }

        return null;
    }

    // since we are basically just flipping our serializer around to make responses, there are a number of things that
    // don't translate symmetrically and result in broken snapshots, so we have to just not cover those for now
    // The fixture envelope injects its own <Code> element, so a modeled member that is also named Code ends up
    // with two on the wire, which no real service sends.
    private boolean hasCodeMember(StructureShape shape) {
        for (var member : shape.getAllMembers().values()) {
            var name = member.getTrait(XmlNameTrait.class).map(XmlNameTrait::getValue).orElse(member.getMemberName());
            if (name.equals("Code")) {
                return true;
            }
        }
        return false;
    }

    private boolean isAsymmetric(StructureShape shape) {
        for (var member : shape.getAllMembers().values()) {
            // an actual response serializer would ignore these
            if (member.hasTrait(HttpQueryTrait.class) || member.hasTrait(HttpQueryParamsTrait.class) || member.hasTrait(HttpLabelTrait.class)) {
                return true;
            }

            // doesn't translate because there's special handling w/ the ContentLength field
            if (member.hasTrait(HttpHeaderTrait.class)) {
                var header = member.expectTrait(HttpHeaderTrait.class);
                if (header.getValue().equalsIgnoreCase("Content-Length")) {
                    return true;
                }
            }

            // steals any headers from the protocol serializer because no prefix means everything
            if (member.hasTrait(HttpPrefixHeadersTrait.class)) {
                var headers = member.expectTrait(HttpPrefixHeadersTrait.class);
                if (headers.getValue().isEmpty()) {
                    return true;
                }
            }
        }

        return false;
    }

    private Writable writeCheck(
            OperationShape operation, SnapshotInputGenerator.TestCase testCase, SymbolProvider symbolProvider,
            Writable inputValue
    ) {
        var opName = symbolProvider.toSymbol(operation).getName();
        return goTemplate("""
                func TestCheckResponseSnapshot_$name:L(t $testingT:P) {
                    want := $output:W
                    status, header, body, err := serdeRespReadSnapshot($fixture:S)
                    if errors.Is(err, fs.ErrNotExist) {
                        t.Skip("no response snapshot fixture")
                    }
                    if err != nil {
                        t.Fatal(err)
                    }
                    svc := serdeRespClient(status, header, body)
                    got, err := svc.$op:L($ctx:T(), $input:W)
                    if err != nil {
                        t.Fatal(err)
                    }
                    if err := $compare:T(want, got); err != nil {
                        t.Errorf("response snapshot mismatch for %s: %v", $fixture:S, err)
                    }
                }
                """,
                Map.of(
                        "name", opName,
                        "fixture", opName + ".response",
                        "op", opName,
                        "output", testCase.input(),
                        "input", inputValue,
                        "testingT", GoStdlibTypes.Testing.T,
                        "ctx", GoStdlibTypes.Context.Background,
                        "compare", SmithyGoDependency.SMITHY_TESTING.func("CompareValues")
                ));
    }

    private Writable writeUpdate(
            OperationShape operation, SnapshotInputGenerator.TestCase testCase, SymbolProvider symbolProvider,
            String serviceSchemaRef, Symbol protoNew, String opSchemaRef, String outSchemaRef, ShapeId protocol
    ) {
        var opName = symbolProvider.toSymbol(operation).getName();
        var wrap = "";
        if (AwsQueryTrait.ID.equals(protocol)) {
            wrap = "    body = serdeRespQueryResultEnvelope(body, \"" + operation.getId().getName() + "\")\n";
        } else if (Ec2QueryTrait.ID.equals(protocol)) {
            wrap = "    body = serdeRespEC2Envelope(body, \"" + operation.getId().getName() + "\")\n";
        } else if (hasUnwrappedXmlOutput(operation, protocol)) {
            wrap = "    body = serdeRespUnwrapXMLOutput(body)\n";
        }
        return goTemplate("""
                func TestUpdateResponseSnapshot_$name:L(t $testingT:P) {
                    want := $output:W
                    proto := $protoNew:T($service:L)
                    opSchema := """ + opSchemaCtor(protocol) + """

                    req := smithyhttp.NewStackRequest().(*smithyhttp.Request)
                    if err := proto.SerializeRequest($ctx:T(), opSchema, want, req); err != nil {
                        t.Fatal(err)
                    }
                    built := req.Build($ctx:T())
                    var body []byte
                    if built.Body != nil {
                        b, err := io.ReadAll(built.Body)
                        if err != nil {
                            t.Fatal(err)
                        }
                        body = b
                    }
                """ + wrap + """
                    if err := serdeRespWriteSnapshot($fixture:S, 200, built.Header, body); err != nil {
                        t.Fatal(err)
                    }
                }
                """,
                Map.ofEntries(
                        Map.entry("name", opName),
                        Map.entry("fixture", opName + ".response"),
                        Map.entry("output", testCase.input()),
                        Map.entry("protoNew", protoNew),
                        Map.entry("service", serviceSchemaRef),
                        Map.entry("op", opSchemaRef),
                        Map.entry("out", outSchemaRef),
                        Map.entry("newOpSchema", SmithyGoDependency.SMITHY.func("NewOperationSchema")),
                        Map.entry("testingT", GoStdlibTypes.Testing.T),
                        Map.entry("ctx", GoStdlibTypes.Context.Background)
                ));
    }

    // Emits a Check test for a modeled error: injects the frozen error fixture, calls the op EXPECTING failure,
    // errors.As into the modeled error type, and compares against the deterministic expected value.
    private Writable writeErrorCheck(
            OperationShape operation, SnapshotInputGenerator.TestCase testCase, SymbolProvider symbolProvider,
            Writable inputValue, Symbol errorSymbol
    ) {
        var opName = symbolProvider.toSymbol(operation).getName();
        var errName = errorSymbol.getName();
        var testName = "Error_" + errName;
        var fixtureName = errName + ".error";
        return goTemplate("""
                func TestCheckResponseSnapshot_$name:L(t $testingT:P) {
                    want := $want:W
                    status, header, body, err := serdeRespReadSnapshot($fixture:S)
                    if errors.Is(err, fs.ErrNotExist) {
                        t.Skip("no response snapshot fixture")
                    }
                    if err != nil {
                        t.Fatal(err)
                    }
                    svc := serdeRespClient(status, header, body)
                    _, opErr := svc.$op:L($ctx:T(), $input:W)
                    if opErr == nil {
                        t.Fatal("expected error, got nil")
                    }
                    var got $err:P
                    if !errors.As(opErr, &got) {
                        t.Fatalf("expected $err:T, got %v", opErr)
                    }
                    if err := $compare:T(want, got); err != nil {
                        t.Errorf("error response snapshot mismatch for %s: %v", $fixture:S, err)
                    }
                }
                """,
                Map.of(
                        "name", testName,
                        "op", opName,
                        "fixture", fixtureName,
                        "want", testCase.input(),
                        "input", inputValue,
                        "err", errorSymbol,
                        "testingT", GoStdlibTypes.Testing.T,
                        "ctx", GoStdlibTypes.Context.Background,
                        "compare", SmithyGoDependency.SMITHY_TESTING.func("CompareValues")
                ));
    }

    // Emits an Update test for a modeled error: serializes the deterministic error value through the throwaway
    // protocol, applies protocol-specific error framing (discriminator + status) so the client routes to the modeled
    // error, and writes a non-2xx fixture.
    private Writable writeErrorUpdate(
            OperationShape operation, SnapshotInputGenerator.TestCase testCase, SymbolProvider symbolProvider,
            String serviceSchemaRef, Symbol protoNew, String opSchemaRef, String errSchemaRef, Symbol errorSymbol,
            StructureShape errorShape, ShapeId protocol, int status
    ) {
        var errName = errorSymbol.getName();
        var testName = "Error_" + errName;
        var fixtureName = errName + ".error";
        return goTemplate("""
                func TestUpdateResponseSnapshot_$name:L(t $testingT:P) {
                    want := $want:W
                    proto := $protoNew:T($service:L)
                    opSchema := """ + opSchemaCtor(protocol, "$err:L") + """

                    req := smithyhttp.NewStackRequest().(*smithyhttp.Request)
                    if err := proto.SerializeRequest($ctx:T(), opSchema, want, req); err != nil {
                        t.Fatal(err)
                    }
                    built := req.Build($ctx:T())
                    var body []byte
                    if built.Body != nil {
                        b, err := io.ReadAll(built.Body)
                        if err != nil {
                            t.Fatal(err)
                        }
                        body = b
                    }
                    $frame:W
                    if err := serdeRespWriteSnapshot($fixture:S, $status:L, built.Header, body); err != nil {
                        t.Fatal(err)
                    }
                }
                """,
                Map.ofEntries(
                        Map.entry("name", testName),
                        Map.entry("fixture", fixtureName),
                        Map.entry("want", testCase.input()),
                        Map.entry("protoNew", protoNew),
                        Map.entry("service", serviceSchemaRef),
                        Map.entry("op", opSchemaRef),
                        Map.entry("err", errSchemaRef),
                        Map.entry("status", status),
                        Map.entry("frame", errorFrameWritable(protocol)),
                        Map.entry("newOpSchema", SmithyGoDependency.SMITHY.func("NewOperationSchema")),
                        Map.entry("testingT", GoStdlibTypes.Testing.T),
                        Map.entry("ctx", GoStdlibTypes.Context.Background)
                ));
    }

    private boolean hasUnwrappedXmlOutput(OperationShape operation, ShapeId protocol) {
        return RestXmlTrait.ID.equals(protocol) && operation.hasTrait(S3_UNWRAPPED_XML_OUTPUT);
    }

    private boolean isQuery(ShapeId protocol) {
        return AwsQueryTrait.ID.equals(protocol) || Ec2QueryTrait.ID.equals(protocol);
    }

    // The throwaway restXml protocol used for the query protocols needs an @http trait on the op schema, which their
    // ops lack.
    private String opSchemaCtor(ShapeId protocol) {
        return opSchemaCtor(protocol, "$out:L");
    }

    private String opSchemaCtor(ShapeId protocol, String shape) {
        if (isQuery(protocol)) {
            return "serdeRespQueryOpSchema($op:L, " + shape + ", " + shape + ")";
        }
        return "$newOpSchema:T($op:L, " + shape + ", " + shape + ")";
    }

    private Writable errorFrameWritable(ShapeId protocol) {
        if (Rpcv2CborTrait.ID.equals(protocol)) {
            return goTemplate("""
                    body = serdeRespSpliceCBORType(t, body, want.ErrorCode())""");
        }
        if (Ec2QueryTrait.ID.equals(protocol)) {
            return goTemplate("""
                    body = serdeRespEC2ErrorEnvelope(body, want.ErrorCode())""");
        }
        if (RestXmlTrait.ID.equals(protocol) || AwsQueryTrait.ID.equals(protocol)) {
            return goTemplate("""
                    body = serdeRespXMLErrorEnvelope(body, want.ErrorCode())""");
        }
        // json
        return goTemplate("""
                body = serdeRespSpliceJSONType(t, body, want.ErrorCode())""");
    }
}
