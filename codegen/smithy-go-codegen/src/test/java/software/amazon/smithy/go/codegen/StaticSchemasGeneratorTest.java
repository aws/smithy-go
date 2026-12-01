package software.amazon.smithy.go.codegen;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertNotNull;
import static org.junit.jupiter.api.Assertions.assertNull;

import java.util.stream.IntStream;
import org.junit.jupiter.api.Test;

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
}
