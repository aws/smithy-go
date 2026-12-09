package software.amazon.smithy.go.codegen;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertNotEquals;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;

import java.util.ArrayList;
import java.util.Collections;
import java.util.HashMap;
import java.util.HashSet;
import java.util.List;
import java.util.Map;
import java.util.Random;
import java.util.stream.IntStream;
import org.junit.jupiter.api.Test;
import software.amazon.smithy.model.node.Node;

public class StaticSchemaNamesTest {
    @Test
    public void codeIsStableAndFixedLength() {
        // Golden values: changing the hash renames every internal variable of every generated file.
        assertEquals("2o8K", StaticSchemaNames.code("AssumeRoleRequest", 0, 4));
        assertEquals("fmsa", StaticSchemaNames.code("AssumeRoleRequest", 1, 4));
        assertEquals("z7c3", StaticSchemaNames.code("_arnType", 0, 4));
        for (var name : List.of("", "a", "Shape_Member", "x".repeat(200))) {
            assertEquals(4, StaticSchemaNames.code(name, 0, 4).length());
            assertEquals(6, StaticSchemaNames.code(name, 0, 6).length());
        }
    }

    @Test
    public void assignsDistinctCodesIndependentOfOrder() {
        // One digit gives 62 codes for 50 names, so there are many collisions to resolve.
        var names = IntStream.range(0, 50).mapToObj(i -> "Shape" + i).toList();
        var codes = StaticSchemaNames.assign(names, 1, c -> false);

        assertEquals(names.size(), codes.size());
        assertEquals(names.size(), new HashSet<>(codes.values()).size());

        var shuffled = new ArrayList<>(names);
        Collections.reverse(shuffled);
        shuffled.addAll(names); // duplicates are ignored
        assertEquals(codes, StaticSchemaNames.assign(shuffled, 1, c -> false));
    }

    @Test
    public void firstNameInSortOrderKeepsCollidingCode() {
        var names = IntStream.range(0, 50).mapToObj(i -> "Shape" + i).sorted().toList();
        var codes = StaticSchemaNames.assign(names, 1, c -> false);

        var firstByCode = new HashMap<String, String>();
        for (var name : names) {
            firstByCode.putIfAbsent(StaticSchemaNames.code(name, 0, 1), name);
        }
        var moved = 0;
        for (var name : names) {
            var own = StaticSchemaNames.code(name, 0, 1);
            if (firstByCode.get(own).equals(name)) {
                assertEquals(own, codes.get(name), name);
            } else {
                assertNotEquals(own, codes.get(name), name);
                moved++;
            }
        }
        assertTrue(moved > 0);
    }

    @Test
    public void addingANameOnlyMovesNamesItCollidesWith() {
        var names = IntStream.range(0, 2000).mapToObj(i -> "Shape" + i).toList();
        var before = StaticSchemaNames.assign(names, 3, c -> false);

        var more = new ArrayList<>(names);
        more.add("NewShape");
        var after = StaticSchemaNames.assign(more, 3, c -> false);

        // A name keeps its own code unless the new name has the same one and sorts first. Only names that were
        // already resolving a collision can otherwise move, when the new name probes into their alternative.
        var newOwn = StaticSchemaNames.code("NewShape", 0, 3);
        var moved = 0;
        for (var name : names) {
            if (!before.get(name).equals(after.get(name))) {
                var own = StaticSchemaNames.code(name, 0, 3);
                assertTrue(own.equals(newOwn) || !before.get(name).equals(own), name);
                moved++;
            }
        }
        assertTrue(moved <= 2, "moved " + moved);
    }

    @Test
    public void skipsUnusableCodes() {
        var names = List.of("AssumeRoleRequest", "_arnType");
        var banned = StaticSchemaNames.code("AssumeRoleRequest", 0, 4);
        Map<String, String> codes = StaticSchemaNames.assign(names, 4, c -> c.equals(banned));

        assertNotEquals(banned, codes.get("AssumeRoleRequest"));
        assertEquals(StaticSchemaNames.code("AssumeRoleRequest", 1, 4), codes.get("AssumeRoleRequest"));
        assertEquals(StaticSchemaNames.code("_arnType", 0, 4), codes.get("_arnType"));
    }

    @Test
    public void nodeEqualityIsContentBasedAndArraysAreOrderSensitive() {
        var first = Node.parse("{\"b\":{\"d\":4,\"c\":[{\"y\":2,\"x\":1}]},\"a\":[1,2]}");
        var sameContent = Node.parse("{\"a\":[1,2],\"b\":{\"c\":[{\"x\":1,\"y\":2}],\"d\":4}}");
        var differentArrayOrder = Node.parse("{\"a\":[2,1],\"b\":{\"c\":[{\"x\":1,\"y\":2}],\"d\":4}}");

        assertEquals(first, sameContent);
        assertEquals(first.hashCode(), sameContent.hashCode());
        assertNotEquals(first, differentArrayOrder);
    }

    @Test
    public void namesBeyondTheCodeSpaceFallBack() {
        // One digit gives 62 codes for 100 names, so at least 38 names cannot get a code.
        var names = IntStream.range(0, 100).mapToObj(i -> "Shape" + i).toList();
        var codes = StaticSchemaNames.assign(names, 1, c -> false);

        assertEquals(names.size(), codes.size());
        assertEquals(names.size(), new HashSet<>(codes.values()).size());
        var fallbacks = 0;
        for (var name : names) {
            if (codes.get(name).startsWith("_")) {
                assertEquals("_" + name, codes.get(name));
                fallbacks++;
            }
        }
        assertTrue(fallbacks >= 38, "fallbacks " + fallbacks);
    }

    @Test
    public void rejectsANonPositiveLength() {
        assertThrows(IllegalArgumentException.class, () -> StaticSchemaNames.assign(List.of("Shape"), 0, c -> false));
    }

    @Test
    public void fallsBackWhenAllProbeCodesAreUnusable() {
        assertEquals(Map.of("Shape", "_Shape"), StaticSchemaNames.assign(List.of("Shape"), 1, c -> true));
    }

    @Test
    public void probesUpToTheLimitBeforeFallingBack() {
        var last = StaticSchemaNames.code("Shape", StaticSchemaNames.MAX_PROBES, 4);
        var beyond = StaticSchemaNames.code("Shape", StaticSchemaNames.MAX_PROBES + 1, 4);

        assertEquals(Map.of("Shape", last), StaticSchemaNames.assign(List.of("Shape"), 4, c -> !c.equals(last)));
        assertEquals(Map.of("Shape", "_Shape"),
                StaticSchemaNames.assign(List.of("Shape"), 4, c -> !c.equals(beyond)));
    }

    @Test
    public void fallbackNeverEqualsACode() {
        // Codes only use base-62 digits, so a fallback, which starts with an underscore, cannot equal one. This
        // matters most for short names: the four-character name "Tags" could otherwise equal another name's code.
        for (var name : List.of("", "Tags", "_arnType", "Shape_Member")) {
            for (int probe = 0; probe <= StaticSchemaNames.MAX_PROBES; probe++) {
                for (int length : new int[] {1, 4}) {
                    assertTrue(StaticSchemaNames.code(name, probe, length).matches("[0-9a-zA-Z]+"), name);
                }
            }
        }

        // With more names than codes, every value is either a code or the name's fallback, and no two are equal.
        var names = new ArrayList<>(IntStream.range(0, 200).mapToObj(i -> "Shape" + i).toList());
        names.add("Tags");
        var codes = StaticSchemaNames.assign(names, 1, c -> false);
        var assigned = new HashSet<String>();
        for (var name : names) {
            var c = codes.get(name);
            assertTrue(c.matches("[0-9a-zA-Z]") || c.equals("_" + name), name + " -> " + c);
            assertTrue(assigned.add(c), "duplicate " + c);
        }
        assertEquals(62, assigned.stream().filter(c -> !c.startsWith("_")).count());
    }

    @Test
    public void fallbackIsStableAndIndependentOfOrder() {
        var names = IntStream.range(0, 100).mapToObj(i -> "Shape" + i).toList();
        var codes = StaticSchemaNames.assign(names, 1, c -> false);

        var shuffled = new ArrayList<>(names);
        Collections.shuffle(shuffled, new Random(763));
        shuffled.addAll(names); // duplicates are ignored
        assertEquals(codes, StaticSchemaNames.assign(shuffled, 1, c -> false));
        assertEquals(codes, StaticSchemaNames.assign(names, 1, c -> false));
    }

    @Test
    public void reservedWordsIncludeGoKeywordsAndPredeclared() {
        assertTrue(StaticSchemaNames.GO_RESERVED.contains("error"));
        assertTrue(StaticSchemaNames.GO_RESERVED.contains("int64"));
        assertTrue(StaticSchemaNames.GO_RESERVED.contains("select"));
        assertFalse(StaticSchemaNames.GO_RESERVED.contains("s0000"));
    }

    @Test
    public void typeConstantsAreDistinct() {
        var types = List.of("Blob", "Boolean", "String", "Timestamp", "Byte", "Short", "Integer", "Long", "Float",
                "Document", "Double", "BigDecimal", "BigInteger", "Enum", "IntEnum", "List", "Set", "Map", "Structure",
                "Union", "Member", "Service", "Resource", "Operation");
        var consts = new HashSet<String>();
        for (var t : types) {
            assertTrue(consts.add(StaticSchemasGenerator.typeConst(t)), t);
        }
    }
}
