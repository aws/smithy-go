package software.amazon.smithy.go.codegen;

import static org.hamcrest.MatcherAssert.assertThat;
import static org.hamcrest.Matchers.containsString;
import static software.amazon.smithy.go.codegen.TestUtils.buildMockPluginContext;

import org.junit.jupiter.api.Test;
import software.amazon.smithy.build.MockManifest;
import software.amazon.smithy.model.Model;

public class FlattenedDeserializerTest {
    private static final String MODEL = """
            $version: "2"

            namespace smithy.example

            use aws.protocols#restXml

            @restXml
            service Example {
                version: "2020-01-01"
                operations: [GetThings]
            }

            @http(method: "GET", uri: "/things")
            @readonly
            operation GetThings {
                input := {}
                output := {
                    @xmlFlattened
                    Versions: VersionList
                    @xmlFlattened
                    Markers: MarkerList
                    @xmlFlattened
                    FlatTags: TagMap
                    Names: NameList
                    Tags: TagMap2
                }
            }

            list VersionList {
                member: Version
            }

            list MarkerList {
                member: Marker
            }

            list NameList {
                member: String
            }

            map TagMap {
                key: String
                value: String
            }

            map TagMap2 {
                key: String
                value: String
            }

            structure Version {
                key: String
            }

            structure Marker {
                key: String
            }
            """;

    // generated code is not gofmt'd until it is written to disk
    private String generate() {
        var model = Model.assembler()
                .addUnparsedModel("test.smithy", MODEL)
                .discoverModels()
                .assemble()
                .unwrap();
        var manifest = new MockManifest();
        new GoCodegenPlugin().execute(buildMockPluginContext(model, manifest, "smithy.example#Example"));
        return manifest.getFileString("common_serde.go").get().replaceAll("\\s+", "");
    }

    private static String squash(String code) {
        return code.replaceAll("\\s+", "");
    }

    @Test
    public void flattenedListAppendsToExistingValue() {
        assertThat(generate(), containsString(squash("""
                func deserializeVersionList(d smithy.ShapeDeserializer, s *smithy.Schema, v *[]types.Version) error {
                    if *v == nil {
                        *v = make([]types.Version, 0)
                    }
                """)));
    }

    @Test
    public void flattenedMapAppendsToExistingValue() {
        assertThat(generate(), containsString(squash("""
                func deserializeTagMap(d smithy.ShapeDeserializer, s *smithy.Schema, v *map[string]string) error {
                    if *v == nil {
                        *v = make(map[string]string)
                    }
                """)));
    }

    @Test
    public void unflattenedListAndMapStillReset() {
        var code = generate();

        assertThat(code, containsString(squash("""
                func deserializeNameList(d smithy.ShapeDeserializer, s *smithy.Schema, v *[]string) error {
                    *v = make([]string, 0)
                """)));
        assertThat(code, containsString(squash("""
                func deserializeTagMap2(d smithy.ShapeDeserializer, s *smithy.Schema, v *map[string]string) error {
                    *v = make(map[string]string)
                """)));
    }
}
