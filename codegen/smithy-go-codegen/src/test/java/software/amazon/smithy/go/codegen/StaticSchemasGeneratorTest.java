package software.amazon.smithy.go.codegen;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertNotNull;
import static org.junit.jupiter.api.Assertions.assertNull;

import java.util.List;
import java.util.stream.IntStream;
import org.junit.jupiter.api.Test;
import software.amazon.smithy.model.node.Node;
import software.amazon.smithy.model.shapes.ShapeId;
import software.amazon.smithy.model.traits.DynamicTrait;

public class StaticSchemasGeneratorTest {
    @Test
    public void findsPerfectHashForModerateShape() {
        var names = IntStream.range(0, 200).mapToObj(i -> "Member" + i).toList();
        var hash = StaticSchemasGenerator.findNameHash(names);

        assertNotNull(hash);
        var slots = hash.slots();
        for (int i = 0; i < names.size(); i++) {
            int slot = (int) (StaticNameHash.hash(names.get(i), hash.seed()) & (slots.length - 1));
            assertEquals(i + 1, slots[slot]);
        }
    }

    @Test
    public void givesUpOnVeryLargeShape() {
        var names = IntStream.range(0, 3000).mapToObj(i -> "Member" + i).toList();

        assertNull(StaticSchemasGenerator.findNameHash(names));
    }

    @Test
    public void namesTraitSetsSequentially() {
        assertEquals("t1", StaticSchemasGenerator.traitSetVar(0));
        assertEquals("t2", StaticSchemasGenerator.traitSetVar(1));
        assertEquals("t42", StaticSchemasGenerator.traitSetVar(41));
    }

    @Test
    public void semanticallyEqualTraitsShareOneTraitSetName() {
        var first = traitSet("{\"b\":{\"d\":4,\"c\":3},\"a\":[1,2]}");
        var sameContent = traitSet("{\"a\":[1,2],\"b\":{\"c\":3,\"d\":4}}");
        var generator = new StaticSchemasGenerator(null, List.of());

        assertEquals("t1", StaticSchemasGenerator.traitSetVar(generator.internTraitSet(first)));
        assertEquals("t1", StaticSchemasGenerator.traitSetVar(generator.internTraitSet(sameContent)));
    }

    private static StaticSchemasGenerator.TraitSet traitSet(String node) {
        var trait = new DynamicTrait(ShapeId.from("example#trait"), Node.parse(node));
        var set = new StaticSchemasGenerator.TraitSet();
        StaticSchemasGenerator.put(set, new StaticSchemasGenerator.TraitRef(trait), false);
        return set;
    }
}
