package software.amazon.smithy.go.codegen;

import static org.junit.jupiter.api.Assumptions.assumeTrue;
import static software.amazon.smithy.go.codegen.testutils.ExecuteCommand.execute;

import java.nio.file.Files;
import java.nio.file.Path;
import org.junit.jupiter.api.io.TempDir;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;
import software.amazon.smithy.build.FileManifest;
import software.amazon.smithy.build.TransformContext;
import software.amazon.smithy.model.Model;
import software.amazon.smithy.rulesengine.transforms.CompileBdd;

class EndpointResolverTest {
    @ParameterizedTest
    @ValueSource(strings = {"ruleset", "bdd"})
    void resolvesModeledEndpoints(String representation, @TempDir Path dir) throws Exception {
        assumeTrue(TestUtils.hasGoInstalled());
        var model = Model.assembler().discoverModels().addUnparsedModel("test.smithy", """
                $version: "2"
                namespace example

                @aws.protocols#restJson1
                @smithy.rules#endpointRuleSet(
                    version: "1.0"
                    parameters: { Endpoint: { type: "String", builtIn: "SDK::Endpoint", required: false } }
                    rules: [
                        {
                            conditions: [{ fn: "isSet", argv: [{ ref: "Endpoint" }] }]
                            type: "endpoint"
                            endpoint: { url: { ref: "Endpoint" } }
                        }
                        { conditions: [], type: "endpoint", endpoint: { url: "https://example.com" } }
                    ]
                )
                service Example { version: "1", operations: [GetItem] }

                @http(method: "GET", uri: "/")
                @readonly
                operation GetItem {}
                """).assemble().unwrap();
        if (representation.equals("bdd")) {
            model = new CompileBdd().transform(TransformContext.builder().model(model).build());
        }

        new GoCodegenPlugin().execute(TestUtils.buildPluginContext(model, FileManifest.create(dir),
                "example#Example", "example.com/client", "0.0.1", true));
        Files.writeString(dir.resolve("resolver_test.go"), """
                package client

                import "testing"

                func TestCustomResolver(t *testing.T) {
                    custom := &struct{ EndpointResolverV2 }{}
                    if New(Options{EndpointResolverV2: custom}).Options().EndpointResolverV2 != custom {
                        t.Fatal("client replaced the supplied endpoint resolver")
                    }
                }

                func TestEndpoint(t *testing.T) {
                    override := "https://override.example.com"
                    for _, tc := range []struct {
                        base *string
                        want string
                    }{{nil, "https://example.com"}, {&override, override}} {
                        options := New(Options{BaseEndpoint: tc.base}).Options()
                        params, err := bindEndpointParams(t.Context(), nil, options)
                        if err != nil {
                            t.Fatal(err)
                        }
                        endpoint, err := options.EndpointResolverV2.ResolveEndpoint(t.Context(), *params)
                        if err != nil {
                            t.Fatal(err)
                        }
                        if got := endpoint.URI.String(); got != tc.want {
                            t.Errorf("got %q, want %q", got, tc.want)
                        }
                    }
                }
                """);
        execute(dir.toFile(), "go", "mod", "edit", "-replace",
                "github.com/aws/smithy-go=" + TestUtils.getRepoRootDir());
        execute(dir.toFile(), "go", "mod", "tidy");
        TestUtils.testGoModule(dir);
    }
}
