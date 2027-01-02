package software.amazon.smithy.go.codegen;

import static software.amazon.smithy.go.codegen.TestUtils.buildPluginContext;
import static software.amazon.smithy.go.codegen.TestUtils.hasGoInstalled;
import static software.amazon.smithy.go.codegen.TestUtils.makeGoModule;
import static software.amazon.smithy.go.codegen.TestUtils.testGoModule;

import java.nio.file.Files;
import java.util.logging.Logger;
import org.junit.jupiter.api.Test;
import software.amazon.smithy.build.FileManifest;
import software.amazon.smithy.model.Model;

public class ProtocolDocumentGeneratorTest {
    private static final Logger LOGGER = Logger.getLogger(ProtocolDocumentGeneratorTest.class.getName());

    private static final String MODULE = "github.com/aws/smithy-go/internal/testdocument";

    private static final String MODEL = """
            $version: "2"

            namespace smithy.example

            use aws.protocols#restJson1

            @restJson1
            service Example {
                version: "2020-01-01"
                operations: [PutThing]
            }

            @http(method: "POST", uri: "/thing")
            operation PutThing {
                input := {
                    value: Document
                }
                output := {}
            }
            """;

    private static final String GO_TEST = """
            package document_test

            import (
                "reflect"
                "testing"

                smithydocument "github.com/aws/smithy-go/document"
                "github.com/aws/smithy-go/internal/testdocument/document"
            )

            type thing struct {
                Name  string `document:"name"`
                Count int64  `document:"count"`
            }

            func TestLazyDocumentUnmarshalStruct(t *testing.T) {
                want := thing{Name: "a", Count: 9007199254740993}

                var got thing
                if err := document.NewLazyDocument(want).UnmarshalSmithyDocument(&got); err != nil {
                    t.Fatal(err)
                }
                if got != want {
                    t.Errorf("got %#v, want %#v", got, want)
                }
            }

            func TestLazyDocumentUnmarshalInterface(t *testing.T) {
                var got any
                if err := document.NewLazyDocument(thing{Name: "a", Count: 1}).UnmarshalSmithyDocument(&got); err != nil {
                    t.Fatal(err)
                }
                want := map[string]any{"name": "a", "count": smithydocument.Number("1")}
                if !reflect.DeepEqual(got, want) {
                    t.Errorf("got %#v, want %#v", got, want)
                }
            }

            func TestLazyDocumentUnmarshalNotPointer(t *testing.T) {
                if err := document.NewLazyDocument("a").UnmarshalSmithyDocument(""); err == nil {
                    t.Error("got no error, want one for a non-pointer")
                }
            }
            """;

    @Test
    public void lazyDocumentUnmarshals() throws Exception {
        if (!hasGoInstalled()) {
            LOGGER.warning("Skipping lazyDocumentUnmarshals, go command cannot be executed.");
            return;
        }

        var testPath = Files.createTempDirectory(getClass().getName());
        LOGGER.warning("generating test suites into " + testPath);

        var model = Model.assembler()
                .addUnparsedModel("test.smithy", MODEL)
                .discoverModels()
                .assemble()
                .unwrap();
        new GoCodegenPlugin().execute(buildPluginContext(model, FileManifest.create(testPath),
                "smithy.example#Example", MODULE, "0.0.1", true));
        Files.writeString(testPath.resolve("document/document_test.go"), GO_TEST);

        makeGoModule(testPath);
        testGoModule(testPath);
    }
}
