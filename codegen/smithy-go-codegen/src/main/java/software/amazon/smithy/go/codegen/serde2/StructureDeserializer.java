package software.amazon.smithy.go.codegen.serde2;

import java.util.Collections;
import java.util.Comparator;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.WeakHashMap;
import software.amazon.smithy.codegen.core.Symbol;
import software.amazon.smithy.go.codegen.GoCodegenContext;
import software.amazon.smithy.go.codegen.GoWriter;
import software.amazon.smithy.go.codegen.ProtocolDocumentGenerator;
import software.amazon.smithy.go.codegen.SchemaGenerator;
import software.amazon.smithy.go.codegen.SmithyGoDependency;
import software.amazon.smithy.go.codegen.UnsupportedShapeException;
import software.amazon.smithy.go.codegen.Writable;
import software.amazon.smithy.go.codegen.integration.GoIntegration;
import software.amazon.smithy.go.codegen.knowledge.GoPointableIndex;
import software.amazon.smithy.go.codegen.util.ShapeUtil;
import software.amazon.smithy.model.loader.Prelude;
import software.amazon.smithy.model.shapes.MemberShape;
import software.amazon.smithy.model.shapes.Shape;
import software.amazon.smithy.model.shapes.ShapeId;
import software.amazon.smithy.model.shapes.StructureShape;
import software.amazon.smithy.model.traits.StreamingTrait;

public class StructureDeserializer implements Writable {
    // building the plugins of every integration is expensive, so resolve the overrides once per service
    private static final Map<List<GoIntegration>, Map<ShapeId, Symbol>> DESERIALIZER_OVERRIDES =
            Collections.synchronizedMap(new WeakHashMap<>());

    private final GoCodegenContext ctx;
    private final StructureShape shape;
    private final Symbol receiver;
    private final GoPointableIndex nilIndex;

    public StructureDeserializer(GoCodegenContext ctx, StructureShape shape) {
        this(ctx, shape, ctx.symbolProvider().toSymbol(shape));
    }

    /**
     * Deserializes shape into the struct named by receiver, which may differ from the shape's own symbol (e.g. the
     * synthetic initial reply of an event stream operation).
     */
    public StructureDeserializer(GoCodegenContext ctx, StructureShape shape, Symbol receiver) {
        this.ctx = ctx;
        this.shape = shape;
        this.receiver = receiver;

        this.nilIndex = GoPointableIndex.of(ctx.model());
    }

    @Override
    public void accept(GoWriter writer) {
        writer.addImport(ctx.settings().getModuleName() + "/schemas", "schemas");
        if (Prelude.isPublicPreludeShape(shape)) {
            writer.addUseImports(SmithyGoDependency.SMITHY_PRELUDE);
        }
        writer.addUseImports(SmithyGoDependency.SMITHY);

        var symbol = receiver;
        var members = shape.members().stream()
                .filter(m -> !StreamingTrait.isEventStream(ctx.model(), m))
                .filter(m -> !ctx.model().expectShape(m.getTarget()).hasTrait(StreamingTrait.class))
                .sorted(Comparator.comparing(MemberShape::getMemberName))
                .toList();
        writer.openBlock("func (v *$L) Deserialize(d smithy.ShapeDeserializer) error {", "}", symbol.getName(), () -> {
            writer.openBlock("return smithy.ReadStruct(d, $L, func(s *smithy.Schema) error {", "})", SchemaGenerator.getSchemaRef(shape, ctx.service()), () -> {
                writer.openBlock("switch s {", "}", () -> {
                    for (var member : members) {
                        writer.write("case $L:", SchemaGenerator.getMemberSchemaRef(shape, member, ctx.service()));
                        renderMember(writer, member, ctx.model().expectShape(member.getTarget()), "v." + ctx.symbolProvider().toMemberName(member));
                    }
                });
                writer.write("return nil");
            });
        });
    }

    private Optional<Symbol> shapeDeserializerOverride(Shape target) {
        var overrides = DESERIALIZER_OVERRIDES.computeIfAbsent(ctx.integrations(), integrations -> {
            var result = new HashMap<ShapeId, Symbol>();
            integrations.stream()
                    .flatMap(it -> it.getClientPlugins(ctx.model(), ctx.service()).stream())
                    .forEach(it -> result.putAll(it.getShapeDeserializers()));
            return result;
        });

        return Optional.ofNullable(overrides.get(target.getId()));
    }

    private void renderMember(GoWriter writer, MemberShape member, Shape target, String ident) {
        var schemaName = SchemaGenerator.getMemberSchemaRef(shape, member, ctx.service());
        var override = shapeDeserializerOverride(target);
        if (override.isPresent()) {
            writer.write("""
                    var sv string
                    if err := d.ReadString($1L, &sv); err != nil {
                        return err
                    }
                    ov, err := $2T(sv)
                    if err != nil {
                        return err
                    }
                    $3L = ov
                    return nil""", schemaName, override.get(), ident);
            return;
        }

        var isNillable = nilIndex.isNillable(member);
        switch (target.getType()) {
            case BYTE ->
                    writeReadScalar(writer, isNillable, ident, schemaName, "ReadInt8", "int8");
            case SHORT ->
                    writeReadScalar(writer, isNillable, ident, schemaName, "ReadInt16", "int16");
            case INTEGER ->
                    writeReadScalar(writer, isNillable, ident, schemaName, "ReadInt32", "int32");
            case LONG ->
                    writeReadScalar(writer, isNillable, ident, schemaName, "ReadInt64", "int64");

            case FLOAT ->
                    writeReadScalar(writer, isNillable, ident, schemaName, "ReadFloat32", "float32");
            case DOUBLE ->
                    writeReadScalar(writer, isNillable, ident, schemaName, "ReadFloat64", "float64");

            case STRING, ENUM -> {
                    if (ShapeUtil.isEnum(target)) {
                        writer.write("""
                                var ev string
                                if err := d.ReadString($1L, &ev); err != nil {
                                    return err
                                }
                                $2L = $3T(ev)
                                return nil""", schemaName, ident, ctx.symbolProvider().toSymbol(target));
                    } else {
                        writeReadScalar(writer, isNillable, ident, schemaName, "ReadString", "string");
                    }
            }
            case INT_ENUM ->
                    writer.write("""
                            var ev int32
                            if err := d.ReadInt32($1L, &ev); err != nil {
                                return err
                            }
                            $2L = $3T(ev)
                            return nil""", schemaName, ident, ctx.symbolProvider().toSymbol(target));
            case BOOLEAN ->
                    writeReadScalar(writer, isNillable, ident, schemaName, "ReadBool", "bool");
            case TIMESTAMP ->
                    writeReadScalar(writer, isNillable, ident, schemaName, "ReadTime", "time.Time");
            case BLOB ->
                    writer.write("return d.ReadBlob($L, &$L)", schemaName, ident);

            case BIG_INTEGER -> {
                if (nilIndex.isNillable(member)) {
                    writer.write("return d.ReadBigInt($L, &$L)", schemaName, ident);
                } else {
                    String valueIdent = ctx.symbolProvider().toMemberName(member) + "Value";
                    writer.openBlock("{", "}", () -> {
                        writer.write("var $L *$T", valueIdent, ctx.symbolProvider().toSymbol(target));
                        writer.write("if err := d.ReadBigInt($L, &$L); err != nil { return err }",
                                schemaName, valueIdent);
                        writer.write("$L = *$L", ident, valueIdent);
                    });
                    writer.write("return nil");
                }
            }
            case BIG_DECIMAL -> {
                if (nilIndex.isNillable(member)) {
                    writer.write("""
                            $1L = &$2T{}
                            return d.ReadBigDecimal($3L, $1L)""", ident, ctx.symbolProvider().toSymbol(target), schemaName);
                } else {
                    writer.write("return d.ReadBigDecimal($L, &$L)", schemaName, ident);
                }
            }

            case LIST, SET, MAP, UNION ->
                    writer.write("return deserialize$L(d, $L, &$L)", target.getId().getName(), schemaName, ident);
            case STRUCTURE -> {
                if (nilIndex.isNillable(member)) {
                    writer.write("""
                            $1L = &$2T{}
                            return $1L.Deserialize(d)""", ident, ctx.symbolProvider().toSymbol(target));
                } else {
                    writer.write("return $L.Deserialize(d)", ident);
                }
            }
            case DOCUMENT -> {
                var unmarshaler = ProtocolDocumentGenerator.Utilities.getInternalDocumentSymbolBuilder(
                        ctx.settings(), ProtocolDocumentGenerator.INTERNAL_NEW_DOCUMENT_UNMARSHALER_FUNC).build();
                writer.addUseImports(SmithyGoDependency.SMITHY_DOCUMENT);
                writer.write("""
                        var dv smithydocument.Value
                        if err := d.ReadDocument($L, &dv); err != nil {
                            return err
                        }
                        if ov, ok := dv.(smithydocument.Opaque); ok {
                            $L = $T(ov.Value)
                        }
                        return nil""", schemaName, ident, unmarshaler);
            }

            // invalid in this context
            case MEMBER, SERVICE, RESOURCE, OPERATION -> throw new UnsupportedShapeException(target.getType());
        }
    }

    private void writeReadScalar(GoWriter writer, boolean isNillable, String ident, String schemaName,
                                 String readMethod, String goType) {
        if (isNillable) {
            writer.write("$1L = new($4L)\nreturn d.$3L($2L, $1L)", ident, schemaName, readMethod, goType);
        } else {
            writer.write("return d.$3L($2L, &$1L)", ident, schemaName, readMethod);
        }
    }
}
