package software.amazon.smithy.go.codegen;

import java.util.ArrayDeque;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Comparator;
import java.util.HashMap;
import java.util.HashSet;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.TreeMap;
import java.util.TreeSet;
import software.amazon.smithy.model.loader.Prelude;
import software.amazon.smithy.model.node.Node;
import software.amazon.smithy.model.shapes.MemberShape;
import software.amazon.smithy.model.shapes.ShapeId;
import software.amazon.smithy.model.shapes.ServiceShape;
import software.amazon.smithy.model.shapes.Shape;
import software.amazon.smithy.model.shapes.ShapeType;
import software.amazon.smithy.model.traits.Trait;
import software.amazon.smithy.utils.SmithyInternalApi;
import software.amazon.smithy.utils.StringUtils;

/**
 * Generates the schemas of a service as package-level variables.
 *
 * <p>Every schema is a variable initialized with {@code smithy.NewStaticSchema}, through small helpers that the
 * compiler inlines, so that it lays the schema out statically in the binary instead of building it with code at
 * startup. Internal schema variables have short names derived from a hash of the schema name (see
 * {@link StaticSchemaNames}), while trait-set variables retain sequential {@code t1}, {@code t2}, ... names. The
 * exported variables keep their names. A shape's members are a {@code smithy.SchemaMembers} variable, shared by the
 * shape and by every member that targets it.
 *
 * <p>Go rejects package-level variables whose initializers refer to each other in a cycle, which recursive shapes
 * would otherwise produce. For every member that closes such a cycle, the initializer leaves out the reference to
 * the target's members and an {@code init} function sets it.
 */
@SmithyInternalApi
public class StaticSchemasGenerator implements Writable {
    private static final String PRELUDE_NAMESPACE = "smithy.api";

    // Shapes with more members than this get a lookup table if one can be found; the runtime scans the others
    // (staticLinearMemberLimit).
    private static final int LINEAR_MEMBER_LIMIT = 8;
    private static final int MAX_SEED = 1 << 17;
    private static final int MAX_SLOTS = 1 << 16;
    private static final int SLOTS_PER_LINE = 24;

    // Base-62 digits in an internal variable name. 62^4 codes keep collisions, which are resolved deterministically,
    // to a handful in the largest files while adding one character per name over sequential numbering.
    static final int CODE_LENGTH = 4;

    // Names declared by the generated file besides the schema variables.
    private static final Set<String> HELPERS = Set.of("ns", "n", "p", "s", "f", "l", "lh", "smithy", "smithytraits");

    private final GoCodegenContext ctx;
    private final List<Shape> shapes;

    private final List<Entry> entries = new ArrayList<>();
    private final Map<String, Entry> entryByVar = new HashMap<>();
    private final Map<String, Entry> prelude = new LinkedHashMap<>();
    private final Map<TraitSetKey, Integer> traitSetIds = new HashMap<>();
    private final List<TraitSet> traitSets = new ArrayList<>();
    private Map<String, String> codes = Map.of(); // schema name to the code of its variables

    /**
     * Creates the generator.
     *
     * @param ctx    the codegen context
     * @param shapes the shapes to generate schemas for, in output order. Prelude shapes are skipped.
     */
    public StaticSchemasGenerator(GoCodegenContext ctx, List<Shape> shapes) {
        this.ctx = ctx;
        this.shapes = shapes;
    }

    static final class TraitRef {
        private final int index; // -1 if the trait has no reserved index
        private final Trait trait;
        private final ShapeId id;

        TraitRef(Trait trait) {
            this.trait = trait;
            this.id = trait.toShapeId();
            this.index = DefaultTraitGenerators.traitIndex(trait.toShapeId());
        }
    }

    private record TraitKey(ShapeId id, Node node) {
    }

    private record TraitSetKey(List<TraitKey> traits, long directMask) {
    }

    static final class TraitSet {
        private final TreeMap<Integer, TraitRef> indexed = new TreeMap<>();
        private final TreeMap<String, TraitRef> other = new TreeMap<>();
        private long directMask;

        private boolean isEmpty() {
            return indexed.isEmpty() && other.isEmpty() && directMask == 0;
        }

        private TraitSetKey key() {
            var traits = new ArrayList<TraitKey>(indexed.size() + other.size());
            indexed.forEach((i, t) -> traits.add(new TraitKey(t.id, t.trait.toNode())));
            other.forEach((i, t) -> traits.add(new TraitKey(t.id, t.trait.toNode())));
            return new TraitSetKey(List.copyOf(traits), directMask);
        }
    }

    private static final class Entry {
        private Shape shape; // null for prelude entries
        private String varName;
        private String namespace;
        private String name;
        private String type;
        private List<TraitRef> traits = List.of();
        private List<MemberShape> members = List.of();
        private int[] slots;
        private long seed;
        private final Set<Integer> backEdges = new HashSet<>(); // positions of members that close a cycle

        private boolean hasMembers() {
            return !members.isEmpty();
        }
    }

    @Override
    public void accept(GoWriter writer) {
        var service = ctx.service();
        collectEntries(service);
        findBackEdges();
        render(writer, service);
    }

    private void collectEntries(ServiceShape service) {
        var seen = new HashSet<String>();
        for (var shape : shapes) {
            if (Prelude.isPublicPreludeShape(shape)) {
                continue;
            }

            var varName = SchemaGenerator.getSchemaName(shape, service);
            if (!seen.add(varName)) {
                continue;
            }

            var modelId = SchemaGenerator.modelShapeID(shape);
            var entry = new Entry();
            entry.shape = shape;
            entry.varName = varName;
            entry.namespace = modelId.getNamespace();
            entry.name = modelId.getName();
            entry.type = typeName(shape);
            entry.members = new ArrayList<>(shape.members());
            if (shape.getType() == ShapeType.MAP) {
                // The runtime finds a map's key and value by position, so the key must come first.
                entry.members.sort(Comparator.comparingInt(m -> m.getMemberName().equals("key") ? 0 : 1));
            }
            entry.traits = traitRefs(shape.getAllTraits().values());
            if (entry.members.size() > LINEAR_MEMBER_LIMIT) {
                buildNameHash(entry);
            }

            entries.add(entry);
            entryByVar.put(varName, entry);
        }

        for (var entry : entries) {
            for (var member : entry.members) {
                var target = ctx.model().expectShape(member.getTarget());
                if (!Prelude.isPublicPreludeShape(target)) {
                    continue;
                }

                var key = SchemaGenerator.getSchemaName(target, service);
                if (prelude.containsKey(key)) {
                    continue;
                }
                if (!target.members().isEmpty()) {
                    throw new IllegalStateException("prelude shape with members: " + target.getId());
                }

                var p = new Entry();
                p.varName = key;
                p.namespace = PRELUDE_NAMESPACE;
                p.name = target.getId().getName();
                p.type = typeName(target);
                prelude.put(key, p);
            }
        }
    }

    // Marks the members whose reference to their target's members closes a cycle among the members variables, found
    // with a depth-first search in output order so that generation is deterministic.
    private void findBackEdges() {
        var state = new HashMap<Entry, Integer>(); // 1 = on the stack, 2 = done
        for (var root : entries) {
            if (!root.hasMembers() || state.containsKey(root)) {
                continue;
            }

            var stack = new ArrayDeque<int[]>();
            var nodes = new ArrayDeque<Entry>();
            state.put(root, 1);
            nodes.push(root);
            stack.push(new int[]{0});
            while (!nodes.isEmpty()) {
                var node = nodes.peek();
                var pos = stack.peek();
                if (pos[0] == node.members.size()) {
                    state.put(node, 2);
                    nodes.pop();
                    stack.pop();
                    continue;
                }

                var i = pos[0]++;
                var target = targetEntry(node.members.get(i));
                if (!target.hasMembers()) {
                    continue;
                }

                var s = state.get(target);
                if (s == null) {
                    state.put(target, 1);
                    nodes.push(target);
                    stack.push(new int[]{0});
                } else if (s == 1) {
                    node.backEdges.add(i);
                }
            }
        }
    }

    private void buildNameHash(Entry entry) {
        var names = entry.members.stream().map(MemberShape::getMemberName).toList();
        var table = findNameHash(names);
        if (table == null) {
            return;
        }

        entry.slots = table.slots();
        entry.seed = table.seed();
    }

    record NameHash(int[] slots, long seed) {
    }

    /**
     * Searches for a seed under which no two names share a slot, growing the table when none is found.
     *
     * @param names the member names, in definition order
     * @return the table, or null if there is no perfect hash within the search limits, which is the case for very
     *         large shapes such as the EC2 instance type enum. The runtime looks those up through a map.
     */
    static NameHash findNameHash(List<String> names) {
        int size = 1;
        while (size < 2 * names.size()) {
            size <<= 1;
        }

        var used = new int[names.size()];
        for (; size <= MAX_SLOTS; size <<= 1) {
            var table = new int[size];
            for (long seed = 1; seed < MAX_SEED; seed++) {
                int placed = 0;
                for (; placed < names.size(); placed++) {
                    int slot = (int) (StaticNameHash.hash(names.get(placed), seed) & (size - 1));
                    if (table[slot] != 0) {
                        break;
                    }
                    // slot value is the member's position + 1, so that 0 can mean empty
                    table[slot] = placed + 1;
                    used[placed] = slot;
                }
                if (placed == names.size()) {
                    return new NameHash(table, seed);
                }

                for (int i = 0; i < placed; i++) {
                    table[used[i]] = 0;
                }
            }
        }
        return null;
    }

    private Entry targetEntry(MemberShape member) {
        var target = ctx.model().expectShape(member.getTarget());
        var key = SchemaGenerator.getSchemaName(target, ctx.service());
        var entry = Prelude.isPublicPreludeShape(target) ? prelude.get(key) : entryByVar.get(key);
        if (entry == null) {
            throw new IllegalStateException("no schema generated for " + target.getId());
        }
        return entry;
    }

    private static String typeName(Shape shape) {
        return StringUtils.capitalize(shape.getType().toString());
    }

    private static List<TraitRef> traitRefs(java.util.Collection<Trait> traits) {
        var refs = new ArrayList<TraitRef>();
        for (var trait : traits) {
            if (DefaultTraitGenerators.forTrait(trait.toShapeId()) != null) {
                refs.add(new TraitRef(trait));
            }
        }
        return refs;
    }

    static void put(TraitSet set, TraitRef ref, boolean direct) {
        if (ref.index >= 0) {
            set.indexed.put(ref.index, ref);
            if (direct) {
                set.directMask |= 1L << ref.index;
            }
        } else {
            set.other.put(ref.id.toString(), ref);
        }
    }

    private static TraitSet shapeTraits(Entry entry) {
        var set = new TraitSet();
        for (var ref : entry.traits) {
            put(set, ref, true);
        }
        return set;
    }

    // A member inherits all of its target's traits, then applies its own on
    // top of them. Only the member's own indexed traits are marked direct.
    private static TraitSet memberTraits(Entry target, MemberShape member) {
        var set = new TraitSet();
        for (var ref : target.traits) {
            put(set, ref, false);
        }
        for (var ref : traitRefs(member.getAllTraits().values())) {
            put(set, ref, true);
        }
        return set;
    }

    // Returns the trait set's index, or -1 for an empty set.
    int internTraitSet(TraitSet set) {
        if (set.isEmpty()) {
            return -1;
        }

        var key = set.key();
        var id = traitSetIds.get(key);
        if (id == null) {
            id = traitSets.size();
            traitSets.add(set);
            traitSetIds.put(key, id);
        }
        return id;
    }

    // Internal variable names are a one-letter prefix and the fixed-length code of the schema name (see
    // StaticSchemaNames), so that they are short and stay the same when other shapes are added or removed:
    //   s<code> schema, e<code> its extensions, i<code> shape name, m<code> members, h<code> member hash,
    //   t<number> trait set, p<Name> prelude shape name.
    // A schema name that finds no code gets the fallback "_" + name, giving s_<Name>, e_<Name>, ...; this never
    // happens with realistic models. Exported names start with an upper case letter or an underscore, so none of
    // these can collide with them.
    private static final String SCHEMA_PREFIXES = "seimh";

    private static boolean unusable(String code, String prefixes) {
        for (int i = 0; i < prefixes.length(); i++) {
            var name = prefixes.charAt(i) + code;
            if (StaticSchemaNames.GO_RESERVED.contains(name) || HELPERS.contains(name)) {
                return true;
            }
        }
        return false;
    }

    private void assignNames() {
        var names = new ArrayList<String>();
        for (var entry : entries) {
            names.add(entry.varName);
            for (var member : entry.members) {
                names.add(memberVar(entry, member));
            }
        }
        codes = StaticSchemaNames.assign(names, CODE_LENGTH, c -> unusable(c, SCHEMA_PREFIXES));
    }

    private String code(String schemaName) {
        var c = codes.get(schemaName);
        if (c == null) {
            throw new IllegalStateException("no code for schema " + schemaName);
        }
        return c;
    }

    private String traitVar(int id) {
        return id < 0 ? null : traitSetVar(id);
    }

    static String traitSetVar(int id) {
        return "t" + (id + 1);
    }

    private String valueVar(String schemaName) {
        return "s" + code(schemaName);
    }

    private String extVar(String schemaName) {
        return "e" + code(schemaName);
    }

    private String hashVar(Entry entry) {
        return "h" + code(entry.varName);
    }

    private String membersVar(Entry entry) {
        return "m" + code(entry.varName);
    }

    private String idVar(Entry entry) {
        return entry.shape == null ? "p" + entry.name : "i" + code(entry.varName);
    }

    private String memberVar(Entry entry, MemberShape member) {
        return SchemaGenerator.getMemberSchemaName(entry.shape, member, ctx.service());
    }

    // The namespace most shapes are in, which the generated code names once.
    private String mainNamespace() {
        var counts = new TreeMap<String, Integer>();
        for (var entry : entries) {
            counts.merge(entry.namespace, 1, Integer::sum);
        }
        String best = null;
        for (var e : counts.entrySet()) {
            if (best == null || e.getValue() > counts.get(best)) {
                best = e.getKey();
            }
        }
        return best;
    }

    private void render(GoWriter writer, ServiceShape service) {
        writer.addUseImports(SmithyGoDependency.SMITHY);

        // Intern the trait sets up front so that they can be named by their content.
        var shapeTraitIds = new HashMap<Entry, Integer>();
        var memberTraitIds = new HashMap<String, Integer>();
        for (var entry : entries) {
            shapeTraitIds.put(entry, internTraitSet(shapeTraits(entry)));
            for (var member : entry.members) {
                memberTraitIds.put(memberVar(entry, member), internTraitSet(memberTraits(targetEntry(member), member)));
            }
        }
        assignNames();

        var namespace = mainNamespace();
        var types = new TreeSet<String>();
        var hasMembers = false;
        var hasHash = false;
        for (var entry : entries) {
            types.add(entry.type);
            for (var member : entry.members) {
                types.add(targetEntry(member).type);
            }
            hasMembers |= entry.hasMembers();
            hasHash |= entry.slots != null;
        }

        // A shape is declared right before its members. The linker keeps variables of one size in declaration order,
        // so this places the schemas of a shape next to each other.
        var schemaLines = new ArrayList<String>();
        var patches = new ArrayList<String>();
        var extVars = new ArrayList<String>();
        var extLineStarts = new HashSet<Integer>();
        for (var entry : entries) {
            extLineStarts.add(extVars.size());
            extVars.add(extVar(entry.varName));
            schemaLines.add(String.format("var %s = %s", valueVar(entry.varName),
                    staticSchema(null, idVar(entry), entry.hasMembers() ? membersVar(entry) : null,
                            traitVar(shapeTraitIds.get(entry)), entry.type, extVar(entry.varName))));

            for (int i = 0; i < entry.members.size(); i++) {
                var member = entry.members.get(i);
                var target = targetEntry(member);
                var memberName = memberVar(entry, member);
                var traits = traitVar(memberTraitIds.get(memberName));
                var members = target.hasMembers() ? membersVar(target) : null;
                var name = valueVar(memberName);
                var ext = extVar(memberName);
                extVars.add(ext);
                if (entry.backEdges.contains(i)) {
                    schemaLines.add(String.format("var %s = %s", name,
                            staticSchema(member.getMemberName(), idVar(target), null, traits, target.type, ext)));
                    patches.add(String.format("%s = %s", name,
                            staticSchema(member.getMemberName(), idVar(target), members, traits, target.type, ext)));
                } else {
                    schemaLines.add(String.format("var %s = %s", name,
                            staticSchema(member.getMemberName(), idVar(target), members, traits, target.type, ext)));
                }
            }
        }

        // Small helpers keep the declarations short. They are inlined, so the compiler still initializes the
        // variables statically.
        writer.write("const ns = $S", namespace);
        writer.write("");
        writer.write("const (");
        for (var type : types) {
            writer.write("\t$L = smithy.ShapeType$L", typeConst(type), type);
        }
        writer.write(")");
        writer.write("");
        writer.write("func n(name string) smithy.ShapeName { return smithy.ShapeName{Namespace: ns, Name: name} }");
        if (!prelude.isEmpty()) {
            writer.write("func p(name string) smithy.ShapeName { return smithy.ShapeName{Namespace: $S, Name: name} }",
                    PRELUDE_NAMESPACE);
        }
        writer.write("");
        writer.write("func s(id *smithy.ShapeName, ms *smithy.SchemaMembers, ts *smithy.TraitSet, t smithy.ShapeType, "
                + "e *smithy.SchemaExtensions) smithy.Schema {");
        writer.write("\treturn smithy.NewStaticSchema(smithy.StaticSchema{ID: id, Members: ms, Traits: ts, Type: t, "
                + "Ext: e})");
        writer.write("}");
        writer.write("");
        if (hasMembers) {
            writer.write("func f(member string, id *smithy.ShapeName, ms *smithy.SchemaMembers, ts *smithy.TraitSet, "
                    + "t smithy.ShapeType, e *smithy.SchemaExtensions) smithy.Schema {");
            writer.write("\treturn smithy.NewStaticSchema(smithy.StaticSchema{Member: member, ID: id, Members: ms, "
                    + "Traits: ts, Type: t, Ext: e})");
            writer.write("}");
            writer.write("");
            writer.write("func l(list ...*smithy.Schema) smithy.SchemaMembers { return smithy.SchemaMembers{List: list} }");
        }
        if (hasHash) {
            writer.write("func lh(h *smithy.MemberHash, list ...*smithy.Schema) smithy.SchemaMembers {");
            writer.write("\treturn smithy.SchemaMembers{List: list, Hash: h}");
            writer.write("}");
        }
        writer.write("");

        // One variable per schema rather than an array: the compiler initializes a schema statically only if its
        // extensions are a plain variable. They are zero, so they take no space in the binary. They are declared in
        // one list with a line per shape, so that a change to a shape changes only its line.
        var ext = new StringBuilder("var ");
        for (int i = 0; i < extVars.size(); i++) {
            if (i > 0) {
                ext.append(extLineStarts.contains(i) ? ",\n\t" : ", ");
            }
            ext.append(extVars.get(i));
        }
        writer.write("$L smithy.SchemaExtensions", ext);
        writer.write("");

        for (var entry : entries) {
            if (entry.namespace.equals(namespace)) {
                writer.write("var $L = n($S)", idVar(entry), entry.name);
            } else {
                writer.write("var $L = smithy.ShapeName{Namespace: $S, Name: $S}", idVar(entry), entry.namespace,
                        entry.name);
            }
        }
        for (var entry : prelude.values()) {
            writer.write("var $L = p($S)", idVar(entry), entry.name);
        }
        writer.write("");

        for (int i = 0; i < traitSets.size(); i++) {
            writer.writeInline("var $L = smithy.TraitSet", traitVar(i));
            renderTraitSet(writer, traitSets.get(i));
        }
        writer.write("");

        for (var entry : entries) {
            if (!entry.hasMembers()) {
                continue;
            }
            var list = new StringBuilder();
            for (var member : entry.members) {
                list.append(", &").append(valueVar(memberVar(entry, member)));
            }
            if (entry.slots != null) {
                writer.write("var $L = lh(&$L$L)", membersVar(entry), hashVar(entry), list);
            } else {
                writer.write("var $L = l($L)", membersVar(entry), list.substring(2));
            }
        }
        writer.write("");

        for (var entry : entries) {
            if (entry.slots == null) {
                continue;
            }
            writer.write("var $L = smithy.MemberHash{Seed: $L, Slots: []uint16{", hashVar(entry), entry.seed);
            for (int i = 0; i < entry.slots.length; i += SLOTS_PER_LINE) {
                var line = Arrays.stream(entry.slots, i, Math.min(entry.slots.length, i + SLOTS_PER_LINE))
                        .mapToObj(Integer::toString)
                        .reduce((a, b) -> a + ", " + b)
                        .orElse("");
                writer.write("\t$L,", line);
            }
            writer.write("}}");
        }
        writer.write("");

        for (var line : schemaLines) {
            writer.write("$L", line);
        }
        writer.write("");

        if (!patches.isEmpty()) {
            writer.writeDocs("Members of recursive shapes would make the variables' initializers refer to each other in "
                    + "a cycle, which Go rejects, so they are completed here.");
            writer.write("func init() {");
            for (var line : patches) {
                writer.write("\t$L", line);
            }
            writer.write("}");
            writer.write("");
        }

        for (var entry : entries) {
            writer.write("var $L = &$L", entry.varName, valueVar(entry.varName));
            for (var member : entry.members) {
                var name = memberVar(entry, member);
                writer.write("var $L = &$L", name, valueVar(name));
            }
            writer.write("");
        }

        writer.write("var $L = &smithy.ServiceSchema{Schema: &$L, Version: $S}",
                StringUtils.capitalize(service.getId().getName(service)),
                valueVar(SchemaGenerator.getSchemaName(service, service)), service.getVersion());
    }

    // Constants for the shape types. Each type has a fixed name, so that a file starting to use a type does not
    // rename the others.
    static String typeConst(String type) {
        return switch (type) {
            case "Blob" -> "kb";
            case "Boolean" -> "kz";
            case "String" -> "ks";
            case "Timestamp" -> "kt";
            case "Byte" -> "ky";
            case "Short" -> "kh";
            case "Integer" -> "ki";
            case "Long" -> "kl";
            case "Float" -> "kf";
            case "Document" -> "kd";
            case "Double" -> "kx";
            case "BigDecimal" -> "kD";
            case "BigInteger" -> "kI";
            case "Enum" -> "ke";
            case "IntEnum" -> "kn";
            case "List" -> "kL";
            case "Set" -> "kS";
            case "Map" -> "kM";
            case "Structure" -> "kT";
            case "Union" -> "kU";
            case "Member" -> "km";
            case "Service" -> "kV";
            case "Resource" -> "kR";
            case "Operation" -> "kO";
            default -> throw new IllegalStateException("unknown shape type " + type);
        };
    }

    private static String staticSchema(String member, String id, String members, String traits, String type,
            String ext) {
        var sb = new StringBuilder();
        if (member != null) {
            sb.append("f(").append(quote(member)).append(", ");
        } else {
            sb.append("s(");
        }
        sb.append('&').append(id);
        sb.append(", ").append(members == null ? "nil" : "&" + members);
        sb.append(", ").append(traits == null ? "nil" : "&" + traits);
        sb.append(", ").append(typeConst(type));
        return sb.append(", &").append(ext).append(")").toString();
    }

    private void renderTraitSet(GoWriter writer, TraitSet set) {
        writer.writeInline("{");
        if (!set.indexed.isEmpty()) {
            writer.writeInline("Indexed: []smithy.Trait{");
            var max = set.indexed.lastKey();
            for (int i = 0; i <= max; i++) {
                var ref = set.indexed.get(i);
                if (ref == null) {
                    writer.writeInline("nil, ");
                    continue;
                }
                renderTrait(writer, ref);
                writer.writeInline(", ");
            }
            writer.writeInline("}, ");
        }
        if (!set.other.isEmpty()) {
            writer.writeInline("Other: []smithy.Trait{");
            for (var ref : set.other.values()) {
                renderTrait(writer, ref);
                writer.writeInline(", ");
            }
            writer.writeInline("}, ");
        }
        if (set.directMask != 0) {
            writer.writeInline("DirectMask: $L, ", "0x" + Long.toHexString(set.directMask));
        }
        writer.write("}");
    }

    private void renderTrait(GoWriter writer, TraitRef ref) {
        var generator = DefaultTraitGenerators.forTrait(ref.trait.toShapeId());
        writer.writeInline("$W", generator.render(ref.trait));
    }

    private static String quote(String s) {
        var sb = new StringBuilder("\"");
        for (int i = 0; i < s.length(); i++) {
            var c = s.charAt(i);
            if (c == '"' || c == '\\' || c < ' ' || c > '~') {
                throw new IllegalStateException("unexpected character in schema name: " + s);
            }
            sb.append(c);
        }
        return sb.append('"').toString();
    }
}
