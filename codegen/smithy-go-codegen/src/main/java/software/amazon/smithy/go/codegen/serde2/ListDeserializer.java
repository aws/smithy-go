package software.amazon.smithy.go.codegen.serde2;

import static software.amazon.smithy.go.codegen.GoWriter.goTemplate;

import java.util.Map;
import software.amazon.smithy.codegen.core.CodegenException;
import software.amazon.smithy.codegen.core.Symbol;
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
                    *v = make($symbol:T, 0)
                    var vv $memberSymbol:T
                    return smithy.ReadList(d, s, func() error {
                        if isNil, err := d.ReadNil(s.ListMember()); err != nil {
                            return err
                        } else if isNil {
                            var zero $elemSymbol:P
                            *v = append(*v, zero)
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
                "memberSymbol", switch (member.getType()) {
                    case STRING, ENUM -> ShapeUtil.isEnum(member)
                            ? GoUniverseTypes.String : ctx.symbolProvider().toSymbol(member);
                    case INT_ENUM -> GoUniverseTypes.Int32;
                    case DOCUMENT -> SmithyGoDependency.SMITHY_DOCUMENT.valueSymbol("Value");
                    default -> ctx.symbolProvider().toSymbol(member);
                },
                "elemSymbol", SymbolUtils.getReference(ctx.symbolProvider().toSymbol(shape)),
                "zeroValue", renderZeroValue(),
                "deserializeMember", renderDeserializeMember(),
                "cast", renderDenseCast()
        ));
    }

    private void renderSparse(GoWriter writer) {
        writer.writeGoTemplate("""
                func deserialize$shapeName:L(d smithy.ShapeDeserializer, s *smithy.Schema, v *$symbol:T) error {
                    *v = make($symbol:T, 0)
                    return smithy.ReadList(d, s, func() error {
                        if isNil, err := d.ReadNil(s.ListMember()); err != nil {
                            return err
                        } else if isNil {
                            *v = append(*v, nil)
                            return nil
                        }

                        // vv must be declared per-element for sparse since we
                        // are taking its pointer
                        $memberDeclaration:W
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
                "memberSymbol", switch (member.getType()) {
                    case STRING, ENUM -> ShapeUtil.isEnum(member)
                            ? GoUniverseTypes.String : ctx.symbolProvider().toSymbol(member);
                    case INT_ENUM -> GoUniverseTypes.Int32;
                    case DOCUMENT -> SmithyGoDependency.SMITHY_DOCUMENT.valueSymbol("Value");
                    default -> ctx.symbolProvider().toSymbol(member);
                },
                "memberDeclaration", renderSparseMemberDeclaration(),
                "zeroValue", renderZeroValue(),
                "deserializeMember", renderDeserializeMember(),
                "cast", renderSparseCast()
        ));
    }

    private Writable renderSparseMemberDeclaration() {
        Symbol symbol = switch (member.getType()) {
            case STRING, ENUM -> ShapeUtil.isEnum(member)
                    ? GoUniverseTypes.String : ctx.symbolProvider().toSymbol(member);
            case INT_ENUM -> GoUniverseTypes.Int32;
            case DOCUMENT -> SmithyGoDependency.SMITHY_DOCUMENT.valueSymbol("Value");
            default -> ctx.symbolProvider().toSymbol(member);
        };
        if (member.getType() == software.amazon.smithy.model.shapes.ShapeType.BIG_INTEGER) {
            return goTemplate("var vv *$T", symbol);
        }
        return goTemplate("var vv $T", symbol);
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
            case BLOB, LIST, SET, MAP, UNION, BIG_INTEGER ->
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

            // sparse vv is already a *big.Int. dense vv is a big.Int value,
            // so read through a pointer and copy it out
            case BIG_INTEGER -> shape.hasTrait(SparseTrait.class)
                    ? goTemplate("d.ReadBigInt(s.ListMember(), &vv)")
                    : goTemplate("""
                    func() error {
                        var vp *$T
                        if err := d.ReadBigInt(s.ListMember(), &vp); err != nil {
                            return err
                        }
                        vv = *vp
                        return nil
                    }()""", ctx.symbolProvider().toSymbol(member));
            case BIG_DECIMAL ->
                    goTemplate("d.ReadBigDecimal(s.ListMember(), &vv)");
            case MEMBER, OPERATION, RESOURCE, SERVICE ->
                    throw new CodegenException("invalid shape type " + shape.getType());
        };
    }
}
