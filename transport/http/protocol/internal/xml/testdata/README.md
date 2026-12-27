Test cases from the [W3C XML Conformance Test Suite](https://www.w3.org/XML/Test/),
as packaged in
[@xml-conformance-suite/test-data](https://github.com/lddubeau/xml-conformance-suite)
3.0.0 on npm (`MIT AND W3C-19980720`). This is the James Clark (`xmltest`), Sun
and OASIS collections.

The suite's own pass/fail expectations are not used. The XML deserializer is
meant to behave like `encoding/xml`, which is not a conforming processor, so
each file is checked against it instead.
