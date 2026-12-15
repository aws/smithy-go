package software.amazon.smithy.go.codegen.serde2;

import static software.amazon.smithy.go.codegen.GoWriter.goTemplate;

import java.util.Map;
import software.amazon.smithy.codegen.core.CodegenException;
import software.amazon.smithy.go.codegen.GoCodegenContext;
import software.amazon.smithy.go.codegen.GoUniverseTypes;
import software.amazon.smithy.go.codegen.GoWriter;
import software.amazon.smithy.go.codegen.ProtocolDocumentGenerator;
import software.amazon.smithy.go.codegen.SmithyGoDependency;
import software.amazon.smithy.go.codegen.SymbolUtils;
import software.amazon.smithy.go.codegen.Writable;
import software.amazon.smithy.go.codegen.util.ShapeUtil;
import software.amazon.smithy.model.shapes.ListShape;
import software.amazon.smithy.model.shapes.Shape;
import software.amazon.smithy.model.traits.SparseTrait;

public class ListDeserializer implements Writable {
    private final GoCodegenContext ctx;
    private final ListShape shape;
    private final Shape member;

    public ListDeserializer(GoCodegenContext ctx, ListShape shape) {
        this.ctx = ctx;
        this.shape = shape;
        this.member = ShapeUtil.expectMember(ctx.model(), shape);
    }

    @Override
    public void accept(GoWriter writer) {
        writer.addUseImports(SmithyGoDependency.SMITHY);
        if (shape.hasTrait(SparseTrait.class)) {
            renderSparse(writer);
        } else {
            renderDense(writer);
        }
    }

    private void renderDense(GoWriter writer) {
        // https://github.com/aws/aws-sdk-go-v2/issues/3589
        // translate a list null value to its zero-value to stop services that have sparse data  
        // but don't mark it as such from breaking
        writer.writeGoTemplate("""
                func deserialize$shapeName:L(d smithy.ShapeDeserializer, s *smithy.Schema, v *$symbol:T) error {
                    $init:W
                    var vv $memberSymbol:T
                    return smithy.ReadList(d, s, func() error {
                        if isNil, err := d.ReadNil(s.ListMember()); err != nil {
                            return err
                        } else if isNil {
                            $nilElement:W
                            return nil
                        }

                        $zeroValue:W
                        if err := $deserializeMember:W; err != nil {
                            return err
                        }

                        *v = append(*v, $cast:W)
                        return nil
                    })
                }
                """, Map.of(
                "shapeName", shape.getId().getName(),
                "symbol", ctx.symbolProvider().toSymbol(shape),
                "init", renderInit(),
                "memberSymbol", switch (member.getType()) {
                    case STRING, ENUM -> ShapeUtil.isEnum(member)
                            ? GoUniverseTypes.String : ctx.symbolProvider().toSymbol(member);
                    case INT_ENUM -> GoUniverseTypes.Int32;
                    case DOCUMENT -> SmithyGoDependency.SMITHY_DOCUMENT.valueSymbol("Value");
                    default -> ctx.symbolProvider().toSymbol(member);
                },
                "nilElement", renderDenseNilElement(),
                "zeroValue", renderZeroValue(),
                "deserializeMember", renderDeserializeMember(),
                "cast", renderDenseCast()
        ));
    }

    private void renderSparse(GoWriter writer) {
        writer.writeGoTemplate("""
                func deserialize$shapeName:L(d smithy.ShapeDeserializer, s *smithy.Schema, v *$symbol:T) error {
                    $init:W
                    return smithy.ReadList(d, s, func() error {
                        if isNil, err := d.ReadNil(s.ListMember()); err != nil {
                            return err
                        } else if isNil {
                            *v = append(*v, nil)
                            return nil
                        }

                        // vv must be declared per-element for sparse since we
                        // are taking its pointer
                        var vv $memberSymbol:T
                        $zeroValue:W
                        if err := $deserializeMember:W; err != nil {
                            return err
                        }

                        *v = append(*v, $cast:W)
                        return nil
                    })
                }
                """, Map.of(
                "shapeName", shape.getId().getName(),
                "symbol", ctx.symbolProvider().toSymbol(shape),
                "init", renderInit(),
                "memberSymbol", switch (member.getType()) {
                    case STRING, ENUM -> ShapeUtil.isEnum(member)
                            ? GoUniverseTypes.String : ctx.symbolProvider().toSymbol(member);
                    case INT_ENUM -> GoUniverseTypes.Int32;
                    case DOCUMENT -> SmithyGoDependency.SMITHY_DOCUMENT.valueSymbol("Value");
                    default -> ctx.symbolProvider().toSymbol(member);
                },
                "zeroValue", renderZeroValue(),
                "deserializeMember", renderDeserializeMember(),
                "cast", renderSparseCast()
        ));
    }

    // a null element of a dense list is its zero value, which for the big number
    // types is an allocated zero rather than a nil pointer
    private Writable renderDenseNilElement() {
        return switch (member.getType()) {
            case BIG_INTEGER -> goTemplate("*v = append(*v, new($T))", SmithyGoDependency.BIG.valueSymbol("Int"));
            case BIG_DECIMAL -> goTemplate("*v = append(*v, &$T{Mantissa: new($T)})",
                    SmithyGoDependency.SMITHY.valueSymbol("BigDecimal"), SmithyGoDependency.BIG.valueSymbol("Int"));
            default -> goTemplate("var zero $P\n*v = append(*v, zero)",
                    SymbolUtils.getReference(ctx.symbolProvider().toSymbol(shape)));
        };
    }

    private Writable renderZeroValue() {
        return switch (member.getType()) {
            case STRUCTURE ->
                    goTemplate("vv = $T{}", ctx.symbolProvider().toSymbol(member));
            case LIST, SET, MAP ->
                    goTemplate("vv = nil");
            default -> goTemplate("");
        };
    }

    private Writable renderSparseCast() {
        return switch (member.getType()) {
            case STRING, ENUM, INT_ENUM -> ShapeUtil.isEnum(member)
                    ? goTemplate("""
                    func() *$1T {
                        ev := $1T(vv)
                        return &ev
                    }()""", ctx.symbolProvider().toSymbol(member))
                    : goTemplate("&vv");

            // don't need the address-of: these are all nil-able value types
            case BLOB, LIST, SET, MAP, UNION, BIG_INTEGER, BIG_DECIMAL ->
                    goTemplate("vv");

            case DOCUMENT -> renderDocumentCast();

            default -> goTemplate("&vv");
        };
    }

    private Writable renderDenseCast() {
        return switch (member.getType()) {
            case STRING, ENUM, INT_ENUM -> ShapeUtil.isEnum(member)
                    ? goTemplate("$T(vv)", ctx.symbolProvider().toSymbol(member))
                    : goTemplate("vv");
            case DOCUMENT -> renderDocumentCast();
            default -> goTemplate("vv");
        };
    }

    private Writable renderDocumentCast() {
        var unmarshaler = ProtocolDocumentGenerator.Utilities.getInternalDocumentSymbolBuilder(
                ctx.settings(), ProtocolDocumentGenerator.INTERNAL_NEW_DOCUMENT_UNMARSHALER_FUNC).build();
        return goTemplate("""
                func() $T {
                    if ov, ok := vv.(smithydocument.Opaque); ok {
                        return $T(ov.Value)
                    }
                    return nil
                }()""", ctx.symbolProvider().toSymbol(member), unmarshaler);
    }

    private Writable renderDeserializeMember() {
        return switch (member.getType()) {
            case BYTE ->
                    goTemplate("d.ReadInt8(s.ListMember(), &vv)");
            case SHORT ->
                    goTemplate("d.ReadInt16(s.ListMember(), &vv)");
            case INTEGER, INT_ENUM ->
                    goTemplate("d.ReadInt32(s.ListMember(), &vv)");
            case LONG ->
                    goTemplate("d.ReadInt64(s.ListMember(), &vv)");

            case FLOAT ->
                    goTemplate("d.ReadFloat32(s.ListMember(), &vv)");
            case DOUBLE ->
                    goTemplate("d.ReadFloat64(s.ListMember(), &vv)");

            case STRING, ENUM ->
                    goTemplate("d.ReadString(s.ListMember(), &vv)");
            case BOOLEAN ->
                    goTemplate("d.ReadBool(s.ListMember(), &vv)");
            case TIMESTAMP ->
                    goTemplate("d.ReadTime(s.ListMember(), &vv)");
            case BLOB ->
                    goTemplate("d.ReadBlob(s.ListMember(), &vv)");

            case LIST, SET, MAP, UNION ->
                    goTemplate("deserialize$L(d, s.ListMember(), &vv)", member.getId().getName());
            case STRUCTURE ->
                    goTemplate("vv.Deserialize(d)");
            case DOCUMENT ->
                    goTemplate("d.ReadDocument(s.ListMember(), &vv)");

            case BIG_INTEGER ->
                    goTemplate("d.ReadBigInt(s.ListMember(), &vv)");
            case BIG_DECIMAL ->
                    goTemplate("d.ReadBigDecimal(s.ListMember(), &vv)");
            case MEMBER, OPERATION, RESOURCE, SERVICE ->
                    throw new CodegenException("invalid shape type " + shape.getType());
        };
    }

    private Writable renderInit() {
        var make = goTemplate("*v = make($T, 0)", ctx.symbolProvider().toSymbol(shape));
        if (!ShapeUtil.isTargetOfXmlFlattened(ctx.model(), shape)) {
            return make;
        }

        return goTemplate("""
                if *v == nil {
                    $W
                }""", make);
    }
}
