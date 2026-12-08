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
 * SHA-256(name + "\0" + k) for k = 1, 2, ... until it finds a free, usable code. A name therefore only moves when it
 * collides, and only the names in that collision are affected.
 */
final class StaticSchemaNames {
    private static final String DIGITS = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ";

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
     * Assigns a distinct code to every name.
     *
     * @param names    the names; duplicates are ignored and the result does not depend on their order
     * @param length   the number of base-62 digits of a code
     * @param unusable codes that must not be assigned
     * @return the code of every name
     */
    static Map<String, String> assign(Collection<String> names, int length, Predicate<String> unusable) {
        var uniqueNames = new TreeSet<>(names);
        long codeSpace = codeSpace(length);
        if (uniqueNames.size() > codeSpace) {
            throw new IllegalArgumentException("more names than available codes: " + uniqueNames.size() + " > "
                    + codeSpace);
        }

        var byCode = new TreeMap<String, List<String>>();
        for (var name : uniqueNames) {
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
            long maxProbe = Math.min(codeSpace, Integer.MAX_VALUE - 1L);
            for (long probe = 1; probe <= maxProbe; probe++) {
                var c = code(name, (int) probe, length);
                if (!taken.contains(c) && !unusable.test(c)) {
                    result.put(name, c);
                    taken.add(c);
                    break;
                }
                if (probe == maxProbe) {
                    throw new IllegalStateException("no usable code for " + name + " after " + maxProbe + " probes");
                }
            }
        }
        return result;
    }

    private static long codeSpace(int length) {
        if (length <= 0) {
            throw new IllegalArgumentException("code length must be positive");
        }

        long result = 1;
        for (int i = 0; i < length; i++) {
            if (result > Long.MAX_VALUE / 62) {
                return Long.MAX_VALUE;
            }
            result *= 62;
        }
        return result;
    }

    private static byte[] sha256(byte[] input) {
        try {
            return MessageDigest.getInstance("SHA-256").digest(input);
        } catch (NoSuchAlgorithmException e) {
            throw new IllegalStateException(e);
        }
    }
}
