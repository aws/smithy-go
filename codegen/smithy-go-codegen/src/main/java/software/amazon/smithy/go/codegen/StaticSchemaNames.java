package software.amazon.smithy.go.codegen;

import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.util.ArrayList;
import java.util.Collection;
import java.util.HashMap;
import java.util.HashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.TreeMap;
import java.util.TreeSet;
import java.util.function.Predicate;

/**
 * Assigns the short internal identifiers used in generated schema files.
 *
 * <p>A name's code is derived from a hash of the name alone, not from its position in the file, so adding or
 * removing a shape leaves the codes of every other shape unchanged and regenerated files diff only where the model
 * changed. Codes are a fixed number of base-62 digits of the leading 64 bits of SHA-256(name).
 *
 * <p>When two names hash to the same code, or a code is unusable (for instance because a prefixed form of it is a
 * Go keyword), the names involved are sorted, the first keeps the code and each of the others probes
 * SHA-256(name + "\0" + k) for k = 1, 2, ... up to {@link #MAX_PROBES} until it finds a free, usable code. A name
 * therefore only moves when it collides, and only the names in that collision are affected.
 *
 * <p>A name that finds no code within {@link #MAX_PROBES} probes is assigned {@code "_" + name} instead. Codes only
 * use base-62 digits, so this fallback never equals a code, and since names are distinct, neither do two fallbacks.
 * It depends only on the name, so it is as stable as a code. The fallback is not checked against the unusable
 * predicate, which is meant for codes: the generator's reserved words and helper names contain no underscore, so no
 * prefixed fallback can be one of them. With realistic numbers of names the fallback never happens; it only means
 * that assignment always succeeds.
 */
final class StaticSchemaNames {
    private static final String DIGITS = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ";

    /** Alternative codes a colliding name tries before it falls back to {@code "_" + name}. */
    static final int MAX_PROBES = 64;

    /** Prefix of the fallback assigned to a name that finds no code; it is not a base-62 digit. */
    static final String FALLBACK_PREFIX = "_";

    /** Go keywords and predeclared identifiers. */
    static final Set<String> GO_RESERVED = Set.of(
            "break", "case", "chan", "const", "continue", "default", "defer", "else", "fallthrough", "for", "func",
            "go", "goto", "if", "import", "interface", "map", "package", "range", "return", "select", "struct",
            "switch", "type", "var",
            "any", "append", "bool", "byte", "cap", "clear", "close", "comparable", "complex", "complex64",
            "complex128", "copy", "delete", "error", "false", "float32", "float64", "imag", "int", "int8", "int16",
            "int32", "int64", "iota", "len", "make", "max", "min", "new", "nil", "panic", "print", "println", "real",
            "recover", "rune", "string", "true", "uint", "uint8", "uint16", "uint32", "uint64", "uintptr");

    private StaticSchemaNames() {
    }

    /**
     * Returns the code of a name for the given probe.
     *
     * @param name   the name
     * @param probe  0 for the name's own code, k for its k-th alternative
     * @param length the number of base-62 digits
     * @return the code
     */
    static String code(String name, int probe, int length) {
        var input = probe == 0 ? name : name + "\0" + probe;
        long h = 0;
        var digest = sha256(input.getBytes(StandardCharsets.UTF_8));
        for (int i = 0; i < 8; i++) {
            h = (h << 8) | (digest[i] & 0xff);
        }

        var sb = new char[length];
        for (int i = length - 1; i >= 0; i--) {
            sb[i] = DIGITS.charAt((int) Long.remainderUnsigned(h, 62));
            h = Long.divideUnsigned(h, 62);
        }
        return new String(sb);
    }

    /**
     * Assigns a distinct code to every name, or the fallback {@code "_" + name} to a name that finds no free, usable
     * code within {@link #MAX_PROBES} probes.
     *
     * @param names    the names; duplicates are ignored and the result does not depend on their order
     * @param length   the number of base-62 digits of a code
     * @param unusable codes that must not be assigned
     * @return the code or fallback of every name
     */
    static Map<String, String> assign(Collection<String> names, int length, Predicate<String> unusable) {
        if (length <= 0) {
            throw new IllegalArgumentException("code length must be positive");
        }

        var byCode = new TreeMap<String, List<String>>();
        for (var name : new TreeSet<>(names)) {
            byCode.computeIfAbsent(code(name, 0, length), k -> new ArrayList<>()).add(name);
        }

        var result = new HashMap<String, String>();
        var taken = new HashSet<String>();
        var losers = new TreeSet<String>();
        for (var e : byCode.entrySet()) {
            var group = e.getValue(); // sorted
            int first = 0;
            if (!unusable.test(e.getKey())) {
                result.put(group.get(0), e.getKey());
                taken.add(e.getKey());
                first = 1;
            }
            losers.addAll(group.subList(first, group.size()));
        }

        for (var name : losers) {
            result.put(name, probe(name, length, taken, unusable));
        }
        return result;
    }

    private static String probe(String name, int length, Set<String> taken, Predicate<String> unusable) {
        for (int probe = 1; probe <= MAX_PROBES; probe++) {
            var c = code(name, probe, length);
            if (!unusable.test(c) && taken.add(c)) {
                return c;
            }
        }
        return FALLBACK_PREFIX + name;
    }

    private static byte[] sha256(byte[] input) {
        try {
            return MessageDigest.getInstance("SHA-256").digest(input);
        } catch (NoSuchAlgorithmException e) {
            throw new IllegalStateException(e);
        }
    }
}
